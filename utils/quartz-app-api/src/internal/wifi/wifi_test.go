package wifi

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const scanJSON = `{"results":[
{"ssid":"weak","bssid":"aa:bb:cc:dd:ee:01","mode":"Master","band":2,"channel":11,"mhz":2462,"signal":-75,"quality":30,"quality_max":70,"encryption":{"enabled":true,"wpa":[2],"authentication":["psk"],"ciphers":["ccmp"]},"ht_operation":{"channel_width":2040}},
{"ssid":"strong","bssid":"aa:bb:cc:dd:ee:02","mode":"Master","band":1,"channel":36,"mhz":5180,"signal":-45,"quality":70,"quality_max":70,"encryption":{"enabled":false},"vht_operation":{"channel_width":80}}
]}`

func TestScan(t *testing.T) {
	var calls [][]string
	c := &Client{run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		calls = append(calls, append([]string{name}, args...))
		if strings.Contains(strings.Join(args, " "), "devices") {
			return []byte(`{"devices":["phy0-ap0"]}`), nil
		}
		return []byte(scanJSON), nil
	}}
	r, err := c.Scan(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Device != "phy0-ap0" || r.Count != 2 {
		t.Fatalf("result = %+v", r)
	}
	if r.Cells[0].SSID != "strong" || r.Cells[0].Signal != -45 {
		t.Fatalf("not sorted by signal: %+v", r.Cells)
	}
	if r.Cells[0].WidthMHz != 80 || r.Cells[1].WidthMHz != 40 {
		t.Fatalf("width = %d/%d", r.Cells[0].WidthMHz, r.Cells[1].WidthMHz)
	}
	if r.Cells[1].Security.Authentication[0] != "psk" {
		t.Fatalf("security = %+v", r.Cells[1].Security)
	}
	if len(calls) != 2 || !strings.Contains(strings.Join(calls[1], " "), "phy0-ap0") {
		t.Fatalf("calls = %v", calls)
	}
}

func TestScanRejectsBadDevice(t *testing.T) {
	c := &Client{run: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, fmt.Errorf("should not run")
	}}
	if _, err := c.Scan(context.Background(), "phy0;reboot"); err == nil {
		t.Fatal("bad device should fail")
	}
}
