// Package qmodem adapts the third-party qmodem ubus surface into the stable
// quartz-modem-api contract.
//
// The normalization rules are intentionally the same as the quartz-daemon
// cellular collector (AGGREGATE-API.md §3.9): vendor scripts disagree on field
// names/units, and both consumers must agree on:
//   - bandwidth in MHz (no unit suffix),
//   - Quectel traffic counters swapped to host view,
//   - "true"/"false" string booleans,
//   - absent optional fields represented by nil/omitted, never a fake zero.
package qmodem

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

const (
	maxModems       = 4
	maxServingCells = 4
	callGap         = 30 * time.Millisecond
	qualityMin      = -140.0
	qualityMax      = -44.0
)

// Fetcher reads one qmodem ubus method for a config section.
type Fetcher func(method, section string) ([]byte, error)

// SectionLister reads `uci -q show qmodem` and returns enabled modem-device rows.
type SectionLister func() []model.ModemSummary

// USBSpeedReader reads the USB link speed/version for a section (0/"" if not USB).
type USBSpeedReader func(section string) (mbps int, version string)

// SeriesReader returns the daemon RSRP ring for a section, if available.
type SeriesReader func(section string) *model.Series

// NetworkReader returns the netifd interface name for a section.
type NetworkReader func(section string) string

// IPv4Reader returns the first IPv4 address for a section/network.
type IPv4Reader func(section, network string) string

// Collector builds normalized modem state.
type Collector struct {
	Fetch    Fetcher
	Sections SectionLister
	USBSpeed USBSpeedReader
	Series   SeriesReader
	Network  NetworkReader
	IPv4     IPv4Reader
	Rate     RateReader
}

// Info returns the modem list from UCI without AT round-trips.
func (c *Collector) Info() model.Info {
	info := model.Info{APIVersion: model.APIVersion}
	if c.Sections != nil {
		info.Modems = c.Sections()
	}
	if info.Modems == nil {
		info.Modems = []model.ModemSummary{}
	}
	return info
}

// Snapshot collects one modem. A nil modem means the section had no readable
// data (module unplugged / stale UCI section); errors carries partial failures.
func (c *Collector) Snapshot(section string) (*model.Snapshot, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	m, errs := c.collect(section)
	if m == nil {
		return nil, fmt.Errorf("modem not readable")
	}
	if c.USBSpeed != nil {
		if mbps, ver := c.USBSpeed(section); mbps > 0 {
			m.USBSpeedMbps, m.USBVersion = mbps, ver
		}
	}
	network := ""
	if c.Network != nil {
		network = c.Network(section)
	}
	if m.Dial != nil && m.Dial.IPv4 == "" && c.IPv4 != nil {
		if ip := c.IPv4(section, network); ip != "" {
			m.Dial.IPv4 = ip
		}
	}
	// Overlay live dial rates from the modem's netdev counters when available.
	// Fibocom's MediaTek branch (FM350) has no AT rate command, and even on
	// vendors that do (AT+GTSTATIS is cached 10s) the interface counters are
	// fresher; fall back to qmodem's network_info values otherwise.
	if m.Dial != nil && m.Dial.Running && c.Rate != nil && network != "" {
		if rx, tx, ok := c.Rate(section, network); ok {
			m.Dial.RxBps, m.Dial.TxBps = rx, tx
		}
	}
	return &model.Snapshot{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		Modem:      m,
		Errors:     errs,
	}, nil
}

// Signal returns the RF-focused payload for the signal page.
func (c *Collector) Signal(section string) (*model.SignalResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	m, errs := c.collect(section)
	if m == nil {
		return nil, fmt.Errorf("modem not readable")
	}
	return &model.SignalResult{
		APIVersion:   model.APIVersion,
		Updated:      time.Now().Unix(),
		ModemID:      section,
		Signal:       m.Signal,
		CellInfo:     m.CellInfo,
		ServingCells: m.ServingCells,
		Capabilities: m.Capabilities,
		Errors:       errs,
	}, nil
}

// ---- section parsing ----

// ValidSection matches the upstream rpcd script's config_section charset.
func ValidSection(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		switch {
		case r == '_', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// ParseSections extracts enabled modem-device rows from `uci show qmodem`.
func ParseSections(raw string) []model.ModemSummary {
	type info struct {
		modem   bool
		summary model.ModemSummary
	}
	rows := map[string]*info{}
	// `uci show` is a stable key=value format; values are shell-quoted.
	for _, line := range strings.Split(raw, "\n") {
		key, val, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		parts := strings.Split(key, ".")
		if len(parts) < 2 || parts[0] != "qmodem" || !ValidSection(parts[1]) {
			continue
		}
		row := rows[parts[1]]
		if row == nil {
			row = &info{}
			rows[parts[1]] = row
		}
		switch {
		case len(parts) == 2 && unquote(val) == "modem-device":
			row.modem = true
			row.summary.ID = parts[1]
		case len(parts) == 3:
			switch parts[2] {
			case "alias":
				row.summary.Alias = unquote(val)
			case "name":
				// qmodem stores the detected module model in `.name`
				// (e.g. FM150-AE); `.alias` is the optional user label.
				row.summary.Model = unquote(val)
			case "state":
				row.summary.State = strings.ToLower(unquote(val))
			case "path":
				row.summary.Path = unquote(val)
			case "network":
				row.summary.Network = unquote(val)
			}
		}
	}
	var out []model.ModemSummary
	for _, row := range rows {
		if !row.modem || row.summary.State == "disabled" {
			continue
		}
		out = append(out, row.summary)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	if len(out) > maxModems {
		out = out[:maxModems]
	}
	return out
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// ---- collection ----

func (c *Collector) collect(section string) (*model.Modem, []string) {
	m := &model.Modem{ID: section, Capabilities: &model.Caps{AT: true, SMS: true}}
	var pending []string
	var readOK bool

	callReq := func(method string) []byte {
		time.Sleep(callGap)
		raw, err := c.Fetch(method, section)
		if err != nil {
			pending = append(pending, fmt.Sprintf("modem: %s.%s failed", section, method))
			return nil
		}
		return raw
	}
	callOpt := func(method string) []byte {
		time.Sleep(callGap)
		raw, err := c.Fetch(method, section)
		if err != nil {
			return nil
		}
		return raw
	}

	if items := parseModemInfo(callReq("base_info")); len(items) > 0 {
		readOK = true
		m.Model = itemValue(items, "name", "model", "module")
		m.Vendor = strings.ToLower(itemValue(items, "manufacturer", "vendor"))
		m.Firmware = itemValue(items, "revision", "firmware", "version")
		if v, ok := numValue(itemValue(items, "temperature")); ok {
			m.TempC = &v
			m.Capabilities.Temp = true
		}
		m.ATPort = itemValue(items, "at_port", "at port")
		m.ConnectStatus = itemValue(items, "connect_status", "connect status")
		if v, ok := numValue(itemValue(items, "voltage")); ok {
			m.VoltageMV = int(v)
		}
	}

	if items := parseModemInfo(callReq("network_info")); len(items) > 0 {
		readOK = true
		m.Operator = itemValue(items, "isp", "operator", "network operator")
		m.NetworkType = itemValue(items, "network type", "network_type")
		if v, ok := intValue(itemValue(items, "cqi ul", "cqi_ul")); ok {
			m.CQIUL = int(v)
		}
		if v, ok := intValue(itemValue(items, "cqi dl", "cqi_dl")); ok {
			m.CQIDL = int(v)
		}
		if v, ok := intValue(itemValue(items, "ambr ul", "ambr_ul")); ok {
			m.AMBRUL = int(v)
		}
		if v, ok := intValue(itemValue(items, "ambr dl", "ambr_dl")); ok {
			m.AMBRDL = int(v)
		}
		if v := itemValue(items, "network type", "network_mode", "network mode"); v != "" {
			m.NetworkMode = NormalizeNetworkMode(v)
		}
		d := &model.Dial{}
		d.IPv4 = itemValue(items, "ip address", "ipv4", "ip addr", "ip")
		if v, ok := rateBps(itemValue(items, "rx rate", "download rate")); ok {
			d.RxBps = v
		}
		if v, ok := rateBps(itemValue(items, "tx rate", "upload rate")); ok {
			d.TxBps = v
		}
		if d.IPv4 != "" || d.RxBps > 0 || d.TxBps > 0 {
			m.Dial = d
		}
	}

	if items := parseModemInfo(callReq("cell_info")); len(items) > 0 {
		readOK = true
		sig := &model.Signal{}
		var rMin, rMax float64
		var hasRange bool
		if it := findItem(items, "rsrp"); it != nil {
			if v, ok := intValue(it.Value); ok {
				sig.RSRP = &v
			}
			if mn, ok1 := numValue(it.Min); ok1 {
				if mx, ok2 := numValue(it.Max); ok2 && mx > mn {
					rMin, rMax, hasRange = mn, mx, true
				}
			}
		}
		if it := findItem(items, "rsrq"); it != nil {
			if v, ok := numValue(it.Value); ok {
				sig.RSRQ = &v
			}
		}
		if it := findItem(items, "sinr"); it != nil {
			if v, ok := numValue(it.Value); ok {
				sig.SINR = &v
			}
		}
		if it := findItem(items, "rssi"); it != nil {
			if v, ok := intValue(it.Value); ok {
				sig.RSSI = &v
			}
		}
		if sig.RSRP != nil {
			if hasRange {
				sig.QualityPct = ptrFloat(cellQualityPct(float64(*sig.RSRP), rMin, rMax))
			} else {
				sig.QualityPct = ptrFloat(cellQualityPct(float64(*sig.RSRP), qualityMin, qualityMax))
			}
			if c.Series != nil {
				sig.Series = c.Series(section)
			}
		}
		if sig.RSRP != nil || sig.RSRQ != nil || sig.SINR != nil || sig.RSSI != nil {
			m.Signal = sig
		}
		ci := &model.CellInfo{
			NetworkMode: itemValue(items, "network_mode", "network mode"),
			Duplex:      itemValue(items, "duplex mode", "duplex"),
			MCC:         itemValue(items, "mcc"),
			MNC:         itemValue(items, "mnc"),
			TAC:         itemValue(items, "tac"),
			CellID:      itemValue(items, "cell id", "cell_id"),
			PCI:         itemValue(items, "physical cell id", "pci"),
			ARFCN:       itemValue(items, "arfcn"),
			Band:        itemValue(items, "band"),
			ULBandwidth: BandwidthMHz(itemValue(items, "ul bandwidth", "ul_bandwidth")),
			DLBandwidth: BandwidthMHz(itemValue(items, "dl bandwidth", "dl_bandwidth")),
			SCS:         itemValue(items, "scs"),
		}
		if ci.NetworkMode != "" || ci.Duplex != "" || ci.MCC != "" || ci.CellID != "" {
			m.CellInfo = ci
		}
	}

	if raw := callReq("get_current_band"); raw != nil {
		if cells, mode, status, ok := ParseCurrentBand(raw); ok {
			readOK = true
			m.Capabilities.CurrentBand = status != "unsupported"
			if len(cells) > 0 {
				m.ServingCells = cells
				m.Registered = status == "ok"
			}
			if mode != "" {
				m.NetworkMode = mode
			}
			if len(cells) > 0 {
				if m.CellInfo == nil {
					m.CellInfo = &model.CellInfo{}
				}
				ci := m.CellInfo
				cell := cells[0]
				if ci.PCI == "" {
					ci.PCI = cell.PCI
				}
				if ci.ARFCN == "" {
					ci.ARFCN = cell.Channel
				}
				if ci.Band == "" {
					ci.Band = cell.Band
				}
				if ci.ULBandwidth == "" {
					ci.ULBandwidth = cell.ULBandwidth
				}
				if ci.DLBandwidth == "" {
					ci.DLBandwidth = cell.DLBandwidth
				}
				if ci.SCS == "" {
					ci.SCS = cell.SCS
				}
			}
		}
	}

	if raw := callReq("dial_status"); raw != nil {
		var v struct {
			Running json.RawMessage `json:"running"`
		}
		if json.Unmarshal(raw, &v) == nil {
			if running, ok := jsonBool(v.Running); ok {
				readOK = true
				if m.Dial == nil {
					m.Dial = &model.Dial{}
				}
				m.Dial.Running = running
			}
		}
	}

	if raw := callReq("get_stats"); raw != nil {
		var v struct {
			Available json.RawMessage `json:"available"`
			UpdatedAt int64           `json:"updated_at"`
			RxBytes   int64           `json:"total_rx_bytes"`
			TxBytes   int64           `json:"total_tx_bytes"`
		}
		if json.Unmarshal(raw, &v) == nil {
			readOK = true
			avail, _ := jsonBool(v.Available)
			tr := &model.Traffic{Available: avail, UpdatedAt: v.UpdatedAt}
			if avail {
				tr.RxBytes, tr.TxBytes = v.RxBytes, v.TxBytes
				// Quectel / QGDNRCNT counters are modem-view: total_rx ≈ host tx.
				if strings.EqualFold(m.Vendor, "quectel") {
					tr.RxBytes, tr.TxBytes = tr.TxBytes, tr.RxBytes
				}
				m.Capabilities.Stats = true
			}
			m.Traffic = tr
		}
	}

	if raw := callOpt("get_traffic_reset_schedule"); raw != nil {
		var v struct {
			Enabled   bool   `json:"enabled"`
			ResetType string `json:"reset_type"`
			Hour      int    `json:"hour"`
			Day       int    `json:"day"`
		}
		if json.Unmarshal(raw, &v) == nil {
			readOK = true
			if m.Traffic == nil {
				m.Traffic = &model.Traffic{}
			}
			m.Traffic.Reset = &model.Reset{Enabled: v.Enabled, Type: v.ResetType, Hour: v.Hour, Day: v.Day}
		}
	}

	sim := &model.SIM{}
	if items := parseModemInfo(callReq("sim_info")); len(items) > 0 {
		readOK = true
		sim.Status = itemValue(items, "sim status", "status")
		// sim_info's SIM Slot is 1-based; get_sim_slot is 0-based on some
		// vendors, so only use it as a fallback.
		sim.Slot = itemValue(items, "sim slot", "slot")
		sim.ISP = itemValue(items, "isp", "internet service provider")
		sim.PLMN = PLMNFromIMSI(itemValue(items, "imsi"))
		if sim.PLMN == "" {
			// Some FM150 firmware does not expose IMSI over AT; sim_info.ISP
			// is then already a 5/6-digit PLMN (46001).
			sim.PLMN = PLMNFromISP(sim.ISP)
		}
		if m.Operator == "" {
			m.Operator = OperatorName(sim.ISP)
		}
	}
	if m.Operator != "" {
		m.Operator = OperatorName(m.Operator)
	}
	if raw := callOpt("get_sim_switch_capabilities"); raw != nil {
		if sw, slots, ok := parseSwitchCaps(raw); ok {
			readOK = true
			sim.Switchable = sw
			sim.Slots = slots
			m.Capabilities.SIMSwitch = sw
		}
	}
	if raw := callOpt("get_sim_slot"); raw != nil {
		if slot := parseSimSlot(raw); slot != "" {
			readOK = true
			if sim.Slot == "" {
				sim.Slot = slot
			}
		}
	}
	if sim.Status != "" || sim.Slot != "" || sim.ISP != "" {
		m.SIM = sim
	}

	if raw := callOpt("get_mode"); raw != nil {
		if v := parseUSBMode(raw); v != "" {
			m.Settings = ensureSettings(m.Settings)
			m.Settings.USBMode = v
		}
	}
	if raw := callOpt("get_network_prefer"); raw != nil {
		if v := parseNetworkPrefer(raw); v != "" {
			m.Settings = ensureSettings(m.Settings)
			m.Settings.Prefer = v
		}
	}
	if raw := callOpt("get_lockband"); raw != nil {
		if bands := parseLockband(raw); len(bands) > 0 {
			m.Settings = ensureSettings(m.Settings)
			m.Settings.Lockband = bands
		}
	}

	if !readOK {
		return nil, nil
	}
	if m.Registered == false && m.Signal != nil && m.Capabilities.CurrentBand == false {
		if m.Dial != nil && m.Dial.Running {
			m.Registered = true
		}
	}
	return m, pending
}

// ---- upstream parsing helpers ----

type modemInfoItem struct {
	Class    string `json:"class"`
	Key      string `json:"key"`
	FullName string `json:"full_name"`
	Value    string `json:"value"`
	Type     string `json:"type"`
	Min      string `json:"min_value"`
	Max      string `json:"max_value"`
	Unit     string `json:"unit"`
}

func parseModemInfo(raw []byte) []modemInfoItem {
	if raw == nil {
		return nil
	}
	var v struct {
		ModemInfo []modemInfoItem `json:"modem_info"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return v.ModemInfo
}

func findItem(items []modemInfoItem, aliases ...string) *modemInfoItem {
	for i := range items {
		for _, a := range aliases {
			if strings.EqualFold(strings.TrimSpace(items[i].Key), a) {
				return &items[i]
			}
		}
	}
	return nil
}

func itemValue(items []modemInfoItem, aliases ...string) string {
	if it := findItem(items, aliases...); it != nil {
		return strings.TrimSpace(it.Value)
	}
	return ""
}

func numericPrefix(s string) (float64, int, bool) {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) {
		c := s[end]
		if (c >= '0' && c <= '9') || c == '-' || c == '+' || c == '.' {
			end++
			continue
		}
		break
	}
	if end == 0 {
		return 0, 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s[:end], "."), 64)
	if err != nil {
		return 0, 0, false
	}
	return v, end, true
}

func numValue(s string) (float64, bool) {
	v, _, ok := numericPrefix(s)
	return v, ok
}

func intValue(s string) (int64, bool) {
	v, ok := numValue(s)
	if !ok {
		return 0, false
	}
	return int64(v), true
}

// BandwidthMHz strips the unit and returns a plain MHz number.
func BandwidthMHz(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	for _, suf := range []string{"mhz", "m"} {
		if strings.HasSuffix(low, suf) {
			s = strings.TrimSpace(s[:len(s)-len(suf)])
			break
		}
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return s
}

// rateBps parses "18.2 MB/s" / "1.0 mbps" into bytes/second.
func rateBps(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	v, end, ok := numericPrefix(s)
	if !ok {
		return 0, false
	}
	unit := strings.TrimSpace(strings.TrimSpace(s)[end:])
	bits := strings.Contains(unit, "b") && !strings.Contains(unit, "B")
	u := strings.ToLower(unit)
	mult := 1.0
	switch {
	case strings.Contains(u, "g"):
		mult = 1e9
	case strings.Contains(u, "m"):
		mult = 1e6
	case strings.Contains(u, "k"):
		mult = 1e3
	}
	if bits {
		mult *= 0.125
	}
	return int64(v * mult), true
}

// ParseCurrentBand normalizes get_current_band (status/vendor/network_mode/cells).
func ParseCurrentBand(raw []byte) ([]model.Cell, string, string, bool) {
	var v struct {
		CurrentBand struct {
			Status      string `json:"status"`
			NetworkMode string `json:"network_mode"`
			Cells       []struct {
				Role        string `json:"role"`
				RAT         string `json:"rat"`
				Band        string `json:"band"`
				BandName    string `json:"band_name"`
				Channel     string `json:"channel"`
				ChannelType string `json:"channel_type"`
				PCI         string `json:"pci"`
				ULBandwidth string `json:"ul_bandwidth"`
				DLBandwidth string `json:"dl_bandwidth"`
				SCS         string `json:"scs"`
			} `json:"cells"`
		} `json:"current_band"`
	}
	if json.Unmarshal(raw, &v) != nil || v.CurrentBand.Status == "" {
		return nil, "", "", false
	}
	cb := v.CurrentBand
	cells := make([]model.Cell, 0, len(cb.Cells))
	for _, c := range cb.Cells {
		band := c.BandName
		if band == "" {
			band = c.Band
		}
		if band == "" && strings.EqualFold(c.RAT, "NR") {
			// FM350 SA sometimes omits <band>; keep the label shape used by
			// qmodem's band_name ("NR n78") so shortBand() renders "n78".
			if derived := BandFromNRARFCN(c.Channel); derived != "" {
				band = "NR n" + derived
			}
		}
		cells = append(cells, model.Cell{
			Role: c.Role, RAT: c.RAT, Band: band, Channel: c.Channel,
			ChannelType: c.ChannelType, PCI: c.PCI,
			DLBandwidth: BandwidthMHz(c.DLBandwidth), ULBandwidth: BandwidthMHz(c.ULBandwidth),
			SCS: c.SCS,
		})
	}
	if len(cells) > maxServingCells {
		cells = cells[:maxServingCells]
	}
	return cells, NormalizeNetworkMode(cb.NetworkMode), cb.Status, true
}

// parseSwitchCaps reads supportSwitch and the optional simSlots array.
// FM150 returns {"supportSwitch":"1","simSlots":["0","1"]}; older vendors omit
// simSlots, in which case slots stays 0.
func parseSwitchCaps(raw []byte) (bool, int, bool) {
	var v struct {
		SupportSwitch json.RawMessage   `json:"supportSwitch"`
		SimSlots      []json.RawMessage `json:"simSlots"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.SupportSwitch) == 0 {
		return false, 0, false
	}
	sw, ok := jsonBool(v.SupportSwitch)
	return sw, len(v.SimSlots), ok
}

func parseSimSlot(raw []byte) string {
	if v := stringField(raw, "slot", "sim_slot", "current_slot"); v != "" {
		return v
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

func parseLockband(raw []byte) []string {
	var v struct {
		BandClass string          `json:"band_class"`
		LockBand  string          `json:"lock_band"`
		Bands     json.RawMessage `json:"bands"`
		LTE       string          `json:"lte"`
		NR        string          `json:"nr"`
		NRBand    string          `json:"NR_Band"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out []string
	add := func(class, bands string) {
		bands = strings.TrimSpace(bands)
		if bands == "" || strings.EqualFold(bands, "unlock") || strings.EqualFold(bands, "0") {
			return
		}
		item := bands
		if class != "" {
			item = strings.ToUpper(class) + ":" + bands
		}
		for _, o := range out {
			if o == item {
				return
			}
		}
		if len(out) < 4 {
			out = append(out, item)
		}
	}
	if v.BandClass != "" || v.LockBand != "" {
		add(v.BandClass, v.LockBand)
	}
	if len(v.Bands) > 0 {
		var list []string
		if json.Unmarshal(v.Bands, &list) == nil {
			add("", strings.Join(list, ","))
		} else {
			var str string
			if json.Unmarshal(v.Bands, &str) == nil {
				add("", str)
			}
		}
	}
	add("LTE", v.LTE)
	add("NR", firstNonEmpty(v.NR, v.NRBand))
	return out
}

func parseNetworkPrefer(raw []byte) string {
	var v struct {
		NetworkPrefer map[string]json.RawMessage `json:"network_prefer"`
		Prefer        string                     `json:"prefer"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return ""
	}
	if v.Prefer != "" {
		return v.Prefer
	}
	var on []string
	for _, k := range []string{"2G", "3G", "4G", "5G"} {
		if raw, ok := v.NetworkPrefer[k]; ok {
			if b, ok := jsonBool(raw); ok && b {
				on = append(on, k)
			}
		}
	}
	return strings.Join(on, "+")
}

func parseUSBMode(raw []byte) string {
	var v struct {
		Mode json.RawMessage `json:"mode"`
	}
	if json.Unmarshal(raw, &v) == nil && len(v.Mode) > 0 {
		var s string
		if json.Unmarshal(v.Mode, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
		}
		var modes map[string]json.RawMessage
		if json.Unmarshal(v.Mode, &modes) == nil {
			for _, k := range []string{"qmi", "mbim", "ecm", "rndis", "ncm", "gobinet"} {
				if b, ok := modes[k]; ok {
					if on, ok := jsonBool(b); ok && on {
						return k
					}
				}
			}
		}
	}
	return stringField(raw, "mode")
}

func jsonBool(raw json.RawMessage) (bool, bool) {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return false, false
	}
	switch t {
	case "true", "1", `"true"`, `"1"`, `"yes"`, `"on"`:
		return true, true
	case "false", "0", `"false"`, `"0"`, `"no"`, `"off"`:
		return false, true
	}
	return false, false
}

func stringField(raw []byte, keys ...string) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// NormalizeNetworkMode maps vendor spellings to the UI vocabulary.
func NormalizeNetworkMode(s string) string {
	v := strings.TrimSpace(s)
	u := strings.TrimSuffix(strings.ToUpper(v), " MODE")
	switch u {
	case "", "UNKNOWN":
		return ""
	case "NR5G-SA", "NR SA", "5G SA", "SA":
		return "5G SA"
	case "EN-DC", "NR5G-NSA", "5G NSA", "LTE+NR", "NSA":
		return "5G NSA"
	case "NR5G", "5G", "NR":
		return "5G"
	case "LTE", "4G":
		return "LTE"
	case "WCDMA", "3G":
		return "WCDMA"
	case "GSM", "2G":
		return "GSM"
	}
	return v
}

// OperatorName maps a PLMN to a Chinese operator display name. Names already
// supplied by vendor scripts pass through unchanged.
func OperatorName(s string) string {
	v := strings.TrimSpace(s)
	if v == "" {
		return ""
	}
	// FM350 +COPS may return the operator name as UTF-16BE hex
	// (4E2D56FD8054901A = 中国联通). Decode before matching.
	if decoded := DecodeUTF16BEHex(v); decoded != "" {
		v = decoded
	}
	// Normalize the English / Fibocom carrier names so the UI does not flip
	// between "China Unicom" (AT+GTCURCAR) and "中国联通" (AT+COPS) depending
	// on which query succeeded.
	lower := strings.ToLower(v)
	switch {
	case strings.Contains(lower, "china unicom"), strings.Contains(lower, "chn-unicom"), strings.Contains(lower, "unicom"):
		return "中国联通"
	case strings.Contains(lower, "china mobile"), strings.Contains(lower, "cmcc"):
		return "中国移动"
	case strings.Contains(lower, "china telecom"), strings.Contains(lower, "chn-ct"):
		return "中国电信"
	case strings.Contains(lower, "china broadnet"), strings.Contains(lower, "china broadcast"):
		return "中国广电"
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, v)
	switch {
	case strings.HasPrefix(digits, "46000"), strings.HasPrefix(digits, "46002"),
		strings.HasPrefix(digits, "46004"), strings.HasPrefix(digits, "46007"),
		strings.HasPrefix(digits, "46008"):
		return "中国移动"
	case strings.HasPrefix(digits, "46001"), strings.HasPrefix(digits, "46006"),
		strings.HasPrefix(digits, "46009"):
		return "中国联通"
	case strings.HasPrefix(digits, "46003"), strings.HasPrefix(digits, "46005"),
		strings.HasPrefix(digits, "46011"):
		return "中国电信"
	case strings.HasPrefix(digits, "46015"):
		return "中国广电"
	}
	return v
}

// DecodeUTF16BEHex decodes a bare UTF-16BE hex string (BMP only) into a
// string. Returns "" for non-hex, numeric-only, odd-length or short input so
// callers can fall back to the original value. Mirrors the qmodem Fibocom
// fibocom_decode_cops_name() helper.
func DecodeUTF16BEHex(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 8 || len(s)%4 != 0 {
		return ""
	}
	hasLetter := false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'A' && r <= 'F', r >= 'a' && r <= 'f':
			hasLetter = true
		default:
			return ""
		}
	}
	if !hasLetter {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(s); i += 4 {
		v, err := strconv.ParseUint(s[i:i+4], 16, 16)
		if err != nil {
			return ""
		}
		b.WriteRune(rune(v))
	}
	return b.String()
}

// PLMNFromISP returns the ISP value when it is already a 5/6-digit PLMN.
// FM150 sim_info often exposes ISP but no IMSI, so this keeps SIM.PLMN
// populated for the APN suggestion and the operator logo lookup.
func PLMNFromISP(isp string) string {
	s := strings.TrimSpace(isp)
	if len(s) != 5 && len(s) != 6 {
		return ""
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return s
}

// PLMNFromIMSI returns the SIM home PLMN (MCC+MNC). For China (MCC 460)
// MNC is two digits, so the first five digits are enough. APN suggestions
// must follow the SIM, not the serving cell: a Unicom SIM can register on a
// shared 46011 cell while its home network is 46001.
func PLMNFromIMSI(imsi string) string {
	digits := strings.TrimSpace(imsi)
	if len(digits) < 5 {
		return ""
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return ""
		}
	}
	// MCC(3)+MNC(2) covers China and most 2-digit-MNC networks; the APN
	// table only consumes China PLMNs.
	return digits[:5]
}

func cellQualityPct(v, min, max float64) float64 {
	if max <= min {
		return 0
	}
	p := (v - min) / (max - min) * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return round1(p)
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func ptrFloat(v float64) *float64 { return &v }

func ensureSettings(s *model.Settings) *model.Settings {
	if s == nil {
		return &model.Settings{}
	}
	return s
}

// USBSpeedFromSysfs reads speed/version from a qmodem UCI path. It is exported
// for the production client; tests can inject their own reader.
func USBSpeedFromSysfs(path string) (int, string) {
	if !strings.HasPrefix(path, "/sys/bus/usb/devices/") {
		return 0, ""
	}
	path = strings.TrimRight(path, "/")
	raw, err := os.ReadFile(path + "/speed")
	if err != nil {
		return 0, ""
	}
	mbps, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || mbps <= 0 {
		return 0, ""
	}
	var ver string
	if b, err := os.ReadFile(path + "/version"); err == nil {
		ver = strings.TrimSpace(string(b))
	}
	return mbps, ver
}
