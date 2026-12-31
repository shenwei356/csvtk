package cmd

import "testing"

// TestFreqIgnoreCaseKeepsFirstSpelling verifies that -i groups values
// case-insensitively but reports the spelling first seen, as fold and join do.
func TestFreqIgnoreCaseKeepsFirstSpelling(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "name\nRobert\nrobert\nROBERT\nKen\nken\n")
	for _, args := range [][]string{
		{"freq", "-i", input},
		{"freq", "-i", "-k", input},
		{"freq", "-i", "-n", "-r", input},
	} {
		out, _ := runAccuracyCLI(t, args...)
		want := "name,frequency\nRobert,3\nKen,2\n"
		if args[2] == "-k" {
			want = "name,frequency\nKen,2\nRobert,3\n"
		}
		if out != want {
			t.Fatalf("csvtk %v: got %q, want %q", args, out, want)
		}
	}
}
