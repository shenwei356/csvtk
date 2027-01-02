package cmd

import (
	"math"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

// TestSummaryLargeQuantiles keeps finite order statistics finite.
func TestSummaryLargeQuantiles(t *testing.T) {
	for _, tc := range []struct{ values, want string }{
		{"1e308\n1e308\n", "1.00e+308,1.00e+308,1.00e+308,1.00e+308"},
		{"-1e308\n1e308\n", "0.00e+00,-5.00e+307,0.00e+00,5.00e+307"},
	} {
		input := writeAccuracyInput(t, "input.csv", "x\n"+tc.values)
		out, _ := runAccuracyCLI(t, "summary", "-f", "x:median,x:q1,x:q2,x:q3", input)
		want := "x:median,x:q1,x:q2,x:q3\n" + tc.want + "\n"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	}
}

// TestPercentileBoundaries checks exact endpoints and tiny nonzero values.
func TestPercentileBoundaries(t *testing.T) {
	for _, tc := range []struct {
		values  []float64
		p, want float64
	}{
		{[]float64{-1e308, 1e308}, 0, -1e308},
		{[]float64{-1e308, 1e308}, 1, 1e308},
		{[]float64{math.SmallestNonzeroFloat64, math.SmallestNonzeroFloat64}, .5, math.SmallestNonzeroFloat64},
		{[]float64{math.SmallestNonzeroFloat64, 2 * math.SmallestNonzeroFloat64}, .5, 2 * math.SmallestNonzeroFloat64},
		{[]float64{1, 2, 3, 4}, .25, 1.75},
	} {
		if got := percentileValue(tc.values, tc.p); got != tc.want {
			t.Errorf("percentile(%v, %g) = %g, want %g", tc.values, tc.p, got, tc.want)
		}
	}
}

// TestSummaryEntropy scales counts to proportions without changing the values of other operations.
func TestSummaryEntropy(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv",
		"g,v\ncounts,1\ncounts,2\ncounts,3\nequal,5\nequal,5\nequal,0\nnegative,-1\nnegative,3\nproportions,0.5\nproportions,0.25\nproportions,0.25\nsingle,7\nzero,0\n")
	out, _ := runAccuracyCLI(t, "summary", "-w", "4", "-g", "g", "-f", "v:entropy,v:sum,v:max", input)
	want := [][]string{
		{"g", "v:entropy", "v:sum", "v:max"},
		{"counts", "1.0114", "6.0000", "3.0000"},
		{"equal", "0.6931", "10.0000", "5.0000"},
		{"negative", "NaN", "2.0000", "3.0000"},
		{"proportions", "1.0397", "1.0000", "0.5000"},
		{"single", "0.0000", "7.0000", "7.0000"},
		{"zero", "0.0000", "0.0000", "0.0000"},
	}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSummaryEntropyOverflow checks finite counts whose sum exceeds float64 range.
func TestSummaryEntropyOverflow(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv", "g,v\nequal,1e308\nequal,1e308\nunequal,1.6e308\nunequal,8e307\n")
	out, _ := runAccuracyCLI(t, "summary", "-w", "4", "-g", "g", "-f", "v:entropy", input)
	want := "g,v:entropy\nequal,6.9315e-01\nunequal,6.3651e-01\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// TestSummaryOverflowingRange rejects integer conversion errors before expansion.
func TestSummaryOverflowingRange(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv", "a,b\n1,2\n")
	for _, spec := range []string{"99999999999999999999-99999999999999999999", "1-99999999999999999999"} {
		assertInputError(t, "value out of range", "summary", "-f", spec, input)
	}
}

// TestSummaryOperationStorage covers groups requiring numeric, text, or both value sets.
func TestSummaryOperationStorage(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv", "g,v,t\nA,3,x\nA,1,y\nB,NA,z\n")
	for _, tc := range []struct {
		fields string
		want   [][]string
	}{
		{"v:sum,v:countn", [][]string{{"g", "v:sum", "v:countn"}, {"A", "4.00", "2"}, {"B", "NaN", "0"}}},
		{"v:count,t:collapse", [][]string{{"g", "v:count", "t:collapse"}, {"A", "2", "x; y"}, {"B", "1", "z"}}},
		{"v:sum,v:count,v:first,t:collapse", [][]string{{"g", "v:sum", "v:count", "v:first", "t:collapse"}, {"A", "4.00", "2", "3", "x; y"}, {"B", "NaN", "1", "NA", "z"}}},
	} {
		t.Run(tc.fields, func(t *testing.T) {
			out, _ := runAccuracyCLI(t, "summary", "-i", "-g", "g", "-f", tc.fields, input)
			if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("summary rows: got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestSummaryDefaultCountRanges checks range expansion before grouping and naming.
func TestSummaryDefaultCountRanges(t *testing.T) {
	cases := []struct {
		name   string
		args   []string
		header []string
		rows   [][]string
	}{
		{"range", []string{"-f", "1-2"}, []string{"a:count", "b:count"}, [][]string{{"4", "4"}}},
		{"grouped", []string{"-g", "3", "-f", "1-2"}, []string{"g", "a:count", "b:count"}, [][]string{{"A", "2", "2"}, {"B", "2", "2"}}},
		{"renamed", []string{"-g", "3", "-f", "1-2", "-n", "count_a,count_b"}, []string{"g", "count_a", "count_b"}, [][]string{{"A", "2", "2"}, {"B", "2", "2"}}},
		{"mixed_operations", []string{"-f", "1-2,2:sum"}, []string{"a:count", "b:count", "b:sum"}, [][]string{{"4", "4", "100.00"}}},
		{"overlapping_ranges", []string{"-f", "1-2", "-f", "2-2"}, []string{"a:count", "b:count", "b:count"}, [][]string{{"4", "4", "4"}}},
		{"single_fields", []string{"-f", "1,2"}, []string{"a:count", "b:count"}, [][]string{{"4", "4"}}},
	}
	for _, noHeader := range []bool{false, true} {
		mode := "header"
		contents := "x,10,A\nx,20,A\ny,30,B\ny,40,B\n"
		if noHeader {
			mode = "no_header"
		} else {
			contents = "a,b,g\n" + contents
		}
		input := writeAccuracyInput(t, "summary.csv", contents)
		for _, tc := range cases {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				args := append([]string{"summary"}, tc.args...)
				want := tc.rows
				if noHeader {
					args = append(args, "-H")
				} else {
					want = append([][]string{tc.header}, want...)
				}
				out, stderr := runAccuracyCLI(t, append(args, input)...)
				if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
					t.Fatalf("summary rows: got %q, want %q", got, want)
				}
				if stderr != "" {
					t.Fatalf("unexpected stderr: %s", stderr)
				}
			})
		}
	}
}

// TestSummaryCountRangeValidation requires the same validation for both spellings.
func TestSummaryCountRangeValidation(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv", "a,b\nx,1\ny,2\n")
	for _, tc := range []struct {
		field string
		names []string
		error string
	}{
		{"2-1", nil, "start should be <= end"},
		{"1-", nil, "end field is needed"},
		{"1-2", []string{"-n", "only_one"}, "number of names (1) should be equal to number of summary columns (2)"},
	} {
		for _, suffix := range []string{"", ":count"} {
			t.Run(tc.field+suffix, func(t *testing.T) {
				args := []string{"-test.run=^TestCLIAccuracyHelper$", "--", "summary", "-f", tc.field + suffix}
				args = append(args, tc.names...)
				cmd := exec.Command(os.Args[0], append(args, input)...)
				cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
				out, err := cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), tc.error) {
					t.Fatalf("expected %q, got %v: %s", tc.error, err, out)
				}
			})
		}
	}
}

// TestSummaryIndependentFields keeps excluded data columns from becoming group keys.
func TestSummaryIndependentFields(t *testing.T) {
	input := writeAccuracyInput(t, "summary.csv", "g,a,b\nX,1,2\nX,3,4\nY,5,6\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-f", "-1:count"}, "a:count,b:count\n3,3\n"},
		{[]string{"-f", "-g:count", "-g", "g"}, "g,a:count,b:count\nX,2,2\nY,1,1\n"},
		{[]string{"-f", "2:sum", "-g", "-2,-3"}, "g,a:sum\nX,4.00\nY,5.00\n"},
		{[]string{"-f", "a:sum", "-g", "1"}, "g,a:sum\nX,4.00\nY,5.00\n"},
		{[]string{"-f", "-1:count,2:sum", "-n", "a_count,b_count,total"}, "a_count,b_count,total\n3,3,9.00\n"},
	} {
		out, _ := runAccuracyCLI(t, append(append([]string{"summary"}, tc.args...), input)...)
		if out != tc.want {
			t.Fatalf("args %q: got %q; want %q", tc.args, out, tc.want)
		}
	}
	assertInputError(t, "duplicated field", "summary", "-g", "1-2", "-f", "a:sum", input)
}

// TestSummaryUniqueOrder sorts unique values alphabetically.
func TestSummaryUniqueOrder(t *testing.T) {
	input := writeAccuracyInput(t, "unique.csv",
		"g,v\n1,h\n1,c\n2,x\n1,a\n1,c\n1,g\n1,b\n2,\n1,h\n1,f\n2,w\n1,d\n2,x\n1,e\n")
	out, _ := runAccuracyCLI(t, "summary", "-g", "g", "-s", ";", "-f", "v:uniq,v:unique,v:countunique", input)
	want := [][]string{
		{"g", "v:uniq", "v:unique", "v:countunique"},
		{"1", "a;b;c;d;e;f;g;h", "a;b;c;d;e;f;g;h", "8"},
		{"2", ";w;x", ";w;x", "3"},
	}
	if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestSummaryIndexInScientificColumn keeps row numbers out of scientific notation.
func TestSummaryIndexInScientificColumn(t *testing.T) {
	for _, tc := range []struct{ values, want string }{
		{"0.5\n2e-8\n0.7\n", "2.0,3.0,2.0e-08"},
		{"0.5\n2E-8\n0.7\n", "2.0,3.0,2.0E-08"},
	} {
		input := writeAccuracyInput(t, "pvalues.csv", "p\n"+tc.values)
		out, _ := runAccuracyCLI(t, "summary", "-w", "1", "-f", "p:argmin,p:argmax,p:min", input)
		want := "p:argmin,p:argmax,p:min\n" + tc.want + "\n"
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	}
}

// TestSummarySeparatorWarning covers ambiguous joined values and quiet mode.
func TestSummarySeparatorWarning(t *testing.T) {
	input := writeAccuracyInput(t, "separator.csv", "g,v,other\na,x||y,p|q\na,z,p|q\nb,x,p|q\nb,y||z,p|q\n")
	for _, tc := range []struct {
		name, fields, output string
		extra                []string
		warnings             int
	}{
		{"uniq", "v:uniq,v:unique", "g,v:uniq,v:unique\na,x||y||z,x||y||z\nb,x||y||z,x||y||z\n", nil, 1},
		{"unique", "v:unique", "g,v:unique\na,x||y||z\nb,x||y||z\n", nil, 1},
		{"collapse", "v:collapse", "g,v:collapse\na,x||y||z\nb,x||y||z\n", nil, 1},
		{"count", "v:countunique", "g,v:countunique\na,2\nb,2\n", nil, 0},
		{"other column", "other:uniq", "g,other:uniq\na,p|q\nb,p|q\n", nil, 0},
		{"quiet", "v:uniq", "g,v:uniq\na,x||y||z\nb,x||y||z\n", []string{"--quiet"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"summary", "-g", "g", "-s", "||", "-f", tc.fields, input}, tc.extra...)
			out, stderr := runAccuracyCLI(t, args...)
			if out != tc.output {
				t.Errorf("got %q, want %q", out, tc.output)
			}
			if got := strings.Count(stderr, `contains the list separator "||"`); got != tc.warnings {
				t.Errorf("got %d separator warnings, want %d: %s", got, tc.warnings, stderr)
			}
		})
	}
}

func TestSummaryQuantilesPreserveArithmetic(t *testing.T) {
	for _, tc := range []struct{ values, ops, want string }{
		{"1e16\n-1e16\n1\n", "1:sum,1:median,1:sum", "1.00e+00,1.00e+00,1.00e+00"},
		{"1e-300\n1e300\n1e-300\n1e300\n", "1:prod,1:q1,1:prod", "1.00e+00,1.00e-300,1.00e+00"},
		{"1e308\n1e308\n", "1:mean,1:stdev,1:variance", "1.00e+308,0.00e+00,0.00e+00"},
		{"-1e308\n1e308\n", "1:mean,1:stdev", "0.00e+00,1.41e+308"},
	} {
		input := writeAccuracyInput(t, "x.csv", "x\n"+tc.values)
		out, _ := runAccuracyCLI(t, "summary", "-U", "-f", tc.ops, input)
		if out != tc.want+"\n" {
			t.Errorf("%s: got %q, want %q", tc.ops, out, tc.want)
		}
	}
}

func TestSummaryNumericLiterals(t *testing.T) {
	input := writeAccuracyInput(t, "values.csv", "v\n1_11\n0XDE\n-0xE\n0B1_0\n0b11\n0o10\n0O10\n010\n0x1p4\n")
	out, _ := runAccuracyCLI(t, "summary", "-U", "-f", "1:countn,1:sum,1:median,1:min,1:max", input)
	if out != "9,366.00,8.00,-14.00,222.00\n" {
		t.Fatal(out)
	}
}

func TestSummaryTinyStdev(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "n\n1e-200\n3e-200\n")
	out, _ := runAccuracyCLI(t, "summary", "-f", "n:stdev", input)
	if out != "n:stdev\n1.41e-200\n" {
		t.Fatalf("got %q", out)
	}
}

func TestSummaryStreamingExtrema(t *testing.T) {
	input := writeAccuracyInput(t, "n.csv", "g,n\na,9007199254740993\nb,NA\na,NA\na,9007199254740992\na,0x20000000000001\n")
	out, _ := runAccuracyCLI(t, "summary", "-U", "-i", "-g", "g", "-f", "n:count,n:countn,n:countuniq,n:first,n:last,n:argmin,n:argmax,n:min,n:max", input)
	if out != "a,4,3,4,9007199254740993,0x20000000000001,2.00,1.00,9007199254740992.00,9007199254740993.00\nb,1,0,1,NA,NA,NaN,NaN,NaN,NaN\n" {
		t.Fatal(out)
	}
}

func TestSummaryEmptySelection(t *testing.T) {
	input := writeAccuracyInput(t, "data.csv", "g,v\na,1\nb,2\n")
	assertInputError(t, "no group fields", "summary", "-g", "-1-", "-f", "2:sum", input)
	assertInputError(t, "no data fields", "summary", "-f", "1:count,-1-:sum", input)
}

// Large intermediate sums must not hide the small remainder or overflow a finite mean.
func TestSummaryStreamingArithmetic(t *testing.T) {
	input := writeAccuracyInput(t, "data.csv", "g,x\na,1e16\na,1\na,-1e16\nb,1e308\nb,1e308\nb,-1e308\nc,NA\n")
	out, _ := runAccuracyCLI(t, "summary", "-U", "-g", "g", "-i", "-f", "x:sum,x:mean,x:prod", input)
	want := "a,1.00e+00,3.33e-01,-1.00e+32\nb,1.00e+308,3.33e+307,-Inf\nc,NaN,NaN,1.00\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestSummaryScaledProduct(t *testing.T) {
	in := writeAccuracyInput(t, "in.csv", "g,x\na,1e200\na,1e200\na,1e-200\na,1e-200\nb,-1e-200\nb,1e-200\nb,1e200\nb,1e200\nc,1e308\nc,1e308\nc,0\n")
	out, _ := runAccuracyCLI(t, "summary", "-U", "-g", "g", "-f", "x:prod", in)
	if out != "a,1.00e+00\nb,-1.00e+00\nc,0.00e+00\n" {
		t.Fatal(out)
	}
}

func TestSummaryOverflowRetainsSubnormalRemainder(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "g,x\na,1e308\na,1e308\na,-1e308\na,-1e308\na,5e-324\nb,5e-324\nb,-1e308\nb,-1e308\nb,1e308\nb,1e308\n")
	got, _ := runAccuracyCLI(t, "summary", "-U", "-g", "g", "-f", "x:sum", "-w", "17", input)
	want := "a,4.94065645841246544e-324\nb,4.94065645841246544e-324\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSummaryExactLargeIntegerTotals(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "g,x\na,9007199254740993\na,-9007199254740992\nb,9007199254740992\nb,1\nc,0x20000000000001\nc,-9_007_199_254_740_992\nd,4503599627370496\nd,4503599627370497\n")
	got, _ := runAccuracyCLI(t, "summary", "-g", "g", "-f", "x:sum,x:mean", input)
	want := "g,x:sum,x:mean\na,1.00,0.50\nb,9007199254740993.00,4503599627370496.50\nc,1.00,0.50\nd,9007199254740993.00,4503599627370496.50\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSummaryColonInFieldName(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "\"x:y,z\",g\n1,A\n2,A\n")
	got, _ := runAccuracyCLI(t, "summary", "-f", "\"x:y,z:sum\"", input)
	if got != "\"x:y,z:sum\"\n3.00\n" {
		t.Fatal(got)
	}
}
