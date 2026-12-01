package qmodem

import (
	"reflect"
	"testing"
)

func TestParseSIMSwitch(t *testing.T) {
	caps := []byte(`{"supportSwitch":"1","simSlots":["0","1"]}`)
	slot := []byte(`{"sim_slot":"\n0"}`)
	got := ParseSIMSwitch(caps, slot)
	if !got.Supported || got.Current != "0" || !reflect.DeepEqual(got.Slots, []string{"0", "1"}) {
		t.Fatalf("sim switch: %+v", got)
	}
	none := ParseSIMSwitch([]byte(`{"supportSwitch":"0"}`), []byte(`{}`))
	if none.Supported || len(none.Slots) != 0 {
		t.Fatalf("unsupported: %+v", none)
	}
}

func TestParseAvailableDevices(t *testing.T) {
	raw := []byte(`{"devices":{
		"1-1.4":{"label":"1-1.4 [usb]","type":"usb","path":"/sys/bus/usb/devices/1-1.4"},
		"0000:00:00.0":{"label":"0000:00:00.0 [pcie]","type":"pcie","path":"/sys/bus/pci/devices/0000:00:00.0"}
	}}`)
	got := ParseAvailableDevices(raw)
	if len(got) != 2 || got[0].Type != "pcie" || got[1].ID != "1-1.4" {
		t.Fatalf("devices: %+v", got)
	}
	if got := ParseAvailableDevices([]byte(`{}`)); len(got) != 0 {
		t.Fatalf("empty devices: %+v", got)
	}
}

func TestScanModemsRejectsUnknownType(t *testing.T) {
	if _, err := ScanModems("sata"); err == nil {
		t.Fatal("unsupported scan accepted")
	}
}
