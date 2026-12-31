package cmd

import (
	"reflect"
	"testing"
)

func TestFmtdateTimeZone(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", `t
2024-01-01T00:00:00Z
2024-01-01 00:00:00
2024-01-01T00:00:00-05:00
2024-01-01 00:00:00 PST
2024-01-01 00:00:00 +0000 PST
2024-01-01 00:00:00 GMT
2024-01-01 00:00:00 CST
`)
	out, _ := runAccuracyCLI(t, "fmtdate", "-f", "1", "-z", "Asia/Shanghai", "--format", "YYYY-MM-DD hh:mm:ss ZZZ", input)
	want := [][]string{
		{"t"},
		{"2024-01-01 08:00:00 CST"},
		{"2024-01-01 00:00:00 CST"},
		{"2024-01-01 13:00:00 CST"},
		{"2024-01-01 00:00:00 PST"},
		{"2024-01-01 08:00:00 CST"},
		{"2024-01-01 08:00:00 CST"},
		{"2024-01-01 00:00:00 CST"},
	}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
