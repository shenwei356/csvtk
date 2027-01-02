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
2024-01-01 00:00:00 GMT+0000
2024-01-01 00:00:00 GMT-0000
2024-01-01 00:00:00 GMT+0100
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
		{"2024-01-01 08:00:00 CST"},
		{"2024-01-01 08:00:00 CST"},
		{"2024-01-01 07:00:00 CST"},
		{"2024-01-01 00:00:00 CST"},
	}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFmtdateOverlappingFields(t *testing.T) {
	input := writeAccuracyInput(t, "date.csv", "sale_date\n2020-01-05\n")
	out, _ := runAccuracyCLI(t, "fmtdate", "-F", "-f", "sale*,*date", "--format", "DD/MM/YYYY", input)
	if out != "sale_date\n05/01/2020\n" {
		t.Fatal(out)
	}
}
