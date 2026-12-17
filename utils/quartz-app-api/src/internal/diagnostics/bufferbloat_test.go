package diagnostics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGradeBufferbloat(t *testing.T) {
	cases := map[float64]string{
		0: "A+", 5: "A+", 5.1: "A", 10: "A", 11: "B", 30: "B",
		31: "C", 60: "C", 61: "D", 100: "D", 101: "F", 250: "F",
	}
	for delta, want := range cases {
		if got := GradeBufferbloat(delta); got != want {
			t.Fatalf("delta %v: got %s want %s", delta, got, want)
		}
	}
}

func TestParsePingAvg(t *testing.T) {
	out := "--- 223.5.5.5 ping statistics ---\n3 packets transmitted, 3 packets received, 0% packet loss\nround-trip min/avg/max = 26.651/27.382/28.114 ms\n"
	if v, ok := parsePingAvgMs(out); !ok || v != 27.382 {
		t.Fatalf("avg = %v %v", v, ok)
	}
	if v, ok := parsePingAvgMs("time=12.5 ms\ntime=17.5 ms\n"); !ok || v != 15 {
		t.Fatalf("fallback avg = %v %v", v, ok)
	}
	if _, ok := parsePingAvgMs("no stats"); ok {
		t.Fatal("expected no avg")
	}
}

func TestBufferbloatEndToEndMock(t *testing.T) {
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(strings.Repeat("x", 64*1024)))
	}))
	defer down.Close()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer up.Close()
	oldDown, oldUp := bbDownloadURL, bbUploadURL
	bbDownloadURL, bbUploadURL = down.URL, up.URL
	defer func() { bbDownloadURL, bbUploadURL = oldDown, oldUp }()

	calls := 0
	c := &Client{run: func(_ context.Context, _ string, _ ...string) ([]byte, int, error) {
		calls++
		// 第 1 次为 idle（4 包），之后为 download/upload 负载探测（3 包）
		if calls == 1 {
			return []byte("round-trip min/avg/max = 10.0/20.0/30.0 ms"), 0, nil
		}
		return []byte("round-trip min/avg/max = 50.0/80.0/100.0 ms"), 0, nil
	}}
	r := c.Bufferbloat(context.Background())
	if !r.Completed || !r.Available || r.Target != "223.5.5.5" {
		t.Fatalf("result = %+v", r)
	}
	if r.IdleMs != 20 || r.DownloadLoadedMs != 80 || r.DownloadDeltaMs != 60 {
		t.Fatalf("latency = %+v", r)
	}
	if r.DownloadGrade != "C" || r.UploadGrade != "C" || r.WorstGrade != "C" {
		t.Fatalf("grades = %+v", r)
	}
	if !r.SuggestSQM || r.Suggestion != "enable_sqm" || r.WorstDeltaMs != 60 {
		t.Fatalf("sqm = %+v", r)
	}
}
