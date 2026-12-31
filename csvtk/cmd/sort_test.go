package cmd

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestSortLevelPathWithColon(t *testing.T) {
	// On Windows the absolute path already contains a drive letter and colon.
	name := "priority:levels.txt"
	if runtime.GOOS == "windows" {
		name = "levels.txt"
	}
	levels := writeAccuracyInput(t, name, "rush\nnormal\n")
	input := writeAccuracyInput(t, "orders.csv", "priority,id\nnormal,1\nrush,2\n")
	out, _ := runAccuracyCLI(t, "sort", "-k", "priority:u", "-L", "priority:"+levels, input)
	if want := "priority,id\nrush,2\nnormal,1\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// TestSortNumericColumnNames distinguishes literal names from integer indices.
func TestSortNumericColumnNames(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,1.0,1e2\na,z,z\nb,a,a\n")
	for _, key := range []string{"1.0", "1e2", "1.0:r"} {
		out, _ := runAccuracyCLI(t, "sort", "-k", key, input)
		want := "id,1.0,1e2\nb,a,a\na,z,z\n"
		if key == "1.0:r" {
			want = "id,1.0,1e2\na,z,z\nb,a,a\n"
		}
		if out != want {
			t.Errorf("key %s: got %q, want %q", key, out, want)
		}
	}
}

// TestSortExcludedOpenRange uses the remaining columns for every sort mode.
func TestSortExcludedOpenRange(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b,c\n2,x,a\n10,a,b\n")
	for _, tc := range []struct{ key, want string }{
		{"-2-", "a,b,c\n10,a,b\n2,x,a\n"},
		{"-2-:n", "a,b,c\n2,x,a\n10,a,b\n"},
		{"-2-:nr", "a,b,c\n10,a,b\n2,x,a\n"},
	} {
		out, _ := runAccuracyCLI(t, "sort", "-k", tc.key, input)
		if out != tc.want {
			t.Errorf("key %s: got %q, want %q", tc.key, out, tc.want)
		}
	}
	input = writeAccuracyInput(t, "input.csv", "a,b,c\nx,y,z\nx,y,a\n")
	out, _ := runAccuracyCLI(t, "sort", "-k", "-4-", input)
	if want := "a,b,c\nx,y,a\nx,y,z\n"; out != want {
		t.Errorf("exclusion past the last column: got %q, want %q", out, want)
	}
}

// TestSortSingleColumnOpenRanges includes the implicit default key and an open
// range starting at the last column, without changing explicit range validation.
func TestSortSingleColumnOpenRanges(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		args              []string
	}{
		{"default", "v\nb\na\n", "v\na\nb\n", nil},
		{"no header", "b\na\n", "a\nb\n", []string{"-H"}},
		{"last column", "id,v\nx,b\ny,a\n", "id,v\ny,a\nx,b\n", []string{"-k", "2-"}},
		{"numeric reverse", "v\n2\n10\n", "v\n10\n2\n", []string{"-k", "1-:nr"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := writeAccuracyInput(t, "input.csv", tc.input)
			args := append([]string{"sort"}, tc.args...)
			out, _ := runAccuracyCLI(t, append(args, input)...)
			if out != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}
	input := writeAccuracyInput(t, "input.csv", "v\nb\na\n")
	assertInputError(t, "invalid field range", "sort", "-k", "1-1", input)
}

func TestSortCombinedExclusions(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "a,b,c\na,2,10\nb,1,2\n")
	for _, key := range []string{"-1,-2", "-a,-b", "-1--2"} {
		out, _ := runAccuracyCLI(t, "sort", "-k", key, input)
		if out != "a,b,c\na,2,10\nb,1,2\n" {
			t.Errorf("%s: %q", key, out)
		}
	}
	out, _ := runAccuracyCLI(t, "sort", "-k", "-1:n", "-k", "-2:n", input)
	if out != "a,b,c\nb,1,2\na,2,10\n" {
		t.Errorf("numeric: %q", out)
	}
	assertInputError(t, "same sort type", "sort", "-k", "-1:n,-2:r", input)
	assertInputError(t, "out of range", "sort", "-k", "1,4-", input)
	assertInputError(t, "no columns selected", "sort", "-k", "-1-", input)
}

func TestSortGroupedNumbers(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "g,v,id\na,1_2,b\na,\"1,2\",a\na,\"1,000\",c\na,20,d\nb,1,e\n")
	out, _ := runAccuracyCLI(t, "sort", "-k", "g,v:n,id", input)
	if out != "g,v,id\na,1_2,b\na,20,d\na,\"1,000\",c\na,\"1,2\",a\nb,1,e\n" {
		t.Fatal(out)
	}
}

func TestSortNumericLiterals(t *testing.T) {
	input := writeAccuracyInput(t, "keys.csv", "n,id\n1_6,e\n0x10,d\n0O20,c\n0B10000,b\n0X1p4,a\nNaN,y\n+Inf,i\n-Inf,j\n1__2,z\n010,k\n")
	for _, tc := range []struct{ key, want string }{
		{"1:n,2", "jkabcdeiyz"},
		{"1:nr,2", "yziabcdekj"},
	} {
		out, _ := runAccuracyCLI(t, "sort", "-U", "-k", tc.key, input)
		var got string
		for _, row := range parseAccuracyCSV(t, out) {
			got += row[1]
		}
		if got != tc.want {
			t.Errorf("%s: %s", tc.key, out)
		}
	}
}

// TestSortKeepsOrderOfEqualKeys needs more than a few rows, as small inputs go
// through an insertion sort.
func TestSortKeepsOrderOfEqualKeys(t *testing.T) {
	levels := writeAccuracyInput(t, "levels.txt", "a\nb\n")
	header := "id,text,number,date,length\n"
	var rows, a, b strings.Builder
	for i := range 100 {
		row, group := fmt.Sprintf("%d,a,1,2024-01-01,x\n", i), &a
		if i%2 == 1 {
			row, group = fmt.Sprintf("%d,b,2,2024-01-02,xx\n", i), &b
		}
		rows.WriteString(row)
		group.WriteString(row)
	}
	input := writeAccuracyInput(t, "input.csv", header+rows.String())

	for _, key := range []string{"text:", "text:N", "text:u", "number:n", "date:d", "length:l"} {
		out, _ := runAccuracyCLI(t, "sort", "-k", strings.TrimSuffix(key, ":"), "-L", "text:"+levels, input)
		if out != header+a.String()+b.String() {
			t.Errorf("key %s: rows with equal keys are not in input order:\n%s", key, out)
		}
		out, _ = runAccuracyCLI(t, "sort", "-k", key+"r", "-L", "text:"+levels, input)
		if out != header+b.String()+a.String() {
			t.Errorf("key %sr: rows with equal keys are not in input order:\n%s", key, out)
		}
	}
}

func TestSortLargeNumericKeys(t *testing.T) {
	input := writeAccuracyInput(t, "large.csv", "n,id\n9007199254740993,a\n0x20000000000000,c\n9007199254740992,b\n-9007199254740992,d\n-9007199254740993,e\n")
	for _, tc := range []struct{ order, want string }{
		{"n", "edbca"}, {"nr", "abcde"},
	} {
		out, _ := runAccuracyCLI(t, "sort", "-k", "n:"+tc.order, "-k", "id", input)
		var ids string
		for _, row := range parseAccuracyCSV(t, out)[1:] {
			ids += row[1]
		}
		if ids != tc.want {
			t.Fatalf("%s: %s", tc.order, out)
		}
	}
}
