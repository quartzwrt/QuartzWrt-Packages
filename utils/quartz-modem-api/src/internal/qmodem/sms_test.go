package qmodem

import (
	"reflect"
	"testing"
)

func TestValidateSMSRecipient(t *testing.T) {
	cases := map[string]string{
		"138 0013 8000":     "13800138000",
		"+86 138-0013-8000": "+8613800138000",
		"(010) 12345678":    "01012345678",
	}
	for in, want := range cases {
		got, err := ValidateSMSRecipient(in)
		if err != nil || got != want {
			t.Fatalf("%q -> %q (%v), want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "12345x", "+", "123456789012345678901"} {
		if _, err := ValidateSMSRecipient(in); err == nil {
			t.Fatalf("accepted invalid number %q", in)
		}
	}
}

func TestValidateSMSContentAndIDs(t *testing.T) {
	if _, err := ValidateSMSContent("   "); err == nil {
		t.Fatal("empty content accepted")
	}
	if got, err := ValidateSMSContent("hello"); err != nil || got != "hello" {
		t.Fatalf("content: %q %v", got, err)
	}
	ids, err := ValidateSMSIDs([]int64{3, 1, 3, 0, -1})
	if err != nil || !reflect.DeepEqual(ids, []int64{3, 1}) {
		t.Fatalf("ids: %+v %v", ids, err)
	}
	if _, err := ValidateSMSIDs(nil); err == nil {
		t.Fatal("empty ids accepted")
	}
}

func TestParseSMSStorage(t *testing.T) {
	got := ParseSMSStorage("SM", "AT+CPMS?\r\r\n+CPMS: \"SM\",2,50,\"ME\",1,20,\"SM\",2,50\r\n\r\nOK\r\n")
	if got.Mem1 != "SM" || got.Mem2 != "ME" || got.Mem3 != "SM" {
		t.Fatalf("mem: %+v", got)
	}
	if got.Slots["SM"].Used != 2 || got.Slots["SM"].Total != 50 ||
		got.Slots["ME"].Used != 1 || got.Slots["ME"].Total != 20 {
		t.Fatalf("slots: %+v", got.Slots)
	}
	empty := ParseSMSStorage("SM", "")
	if empty.Slots == nil || empty.Mem1 != "SM" {
		t.Fatalf("empty: %+v", empty)
	}
}

func TestCheckSMSResult(t *testing.T) {
	if err := checkSMSResult([]byte(`{"status":"success"}`)); err != nil {
		t.Fatal(err)
	}
	if err := checkSMSResult([]byte(`{"status":"error","error":"boom"}`)); err == nil {
		t.Fatal("error status accepted")
	}
}
