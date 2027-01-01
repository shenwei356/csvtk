package cmd

import (
	"os"
	"strings"
	"testing"
)

// TestParseNumber checks decimal grouping and malformed numeric literals.
func TestParseNumber(t *testing.T) {
	for _, s := range []string{".5", "1234.", "-.5e-2", "+12,345.67E+2", "-1,234,567.e-3"} {
		if _, err := parseNumber(s); err != nil {
			t.Errorf("rejected %q", s)
		}
	}
	for _, s := range []string{"1,234,56", "1.2,345", "1e1,000", "1,000e+", ",123", "1_0,000", "1__2", "1_", "_1", "0X", "0B102", "0o8", "0X1.8", "NaN", "Inf", "-Infinity"} {
		if _, err := parseNumber(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

// TestLineBufferLimit checks the byte limit after scanner growth, including at EOF.
func TestLineBufferLimit(t *testing.T) {
	line := strings.Repeat("x", 128<<10)
	for _, cmd := range []string{"fix-quotes", "space2tab"} {
		for name, ending := range map[string]string{"LF": "\n", "CRLF": "\r\n", "EOF": ""} {
			t.Run(cmd+"/"+name, func(t *testing.T) {
				input := writeAccuracyInput(t, "exact", line+ending)
				out, _ := runAccuracyCLI(t, cmd, "-b", "128K", input)
				if out != line+"\n" {
					t.Fatal("exact-limit line changed")
				}
				input = writeAccuracyInput(t, "long", line+"x"+ending)
				assertInputError(t, "token too long", cmd, "-b", "128K", input)
			})
		}
	}
}

// TestParseByteSize rejects values that cannot safely become buffer lengths.
func TestParseByteSize(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int64
	}{
		{"1K", 1024}, {"1.5M", 1572864}, {" 2 b ", 2}, {"1e3", 1000}, {"0", 0},
	} {
		got, err := ParseByteSize(tc.text)
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %d, error %v", tc.text, got, err)
		}
	}
	for _, value := range []string{"NaN", "Inf", "-Inf", "NaNG", "1e20", "9223372036854775808G", "-1", "-1K", "K"} {
		if got, err := ParseByteSize(value); err == nil {
			t.Fatalf("accepted %q as %d", value, got)
		}
	}
}

func TestNth(t *testing.T) {
	for i, want := range map[int]string{
		1: "1st", 2: "2nd", 3: "3rd", 4: "4th", 10: "10th",
		11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd",
		23: "23rd", 101: "101st", 111: "111th", 112: "112th", 113: "113th",
	} {
		if got := nth(i); got != want {
			t.Errorf("nth(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestDirectoryInputPreservesOutput(t *testing.T) {
	dir := t.TempDir()
	list := writeAccuracyInput(t, "list", dir+"\n")
	for _, args := range [][]string{{dir}, {"-X", list}} {
		out := writeAccuracyInput(t, "out.csv", "old")
		assertInputError(t, "is a directory", append([]string{"head", "-o", out}, args...)...)
		if b, err := os.ReadFile(out); err != nil || string(b) != "old" {
			t.Fatalf("%v: %q, %v", args, b, err)
		}
	}
}

func TestDecimalWidthLimit(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "x\n1.5\n")
	for _, args := range [][]string{
		{"mutate2", "-n", "y", "-e", "$x", "-w"},
		{"mutate3", "-n", "y", "-e", "$x", "-w"},
		{"round", "-n"},
		{"summary", "-f", "x:mean", "-w"},
	} {
		t.Run(args[0], func(t *testing.T) {
			out, _ := runAccuracyCLI(t, append(args, "1074", input)...)
			if !strings.HasSuffix(out, "1.5"+strings.Repeat("0", 1073)+"\n") {
				t.Fatal("expected exactly 1074 decimal places")
			}
			output := writeAccuracyInput(t, "output.csv", "keep\n")
			assertInputError(t, "--decimal-width must be at most 1074", append(args, "1075", "-o", output, input)...)
			if data, err := os.ReadFile(output); err != nil || string(data) != "keep\n" {
				t.Fatalf("existing output changed: %q, %v", data, err)
			}
		})
	}
}

func TestCompressedFileList(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "k,v\nx,1\n")
	list := writeAuxiliaryGzip(t, "\n"+input+"\r\n"+input, "")
	if err := os.Rename(list, list+".txt"); err != nil {
		t.Fatal(err)
	}
	if got, _ := runAccuracyCLI(t, "concat", "-X", list+".txt"); got != "k,v\nx,1\nx,1\n" {
		t.Fatal(got)
	}
	assertInputError(t, "read file list", "concat", "-X", writeAuxiliaryGzip(t, input+"\n", "checksum"))
}
