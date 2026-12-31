package cmd

import (
	"reflect"
	"testing"
)

// TestFmtdateTimeZoneConvertsOffsetTimes verifies that --time-zone also
// converts timestamps that carry their own UTC offset into that zone,
// instead of formatting them in the offset they were written with.
func TestFmtdateTimeZoneConvertsOffsetTimes(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "t\n2024-01-01T00:00:00Z\n2024-01-01 00:00:00\n")
	out, _ := runAccuracyCLI(t, "fmtdate", "-f", "1", "-z", "Asia/Shanghai", input)
	want := [][]string{{"t"}, {"2024-01-01 08:00:00"}, {"2024-01-01 00:00:00"}}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
