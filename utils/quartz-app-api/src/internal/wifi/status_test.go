package wifi

import (
	"context"
	"strings"
	"testing"
)

const info5G = `{"phy":"phy1","ssid":"Home","bssid":"20:9C:24:9C:01:A7","mode":"Master","channel":36,"frequency":5180,"txpower":30,"quality":65,"quality_max":70,"signal":45,"noise":-92,"bitrate":1921500,"htmode":"HE160","hwmode":"ax","encryption":{"enabled":true},"hardware":{"name":"MediaTek MT7916AN"}}`
const info24 = `{"phy":"phy0","ssid":"Home-2.4G","mode":"Master","channel":1,"frequency":2412,"txpower":17,"htmode":"HE20","encryption":{"enabled":true},"hardware":{"name":"MediaTek MT7916AN"}}`

func TestStatus(t *testing.T) {
	c := &Client{run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, " devices"):
			return []byte(`{"devices":["phy1-ap0","phy0-ap0"]}`), nil
		case strings.Contains(joined, `"phy1-ap0"`):
			if strings.Contains(joined, "assoclist") {
				return []byte(`{"results":[{"mac":"aa:bb:cc:dd:ee:ff"},{"mac":"aa:bb:cc:dd:ee:00"}]}`), nil
			}
			return []byte(info5G), nil
		case strings.Contains(joined, `"phy0-ap0"`):
			if strings.Contains(joined, "assoclist") {
				return []byte(`{"results":[{"mac":"aa:bb:cc:dd:ee:11"}]}`), nil
			}
			return []byte(info24), nil
		}
		return []byte(`{}`), nil
	}}
	r := c.Status(context.Background())
	if !r.Available || r.Count != 2 || r.Clients != 3 {
		t.Fatalf("result = %+v", r)
	}
	a, b := r.Interfaces[0], r.Interfaces[1]
	if a.Name != "phy1-ap0" || a.Band != "5g" || a.WidthMHz != 160 || a.Clients != 2 || a.Hardware != "MediaTek MT7916AN" {
		t.Fatalf("5g iface = %+v", a)
	}
	if b.Name != "phy0-ap0" || b.Band != "2g" || b.WidthMHz != 20 || b.Clients != 1 {
		t.Fatalf("2.4g iface = %+v", b)
	}
}

func TestStatusPartialFailure(t *testing.T) {
	c := &Client{run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, " devices") {
			return []byte(`{"devices":["phy1-ap0","phy9-ap0"]}`), nil
		}
		if strings.Contains(joined, "phy9-ap0") {
			return []byte("not found"), nil
		}
		if strings.Contains(joined, "assoclist") {
			return []byte(`{"results":[]}`), nil
		}
		return []byte(info5G), nil
	}}
	r := c.Status(context.Background())
	if !r.Available || r.Count != 1 || len(r.Errors) != 1 {
		t.Fatalf("partial = %+v", r)
	}
}

func TestStatusNoDevices(t *testing.T) {
	c := &Client{run: func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, context.DeadlineExceeded
	}}
	r := c.Status(context.Background())
	if r.Available || len(r.Errors) == 0 {
		t.Fatalf("unavailable = %+v", r)
	}
}
