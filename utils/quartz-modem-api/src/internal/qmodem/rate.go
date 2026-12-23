package qmodem

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// RateReader returns the current RX/TX rate (bytes/second) for a modem's
// data interface. ok is false when the interface counters are unavailable.
//
// Some vendors' network_info omits Rx/Tx Rate (Fibocom FM350/MediaTek does
// not implement AT+GTSTATIS), so the adapter overlays rates from the
// per-modem netdev counters, the same source quartz-daemon's fast lane uses.
type RateReader func(section, ifname string) (rxBps, txBps int64, ok bool)

const (
	rateMinInterval = 1000 * time.Millisecond
	rateFreshWindow = 30 * time.Second
)

var (
	rateStateDir    = "/tmp/quartz-modem-api"
	rateSysfsNetDir = "/sys/class/net"
	ratePrimeWindow = 250 * time.Millisecond
)

type rateState struct {
	Iface   string `json:"iface"`
	TimeMs  int64  `json:"ts_ms"`
	RxBytes int64  `json:"rx_bytes"`
	TxBytes int64  `json:"tx_bytes"`
	RxBps   int64  `json:"rx_bps"`
	TxBps   int64  `json:"tx_bps"`
}

// NetRate reads the interface byte counters and derives bytes/second from the
// previous snapshot sample. State lives in a small JSON file per section so
// the rpcd exec plugin (one process per call) keeps a baseline between calls.
func NetRate(section, ifname string) (int64, int64, bool) {
	return netRate(section, ifname, rateSysfsNetDir, rateStateDir)
}

func netRate(section, ifname, sysfsNetDir, stateDir string) (int64, int64, bool) {
	if !ValidSection(section) || !validIfaceName(ifname) || sysfsNetDir == "" || stateDir == "" {
		return 0, 0, false
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return 0, 0, false
	}
	lockPath := filepath.Join(stateDir, "rate-"+section+".lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return 0, 0, false
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return 0, 0, false
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	statePath := filepath.Join(stateDir, "rate-"+section+".json")
	prev, hasPrev := loadRateState(statePath, ifname)

	rx, tx, ok := readNetCounters(sysfsNetDir, ifname)
	if !ok {
		return 0, 0, false
	}
	nowMs := time.Now().UnixMilli()

	if hasPrev {
		dt := nowMs - prev.TimeMs
		if dt >= 0 && time.Duration(dt)*time.Millisecond < rateMinInterval {
			// Too close to the previous sample: keep the last rate and
			// the old baseline instead of dividing by a tiny interval.
			return prev.RxBps, prev.TxBps, true
		}
		if dt > 0 && time.Duration(dt)*time.Millisecond <= rateFreshWindow {
			rxBps, txBps := calcRate(prev.RxBytes, prev.TxBytes, prev.TimeMs, rx, tx, nowMs)
			saveRateState(statePath, rateState{Iface: ifname, TimeMs: nowMs, RxBytes: rx, TxBytes: tx, RxBps: rxBps, TxBps: txBps})
			return rxBps, txBps, true
		}
	}

	// No usable baseline (fresh boot / first open / stale state): measure a
	// short window so the first snapshot already carries a rate.
	startMs := nowMs
	startRx, startTx := rx, tx
	if ratePrimeWindow > 0 {
		time.Sleep(ratePrimeWindow)
	}
	rx, tx, ok = readNetCounters(sysfsNetDir, ifname)
	if !ok {
		return 0, 0, false
	}
	nowMs = time.Now().UnixMilli()
	rxBps, txBps := calcRate(startRx, startTx, startMs, rx, tx, nowMs)
	saveRateState(statePath, rateState{Iface: ifname, TimeMs: nowMs, RxBytes: rx, TxBytes: tx, RxBps: rxBps, TxBps: txBps})
	return rxBps, txBps, true
}

// calcRate converts two byte-counter samples into bytes/second. Negative
// deltas (counter reset / interface rebuild) are clamped to zero.
func calcRate(prevRx, prevTx, prevMs, curRx, curTx, curMs int64) (int64, int64) {
	dt := curMs - prevMs
	if dt <= 0 {
		return 0, 0
	}
	rx := (curRx - prevRx) * 1000 / dt
	tx := (curTx - prevTx) * 1000 / dt
	if rx < 0 {
		rx = 0
	}
	if tx < 0 {
		tx = 0
	}
	return rx, tx
}

func readNetCounters(sysfsNetDir, ifname string) (int64, int64, bool) {
	base := filepath.Join(sysfsNetDir, ifname, "statistics")
	rx, ok := readUintFile(filepath.Join(base, "rx_bytes"))
	if !ok {
		return 0, 0, false
	}
	tx, ok := readUintFile(filepath.Join(base, "tx_bytes"))
	if !ok {
		return 0, 0, false
	}
	return rx, tx, true
}

func readUintFile(path string) (int64, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func loadRateState(path, ifname string) (rateState, bool) {
	var s rateState
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 || len(raw) > 4096 {
		return s, false
	}
	if json.Unmarshal(raw, &s) != nil {
		return s, false
	}
	if s.Iface != ifname || s.TimeMs <= 0 || s.RxBytes < 0 || s.TxBytes < 0 {
		return s, false
	}
	return s, true
}

func saveRateState(path string, s rateState) {
	raw, err := json.Marshal(s)
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
	}
}

// validIfaceName keeps the sysfs path confined to one netdev entry.
func validIfaceName(name string) bool {
	if name == "" || len(name) > 15 {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}
