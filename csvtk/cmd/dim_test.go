package cmd

import "testing"

func TestDimEmptyColumns(t *testing.T) {
	empty := writeAccuracyInput(t, "empty.csv", "")
	comment := writeAccuracyInput(t, "comment.csv", "# no records\n")
	data := writeAccuracyInput(t, "data.csv", "a,b\n1,2\n")
	for _, flags := range [][]string{{"--cols", "-n"}, {"--cols", "--tabular", "-n"}} {
		args := append([]string{"dim"}, flags...)
		out, _ := runAccuracyCLI(t, append(args, empty, comment, data)...)
		if out != "0\n0\n2\n" {
			t.Fatalf("%v: %q", flags, out)
		}
	}
	out, _ := runAccuracyCLI(t, "dim", "--tabular", "-n", empty, data)
	if out != "num_cols\tnum_rows\n0\t0\n2\t1\n" {
		t.Fatal(out)
	}
	assertInputError(t, "none of the others", "dim", "--cols", "--rows", data)
}
