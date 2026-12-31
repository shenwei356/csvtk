package cmd

import "testing"

// TestMatrix2LongNaNFiltering checks filtering, explicit retention, and invalid bounds.
func TestMatrix2LongNaNFiltering(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", ",x,y\nx,NaN,1\ny,text,-1\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "col1,col2,value\nx,x,NaN\nx,y,1\ny,x,text\ny,y,-1\n"},
		{[]string{"-m", "0"}, "col1,col2,value\nx,y,1\n"},
		{[]string{"-m", "0", "-N"}, "col1,col2,value\nx,x,NaN\nx,y,1\ny,x,text\n"},
	} {
		out, _ := runAccuracyCLI(t, append(append([]string{"matrix2long"}, tc.args...), input)...)
		if out != tc.want {
			t.Fatalf("%v: got %q; want %q", tc.args, out, tc.want)
		}
	}
	for _, args := range [][]string{{"-m", "NaN"}, {"-M", "NaN"}, {"-m", "2", "-M", "1"}} {
		assertInputError(t, "value bounds", append(append([]string{"matrix2long"}, args...), input)...)
	}
}

func TestMatrix2LongGroupedNumbers(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", ",A,B\nA,1_11,\"1,000\"\nB,1,2\n")
	out, _ := runAccuracyCLI(t, "matrix2long", "-m", "100", input)
	if out != "col1,col2,value\nA,A,1_11\nA,B,\"1,000\"\n" {
		t.Fatal(out)
	}
}

func TestMatrix2LongInfinityFiltering(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", ",A,B\nA,1,+Inf\nB,-Infinity,2\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-m", "0", "-N"}, "col1,col2,value\nA,A,1\nB,B,2\n"},
		{[]string{"-m", "0", "-M", "+Inf"}, "col1,col2,value\nA,A,1\nA,B,+Inf\nB,B,2\n"},
		{[]string{"-m", "-Inf", "-M", "0"}, "col1,col2,value\nB,A,-Infinity\n"},
	} {
		args := append([]string{"matrix2long", input}, tc.args...)
		if out, _ := runAccuracyCLI(t, args...); out != tc.want {
			t.Errorf("%v: got %q, want %q", tc.args, out, tc.want)
		}
	}
}
