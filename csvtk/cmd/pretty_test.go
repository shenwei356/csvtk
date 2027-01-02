package cmd

import (
	"strings"
	"testing"
)

// TestPrettyAlignmentRangeBounds rejects huge ranges before allocating their fields.
func TestPrettyAlignmentRangeBounds(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	for _, spec := range []string{"1-999999999", "-999999999-", "-1--999999999"} {
		assertInputError(t, "out of range", "pretty", "-r", spec, input)
	}
}

// TestPrettyAlignmentWithRowNumbers compares named and numeric column alignment.
func TestPrettyAlignmentWithRowNumbers(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "alpha,beta\nx,long\nlong,y\n")
	for _, flag := range []string{"-r", "-m"} {
		for _, pair := range [][2]string{{"alpha", "1"}, {"beta", "2"}, {"alpha,beta", "1-2"}, {"beta", "-1"}} {
			for _, numbered := range []bool{false, true} {
				args := []string{"pretty", "-S", "plain"}
				if numbered {
					args = append(args, "-Z")
				}
				named, _ := runAccuracyCLI(t, append(append([]string{}, args...), flag, pair[0], input)...)
				numeric, _ := runAccuracyCLI(t, append(append([]string{}, args...), flag, pair[1], input)...)
				if named != numeric {
					t.Fatalf("%v: named=%q numeric=%q", pair, named, numeric)
				}
			}
		}
	}
}

// TestPrettyAlignmentBounds requires a normal diagnostic for invalid indices.
func TestPrettyAlignmentBounds(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nx,y\n")
	for _, flag := range []string{"-r", "-m"} {
		for _, field := range []string{"1-5", "-3", "-3-", "-4--3"} {
			assertInputError(t, "out of range", "pretty", flag, field, input)
			assertInputError(t, "out of range", "pretty", "-Z", flag, field, input)
		}
	}
}

// TestPrettyDeleteHeader preserves alignment and row numbering without a header.
func TestPrettyDeleteHeader(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "alpha,beta\nx,y\n")
	for _, style := range []string{"plain", "grid", "default"} {
		out, _ := runAccuracyCLI(t, "pretty", "-U", "-Z", "-r", "beta", "-S", style, input)
		if strings.Contains(out, "alpha") || strings.Contains(out, "beta") || strings.Contains(out, "row") || !strings.Contains(out, "x") || !strings.Contains(out, "y") {
			t.Fatalf("%s: %q", style, out)
		}
	}
	out, _ := runAccuracyCLI(t, "pretty", "-H", "-U", "-S", "plain", input)
	if !strings.Contains(out, "alpha") {
		t.Fatalf("-H lost its first data row: %q", out)
	}
}

func TestPrettyUnicodeWrapDelimiter(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "a\na界bcdef\n")
	out, _ := runAccuracyCLI(t, "pretty", "-x", "界", "-W", "5", input)
	if !strings.Contains(out, "\nbcdef") {
		t.Fatal(out)
	}
	for _, x := range []string{"", "界界"} {
		assertInputError(t, "wrap-delimiter", "pretty", "-x", x, input)
	}
}

func TestPrettyMultilineHeader(t *testing.T) {
	input := writeAccuracyInput(t, "multiline.csv", "col,\"column\ntwo\"\na,\"Line1\r\nLine2\"\n")
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"default", nil, []string{"col | column", "    | two", "a   | Line1", "    | Line2"}},
		{"flatten", []string{"--flatten"}, []string{"col | column two", "a   | Line1 Line2"}},
		{"wrap", []string{"-W", "3,4"}, []string{"col | colu", "    | mn", "    | two", "a   | Line", "    | 1", "    | Line", "    | 2"}},
		{"clip", []string{"-W", "3,4", "--clip", "--clip-mark", "."}, []string{"col | col.", "    | two", "a   | Lin.", "    | Lin."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"pretty", "-S", "grid"}, tc.args...)
			out, _ := runAccuracyCLI(t, append(args, input)...)
			var got []string
			for _, line := range strings.Split(out, "\n") {
				if strings.HasPrefix(line, "| ") && strings.HasSuffix(line, "|") {
					got = append(got, strings.TrimRight(line[2:len(line)-1], " "))
				}
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Fatalf("unexpected table:\n%s", out)
			}
		})
	}
}

func TestPrettyAlignmentFlagCSVRecords(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,\"la\nbel\",c\nx,1,z\ny,1234,w\n")
	for _, flag := range []string{"-r", "-m"} {
		assertInputError(t, "expected one CSV record", "pretty", flag, "a\nc", input)
		got, _ := runAccuracyCLI(t, "pretty", flag, "a", flag, "\"la\nbel\"", input)
		want, _ := runAccuracyCLI(t, "pretty", flag, "1,2", input)
		if got != want {
			t.Errorf("%s: got %q, want %q", flag, got, want)
		}
	}
}
