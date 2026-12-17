// Bufferbloat / SQM 评估：路由器本地下载/上传负载下测量延迟增量，A+–F 评级。
//
// 仅在用户主动触发时运行；固定测试端点（Cloudflare speedtest），无用户 URL 参数。
// 下载 10MB / 上传 2MB，总时长约 10–20s，外层方法预算 45s（uhttpd 单次 /ubus 60s）。
package diagnostics

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

var (
	bbDownloadURL  = "https://speed.cloudflare.com/__down?bytes=10000000"
	bbUploadURL    = "https://speed.cloudflare.com/__up"
	bbLatencyHosts = []string{"223.5.5.5", "1.1.1.1"}
)

type BufferbloatResult struct {
	Available        bool    `json:"available"`
	Completed        bool    `json:"completed"`
	Target           string  `json:"target,omitempty"`
	IdleMs           float64 `json:"idle_ms"`
	DownloadLoadedMs float64 `json:"download_loaded_ms,omitempty"`
	DownloadDeltaMs  float64 `json:"download_delta_ms,omitempty"`
	DownloadGrade    string  `json:"download_grade,omitempty"`
	DownloadMbps     float64 `json:"download_mbps,omitempty"`
	UploadLoadedMs   float64 `json:"upload_loaded_ms,omitempty"`
	UploadDeltaMs    float64 `json:"upload_delta_ms,omitempty"`
	UploadGrade      string  `json:"upload_grade,omitempty"`
	UploadMbps       float64 `json:"upload_mbps,omitempty"`
	WorstGrade       string  `json:"worst_grade,omitempty"`
	WorstDeltaMs     float64 `json:"worst_delta_ms,omitempty"`
	SuggestSQM       bool    `json:"suggest_sqm"`
	Suggestion       string  `json:"suggestion,omitempty"`
	DurationMs       int64   `json:"duration_ms"`
	Error            string  `json:"error,omitempty"`
}

var bbAvgRe = regexp.MustCompile(`(?:round-trip|rtt)[^=]*=\s*[0-9.]+/([0-9.]+)/`)

func parsePingAvgMs(output string) (float64, bool) {
	if m := bbAvgRe.FindStringSubmatch(output); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v, true
		}
	}
	re := regexp.MustCompile(`time[=<]([0-9.]+)\s*ms`)
	matches := re.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return 0, false
	}
	var sum float64
	for _, m := range matches {
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0, false
		}
		sum += v
	}
	return sum / float64(len(matches)), true
}

// GradeBufferbloat 按 loaded latency delta（ms）评级（Waveform 口径）：
// A+ ≤5, A ≤10, B ≤30, C ≤60, D ≤100, F >100。
func GradeBufferbloat(deltaMs float64) string {
	switch {
	case deltaMs <= 5:
		return "A+"
	case deltaMs <= 10:
		return "A"
	case deltaMs <= 30:
		return "B"
	case deltaMs <= 60:
		return "C"
	case deltaMs <= 100:
		return "D"
	default:
		return "F"
	}
}

func gradeRank(g string) int {
	switch g {
	case "A+":
		return 0
	case "A":
		return 1
	case "B":
		return 2
	case "C":
		return 3
	case "D":
		return 4
	case "F":
		return 5
	default:
		return -1
	}
}

func worstGrade(a, b string) string {
	if gradeRank(a) >= gradeRank(b) {
		return a
	}
	return b
}

func (c *Client) pingAvg(ctx context.Context, host string, count int) (float64, bool) {
	res, err := c.Ping(ctx, host, count, 1)
	if err != nil || res.ExitCode != 0 {
		return 0, false
	}
	return parsePingAvgMs(res.Output)
}

func (c *Client) pickLatencyHost(ctx context.Context) (string, float64, bool) {
	for _, host := range bbLatencyHosts {
		if avg, ok := c.pingAvg(ctx, host, 4); ok && avg > 0 {
			return host, avg, true
		}
	}
	return "", 0, false
}

func httpDownload(ctx context.Context, client *http.Client) (int64, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, bbDownloadURL, nil)
	if err != nil {
		return 0, 0, err
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, 0, fmt.Errorf("download status %d", resp.StatusCode)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	dur := time.Since(start)
	return n, dur, err
}

func httpUpload(ctx context.Context, client *http.Client) (int64, time.Duration, error) {
	const size = 2 * 1024 * 1024
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bbUploadURL, bytes.NewReader(make([]byte, size)))
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	dur := time.Since(start)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, dur, fmt.Errorf("upload status %d", resp.StatusCode)
	}
	return size, dur, nil
}

type loadOutcome struct {
	bytes    int64
	dur      time.Duration
	err      error
	loadedMs float64
	pingOK   bool
}

func (c *Client) loadTest(ctx context.Context, host string, startLoad func(context.Context, *http.Client) (int64, time.Duration, error)) loadOutcome {
	client := &http.Client{Timeout: 12 * time.Second}
	ch := make(chan struct {
		bytes int64
		dur   time.Duration
		err   error
	}, 1)
	go func() {
		b, d, e := startLoad(ctx, client)
		ch <- struct {
			bytes int64
			dur   time.Duration
			err   error
		}{b, d, e}
	}()
	select {
	case <-time.After(600 * time.Millisecond):
	case <-ctx.Done():
	}
	loaded, pingOK := c.pingAvg(ctx, host, 3)
	lr := <-ch
	return loadOutcome{bytes: lr.bytes, dur: lr.dur, err: lr.err, loadedMs: loaded, pingOK: pingOK}
}

// Bufferbloat 运行一站式测试：空闲延迟 → 下载负载延迟/速率 → 上传负载延迟/速率。
func (c *Client) Bufferbloat(ctx context.Context) BufferbloatResult {
	startAll := time.Now()
	res := BufferbloatResult{Available: true}
	host, idle, ok := c.pickLatencyHost(ctx)
	if !ok {
		res.Completed = false
		res.Error = "latency target unreachable"
		res.DurationMs = time.Since(startAll).Milliseconds()
		return res
	}
	res.Target = host
	res.IdleMs = idle

	apply := func(o loadOutcome, loaded, delta, mbps, grade *float64, gradeStr *string, errOut *error) {
		if o.err != nil {
			*errOut = o.err
			return
		}
		if o.pingOK && o.loadedMs > 0 {
			d := o.loadedMs - idle
			if d < 0 {
				d = 0
			}
			*loaded = o.loadedMs
			*delta = d
			*gradeStr = GradeBufferbloat(d)
			_ = grade
		}
		if o.dur > 0 {
			*mbps = float64(o.bytes) * 8 / o.dur.Seconds() / 1e6
		}
	}

	var downErr, upErr error
	var downLoaded, downDelta, downMbps float64
	var upLoaded, upDelta, upMbps float64
	downGrade := ""
	upGrade := ""

	down := c.loadTest(ctx, host, httpDownload)
	apply(down, &downLoaded, &downDelta, &downMbps, nil, &downGrade, &downErr)
	res.DownloadLoadedMs = downLoaded
	res.DownloadDeltaMs = downDelta
	res.DownloadGrade = downGrade
	res.DownloadMbps = downMbps

	up := c.loadTest(ctx, host, httpUpload)
	apply(up, &upLoaded, &upDelta, &upMbps, nil, &upGrade, &upErr)
	res.UploadLoadedMs = upLoaded
	res.UploadDeltaMs = upDelta
	res.UploadGrade = upGrade
	res.UploadMbps = upMbps

	res.Completed = res.DownloadGrade != "" || res.UploadGrade != ""
	if !res.Completed {
		if downErr != nil {
			res.Error = downErr.Error()
		} else if upErr != nil {
			res.Error = upErr.Error()
		} else {
			res.Error = "load test failed"
		}
	} else {
		res.WorstGrade = worstGrade(res.DownloadGrade, res.UploadGrade)
		if res.DownloadDeltaMs > res.UploadDeltaMs {
			res.WorstDeltaMs = res.DownloadDeltaMs
		} else {
			res.WorstDeltaMs = res.UploadDeltaMs
		}
		if gradeRank(res.WorstGrade) >= 3 || res.WorstDeltaMs > 30 {
			res.SuggestSQM = true
			res.Suggestion = "enable_sqm"
		}
	}
	res.DurationMs = time.Since(startAll).Milliseconds()
	return res
}
