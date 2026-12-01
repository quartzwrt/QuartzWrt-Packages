package qmodem

import (
	"reflect"
	"testing"

	"github.com/quartzwrt/quartz-modem-api/internal/model"
)

func TestParseSectionOptions(t *testing.T) {
	raw := `
qmodem.main.enable_dial='1'
qmodem.8_1=modem-device
qmodem.8_1.enable_dial='0'
qmodem.8_1.apn='3gnet'
qmodem.8_1.dns_list='1.1.1.1' '8.8.8.8'
qmodem.8_1.name='fm150-ae'
qmodem.8_1.password='secret'
`
	sec := ParseSectionOptions(raw, "8_1")
	main := ParseSectionOptions(raw, "main")
	if sec.Values["apn"] != "3gnet" || sec.Values["name"] != "fm150-ae" {
		t.Fatalf("values: %+v", sec.Values)
	}
	if !reflect.DeepEqual(sec.Lists["dns_list"], []string{"1.1.1.1", "8.8.8.8"}) {
		t.Fatalf("dns: %+v", sec.Lists)
	}
	res := BuildConfigResult("8_1", main, sec, []string{"4G", "5G"}, []string{"3G", "4G", "5G"}, nil)
	if res.Dial.Enabled || !res.Dial.PasswordSet || res.Dial.APN != "3gnet" ||
		res.Dial.PDPType != "ipv4v6" || res.Dial.Auth != "none" {
		t.Fatalf("config: %+v", res)
	}
	if !reflect.DeepEqual(res.NetworkPrefer, []string{"4G", "5G"}) {
		t.Fatalf("prefer: %+v", res.NetworkPrefer)
	}
}

func TestParseSectionOptionsSingleDNS(t *testing.T) {
	sec := ParseSectionOptions("qmodem.8_1.dns_list='1.1.1.1'", "8_1")
	if !reflect.DeepEqual(sec.Lists["dns_list"], []string{"1.1.1.1"}) {
		t.Fatalf("single dns: %+v", sec)
	}
}

func TestBuildConfigResultInheritsMain(t *testing.T) {
	main := ParseSectionOptions("qmodem.main.enable_dial='1'", "main")
	sec := ParseSectionOptions("qmodem.8_1.name='fm150-ae'", "8_1")
	res := BuildConfigResult("8_1", main, sec, nil, nil, []string{"network preference unavailable"})
	if !res.Dial.Enabled || len(res.Errors) != 1 {
		t.Fatalf("inherit: %+v", res)
	}
}

func TestValidateConfigPatch(t *testing.T) {
	apn := "3gnet"
	pdp := "ipv4v6"
	idx := "2"
	auth := "pap"
	user := "user"
	pass := "p@ss"
	pin := "1234"
	dns := []string{"1.1.1.1", "8.8.8.8", "1.1.1.1"}
	metric := "11"
	enabled := true
	patch := &model.ConfigPatch{
		Enabled: &enabled, APN: &apn, PDPType: &pdp, PDPIndex: &idx,
		Auth: &auth, Username: &user, Password: &pass, PIN: &pin,
		DNS: &dns, Metric: &metric,
	}
	w, err := ValidateConfigPatch(patch)
	if err != nil {
		t.Fatal(err)
	}
	if w.Values["enable_dial"] != "1" || w.Values["apn"] != "3gnet" ||
		w.Values["pdp_type"] != "ipv4v6" || w.Values["auth"] != "pap" ||
		w.Values["password"] != "p@ss" || w.Values["pincode"] != "1234" {
		t.Fatalf("values: %+v", w.Values)
	}
	if !reflect.DeepEqual(w.Lists["dns_list"], []string{"1.1.1.1", "8.8.8.8"}) {
		t.Fatalf("dns: %+v", w.Lists)
	}

	bad := "not-an-ip"
	if _, err := ValidateConfigPatch(&model.ConfigPatch{DNS: &[]string{bad}}); err == nil {
		t.Fatal("invalid dns accepted")
	}
	badPin := "12"
	if _, err := ValidateConfigPatch(&model.ConfigPatch{PIN: &badPin}); err == nil {
		t.Fatal("invalid pin accepted")
	}
	badPDP := "ipv5"
	if _, err := ValidateConfigPatch(&model.ConfigPatch{PDPType: &badPDP}); err == nil {
		t.Fatal("invalid pdp type accepted")
	}
}

func TestValidateConfigPatchClears(t *testing.T) {
	empty := ""
	dns := []string{}
	w, err := ValidateConfigPatch(&model.ConfigPatch{APN: &empty, Password: &empty, DNS: &dns})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Values) != 0 || !reflect.DeepEqual(w.Delete, []string{"apn", "password"}) {
		t.Fatalf("clear: %+v", w)
	}
	if _, ok := w.Lists["dns_list"]; !ok {
		t.Fatalf("dns delete missing: %+v", w.Lists)
	}
}

func TestParseNetworkPreferList(t *testing.T) {
	active, options := ParseNetworkPreferState([]byte(`{"network_prefer":{"3G":"0","4G":"1","5G":"1"}}`))
	if !reflect.DeepEqual(active, []string{"4G", "5G"}) || !reflect.DeepEqual(options, []string{"3G", "4G", "5G"}) {
		t.Fatalf("prefer: %+v options: %+v", active, options)
	}
	if _, err := ValidateNetworkPrefer(nil); err == nil {
		t.Fatal("empty prefer accepted")
	}
	if _, err := ValidateNetworkPrefer([]string{"4G", "LTE"}); err == nil {
		t.Fatal("invalid prefer accepted")
	}
}

func TestParseLockbandClasses(t *testing.T) {
	raw := []byte(`{"lockband":{
		"NR":{"available_band":[{"band_id":"78","band_name":"NR_N78"},{"band_id":"41","band_name":"NR_N41"}],"lock_band":["41"]},
		"LTE":{"available_band":[{"band_id":"3"},{"band_id":"1"}],"lock_band":["1","3"]}
	}}`)
	classes, err := ParseLockbandClasses(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) != 2 || classes[0].Name != "LTE" || classes[1].Name != "NR" {
		t.Fatalf("order: %+v", classes)
	}
	if !classes[0].Unrestricted || classes[1].Unrestricted {
		t.Fatalf("unrestricted flags: %+v", classes)
	}
	if !reflect.DeepEqual(classes[1].Locked, []string{"41"}) {
		t.Fatalf("locked: %+v", classes[1])
	}

	flat, err := ParseLockbandClasses([]byte(`{"band_class":"NR","lock_band":"78,41"}`))
	if err != nil || len(flat) != 1 || !reflect.DeepEqual(flat[0].Locked, []string{"41", "78"}) {
		t.Fatalf("flat: %+v %v", flat, err)
	}
	if _, _, err := ValidateLockband("NR", []string{"78", "bad"}); err == nil {
		t.Fatal("invalid band accepted")
	}
}
