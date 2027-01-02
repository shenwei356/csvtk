package cmd

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/shenwei356/xopen"
)

// TestOutputWriteErrors checks failures in the buffers below the CSV writer,
// including errors first reported when a compressed output is finalized.
func TestOutputWriteErrors(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("/dev/full is a Linux device")
	}
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	// Immediate write failures must terminate even while the producer keeps
	// stdin open; deferring the error check until EOF can hang a pipeline.
	t.Run("immediate error before EOF", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCLIAccuracyHelper$", "--", "cut", "-f", "1", "--immediate-output", "-o", "/dev/full")
		cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		defer stdin.Close()
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_, writeErr := io.WriteString(stdin, "alpha,beta\n1,2\n")
		err = cmd.Wait()
		if writeErr != nil || err == nil || ctx.Err() != nil || !strings.Contains(stderr.String(), "no space left on device") {
			t.Fatalf("expected immediate output error: write=%v, wait=%v, timeout=%v; %s", writeErr, err, ctx.Err(), stderr.String())
		}
	})
	cases := []struct {
		name string
		args []string
	}{
		{"csv", []string{"cut", "-f", "1", input}},
		{"quoted csv", []string{"cut", "--quote-all", "-f", "1", input}},
		{"grep", []string{"grep", "-p", "1", input}},
		{"uniq", []string{"uniq", input}},
		{"uniq quoted", []string{"uniq", "--quote-all", input}},
		{"json", []string{"csv2json", input}},
		{"markdown", []string{"csv2md", input}},
		{"rst", []string{"csv2rst", input}},
		{"html", []string{"csv2html", input}},
		{"pretty", []string{"pretty", input}},
		{"row count", []string{"nrow", input}},
		{"column count", []string{"ncol", input}},
		{"dimensions", []string{"dim", input}},
		{"headers", []string{"headers", input}},
		{"space conversion", []string{"space2tab", "-b", "1M", input}},
		{"quote repair", []string{"fix-quotes", "-b", "1M", input}},
		{"quote removal", []string{"del-quotes", input}},
		{"cat", []string{"cat", input}},
		{"cat lines", []string{"cat", "-L", "-s", "2", input}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append(tc.args, "-o", "/dev/full")
			assertOutputWriteError(t, args, false, "")
			assertOutputWriteError(t, append([]string{"--immediate-output"}, args...), false, "")
		})
	}
	t.Run("stdout", func(t *testing.T) {
		assertOutputWriteError(t, []string{"cut", "-f", "1", input}, true, "")
	})
	for _, suffix := range []string{".gz", ".xz", ".zst", ".bz2", ".lz4"} {
		t.Run(suffix, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "output.csv"+suffix)
			if err := os.Symlink("/dev/full", output); err != nil {
				t.Fatal(err)
			}
			assertOutputWriteError(t, []string{"cut", "-f", "1", input, "-o", output}, false, "")
			assertOutputWriteError(t, []string{"cut", "--immediate-output", "-f", "1", input, "-o", output}, false, "")
		})
	}
	t.Run("split groups", func(t *testing.T) {
		dir := t.TempDir()
		// Use the default output directory so split retains the failing target.
		if err := os.Symlink("/dev/full", filepath.Join(dir, "broken-1.csv")); err != nil {
			t.Fatal(err)
		}
		assertOutputWriteError(t, []string{"split", "-f", "a", "-p", "broken-", input}, false, dir)
	})
}

// assertOutputWriteError runs a command in a subprocess because checkError exits
// the process, and requires a write error rather than an argument or input error.
func assertOutputWriteError(t *testing.T, args []string, fullStdout bool, dir string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIAccuracyHelper$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if fullStdout {
		out, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer out.Close()
		cmd.Stdout = out
	}
	if err := cmd.Run(); err == nil {
		t.Fatalf("csvtk %v succeeded despite a failed output write", args)
	} else if _, ok := err.(*exec.ExitError); !ok {
		t.Fatalf("could not run csvtk: %v", err)
	}
	if !strings.Contains(stderr.String(), "no space left on device") {
		t.Fatalf("csvtk %v did not report the write error: %s", args, stderr.String())
	}
}

// TestOutputCompressionRoundTrip checks that finalizing successful outputs still
// writes complete files in every supported compression format.
func TestOutputCompressionRoundTrip(t *testing.T) {
	const inputText = "a,b\n1,2\n3,4\n"
	input := writeAccuracyInput(t, "input.csv", inputText)
	for _, suffix := range []string{"", ".gz", ".xz", ".zst", ".bz2", ".lz4"} {
		t.Run("csv"+suffix, func(t *testing.T) {
			for _, args := range [][]string{
				{"cut", "-f", "1-"},
				{"cut", "--immediate-output", "-f", "1-"},
				{"grep", "--immediate-output", "-r", "-p", "."},
				{"uniq", "--immediate-output"},
			} {
				output := filepath.Join(t.TempDir(), "output.csv"+suffix)
				runAccuracyCLI(t, append(args, input, "-o", output)...)
				reader, err := xopen.Ropen(output)
				if err != nil {
					t.Fatal(err)
				}
				got, err := io.ReadAll(reader)
				closeErr := reader.Close()
				if err != nil || closeErr != nil {
					t.Fatalf("read output: %v; close output: %v", err, closeErr)
				}
				if string(got) != inputText {
					t.Fatalf("output: got %q, want %q", got, inputText)
				}
			}
		})
	}
}

// A rejected selector must not truncate a previous result.
func TestOutputBeforeValidation(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "id,x\na,3\n")
	for _, args := range [][]string{
		{"csv2json", "-k", "missing"}, {"long2matrix", "-f", "id,x,missing"},
		{"filter", "-f", "missing>0"}, {"filter2", "-f", "$missing>0"},
		{"grep", "-f", "missing", "-p", "a"}, {"freq", "-f", "missing"},
		{"sort", "-k", "missing"}, {"uniq", "-f", "missing"},
		{"summary", "-f", "missing:sum"}, {"round", "-f", "missing"},
		{"replace", "-f", "missing", "-p", "a", "-r", "b"},
		{"mutate2", "-n", "new", "-e", "$missing+1"}, {"mutate2", "-n", "new"},
	} {
		t.Run(args[0], func(t *testing.T) {
			out := writeAccuracyInput(t, "out.csv", "previous")
			want := "missing"
			if len(args) == 3 && args[0] == "mutate2" {
				want = "--expression"
			}
			assertInputError(t, want, append(args, "-o", out, input)...)
			if got, err := os.ReadFile(out); err != nil || string(got) != "previous" {
				t.Fatalf("previous output changed: %q, %v", got, err)
			}
		})
	}
}

func TestSchemaErrorsPreserveOutput(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		input, want string
	}{
		{[]string{"add-header", "-n", "a"}, "1,2\n", "do not match"},
		{[]string{"concat", "--original-file"}, "original_file,a\nx,1\n", "already has"},
		{[]string{"pretty", "-r", "3"}, "a,b\n1,2\n", "alignment field"},
		{[]string{"pretty", "-m", "missing"}, "a,b\n1,2\n", "alignment field"},
		{[]string{"pretty", "-S", "bad"}, "a,b\n1,2\n", "style"},
		{[]string{"csv2md", "-a", "l,l,l"}, "a,b\n1,2\n", "alignment"},
		{[]string{"csv2html", "-W", "1,2,3"}, "a,b\n1,2\n", "widths"},
		{[]string{"matrix2long"}, ",a,b\na,1,2\nc,3,4\n", "invalid matrix"},
	} {
		input := writeAccuracyInput(t, "in.csv", tc.input)
		out := writeAccuracyInput(t, "out.csv", "old")
		assertInputError(t, tc.want, append(tc.args, "--immediate-output", "-o", out, input)...)
		if b, err := os.ReadFile(out); err != nil || string(b) != "old" {
			t.Errorf("%s changed output: %q, %v", tc.args, b, err)
		}
	}
}

// Fail after flushing at least one record, not during schema validation.
func TestLateReadErrorPreservesOutput(t *testing.T) {
	input := writeAccuracyInput(t, "bad.csv", "a,b\n1,2\n3\n")
	for _, args := range [][]string{{"cut", "-f", "1"}, {"head"}, {"uniq"}, {"csv2json"}, {"csv2html"}} {
		t.Run(args[0], func(t *testing.T) {
			out := writeAccuracyInput(t, "old.csv.gz", "previous")
			assertInputError(t, "wrong number of fields", append(args, "--immediate-output", "-o", out, input)...)
			got, err := os.ReadFile(out)
			if err != nil || string(got) != "previous" {
				t.Fatalf("previous output changed: %q, %v", got, err)
			}
			if files, err := os.ReadDir(filepath.Dir(out)); err != nil || len(files) != 1 {
				t.Fatalf("unexpected files: %v, %v", files, err)
			}
		})
	}
}

func TestReplaceCompressedOutputThroughLink(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "a,b\n1,2\n")
	target := writeAccuracyInput(t, "target", "previous")
	link := filepath.Join(filepath.Dir(target), "output.csv.gz")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	runAccuracyCLI(t, "cut", "-f", "2", "-o", link, input)
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("lost symlink: %v, %v", info, err)
	}
	if b, err := os.ReadFile(target); err != nil || !bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
		t.Fatalf("expected gzip: %x, %v", b, err)
	}
	if out, _ := runAccuracyCLI(t, "cut", "-f", "1", target); out != "b\n2\n" {
		t.Fatal(out)
	}
}

func TestReplacementIdentity(t *testing.T) {
	for _, changeTemp := range []bool{false, true} {
		path := writeAccuracyInput(t, "out.csv", "original")
		tmp, err := stageOutput(path)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Dir(tmp) != filepath.Dir(path) {
			t.Fatalf("unexpected temporary path %q", tmp)
		}
		changed := path
		if changeTemp {
			changed = tmp
		}
		if err := os.Rename(changed, changed+".old"); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(changed, []byte("new"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := finishOutput(path, true); err == nil {
			t.Fatal("accepted a different file")
		}
		if got, err := os.ReadFile(changed); err != nil || string(got) != "new" {
			t.Fatalf("unrelated file changed: %q, %v", got, err)
		}
	}
}
