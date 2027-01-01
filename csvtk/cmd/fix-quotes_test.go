package cmd

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestRepairCSVLineScratch checks unchanged spans between repairs and scratch reuse.
func TestRepairCSVLineScratch(t *testing.T) {
	var scratch []byte
	for _, tc := range []struct {
		line, repair string
		fields       int
	}{
		{`pre,a"b,"c,d",e"f,tail,`, `pre,"a""b","c,d","e""f",tail,`, 6},
		{`"a,b",,"c""d"`, "", 3},
		{`x,,y,`, "", 4},
	} {
		var fields int
		scratch, fields = repairCSVLine(scratch, []byte(tc.line), []byte{','})
		if string(scratch) != tc.repair || fields != tc.fields {
			t.Fatalf("%q: got repair %q and %d fields", tc.line, scratch, fields)
		}
	}
}

func BenchmarkFixQuotesSmallInput(b *testing.B) {
	dir := b.TempDir()
	input := filepath.Join(dir, "input.csv")
	output := filepath.Join(dir, "output.csv")
	if err := os.WriteFile(input, []byte("a,b\nx,a \"b\" c\n"), 0600); err != nil {
		b.Fatalf("write input: %v", err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{name: "default_1G", args: []string{"fix-quotes", "-o", output, input}},
		{name: "explicit_256M", args: []string{"fix-quotes", "-b", "256M", "-o", output, input}},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := fixquotesCmd.Flags().Set("buffer-size", "1G"); err != nil {
					b.Fatalf("reset buffer-size: %v", err)
				}
				RootCmd.SetArgs(tc.args)
				if err := RootCmd.Execute(); err != nil {
					b.Fatalf("fix-quotes failed: %v", err)
				}
			}
		})
	}
}

// TestFixQuotesPreservesValidCSV exercises escaped quotes, quoted delimiters and empty fields.
func TestFixQuotesPreservesValidCSV(t *testing.T) {
	cells := []string{"", "a", "\"", "a\"", "\"a", "a,b", "a\"b", "a[\"b", "a|b"}
	for _, d := range []rune{',', '\t', '[', '|', '*', '\\', '(', '.'} {
		var input bytes.Buffer
		w := csv.NewWriter(&input)
		w.Comma = d
		for _, a := range cells {
			for _, b := range cells {
				if err := w.Write([]string{a, b}); err != nil {
					t.Fatal(err)
				}
			}
		}
		w.Flush()
		path := writeAccuracyInput(t, "input.csv", input.String())
		out, _ := runAccuracyCLI(t, "fix-quotes", "-d", string(d), "-b", "1M", path)
		if out != input.String() {
			t.Fatalf("delimiter %q changed valid CSV", d)
		}
	}
}

// TestFixQuotesMixedFields preserves valid quoting beside malformed quoted fields.
func TestFixQuotesMixedFields(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "# comment\n\nid,value,bad\n1,\"a\"\"b\",bare\"quote\n2,\"a,b\",\"abc\" xyz\n3,\"\"\"\",tail\"\n")
	out, _ := runAccuracyCLI(t, "fix-quotes", "-b", "1M", input)
	r := csv.NewReader(strings.NewReader(out))
	r.Comment = '#'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"id", "value", "bad"}, {"1", "a\"b", "bare\"quote"}, {"2", "a,b", "\"abc\" xyz"}, {"3", "\"", "tail\""}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %q; want %q", rows, want)
	}
	fixed := writeAccuracyInput(t, "fixed.csv", out)
	twice, _ := runAccuracyCLI(t, "fix-quotes", "-b", "1M", fixed)
	if twice != out {
		t.Fatal("repair is not idempotent")
	}
	// Keep the documented malformed TSV examples parseable with unchanged values.
	out, _ = runAccuracyCLI(t, "fix-quotes", "-t", "-b", "1M", "../../testdata/malformed.tsv")
	r = csv.NewReader(strings.NewReader(out))
	r.Comma = '\t'
	rows, err = r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 || rows[2][1] != "quotes\trequired" || rows[3][1] != "fake\" record" || rows[4][1] != "\"Cellvibrio\" Winogradsky" {
		t.Fatalf("documented examples: %q", rows)
	}
}

// TestFixQuotesDeleteHeader still checks field counts against a suppressed header.
func TestFixQuotesDeleteHeader(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "# comment\n\na,b\nx,y\n")
	out, _ := runAccuracyCLI(t, "fix-quotes", "-U", input)
	if out != "# comment\n\nx,y\n" {
		t.Fatalf("got %q", out)
	}
	out, _ = runAccuracyCLI(t, "fix-quotes", "-H", "-U", input)
	if out != "# comment\n\na,b\nx,y\n" {
		t.Fatalf("got %q", out)
	}
	invalid := writeAccuracyInput(t, "invalid.csv", "a,b\nx,y,z\n")
	assertInputError(t, "unequal number of fields", "fix-quotes", "-U", invalid)
}

// TestFixQuotesMultibyteFlags checks that quoting and field counts use the full delimiter.
func TestFixQuotesMultibyteFlags(t *testing.T) {
	for _, delimiter := range []string{"§", "界", "💠"} {
		t.Run(delimiter, func(t *testing.T) {
			input := writeAccuracyInput(t, "input.csv", "※ comment\n"+
				strings.Join([]string{"id", "value", "bad", "last"}, delimiter)+"\n"+
				strings.Join([]string{"1", `"a` + delimiter + `b""c"`, `bare"quote`, ""}, delimiter)+"\n"+
				strings.Join([]string{"2", "plain", "field", ""}, delimiter)+"\n")
			out, _ := runAccuracyCLI(t, "fix-quotes", "-d", delimiter, "-C", "※", "-U", input)
			want := "※ comment\n" +
				strings.Join([]string{"1", `"a` + delimiter + `b""c"`, `"bare""quote"`, ""}, delimiter) + "\n" +
				strings.Join([]string{"2", "plain", "field", ""}, delimiter) + "\n"
			if out != want {
				t.Fatalf("got %q, want %q", out, want)
			}
		})
	}
}

// TestFixQuotesInvalidDelimiters rejects invalid delimiters and comment markers before opening output.
func TestFixQuotesInvalidDelimiters(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nx,y\n")
	for _, tc := range []struct {
		flag  string
		value string
		want  string
	}{
		{"--delimiter", "", "csv: invalid field or comment delimiter"},
		{"--delimiter", `"`, "csv: invalid field or comment delimiter"},
		{"--delimiter", "\r", "csv: invalid field or comment delimiter"},
		{"--delimiter", "\n", "csv: invalid field or comment delimiter"},
		{"--delimiter", "\uFFFD", "csv: invalid field or comment delimiter"},
		{"--delimiter", string([]byte{0xff}), "value of flag --delimiter should be valid UTF-8"},
		{"--comment-char", `"`, "csv: invalid field or comment delimiter"},
		{"--comment-char", "\r", "csv: invalid field or comment delimiter"},
		{"--comment-char", "\n", "csv: invalid field or comment delimiter"},
		{"--comment-char", "\uFFFD", "csv: invalid field or comment delimiter"},
		{"--comment-char", string([]byte{0xff}), "value of flag --comment-char should be valid UTF-8"},
	} {
		output := writeAccuracyInput(t, "output.csv", "sentinel")
		assertInputError(t, tc.want, "fix-quotes", tc.flag, tc.value, "-o", output, input)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "sentinel" {
			t.Fatalf("%s=%q changed output: %q, %v", tc.flag, tc.value, got, err)
		}
	}
	out, _ := runAccuracyCLI(t, "fix-quotes", "-C", "", input)
	if out != "a,b\nx,y\n" {
		t.Fatalf("empty comment marker: got %q", out)
	}
}

// TestFixQuotesBufferSize validates buffer options before truncating output.
func TestFixQuotesBufferSize(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\nx,y\n")
	for _, size := range []string{"0", "-1", "NaN", "Inf", "9223372036854775808G"} {
		output := writeAccuracyInput(t, "output.csv", "sentinel")
		assertInputError(t, "buffer size", "fix-quotes", "-b", size, "-o", output, input)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "sentinel" {
			t.Fatalf("output changed: %q, %v", got, err)
		}
	}
}

func TestFixQuotesEmptyFile(t *testing.T) {
	empty := writeAccuracyInput(t, "empty.csv", "")
	out := writeAccuracyInput(t, "output.csv", "old")
	runAccuracyCLI(t, "fix-quotes", empty, "-o", out)
	if b, err := os.ReadFile(out); err != nil || len(b) > 0 {
		t.Fatalf("%q, %v", b, err)
	}
}
