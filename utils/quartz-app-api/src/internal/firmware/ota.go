// 签名 OTA 清单检查（与设备升级器同源：/usr/sbin/quartz-ota-update --check）。
//
// 不重新实现 usign/下载逻辑：直接调用固件自带助手（usign 验签 + per-device 清单
// + 版本比较），解析其输出为结构化三态（current / available / error）。
package firmware

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var otaHelperPath = "/usr/sbin/quartz-ota-update"

// OTAStatus 三态结果（App 固件发布卡/三态 UI 的消费者）。
type OTAStatus struct {
	State         string `json:"state"` // current | available | error
	Rc            int    `json:"rc"`
	Configured    bool   `json:"configured"`
	SignatureOK   bool   `json:"signature_ok"`
	LocalBuildID  string `json:"local_build_id,omitempty"`
	LatestBuildID string `json:"latest_build_id,omitempty"`
	Revision      string `json:"revision,omitempty"`
	ManifestURL   string `json:"manifest_url,omitempty"`
	Device        string `json:"device,omitempty"`
	ImageName     string `json:"image_name,omitempty"`
	ImageSize     int64  `json:"image_size,omitempty"`
	Log           string `json:"log,omitempty"`
	CheckedAt     int64  `json:"checked_at"`
	Timeout       bool   `json:"timeout,omitempty"`
}

// OTARunner 可注入执行器（测试用）。
type OTARunner func(ctx context.Context, name string, args ...string) (string, int, error)

func runOTAHelper(ctx context.Context, name string, args ...string) (string, int, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "PATH=/usr/sbin:/usr/bin:/sbin:/bin")
	out, err := cmd.CombinedOutput()
	rc := 0
	if err != nil {
		var ee *exec.ExitError
		switch {
		case errors.As(err, &ee):
			rc = ee.ExitCode()
		case ctx.Err() == context.DeadlineExceeded:
			rc = -1
		default:
			rc = 1
		}
	}
	return string(out), rc, err
}

var otaRun OTARunner = runOTAHelper

var (
	reRemoteBuild = regexp.MustCompile(`^([^\s（(]+)(?:[（(]([^）)]*)[）)])?`)
	reImageLine   = regexp.MustCompile(`可用镜像：\s*(\S+?)（\s*(\d+)\s*字节`)
)

// ParseOTAOutput 解析 quartz-ota-update --check 的 stdout 与退出码。
// 退出码语义：0=已最新，10=有新版本，其它=错误；缺少验签成功行一律判 error。
func ParseOTAOutput(out string, rc int) OTAStatus {
	st := OTAStatus{Rc: rc, CheckedAt: time.Now().Unix(), Log: strings.TrimSpace(out)}
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch {
		case strings.Contains(line, "OTA 源："):
			if v, ok := afterMarker(line, "OTA 源："); ok {
				st.ManifestURL = v
			}
		case strings.Contains(line, "设备："):
			if v, ok := afterMarker(line, "设备："); ok {
				st.Device = v
			}
		case strings.Contains(line, "清单签名有效"):
			st.SignatureOK = true
		case strings.Contains(line, "本机 build id："):
			if v, ok := afterMarker(line, "本机 build id："); ok {
				st.LocalBuildID = v
			}
		case strings.Contains(line, "远端 build id："):
			if v, ok := afterMarker(line, "远端 build id："); ok {
				if m := reRemoteBuild.FindStringSubmatch(v); m != nil {
					st.LatestBuildID = m[1]
					st.Revision = m[2]
				} else {
					st.LatestBuildID = v
				}
			}
		case strings.Contains(line, "可用镜像："):
			if m := reImageLine.FindStringSubmatch(line); m != nil {
				st.ImageName = m[1]
				if n, err := strconv.ParseInt(m[2], 10, 64); err == nil {
					st.ImageSize = n
				}
			}
		}
	}
	st.Configured = st.ManifestURL != ""
	switch rc {
	case 0:
		st.State = "current"
	case 10:
		st.State = "available"
	default:
		st.State = "error"
	}
	if st.State != "error" && !st.SignatureOK {
		st.State = "error"
		if !strings.Contains(st.Log, "签名") {
			st.Log = strings.TrimSpace(st.Log + "\nmanifest signature was not verified")
		}
	}
	if st.LocalBuildID == "" {
		st.LocalBuildID = strings.TrimSpace(read("/etc/quartz-build-id"))
	}
	return st
}

func afterMarker(line, marker string) (string, bool) {
	i := strings.Index(line, marker)
	if i < 0 {
		return "", false
	}
	v := strings.TrimSpace(line[i+len(marker):])
	if v == "" {
		return "", false
	}
	return v, true
}

// OTACheck 调用设备 OTA 助手并返回结构化三态（30s 内完成；失败也返回结构化结果）。
func OTACheck(ctx context.Context) OTAStatus {
	if _, err := os.Stat(otaHelperPath); err != nil {
		return OTAStatus{
			State:     "error",
			Rc:        127,
			Log:       "OTA helper not installed: " + otaHelperPath,
			CheckedAt: time.Now().Unix(),
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	out, rc, _ := otaRun(cctx, otaHelperPath, "--check")
	st := ParseOTAOutput(out, rc)
	if cctx.Err() == context.DeadlineExceeded {
		st.State = "error"
		st.Timeout = true
		st.Log = strings.TrimSpace(st.Log + "\n[timeout] OTA check exceeded 25s")
	}
	return st
}
