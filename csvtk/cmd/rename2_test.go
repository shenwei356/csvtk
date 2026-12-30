package cmd

import (
	"math"
	"strconv"
	"testing"
)

// TestRename2LiteralKV preserves dollars when mapped values replace header names.
func TestRename2LiteralKV(t *testing.T) { testLiteralKV(t, "rename2") }

// TestRename2DeleteHeader suppresses the renamed header while preserving data.
func TestRename2DeleteHeader(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nx,y\n")
	out, _ := runAccuracyCLI(t, "rename2", "-f", "1", "-p", "a", "-r", "new", "-U", input)
	if out != "x,y\n" {
		t.Fatal(out)
	}
}

func TestRename2NumberOverflow(t *testing.T) {
	input := writeAccuracyInput(t, "x.csv", "a,b\nx,y\n")
	max := strconv.Itoa(math.MaxInt)
	assertInputError(t, "{nr} overflows", "rename2", "-f", "1-", "-n", max, "-p", ".", "-r", "{nr}", input)
	out, _ := runAccuracyCLI(t, "rename2", "-f", "1-", "-n", max, "-p", "a", "-r", "{nr}", input)
	if out != max+",b\nx,y\n" {
		t.Fatal(out)
	}
}
