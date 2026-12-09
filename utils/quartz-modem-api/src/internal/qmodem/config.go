package qmodem

// Connection configuration normalization and validation.
//
// Reads come from `uci show qmodem` (no AT traffic). Writes are restricted to
// a deliberate option whitelist, validated here, and applied with one
// `uci batch` inside a lock shared with qmodem's own config writer. Secrets
// (PPPoE/APN password, SIM PIN) are write-only: reads only expose presence.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

const (
	configLock    = "/var/lock/qmodem-config.lock"
	maxDNS        = 4
	maxTextLength = 128
)

// SectionOptions is the parsed `uci show qmodem` view of one section.
type SectionOptions struct {
	Values map[string]string
	Lists  map[string][]string
}

// ConfigWrite is a validated update ready for ApplyConfig.
type ConfigWrite struct {
	Values map[string]string
	Delete []string
	Lists  map[string][]string
}

// ParseSectionOptions extracts one qmodem section from `uci show` output.
func ParseSectionOptions(raw, section string) SectionOptions {
	out := SectionOptions{Values: map[string]string{}, Lists: map[string][]string{}}
	prefix := "qmodem." + section + "."
	for _, line := range strings.Split(raw, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || !strings.HasPrefix(key, prefix) {
			continue
		}
		opt := strings.TrimPrefix(key, prefix)
		if opt == "" || strings.Contains(opt, ".") {
			continue
		}
		vals := parseUCIValues(val)
		if len(vals) == 0 {
			continue
		}
		if len(vals) == 1 && opt != "dns_list" {
			out.Values[opt] = vals[0]
		} else {
			out.Lists[opt] = vals
		}
	}
	return out
}

// parseUCIValues splits the shell-quoted value list emitted by `uci show`.
// A single scalar is returned as a one-element slice.
func parseUCIValues(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	var out []string
	for i := 0; i < len(s); {
		switch s[i] {
		case ' ', '\t':
			i++
		case '\'':
			j := i + 1
			var b strings.Builder
			for j < len(s) {
				if s[j] == '\'' {
					break
				}
				b.WriteByte(s[j])
				j++
			}
			out = append(out, b.String())
			i = j + 1
		case '"':
			j := i + 1
			var b strings.Builder
			for j < len(s) {
				if s[j] == '"' {
					break
				}
				if s[j] == '\\' && j+1 < len(s) {
					j++
				}
				b.WriteByte(s[j])
				j++
			}
			out = append(out, b.String())
			i = j + 1
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '\t' {
				j++
			}
			out = append(out, strings.TrimSpace(s[i:j]))
			i = j
		}
	}
	return out
}

// BuildConfigResult normalizes the UCI view; prefer may be nil when the live
// AT query failed (the error is kept in errs).
func BuildConfigResult(section string, main, sec SectionOptions, prefer, preferOptions []string, errs []string) model.ConfigResult {
	d := model.DialSettings{
		Enabled:     optionBool(sec, main, "enable_dial", true),
		ForceSetAPN: optionBool(sec, main, "force_set_apn", false),
		UseUbus:     optionBool(sec, main, "use_ubus", false),
		APN:         sec.Values["apn"],
		PDPIndex:    sec.Values["pdp_index"],
		PDPType:     firstNonEmpty(sec.Values["pdp_type"], "ipv4v6"),
		Auth:        firstNonEmpty(sec.Values["auth"], "none"),
		Username:    sec.Values["username"],
		PasswordSet: sec.Values["password"] != "",
		PINSet:      sec.Values["pincode"] != "",
		DNS:         sec.Lists["dns_list"],
		Metric:      sec.Values["metric"],
	}
	return model.ConfigResult{
		APIVersion:    model.APIVersion,
		ModemID:       section,
		Model:         sec.Values["name"],
		Alias:         sec.Values["alias"],
		Dial:          d,
		NetworkPrefer: prefer,
		PreferOptions: preferOptions,
		Errors:        errs,
	}
}

func optionBool(sec, main SectionOptions, key string, def bool) bool {
	if v, ok := sec.Values[key]; ok {
		return isTrue(v)
	}
	if v, ok := main.Values[key]; ok {
		return isTrue(v)
	}
	return def
}

func isTrue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "enabled":
		return true
	}
	return false
}

// ValidateConfigPatch checks every field in a config.set request. It never
// returns secret values in errors.
func ValidateConfigPatch(patch *model.ConfigPatch) (ConfigWrite, error) {
	w := ConfigWrite{Values: map[string]string{}, Lists: map[string][]string{}}
	if patch == nil {
		return w, fmt.Errorf("missing config")
	}
	if patch.Enabled != nil {
		w.Values["enable_dial"] = boolValue(*patch.Enabled)
	}
	if patch.ForceSetAPN != nil {
		w.Values["force_set_apn"] = boolValue(*patch.ForceSetAPN)
	}
	if patch.UseUbus != nil {
		w.Values["use_ubus"] = boolValue(*patch.UseUbus)
	}
	if patch.APN != nil {
		if err := setText(&w, "apn", *patch.APN, 100, true); err != nil {
			return w, err
		}
	}
	if patch.PDPIndex != nil {
		v := strings.TrimSpace(*patch.PDPIndex)
		if v == "" {
			w.Delete = append(w.Delete, "pdp_index")
		} else {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 16 {
				return w, fmt.Errorf("pdp_index must be 1-16")
			}
			w.Values["pdp_index"] = strconv.Itoa(n)
		}
	}
	if patch.PDPType != nil {
		v := strings.TrimSpace(*patch.PDPType)
		if v == "" {
			w.Delete = append(w.Delete, "pdp_type")
		} else if !oneOf(v, "ip", "ipv6", "ipv4v6", "ethernet") {
			return w, fmt.Errorf("unsupported pdp_type")
		} else {
			w.Values["pdp_type"] = v
		}
	}
	if patch.Auth != nil {
		v := strings.TrimSpace(*patch.Auth)
		if v == "" {
			w.Delete = append(w.Delete, "auth")
		} else if !oneOf(v, "none", "pap", "chap", "MsChapV2") {
			return w, fmt.Errorf("unsupported auth")
		} else {
			w.Values["auth"] = v
		}
	}
	if patch.Username != nil {
		if err := setText(&w, "username", *patch.Username, maxTextLength, true); err != nil {
			return w, err
		}
	}
	if patch.Password != nil {
		if err := setText(&w, "password", *patch.Password, maxTextLength, true); err != nil {
			return w, err
		}
	}
	if patch.PIN != nil {
		v := strings.TrimSpace(*patch.PIN)
		if v == "" {
			w.Delete = append(w.Delete, "pincode")
		} else if len(v) < 4 || len(v) > 8 || !digits(v) {
			return w, fmt.Errorf("pincode must be 4-8 digits")
		} else {
			w.Values["pincode"] = v
		}
	}
	if patch.DNS != nil {
		dns := *patch.DNS
		if len(dns) == 0 {
			w.Lists["dns_list"] = nil
		} else if len(dns) > maxDNS {
			return w, fmt.Errorf("dns allows at most %d entries", maxDNS)
		} else {
			seen := map[string]bool{}
			for _, item := range dns {
				ip := strings.TrimSpace(item)
				if net.ParseIP(ip) == nil {
					return w, fmt.Errorf("invalid dns address")
				}
				if seen[ip] {
					continue
				}
				seen[ip] = true
				w.Lists["dns_list"] = append(w.Lists["dns_list"], ip)
			}
		}
	}
	if patch.Metric != nil {
		v := strings.TrimSpace(*patch.Metric)
		if v == "" {
			w.Delete = append(w.Delete, "metric")
		} else {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 999999 {
				return w, fmt.Errorf("metric must be 0-999999")
			}
			w.Values["metric"] = strconv.Itoa(n)
		}
	}
	return w, nil
}

func setText(w *ConfigWrite, key, value string, max int, allowEmpty bool) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if allowEmpty {
			w.Delete = append(w.Delete, key)
			return nil
		}
		return fmt.Errorf("%s cannot be empty", key)
	}
	if len(value) > max {
		return fmt.Errorf("%s is too long", key)
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%s contains control characters", key)
		}
	}
	w.Values[key] = value
	return nil
}

func boolValue(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func oneOf(s string, allowed ...string) bool {
	for _, item := range allowed {
		if s == item {
			return true
		}
	}
	return false
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ApplyConfig writes one validated patch as a single uci batch under the
// qmodem config lock. Error text is intentionally generic: batch input may
// contain a password or PIN.
func ApplyConfig(section string, w ConfigWrite) error {
	if !ValidSection(section) {
		return fmt.Errorf("invalid modem section")
	}
	var lines []string
	for _, key := range w.Delete {
		lines = append(lines, "delete qmodem."+section+"."+key)
	}
	for key, value := range w.Values {
		lines = append(lines, "set qmodem."+section+"."+key+"="+uciQuote(value))
	}
	for key, values := range w.Lists {
		lines = append(lines, "delete qmodem."+section+"."+key)
		for _, value := range values {
			lines = append(lines, "add_list qmodem."+section+"."+key+"="+uciQuote(value))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	lines = append(lines, "commit qmodem")
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "flock", "-x", configLock, "uci", "-q", "batch")
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = out
		return fmt.Errorf("uci batch failed")
	}
	return nil
}

func uciQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// GetConfig reads the UCI view and the live network preference.
func GetConfig(section string) (*model.ConfigResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	ctx, cancel := context.WithTimeout(context.Background(), uciTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "uci", "-q", "show", "qmodem").Output()
	if err != nil {
		return nil, fmt.Errorf("read qmodem config")
	}
	raw := string(out)
	main := ParseSectionOptions(raw, "main")
	sec := ParseSectionOptions(raw, section)
	if len(sec.Values) == 0 && len(sec.Lists) == 0 {
		return nil, fmt.Errorf("modem section not found")
	}
	var errs []string
	prefer, options, err := GetNetworkPreferState(section)
	if err != nil {
		errs = append(errs, "network preference unavailable")
	}
	if strings.EqualFold(sec.Values["platform"], "mediatek") {
		// FM350 is LTE/NR only: qmodem still reports a 3G slot in the
		// GTACT map, but there is no WCDMA radio to select.
		prefer = withoutValue(prefer, "3G")
		options = withoutValue(options, "3G")
	}
	res := BuildConfigResult(section, main, sec, prefer, options, errs)
	return &res, nil
}

// withoutValue removes one case-insensitive value from a slice.
func withoutValue(in []string, drop string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !strings.EqualFold(v, drop) {
			out = append(out, v)
		}
	}
	return out
}

// ParseNetworkPreferState returns the enabled and supported network types.
func ParseNetworkPreferState(raw []byte) (active, options []string) {
	var v struct {
		NetworkPrefer map[string]json.RawMessage `json:"network_prefer"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, nil
	}
	for _, k := range []string{"2G", "3G", "4G", "5G"} {
		if raw, ok := v.NetworkPrefer[k]; ok {
			options = append(options, k)
			if b, ok := jsonBool(raw); ok && b {
				active = append(active, k)
			}
		}
	}
	return active, options
}

// ParseNetworkPreferList normalizes the qmodem network_prefer object into a
// stable ordered list.
func ParseNetworkPreferList(raw []byte) []string {
	active, _ := ParseNetworkPreferState(raw)
	return active
}

// ValidateNetworkPrefer accepts the subset the qmodem vendor scripts support.
func ValidateNetworkPrefer(prefer []string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, item := range prefer {
		item = strings.ToUpper(strings.TrimSpace(item))
		if !oneOf(item, "2G", "3G", "4G", "5G") {
			return nil, fmt.Errorf("unsupported network preference")
		}
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("select at least one network")
	}
	return out, nil
}

// GetLockband returns the normalized band classes for the signal page.
func GetLockband(section string) (*model.LockbandResult, error) {
	raw, err := CallQModem(section, "get_lockband", nil)
	if err != nil {
		return nil, err
	}
	classes, err := ParseLockbandClasses(raw)
	if err != nil {
		return nil, err
	}
	if modemPlatform(section) == "mediatek" {
		// FM350(MediaTek) lists GTACT UMTS codes but has no WCDMA radio.
		filtered := classes[:0]
		for _, c := range classes {
			if !strings.EqualFold(c.Name, "UMTS") {
				filtered = append(filtered, c)
			}
		}
		classes = filtered
	}
	return &model.LockbandResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
		Classes:    classes,
	}, nil
}

// ParseLockbandClasses handles both the nested qmodem get_lockband object and
// the flat {band_class, lock_band} shape used by some vendors.
func ParseLockbandClasses(raw []byte) ([]model.BandClass, error) {
	var v struct {
		Lockband  map[string]json.RawMessage `json:"lockband"`
		BandClass string                     `json:"band_class"`
		LockBand  string                     `json:"lock_band"`
		Bands     json.RawMessage            `json:"bands"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("invalid lockband payload")
	}
	var out []model.BandClass
	order := map[string]int{"UMTS": 0, "LTE": 1, "NR": 2, "NR_NSA": 3}
	for name, body := range v.Lockband {
		bc, ok := parseBandClass(name, body)
		if ok {
			out = append(out, bc)
		}
	}
	if len(out) == 0 && (v.BandClass != "" || v.LockBand != "") {
		band := strings.TrimSpace(v.LockBand)
		bc := model.BandClass{Name: firstNonEmpty(v.BandClass, "NR")}
		bc.Locked = splitBandList(band)
		bc.Unrestricted = len(bc.Locked) == 0 || strings.EqualFold(band, "unlock")
		out = append(out, bc)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no band classes reported")
	}
	sortBandClasses(out, order)
	return out, nil
}

func parseBandClass(name string, raw json.RawMessage) (model.BandClass, bool) {
	var v struct {
		Available []struct {
			BandID   string `json:"band_id"`
			BandName string `json:"band_name"`
		} `json:"available_band"`
		Locked []string `json:"lock_band"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return model.BandClass{}, false
	}
	bc := model.BandClass{Name: name}
	seen := map[string]bool{}
	for _, b := range v.Available {
		id := strings.TrimSpace(b.BandID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		bc.Available = append(bc.Available, model.BandOption{ID: id, Name: b.BandName})
	}
	bc.Locked = uniqueBands(v.Locked)
	bc.Unrestricted = len(bc.Locked) == 0 || sameBandSet(bc.Available, bc.Locked)
	return bc, len(bc.Available) > 0 || len(bc.Locked) > 0
}

func splitBandList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			out = append(out, item)
		}
	}
	return uniqueBands(out)
}

func uniqueBands(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sortBands(out)
	return out
}

func sameBandSet(available []model.BandOption, locked []string) bool {
	if len(available) == 0 {
		return false
	}
	set := map[string]bool{}
	for _, b := range available {
		set[b.ID] = true
	}
	if len(locked) != len(set) {
		return false
	}
	for _, b := range locked {
		if !set[b] {
			return false
		}
	}
	return true
}

func sortBands(bands []string) {
	for i := 1; i < len(bands); i++ {
		for j := i; j > 0; j-- {
			a, _ := strconv.Atoi(bands[j-1])
			b, _ := strconv.Atoi(bands[j])
			if a <= b {
				break
			}
			bands[j-1], bands[j] = bands[j], bands[j-1]
		}
	}
}

func sortBandClasses(classes []model.BandClass, order map[string]int) {
	for i := 1; i < len(classes); i++ {
		for j := i; j > 0; j-- {
			a, oka := order[classes[j-1].Name]
			b, okb := order[classes[j].Name]
			if !oka {
				a = 99
			}
			if !okb {
				b = 99
			}
			if a <= b {
				break
			}
			classes[j-1], classes[j] = classes[j], classes[j-1]
		}
	}
}

// ValidateLockband checks a lockband.set request. Empty bands means unlock.
func ValidateLockband(class string, bands []string) (string, []string, error) {
	class = strings.ToUpper(strings.TrimSpace(class))
	if !oneOf(class, "UMTS", "LTE", "NR", "NR_NSA") {
		return "", nil, fmt.Errorf("unsupported band class")
	}
	if len(bands) > 32 {
		return "", nil, fmt.Errorf("too many bands")
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range bands {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		if !digits(item) || len(item) > 3 {
			return "", nil, fmt.Errorf("invalid band id")
		}
		seen[item] = true
		out = append(out, item)
	}
	sortBands(out)
	return class, out, nil
}
