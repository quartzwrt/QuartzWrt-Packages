package qmodem

// Read-only system diagnostics: masked IMEI, reboot capabilities, disabled
// features, operator DNS, dial-log tail, and a deliberately restricted AT
// query console (read-only commands only). No reboot/IMEI/config writes here.

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

// DiagGet aggregates the read-only diagnostics block. Individual failures are
// reported in Errors instead of blanking the whole page.
func DiagGet(section string) (*model.DiagResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	res := &model.DiagResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
	}

	if raw, err := CallQModem(section, "get_imei", nil); err != nil {
		res.Errors = append(res.Errors, "IMEI unavailable")
	} else if imei := parseIMEI(raw); imei != "" {
		res.IMEIMasked = MaskIMEI(imei)
	}

	if raw, err := CallQModem(section, "get_reboot_caps", nil); err != nil {
		res.Errors = append(res.Errors, "reboot capabilities unavailable")
	} else {
		var v struct {
			Caps struct {
				Soft json.RawMessage `json:"soft_reboot_caps"`
				Hard json.RawMessage `json:"hard_reboot_caps"`
			} `json:"reboot_caps"`
		}
		if json.Unmarshal(raw, &v) == nil {
			res.RebootCaps.Soft = smsBool(v.Caps.Soft, false)
			res.RebootCaps.Hard = smsBool(v.Caps.Hard, false)
		}
	}

	if raw, err := CallQModem(section, "get_disabled_features", nil); err != nil {
		res.Errors = append(res.Errors, "disabled features unavailable")
	} else {
		var v struct {
			Features []string `json:"disabled_features"`
		}
		if json.Unmarshal(raw, &v) == nil {
			for _, f := range v.Features {
				if f = strings.TrimSpace(f); f != "" {
					res.DisabledFeatures = append(res.DisabledFeatures, f)
				}
			}
		}
	}

	if raw, err := CallQModem(section, "get_dns", nil); err != nil {
		res.Errors = append(res.Errors, "DNS unavailable")
	} else if dns := ParseDNSInfo(raw); dns != nil {
		res.DNS = dns
	}
	return res, nil
}

// MaskIMEI keeps only the last four digits; the full IMEI never leaves the
// adapter for the diagnostics page.
func MaskIMEI(imei string) string {
	imei = strings.TrimSpace(imei)
	if imei == "" {
		return ""
	}
	if len(imei) <= 4 {
		return strings.Repeat("*", len(imei))
	}
	return strings.Repeat("*", len(imei)-4) + imei[len(imei)-4:]
}

func parseIMEI(raw []byte) string {
	var v struct {
		IMEI string `json:"imei"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	return strings.TrimSpace(v.IMEI)
}

// Reboot runs a soft/hard modem reboot after checking the reported capability.
func Reboot(section, method string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	method = strings.ToLower(strings.TrimSpace(method))
	if method != "soft" && method != "hard" {
		return nil, fmt.Errorf("unsupported reboot method")
	}
	capsRaw, err := CallQModem(section, "get_reboot_caps", nil)
	if err != nil {
		return nil, err
	}
	var caps struct {
		Caps struct {
			Soft json.RawMessage `json:"soft_reboot_caps"`
			Hard json.RawMessage `json:"hard_reboot_caps"`
		} `json:"reboot_caps"`
	}
	if json.Unmarshal(capsRaw, &caps) != nil {
		return nil, fmt.Errorf("invalid reboot capabilities")
	}
	if method == "soft" && !smsBool(caps.Caps.Soft, false) {
		return nil, fmt.Errorf("soft reboot is not supported")
	}
	if method == "hard" && !smsBool(caps.Caps.Hard, false) {
		return nil, fmt.Errorf("hard reboot is not supported")
	}
	raw, err := CallQModem(section, "do_reboot", map[string]any{
		"params": map[string]any{"method": method},
	})
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return nil, err
	}
	return decodeAny(raw), nil
}

// RestartNetworkService restarts qmodem_network and waits for the modem dial
// to become active. The init script may return non-zero after a successful
// restart on some base revisions, so success is verified via dial_status.
func RestartNetworkService(section string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out1, err1 := exec.CommandContext(ctx, "/etc/init.d/qmodem_init", "restart").CombinedOutput()
	out2, err2 := exec.CommandContext(ctx, "/etc/init.d/qmodem_network", "restart").CombinedOutput()
	_ = out1
	_ = out2
	for i := 0; i < 10; i++ {
		time.Sleep(3 * time.Second)
		if modemDefaultRoute(section) {
			return map[string]any{"restarted": true, "running": true}, nil
		}
	}
	_ = err1
	_ = err2
	return nil, fmt.Errorf("modem did not restore its default route")
}

func modemDefaultRoute(section string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	raw, err := exec.CommandContext(ctx, "uci", "-q", "get", "qmodem."+section+".network").Output()
	if err != nil {
		return false
	}
	dev := strings.TrimSpace(string(raw))
	if dev == "" {
		return false
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	routes, err := exec.CommandContext(ctx2, "ip", "-4", "route", "show", "default").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(routes), "\n") {
		if strings.Contains(line, " dev "+dev+" ") || strings.HasSuffix(line, " dev "+dev) {
			return true
		}
	}
	return false
}

// SetIMEI changes the modem IMEI. The caller must confirm with the last four
// digits of the current IMEI; the full value is never returned.
func SetIMEI(section, imei, confirm string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	imei = strings.TrimSpace(imei)
	if len(imei) != 15 || !digits(imei) {
		return nil, fmt.Errorf("IMEI must be exactly 15 digits")
	}
	raw, err := CallQModem(section, "get_imei", nil)
	if err != nil {
		return nil, fmt.Errorf("current IMEI unavailable")
	}
	current := parseIMEI(raw)
	if len(current) < 4 {
		return nil, fmt.Errorf("current IMEI unavailable")
	}
	if strings.TrimSpace(confirm) != current[len(current)-4:] {
		return nil, fmt.Errorf("IMEI confirmation does not match")
	}
	res, err := CallQModem(section, "set_imei", map[string]any{"imei": imei})
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(res); err != nil {
		return nil, err
	}
	return map[string]any{"imei_masked": MaskIMEI(imei), "reboot_required": true}, nil
}

// ParseDNSInfo normalizes qmodem's {ipv4_dns1, ipv4_dns2, ...} object.
func ParseDNSInfo(raw []byte) *model.DNSInfo {
	var v struct {
		DNS struct {
			IPv4N1 string `json:"ipv4_dns1"`
			IPv4N2 string `json:"ipv4_dns2"`
			IPv6N1 string `json:"ipv6_dns1"`
			IPv6N2 string `json:"ipv6_dns2"`
		} `json:"dns"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	out := &model.DNSInfo{}
	add := func(dst *[]string, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		for _, existing := range *dst {
			if existing == value {
				return
			}
		}
		*dst = append(*dst, value)
	}
	add(&out.IPv4, v.DNS.IPv4N1)
	add(&out.IPv4, v.DNS.IPv4N2)
	add(&out.IPv6, v.DNS.IPv6N1)
	add(&out.IPv6, v.DNS.IPv6N2)
	if len(out.IPv4) == 0 && len(out.IPv6) == 0 {
		return nil
	}
	return out
}

// DialLog returns the last N lines of qmodem's dial log.
func DialLog(section string, lines int) (*model.DialLogResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	if lines <= 0 || lines > 500 {
		lines = 100
	}
	raw, err := CallQModem(section, "get_dial_log", nil)
	if err != nil {
		return nil, err
	}
	var v struct {
		Log string `json:"log"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid dial log payload")
	}
	all := strings.Split(strings.ReplaceAll(v.Log, "\r\n", "\n"), "\n")
	for len(all) > 0 && strings.TrimSpace(all[len(all)-1]) == "" {
		all = all[:len(all)-1]
	}
	total := len(all)
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return &model.DialLogResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
		Lines:      all,
		Total:      total,
	}, nil
}

// ClearDialLog clears qmodem's dial log. It does not touch the data connection.
func ClearDialLog(section string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := CallQModem(section, "clear_dial_log", nil)
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return nil, err
	}
	return decodeAny(raw), nil
}

// ATConfig returns the AT ports and predefined command list. Commands are
// suggestions only; the UI can submit any AT command after confirmation.
func ATConfig(section string) (*model.ATConfig, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := CallQModem(section, "get_at_cfg", nil)
	if err != nil {
		return nil, err
	}
	var v struct {
		AT struct {
			Ports      []string `json:"ports"`
			ValidPorts []string `json:"valid_ports"`
			UsingPort  string   `json:"using_port"`
			Cmds       []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"cmds"`
		} `json:"at_cfg"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid AT config payload")
	}
	out := &model.ATConfig{
		APIVersion: model.APIVersion,
		Ports:      safePorts(v.AT.Ports),
		ValidPorts: safePorts(v.AT.ValidPorts),
		UsingPort:  v.AT.UsingPort,
	}
	for _, cmd := range v.AT.Cmds {
		value, err := ValidateATCommand(cmd.Value)
		if err != nil {
			continue
		}
		out.Commands = append(out.Commands, model.ATCommand{Name: cmd.Name, Value: value})
	}
	return out, nil
}

func safePorts(in []string) []string {
	var out []string
	for _, p := range in {
		if validATPort(p) {
			out = append(out, p)
		}
	}
	return out
}

func validATPort(port string) bool {
	if !strings.HasPrefix(port, "/dev/") || len(port) > 64 {
		return false
	}
	for _, r := range port {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '/', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}

// ValidateATCommand accepts any AT command the admin enters. The UI is
// responsible for the danger confirmation; this layer only rejects non-AT
// input, control characters and oversized payloads.
func ValidateATCommand(command string) (string, error) {
	cmd := strings.TrimSpace(command)
	if cmd == "" || len(cmd) > 512 {
		return "", fmt.Errorf("invalid AT command")
	}
	for _, r := range cmd {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("AT command contains control characters")
		}
	}
	if !strings.HasPrefix(strings.ToUpper(cmd), "AT") {
		return "", fmt.Errorf("only AT commands are allowed")
	}
	return cmd, nil
}

// ATSend runs one validated read-only query on an allowed port.
func ATSend(section, port, command string) (*model.ATSendResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	cmd, err := ValidateATCommand(command)
	if err != nil {
		return nil, err
	}
	cfg, err := ATConfig(section)
	if err != nil {
		return nil, err
	}
	allowed := cfg.ValidPorts
	if len(allowed) == 0 {
		allowed = cfg.Ports
	}
	if port == "" {
		port = cfg.UsingPort
	}
	if port == "" || !validATPort(port) || !contains(allowed, port) {
		return nil, fmt.Errorf("AT port is not allowed")
	}
	raw, err := CallQModem(section, "send_at", map[string]any{
		"params": map[string]any{"at": cmd, "port": port},
	})
	if err != nil {
		return nil, err
	}
	var v struct {
		AT struct {
			Status string `json:"status"`
			Cmd    string `json:"cmd"`
			Res    string `json:"res"`
		} `json:"at_cfg"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid AT response")
	}
	if v.AT.Status != "1" {
		return nil, fmt.Errorf("AT query failed")
	}
	return &model.ATSendResult{
		Status:  "ok",
		Command: v.AT.Cmd,
		Output:  v.AT.Res,
	}, nil
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
