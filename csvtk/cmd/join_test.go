package cmd

import (
	"context"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestJoinHeaderOnlyTables checks that zero-row tables retain their columns
// and participate in inner, left, and outer joins at every input position.
func TestJoinHeaderOnlyTables(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "k,a\nx,L\n")
	right := writeAccuracyInput(t, "right.csv", "k,b\nx,R\n")
	third := writeAccuracyInput(t, "third.csv", "k,c\nx,T\n")
	emptyLeft := writeAccuracyInput(t, "left.csv", "k,a\n")
	emptyRight := writeAccuracyInput(t, "right.csv", "k,b\n")
	emptyThird := writeAccuracyInput(t, "third.csv", "k,c\n")
	cases := []struct {
		name   string
		files  []string
		header []string
		left   []string
		outer  []string
	}{
		{"first", []string{emptyLeft, right}, []string{"k", "a", "b"}, nil, []string{"x", "NA", "R"}},
		{"last", []string{left, emptyRight}, []string{"k", "a", "b"}, []string{"x", "L", "NA"}, []string{"x", "L", "NA"}},
		{"middle", []string{left, emptyRight, third}, []string{"k", "a", "b", "c"}, []string{"x", "L", "NA", "T"}, []string{"x", "L", "NA", "T"}},
		{"after match", []string{left, right, emptyThird}, []string{"k", "a", "b", "c"}, []string{"x", "L", "R", "NA"}, []string{"x", "L", "R", "NA"}},
		{"all", []string{emptyLeft, emptyRight}, []string{"k", "a", "b"}, nil, nil},
	}
	for _, tc := range cases {
		for _, mode := range []string{"inner", "left", "outer"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				args := []string{"join", "-f", "k", "--na", "NA"}
				want := [][]string{tc.header}
				switch mode {
				case "left":
					args = append(args, "-L")
					if tc.left != nil {
						want = append(want, tc.left)
					}
				case "outer":
					args = append(args, "-O")
					if tc.outer != nil {
						want = append(want, tc.outer)
					}
				}
				out, _ := runAccuracyCLI(t, append(args, tc.files...)...)
				if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %q, want %q", got, want)
				}
			})
		}
	}
}

// TestJoinHeaderOnlyOptions checks header formatting and left-join options when
// the right input contributes columns but has no rows to match.
func TestJoinHeaderOnlyOptions(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "k,a\nx,L\n")
	right := writeAccuracyInput(t, "right.csv", "k,b\n")
	cases := []struct {
		name string
		args []string
		want [][]string
	}{
		{"keep unmatched", []string{"-k"}, [][]string{{"k", "a", "b"}, {"x", "L", "NA"}}},
		{"default blank", []string{"-L", "--na", ""}, [][]string{{"k", "a", "b"}, {"x", "L", ""}}},
		{"prefix", []string{"-L", "-p", "-e"}, [][]string{{"k", "left-a", "right-b"}, {"x", "L", "NA"}}},
		{"suffix", []string{"-L", "-s", "L,R"}, [][]string{{"k", "a-L", "b-R"}, {"x", "L", "NA"}}},
		{"delete header", []string{"-L", "-U"}, [][]string{{"x", "L", "NA"}}},
		{"delete empty result header", []string{"-U"}, nil},
		{"fuzzy key", []string{"-L", "-F", "-f", "k*"}, [][]string{{"k", "a", "b"}, {"x", "L", "NA"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"join", "--na", "NA"}, tc.args...)
			out, _ := runAccuracyCLI(t, append(args, left, right)...)
			if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("composite null key", func(t *testing.T) {
		left := writeAccuracyInput(t, "left.csv", "a,b,l\n,x,L\n")
		right := writeAccuracyInput(t, "right.csv", "b,a,r\n")
		out, _ := runAccuracyCLI(t, "join", "-L", "-n", "-f", "a,b;b,a", "--na", "NA", left, right)
		want := [][]string{{"a", "b", "l", "r"}, {"", "x", "L", "NA"}}
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

// TestJoinInputsWithoutRecords preserves the existing behavior for inputs that
// contain neither a header nor data, unlike a header-only table.
func TestJoinInputsWithoutRecords(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "k,a\nx,L\n")
	right := writeAccuracyInput(t, "right.csv", "k,b\nx,R\n")
	for _, contents := range []string{"", "\n\n"} {
		input := writeAccuracyInput(t, "empty.csv", contents)
		for _, mode := range []string{"inner", "left", "outer"} {
			t.Run(mode+"/"+contents, func(t *testing.T) {
				args := []string{"join"}
				if mode == "left" {
					args = append(args, "-L")
				} else if mode == "outer" {
					args = append(args, "-O")
				}
				out, _ := runAccuracyCLI(t, append(args, left, input, right)...)
				want := [][]string{{"k", "a", "b"}, {"x", "L", "R"}}
				if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %q, want %q", got, want)
				}
			})
		}
	}
}

// TestJoinOuterReorderedKeys checks synthetic rows against the selection order
// across multiple tables, physical column orders, and a header-only first table.
func TestJoinOuterReorderedKeys(t *testing.T) {
	for _, headerOnly := range []bool{false, true} {
		for _, fields := range []string{"2,1;1,2;2,1", "k2,k1"} {
			for _, threeFiles := range []bool{false, true} {
				contents := "k1,k2,a\n"
				if !headerOnly {
					contents += "A,B,left\n"
				}
				left := writeAccuracyInput(t, "left.csv", contents)
				right := writeAccuracyInput(t, "right.csv", "k2,k1,b\nY,X,right\n")
				third := writeAccuracyInput(t, "third.csv", "k1,k2,c\nX,Y,third\n")
				files := []string{left, right}
				want := [][]string{{"k1", "k2", "a", "b"}}
				if !headerOnly {
					want = append(want, []string{"A", "B", "left", "NA"})
				}
				want = append(want, []string{"X", "Y", "NA", "right"})
				selection := fields
				if threeFiles {
					files = append(files, third)
					want[0] = append(want[0], "c")
					if !headerOnly {
						want[1] = append(want[1], "NA")
					}
					want[len(want)-1] = append(want[len(want)-1], "third")
				} else if fields != "k2,k1" {
					selection = "2,1;1,2"
				}
				args := append([]string{"join", "-O", "--na", "NA", "-f", selection}, files...)
				out, _ := runAccuracyCLI(t, args...)
				if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, want) {
					t.Fatalf("headerOnly=%t fields=%s threeFiles=%t: got %q, want %q", headerOnly, selection, threeFiles, got, want)
				}
			}
		}
	}
}

// TestJoinOuterAddedKeys checks that keys missing from the first table keep
// their original text and the order in which they first appear.
func TestJoinOuterAddedKeys(t *testing.T) {
	phones := writeAccuracyInput(t, "phones.csv", "username,phone\nGri,11111\nrob,12345\n")
	regions := writeAccuracyInput(t, "regions.csv", "name,region\nThompson,there\ngri,somewhere\nShenwei,another\nKen,nowhere\nÉlodie,here\n")
	ages := writeAccuracyInput(t, "ages.csv", "name,age\nKEN,40\nROB,20\nBea,50\nThompson,30\nAda,60\n")
	for _, tc := range []struct {
		args []string
		want [][]string
	}{
		{[]string{"-i"}, [][]string{
			{"username", "phone", "region", "age"},
			{"Gri", "11111", "somewhere", "NA"},
			{"rob", "12345", "NA", "20"},
			{"Thompson", "NA", "there", "30"},
			{"Shenwei", "NA", "another", "NA"},
			{"Ken", "NA", "nowhere", "40"},
			{"Élodie", "NA", "here", "NA"},
			{"Bea", "NA", "NA", "50"},
			{"Ada", "NA", "NA", "60"},
		}},
		{nil, [][]string{
			{"username", "phone", "region", "age"},
			{"Gri", "11111", "NA", "NA"},
			{"rob", "12345", "NA", "NA"},
			{"Thompson", "NA", "there", "30"},
			{"gri", "NA", "somewhere", "NA"},
			{"Shenwei", "NA", "another", "NA"},
			{"Ken", "NA", "nowhere", "NA"},
			{"Élodie", "NA", "here", "NA"},
			{"KEN", "NA", "NA", "40"},
			{"ROB", "NA", "NA", "20"},
			{"Bea", "NA", "NA", "50"},
			{"Ada", "NA", "NA", "60"},
		}},
	} {
		args := append([]string{"join", "-O", "-f", "1", "--na", "NA"}, tc.args...)
		out, _ := runAccuracyCLI(t, append(args, phones, regions, ages)...)
		if got := parseAccuracyCSV(t, out); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("options %q: got %q, want %q", tc.args, got, tc.want)
		}
	}
}

// TestJoinHeaderlessEmptyIntermediate keeps every input column in generated headers.
func TestJoinHeaderlessEmptyIntermediate(t *testing.T) {
	a := writeAccuracyInput(t, "a.csv", "A,1\n")
	b := writeAccuracyInput(t, "b.csv", "B,2\n")
	c := writeAccuracyInput(t, "c.csv", "B,3\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-p"}, "key1,a.csv-c2,b.csv-c2,c.csv-c2\n"},
		{[]string{"-s", "A,B,C"}, "key1,c2-A,c2-B,c2-C\n"},
	} {
		args := append([]string{"join", "-H"}, tc.args...)
		out, _ := runAccuracyCLI(t, append(args, a, b, c)...)
		if out != tc.want {
			t.Fatalf("got %q; want %q", out, tc.want)
		}
	}
}

// TestJoinRepeatedKeyFields rejects selections that cannot represent outer keys.
func TestJoinRepeatedKeyFields(t *testing.T) {
	a := writeAccuracyInput(t, "a.csv", "k,v\na,1\n")
	b := writeAccuracyInput(t, "b.csv", "k1,k2,v\nb,c,2\n")
	for _, mode := range []string{"", "-L", "-O"} {
		args := []string{"join", "-f", "1,1;1,2"}
		if mode != "" {
			args = append(args, mode)
		}
		assertInputError(t, "join key field selected more than once", append(args, a, b)...)
	}
}

func TestJoinMixedHeaders(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "id,x\na,1\n")
	right := writeAccuracyInput(t, "right.csv", "a,2\n")
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{nil, "id,x,c2\na,1,2\n"},
		{[]string{"-O", "-p", "-e"}, "id,left-x,right-c2\na,1,2\n"},
		{[]string{"-L", "-s", "L,R"}, "id,x-L,c2-R\na,1,2\n"},
	} {
		out, _ := runAccuracyCLI(t, append([]string{"join", "-H", "-f", "id;1", left, right}, tc.flags...)...)
		if out != tc.want {
			t.Errorf("%v: got %q, want %q", tc.flags, out, tc.want)
		}
	}
}

func TestJoinHeaderlessLeftEmptyRight(t *testing.T) {
	left := writeAccuracyInput(t, "a.csv", "a,1\n")
	right := writeAccuracyInput(t, "b.csv", "id,v\n")
	for _, tc := range []struct {
		flags  []string
		header string
	}{
		{[]string{"-p"}, "key1,a.csv-c2,b.csv-v"},
		{[]string{"-s", "A,B"}, "key1,c2-A,v-B"},
	} {
		args := append([]string{"join", "-H", "-L", "-f", "1;id"}, tc.flags...)
		out, _ := runAccuracyCLI(t, append(args, left, right)...)
		if out != tc.header+"\na,1,\n" {
			t.Errorf("%v: %q", tc.flags, out)
		}
	}
}

func TestJoinRequiresKeysOnNonemptyInputs(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "id,x\n1,a\n")
	right := writeAccuracyInput(t, "right.csv", "other,y\n2,b\n")
	for _, flags := range [][]string{nil, {"-L"}, {"-O"}} {
		args := append([]string{"join", "-F", "-f", "id*"}, flags...)
		assertInputError(t, "no columns selected", append(args, left, right)...)
		assertInputError(t, "no columns selected", append(args, right, left)...)
	}
}

func TestJoinOnlyDuplicatesIncludesKey(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "key,b\n1,z\n")
	right := writeAccuracyInput(t, "right.csv", "id,key\n1,x\n")
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{[]string{"-p"}, "right.csv-key"},
		{[]string{"-s", "A,B"}, "key-B"},
	} {
		args := append([]string{"join", "-P", left, right}, tc.flags...)
		if got, _ := runAccuracyCLI(t, args...); got != "key,b,"+tc.want+"\n1,z,x\n" {
			t.Fatalf("%v: %q", args, got)
		}
	}
}

func TestJoinReservesOriginalNames(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "id,x\n1,a\n")
	right := writeAccuracyInput(t, "right.csv", "id,x,x-B,right.csv-x,x\n1,b,c,d,e\n")
	for _, tc := range []struct{ flag, want string }{
		{"-p", "id,x,right.csv-x-2,x-B,right.csv-x,right.csv-x-3"},
		{"--suffix=A,B", "id,x,x-B-2,x-B,right.csv-x,x-B-3"},
	} {
		out, _ := runAccuracyCLI(t, "join", "-P", tc.flag, left, right)
		if out != tc.want+"\n1,a,b,c,d,e\n" {
			t.Fatalf("%s: %q", tc.flag, out)
		}
	}
}

func TestJoinQuotedKeySets(t *testing.T) {
	left := writeAccuracyInput(t, "left.tsv", "a,b\tx\tleft\n1\tA\tL\n")
	right := writeAccuracyInput(t, "right.tsv", "c;d\tx\tright\n1\tA\tR\n")
	for _, mode := range [][]string{nil, {"-O"}} {
		out, _ := runAccuracyCLI(t, append([]string{"join", "-t", "-f", `"a,b",x;"c;d",x`, left, right}, mode...)...)
		if out != "a,b\tx\tleft\tright\n1\tA\tL\tR\n" {
			t.Fatal(out)
		}
	}
}

func TestJoinOnlyDuplicatesWithRepeatedKeyNames(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "id,id,id-2,value\nA,B,reserved,3\n")
	right := writeAccuracyInput(t, "right.csv", "a,b,value\nA,B,4\n")
	for _, tc := range []struct{ flag, name string }{
		{"-p", "right.csv-value"},
		{"--suffix=x,y", "value-y"},
	} {
		got, _ := runAccuracyCLI(t, "join", "-f", "2,1;2,1", "-P", tc.flag, left, right)
		want := "id,id-3,id-2,value," + tc.name + "\nA,B,reserved,3,4\n"
		if got != want {
			t.Errorf("%s: got %q, want %q", tc.flag, got, want)
		}
	}
}

func TestJoinOuterStreamingInput(t *testing.T) {
	left := writeAccuracyInput(t, "left.csv", "k,a\nx,L\n")
	input := "k,b\ny,R\nY,S\n,R0\n"
	third := writeAccuracyInput(t, "third.csv", "k,c\nz,T\n,T0\n")
	paths := []string{"-"}
	if runtime.GOOS == "linux" {
		paths = append(paths, "/dev/fd/3")
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCLIAccuracyHelper$", "--",
				"join", "-O", "-i", "-n", "-f", "k", "--na", "NA", left, path, third)
			cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
			if path == "-" {
				cmd.Stdin = strings.NewReader(input)
			} else {
				read, write, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer read.Close()
				_, err = write.WriteString(input)
				closeErr := write.Close()
				if err != nil || closeErr != nil {
					t.Fatalf("write pipe: %v, %v", err, closeErr)
				}
				cmd.ExtraFiles = []*os.File{read}
			}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			want := "k,a,b,c\nx,L,NA,NA\ny,NA,R,NA\ny,NA,S,NA\nz,NA,NA,T\n,NA,R0,NA\n,NA,NA,T0\n"
			if err != nil || string(got) != want {
				t.Fatalf("got %q (%v), want %q; stderr %s", got, err, want, &stderr)
			}
		})
	}
	assertInputError(t, "stdin can only be used once", "join", "-O", left, "-", "-")
}
