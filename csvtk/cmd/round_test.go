package cmd

import "testing"

// TestRoundNumericForms preserves exponents and leaves non-numeric fields intact.
func TestRoundNumericForms(t *testing.T) {
	input := writeAccuracyInput(t, "numbers.csv", "x\n1.234\n12\n-2.5\n.1234\n1.234e5\n-1.234E-05\n+2.\n.\ntext\n")
	out, _ := runAccuracyCLI(t, "round", "-n", "2", input)
	want := "x\n1.23\n12.00\n-2.50\n0.12\n1.23e5\n-1.23E-05\n2.00\n.\ntext\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// TestRoundLongNumbers keeps digits that a float64 cannot hold.
func TestRoundLongNumbers(t *testing.T) {
	for _, tt := range []struct{ width, value, want string }{
		{"2", "12345678901234567890", "12345678901234567890.00"},
		{"2", "-9007199254740993", "-9007199254740993.00"},
		{"2", "+20261230123456789.", "20261230123456789.00"},
		{"2", "12345678901234567.891E-05", "12345678901234567.89E-05"},
		{"20", "0.1234567890123456789012", "0.12345678901234567890"},
		{"20", ".1234567890123456789012", "0.12345678901234567890"},
		// short numbers
		{"2", "1.005", "1.00"},
		{"2", "0.125", "0.12"},
		{"2", "-0", "-0.00"},
		{"2", "0.1250000000000000", "0.12"},
		{"2", "-0.0000000000000000", "-0.00"},
		{"2", "-0.135", "-0.14"},
		{"2", "00000000002.675", "2.68"},
		{"2", "0.1250000000000001", "0.13"},
		{"2", "-999.995e+7", "-1000.00e+7"},
		{"0", "-.5", "-0"},
		{"0", "999.5", "1000"},
		{"20", "1.005", "1.00500000000000000000"},
	} {
		input := writeAccuracyInput(t, "numbers.csv", "x\n"+tt.value+"\n")
		out, _ := runAccuracyCLI(t, "round", "-n", tt.width, input)
		if want := "x\n" + tt.want + "\n"; out != want {
			t.Errorf("round -n %s %s: got %q, want %q", tt.width, tt.value, out, want)
		}
	}
}
