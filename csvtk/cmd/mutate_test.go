package cmd

import "testing"

// TestMutateRemovedColumnPosition checks insertion boundaries after removing a source column.
func TestMutateRemovedColumnPosition(t *testing.T) {
	for _, tc := range []struct{ input, source, option, anchor, want string }{
		{"a,b\nx,y\n", "a", "--after", "b", "b,new\ny,x\n"},
		{"a,b,c\nx,y,z\n", "a", "--before", "b", "new,b,c\nx,y,z\n"},
		{"a,b,c\nx,y,z\n", "a", "--after", "b", "b,new,c\ny,x,z\n"},
		{"a,b,c\nx,y,z\n", "b", "--before", "a", "new,a,c\ny,x,z\n"},
		{"a,b,c\nx,y,z\n", "b", "--after", "c", "a,c,new\nx,z,y\n"},
		{"a,b,c\nx,y,z\n", "b", "--before", "b", "a,new,c\nx,y,z\n"},
		{"a,b,c\nx,y,z\n", "b", "--after", "b", "a,new,c\nx,y,z\n"},
		{"a\nx\n", "a", "--after", "a", "new\nx\n"},
	} {
		input := writeAccuracyInput(t, "input.csv", tc.input)
		for _, deleteHeader := range []bool{false, true} {
			args := []string{"mutate", "-f", tc.source, "-R", tc.option, tc.anchor, "-n", "new"}
			want := tc.want
			if deleteHeader {
				args = append(args, "-U")
				for i, c := range want {
					if c == '\n' {
						want = want[i+1:]
						break
					}
				}
			}
			out, _ := runAccuracyCLI(t, append(args, input)...)
			if out != want {
				t.Fatalf("%v got %q; want %q", args, out, want)
			}
		}
	}
}

// TestMutateCaptureGroups checks compiled regex semantics, including empty captures.
func TestMutateCaptureGroups(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a\nfoo\nbar\n")
	for _, p := range []string{"(?:foo)", `\(foo\)`} {
		assertInputError(t, "capturing group", "mutate", "-p", p, "-n", "new", input)
	}
	for _, tc := range []struct{ pattern, want string }{
		{"()", "a,new\nfoo,\nbar,\n"},
		{"(f)", "a,new\nfoo,f\nbar,bar\n"},
		{"(?P<letter>.)", "a,new\nfoo,f\nbar,b\n"},
	} {
		out, _ := runAccuracyCLI(t, "mutate", "-p", tc.pattern, "-n", "new", input)
		if out != tc.want {
			t.Fatalf("%s got %q", tc.pattern, out)
		}
	}
}

// TestMutateRequiresSelectedField rejects an empty source selection.
func TestMutateRequiresSelectedField(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "v\nx\n")
	for _, args := range [][]string{{"-f", "-1"}, {"-H", "-f", "-1"}} {
		args = append([]string{"mutate", "-p", "(.)", "-n", "new"}, args...)
		assertInputError(t, "expected 1 selected field", append(args, input)...)
	}
}

// TestMutateExpressionPosition checks that --after and --before accept any column of the file,
// not only the ones used in the expression.
func TestMutateExpressionPosition(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,len,name\n1,10,x\n2,20,y\n")
	for _, command := range []string{"mutate2", "mutate3"} {
		for _, tc := range []struct{ expression, option, anchor, want string }{
			{"$len * 2", "--after", "id", "id,new,len,name\n1,20,10,x\n2,40,20,y\n"},
			{"$len * 2", "--after", "name", "id,len,name,new\n1,10,x,20\n2,20,y,40\n"},
			{"$len * 2", "--before", "id", "new,id,len,name\n20,1,10,x\n40,2,20,y\n"},
			{"$len * 2", "--before", "name", "id,len,new,name\n1,10,20,x\n2,20,40,y\n"},
			{"$2 * 2", "--after", "id", "id,new,len,name\n1,20,10,x\n2,40,20,y\n"},
		} {
			t.Run(command+"/"+tc.expression+" "+tc.option+" "+tc.anchor, func(t *testing.T) {
				out, _ := runAccuracyCLI(t, command, "-n", "new", "-w", "0", "-e", tc.expression, tc.option, tc.anchor, input)
				if out != tc.want {
					t.Fatalf("got %q; want %q", out, tc.want)
				}
			})
		}
		for _, option := range []string{"--after", "--before"} {
			assertInputError(t, `column "missing" not existed in file`,
				command, "-n", "new", "-e", "$len * 2", option, "missing", input)
		}
	}
}

// TestMutateExpressionPositionDuplicateAnchor checks the insertion order when an anchor repeats.
func TestMutateExpressionPositionDuplicateAnchor(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,len,id\n1,10,9\n")
	for _, command := range []string{"mutate2", "mutate3"} {
		for _, tc := range []struct{ option, expression, want string }{
			{"--after", "$1 * 2", "id,len,id,new\n1,10,9,2\n"},
			{"--before", "$3 * 2", "new,id,len,id\n18,1,10,9\n"},
		} {
			t.Run(command+"/"+tc.option, func(t *testing.T) {
				out, _ := runAccuracyCLI(t, command, "-n", "new", "-w", "0", "-e", tc.expression, tc.option, "id", input)
				if out != tc.want {
					t.Fatalf("got %q; want %q", out, tc.want)
				}
			})
		}
	}
}

func TestMutateNamedFieldRequiresName(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "id,x\na,3\n")
	for _, args := range [][]string{{"mutate", "-f", "x"}, {"mutate2", "-e", "$x+1"}, {"mutate3", "-e", "$x+1"}} {
		assertInputError(t, "--name", append(args, "-H", input)...)
		out, _ := runAccuracyCLI(t, append(args, "-H", "-U", input)...)
		if len(out) == 0 || out[0] != 'a' {
			t.Errorf("%v: %q", args, out)
		}
	}
}
