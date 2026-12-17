// 无线运行态摘要（ubus iwinfo info / assoclist；只读、不触发扫描）。
package wifi

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

type IfaceStatus struct {
	Name        string `json:"name"`
	PHY         string `json:"phy,omitempty"`
	SSID        string `json:"ssid,omitempty"`
	BSSID       string `json:"bssid,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Band        string `json:"band,omitempty"`
	Channel     int    `json:"channel"`
	Frequency   int    `json:"frequency,omitempty"`
	HTMode      string `json:"htmode,omitempty"`
	WidthMHz    int    `json:"width_mhz,omitempty"`
	TxPower     int    `json:"txpower,omitempty"`
	Country     string `json:"country,omitempty"`
	Quality     int    `json:"quality,omitempty"`
	QualityMax  int    `json:"quality_max,omitempty"`
	Signal      int    `json:"signal,omitempty"`
	Noise       int    `json:"noise,omitempty"`
	BitrateKbps int    `json:"bitrate_kbps,omitempty"`
	HWMode      string `json:"hwmode,omitempty"`
	Hardware    string `json:"hardware,omitempty"`
	Encryption  bool   `json:"encryption"`
	Clients     int    `json:"clients"`
}

type StatusResult struct {
	Available  bool          `json:"available"`
	Updated    int64         `json:"updated"`
	Count      int           `json:"count"`
	Clients    int           `json:"clients"`
	Interfaces []IfaceStatus `json:"interfaces"`
	Errors     []string      `json:"errors,omitempty"`
}

var widthRe = regexp.MustCompile(`(20|40|80|160|320)$`)

func bandOfFreq(mhz int) string {
	switch {
	case mhz >= 2400 && mhz < 2500:
		return "2g"
	case mhz >= 4900 && mhz < 5925:
		return "5g"
	case mhz >= 5925 && mhz < 7125:
		return "6g"
	default:
		return ""
	}
}

func widthOfHTMode(htmode string) int {
	m := widthRe.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(htmode)))
	if m == nil {
		return 0
	}
	n := 0
	for _, r := range m[1] {
		n = n*10 + int(r-'0')
	}
	return n
}

func (c *Client) ifaceStatus(ctx context.Context, dev string) (IfaceStatus, error) {
	st := IfaceStatus{Name: dev}
	out, err := c.ubus(ctx, "info", map[string]string{"device": dev})
	if err != nil {
		return st, err
	}
	var raw struct {
		PHY        string `json:"phy"`
		SSID       string `json:"ssid"`
		BSSID      string `json:"bssid"`
		Mode       string `json:"mode"`
		Channel    int    `json:"channel"`
		Frequency  int    `json:"frequency"`
		TxPower    int    `json:"txpower"`
		Country    string `json:"country"`
		Quality    int    `json:"quality"`
		QualityMax int    `json:"quality_max"`
		Signal     int    `json:"signal"`
		Noise      int    `json:"noise"`
		Bitrate    int    `json:"bitrate"`
		HTMode     string `json:"htmode"`
		HWMode     string `json:"hwmode"`
		Encryption struct {
			Enabled bool `json:"enabled"`
		} `json:"encryption"`
		Hardware struct {
			Name string `json:"name"`
		} `json:"hardware"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return st, fmt.Errorf("parse iwinfo info %s: %w", dev, err)
	}
	st.PHY = raw.PHY
	st.SSID = strings.TrimSpace(raw.SSID)
	st.BSSID = raw.BSSID
	st.Mode = raw.Mode
	st.Channel = raw.Channel
	st.Frequency = raw.Frequency
	st.Band = bandOfFreq(raw.Frequency)
	st.HTMode = raw.HTMode
	st.WidthMHz = widthOfHTMode(raw.HTMode)
	st.TxPower = raw.TxPower
	st.Country = raw.Country
	st.Quality = raw.Quality
	st.QualityMax = raw.QualityMax
	st.Signal = raw.Signal
	st.Noise = raw.Noise
	st.BitrateKbps = raw.Bitrate
	st.HWMode = raw.HWMode
	st.Hardware = raw.Hardware.Name
	st.Encryption = raw.Encryption.Enabled

	if out, err := c.ubus(ctx, "assoclist", map[string]string{"device": dev}); err == nil {
		var assoc struct {
			Results []json.RawMessage `json:"results"`
		}
		if json.Unmarshal(out, &assoc) == nil {
			st.Clients = len(assoc.Results)
		}
	}
	return st, nil
}

// Status 读取所有无线接口的运行态（iwinfo）；单接口失败不拖垮整体。
func (c *Client) Status(ctx context.Context) StatusResult {
	res := StatusResult{Updated: time.Now().Unix()}
	devs, err := c.devices(ctx)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		return res
	}
	if len(devs) == 0 {
		res.Errors = append(res.Errors, "no wireless device")
		return res
	}
	if len(devs) > 16 {
		devs = devs[:16]
	}
	for _, dev := range devs {
		if !devRe.MatchString(dev) {
			continue
		}
		st, err := c.ifaceStatus(ctx, dev)
		if err != nil {
			res.Errors = append(res.Errors, err.Error())
			continue
		}
		res.Interfaces = append(res.Interfaces, st)
		res.Clients += st.Clients
	}
	res.Count = len(res.Interfaces)
	res.Available = res.Count > 0
	return res
}
