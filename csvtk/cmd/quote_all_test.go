package cmd

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"strings"
	"testing"
)

func TestQuoteAllSort(t *testing.T) {
	inputText := "\"A A\",\"B\",\"C\",\"D\"\n\"1\",\"  2\",\"3  \",\"4\"\n"
	input := writeAccuracyInput(t, "quoted.csv", inputText)
	out, _ := runAccuracyCLI(t, "sort", "--quote-all", input)
	if out != inputText {
		t.Fatalf("quote-all output: got %q, want %q", out, inputText)
	}
	out, _ = runAccuracyCLI(t, "sort", input)
	if out == inputText || !reflect.DeepEqual(parseAccuracyCSV(t, out), parseAccuracyCSV(t, inputText)) {
		t.Fatalf("default output changed: %q", out)
	}
}

func TestQuoteAllAcrossCSVCommands(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"head", []string{"head", "--quote-all", "-n", "1", input}, "\"a\",\"b\"\n\"1\",\"2\"\n"},
		{"concat", []string{"concat", "--quote-all", input, input}, "\"a\",\"b\"\n\"1\",\"2\"\n\"1\",\"2\"\n"},
		{"paste", []string{"paste", "--quote-all", input, input}, "\"a\",\"b\",\"a\",\"b\"\n\"1\",\"2\",\"1\",\"2\"\n"},
		{"custom delimiter", []string{"-D", ";", "head", "--quote-all", "-n", "1", input}, "\"a\";\"b\"\n\"1\";\"2\"\n"},
		{"tab output", []string{"-T", "head", "--quote-all", "-n", "1", input}, "\"a\"\t\"b\"\n\"1\"\t\"2\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := runAccuracyCLI(t, tc.args...)
			if out != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}
}

func TestCSVOutputWriterQuotedFields(t *testing.T) {
	row := []string{"", "a;b", "say \"hi\"", "line\nbreak", "a\rb", " leading", "trailing "}
	var out bytes.Buffer
	w := newCSVOutputWriter(&out, Config{OutDelimiter: ';', QuoteAll: true})
	if err := w.Write(row); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if err := w.Error(); err != nil {
		t.Fatal(err)
	}
	want := "\"\";\"a;b\";\"say \"\"hi\"\"\";\"line\nbreak\";\"a\rb\";\" leading\";\"trailing \"\n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	r := csv.NewReader(strings.NewReader(out.String()))
	r.Comma = ';'
	got, err := r.Read()
	if err != nil || !reflect.DeepEqual(got, row) {
		t.Fatalf("round trip: got %q, error %v", got, err)
	}

	out.Reset()
	w = newCSVOutputWriter(&out, Config{OutDelimiter: ',', QuoteAll: true})
	w.UseCRLF = true
	if err := w.Write([]string{"a\nb", "c"}); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if out.String() != "\"a\r\nb\",\"c\"\r\n" {
		t.Fatalf("CRLF output: %q", out.String())
	}
}

func TestSingleEmptyFieldRoundTrip(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,\n2,x\n3,\n")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"csv", []string{"cut", "-f", "b", input}, "b\n\"\"\nx\n\"\"\n"},
		{"tab output", []string{"cut", "-T", "-f", "b", input}, "b\n\"\"\nx\n\"\"\n"},
		{"immediate output", []string{"cut", "--immediate-output", "-f", "b", input}, "b\n\"\"\nx\n\"\"\n"},
		{"two fields", []string{"cut", "-f", "b,b", input}, "b,b\n,\nx,x\n,\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, _ := runAccuracyCLI(t, tc.args...)
			if out != tc.want {
				t.Fatalf("got %q, want %q", out, tc.want)
			}
		})
	}

	out, _ := runAccuracyCLI(t, "cut", "-f", "b", input)
	next := writeAccuracyInput(t, "next.csv", out)
	if out, _ = runAccuracyCLI(t, "nrow", next); strings.TrimSpace(out) != "3" {
		t.Fatalf("rows after a second command: got %q, want 3", out)
	}

	// Records larger than the buffer keep their order around empty ones.
	var buf bytes.Buffer
	w := newCSVOutputWriter(&buf, Config{OutDelimiter: ','})
	long := strings.Repeat("x", 10000)
	if err := w.WriteAll([][]string{{""}, {long}, {""}, {"y"}}); err != nil {
		t.Fatal(err)
	}
	if want := "\"\"\n" + long + "\n\"\"\ny\n"; buf.String() != want {
		t.Fatalf("got %d bytes, want %d", buf.Len(), len(want))
	}
}

func TestCSVCommentRoundTrip(t *testing.T) {
	for _, marker := range []string{"#", "界"} {
		input := writeAccuracyInput(t, "x.csv", "id,x,y\n1,"+marker+"data,z\n2,other,z\n")
		out, _ := runAccuracyCLI(t, "cut", "-C", marker, "-f", "2-", input)
		saved := writeAccuracyInput(t, "saved.csv", out)
		count, _ := runAccuracyCLI(t, "nrow", "-C", marker, saved)
		if count != "2\n" {
			t.Errorf("%q: %q", out, count)
		}
	}
}

func TestCSVLiteralBOMRoundTrip(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,\uFEFFname\n1,\uFEFFalice\n")
	out, _ := runAccuracyCLI(t, "cut", "-f", "2", input)
	reread := writeAccuracyInput(t, "out.csv", out)
	got, _ := runAccuracyCLI(t, "cut", "-f", "1", reread)
	want := [][]string{{"\uFEFFname"}, {"\uFEFFalice"}}
	if records := parseAccuracyCSV(t, got); !reflect.DeepEqual(records, want) {
		t.Fatalf("round trip: got %q, want %q", records, want)
	}
}
