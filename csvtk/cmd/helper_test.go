package cmd

import (
	"strings"
	"testing"
)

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
