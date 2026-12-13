package main

import "testing"

func TestParseScanStartHeight(t *testing.T) {
	for _, tc := range []struct{ input string; want int64 }{
		{"0", 0}, {"1", 1}, {"840000", 840000},
	} {
		got, err := strconvParseStartHeight(tc.input)
		if err != nil || got != tc.want { t.Fatalf("parse %q: got %d, err %v; want %d", tc.input, got, err, tc.want) }
	}
}

func TestParseScanStartHeightRejectsUnsafeValues(t *testing.T) {
	for _, input := range []string{"", "-1", "1.5", "12x", " 3 ", "+2"} {
		if _, err := strconvParseStartHeight(input); err == nil { t.Errorf("expected %q to be rejected", input) }
	}
}
