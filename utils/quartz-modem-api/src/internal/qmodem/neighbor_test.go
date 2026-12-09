package qmodem

import (
	"fmt"
	"strings"
	"testing"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

func TestParseNeighborResultFibocomFixed(t *testing.T) {
	raw := []byte(`{"neighborcell":{
		"NR":[
			{"tac":"7914240","cellid":"123","arfcn":"627264","pci":"161","band":"78","bandwidth":"100","ss_sinr":"27","rxlev":"-73","ss_rsrp":"-73","ss_rsrq":"-11"},
			{"tac":"7914240","cellid":"","arfcn":"636666","pci":"203","band":"78","bandwidth":"100","ss_sinr":"8.5","rxlev":"-92","ss_rsrp":"-92","ss_rsrq":"-13"}
		],
		"LTE":[
			{"tac":"51712","cellid":"456","arfcn":"1650","pci":"302","band":"3","bandwidth":"20","rxlev":"-91","rsrp":"-101","rsrq":"-16","sinr":"7.5"}
		],
		"lockcell_status":{"Status":"lock","Rat":"NR","Lock Type":"pci","ARFCN":"627264","PCI":"161","SCS":"1","NR BAND":"78"},
		"lockcell_boot_hook":{"enabled":true,"delay":"15","at_cmds":["AT+GTCELLLOCK=1,1,0,627264,161,1,5078"]}
	}}`)
	res, err := ParseNeighborResult(raw, "fibocom wireless inc.", "8_1")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Supported || len(res.Neighbors) != 3 {
		t.Fatalf("supported=%v neighbors=%d", res.Supported, len(res.Neighbors))
	}
	if got := res.Neighbors[0]; got.RAT != "NR" || got.PCI != "161" || got.Band != "78" ||
		got.BandLabel != "n78" || got.RSRP == nil || *got.RSRP != -73 ||
		got.SINR == nil || *got.SINR != 27 || got.Legacy {
		t.Fatalf("first neighbor: %+v", got)
	}
	lte := res.Neighbors[2]
	if lte.RAT != "LTE" || lte.BandLabel != "B3" || lte.RSRQ == nil || *lte.RSRQ != -16 {
		t.Fatalf("lte neighbor: %+v", lte)
	}
	if res.Lock == nil || !res.Lock.Locked || res.Lock.RAT != "NR" || res.Lock.PCI != "161" ||
		res.Lock.ARFCN != "627264" || res.Lock.Band != "78" || res.Lock.SCS != "30" ||
		res.Lock.LockType != "pci" {
		t.Fatalf("lock: %+v", res.Lock)
	}
	if res.BootHook == nil || !res.BootHook.Enabled || len(res.BootHook.ATCMDs) != 1 {
		t.Fatalf("boot hook: %+v", res.BootHook)
	}
}

func TestParseNeighborResultFibocomLegacy(t *testing.T) {
	raw := []byte(`{"neighborcell":{
		"NR":[{"tac":"7914240","cellid":"","arfcn":"627264","pci":"161","band":"78","ss_sinr":"100","rxlev":"105","ss_rsrp":"84"}],
		"LTE":[{"tac":"51712","cellid":"456","arfcn":"1650","pci":"302","bandwidth":"3","rxlev":"20","rsrp":"91","rsrq":"52"}],
		"lockcell_status":{"Status":"unlock","Rat":"","Lock Type":"","ARFCN":"","PCI":"","SCS":"","NR BAND":""},
		"lockcell_boot_hook":{"enabled":false,"delay":"15","at_cmds":[]}
	}}`)
	res, err := ParseNeighborResult(raw, "Fibocom Wireless Inc.", "8_1")
	if err != nil {
		t.Fatal(err)
	}
	nr := findByRAT(res.Neighbors, "NR")
	if nr == nil || nr.RSRP == nil || *nr.RSRP != -73 || nr.SINR == nil || *nr.SINR != 29 ||
		nr.RSRQ != nil || !nr.Legacy {
		t.Fatalf("legacy NR: %+v", nr)
	}
	lte := findByRAT(res.Neighbors, "LTE")
	if lte == nil || lte.Band != "3" || lte.RSRP == nil || *lte.RSRP != -89 || lte.RSRQ != nil || !lte.Legacy {
		t.Fatalf("legacy LTE: %+v", lte)
	}
	if res.Lock == nil || res.Lock.Locked {
		t.Fatalf("lock should be unlocked: %+v", res.Lock)
	}
}

func TestParseNeighborResultQuectel(t *testing.T) {
	raw := []byte(`{"neighborcell":{
		"NR":[{"arfcn":"627264","pci":"203","rsrp":"-92","rsrq":"-13","neighbourcell":"neighbourcell intra"}],
		"LTE":[{"arfcn":"1650","pci":"302","rsrp":"-101","rsrq":"-16","neighbourcell":"neighbourcell inter"}],
		"lockcell_status":{"LTE":"unlock","NR":"locked","NR_Freq":"627264","NR_PCI":"161","NR_SCS":"1","NR_Band":"78"},
		"lockcell_boot_hook":{"enabled":false,"delay":"15","at_cmds":[]}
	}}`)
	res, err := ParseNeighborResult(raw, "quectel", "2_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Neighbors) != 2 || res.Neighbors[0].Relation != "intra" || res.Neighbors[1].Relation != "inter" {
		t.Fatalf("neighbors: %+v", res.Neighbors)
	}
	if res.Lock == nil || !res.Lock.Locked || res.Lock.RAT != "NR" || res.Lock.PCI != "161" || res.Lock.SCS != "30" {
		t.Fatalf("lock: %+v", res.Lock)
	}
}

func TestParseNeighborResultOpenluatUnsupported(t *testing.T) {
	raw := []byte(`{"neighborcell":{
		"NR":[],"LTE":[],
		"lockcell_status":{"Status":"scan-only","Cell lock":"AT*CELL is not supported on Air724UG"}
	}}`)
	res, err := ParseNeighborResult(raw, "openluat", "3_1")
	if err != nil {
		t.Fatal(err)
	}
	if res.Supported || res.UnsupportedNote == "" {
		t.Fatalf("support: %v %q", res.Supported, res.UnsupportedNote)
	}
}

func TestBuildCellLockParams(t *testing.T) {
	p, err := BuildCellLockParams(CellLockRequest{RAT: "NR", PCI: "161", ARFCN: "627264", Band: "n78", SCS: "30", BootHook: true})
	if err != nil {
		t.Fatal(err)
	}
	if p.RATCode != 1 || p.Band != "78" || p.SCSIndex != 1 || p.SCSKHz == nil || *p.SCSKHz != 30 || !p.BootHook {
		t.Fatalf("nr params: %+v", p)
	}
	p, err = BuildCellLockParams(CellLockRequest{RAT: "LTE", ARFCN: "1650", Band: "B3"})
	if err != nil {
		t.Fatal(err)
	}
	if p.RATCode != 0 || p.Band != "3" || p.PCI != "" || p.SCSIndex != 0 {
		t.Fatalf("lte params: %+v", p)
	}
	if _, err := BuildCellLockParams(CellLockRequest{RAT: "NR", PCI: "161", Band: "78"}); err == nil {
		t.Fatal("missing ARFCN accepted")
	}
	if _, err := BuildCellLockParams(CellLockRequest{RAT: "NR", PCI: "1200", ARFCN: "627264", Band: "78"}); err == nil {
		t.Fatal("out-of-range PCI accepted")
	}
	if _, err := BuildCellLockParams(CellLockRequest{RAT: "LTE", PCI: "600", ARFCN: "1650"}); err == nil {
		t.Fatal("out-of-range LTE PCI accepted")
	}
	if _, err := BuildCellLockParams(CellLockRequest{RAT: "NR", ARFCN: "627264", Band: "78", SCS: "100"}); err == nil {
		t.Fatal("invalid SCS accepted")
	}
	if _, err := BuildCellLockParams(CellLockRequest{RAT: "WCDMA", ARFCN: "10700"}); err == nil {
		t.Fatal("unsupported RAT accepted")
	}
}

func TestParseCellLockApplyErrors(t *testing.T) {
	if _, err := parseCellLockApply([]byte(`{"result":{"setlockcell":"AT+GTCELLLOCK=1,1,0,627264,161,1,5078\r\nERROR"}}`), "8_1", "NR", "161", "627264", "78", nil, false); err == nil {
		t.Fatal("AT ERROR accepted")
	}
	if _, err := parseCellLockApply([]byte(`{"result":{"status":"unsupported","setlockcell":"unsupported"}}`), "8_1", "NR", "", "", "", nil, false); err == nil {
		t.Fatal("unsupported accepted")
	}
	res, err := parseCellLockApply([]byte(`{"result":{"setlockcell":"AT+GTCELLLOCK=1,1,0,627264,161,1,5078\r\nOK"}}`), "8_1", "NR", "161", "627264", "78", nil, false)
	if err != nil || res.RAT != "NR" || res.PCI != "161" || !strings.Contains(res.Raw, "OK") {
		t.Fatalf("apply: %+v err=%v", res, err)
	}
	// qmodem Fibocom/Quectel return the same fields at the top level.
	res, err = parseCellLockApply([]byte(`{"setlockcell":"AT+GTCELLLOCK=1,1,1,620640\r\r\nOK\r","rat":"1","pci":"","arfcn":"620640","band":"78","scs":"0","boot_hook_enabled":false}`), "8_1", "NR", "", "620640", "78", nil, false)
	if err != nil || res.ARFCN != "620640" || !strings.Contains(res.Raw, "OK") {
		t.Fatalf("flat apply: %+v err=%v", res, err)
	}
}

func TestVerifyCellLockWith(t *testing.T) {
	want := &model.CellLockResult{RAT: "LTE", PCI: "162", ARFCN: "1650"}
	locked := &model.NeighborResult{Lock: &model.CellLock{RAT: "LTE", Locked: true, PCI: "162", ARFCN: "1650"}}
	unlocked := &model.NeighborResult{Lock: &model.CellLock{Locked: false}}
	seq := []*model.NeighborResult{unlocked, unlocked, locked}
	i := 0
	read := func() (*model.NeighborResult, error) {
		r := seq[i]
		if i < len(seq)-1 {
			i++
		}
		return r, nil
	}
	if err := verifyCellLockWith(read, want, false, 5, 0); err != nil {
		t.Fatalf("lock should verify: %v", err)
	}
	// NR lock accepted by firmware but never engaged.
	err := verifyCellLockWith(func() (*model.NeighborResult, error) { return unlocked, nil }, &model.CellLockResult{RAT: "NR", PCI: "161", ARFCN: "627264"}, false, 3, 0)
	if err == nil || !strings.Contains(err.Error(), "did not report an active lock") {
		t.Fatalf("inactive lock accepted: %v", err)
	}
	// Different lock than requested.
	err = verifyCellLockWith(func() (*model.NeighborResult, error) { return locked, nil }, &model.CellLockResult{RAT: "NR", PCI: "161", ARFCN: "627264"}, false, 3, 0)
	if err == nil || !strings.Contains(err.Error(), "different active cell lock") {
		t.Fatalf("mismatched lock accepted: %v", err)
	}
	// Busy port: cannot verify.
	err = verifyCellLockWith(func() (*model.NeighborResult, error) { return nil, fmt.Errorf("busy") }, want, false, 3, 0)
	if err == nil || !strings.Contains(err.Error(), "could not verify") {
		t.Fatalf("busy lock: %v", err)
	}
	// Unlock verification: locked then unlocked.
	j := 0
	useq := []*model.NeighborResult{locked, unlocked}
	err = verifyCellLockWith(func() (*model.NeighborResult, error) {
		r := useq[j]
		if j < len(useq)-1 {
			j++
		}
		return r, nil
	}, nil, true, 3, 0)
	if err != nil {
		t.Fatalf("unlock should verify: %v", err)
	}
	// Unlock still locked.
	err = verifyCellLockWith(func() (*model.NeighborResult, error) { return locked, nil }, nil, true, 3, 0)
	if err == nil || !strings.Contains(err.Error(), "still reports") {
		t.Fatalf("locked unlock accepted: %v", err)
	}
}

func TestParseNeighborResultFM350(t *testing.T) {
	// FM350 (MediaTek) GTCCINFO: the serving/neighbour cells may omit <band>,
	// SS-SINR is already dB, and neighbour RxLev/SS-RSRP can be out of range
	// (qmodem drops those fields before the adapter sees them).
	raw := []byte(`{"neighborcell":{
		"NR":[
			{"tac":"7914240","cellid":"32416137860","arfcn":"627264","pci":"159","band":"","bandwidth":"100","ss_sinr":"24","rxlev":"-91","ss_rsrp":"-91","ss_rsrq":"-11"},
			{"tac":"268435455","cellid":"268435455","arfcn":"633984","pci":"582","band":"","bandwidth":"","ss_sinr":"","rxlev":"-112","ss_rsrp":"-112","ss_rsrq":"-11.5"}
		],
		"LTE":[],
		"lockcell_status":{"Status":"lock","Rat":"NR","Lock Type":"pci","ARFCN":"627264","PCI":"159","NR BAND":"78"},
		"lockcell_boot_hook":{"enabled":false,"delay":"15","at_cmds":[]}
	}}`)
	res, err := ParseNeighborResult(raw, "fibocom wireless inc.", "1_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Neighbors) != 2 {
		t.Fatalf("neighbors=%d", len(res.Neighbors))
	}
	n := res.Neighbors[0]
	if n.RAT != "NR" || n.PCI != "159" || n.Band != "78" || n.BandLabel != "n78" ||
		n.RSRP == nil || *n.RSRP != -91 || n.SINR == nil || *n.SINR != 24 ||
		n.RSRQ == nil || *n.RSRQ != -11 {
		t.Fatalf("fm350 neighbor: %+v", n)
	}
	// Band is derived from the NR-ARFCN when GTCCINFO omits it.
	if res.Neighbors[1].Band != "78" || res.Neighbors[1].BandLabel != "n78" {
		t.Fatalf("derived band: %+v", res.Neighbors[1])
	}
	if res.Lock == nil || !res.Lock.Locked || res.Lock.RAT != "NR" || res.Lock.PCI != "159" ||
		res.Lock.ARFCN != "627264" || res.Lock.Band != "78" {
		t.Fatalf("fm350 lock: %+v", res.Lock)
	}
}

func TestBuildCellLockParamsDerivesBand(t *testing.T) {
	p, err := BuildCellLockParams(CellLockRequest{RAT: "NR", PCI: "900", ARFCN: "620640", SCS: "30"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Band != "78" {
		t.Fatalf("derived band: %+v", p)
	}
	p, err = BuildCellLockParams(CellLockRequest{RAT: "NR", PCI: "159", ARFCN: "428910"})
	if err != nil || p.Band != "1" {
		t.Fatalf("n1 derived band: %+v err=%v", p, err)
	}
}

func findByRAT(list []model.Neighbor, rat string) *model.Neighbor {
	for i := range list {
		if list[i].RAT == rat {
			return &list[i]
		}
	}
	return nil
}
