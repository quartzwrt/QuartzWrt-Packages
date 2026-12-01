package qmodem

// SIM slot switching and modem inventory/scan control.
//
// set_sim_slot is disruptive: qmodem switches the modem's SIM and immediately
// redials. The UI must warn and confirm. Modem removal deletes a UCI section
// and stops its instance; never call it on the only live modem without an
// explicit admin decision.

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

// SIMSwitchInfo returns the supported slots and current 0-based slot.
func SIMSwitchInfo(section string) (*model.SIMSwitchResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	capsRaw, err := CallQModem(section, "get_sim_switch_capabilities", nil)
	if err != nil {
		return nil, err
	}
	slotRaw, err := CallQModem(section, "get_sim_slot", nil)
	if err != nil {
		return nil, err
	}
	info := ParseSIMSwitch(capsRaw, slotRaw)
	info.ModemID = section
	return info, nil
}

// ParseSIMSwitch normalizes supportSwitch/simSlots and the current slot.
func ParseSIMSwitch(capsRaw, slotRaw []byte) *model.SIMSwitchResult {
	out := &model.SIMSwitchResult{APIVersion: model.APIVersion}
	var caps struct {
		Support json.RawMessage `json:"supportSwitch"`
		Slots   []string        `json:"simSlots"`
	}
	if json.Unmarshal(capsRaw, &caps) == nil {
		out.Supported = smsBool(caps.Support, false)
		for _, s := range caps.Slots {
			if s = strings.TrimSpace(s); s != "" {
				out.Slots = append(out.Slots, s)
			}
		}
	}
	var slot struct {
		Slot string `json:"sim_slot"`
	}
	if json.Unmarshal(slotRaw, &slot) == nil {
		out.Current = strings.TrimSpace(slot.Slot)
	}
	return out
}

// SetSIMSlot switches the SIM slot and lets qmodem redial. The caller must
// confirm; this can interrupt connectivity.
func SetSIMSlot(section, slot string) (any, error) {
	info, err := SIMSwitchInfo(section)
	if err != nil {
		return nil, err
	}
	if !info.Supported {
		return nil, fmt.Errorf("SIM slot switching is not supported")
	}
	slot = strings.TrimSpace(slot)
	found := false
	for _, s := range info.Slots {
		if s == slot {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("unsupported SIM slot")
	}
	raw, err := CallQModem(section, "set_sim_slot", map[string]any{"slot": slot})
	if err != nil {
		return nil, err
	}
	var res struct {
		Success json.RawMessage `json:"success"`
		Redial  string          `json:"redial"`
	}
	if json.Unmarshal(raw, &res) != nil {
		return nil, fmt.Errorf("invalid SIM switch response")
	}
	if ok, known := jsonBool(res.Success); known && !ok {
		return nil, fmt.Errorf("SIM switch failed")
	}
	return map[string]any{"slot": slot, "redial": res.Redial, "previous": info.Current}, nil
}

// AvailableDevices lists devices known to qmodem's scanner.
func AvailableDevices() ([]model.ModemDevice, error) {
	raw, err := CallQModemGlobal("get_available_devices", nil)
	if err != nil {
		return nil, err
	}
	return ParseAvailableDevices(raw), nil
}

// ParseAvailableDevices handles qmodem's object keyed by device id.
func ParseAvailableDevices(raw []byte) []model.ModemDevice {
	var v struct {
		Devices map[string]struct {
			Label string `json:"label"`
			Type  string `json:"type"`
			Path  string `json:"path"`
		} `json:"devices"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	out := make([]model.ModemDevice, 0, len(v.Devices))
	for id, d := range v.Devices {
		out = append(out, model.ModemDevice{
			ID:    id,
			Label: d.Label,
			Type:  d.Type,
			Path:  d.Path,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// ScanModems queues a qmodem scan. Scans can add/remove modem instances, so
// the UI treats this as an explicit admin action.
func ScanModems(kind string) (*model.ModemScanResult, error) {
	method := ""
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "all":
		method = "scan_all"
	case "usb":
		method = "scan_usb"
	case "pcie":
		method = "scan_pcie"
	default:
		return nil, fmt.Errorf("unsupported scan type")
	}
	raw, err := CallQModemGlobal(method, nil)
	if err != nil {
		return nil, err
	}
	var v struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Output  string `json:"output"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid scan response")
	}
	res := &model.ModemScanResult{Code: v.Code, Message: v.Message, Output: v.Output}
	if v.Code != 0 {
		msg := strings.TrimSpace(v.Message)
		if msg == "" {
			msg = "scan failed"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return res, nil
}

// RemoveModem deletes one qmodem modem-device section and stops its instance.
func RemoveModem(section string) (any, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	raw, err := CallQModem(section, "remove_modem", nil)
	if err != nil {
		return nil, err
	}
	if err := checkQModemResult(raw); err != nil {
		return nil, err
	}
	return map[string]any{"removed": section, "updated": time.Now().Unix()}, nil
}
