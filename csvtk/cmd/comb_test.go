package cmd

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestCombCSVRecords covers logical records, variable widths, and shared CSV options.
func TestCombCSVRecords(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		args              []string
	}{
		{"multiline", "\"a\nb\",c\n", "\"a\nb\",c\n", []string{"-H"}},
		{"comments and header", "# comment\nh1,h2\n# comment\na,b\n", "a,b\n", nil},
		{"long field", strings.Repeat("a", 70000) + ",b\n", strings.Repeat("a", 70000) + ",b\n", []string{"-H"}},
		{"variable widths", "a,b\nc,d,e\n", "a,b\nc,d\nc,e\nd,e\n", []string{"-H"}},
		{"spaces", " a,b \n", "\" a\",b \n", []string{"-H"}},
		{"lazy quotes", "a\"b,c\n", "\"a\"\"b\",c\n", []string{"-H", "-l"}},
		{"skip illegal", "a\"b,c\nx,y\n", "x,y\n", []string{"-H", "-I"}},
		{"ignore case", "A,a,B,C\n", "a,b\na,c\nb,c\n", []string{"-H", "-i"}},
		{"natural sort", "x10,x2,x1\n", "x2,x10\nx1,x10\nx1,x2\n", []string{"-H", "-S"}},
		{"all sizes", "A,B,C\n\nx,,x\n", "A\nB\nA,B\nC\nA,C\nB,C\nA,B,C\nx\n", []string{"-H", "-n", "0"}},
		{"all sizes, sorted", "c,a,b\n", "c\na\na,c\nb\nb,c\na,b\na,b,c\n", []string{"-H", "-n", "0", "-s"}},
		{"quoted tabs", "\"a\tb\"\tc\n", "\"a\tb\"\tc\n", []string{"-H", "-t"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := writeAccuracyInput(t, "items.csv", tc.input)
			args := append([]string{"comb"}, tc.args...)
			out, _ := runAccuracyCLI(t, append(args, input)...)
			if out != tc.want {
				t.Fatalf("unexpected output: got %q, want %q", out, tc.want)
			}
		})
	}
}

// TestNextSubset checks that every non-empty subset is generated once, in the documented order.
func TestNextSubset(t *testing.T) {
	for n := 0; n <= 10; n++ {
		count := 0
		for subset := nextSubset(nil, n); len(subset) > 0; subset = nextSubset(subset, n) {
			count++
			var want []int
			for i := 0; i < n; i++ {
				if count>>i&1 == 1 {
					want = append(want, i)
				}
			}
			if !slices.Equal(subset, want) {
				t.Fatalf("n=%d: subset %d is %v, want %v", n, count, subset, want)
			}
		}
		if count != 1<<n-1 {
			t.Fatalf("n=%d: got %d subsets, want %d", n, count, 1<<n-1)
		}
	}
}

func TestCombCountOverflow(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", strings.Join(strings.Split("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", ""), ",")+"\n")
	out := writeAccuracyInput(t, "out.csv", "previous")
	assertInputError(t, "combination count overflow", "comb", "-H", "-n", "31", "-o", out, input)
	if got, err := os.ReadFile(out); err != nil || string(got) != "previous" {
		t.Fatalf("output changed before first combination: %q, %v", got, err)
	}
}

func TestCombEmptyFile(t *testing.T) {
	empty := writeAccuracyInput(t, "empty.csv", "")
	input := writeAccuracyInput(t, "input.csv", "a,b\nx,y\n")
	if out, _ := runAccuracyCLI(t, "comb", "-n", "2", empty, input); out != "x,y\n" {
		t.Fatal(out)
	}
}
