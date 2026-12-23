// Package qmodem production adapters: ubus/uci/sysfs/daemon-snapshot access.
package qmodem

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

const (
	// 冷缓存（qmodem 10s TTL）时 base_info 在 FM350 上实测 0.7-1.2s，
	// 页面快照与 Dashboard/App 并发时再加锁等待，2s 偏紧。
	callTimeout   = 3 * time.Second
	uciTimeout    = 3 * time.Second
	netifdTimeout = 1 * time.Second
)

// Call runs `ubus call qmodem <method> {"config_section":"<section>"}`.
func Call(method, section string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	args := fmt.Sprintf(`{"config_section":%q}`, section)
	out, err := exec.CommandContext(ctx, "ubus", "call", "qmodem", method, args).Output()
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Sections runs `uci -q show qmodem` and parses enabled modem-device rows.
func Sections() []model.ModemSummary {
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "uci", "-q", "show", "qmodem").Output()
	if err != nil {
		return nil
	}
	return ParseSections(string(out))
}

// USBSpeed resolves the qmodem UCI path and reads sysfs speed/version.
func USBSpeed(section string) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "uci", "-q", "get", "qmodem."+section+".path").Output()
	if err != nil {
		return 0, ""
	}
	return USBSpeedFromSysfs(strings.TrimSpace(string(out)))
}

// Network reads the qmodem UCI network option (netifd interface name).
func Network(section string) string {
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "uci", "-q", "get", "qmodem."+section+".network").Output()
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(out))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return ""
		}
	}
	return name
}

// modemPlatform reads the qmodem UCI platform option (fibocom FM350 is
// "mediatek"; FM150/Quectel are "qualcomm"). Vendor scripts and the UI use
// it to hide unsupported band/RAT classes.
func modemPlatform(section string) string {
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "uci", "-q", "get", "qmodem."+section+".platform").Output()
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(string(out)))
}

// IPv4 asks netifd for the interface's first IPv4 address. qmodem's Fibocom
// network_info does not expose an address, so this is the stable fallback.
// netifd names the interface after the UCI section on current qmodem (8_1),
// while older/other releases use the network option (wwan0); try both.
func IPv4(section, network string) string {
	for _, name := range []string{section, network} {
		if name == "" {
			continue
		}
		valid := true
		for _, r := range name {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
			default:
				valid = false
			}
		}
		if !valid {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), netifdTimeout)
		out, err := exec.CommandContext(ctx, "ubus", "call", "network.interface."+name, "status").Output()
		cancel()
		if err == nil {
			if ip := ParseInterfaceIPv4(out); ip != "" {
				return ip
			}
		}
	}
	return ""
}

// ParseInterfaceIPv4 extracts the first ipv4-address from netifd status.
func ParseInterfaceIPv4(raw []byte) string {
	var v struct {
		Up          bool `json:"up"`
		IPv4Address []struct {
			Address string `json:"address"`
			Mask    int    `json:"mask"`
		} `json:"ipv4-address"`
	}
	if json.Unmarshal(raw, &v) != nil || !v.Up || len(v.IPv4Address) == 0 {
		return ""
	}
	addr := strings.TrimSpace(v.IPv4Address[0].Address)
	if i := strings.IndexByte(addr, '/'); i >= 0 {
		addr = addr[:i]
	}
	return addr
}

// Series reads the RSRP ring seeded by quartz-daemon, if present. It is a
// best-effort read: missing/broken snapshots simply yield nil.
func Series(section string) *model.Series {
	for _, path := range []string{"/var/run/quartz/status.json", "/tmp/run/quartz/status.json"} {
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 || len(raw) > 1<<20 {
			continue
		}
		var v struct {
			Cellular struct {
				Modems []struct {
					ID     string `json:"id"`
					Signal *struct {
						Series *struct {
							Step int     `json:"step"`
							RSRP []int64 `json:"rsrp"`
						} `json:"series"`
					} `json:"signal"`
				} `json:"modems"`
			} `json:"cellular"`
		}
		if json.Unmarshal(raw, &v) != nil {
			continue
		}
		for _, m := range v.Cellular.Modems {
			if m.ID != section || m.Signal == nil || m.Signal.Series == nil {
				continue
			}
			s := &model.Series{Step: m.Signal.Series.Step, RSRP: m.Signal.Series.RSRP}
			if s.Step <= 0 {
				s.Step = 10
			}
			if len(s.RSRP) > 60 {
				s.RSRP = s.RSRP[len(s.RSRP)-60:]
			}
			return s
		}
	}
	return nil
}

// NewCollector returns the production collector.
func NewCollector() *Collector {
	return &Collector{
		Fetch:    Call,
		Sections: Sections,
		USBSpeed: USBSpeed,
		Series:   Series,
		Network:  Network,
		IPv4:     IPv4,
		Rate:     NetRate,
	}
}
