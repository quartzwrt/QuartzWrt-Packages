// quartz-modem-api is a rpcd exec plugin exposing a stable, normalized modem
// contract to LuCI. See docs/DESIGN.md in luci-app-quartzmodem and the package
// README for the method list.
//
// rpcd exec protocol:
//
//	quartz-modem-api list           → stdout method table JSON
//	quartz-modem-api call <method>  → stdin JSON args, stdout one JSON object
//
// stdout must stay pure JSON; diagnostics go to stderr/logd.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
	"github.com/quartzwrt/quartz-modem-api/internal/qmodem"
)

var (
	version = "dev"
	release = "1"
)

type envelope struct {
	OK    bool         `json:"ok"`
	Data  interface{}  `json:"data,omitempty"`
	Error *model.Error `json:"error,omitempty"`
}

func main() {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Printf("quartz-modem-api %s-%s\n", version, release)
			return
		case "list":
			emit(methodList())
			return
		case "call":
			if len(os.Args) < 3 {
				emit(errEnvelope("bad_request", "missing method", ""))
				return
			}
			emit(dispatch(os.Args[2], readArgs()))
			return
		}
	}
	fmt.Fprintln(os.Stderr, "usage: quartz-modem-api list | call <method> | --version")
	os.Exit(1)
}

func methodList() map[string]any {
	return map[string]any{
		"info":             map[string]any{},
		"snapshot":         map[string]any{"modem": "string"},
		"signal":           map[string]any{"modem": "string"},
		"neighbor_get":     map[string]any{"modem": "string"},
		"cell_lock_set":    map[string]any{"modem": "string", "rat": "string", "pci": "string", "arfcn": "string", "band": "string", "scs": "string", "boot_hook": "Boolean"},
		"cell_unlock":      map[string]any{"modem": "string"},
		"config_get":       map[string]any{"modem": "string"},
		"config_set":       map[string]any{"modem": "string", "config": "object"},
		"dial":             map[string]any{"modem": "string", "action": "string"},
		"network_set":      map[string]any{"modem": "string", "prefer": "array"},
		"lockband_get":     map[string]any{"modem": "string"},
		"lockband_set":     map[string]any{"modem": "string", "class": "string", "bands": "array"},
		"sms_list":         map[string]any{"modem": "string", "limit": "integer", "offset": "integer"},
		"sms_sync":         map[string]any{"modem": "string"},
		"sms_send":         map[string]any{"modem": "string", "recipient": "string", "content": "string", "conversation_contact": "string"},
		"sms_delete":       map[string]any{"modem": "string", "ids": "array"},
		"sms_mark_read":    map[string]any{"modem": "string", "ids": "array"},
		"sms_storage_get":  map[string]any{"modem": "string"},
		"sms_config_get":   map[string]any{"modem": "string"},
		"sms_modems":       map[string]any{},
		"diag_get":         map[string]any{"modem": "string"},
		"dial_log":         map[string]any{"modem": "string", "lines": "integer"},
		"dial_log_clear":   map[string]any{"modem": "string"},
		"at_cfg":           map[string]any{"modem": "string"},
		"at_send":          map[string]any{"modem": "string", "port": "string", "command": "string"},
		"reboot":           map[string]any{"modem": "string", "method": "string"},
		"imei_set":         map[string]any{"modem": "string", "imei": "string", "confirm": "string"},
		"network_restart":  map[string]any{"modem": "string"},
		"sim_slots":        map[string]any{"modem": "string"},
		"sim_set_slot":     map[string]any{"modem": "string", "slot": "string"},
		"modems_available": map[string]any{},
		"modems_scan":      map[string]any{"type": "string"},
		"modem_remove":     map[string]any{"modem": "string"},
	}
}

func dispatch(method string, args map[string]any) any {
	collector := qmodem.NewCollector()
	switch method {
	case "info":
		return envelope{OK: true, Data: collector.Info()}
	case "snapshot":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		snap, err := collector.Snapshot(section)
		if err != nil {
			return errEnvelope("not_found", err.Error(), section)
		}
		return envelope{OK: true, Data: snap}
	case "signal":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		sig, err := collector.Signal(section)
		if err != nil {
			return errEnvelope("not_found", err.Error(), section)
		}
		return envelope{OK: true, Data: sig}
	case "neighbor_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := collector.Neighbors(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "cell_lock_set":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.CellLockSet(section, qmodem.CellLockRequest{
			RAT:      stringArg(args, "rat"),
			PCI:      stringArg(args, "pci"),
			ARFCN:    stringArg(args, "arfcn"),
			Band:     stringArg(args, "band"),
			SCS:      stringArg(args, "scs"),
			BootHook: boolArg(args, "boot_hook"),
		})
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "cell_unlock":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.CellUnlock(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "config_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.GetConfig(section)
		if err != nil {
			return errEnvelope("not_found", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "config_set":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		patch, err := configPatchArg(args)
		if err != nil {
			return errEnvelope("bad_request", err.Error(), section)
		}
		write, err := qmodem.ValidateConfigPatch(patch)
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		if err := qmodem.ApplyConfig(section, write); err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: map[string]any{
			"changed":      configChangeKeys(write),
			"needs_redial": true,
		}}
	case "dial":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		action := stringArg(args, "action")
		data, err := qmodem.DialAction(section, action)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: data}
	case "network_set":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		prefer, err := stringSliceArg(args, "prefer")
		if err != nil {
			return errEnvelope("bad_request", err.Error(), section)
		}
		applied, err := qmodem.SetNetworkPrefer(section, prefer)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: map[string]any{"prefer": applied}}
	case "lockband_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.GetLockband(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "lockband_set":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		class := stringArg(args, "class")
		bands, err := stringSliceArg(args, "bands")
		if err != nil {
			return errEnvelope("bad_request", err.Error(), section)
		}
		appliedClass, appliedBands, err := qmodem.SetLockband(section, class, bands)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: map[string]any{
			"class": appliedClass,
			"bands": appliedBands,
		}}
	case "sms_list":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SMSList(section, intArg(args, "limit"), intArg(args, "offset"))
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sms_sync":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SMSSync(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sms_send":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SMSSend(section, stringArg(args, "recipient"), stringArg(args, "content"), stringArg(args, "conversation_contact"))
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sms_delete":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		ids, err := int64SliceArg(args, "ids")
		if err != nil {
			return errEnvelope("bad_request", err.Error(), section)
		}
		deleted, errs, err := qmodem.SMSDelete(section, ids)
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: map[string]any{"deleted": deleted, "errors": errs}}
	case "sms_mark_read":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		ids, err := int64SliceArg(args, "ids")
		if err != nil {
			return errEnvelope("bad_request", err.Error(), section)
		}
		marked, errs, err := qmodem.SMSMarkRead(section, ids)
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: map[string]any{"marked": marked, "errors": errs}}
	case "sms_storage_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SMSStorageGet(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sms_config_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SMSConfigGet(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sms_modems":
		res, err := qmodem.SMSModems()
		if err != nil {
			return errEnvelope("upstream", err.Error(), "")
		}
		return envelope{OK: true, Data: map[string]any{"modems": res}}
	case "diag_get":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.DiagGet(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "dial_log":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.DialLog(section, intArg(args, "lines"))
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "dial_log_clear":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.ClearDialLog(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "at_cfg":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.ATConfig(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "at_send":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.ATSend(section, stringArg(args, "port"), stringArg(args, "command"))
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "reboot":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.Reboot(section, stringArg(args, "method"))
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "imei_set":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SetIMEI(section, stringArg(args, "imei"), stringArg(args, "confirm"))
		if err != nil {
			return errEnvelope("invalid", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "network_restart":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.RestartNetworkService(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sim_slots":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SIMSwitchInfo(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "sim_set_slot":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.SetSIMSlot(section, stringArg(args, "slot"))
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	case "modems_available":
		res, err := qmodem.AvailableDevices()
		if err != nil {
			return errEnvelope("upstream", err.Error(), "")
		}
		return envelope{OK: true, Data: map[string]any{"devices": res}}
	case "modems_scan":
		res, err := qmodem.ScanModems(stringArg(args, "type"))
		if err != nil {
			return errEnvelope("upstream", err.Error(), "")
		}
		return envelope{OK: true, Data: res}
	case "modem_remove":
		section := modemArg(args)
		if section == "" {
			return errEnvelope("bad_request", "missing modem", "")
		}
		res, err := qmodem.RemoveModem(section)
		if err != nil {
			return errEnvelope("upstream", err.Error(), section)
		}
		return envelope{OK: true, Data: res}
	}
	return errEnvelope("bad_method", "unknown method", method)
}

func intArg(args map[string]any, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func int64SliceArg(args map[string]any, key string) ([]int64, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, fmt.Errorf("missing %s", key)
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s", key)
	}
	var out []int64
	if json.Unmarshal(b, &out) != nil {
		return nil, fmt.Errorf("%s must be an array of integers", key)
	}
	return out, nil
}

func stringArg(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return ""
}

func boolArg(args map[string]any, key string) bool {
	switch v := args[key].(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "on":
			return true
		}
	case float64:
		return v != 0
	}
	return false
}

func stringSliceArg(args map[string]any, key string) ([]string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid %s", key)
	}
	var out []string
	if json.Unmarshal(b, &out) != nil {
		return nil, fmt.Errorf("%s must be an array of strings", key)
	}
	return out, nil
}

func configPatchArg(args map[string]any) (*model.ConfigPatch, error) {
	raw, ok := args["config"]
	if !ok || raw == nil {
		return nil, fmt.Errorf("missing config")
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid config")
	}
	var patch model.ConfigPatch
	if json.Unmarshal(b, &patch) != nil {
		return nil, fmt.Errorf("invalid config")
	}
	return &patch, nil
}

func configChangeKeys(w qmodem.ConfigWrite) []string {
	seen := map[string]bool{}
	var keys []string
	for k := range w.Values {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, k := range w.Delete {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range w.Lists {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return keys
}

func modemArg(args map[string]any) string {
	for _, key := range []string{"modem", "config_section", "modem_id"} {
		if v, ok := args[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func errEnvelope(code, message, detail string) envelope {
	return envelope{OK: false, Error: &model.Error{Code: code, Message: message, Detail: detail}}
}

func readArgs() map[string]any {
	b, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	m := map[string]any{}
	if len(b) > 0 {
		_ = json.Unmarshal(b, &m)
	}
	if m == nil {
		m = map[string]any{}
	}
	return m
}

func emit(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(`{"ok":false,"error":{"code":"internal","message":"marshal failed"}}`)
	}
	_, _ = os.Stdout.Write(append(b, '\n'))
}
