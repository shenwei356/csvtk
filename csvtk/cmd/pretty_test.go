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
	input := writeAccuracyInput(t, "multiline.csv", "col1,\"column\ntwo\"\na,\"Line1\nLine2\"\n")
	out, _ := runAccuracyCLI(t, "pretty", input)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 || strings.Join(strings.Fields(lines[0]), " ") != "col1 column two" ||
		strings.Join(strings.Fields(lines[2]), " ") != "a Line1 Line2" {
		t.Fatalf("misaligned table: %q", out)
	}
}
