package cmd

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestCutValidatesBeforeOpeningOutput(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	for _, test := range []struct {
		flags []string
		err   string
	}{
		{[]string{"-f", "1", "-C", ","}, "invalid field or comment delimiter"},
		{[]string{"-f", "1", "-D", `"`}, "invalid field or comment delimiter"},
		{[]string{"-f", "9"}, "out of range"},
		{[]string{"-f", "2,3-"}, "out of range"},
		{[]string{"-H", "-f", "3-"}, "out of range"},
	} {
		output := writeAccuracyInput(t, "output.csv", "previous output\n")
		args := append([]string{"cut", input, "-o", output}, test.flags...)
		assertInputError(t, test.err, args...)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "previous output\n" {
			t.Fatalf("cut %v changed the existing output to %q: %v", test.flags, got, err)
		}
	}
}

// TestCutFuzzyFieldsMatchLiteralPunctuation exercises fuzzy selection through the CLI.
func TestCutFuzzyFieldsMatchLiteralPunctuation(t *testing.T) {
	input := writeAccuracyInput(t, "fuzzy.csv", "a.b1,axb1,value[1,valuex1,f?o,foo,A/B\n1,2,3,4,5,6,7\n")
	for _, tc := range []struct {
		fields string
		want   string
	}{
		{"a.b*,value[*,f?o,A*", "a.b1,value[1,f?o,A/B\n1,3,5,7\n"},
		{"-a.b*,-value[*,-f?o,-A*", "axb1,valuex1,foo\n2,4,6\n"},
	} {
		out, _ := runAccuracyCLI(t, "cut", "-F", "-f", tc.fields, input)
		if out != tc.want {
			t.Errorf("%q: got %q, want %q", tc.fields, out, tc.want)
		}
	}
}

// TestCutMissingExcludedColumns keeps the missing-column flags aligned after exclusion.
func TestCutMissingExcludedColumns(t *testing.T) {
	input := writeAccuracyInput(t, "columns.csv", "a,b,c,d\n1,2,3,4\n")
	for _, noHeader := range []bool{false, true} {
		for _, missing := range []string{"-m", "-b"} {
			for _, fields := range []string{"-1", "-1,-9", "-1,-3-"} {
				args := []string{"cut", missing, "-f", fields, input}
				if noHeader {
					args = append(args, "-H")
				}
				out, _ := runAccuracyCLI(t, args...)
				want := "b,c,d\n2,3,4\n"
				if fields == "-1,-3-" {
					want = "b\n2\n"
				}
				if out != want {
					t.Fatalf("%v: got %q, want %q", args, out, want)
				}
			}
		}
	}
}

// TestCutOpenRanges checks that each range expands at its requested position.
func TestCutOpenRanges(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		columns []int // Zero-based output columns, including requested repeats.
	}{
		{"overlapping", []string{"-f", "1-,3-"}, []int{0, 1, 2, 3, 2, 3}},
		{"reordered", []string{"-f", "3-,1-"}, []int{2, 3, 0, 1, 2, 3}},
		{"closed_between_open", []string{"-f", "2-,1-2,4-"}, []int{1, 2, 3, 0, 1, 3}},
		{"closed_before_open", []string{"-f", "1-2,3-,2-"}, []int{0, 1, 2, 3, 1, 2, 3}},
		{"single_between_open", []string{"-f", "2-,1,4-"}, []int{1, 2, 3, 0, 3}},
		{"identical", []string{"-f", "1-,1-"}, []int{0, 1, 2, 3, 0, 1, 2, 3}},
		{"repeated_flags", []string{"-f", "1-", "-f", "3-"}, []int{0, 1, 2, 3, 2, 3}},
		{"excluded", []string{"-f", "-2-,-4-"}, []int{0}},
		{"excluded_reordered", []string{"-f", "-4-,-2-"}, []int{0}},
	}
	for _, noHeader := range []bool{false, true} {
		mode := "header"
		rows := [][]string{{"a", "b", "c", "d"}, {"1", "2", "3", "4"}, {"5", "6", "7", "8"}}
		if noHeader {
			mode = "no_header"
			rows = rows[1:]
		}
		var contents strings.Builder
		for _, row := range rows {
			contents.WriteString(strings.Join(row, ","))
			contents.WriteByte('\n')
		}
		input := writeAccuracyInput(t, "ranges.csv", contents.String())
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				args := append([]string{"cut"}, tc.args...)
				if noHeader {
					args = append(args, "-H")
				}
				out, stderr := runAccuracyCLI(t, append(args, input)...)
				want := make([][]string, len(rows))
				for i, row := range rows {
					for _, column := range tc.columns {
						want[i] = append(want[i], row[column])
					}
				}
				if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
					t.Fatalf("selected columns: got %q, want %q", got, want)
				}
				if stderr != "" {
					t.Fatalf("unexpected stderr: %s", stderr)
				}
			})
		}
	}
}

func TestCutFuzzyMultiline(t *testing.T) {
	text := "\"a\nb\",c\n1,2\n"
	input := writeAccuracyInput(t, "x.csv", text)
	out, _ := runAccuracyCLI(t, "cut", "-F", "-f", "*", input)
	if out != text {
		t.Fatal(out)
	}
}

func TestCutMultilineColumnName(t *testing.T) {
	input := writeAccuracyInput(t, "multiline.csv", "col1,\"column\ntwo\"\na,\"Line1\nLine2\"\n")
	out, _ := runAccuracyCLI(t, "cut", "-f", "\"column\ntwo\"", input)
	if want := "\"column\ntwo\"\n\"Line1\nLine2\"\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestCutBlankAfterDuplicate(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,a,c\n1,2,3\n")
	for fields, want := range map[string]string{
		"a,b":   "a,a,b\n1,2,\n",
		"a,b,c": "a,a,b,c\n1,2,,3\n",
	} {
		out, _ := runAccuracyCLI(t, "cut", "-b", "-f", fields, input)
		if out != want {
			t.Errorf("%s: got %q, want %q", fields, out, want)
		}
	}
}

func TestCutDeleteInferredHeader(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	out, _ := runAccuracyCLI(t, "cut", "-H", "-U", "-f", "a", input)
	if out != "1\n" {
		t.Fatalf("got %q", out)
	}
}

func TestCutPaddedRanges(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "a,b\n\"#x\",\"y,z\"\n q,\"line\nbreak\"\n")
	for _, flags := range [][]string{nil, {"--quote-all"}, {"-Z", "-D", "界"}, {"--immediate-output", "-H"}} {
		args := append([]string{"cut", "-b", input}, flags...)
		for ranges, expanded := range map[string]string{"3-6": "3,4,5,6", "1-4,2,3-5": "1,2,3,4,2,3,4,5", "4-6,1": "4,5,6,1"} {
			got, _ := runAccuracyCLI(t, append(args, "-f", ranges)...)
			want, _ := runAccuracyCLI(t, append(args, "-f", expanded)...)
			if got != want {
				t.Errorf("%s %v: got %q, want %q", ranges, flags, got, want)
			}
		}
	}
}

func TestCutAllMissing(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	bad := writeAccuracyInput(t, "bad.csv", "a,b\n1,2\n3\n")
	for _, fields := range []string{"3", "3-4", "3-", "missing", "-1,-2"} {
		if out, _ := runAccuracyCLI(t, "cut", "-m", "-f", fields, input); out != "" {
			t.Errorf("%s: unexpected output %q", fields, out)
		}
		assertInputError(t, "wrong number of fields", "cut", "-m", "-f", fields, bad)
	}
}
