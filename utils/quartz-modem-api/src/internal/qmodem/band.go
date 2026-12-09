package qmodem

// NR-ARFCN to band fallback.
//
// The Fibocom FM350 (MediaTek) sometimes leaves <band> empty in +GTCCINFO
// for the SA serving cell and always omits it for neighbour cells. The UI
// still needs a band label and the cell-lock form needs a band, so derive it
// from the NR-ARFCN. The modem-reported band always wins; this table is only
// consulted when that field is absent.
//
// Ranges are from 3GPP TS 38.104. Several bands share spectrum (n1/n66,
// n41/n38/n7, n77/n78, ...), so overlapping ranges are resolved in
// deployment priority order (n78/n41/n1/n28 first for the CN market). The
// result is a display/lock hint, not a substitute for the modem's own band.

import (
	"strconv"
	"strings"
)

type nrBandRange struct {
	band string
	low  int
	high int
}

// Keep this list in sync with fibocom_nr_band_from_arfcn() in the qmodem
// fibocom vendor script.
var nrBandRanges = []nrBandRange{
	{"78", 620000, 653333},
	{"77", 653334, 680000},
	{"79", 693333, 733333},
	{"41", 499200, 537999},
	{"1", 422000, 434000},
	{"28", 151600, 160600},
	{"5", 173800, 178800},
	{"8", 185000, 192000},
	{"3", 361000, 376000},
	{"40", 460000, 480000},
	{"7", 524000, 538000},
	{"38", 514000, 524000},
	{"20", 158200, 164200},
	{"66", 434001, 440000},
	{"71", 123400, 130400},
	{"2", 386000, 398000},
	{"25", 398001, 410000},
	{"30", 470000, 480000},
	{"48", 636666, 646666},
	{"26", 162000, 166000},
	{"12", 145800, 149200},
	{"13", 149200, 151200},
	{"14", 151200, 151600},
	{"18", 172000, 175000},
	{"24", 305000, 311000},
	{"34", 402000, 405000},
	{"39", 376000, 384000},
	{"70", 399000, 404000},
	{"74", 295000, 303000},
}

// BandFromNRARFCN returns the band digits for an NR-ARFCN, or "" when the
// value is not numeric or falls outside the known ranges.
func BandFromNRARFCN(arfcn string) string {
	arfcn = strings.TrimSpace(arfcn)
	if arfcn == "" {
		return ""
	}
	value, err := strconv.Atoi(arfcn)
	if err != nil || value <= 0 {
		return ""
	}
	for _, r := range nrBandRanges {
		if value >= r.low && value <= r.high {
			return r.band
		}
	}
	return ""
}
