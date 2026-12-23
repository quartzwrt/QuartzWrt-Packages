package qmodem

import (
	"errors"
	"strings"
	"testing"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

type fixtureFetch map[string]string

func (f fixtureFetch) fetch(method, section string) ([]byte, error) {
	if v, ok := f[section+"."+method]; ok {
		return []byte(v), nil
	}
	return nil, errors.New("not found")
}

func quectelFixture(section string) fixtureFetch {
	f := fixtureFetch{}
	put := func(method, body string) { f[section+"."+method] = body }
	put("base_info", `{"modem_info":[
		{"key":"name","value":"RM500U-CN","class":"base"},
		{"key":"manufacturer","value":"Quectel","class":"base"},
		{"key":"revision","value":"RM500UCNCAR03A09M4G","class":"base"},
		{"key":"at_port","value":"/dev/ttyUSB3","class":"base"},
		{"key":"temperature","value":"42.5 °C","class":"base"},
		{"key":"voltage","value":"3131 mV","class":"base"},
		{"key":"connect_status","value":"Yes","class":"base"}]}`)
	put("network_info", `{"modem_info":[
		{"key":"ISP","value":"中国联通","class":"network"},
		{"key":"Network Type","value":"5G NSA","class":"network"},
		{"key":"CQI UL","value":"6","class":"network"},
		{"key":"CQI DL","value":"5","class":"network"},
		{"key":"AMBR UL","value":"100","class":"network"},
		{"key":"AMBR DL","value":"500","class":"network"},
		{"key":"IP Address","value":"10.42.7.23","class":"network"},
		{"key":"Rx Rate","value":"18.2 MB/s","class":"network"},
		{"key":"Tx Rate","value":"2.4 MB/s","class":"network"}]}`)
	put("cell_info", `{"modem_info":[
		{"key":"network_mode","value":"NR5G-SA Mode","class":"cell"},
		{"key":"Duplex Mode","value":"TDD","class":"cell"},
		{"key":"MCC","value":"460","class":"cell"},
		{"key":"MNC","value":"01","class":"cell"},
		{"key":"TAC","value":"78C300","class":"cell"},
		{"key":"Cell ID","value":"78C088002","class":"cell"},
		{"key":"Physical Cell ID","value":"161","class":"cell"},
		{"key":"ARFCN","value":"627264","class":"cell"},
		{"key":"Band","value":"78","class":"cell"},
		{"key":"UL Bandwidth","value":"400","class":"cell"},
		{"key":"DL Bandwidth","value":"400","class":"cell"},
		{"key":"SCS","value":"30","class":"cell"},
		{"key":"RSRP","value":"-78 dBm","min_value":"-140","max_value":"-44","unit":"dBm","type":"progress_bar","class":"cell"},
		{"key":"RSRQ","value":"-11.0 dB","min_value":"-19.5","max_value":"-3","unit":"dB","type":"progress_bar","class":"cell"},
		{"key":"SINR","value":"22 dB","min_value":"0","max_value":"30","unit":"dB","type":"progress_bar","class":"cell"},
		{"key":"RSSI","value":"-51 dBm","min_value":"-120","max_value":"-20","unit":"dBm","type":"progress_bar","class":"cell"}]}`)
	put("get_current_band", `{"current_band":{"status":"ok","vendor":"quectel","network_mode":"EN-DC","cells":[
		{"role":"pcc","rat":"LTE","band":"3","band_name":"LTE B3","channel":"1300","channel_type":"EARFCN","pci":"293","ul_bandwidth":"20","dl_bandwidth":"20","scs":""},
		{"role":"nsa","rat":"NR","band":"78","band_name":"NR n78","channel":"627264","channel_type":"NR-ARFCN","pci":"293","ul_bandwidth":"","dl_bandwidth":"100","scs":"30kHz"}]}}`)
	put("dial_status", `{"running":"true"}`)
	put("get_stats", `{"available":true,"updated_at":1760000000,"total_rx_bytes":3832000000,"total_tx_bytes":46180000000}`)
	put("get_traffic_reset_schedule", `{"enabled":true,"reset_type":"monthly","hour":0,"day":1}`)
	put("sim_info", `{"modem_info":[{"key":"SIM Status","value":"ready"},{"key":"ISP","value":"46001"},{"key":"SIM Slot","value":"1"}]}`)
	put("get_sim_switch_capabilities", `{"supportSwitch":"0"}`)
	put("get_sim_slot", `{"slot":"1"}`)
	put("get_mode", `{"mode":"qmi"}`)
	put("get_network_prefer", `{"network_prefer":{"3G":"0","4G":"1","5G":"1"}}`)
	put("get_lockband", `{"band_class":"NR","lock_band":"41,78,79"}`)
	return f
}

func TestBandwidthMHz(t *testing.T) {
	cases := map[string]string{"": "", "20M": "20", "100M": "100", "100 MHz": "100", "30MHz": "30", "1.4": "1.4"}
	for in, want := range cases {
		if got := BandwidthMHz(in); got != want {
			t.Fatalf("BandwidthMHz(%q)=%q want %q", in, got, want)
		}
	}
}

func TestRateBps(t *testing.T) {
	cases := map[string]int64{
		"18.2 MB/s": 18200000,
		"2.4 MB/s":  2400000,
		"1.0 Mbps":  125000,
		"512 KB/s":  512000,
	}
	for in, want := range cases {
		if got, ok := rateBps(in); !ok || got != want {
			t.Fatalf("rateBps(%q)=%d,%v want %d", in, got, ok, want)
		}
	}
}

func TestParseSections(t *testing.T) {
	raw := `
qmodem.1_1_4=modem-device
qmodem.1_1_4.alias='主模组'
qmodem.1_1_4.name='FM150-AE'
qmodem.1_1_4.state='enabled'
qmodem.1_1_4.path='/sys/bus/usb/devices/1-1.4'
qmodem.2_1=modem-device
qmodem.2_1.alias='备援模组'
qmodem.2_1.state='disabled'
qmodem.3_1=modem-slot
`
	rows := ParseSections(raw)
	if len(rows) != 1 || rows[0].ID != "1_1_4" || rows[0].Alias != "主模组" ||
		rows[0].Model != "FM150-AE" || rows[0].Path != "/sys/bus/usb/devices/1-1.4" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestCollectQuectel(t *testing.T) {
	c := &Collector{Fetch: quectelFixture("modem1").fetch, Series: func(string) *model.Series {
		return &model.Series{Step: 10, RSRP: []int64{-80, -78}}
	}}
	m, errs := c.collect("modem1")
	if m == nil || len(errs) != 0 {
		t.Fatalf("collect: modem=%v errs=%v", m, errs)
	}
	if m.ID != "modem1" || m.Model != "RM500U-CN" || m.Vendor != "quectel" {
		t.Fatalf("base: %+v", m)
	}
	if m.Firmware != "RM500UCNCAR03A09M4G" || m.TempC == nil || *m.TempC != 42.5 {
		t.Fatalf("firmware/temp: %+v", m)
	}
	if m.Operator != "中国联通" || m.NetworkType != "5G NSA" || m.NetworkMode != "5G NSA" {
		t.Fatalf("network: %+v", m)
	}
	if m.CQIUL != 6 || m.CQIDL != 5 || m.AMBRUL != 100 || m.AMBRDL != 500 {
		t.Fatalf("cqi/ambr: %+v", m)
	}
	if m.Dial == nil || !m.Dial.Running || m.Dial.IPv4 != "10.42.7.23" ||
		m.Dial.RxBps != 18200000 || m.Dial.TxBps != 2400000 {
		t.Fatalf("dial: %+v", m.Dial)
	}
	if m.Signal == nil || m.Signal.RSRP == nil || *m.Signal.RSRP != -78 ||
		m.Signal.QualityPct == nil || *m.Signal.QualityPct != 64.6 {
		t.Fatalf("signal: %+v", m.Signal)
	}
	if m.Signal.Series == nil || len(m.Signal.Series.RSRP) != 2 {
		t.Fatalf("series: %+v", m.Signal.Series)
	}
	if m.CellInfo == nil || m.CellInfo.MCC != "460" || m.CellInfo.CellID != "78C088002" {
		t.Fatalf("cell: %+v", m.CellInfo)
	}
	if len(m.ServingCells) != 2 || m.ServingCells[1].Band != "NR n78" {
		t.Fatalf("serving: %+v", m.ServingCells)
	}
	// Quectel stats are modem-view; host view swaps rx/tx.
	if m.Traffic == nil || !m.Traffic.Available || m.Traffic.RxBytes != 46180000000 ||
		m.Traffic.TxBytes != 3832000000 {
		t.Fatalf("traffic swap: %+v", m.Traffic)
	}
	if m.Traffic.Reset == nil || m.Traffic.Reset.Type != "monthly" {
		t.Fatalf("reset: %+v", m.Traffic.Reset)
	}
	if m.SIM == nil || m.SIM.Status != "ready" || m.SIM.Slot != "1" || m.SIM.Switchable {
		t.Fatalf("sim: %+v", m.SIM)
	}
	if m.Settings == nil || m.Settings.USBMode != "qmi" || m.Settings.Prefer != "4G+5G" ||
		len(m.Settings.Lockband) != 1 || m.Settings.Lockband[0] != "NR:41,78,79" {
		t.Fatalf("settings: %+v", m.Settings)
	}
	if !m.Capabilities.Stats || m.Capabilities.SIMSwitch || !m.Capabilities.Temp || !m.Capabilities.CurrentBand {
		t.Fatalf("caps: %+v", m.Capabilities)
	}
}

func TestCollectGenericStub(t *testing.T) {
	f := fixtureFetch{
		"modem1.base_info":                   `{"modem_info":[{"key":"name","value":"Unknown Module"}]}`,
		"modem1.network_info":                `{"modem_info":[]}`,
		"modem1.cell_info":                   `{"modem_info":[]}`,
		"modem1.get_current_band":            `{"current_band":{"status":"unsupported","vendor":"generic","cells":[]}}`,
		"modem1.dial_status":                 `{"running":"false"}`,
		"modem1.get_stats":                   `{"available":false,"updated_at":0,"total_rx_bytes":0,"total_tx_bytes":0}`,
		"modem1.get_traffic_reset_schedule":  `{"enabled":false}`,
		"modem1.sim_info":                    `{"modem_info":[]}`,
		"modem1.get_sim_switch_capabilities": `{"supportSwitch":"0"}`,
		"modem1.get_sim_slot":                `{"slot":""}`,
		"modem1.get_mode":                    `{}`,
		"modem1.get_network_prefer":          `{}`,
		"modem1.get_lockband":                `{}`,
	}
	c := &Collector{Fetch: f.fetch}
	m, errs := c.collect("modem1")
	if m == nil || len(errs) != 0 {
		t.Fatalf("modem=%v errs=%v", m, errs)
	}
	if m.Traffic == nil || m.Traffic.Available || m.Capabilities.Stats {
		t.Fatalf("stats stub must stay unavailable: %+v", m.Traffic)
	}
	if m.SIM != nil && m.SIM.Switchable {
		t.Fatal("sim switch must be false on stub")
	}
	if m.Capabilities.CurrentBand {
		t.Fatal("current_band must be false on unsupported")
	}
}

func TestCollectErrorIsolation(t *testing.T) {
	f := quectelFixture("modem1")
	delete(f, "modem1.get_current_band")
	c := &Collector{Fetch: f.fetch}
	m, errs := c.collect("modem1")
	if m == nil {
		t.Fatal("modem must survive a failed optional block")
	}
	if len(m.ServingCells) != 0 {
		t.Fatalf("failed block must be omitted: %+v", m.ServingCells)
	}
	found := false
	for _, e := range errs {
		if strings.Contains(e, "modem1.get_current_band failed") {
			found = true
		}
	}
	if !found {
		t.Fatalf("want read error, got %v", errs)
	}
}

func TestSnapshotAndSignal(t *testing.T) {
	f := quectelFixture("modem1")
	c := &Collector{Fetch: f.fetch, USBSpeed: func(string) (int, string) { return 5000, "3.20" }}
	snap, err := c.Snapshot("modem1")
	if err != nil {
		t.Fatal(err)
	}
	if snap.APIVersion != model.APIVersion || snap.Modem == nil || snap.Modem.USBSpeedMbps != 5000 {
		t.Fatalf("snapshot: %+v", snap)
	}
	sig, err := c.Signal("modem1")
	if err != nil {
		t.Fatal(err)
	}
	if sig.ModemID != "modem1" || sig.Signal == nil || sig.ServingCells == nil {
		t.Fatalf("signal: %+v", sig)
	}
	if _, err := c.Snapshot("../bad"); err == nil {
		t.Fatal("invalid section must be rejected")
	}
}

func TestInfo(t *testing.T) {
	c := &Collector{Sections: func() []model.ModemSummary {
		return []model.ModemSummary{{ID: "1_1_4", Alias: "主模组", Model: "FM150-AE"}}
	}}
	info := c.Info()
	if info.APIVersion != model.APIVersion || len(info.Modems) != 1 ||
		info.Modems[0].Alias != "主模组" || info.Modems[0].Model != "FM150-AE" {
		t.Fatalf("info: %+v", info)
	}
}

func TestParseCurrentBand(t *testing.T) {
	cells, mode, status, ok := ParseCurrentBand([]byte(`{"current_band":{"status":"ok","network_mode":"NR5G-SA","cells":[{"role":"pcc","rat":"NR","band":"78","band_name":"NR n78","channel":"627264","pci":"161","dl_bandwidth":"100MHz"}]}}`))
	if !ok || status != "ok" || mode != "5G SA" || len(cells) != 1 {
		t.Fatalf("parse: %v %q %q %v", cells, mode, status, ok)
	}
	if cells[0].Band != "NR n78" || cells[0].DLBandwidth != "100" {
		t.Fatalf("cell: %+v", cells[0])
	}
}

func TestParseCurrentBandFM350DerivesBand(t *testing.T) {
	// FM350 SA sometimes returns an empty band/band_name; the adapter keeps
	// the qmodem label shape by deriving it from the NR-ARFCN.
	cells, _, _, ok := ParseCurrentBand([]byte(`{"current_band":{"status":"ok","network_mode":"NR5G-SA","cells":[{"role":"pcc","rat":"NR","band":"","band_name":"","channel":"620640","pci":"900","dl_bandwidth":"100"}]}}`))
	if !ok || len(cells) != 1 || cells[0].Band != "NR n78" {
		t.Fatalf("derived band: %+v ok=%v", cells, ok)
	}
}

// FM150-AE real-shape fixture (NL68K, 2026-11-30, read-only ubus). It differs
// from the Quectel fixture in important ways: network_info has no ISP/CQI/IP,
// sim_info.ISP is a PLMN, get_sim_slot is 0-based, and get_lockband is nested.
func fm150Fixture(section string) fixtureFetch {
	f := fixtureFetch{}
	put := func(method, body string) { f[section+"."+method] = body }
	put("base_info", `{"modem_info":[
		{"key":"name","value":"FM150-AE"},
		{"key":"manufacturer","value":"Fibocom Wireless Inc."},
		{"key":"revision","value":"89602.1000.00.03.07.17"},
		{"key":"at_port","value":"/dev/ttyUSB1"},
		{"key":"temperature","value":"45.3°C"},
		{"key":"voltage","value":"3801mV"},
		{"key":"connect_status","value":"Yes"}]}`)
	put("network_info", `{"modem_info":[
		{"key":"Network Type","value":"NR5G"},
		{"key":"Rx Rate","value":"364.23 Kbps"},
		{"key":"Tx Rate","value":"7.97 Kbps"}]}`)
	put("cell_info", `{"modem_info":[
		{"key":"network_mode","value":"NR5G-SA Mode"},
		{"key":"MCC","value":"460"},{"key":"MNC","value":"01"},
		{"key":"TAC","value":"7914240"},{"key":"Physical Cell ID","value":"161"},
		{"key":"ARFCN","value":"627264"},{"key":"Band","value":"78"},
		{"key":"UL Bandwidth","value":"100M"},{"key":"DL Bandwidth","value":"100M"},
		{"key":"RSRP","value":"-75","min_value":"-140","max_value":"-44"},
		{"key":"RSRQ","value":"-11","min_value":"-19.5","max_value":"-3"},
		{"key":"SINR","value":"25","min_value":"0","max_value":"30"}]}`)
	put("get_current_band", `{"current_band":{"status":"ok","vendor":"fibocom","network_mode":"NR5G-SA","cells":[{"role":"pcc","rat":"NR","band":"78","band_name":"NR n78","channel":"627264","channel_type":"NR-ARFCN","pci":"161","ul_bandwidth":"","dl_bandwidth":"","scs":""}]}}`)
	put("dial_status", `{"running":"true"}`)
	put("get_stats", `{"available":true,"updated_at":1796049820,"total_rx_bytes":822811192,"total_tx_bytes":303029651,"source":"netdev","netdev":"wwan0"}`)
	put("get_traffic_reset_schedule", `{"enabled":false,"reset_type":"monthly","hour":0,"day":1,"minute":0,"line":null}`)
	put("sim_info", `{"modem_info":[{"key":"SIM Status","value":"ready"},{"key":"ISP","value":"46001"},{"key":"SIM Slot","value":"1"}]}`)
	put("get_sim_switch_capabilities", `{"supportSwitch":"1","simSlots":["0","1"]}`)
	put("get_sim_slot", `{"sim_slot":"\n0"}`)
	put("get_mode", `{"mode":{"qmi":"1","gobinet":"0","ecm":"0","mbim":"0","rndis":"0","ncm":"0"}}`)
	put("get_network_prefer", `{"network_prefer":{"3G":"1","4G":"1","5G":"1"}}`)
	put("get_lockband", `{"lockband":{"NR":{"lock_band":["1","78"]},"LTE":{"lock_band":["1","3"]}}}`)
	return f
}

func TestCollectFM150RealShape(t *testing.T) {
	c := &Collector{Fetch: fm150Fixture("8_1").fetch}
	m, errs := c.collect("8_1")
	if m == nil || len(errs) != 0 {
		t.Fatalf("modem=%v errs=%v", m, errs)
	}
	if m.Model != "FM150-AE" || m.Vendor != "fibocom wireless inc." {
		t.Fatalf("base: %+v", m)
	}
	if m.TempC == nil || *m.TempC != 45.3 || m.VoltageMV != 3801 {
		t.Fatalf("temp/voltage: %+v", m)
	}
	if m.Operator != "中国联通" {
		t.Fatalf("operator mapping: %q", m.Operator)
	}
	if m.NetworkMode != "5G SA" {
		t.Fatalf("network mode: %q", m.NetworkMode)
	}
	if m.SIM == nil || m.SIM.Status != "ready" || m.SIM.Slot != "1" || m.SIM.Slots != 2 || !m.SIM.Switchable {
		t.Fatalf("sim: %+v", m.SIM)
	}
	if m.Signal == nil || m.Signal.RSRP == nil || *m.Signal.RSRP != -75 ||
		m.Signal.QualityPct == nil || *m.Signal.QualityPct != 67.7 {
		t.Fatalf("signal: %+v", m.Signal)
	}
	if len(m.ServingCells) != 1 || m.ServingCells[0].Band != "NR n78" {
		t.Fatalf("serving: %+v", m.ServingCells)
	}
	if m.CellInfo == nil || m.CellInfo.DLBandwidth != "100" {
		t.Fatalf("cell bandwidth: %+v", m.CellInfo)
	}
	if m.Traffic == nil || !m.Traffic.Available || m.Traffic.RxBytes != 822811192 || m.Traffic.TxBytes != 303029651 {
		t.Fatalf("traffic (fibocom netdev must not swap): %+v", m.Traffic)
	}
	if m.Settings == nil || m.Settings.USBMode != "qmi" || m.Settings.Prefer != "3G+4G+5G" {
		t.Fatalf("settings: %+v", m.Settings)
	}
	if !m.Capabilities.SIMSwitch || !m.Capabilities.Stats || !m.Capabilities.Temp || !m.Capabilities.CurrentBand {
		t.Fatalf("caps: %+v", m.Capabilities)
	}
}

func TestOperatorName(t *testing.T) {
	cases := map[string]string{
		"46001":          "中国联通",
		"46000":          "中国移动",
		"46003":          "中国电信",
		"46015":          "中国广电",
		"中国联通":           "中国联通",
		"China Unicom":   "中国联通",
		"CHN-UNICOM":     "中国联通",
		"China Mobile":   "中国移动",
		"CHN-CMCC":       "中国移动",
		"China Telecom":  "中国电信",
		"CHN-CT":         "中国电信",
		"China Broadnet": "中国广电",
		"T-Mobile":       "T-Mobile",
		"Telecom Italia": "Telecom Italia",
		"":               "",
	}
	for in, want := range cases {
		if got := OperatorName(in); got != want {
			t.Fatalf("OperatorName(%q)=%q want %q", in, got, want)
		}
	}
}

func TestOperatorNameHex(t *testing.T) {
	// FM350 +COPS UTF-16BE hex names.
	if got := OperatorName("4E2D56FD8054901A"); got != "中国联通" {
		t.Fatalf("hex unicom: %q", got)
	}
	if got := DecodeUTF16BEHex("4E2D56FD79FB52A8"); got != "中国移动" {
		t.Fatalf("hex mobile: %q", got)
	}
	// Numeric-only, short, odd-length and non-hex values must not decode.
	for _, in := range []string{"46001", "12345678", "4E2D", "4E2D56FD805", "China Unicom"} {
		if got := DecodeUTF16BEHex(in); got != "" {
			t.Fatalf("DecodeUTF16BEHex(%q)=%q want empty", in, got)
		}
	}
}

func TestPLMNFromIMSI(t *testing.T) {
	cases := map[string]string{
		"460012213298787": "46001",
		"460112213298787": "46011",
		"":                "",
		"46001":           "46001",
		"4600":            "",
		"46001X":          "",
	}
	for in, want := range cases {
		if got := PLMNFromIMSI(in); got != want {
			t.Fatalf("PLMNFromIMSI(%q)=%q want %q", in, got, want)
		}
	}
}

func TestPLMNFromISP(t *testing.T) {
	cases := map[string]string{
		"46001":        "46001",
		"460015":       "460015",
		"4600":         "",
		"46001X":       "",
		"China Unicom": "",
		"":             "",
	}
	for in, want := range cases {
		if got := PLMNFromISP(in); got != want {
			t.Fatalf("PLMNFromISP(%q)=%q want %q", in, got, want)
		}
	}
}

func TestParseInterfaceIPv4(t *testing.T) {
	if got := ParseInterfaceIPv4([]byte(`{"up":true,"ipv4-address":[{"address":"10.42.0.23/24","mask":24}]}`)); got != "10.42.0.23" {
		t.Fatalf("ipv4: %q", got)
	}
	if got := ParseInterfaceIPv4([]byte(`{"up":false,"ipv4-address":[{"address":"10.42.0.23","mask":24}]}`)); got != "" {
		t.Fatalf("down interface must be empty, got %q", got)
	}
	if got := ParseInterfaceIPv4([]byte(`{"up":true,"ipv4-address":[]}`)); got != "" {
		t.Fatalf("no address must be empty, got %q", got)
	}
}

func TestSnapshotIPFallback(t *testing.T) {
	c := &Collector{
		Fetch:   fm150Fixture("8_1").fetch,
		Network: func(section string) string { return "wwan0" },
		IPv4:    func(section, network string) string { return "10.0.0.2" },
	}
	snap, err := c.Snapshot("8_1")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Modem.Dial == nil || snap.Modem.Dial.IPv4 != "10.0.0.2" {
		t.Fatalf("dial ipv4: %+v", snap.Modem.Dial)
	}
	// No Rate reader: qmodem's network_info rates stay untouched.
	if snap.Modem.Dial.RxBps != 45528 || snap.Modem.Dial.TxBps != 996 {
		t.Fatalf("qmodem rates must be kept without overlay: %+v", snap.Modem.Dial)
	}
}

func TestSnapshotRateOverlay(t *testing.T) {
	calls := 0
	c := &Collector{
		Fetch:   fm150Fixture("8_1").fetch,
		Network: func(section string) string { return "eth2" },
		Rate: func(section, ifname string) (int64, int64, bool) {
			calls++
			if section != "8_1" || ifname != "eth2" {
				return 0, 0, false
			}
			return 123456, 7890, true
		},
	}
	snap, err := c.Snapshot("8_1")
	if err != nil {
		t.Fatal(err)
	}
	// The netdev overlay replaces qmodem's AT rates (10s cache; FM350 has none).
	if calls != 1 || snap.Modem.Dial == nil ||
		snap.Modem.Dial.RxBps != 123456 || snap.Modem.Dial.TxBps != 7890 {
		t.Fatalf("overlay dial rates: calls=%d dial=%+v", calls, snap.Modem.Dial)
	}
}

func TestSnapshotRateOverlaySkipsDisconnected(t *testing.T) {
	f := fm150Fixture("8_1")
	f["8_1.dial_status"] = `{"running":"false"}`
	c := &Collector{
		Fetch:   f.fetch,
		Network: func(section string) string { return "eth2" },
		Rate: func(section, ifname string) (int64, int64, bool) {
			t.Fatal("rate overlay must not run when dial is disconnected")
			return 0, 0, false
		},
	}
	if _, err := c.Snapshot("8_1"); err != nil {
		t.Fatal(err)
	}
}
