package cmd

import (
	"fmt"
	"strings"
	"testing"
)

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

// TestInterCompactsCandidates checks that pruning preserves order and duplicate handling.
func TestInterCompactsCandidates(t *testing.T) {
	var leftContents strings.Builder
	leftContents.WriteString("id,tag\nB,X\n")
	for i := 0; i < 64; i++ {
		fmt.Fprintf(&leftContents, "other%d,X\n", i)
	}
	leftContents.WriteString("A,X\nb,x\nC,Y\n")
	left := writeAccuracyInput(t, "left.csv", leftContents.String())
	middle := writeAccuracyInput(t, "middle.csv", "id,tag\nC,y\nC,Y\na,x\nB,x\n")
	right := writeAccuracyInput(t, "right.csv", "id,tag\nother0,X\na,x\nB,X\n")

	out, _ := runAccuracyCLI(t, "inter", "-i", "-f", "id,tag", left, middle, right)
	if want := "id,tag\nb,x\nA,X\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}
