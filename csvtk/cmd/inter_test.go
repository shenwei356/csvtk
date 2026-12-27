package cmd

import "testing"

// TestInterPreservesFirstFileOrder keeps the intersection deterministic:
// rows come out in the order they first appear in the first file, like fold.
func TestInterPreservesFirstFileOrder(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "id\n1\n2\n3\n4\n5\n6\n7\n8\n")
	right := writeAccuracyInput(t, "right.csv", "id\n8\n6\n4\n2\n")
	out, _ := runAccuracyCLI(t, "inter", "-f", "id", left, right)
	if want := "id\n2\n4\n6\n8\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}
