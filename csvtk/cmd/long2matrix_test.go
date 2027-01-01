package cmd

import "testing"

// TestLong2MatrixNaNFiltering treats NaN like other non-numeric data when filtering.
func TestLong2MatrixNaNFiltering(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b,v\nx,x,NaN\nx,y,1\ny,x,text\ny,y,-1\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, ",x,y\nx,NaN,1\ny,text,-1\n"},
		{[]string{"-m", "0"}, ",x,y\nx,,1\ny,,\n"},
		{[]string{"-m", "0", "-N"}, ",x,y\nx,NaN,1\ny,text,\n"},
		{[]string{"-m", "0", "-B", "--na", "NA"}, ",x,y\nx,NA,1\ny,NA,NA\n"},
	} {
		out, _ := runAccuracyCLI(t, append(append([]string{"long2matrix"}, tc.args...), input)...)
		if out != tc.want {
			t.Fatalf("%v: got %q; want %q", tc.args, out, tc.want)
		}
	}
	for _, args := range [][]string{{"-m", "NaN"}, {"-M", "NaN"}, {"-m", "2", "-M", "1"}} {
		assertInputError(t, "value bounds", append(append([]string{"long2matrix"}, args...), input)...)
	}
}

func TestLong2MatrixGroupedNumbers(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "a,b,v\nA,A,1_11\nA,B,\"1,000\"\n")
	out, _ := runAccuracyCLI(t, "long2matrix", "-m", "100", input)
	if out != ",A,B\nA,1_11,\"1,000\"\nB,,\n" {
		t.Fatal(out)
	}
}

func TestLong2MatrixInfinityFiltering(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "a,b,v\nA,A,1\nA,B,+Inf\nB,A,-Infinity\nB,B,2\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-m", "0", "-N"}, ",A,B\nA,1,\nB,,2\n"},
		{[]string{"-m", "0", "-M", "+Inf"}, ",A,B\nA,1,+Inf\nB,,2\n"},
		{[]string{"-m", "-Inf", "-M", "0"}, ",A,B\nA,,\nB,-Infinity,\n"},
	} {
		args := append([]string{"long2matrix", input}, tc.args...)
		if out, _ := runAccuracyCLI(t, args...); out != tc.want {
			t.Errorf("%v: got %q, want %q", tc.args, out, tc.want)
		}
	}
}

func TestLong2MatrixNaturalTies(t *testing.T) {
	input := writeAccuracyInput(t, "ids.csv", "x,y,v\nS1,S01,1\nS01,S2,2\nS2,S10000000000000000000,3\n")
	want := ",S01,S1,S2,S10000000000000000000\nS01,,,2,\nS1,1,,,\nS2,,,,3\nS10000000000000000000,,,,\n"
	if out, _ := runAccuracyCLI(t, "long2matrix", input); out != want {
		t.Fatal(out)
	}
}
