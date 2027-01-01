package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSpace2TabWhitespace preserves field bytes and separates only on ASCII spaces and tabs.
func TestSpace2TabWhitespace(t *testing.T) {
	input := writeAccuracyInput(t, "input.txt", "# comment\n\u2003\n \t a\u00a0b  \t c\vf  \r\r\n\xff  z")
	out, _ := runAccuracyCLI(t, "space2tab", input)
	if want := "a\u00a0b\tc\vf\n\xff\tz\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

func BenchmarkSpace2TabSmallInput(b *testing.B) {
	dir := b.TempDir()
	input := filepath.Join(dir, "input.txt")
	output := filepath.Join(dir, "output.tsv")
	if err := os.WriteFile(input, []byte("a   b\n1   2\n"), 0600); err != nil {
		b.Fatalf("write input: %v", err)
	}

	cases := []struct {
		name string
		args []string
	}{
		{name: "default_1G", args: []string{"space2tab", "-o", output, input}},
		{name: "explicit_256M", args: []string{"space2tab", "-b", "256M", "-o", output, input}},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := space2tabCmd.Flags().Set("buffer-size", "1G"); err != nil {
					b.Fatalf("reset buffer-size: %v", err)
				}
				RootCmd.SetArgs(tc.args)
				if err := RootCmd.Execute(); err != nil {
					b.Fatalf("space2tab failed: %v", err)
				}
			}
		})
	}
}

// TestSpace2TabDeleteHeader skips the first non-comment record of every input.
func TestSpace2TabDeleteHeader(t *testing.T) {
	input := writeAccuracyInput(t, "input.txt", "# comment\n\na b\nx y\n")
	other := writeAccuracyInput(t, "other.txt", "a b\nz w\n")
	out, _ := runAccuracyCLI(t, "space2tab", "-U", input, other)
	if out != "x\ty\nz\tw\n" {
		t.Fatalf("got %q", out)
	}
	out, _ = runAccuracyCLI(t, "space2tab", "-H", "-U", input)
	if out != "a\tb\nx\ty\n" {
		t.Fatalf("got %q", out)
	}
}

// TestSpace2TabMultibyteComment checks that only the complete comment marker matches.
func TestSpace2TabMultibyteComment(t *testing.T) {
	input := writeAccuracyInput(t, "input.txt", "※ comment\na b\n‼ data\nx y\n")
	out, _ := runAccuracyCLI(t, "space2tab", "-C", "※", "-U", input)
	if want := "‼\tdata\nx\ty\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
}

// TestSpace2TabInvalidCommentMarker rejects invalid comment markers before opening output.
func TestSpace2TabInvalidCommentMarker(t *testing.T) {
	input := writeAccuracyInput(t, "input.txt", "a b\nx y\n")
	for _, tc := range []struct {
		value string
		want  string
	}{
		{`"`, "csv: invalid field or comment delimiter"},
		{"\r", "csv: invalid field or comment delimiter"},
		{"\n", "csv: invalid field or comment delimiter"},
		{"\uFFFD", "csv: invalid field or comment delimiter"},
		{string([]byte{0xff}), "value of flag --comment-char should be valid UTF-8"},
	} {
		output := writeAccuracyInput(t, "output.tsv", "sentinel")
		assertInputError(t, tc.want, "space2tab", "-C", tc.value, "-o", output, input)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "sentinel" {
			t.Fatalf("comment=%q changed output: %q, %v", tc.value, got, err)
		}
	}
	out, _ := runAccuracyCLI(t, "space2tab", "-C", "", input)
	if out != "a\tb\nx\ty\n" {
		t.Fatalf("empty comment marker: got %q", out)
	}
}

// TestSpace2TabBufferSize rejects invalid buffers before creating output.
func TestSpace2TabBufferSize(t *testing.T) {
	input := writeAccuracyInput(t, "input.txt", "a b\nx y\n")
	for _, size := range []string{"0", "-1", "NaN", "Inf", "9223372036854775808G"} {
		output := writeAccuracyInput(t, "output.tsv", "sentinel")
		assertInputError(t, "buffer size", "space2tab", "-b", size, "-o", output, input)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "sentinel" {
			t.Fatalf("output changed: %q, %v", got, err)
		}
	}
}

func TestSpace2TabEmptyFile(t *testing.T) {
	empty := writeAccuracyInput(t, "empty.txt", "")
	input := writeAccuracyInput(t, "data.txt", "a b\n")
	if out, _ := runAccuracyCLI(t, "space2tab", empty, input); out != "a\tb\n" {
		t.Fatal(out)
	}
}
