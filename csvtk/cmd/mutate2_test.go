package cmd

import "testing"

func TestMutate2NumericArray(t *testing.T) {
	in := writeAccuracyInput(t, "data.csv", "x,y\n1,2\n")
	out, _ := runAccuracyCLI(t, "mutate2", "-n", "r", "-e", "($x,$y)", in)
	if out != "x,y,r\n1,2,[1 2]\n" {
		t.Fatal(out)
	}
}
