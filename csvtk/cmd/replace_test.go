package cmd

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// TestReplaceExpandedGroups checks that group selectors never become replacement fields.
func TestReplaceExpandedGroups(t *testing.T) {
	input := writeAccuracyInput(t, "groups.csv", "key1,key2,value\nx,z,a\ny,z,b\nx,z,c\nx,w,d\nx,z,e\n")
	for _, selection := range []struct {
		fields, groups string
		fuzzy          bool
	}{
		{"3", "1-2", false}, {"value", "key1,key2", false}, {"value", "key*", true},
	} {
		for _, numbering := range []struct {
			symbol string
			values []string
		}{
			{"gnr", []string{"1", "1", "2", "1", "3"}},
			{"enr", []string{"1", "2", "1", "3", "1"}},
			{"rnr", []string{"1", "2", "3", "4", "5"}},
		} {
			t.Run(selection.groups+numbering.symbol, func(t *testing.T) {
				args := []string{"replace", "-f", selection.fields, "-g", selection.groups, "-p", ".+", "-r", "{" + numbering.symbol + "}"}
				if selection.fuzzy {
					args = append(args, "-F")
				}
				out, _ := runAccuracyCLI(t, append(args, input)...)
				rows := parseAccuracyCSV(t, out)
				originals := parseAccuracyCSV(t, "key1,key2,value\nx,z,a\ny,z,b\nx,z,c\nx,w,d\nx,z,e\n")
				for i, row := range rows[1:] {
					if row[0] != originals[i+1][0] || row[1] != originals[i+1][1] || row[2] != numbering.values[i] {
						t.Fatalf("wrong group or modified key: %q", rows)
					}
				}
			})
		}
	}
	// Open group ranges and overlapping replacement/group columns retain their order.
	input = writeAccuracyInput(t, "open.csv", "value,key1,key2\na,x,z\nb,y,z\nc,x,z\n")
	out, _ := runAccuracyCLI(t, "replace", "-f", "1", "-g", "2-", "-p", ".+", "-r", "{gnr}", input)
	if out != "value,key1,key2\n1,x,z\n1,y,z\n2,x,z\n" {
		t.Fatal(out)
	}
	input = writeAccuracyInput(t, "headerless.csv", "x,z,a\ny,z,b\nx,z,c\n")
	out, _ = runAccuracyCLI(t, "replace", "-H", "-f", "3", "-g", "1-2", "-p", ".+", "-r", "{gnr}", input)
	if out != "x,z,1\ny,z,1\nx,z,2\n" {
		t.Fatal(out)
	}
}

// TestReplaceLiteralKV covers literal map values, missing keys and active template captures.
func TestReplaceLiteralKV(t *testing.T) { testLiteralKV(t, "replace") }

// testLiteralKV runs the same literal-value contract against data and header replacement.
func testLiteralKV(t *testing.T, command string) {
	kv := writeAccuracyInput(t, "kv.tsv", "a\tcost$5\nb\t$1\nc\t${name}$$\\path\n")
	for _, tc := range []struct {
		key, want string
		extra     []string
	}{
		{"a", "cost$5", nil}, {"b", "$1", nil}, {"c", "${name}$$\\path", nil},
		{"$missing", "$missing", []string{"-K"}},
		{"missing", "$1${name}$$", []string{"--key-miss-repl", "$1${name}$$"}},
	} {
		for _, template := range []string{"{kv}", "$1:{kv}:{kv}:$$"} {
			t.Run(fmt.Sprintf("%s/%s", tc.key, template), func(t *testing.T) {
				input := writeAccuracyInput(t, "input.csv", "key\n"+tc.key+"\n")
				if command == "rename2" {
					input = writeAccuracyInput(t, "input.csv", tc.key+"\nvalue\n")
				}
				args := []string{command, "-f", "1", "-p", "^(.+)$", "-r", template, "-k", kv}
				args = append(args, tc.extra...)
				args = append(args, input)
				out, _ := runAccuracyCLI(t, args...)
				rows := parseAccuracyCSV(t, out)
				i := 1
				if command == "rename2" {
					i = 0
				}
				want := tc.want
				if strings.HasPrefix(template, "$1:") {
					want = tc.key + ":" + want + ":" + want + ":$"
				}
				if rows[i][0] != want {
					t.Fatalf("got %q; want %q", rows[i][0], want)
				}
			})
		}
	}
}

// TestReplaceIndependentExclusions keeps replacement fields separate from group fields.
func TestReplaceIndependentExclusions(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b,c\nx,y,z\nx,y,q\nx,w,z\n")
	for _, tc := range []struct {
		target, group string
		fuzzy         bool
	}{
		{"-1,-2", "-3", false}, {"-a,-b", "-c", false}, {"-a,-b", "a,b", false},
		{"3", "-3", false}, {"c", "-c*", true}, {"3", "a,b", false},
	} {
		args := []string{"replace", "-f", tc.target, "-g", tc.group, "-p", ".+", "-r", "{gnr}"}
		if tc.fuzzy {
			args = append(args, "-F")
		}
		out, _ := runAccuracyCLI(t, append(args, input)...)
		if out != "a,b,c\nx,y,1\nx,y,2\nx,w,1\n" {
			t.Fatalf("%v: %q", args, out)
		}
	}
}

// TestReplaceIncrNum checks that every kind of record number advances by --incr-num.
func TestReplaceIncrNum(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "key,value\nx,a\nx,b\ny,c\nx,d\n")
	for _, tc := range []struct {
		symbol, want string
	}{
		{"nr", "key,value\nx,10\nx,15\ny,20\nx,25\n"},
		{"gnr", "key,value\nx,10\nx,15\ny,10\nx,20\n"},
		{"enr", "key,value\nx,10\nx,10\ny,15\nx,10\n"},
		{"rnr", "key,value\nx,10\nx,10\ny,15\nx,20\n"},
	} {
		args := []string{"replace", "-f", "value", "-p", ".+", "-r", "{" + tc.symbol + "}", "-n", "10", "--incr-num", "5"}
		if tc.symbol != "nr" {
			args = append(args, "-g", "key")
		}
		out, _ := runAccuracyCLI(t, append(args, input)...)
		if out != tc.want {
			t.Errorf("{%s}: %q, want %q", tc.symbol, out, tc.want)
		}
	}
}

// TestReplaceRecordNumberOverflow checks the last valid number and the first overflowing match.
func TestReplaceRecordNumberOverflow(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id\na\nb\na\n")
	max := strconv.Itoa(math.MaxInt)
	args := []string{"replace", "-p", "^a$", "-r", "{NR}", "--incr-num", max, input}
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIAccuracyHelper$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "record number {nr} overflows") {
		t.Fatalf("expected record number overflow error, got %v, output %q", err, out)
	}

	input = writeAccuracyInput(t, "boundary.csv", "id\na\nb\n")
	out, _ := runAccuracyCLI(t, "replace", "-p", "^a$", "-r", "{nr}", "-n", max, input)
	if want := "id\n" + max + "\nb\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func TestReplaceGroupOverflow(t *testing.T) {
	max := strconv.Itoa(math.MaxInt)
	input := writeAccuracyInput(t, "x.csv", "a,b\nx,1\nx,2\ny,3\nx,4\n")
	for _, token := range []string{"{gnr}", "{enr}", "{rnr}"} {
		args := []string{"replace", "-g", "1", "-f", "2", "-r", token, "-n", max}
		assertInputError(t, token+" overflows", append(args, "-p", ".", input)...)
		out, _ := runAccuracyCLI(t, append(args, "-p", "^1$", input)...)
		if out != "a,b\nx,"+max+"\nx,2\ny,3\nx,4\n" {
			t.Fatal(out)
		}
	}
}

func TestReplaceFoldedKeys(t *testing.T) {
	kv := writeAccuracyInput(t, "kv.tsv", "a\tfirst\nA\tlast\n")
	input := writeAccuracyInput(t, "x.csv", "a\na\n")
	for _, cmd := range []string{"rename2", "replace"} {
		out, _ := runAccuracyCLI(t, cmd, "-i", "-k", kv, "-f", "1", "-p", "(.)", "-r", "{kv}", input)
		if cmd == "rename2" && out != "last\na\n" || cmd == "replace" && out != "a\nlast\n" {
			t.Fatal(out)
		}
	}
}

func TestReplaceEmptyGroups(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,grp\na,A\nb,B\n")
	out := writeAccuracyInput(t, "old.csv", "old")
	for _, g := range []string{"missing*", "-1-"} {
		assertInputError(t, "no group fields", "replace", "-F", "-f", "id", "-g", g, "-r", "{gnr}", "-o", out, input)
		if got, _ := os.ReadFile(out); string(got) != "old" {
			t.Fatal("invalid group changed output")
		}
	}
}

func TestReplaceNumberWidth(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id\nx\n")
	for _, command := range []string{"replace", "rename2"} {
		args := []string{command, "-f", "1", "-p", "^", "-r", "{nr}", input, "--nr-width"}
		assertInputError(t, "--nr-width", append(args, "1025")...)
		out, _ := runAccuracyCLI(t, append(args, "1024")...)
		if !strings.Contains(out, strings.Repeat("0", 1023)+"1") {
			t.Fatalf("%s: padding lost", command)
		}
	}
}

func TestReplaceGroupFlagCSVRecords(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "group,\"la\nbel\",value\nA,x,orig\nA,y,orig\nA,x,orig\n")
	args := []string{"replace", "-f", "3", "-p", "orig", "-r", "{gnr}"}
	assertInputError(t, "expected one CSV record", append(append([]string{}, args...), "-g", "group\nvalue", input)...)
	got, _ := runAccuracyCLI(t, append(args, "-g", "group", "-g", "\"la\nbel\"", input)...)
	if got != "group,\"la\nbel\",value\nA,x,1\nA,y,1\nA,x,2\n" {
		t.Fatal(got)
	}
}
