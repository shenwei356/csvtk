package cmd

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"strings"
	"testing"
)

func TestUnicodeDelimitersThroughCut(t *testing.T) {
	for _, tc := range []struct {
		in, out rune
	}{
		{',', '|'},
		{';', '界'},
		{'§', '💠'},
		{'界', '§'},
		{'💠', ';'},
	} {
		t.Run(string(tc.in)+"/"+string(tc.out), func(t *testing.T) {
			want := [][]string{
				{"first", "number", "last"},
				{"0", "-42", ""},
				{"left" + string(tc.in) + "right", "1e300", ""},
				{"left" + string(tc.out) + "right", "-1e-300", "000"},
				{"quoted\"value\nline", "-0", ""},
			}
			var source bytes.Buffer
			writer := csv.NewWriter(&source)
			writer.Comma = tc.in
			if err := writer.WriteAll(want); err != nil {
				t.Fatal(err)
			}
			input := writeAccuracyInput(t, "input.csv", "※ comment\n"+source.String())
			for _, quoteAll := range []bool{false, true} {
				args := []string{"cut", "-f", "1-", "-d", string(tc.in), "-D", string(tc.out), "-C", "※"}
				if quoteAll {
					args = append(args, "--quote-all")
				}
				out, _ := runAccuracyCLI(t, append(args, input)...)
				reader := csv.NewReader(strings.NewReader(out))
				reader.Comma = tc.out
				got, err := reader.ReadAll()
				if err != nil {
					t.Fatalf("quoteAll=%v: invalid output %q: %v", quoteAll, out, err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("quoteAll=%v: got %q, want %q", quoteAll, got, want)
				}
			}
		})
	}
}

func TestDelimiterRejectsMultipleRunes(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n0,\n")
	for _, flag := range []string{"--delimiter", "--out-delimiter", "--comment-char"} {
		for _, value := range []string{"ab", "§x", "e\u0301"} {
			t.Run(flag+"/"+value, func(t *testing.T) {
				assertInputError(t, "value of flag "+flag+" should has length of 1", "cut", "-f", "1-", flag, value, input)
			})
		}
	}
	out, _ := runAccuracyCLI(t, "cut", "-f", "1-", "--comment-char", "", input)
	if out != "a,b\n0,\n" {
		t.Fatalf("empty comment character: got %q", out)
	}
}

func TestDelimiterRejectsInvalidUTF8(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n0,\n")
	for _, flag := range []string{"--delimiter", "--out-delimiter", "--comment-char"} {
		t.Run(flag, func(t *testing.T) {
			assertInputError(t, "value of flag "+flag+" should be valid UTF-8", "cut", "-f", "1-", flag, string([]byte{0xff}), input)
		})
	}
}

func TestOutTabsOverridesDelimiter(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	for _, cmd := range []string{"cut", "freq"} {
		out, _ := runAccuracyCLI(t, cmd, "-f", "1,2", "-T", "-D", "界", input)
		if !strings.HasPrefix(out, "a\tb") || !strings.Contains(out, "\n1\t2") {
			t.Errorf("%s: got %q", cmd, out)
		}
	}
}

// Format converters keep their target delimiter even with conflicting global flags.
func TestConversionDelimiters(t *testing.T) {
	for _, tc := range []struct{ command, input, want string }{
		{"csv2tab", "a,b\n1,2\n", "a\tb\n1\t2\n"},
		{"tab2csv", "a\tb\n1\t2\n", "a,b\n1,2\n"},
	} {
		input := writeAccuracyInput(t, "input", tc.input)
		args := []string{tc.command, "-D", "界", input}
		if tc.command == "tab2csv" {
			args = append(args, "-T", "-t")
		}
		if got, _ := runAccuracyCLI(t, args...); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.command, got, tc.want)
		}
	}
}
