package cmd

import "testing"

// TestFilterAnyMissingValues keeps matches regardless of the missing column's position.
func TestFilterAnyMissingValues(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nNA,1\n1,NA\n.,2\n-1,0\n2,3\n")
	for _, fields := range []string{"a,b", "b,a"} {
		out, _ := runAccuracyCLI(t, "filter", "--any", "-f", fields+">0", input)
		if out != "a,b\nNA,1\n1,NA\n.,2\n2,3\n" {
			t.Fatalf("%s: %q", fields, out)
		}
	}
	out, _ := runAccuracyCLI(t, "filter", "-f", "a,b>0", input)
	if out != "a,b\n2,3\n" {
		t.Fatalf("all fields: %q", out)
	}
}

func TestFilterNumericLiterals(t *testing.T) {
	input := writeAccuracyInput(t, "values.csv", "n\n1_6\n0xF\n0B10000\n0o20\n0X1p4\n1__6\n")
	for _, threshold := range []string{"1_6", "0b1_0000", "0O20", "0x10", "0X1P4"} {
		out, _ := runAccuracyCLI(t, "filter", "-f", "n="+threshold, input)
		if out != "n\n1_6\n0B10000\n0o20\n0X1p4\n" {
			t.Errorf("%s: %q", threshold, out)
		}
	}
}

func TestFilterLargeIntegerTies(t *testing.T) {
	input := writeAccuracyInput(t, "n.csv", "n\n9007199254740992\n9007199254740993\n0x20000000000001\n-9007199254740993\n")
	for expr, want := range map[string]string{"n=9007199254740993": "9007199254740993\n0x20000000000001\n", "n<-9007199254740992": "-9007199254740993\n", "n>=9007199254740993": "9007199254740993\n0x20000000000001\n"} {
		if out, _ := runAccuracyCLI(t, "filter", "-f", expr, input); out != "n\n"+want {
			t.Errorf("%s: %q", expr, out)
		}
	}
}
