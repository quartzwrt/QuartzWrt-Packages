package qmodem

// Write-side qmodem calls (dial, network preference, band lock). Every
// operation is whitelisted, validated before execution, and invoked through
// `ubus call qmodem` with a bounded timeout. The adapter never shells out
// with user-controlled method names or unquoted arguments.

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const actionTimeout = 45 * time.Second

var dialMethods = map[string]string{
	"dial":   "modem_dial",
	"hang":   "modem_hang",
	"redial": "modem_redial",
}

// CallQModem invokes one qmodem ubus method with config_section plus args.
func CallQModem(section, method string, args map[string]any) ([]byte, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	payload := map[string]any{"config_section": section}
	for k, v := range args {
		payload[k] = v
	}
	return callQModemPayload(method, payload)
}

// CallQModemGlobal invokes a qmodem method that does not take a modem section
// (scan_*, get_available_devices, get_usb_devices, get_pcie_devices).
func CallQModemGlobal(method string, args map[string]any) ([]byte, error) {
	payload := map[string]any{}
	for k, v := range args {
		payload[k] = v
	}
	return callQModemPayload(method, payload)
}

func callQModemPayload(method string, payload map[string]any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request")
	}
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ubus", "call", "qmodem", method, string(body)).Output()
	if err != nil {
		return nil, fmt.Errorf("qmodem %s failed", method)
	}
	return out, nil
}

// GetNetworkPreferState returns the active and supported preference lists.
func GetNetworkPreferState(section string) (active, options []string, err error) {
	raw, err := CallQModem(section, "get_network_prefer", nil)
	if err != nil {
		return nil, nil, err
	}
	active, options = ParseNetworkPreferState(raw)
	if len(options) == 0 {
		return nil, nil, fmt.Errorf("no network preference reported")
	}
	return active, options, nil
}

// SetNetworkPrefer applies a validated preference list.
func SetNetworkPrefer(section string, prefer []string) ([]string, error) {
	prefer, err := ValidateNetworkPrefer(prefer)
	if err != nil {
		return nil, err
	}
	if modemPlatform(section) == "mediatek" && contains(prefer, "3G") {
		return nil, fmt.Errorf("this modem has no 3G radio")
	}
	// qmodem's Fibocom script has two incompatible shell paths: an array
	// (all modes) becomes AT+GTACT=20, while a JSON string preserves the
	// subset but fails for 4G+5G with an ERROR. Use the array only for the
	// full set; otherwise send the string so single-mode changes work and
	// unsupported combinations fail loudly instead of silently no-oping.
	var params any = prefer
	if !(len(prefer) == 3 && contains(prefer, "3G") && contains(prefer, "4G") && contains(prefer, "5G")) {
		preferJSON, _ := json.Marshal(prefer)
		params = string(preferJSON)
	}
	raw, err := CallQModem(section, "set_network_prefer", map[string]any{"params": params})
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return nil, err
	}
	return prefer, nil
}

// SetLockband applies one band class. Empty bands means unlock/all.
func SetLockband(section, class string, bands []string) (string, []string, error) {
	class, bands, err := ValidateLockband(class, bands)
	if err != nil {
		return "", nil, err
	}
	if strings.EqualFold(class, "UMTS") && modemPlatform(section) == "mediatek" {
		return "", nil, fmt.Errorf("this modem has no UMTS radio")
	}
	params := map[string]any{
		"band_class": class,
		"lock_band":  strings.Join(bands, ","),
	}
	raw, err := CallQModem(section, "set_lockband", map[string]any{"params": params})
	if err != nil {
		return "", nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return "", nil, err
	}
	var res struct {
		Result struct {
			SetLockband string `json:"set_lockband"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &res) == nil && strings.Contains(strings.ToUpper(res.Result.SetLockband), "ERROR") {
		return "", nil, fmt.Errorf("modem rejected the band lock")
	}
	return class, bands, nil
}

// DialAction runs modem_dial / modem_hang / modem_redial.
func DialAction(section, action string) (any, error) {
	method, ok := dialMethods[action]
	if !ok {
		return nil, fmt.Errorf("unsupported dial action")
	}
	raw, err := CallQModem(section, method, nil)
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return nil, err
	}
	return decodeAny(raw), nil
}

// checkQModemResult treats explicit success=false or an ERROR status as a
// failure; many vendor scripts return an empty object on success.
func checkQModemResult(raw []byte) error {
	var v struct {
		Result struct {
			Success json.RawMessage `json:"success"`
			Status  string          `json:"status"`
		} `json:"result"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &v) != nil {
		// Some methods return a bare boolean/string; don't reject those.
		return nil
	}
	if v.Error != "" {
		return fmt.Errorf("qmodem reported an error")
	}
	if len(v.Result.Success) > 0 {
		if b, ok := jsonBool(v.Result.Success); ok && !b {
			status := strings.TrimSpace(v.Result.Status)
			if status == "" {
				status = "operation failed"
			}
			return fmt.Errorf("%s", status)
		}
	}
	if strings.Contains(strings.ToUpper(v.Result.Status), "ERROR") {
		return fmt.Errorf("qmodem reported an error")
	}
	return nil
}

func decodeAny(raw []byte) any {
	var v any
	if json.Unmarshal(raw, &v) == nil {
		return v
	}
	return strings.TrimSpace(string(raw))
}
