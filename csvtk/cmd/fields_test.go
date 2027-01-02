package cmd

import (
	"reflect"
	"testing"
)

// TestFieldSelection checks range ordering and complements against physical columns.
func TestFieldSelection(t *testing.T) {
	header := []string{"id", "key1", "key2", "value"}
	for _, tc := range []struct {
		spec  string
		fuzzy bool
		want  []int
	}{
		{"1,3-", false, []int{1, 3, 4}}, {"3-,1-2", false, []int{3, 4, 1, 2}},
		{"-2-", false, []int{1}}, {"-1,-3", false, []int{2, 4}}, {"-9", false, []int{1, 2, 3, 4}},
		{"key2,id", false, []int{3, 1}}, {"key*", true, []int{2, 3}}, {"-key*", true, []int{1, 4}},
		{"-id,-value", false, []int{2, 3}}, {"key*,key2", true, []int{2, 3, 3}},
	} {
		got := newFieldSelection(tc.spec).resolve(header, tc.fuzzy)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q: got %v; want %v", tc.spec, got, tc.want)
		}
	}
}

// TestFuzzyFieldLiteralMetacharacters: only "*" is a wildcard in a fuzzy
// field, other regexp metacharacters in a column name stay literal.
func TestFuzzyFieldLiteralMetacharacters(t *testing.T) {
	header := []string{"a.b1", "axb1", "value[1", "valuex1"}
	for _, tc := range []struct {
		spec string
		want []int
	}{
		{"a.b*", []int{1}}, {"value[*", []int{3}}, {"a*b1", []int{1, 2}},
	} {
		got := newFieldSelection(tc.spec).resolve(header, true)
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q: got %v; want %v", tc.spec, got, tc.want)
		}
	}
}

func TestRangesBoundedByInput(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "a,b,c\n1,2,3\n")
	assertInputError(t, "out of range", "cut", "-f", "1-1000000000", input)
	assertInputError(t, "out of range", "summary", "-f", "1-1000000000:sum", input)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"cut", "-m", "-f", "2-1000000000,1"}, "b,c,a\n2,3,1\n"},
		{[]string{"cut", "-b", "-f", "2-5,1"}, "b,c,,,a\n2,3,,,1\n"},
		{[]string{"cut", "-f", "-1000000000--2"}, "a\n1\n"},
		{[]string{"summary", "-f", "2-2:sum,1-2:count"}, "b:sum,a:count,b:count\n2.00,1,1\n"},
	} {
		if got, _ := runAccuracyCLI(t, append(tc.args, input)...); got != tc.want {
			t.Errorf("%v: %q", tc.args, got)
		}
	}
}

func TestCompactMissingRange(t *testing.T) {
	selection := newFieldSelection("1-1000000000")
	fields, extra := expandFieldRanges(selection.numbers, selection.rangeEnds, 2, true, true)
	if !reflect.DeepEqual(fields, []int{1, 2, 3}) || extra[2] != 999999997 {
		t.Fatalf("unexpected padding: %d fields, %v", len(fields), extra)
	}
}

// Literal comma names must not silently select the two separate columns.
func TestQuotedFieldLists(t *testing.T) {
	input := writeAccuracyInput(t, "quoted.csv", "\"a,b\",a,b\n20,2,3\n10,4,5\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"cut", "-f", `"a,b",b`}, "\"a,b\",b\n20,3\n10,5\n"},
		{[]string{"summary", "-f", `"a,b:sum"`}, "\"a,b:sum\"\n30.00\n"},
		{[]string{"sort", "-k", `"a,b:n"`}, "\"a,b\",a,b\n10,4,5\n20,2,3\n"},
		{[]string{"long2matrix", "-f", `"a,b",a,b`}, ",2,4,10,20\n2,,,,\n4,,,,\n10,,5,,\n20,3,,,\n"},
	} {
		if out, _ := runAccuracyCLI(t, append(tc.args, input)...); out != tc.want {
			t.Errorf("%v: %q", tc.args, out)
		}
	}
	grouped := writeAccuracyInput(t, "groups.csv", "\"a,b\",a,b,v\nx,a,b,A\nx,c,d,B\n")
	out, _ := runAccuracyCLI(t, "replace", "-f", "v", "-g", `"a,b"`, "-p", ".+", "-r", "{gnr}", grouped)
	if out != "\"a,b\",a,b,v\nx,a,b,1\nx,c,d,2\n" {
		t.Fatal(out)
	}
}

// TestQuotedSelectors exercises the CSV reader and independent selectors on TSV.
func TestQuotedSelectors(t *testing.T) {
	in := writeAccuracyInput(t, "input.tsv", "a,b\tc,d\tv\nx\t1\tA\nx\t2\tB\n")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"uniq", "-f", `"a,b"`}, "a,b\tc,d\tv\nx\t1\tA\n"},
		{[]string{"grep", "-f", `"c,d"`, "-p", "2"}, "a,b\tc,d\tv\nx\t2\tB\n"},
		{[]string{"filter", "-f", `"c,d">1`}, "a,b\tc,d\tv\nx\t2\tB\n"},
		{[]string{"fold", "-f", `"a,b"`, "-v", `"c,d",v`, "-s", ";"}, "a,b\tc,d\tv\nx\t1;2\tA;B\n"},
		{[]string{"summary", "-g", `"a,b"`, "-f", `"c,d:sum"`}, "a,b\tc,d:sum\nx\t3.00\n"},
		{[]string{"replace", "-f", `"c,d"`, "-g", `"a,b"`, "-p", ".+", "-r", "n{gnr}"}, "a,b\tc,d\tv\nx\tn1\tA\nx\tn2\tB\n"},
		{[]string{"rename", "-f", `"a,b",v`, "-n", `"x,y",z`}, "x,y\tc,d\tz\nx\t1\tA\nx\t2\tB\n"},
		{[]string{"mutate", "-f", `"a,b"`, "--after", `"a,b"`, "-n", "copy"}, "a,b\tcopy\tc,d\tv\nx\tx\t1\tA\nx\tx\t2\tB\n"},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			out, _ := runAccuracyCLI(t, append(tc.args, "-t", in)...)
			if out != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}
}

func TestFieldListQuoting(t *testing.T) {
	input := writeAccuracyInput(t, "names.tsv", "\"a\"\"b,c\"\tv\n1\t2\n")
	for _, tc := range []struct{ spec, pattern string }{
		{`"a""b,c"`, "1"},
		{`"a*,c"`, "1"},
		{`"-a*,c"`, "2"},
	} {
		out, _ := runAccuracyCLI(t, "grep", "-t", "-U", "-F", "-f", tc.spec, "-p", tc.pattern, input)
		if out != "1\t2\n" {
			t.Errorf("%s: %q", tc.spec, out)
		}
	}
	assertInputError(t, "invalid field list", "grep", "-t", "-f", `"a,b`, "-p", "1", input)
}

func TestFieldListRecords(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "a,b,\"a\nb\"\n1,2,3\n")
	for _, tc := range []struct{ command, flag, value string }{
		{"cut","-f","a\nb"},
		{"summary","-f","a:sum\r\nb:sum"},
		{"sort","-k","a:n\nb:n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			assertInputError(t,"expected one CSV record",tc.command,tc.flag,tc.value,input)
		})
	}
	if got,_ := runAccuracyCLI(t,"cut","-f","\"a\nb\"","-f","b,a",input); got!="\"a\nb\",b,a\n3,2,1\n" {
		t.Fatalf("quoted and repeated fields: %q",got)
	}
}
