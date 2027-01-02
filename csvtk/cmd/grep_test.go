package cmd

import "testing"

func TestGrepOverlappingPatterns(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "ab\nac\nab\n")
	file := writeAccuracyInput(t, "patterns", "^ab$\n^a\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-p", "^a", "-p", "^ab$"}, "ab\nab\n"},
		{[]string{"-P", file}, "ab\nac\n"},
		{[]string{"-p", "^a", "-P", file}, "ab\nab\n"},
	} {
		args := append([]string{"grep", "-H", "-N", "-r", "--delete-matched", input}, tc.args...)
		out, _ := runAccuracyCLI(t, args...)
		if out != tc.want {
			t.Errorf("%v: got %q, want %q", args, out, tc.want)
		}
	}
}

func TestGrepPatternOrderAcrossFields(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nbar,foo\nbar,z\n")
	for _, fields := range []string{"1,2", "2,1"} {
		got, _ := runAccuracyCLI(t, "grep", "-f", fields, "-r", "-p", "^foo$,foo|bar", "--delete-matched", input)
		if got != "a,b\nbar,foo\nbar,z\n" {
			t.Errorf("fields %s: got %q", fields, got)
		}
	}
}
