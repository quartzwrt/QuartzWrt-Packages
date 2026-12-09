package qmodem

import "testing"

func TestBandFromNRARFCN(t *testing.T) {
	cases := map[string]string{
		"":        "",
		"abc":     "",
		"627264":  "78", // n78 (FM350 serving cell)
		"620640":  "78",
		"633984":  "78",
		"428910":  "1", // n1
		"504990":  "41",
		"151632":  "28",
		"390000":  "2", // n2/n25 overlap resolved to n2 first
		"400000":  "25",
		"680000":  "77", // n77 above the n78 range
		"693333":  "79",
		"6502788": "", // out of every known range (garbage from some firmware)
	}
	for in, want := range cases {
		if got := BandFromNRARFCN(in); got != want {
			t.Fatalf("BandFromNRARFCN(%q)=%q want %q", in, got, want)
		}
	}
}
