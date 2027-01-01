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
