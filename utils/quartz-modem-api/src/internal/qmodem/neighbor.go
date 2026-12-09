package qmodem

// Neighbor-cell scan and cell lock (qmodem get_neighborcell/set_neighborcell).
//
// The vendor scripts disagree on field names, units and even field offsets
// (Fibocom's GTCCINFO parser used to be one column off). This adapter is the
// single normalization point: outputs are dBm/dB, bands are digit-only with a
// display label, absent measurements are omitted instead of being faked as 0.
//
// A neighbor scan is an explicit, user-triggered action: on Quectel modules
// AT+QENG="neighbourcell" can take tens of seconds, so it must never run as
// part of the 5s snapshot poll.

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

var neighborRATs = []string{"NR", "LTE", "WCDMA", "GSM"}

// Neighbors runs one neighbor scan and returns the neighbor list plus the
// current cell-lock state (qmodem returns both from get_neighborcell).
func (c *Collector) Neighbors(section string) (*model.NeighborResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	vendor := modemVendor(section)
	raw, err := CallQModem(section, "get_neighborcell", nil)
	if err != nil {
		return nil, err
	}
	return ParseNeighborResult(raw, vendor, section)
}

// modemVendor resolves the manufacturer string used for vendor-specific
// quirks (Fibocom neighbor columns, cell-lock verification).
func modemVendor(section string) string {
	raw, err := CallQModem(section, "base_info", nil)
	if err != nil {
		return ""
	}
	if items := parseModemInfo(raw); len(items) > 0 {
		return strings.ToLower(itemValue(items, "manufacturer", "vendor"))
	}
	return ""
}

// ParseNeighborResult normalizes one get_neighborcell payload.
func ParseNeighborResult(raw []byte, vendor, section string) (*model.NeighborResult, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, fmt.Errorf("invalid neighbor response")
	}
	ncRaw, ok := lookupRaw(top, "neighborcell")
	if !ok {
		// Older/partial vendor scripts return the object without the wrapper.
		ncRaw = raw
	}
	var nc map[string]json.RawMessage
	if err := json.Unmarshal(ncRaw, &nc); err != nil {
		return nil, fmt.Errorf("invalid neighbor payload")
	}

	res := &model.NeighborResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
		Vendor:     vendor,
		Neighbors:  []model.Neighbor{},
	}
	for _, rat := range neighborRATs {
		arrRaw, ok := lookupRaw(nc, rat)
		if !ok {
			continue
		}
		var entries []map[string]any
		if json.Unmarshal(arrRaw, &entries) != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("neighbor: %s list is not an array", rat))
			continue
		}
		for _, entry := range entries {
			if n, ok := normalizeNeighbor(entry, rat, vendor); ok {
				res.Neighbors = append(res.Neighbors, n)
			}
		}
	}
	sort.SliceStable(res.Neighbors, func(i, j int) bool {
		a, b := res.Neighbors[i], res.Neighbors[j]
		if a.RSRP == nil || b.RSRP == nil {
			if a.RSRP != nil || b.RSRP != nil {
				return a.RSRP != nil
			}
			return a.RAT == "NR" && b.RAT != "NR"
		}
		return *a.RSRP > *b.RSRP
	})

	if raw, ok := lookupRaw(nc, "lockcell_status"); ok {
		res.Lock = parseCellLock(raw)
	}
	if raw, ok := lookupRaw(nc, "lockcell_boot_hook"); ok {
		res.BootHook = parseBootHook(raw)
	}
	res.Supported, res.UnsupportedNote = cellLockSupport(vendor, nc)
	return res, nil
}

func normalizeNeighbor(entry map[string]any, rat, vendor string) (model.Neighbor, bool) {
	n := model.Neighbor{RAT: rat, Raw: stringifyMap(entry)}
	n.PCI = firstField(entry, "pci", "PCI", "physical_cell_id", "pcid", "PCI_ID")
	n.ARFCN = firstField(entry, "arfcn", "ARFCN", "earfcn", "EARFCN", "channel", "freq")
	n.CellID = firstField(entry, "cellid", "cell_id", "CellID", "cell_id_hex")
	n.TAC = firstField(entry, "tac", "TAC", "tracking_area_code")
	n.MCC = firstField(entry, "mcc", "MCC")
	n.MNC = firstField(entry, "mnc", "MNC")
	n.Relation = normalizeRelation(firstField(entry, "neighbourcell", "neighborcell", "type"))

	bandRaw := firstField(entry, "band", "Band", "NR_Band", "nr_band", "band_num")
	if rat == "LTE" && bandRaw == "" && rawHas(entry, "bandwidth") && isFibocom(vendor) && !rawHas(entry, "band") {
		// Legacy qmodem Fibocom parser read the LTE band into "bandwidth".
		bandRaw = firstField(entry, "bandwidth")
	}
	n.Band = normalizeBandDigits(bandRaw)
	if n.Band == "" && rat == "NR" {
		// GTCCINFO omits <band> for neighbour cells; derive a label from
		// the NR-ARFCN so the table and the lock form have a usable band.
		n.Band = BandFromNRARFCN(n.ARFCN)
	}
	n.BandLabel = bandLabel(rat, n.Band)
	n.SCSKHz = parseSCSKHz(firstField(entry, "scs", "SCS", "ssb_scs", "NR_SCS"))

	legacy := false
	switch rat {
	case "NR":
		n.RSRP = numField(entry, "ss_rsrp", "rsrp", "RSRP")
		n.RSRQ = numField(entry, "ss_rsrq", "rsrq", "RSRQ")
		n.SINR = numField(entry, "ss_sinr", "sinr", "SINR")
		n.RSSI = numField(entry, "rssi", "RSSI")
		if isFibocom(vendor) && rawHas(entry, "ss_rsrp") && !rawHas(entry, "ss_rsrq") && !rawHas(entry, "bandwidth") {
			// Pre-0.2.2 qmodem fibocom.sh read NR neighbor columns 10/11/12:
			// ss_sinr held bandwidth, rxlev held SS-SINR raw, ss_rsrp held RxLev raw.
			legacy = true
			if v, ok := numFieldOK(entry, "ss_rsrp"); ok {
				n.RSRP = ptrFloat(v - 157)
			}
			if v, ok := numFieldOK(entry, "rxlev"); ok {
				n.SINR = ptrFloat(v*0.5 - 23.5)
			}
			n.RSRQ = nil
		}
	case "LTE":
		n.RSRP = numField(entry, "rsrp", "RSRP", "ss_rsrp")
		n.RSRQ = numField(entry, "rsrq", "RSRQ", "ss_rsrq")
		n.SINR = numField(entry, "sinr", "SINR", "rssnr", "RSSNR")
		n.RSSI = numField(entry, "rssi", "RSSI")
		if isFibocom(vendor) && !rawHas(entry, "band") && rawHas(entry, "rsrp") && rawHas(entry, "rsrq") {
			// Pre-0.2.2 LTE columns: bandwidth held band, rxlev held bandwidth,
			// rsrp held RxLev raw, rsrq held RSRP raw. Only RSRP is recoverable.
			legacy = true
			if v, ok := numFieldOK(entry, "rsrq"); ok {
				n.RSRP = ptrFloat(v - 141)
			}
			n.RSRQ = nil
			n.SINR = nil
		}
	case "WCDMA":
		n.RSCP = numField(entry, "rscp", "RSCP")
		n.ECNO = numField(entry, "ecno", "ECNO", "eccno")
		n.RSSI = numField(entry, "rssi", "RSSI")
	}
	if legacy {
		n.Legacy = true
	}
	clampMeasurements(&n)
	if n.PCI == "" && n.ARFCN == "" {
		return model.Neighbor{}, false
	}
	return n, true
}

// clampMeasurements drops values outside the physically possible range; some
// vendors report sentinel values (255, 25599) for "not measured".
func clampMeasurements(n *model.Neighbor) {
	n.RSRP = clampValue(n.RSRP, -160, -20)
	n.RSRQ = clampValue(n.RSRQ, -45, 25)
	n.SINR = clampValue(n.SINR, -30, 50)
	n.RSSI = clampValue(n.RSSI, -130, -10)
	n.RSCP = clampValue(n.RSCP, -130, -10)
	n.ECNO = clampValue(n.ECNO, -40, 40)
}

func clampValue(v *float64, min, max float64) *float64 {
	if v == nil {
		return nil
	}
	if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < min || *v > max {
		return nil
	}
	return v
}

func parseCellLock(raw json.RawMessage) *model.CellLock {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	// Fibocom: {Status, Rat, Lock Type, ARFCN, PCI, SCS, NR BAND}
	if st := firstField(m, "Status", "status"); st != "" {
		lock := &model.CellLock{Locked: strings.EqualFold(st, "lock")}
		if lock.Locked {
			lock.RAT = strings.ToUpper(firstField(m, "Rat", "rat"))
			lock.LockType = strings.ToLower(firstField(m, "Lock Type", "lock_type", "LockType"))
			lock.ARFCN = firstField(m, "ARFCN", "arfcn")
			lock.PCI = firstField(m, "PCI", "pci")
			lock.Band = normalizeBandDigits(firstField(m, "NR BAND", "NR_Band", "band"))
			if scs := parseSCSKHz(firstField(m, "SCS", "scs")); scs != nil {
				lock.SCS = strconv.Itoa(*scs)
			}
			if lock.LockType == "" && lock.PCI != "" {
				lock.LockType = "pci"
			}
		}
		return lock
	}
	// Quectel: {NR:"locked"|"unlock", NR_Freq, NR_PCI, NR_SCS, NR_Band, LTE:...}
	nr := firstField(m, "NR", "nr")
	lte := firstField(m, "LTE", "lte")
	if nr != "" || lte != "" {
		lock := &model.CellLock{}
		if strings.EqualFold(nr, "locked") {
			lock.Locked = true
			lock.RAT = "NR"
			lock.PCI = firstField(m, "NR_PCI")
			lock.ARFCN = firstField(m, "NR_Freq")
			lock.Band = normalizeBandDigits(firstField(m, "NR_Band"))
			if scs := parseSCSKHz(firstField(m, "NR_SCS")); scs != nil {
				lock.SCS = strconv.Itoa(*scs)
			}
		} else if strings.EqualFold(lte, "locked") {
			lock.Locked = true
			lock.RAT = "LTE"
			lock.PCI = firstField(m, "LTE_PCI")
			lock.ARFCN = firstField(m, "LTE_Freq")
		}
		if lock.Locked {
			if lock.PCI != "" {
				lock.LockType = "pci"
			} else if lock.ARFCN != "" {
				lock.LockType = "arfcn"
			}
		}
		return lock
	}
	return nil
}

func parseBootHook(raw json.RawMessage) *model.BootHook {
	var v struct {
		Enabled bool     `json:"enabled"`
		Delay   string   `json:"delay"`
		ATCMDs  []string `json:"at_cmds"`
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	hook := &model.BootHook{Enabled: v.Enabled, Delay: v.Delay, ATCMDs: v.ATCMDs}
	if hook.Delay == "" {
		hook.Delay = "15"
	}
	return hook
}

func cellLockSupport(vendor string, nc map[string]json.RawMessage) (bool, string) {
	v := strings.ToLower(vendor)
	switch {
	case strings.Contains(v, "openluat"), strings.Contains(v, "air724"):
		return false, "该模组（Air724UG）不支持 AT*CELL 小区锁定"
	}
	if raw, ok := lookupRaw(nc, "lockcell_status"); ok {
		var m map[string]any
		if json.Unmarshal(raw, &m) == nil {
			note := firstField(m, "Cell lock", "cell_lock", "Status")
			lower := strings.ToLower(note)
			if strings.Contains(lower, "not supported") || strings.Contains(lower, "unsupported") ||
				strings.Contains(lower, "scan-only") {
				return false, note
			}
		}
	}
	return true, ""
}

// ---- write side ----

// CellLockRequest is the validated user input for a cell lock.
type CellLockRequest struct {
	RAT      string `json:"rat"`
	PCI      string `json:"pci"`
	ARFCN    string `json:"arfcn"`
	Band     string `json:"band"`
	SCS      string `json:"scs"`
	BootHook bool   `json:"boot_hook"`
}

type cellLockParams struct {
	RAT      string
	RATCode  int
	PCI      string
	ARFCN    string
	Band     string
	SCSIndex int
	SCSKHz   *int
	BootHook bool
}

// BuildCellLockParams validates a lock request. ARFCN is required (Fibocom,
// Quectel and Gosuncn all need it); PCI is optional and turns the lock into a
// PCI+ARFCN lock. Empty RAT defaults to NR.
func BuildCellLockParams(req CellLockRequest) (cellLockParams, error) {
	var p cellLockParams
	rat := strings.ToUpper(strings.TrimSpace(req.RAT))
	switch rat {
	case "", "NR", "5G", "1":
		rat = "NR"
		p.RATCode = 1
	case "LTE", "4G", "0":
		rat = "LTE"
		p.RATCode = 0
	default:
		return p, fmt.Errorf("unsupported RAT (use NR or LTE)")
	}
	arfcn := normalizeDigits(req.ARFCN)
	if arfcn == "" {
		return p, fmt.Errorf("ARFCN is required")
	}
	arfcnNum, _ := strconv.Atoi(arfcn)
	maxARFCN := 3279165 // NR-ARFCN upper bound
	if rat == "LTE" {
		maxARFCN = 262143
	}
	if arfcnNum < 1 || arfcnNum > maxARFCN {
		return p, fmt.Errorf("ARFCN out of range")
	}
	pci := normalizeDigits(req.PCI)
	if pci != "" {
		pciNum, _ := strconv.Atoi(pci)
		maxPCI := 1007
		if rat == "LTE" {
			maxPCI = 503
		}
		if pciNum > maxPCI {
			return p, fmt.Errorf("PCI out of range for %s", rat)
		}
	}
	band := normalizeBandDigits(req.Band)
	if rat == "NR" {
		if band == "" {
			// FM350 GTCCINFO often omits <band>; derive it from the ARFCN
			// so the lock form works without a manual band entry.
			band = BandFromNRARFCN(arfcn)
		}
		if band == "" {
			return p, fmt.Errorf("NR cell lock requires a band (e.g. 78)")
		}
		if bandNum, _ := strconv.Atoi(band); bandNum < 1 || bandNum > 1024 {
			return p, fmt.Errorf("band out of range")
		}
	}
	scs, err := scsIndex(req.SCS, rat)
	if err != nil {
		return p, err
	}
	p.RAT, p.PCI, p.ARFCN, p.Band = rat, pci, arfcn, band
	p.SCSIndex, p.SCSKHz, p.BootHook = scs, scsKHz(scs), req.BootHook
	return p, nil
}

func (p cellLockParams) qmodemParams() map[string]any {
	return map[string]any{
		"rat":          p.RATCode,
		"pci":          p.PCI,
		"arfcn":        p.ARFCN,
		"band":         p.Band,
		"scs":          p.SCSIndex,
		"en_boot_hook": p.BootHook,
	}
}

// CellLockSet applies one cell lock. Fibocom is verified explicitly because
// its firmware can answer OK to a lock it does not actually engage (notably
// NR cell lock on FM150 89602.1000.00.03.07.17).
func CellLockSet(section string, req CellLockRequest) (*model.CellLockResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	p, err := BuildCellLockParams(req)
	if err != nil {
		return nil, err
	}
	vendor := modemVendor(section)
	raw, err := CallQModem(section, "set_neighborcell", map[string]any{"params": p.qmodemParams()})
	if err != nil {
		return nil, err
	}
	res, err := parseCellLockApply(raw, section, p.RAT, p.PCI, p.ARFCN, p.Band, p.SCSKHz, false)
	if err != nil {
		return nil, err
	}
	if isFibocom(vendor) {
		if err := verifyCellLock(section, res, false); err != nil {
			// qmodem may already have saved the boot hook even though the
			// lock did not engage; roll back to a clean unlocked state.
			if clearErr := clearCellLock(section); clearErr != nil {
				return nil, fmt.Errorf("%v; cleanup also failed: %v", err, clearErr)
			}
			return nil, fmt.Errorf("%v; the cell lock was cleared", err)
		}
		// FM150 AT manual V3.6.7 §9.1.19 Note 3 and the FM350 EMMCHLCK
		// behaviour both require a modem reset before the lock is applied.
		res.RebootRequired = true
	}
	return res, nil
}

// clearCellLock unlocks and removes the boot hook after a failed apply.
func clearCellLock(section string) error {
	params := map[string]any{
		"rat":          1,
		"pci":          "",
		"arfcn":        "",
		"band":         "",
		"scs":          0,
		"en_boot_hook": false,
	}
	_, err := CallQModem(section, "set_neighborcell", map[string]any{"params": params})
	return err
}

// CellUnlock clears any cell lock and the boot hook.
func CellUnlock(section string) (*model.CellLockResult, error) {
	if !ValidSection(section) {
		return nil, fmt.Errorf("invalid modem section")
	}
	params := map[string]any{
		"rat":          1,
		"pci":          "",
		"arfcn":        "",
		"band":         "",
		"scs":          0,
		"en_boot_hook": false,
	}
	vendor := modemVendor(section)
	raw, err := CallQModem(section, "set_neighborcell", map[string]any{"params": params})
	if err != nil {
		return nil, err
	}
	res, err := parseCellLockApply(raw, section, "", "", "", "", nil, true)
	if err != nil {
		return nil, err
	}
	if isFibocom(vendor) {
		if err := verifyCellLock(section, res, true); err != nil {
			return nil, err
		}
		// FM350 EMMCHLCK=0 takes effect immediately; FM150's EFS lock needs
		// a reset to drop the lock.
		res.RebootRequired = modemPlatform(section) != "mediatek"
	}
	return res, nil
}

func parseCellLockApply(raw []byte, section, rat, pci, arfcn, band string, scsKHz *int, unlocked bool) (*model.CellLockResult, error) {
	type lockReply struct {
		Status        string `json:"status"`
		SetLockCell   string `json:"setlockcell"`
		BootHookState bool   `json:"boot_hook_enabled"`
	}
	var v struct {
		Result lockReply `json:"result"`
		lockReply
	}
	if json.Unmarshal(raw, &v) != nil {
		return nil, fmt.Errorf("invalid lock response")
	}
	reply := v.Result
	// qmodem's Fibocom/Quectel set_neighborcell forgets to create the
	// "result" object, so the fields land at the top level. Accept both.
	if reply.SetLockCell == "" && reply.Status == "" {
		reply = v.lockReply
	}
	payload := strings.ToLower(reply.SetLockCell)
	status := strings.ToLower(reply.Status)
	if status == "unsupported" || strings.Contains(payload, "not supported") ||
		strings.Contains(payload, "unsupported") || strings.Contains(payload, "error") {
		msg := strings.TrimSpace(reply.SetLockCell)
		if msg == "" {
			msg = "modem rejected the cell lock"
		}
		return nil, fmt.Errorf("%s", msg)
	}
	if reply.SetLockCell == "" && reply.Status == "" {
		return nil, fmt.Errorf("modem did not return a lock result")
	}
	out := &model.CellLockResult{
		APIVersion: model.APIVersion,
		Updated:    time.Now().Unix(),
		ModemID:    section,
		RAT:        rat,
		PCI:        pci,
		ARFCN:      arfcn,
		Band:       band,
		SCSKHz:     scsKHz,
		BootHook:   reply.BootHookState,
		Unlocked:   unlocked,
		Raw:        truncate(strings.TrimSpace(reply.SetLockCell), 512),
	}
	return out, nil
}

const (
	lockVerifyAttempts = 6
	lockVerifyDelay    = 2 * time.Second
)

// verifyCellLock re-reads get_neighborcell until the modem reports the
// requested state. A successful AT write is not proof that the lock engaged.
func verifyCellLock(section string, want *model.CellLockResult, unlocked bool) error {
	read := func() (*model.NeighborResult, error) {
		raw, err := CallQModem(section, "get_neighborcell", nil)
		if err != nil {
			return nil, err
		}
		return ParseNeighborResult(raw, "", section)
	}
	return verifyCellLockWith(read, want, unlocked, lockVerifyAttempts, lockVerifyDelay)
}

func verifyCellLockWith(read func() (*model.NeighborResult, error), want *model.CellLockResult, unlocked bool, attempts int, delay time.Duration) error {
	var last *model.CellLock
	reads := 0
	for i := 0; i < attempts; i++ {
		if res, err := read(); err == nil {
			last = res.Lock
			if last != nil {
				reads++
			}
			if unlocked && (last == nil || !last.Locked) {
				return nil
			}
			if !unlocked && last != nil && last.Locked && cellLockMatches(last, want) {
				return nil
			}
		}
		if i < attempts-1 && delay > 0 {
			time.Sleep(delay)
		}
	}
	if unlocked {
		if reads == 0 {
			// The AT write returned OK; a busy port is not proof of failure.
			return nil
		}
		return fmt.Errorf("modem still reports an active cell lock")
	}
	if reads == 0 {
		return fmt.Errorf("could not verify the cell lock (modem busy); refresh the signal page to check")
	}
	if last != nil && last.Locked {
		return fmt.Errorf("modem reports a different active cell lock (%s PCI %s ARFCN %s)", last.RAT, last.PCI, last.ARFCN)
	}
	return fmt.Errorf("modem accepted the command but did not report an active lock; this firmware or RAT may not support cell lock")
}

func cellLockMatches(lock *model.CellLock, want *model.CellLockResult) bool {
	if want.RAT != "" && !strings.EqualFold(lock.RAT, want.RAT) {
		return false
	}
	if want.PCI != "" && lock.PCI != want.PCI {
		return false
	}
	if want.ARFCN != "" && lock.ARFCN != want.ARFCN {
		return false
	}
	return true
}

// ---- small helpers ----

func isFibocom(vendor string) bool {
	return strings.Contains(strings.ToLower(vendor), "fibocom")
}

func normalizeRelation(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "intra"):
		return "intra"
	case strings.Contains(lower, "inter"):
		return "inter"
	}
	return ""
}

func normalizeDigits(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return strings.TrimLeft(b.String(), "0")
}

func normalizeBandDigits(s string) string {
	s = strings.TrimSpace(strings.ToUpper(s))
	s = strings.TrimPrefix(s, "NR")
	s = strings.TrimPrefix(s, "LTE")
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "N")
	s = strings.TrimPrefix(s, "B")
	return normalizeDigits(s)
}

func bandLabel(rat, band string) string {
	if band == "" {
		return ""
	}
	switch rat {
	case "NR":
		return "n" + band
	case "LTE":
		return "B" + band
	}
	return band
}

// parseSCSKHz accepts both qmodem's numeric index (0..4) and a kHz value.
func parseSCSKHz(s string) *int {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	if n >= 0 && n <= 4 {
		return scsKHz(n)
	}
	switch n {
	case 15, 30, 60, 120, 240:
		return &n
	}
	return nil
}

func scsKHz(index int) *int {
	if index < 0 || index > 4 {
		return nil
	}
	v := 15 << uint(index)
	return &v
}

func scsIndex(s, rat string) (int, error) {
	if rat == "LTE" {
		return 0, nil
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 1, nil // 30 kHz, Fibocom's default
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("invalid SCS")
	}
	switch n {
	case 0, 1, 2, 3, 4:
		return n, nil
	case 15:
		return 0, nil
	case 30:
		return 1, nil
	case 60:
		return 2, nil
	case 120:
		return 3, nil
	case 240:
		return 4, nil
	}
	return 0, fmt.Errorf("unsupported SCS")
}

func rawHas(m map[string]any, key string) bool {
	v, ok := m[key]
	return ok && v != nil
}

func firstField(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			if s := anyString(v); s != "" {
				return s
			}
		}
	}
	for k, v := range m {
		for _, key := range keys {
			if strings.EqualFold(k, key) {
				if s := anyString(v); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func anyString(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == math.Trunc(t) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case nil:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func stringifyMap(m map[string]any) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = anyString(v)
	}
	return out
}

func numField(m map[string]any, keys ...string) *float64 {
	if v, ok := numFieldOK(m, keys...); ok {
		return &v
	}
	return nil
}

func numFieldOK(m map[string]any, keys ...string) (float64, bool) {
	s := firstField(m, keys...)
	if s == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func lookupRaw(m map[string]json.RawMessage, key string) (json.RawMessage, bool) {
	if v, ok := m[key]; ok {
		return v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return nil, false
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}
