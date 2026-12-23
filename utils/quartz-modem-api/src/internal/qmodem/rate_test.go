package qmodem

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCalcRate(t *testing.T) {
	// 5000 bytes over 5s = 1000 B/s; 2000 bytes = 400 B/s.
	if rx, tx := calcRate(1000, 500, 1000, 6000, 2500, 6000); rx != 1000 || tx != 400 {
		t.Fatalf("calcRate=%d,%d want 1000,400", rx, tx)
	}
	// Counter reset / interface rebuild: negative deltas clamp to zero.
	if rx, tx := calcRate(9000, 4000, 1000, 1000, 500, 3000); rx != 0 || tx != 0 {
		t.Fatalf("counter reset must clamp: %d,%d", rx, tx)
	}
	// Non-positive interval is not usable.
	if rx, tx := calcRate(1000, 500, 1000, 2000, 600, 1000); rx != 0 || tx != 0 {
		t.Fatalf("zero dt must be zero: %d,%d", rx, tx)
	}
}

func writeCounters(t *testing.T, sysfsNetDir, ifname string, rx, tx int64) {
	t.Helper()
	dir := filepath.Join(sysfsNetDir, ifname, "statistics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rx_bytes"), []byte(jsonInt(rx)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tx_bytes"), []byte(jsonInt(tx)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestNetRateSamplesAndState(t *testing.T) {
	root := t.TempDir()
	netdir := filepath.Join(root, "net")
	stateDir := filepath.Join(root, "state")

	prevPrime := ratePrimeWindow
	ratePrimeWindow = 20 * time.Millisecond
	defer func() { ratePrimeWindow = prevPrime }()

	writeCounters(t, netdir, "eth2", 1000, 200)
	// First sample has no baseline: a short prime window is measured.
	go func() {
		time.Sleep(5 * time.Millisecond)
		writeCounters(t, netdir, "eth2", 2000, 300)
	}()
	rx, tx, ok := netRate("8_1", "eth2", netdir, stateDir)
	if !ok {
		t.Fatal("first sample must succeed")
	}
	if rx <= 0 || tx <= 0 {
		t.Fatalf("primed rates must be positive: %d,%d", rx, tx)
	}

	// Rewrite the baseline 5s back, add 5000/1500 bytes: exact rates.
	statePath := filepath.Join(stateDir, "rate-8_1.json")
	st, has := loadRateState(statePath, "eth2")
	if !has {
		t.Fatal("state file must exist after first sample")
	}
	writeCounters(t, netdir, "eth2", st.RxBytes+5000, st.TxBytes+1500)
	st.TimeMs -= 5000
	raw, _ := json.Marshal(st)
	if err := os.WriteFile(statePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rx, tx, ok = netRate("8_1", "eth2", netdir, stateDir)
	if !ok || rx < 990 || rx > 1000 || tx < 297 || tx > 300 {
		t.Fatalf("delta rate=%d,%d ok=%v want ~1000,~300", rx, tx, ok)
	}
	// A second call inside the minimum interval keeps the stored rate and
	// does not rebase on a tiny interval.
	rx2, tx2, ok := netRate("8_1", "eth2", netdir, stateDir)
	if !ok || rx2 != rx || tx2 != tx {
		t.Fatalf("rapid repeat=%d,%d ok=%v want %d,%d", rx2, tx2, ok, rx, tx)
	}

	// Counter reset: clamp to zero and rebase.
	st, _ = loadRateState(statePath, "eth2")
	writeCounters(t, netdir, "eth2", 10, 5)
	st.TimeMs -= 5000
	raw, _ = json.Marshal(st)
	_ = os.WriteFile(statePath, raw, 0o644)
	rx, tx, ok = netRate("8_1", "eth2", netdir, stateDir)
	if !ok || rx != 0 || tx != 0 {
		t.Fatalf("reset rate=%d,%d ok=%v want 0,0", rx, tx, ok)
	}

	// Interface switch discards the old baseline (fresh prime path).
	writeCounters(t, netdir, "wwan0", 50, 25)
	if _, _, ok := netRate("8_1", "wwan0", netdir, stateDir); !ok {
		t.Fatal("switching interface must re-prime")
	}

	// Missing interface / invalid names fail closed.
	if _, _, ok := netRate("8_1", "eth9", netdir, stateDir); ok {
		t.Fatal("missing interface must report ok=false")
	}
	if _, _, ok := netRate("8_1", "../etc", netdir, stateDir); ok {
		t.Fatal("path traversal must be rejected")
	}
	if _, _, ok := netRate("bad section", "eth2", netdir, stateDir); ok {
		t.Fatal("invalid section must be rejected")
	}
}

func TestValidIfaceName(t *testing.T) {
	for _, name := range []string{"eth2", "wwan0", "wwan0.1", "br-lan", "usb_0"} {
		if !validIfaceName(name) {
			t.Fatalf("%q should be valid", name)
		}
	}
	for _, name := range []string{"", "../x", "eth 2", "a/b", "this-name-is-too-long"} {
		if validIfaceName(name) {
			t.Fatalf("%q should be invalid", name)
		}
	}
}
