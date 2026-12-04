// Package wifi 提供无线信道扫描（iwinfo ubus）。
//
// 只读但会触发一次射频扫描；App 必须用户点按才调用。设备名白名单字符集，
// 输出按信号强度排序，最多 100 个。
package wifi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Security struct {
	Enabled        bool     `json:"enabled"`
	WPA            []int    `json:"wpa,omitempty"`
	Authentication []string `json:"authentication,omitempty"`
	Ciphers        []string `json:"ciphers,omitempty"`
}

type Cell struct {
	SSID       string   `json:"ssid"`
	BSSID      string   `json:"bssid"`
	Mode       string   `json:"mode"`
	Band       int      `json:"band"`
	Channel    int      `json:"channel"`
	MHz        int      `json:"mhz"`
	Signal     int      `json:"signal"`
	Quality    int      `json:"quality"`
	QualityMax int      `json:"quality_max"`
	WidthMHz   int      `json:"width_mhz,omitempty"`
	Security   Security `json:"security"`
}

type Result struct {
	Device string `json:"device"`
	Count  int    `json:"count"`
	Cells  []Cell `json:"cells"`
}

type Client struct {
	run func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func stat(p string) (os.FileInfo, error) { return os.Stat(p) }

func New() *Client { return &Client{run: execRun} }

func execRun(ctx context.Context, name string, args ...string) ([]byte, error) {
	p, err := exec.LookPath(name)
	if err != nil {
		for _, dir := range []string{"/bin", "/usr/bin", "/usr/sbin", "/sbin"} {
			c := dir + "/" + name
			if st, e := stat(c); e == nil && !st.IsDir() {
				p, err = c, nil
				break
			}
		}
	}
	if err != nil || p == "" {
		return nil, fmt.Errorf("executable not found: %s", name)
	}
	out, err := exec.CommandContext(ctx, p, args...).CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %v: %w", name, args, err)
	}
	return out, nil
}

var devRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)

func (c *Client) devices(ctx context.Context) ([]string, error) {
	out, err := c.ubus(ctx, "devices", nil)
	if err != nil {
		return nil, err
	}
	var v struct {
		Devices []string `json:"devices"`
	}
	if err := json.Unmarshal(out, &v); err != nil {
		return nil, fmt.Errorf("parse devices: %w", err)
	}
	return v.Devices, nil
}

func (c *Client) Scan(ctx context.Context, device string) (Result, error) {
	if device == "" {
		devs, err := c.devices(ctx)
		if err != nil {
			return Result{}, err
		}
		if len(devs) == 0 {
			return Result{}, fmt.Errorf("no wireless device")
		}
		device = devs[0]
	}
	if !devRe.MatchString(device) {
		return Result{}, fmt.Errorf("invalid device")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := c.ubus(ctx, "scan", map[string]string{"device": device})
	if err != nil {
		return Result{}, err
	}
	var raw struct {
		Results []struct {
			SSID         string         `json:"ssid"`
			BSSID        string         `json:"bssid"`
			Mode         string         `json:"mode"`
			Band         int            `json:"band"`
			Channel      int            `json:"channel"`
			MHz          int            `json:"mhz"`
			Signal       int            `json:"signal"`
			Quality      int            `json:"quality"`
			QualityMax   int            `json:"quality_max"`
			Encryption   map[string]any `json:"encryption"`
			HTOperation  map[string]any `json:"ht_operation"`
			VHTOperation map[string]any `json:"vht_operation"`
		} `json:"results"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return Result{}, fmt.Errorf("parse scan: %w", err)
	}
	cells := make([]Cell, 0, len(raw.Results))
	for _, r := range raw.Results {
		width := intField(rawMap(r.VHTOperation), "channel_width")
		if width == 0 {
			width = intField(rawMap(r.HTOperation), "channel_width")
		}
		if width == 2040 {
			width = 40
		}
		cells = append(cells, Cell{
			SSID:       strings.TrimSpace(r.SSID),
			BSSID:      r.BSSID,
			Mode:       r.Mode,
			Band:       r.Band,
			Channel:    r.Channel,
			MHz:        r.MHz,
			Signal:     r.Signal,
			Quality:    r.Quality,
			QualityMax: r.QualityMax,
			WidthMHz:   width,
			Security: Security{
				Enabled:        boolField(r.Encryption, "enabled"),
				WPA:            intList(r.Encryption["wpa"]),
				Authentication: strList(r.Encryption["authentication"]),
				Ciphers:        strList(r.Encryption["ciphers"]),
			},
		})
	}
	sort.Slice(cells, func(i, j int) bool { return cells[i].Signal > cells[j].Signal })
	if len(cells) > 100 {
		cells = cells[:100]
	}
	return Result{Device: device, Count: len(cells), Cells: cells}, nil
}

func (c *Client) ubus(ctx context.Context, method string, args any) ([]byte, error) {
	if args == nil {
		args = map[string]any{}
	}
	b, _ := json.Marshal(args)
	out, err := c.run(ctx, "ubus", "call", "iwinfo", method, string(b))
	if err != nil {
		return out, fmt.Errorf("ubus iwinfo %s: %w", method, err)
	}
	return out, nil
}

func rawMap(m map[string]any) map[string]any { return m }

func intField(m map[string]any, key string) int {
	if v, ok := m[key].(float64); ok {
		return int(v)
	}
	return 0
}

func boolField(m map[string]any, key string) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}

func intList(v any) []int {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]int, 0, len(arr))
	for _, it := range arr {
		if n, ok := it.(float64); ok {
			out = append(out, int(n))
		}
	}
	return out
}

func strList(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, it := range arr {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
