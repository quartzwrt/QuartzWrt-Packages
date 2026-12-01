package qmodem

import (
	"reflect"
	"strings"
	"testing"
)

func TestMaskIMEI(t *testing.T) {
	cases := map[string]string{
		"861234567890123": "***********0123",
		"1234":            "****",
		"":                "",
	}
	for in, want := range cases {
		if got := MaskIMEI(in); got != want {
			t.Fatalf("MaskIMEI(%q)=%q want %q", in, got, want)
		}
	}
}

func TestValidateATCommand(t *testing.T) {
	allowed := []string{"AT", "ATI", "AT+CGMM", "AT+CSQ", "AT+COPS?", "AT+GTCCINFO?", "AT+QENG=\"servingcell\"", "AT+CFUN=1", "AT+CGDCONT=1,\"IP\",\"x\"", "AT+GTACT=20", "AT+EGMR=1,7,\"x\""}
	for _, cmd := range allowed {
		if _, err := ValidateATCommand(cmd); err != nil {
			t.Fatalf("rejected AT command %q: %v", cmd, err)
		}
	}
	blocked := []string{"", "not-at", "AT\nATI", "AT\x00", "AT+" + strings.Repeat("A", 600)}
	for _, cmd := range blocked {
		if _, err := ValidateATCommand(cmd); err == nil {
			t.Fatalf("accepted invalid AT command %q", cmd)
		}
	}
}

func TestParseDNSInfo(t *testing.T) {
	got := ParseDNSInfo([]byte(`{"dns":{"ipv4_dns1":"1.1.1.1","ipv4_dns2":"1.1.1.1","ipv6_dns1":"2001:db8::1"}}`))
	if !reflect.DeepEqual(got.IPv4, []string{"1.1.1.1"}) ||
		!reflect.DeepEqual(got.IPv6, []string{"2001:db8::1"}) {
		t.Fatalf("dns: %+v", got)
	}
	if ParseDNSInfo([]byte(`{"dns":{}}`)) != nil {
		t.Fatal("empty DNS should be nil")
	}
}
