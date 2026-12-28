package cmd

import (
	"encoding/csv"
	"reflect"
	"strings"
	"testing"
)

// TestExpressionStringValues checks that field contents survive substitution
// literally, including tokens used internally for numeric column references.
func TestExpressionStringValues(t *testing.T) {
	values := []string{
		`$x ${x} shenwei2 ${2} shenwei_2x`,
		`both 'single' and "double" quotes`,
		`C:\path\file`,
		`trailing\`,
		`\'\"`,
		`literal\n\t\x41`,
		"line one\nline two\t沈伟\rend",
		"control\x00\x01\a\b\f\v",
	}
	selectors := []struct {
		name, long, short, expected string
		header                      []string
	}{
		{"names", "$long", "$x", "$expected", []string{"long", "x", "expected"}},
		{"shared prefix", "$xlong", "$x", "$expected", []string{"xlong", "x", "expected"}},
		{"braced names", "${long}", "${x}", "${expected}", []string{"long", "x", "expected"}},
		{"numbers", "$1", "$2", "$3", []string{"long", "x", "expected"}},
		{"braced numbers", "${1}", "${2}", "${3}", []string{"long", "x", "expected"}},
		{"names starting with digits", "$2long", "$2x", "$expected", []string{"2long", "2x", "expected"}},
		{"no header", "$1", "$2", "$3", nil},
	}
	for _, selector := range selectors {
		t.Run(selector.name, func(t *testing.T) {
			var rows [][]string
			if selector.header != nil {
				rows = append(rows, selector.header)
			}
			for _, value := range values {
				rows = append(rows, []string{value, "z", value + "z" + value})
			}
			var inputText strings.Builder
			writer := csv.NewWriter(&inputText)
			if err := writer.WriteAll(rows); err != nil {
				t.Fatal(err)
			}
			input := writeAccuracyInput(t, "input.csv", inputText.String())
			expression := selector.long + " + " + selector.short + " + " + selector.long
			for _, command := range []string{"filter2", "mutate2", "mutate3"} {
				t.Run(command, func(t *testing.T) {
					args := []string{command}
					if selector.header == nil {
						args = append(args, "-H")
					}
					var want [][]string
					if command == "filter2" {
						args = append(args, "-f", expression+" == "+selector.expected)
						want = rows
					} else {
						args = append(args, "-n", "result", "-e", expression)
						for i, row := range rows {
							value := row[2]
							if i == 0 && selector.header != nil {
								value = "result"
							}
							want = append(want, append(append([]string(nil), row...), value))
						}
					}
					out, stderr := runAccuracyCLI(t, append(args, input)...)
					if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
						t.Fatalf("got %q, want %q\nstderr: %s", got, want, stderr)
					}
				})
			}
		})
	}
}

// TestExpressionStringNullCoalescence checks empty-field fallback when values
// contain selected variable references.
func TestExpressionStringNullCoalescence(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "long,x,expected\n,$long,$long\n$x,z,$x\n,${long},${long}\n${x},z,${x}\n")
	for _, command := range []string{"filter2", "mutate2", "mutate3"} {
		t.Run(command, func(t *testing.T) {
			args := []string{command}
			var want [][]string
			if command == "filter2" {
				args = append(args, "-f", "($long ?? $x) == $expected")
				want = [][]string{{"long", "x", "expected"}, {"", "$long", "$long"}, {"$x", "z", "$x"}, {"", "${long}", "${long}"}, {"${x}", "z", "${x}"}}
			} else {
				args = append(args, "-n", "result", "-e", "$long ?? $x")
				want = [][]string{{"long", "x", "expected", "result"}, {"", "$long", "$long", "$long"}, {"$x", "z", "$x", "$x"}, {"", "${long}", "${long}", "${long}"}, {"${x}", "z", "${x}", "${x}"}}
			}
			out, _ := runAccuracyCLI(t, append(args, input)...)
			if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

// TestExpressionNilResult checks that an expression without a value gives an empty cell.
func TestExpressionNilResult(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "x,y\na,b\n,\n,c\n")
	for _, tc := range []struct {
		command, expression string
		values              []string
	}{
		{"mutate2", "$x ?? $y", []string{"a", "", "c"}},
		{"mutate3", "$x ?? $y", []string{"a", "", "c"}},
		{"mutate2", `$x == "a" ? "yes"`, []string{"yes", "", ""}},
		{"mutate3", `$x == "a" ? "yes" : nil`, []string{"yes", "", ""}},
	} {
		t.Run(tc.command+"/"+tc.expression, func(t *testing.T) {
			out, _ := runAccuracyCLI(t, tc.command, "-n", "result", "-e", tc.expression, input)
			var got []string
			for _, row := range parseAccuracyCSV(t, out)[1:] {
				got = append(got, row[len(row)-1])
			}
			if !reflect.DeepEqual(got, tc.values) {
				t.Fatalf("got %q, want %q", got, tc.values)
			}
		})
	}
}

// TestExpressionLenCountsCharacters checks that len() counts characters, not bytes, in every expression command.
func TestExpressionLenCountsCharacters(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "x\n沈伟\nJosé\nab\n")
	for _, tc := range []struct {
		length string
		want   [][]string
	}{
		{"2", [][]string{{"x"}, {"沈伟"}, {"ab"}}},
		{"4", [][]string{{"x"}, {"José"}}},
	} {
		out, stderr := runAccuracyCLI(t, "filter2", "-f", "len($x) == "+tc.length, input)
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("filter2 len($x) == %s: got %q, want %q\nstderr: %s", tc.length, got, tc.want, stderr)
		}
	}
	for command, want := range map[string][][]string{
		"mutate2": {{"x", "n"}, {"沈伟", "2.00"}, {"José", "4.00"}, {"ab", "2.00"}},
		"mutate3": {{"x", "n"}, {"沈伟", "2"}, {"José", "4"}, {"ab", "2"}},
	} {
		out, stderr := runAccuracyCLI(t, command, "-n", "n", "-e", "len($x)", input)
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s len($x): got %q, want %q\nstderr: %s", command, got, want, stderr)
		}
	}
}

// TestExpressionLenKeepsNumericFields checks that using len() or ulen() does not
// turn the numeric fields in the rest of the expression into text.
func TestExpressionLenKeepsNumericFields(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "seq,length,a,b\nACGT,4,10,9\nACG,4,2,30\nAC,2,\"1,000\",20\n")
	for _, tc := range []struct {
		filter string
		seqs   []string
	}{
		{"len($seq) == $length", []string{"ACGT", "AC"}},
		{"len($1) == $2", []string{"ACGT", "AC"}},
		{"ulen($seq) == $length", []string{"ACGT", "AC"}},
		{"ulen ($seq) == $length && len($seq) == $length", []string{"ACGT", "AC"}},
		{"len ($a) == 5", []string{"AC"}},
		{"len($seq) > 1 && $a > $b", []string{"ACGT", "AC"}},
		{"$a > 5 && len($a) == 2", []string{"ACGT"}},
		{"len($a) == 5", []string{"AC"}},
		{`$a > $b && $seq != "len("`, []string{"ACGT", "AC"}},
	} {
		out, stderr := runAccuracyCLI(t, "filter2", "-f", tc.filter, input)
		var got []string
		for _, row := range parseAccuracyCSV(t, out)[1:] {
			got = append(got, row[0])
		}
		if !reflect.DeepEqual(got, tc.seqs) {
			t.Errorf("filter2 %s: got %q, want %q\nstderr: %s", tc.filter, got, tc.seqs, stderr)
		}
	}
	for _, tc := range []struct {
		expression string
		values     []string
	}{
		{"len($seq) + $a", []string{"14.00", "5.00", "1002.00"}},
		{"$a + $b + len($seq, $a)", []string{"25.00", "36.00", "1027.00"}},
		{"len ($a) + len($seq)", []string{"6.00", "4.00", "7.00"}},
		{"(len($seq) - $length) * $a", []string{"0.00", "-2.00", "0.00"}},
	} {
		out, _ := runAccuracyCLI(t, "mutate2", "-n", "n", "-e", tc.expression, input)
		var got []string
		for _, row := range parseAccuracyCSV(t, out)[1:] {
			got = append(got, row[4])
		}
		if !reflect.DeepEqual(got, tc.values) {
			t.Errorf("mutate2 %s: got %q, want %q", tc.expression, got, tc.values)
		}
	}
}

// TestExpressionLenWithNegativeFields covers compact expressions, including
// the literal fallback used when govaluate must validate a regular expression.
func TestExpressionLenWithNegativeFields(t *testing.T) {
	input := writeAccuracyInput(t, "signed.csv", "id,a,b,pattern\nab,-2,-1,a.*\nabc,-1,-2,a.*\nabcd,8,3,a.*\n")
	for _, filter := range []string{"len($id)>1&&$a>$b", "len($id)>1&&$a>$b&&$id=~$pattern"} {
		out, _ := runAccuracyCLI(t, "filter2", "-f", filter, input)
		want := [][]string{{"id", "a", "b", "pattern"}, {"abc", "-1", "-2", "a.*"}, {"abcd", "8", "3", "a.*"}}
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
			t.Errorf("filter2 %s: got %q, want %q", filter, got, want)
		}
	}
	out, _ := runAccuracyCLI(t, "mutate2", "-n", "n", "-e", "len($id)+$a", input)
	want := [][]string{{"id", "a", "b", "pattern", "n"}, {"ab", "-2", "-1", "a.*", "0.00"}, {"abc", "-1", "-2", "a.*", "2.00"}, {"abcd", "8", "3", "a.*", "12.00"}}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("mutate2: got %q, want %q", got, want)
	}
}

// TestExpressionLenUsesDateText keeps date-shaped cells as text inside length calls.
func TestExpressionLenUsesDateText(t *testing.T) {
	input := writeAccuracyInput(t, "dates.csv", "date,id\n2021-01-02,abc\n")
	for _, filter := range []string{`len($date) == 10`, `ulen($date) == 10 && $id =~ '^a'`} {
		out, _ := runAccuracyCLI(t, "filter2", "-f", filter, input)
		want := [][]string{{"date", "id"}, {"2021-01-02", "abc"}}
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
			t.Errorf("filter2 %s: got %q, want %q", filter, got, want)
		}
	}
}
