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

// TestFreqCompositeOrdering covers case-insensitive grouping and sort ties.
func TestFreqCompositeOrdering(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b,unused\nZ,One,first\nz,ONE,second\nA,Two,third\na,TWO,fourth\nA,One,fifth\n")
	for _, tc := range []struct {
		options []string
		want    string
	}{
		{nil, "Z,One,2\nA,Two,2\nA,One,1\n"},
		{[]string{"-k"}, "A,One,1\nA,Two,2\nZ,One,2\n"},
		{[]string{"-k", "-r"}, "Z,One,2\nA,Two,2\nA,One,1\n"},
		{[]string{"-n"}, "A,One,1\nA,Two,2\nZ,One,2\n"},
		{[]string{"-n", "-r"}, "A,Two,2\nZ,One,2\nA,One,1\n"},
	} {
		args := append([]string{"freq", "-i", "-f", "a,b"}, tc.options...)
		out, _ := runAccuracyCLI(t, append(args, input)...)
		if want := "a,b,frequency\n" + tc.want; out != want {
			t.Errorf("csvtk %v: got %q, want %q", args, out, want)
		}
	}
}
