package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestWatchImageAliases rejects image aliases before truncating either destination.
func TestWatchImageAliases(t *testing.T) {
	const contents = "v\n1\n2\n"
	for _, alias := range []string{"same", "symlink", "hardlink", "list", "later"} {
		t.Run(alias, func(t *testing.T) {
			input := writeAccuracyInput(t, "input.csv", contents)
			image := input
			args := []string{"watch", "-f", "v", "--quiet", input}
			if alias == "symlink" || alias == "hardlink" {
				image = filepath.Join(t.TempDir(), "image.png")
				link := os.Symlink
				if alias == "hardlink" {
					link = os.Link
				}
				if err := link(input, image); err != nil {
					t.Fatal(err)
				}
			} else if alias == "list" {
				image = writeAccuracyInput(t, "list.txt", input+"\n")
				args = []string{"watch", "-f", "v", "--quiet", "-X", image}
			} else if alias == "later" {
				first := writeAccuracyInput(t, "first.csv", contents)
				args = []string{"watch", "-f", "v", "--quiet", first, input}

			}
			before, err := os.ReadFile(image)
			if err != nil {
				t.Fatal(err)
			}
			output := writeAccuracyInput(t, "output.csv", "sentinel")
			assertInputError(t, "same file", append(args, "-O", image, "-o", output)...)
			after, err := os.ReadFile(image)
			if err != nil || string(after) != string(before) {
				t.Fatalf("protected image target changed: %q, %v", after, err)
			}
			after, err = os.ReadFile(output)
			if err != nil || string(after) != "sentinel" {
				t.Fatalf("output opened too early: %q, %v", after, err)
			}
		})
	}
}

// TestWatchOutputAliases covers existing hard links and new targets through directory links.
func TestWatchOutputAliases(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "v\n1\n2\n")
	for _, alias := range []string{"same new", "same existing", "hardlink", "dangling", "parent"} {
		t.Run(alias, func(t *testing.T) {
			dir := t.TempDir()
			output := filepath.Join(dir, "output.png")
			image := output
			if alias == "same existing" || alias == "hardlink" {
				if err := os.WriteFile(output, []byte("sentinel"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			switch alias {
			case "hardlink":
				image = filepath.Join(dir, "alias.png")
				if err := os.Link(output, image); err != nil {
					t.Fatal(err)
				}
			case "dangling":
				image = filepath.Join(dir, "alias.png")
				if err := os.Symlink(output, image); err != nil {
					t.Fatal(err)
				}
			case "parent":
				link := filepath.Join(dir, "alias")
				if err := os.Symlink(dir, link); err != nil {
					t.Fatal(err)
				}
				output = filepath.Join(dir, "new", "output.png")
				image = filepath.Join(link, "new", "output.png")
			}
			assertInputError(t, "same file", "watch", "--quiet", "-f", "v", "-o", output, "-O", image, input)
			data, err := os.ReadFile(output)
			if alias == "same existing" || alias == "hardlink" {
				if err != nil || string(data) != "sentinel" {
					t.Fatalf("output changed: %q, %v", data, err)
				}
			} else if !os.IsNotExist(err) {
				t.Fatalf("output created: %v", err)
			}
		})
	}
}

// TestWatchEmptyHistogram handles inputs without finite data and rejects zero frequency early.
func TestWatchEmptyHistogram(t *testing.T) {
	for _, contents := range []string{"", "v\n", "v\nNA\nNaN\nInf\n1__2\n0x1p\n"} {
		input := writeAccuracyInput(t, "input.csv", contents)
		image := filepath.Join(t.TempDir(), "image.png")
		runAccuracyCLI(t, "watch", "--quiet", "-f", "v", "-O", image, input)
		if _, err := os.Stat(image); !os.IsNotExist(err) {
			t.Fatalf("empty image created: %v", err)
		}
	}
	input := writeAccuracyInput(t, "input.csv", "v\n1\n2\n")
	for _, freq := range []string{"0", "-2"} {
		output := writeAccuracyInput(t, "output.csv", "sentinel")
		assertInputError(t, "--print-freq", "watch", "-f", "v", "-p", freq, "-o", output, input)
		data, _ := os.ReadFile(output)
		if string(data) != "sentinel" {
			t.Fatal("invalid frequency truncated output")
		}
	}
	image := filepath.Join(t.TempDir(), "image.png")
	runAccuracyCLI(t, "watch", "--quiet", "-f", "v", "-O", image, input)
	data, err := os.ReadFile(image)
	if err != nil || len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("valid histogram not written: %v", err)
	}
}

// TestWatchPassthrough retains non-numeric records and honors header suppression.
func TestWatchPassthrough(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "value\n1\ntext\nNaN\nInf\n-2\n")
	for _, logScale := range []bool{false, true} {
		args := []string{"watch", "-f", "1", "--pass", "-Q", "-U"}
		if logScale {
			args = append(args, "--log")
		}
		out, _ := runAccuracyCLI(t, append(args, input)...)
		if out != "1\ntext\nNaN\nInf\n-2\n" {
			t.Fatalf("lost passthrough data: %q", out)
		}
	}
}

// TestWatchRequiresSelectedField rejects an empty complement instead of dropping the input.
func TestWatchRequiresSelectedField(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "v\n1\n")
	assertInputError(t, "expected 1 selected field", "watch", "-f", "-1", "--pass", "-Q", input)
}

func TestWatchPassDelimiter(t *testing.T) {
	input := writeAccuracyInput(t, "in.tsv", "n\tid\n1\tx\n")
	out, _ := runAccuracyCLI(t, "watch", "-Q", "--pass", "-f", "1", "-t", "-D", ";", input)
	if out != "n;id\n1;x\n" {
		t.Fatal(out)
	}
}

func TestWatchDumpImageAtBoundary(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "v\n1\n2\n")
	image := filepath.Join(t.TempDir(), "new", "image.svg")
	runAccuracyCLI(t, "watch", "-f", "v", "-y", "-p", "2", "-W", "0", "-O", image, input)
	if info, err := os.Stat(image); err != nil || info.Size() == 0 {
		t.Fatalf("missing histogram: %v", err)
	}
}

func TestWatchNewImageBehindSymlinkParent(t *testing.T) {
	base := t.TempDir()
	child := filepath.Join(base, "real", "child")
	if err := os.MkdirAll(child, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(child, link); err != nil {
		t.Skip(err)
	}
	input := writeAccuracyInput(t, "data.csv", "v\n1\n2\n")
	image := filepath.Join(base, "real", "new.svg")
	assertInputError(t, "same file", "watch", "-x", "-Q", "-f", "v", "-O", image, "-o", link+"/../new.svg", input)
	if _, err := os.Stat(image); !os.IsNotExist(err) {
		t.Fatal("image created before validation")
	}
}

func TestWatchDecimalBins(t *testing.T) {
	const want = "Bin\tBinStart\tBinEnd\tCount\n0\t0.0100\t0.0150\t1\n1\t0.0150\t0.0200\t1\n"
	input := writeAccuracyInput(t, "small.csv", "x\n0.01\n0.02\n0.02\n0.01\n")
	_, dump := runAccuracyCLI(t, "watch", "-f", "1", "-B", "2", "-p", "2", "-R", "-W", "0", "-y", input)
	if dump != want+want {
		t.Fatal(dump)
	}
}

func TestWatchSkippedRows(t *testing.T) {
	input := writeAccuracyInput(t, "bad.csv", "x\n1\n2,3\n")
	_, err := runAccuracyCLI(t, "watch", "-y", "-f", "1", "-I", input)
	if !strings.Contains(err, "1 illegal rows ignored") {
		t.Fatal(err)
	}
}

// Exercise both reuse and rebuilding of a previously reported histogram.
func TestWatchRebin(t *testing.T) {
	h := newWatchHistogram("v", 2)
	for _, tc := range []struct {
		data []float64
		want []float64
	}{
		{[]float64{0.01, 0.01}, []float64{2}},
		{[]float64{0.03, 0.02}, []float64{3, 1}},
		{[]float64{0.03, 0.029}, []float64{3, 3}},
		{[]float64{0.05}, []float64{6, 1}},
	} {
		for _, v := range tc.data {
			h.add(v)
		}
		if err := h.prepare(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(h.Counts, tc.want) {
			t.Errorf("after %v: %v, want %v", tc.data, h.Counts, tc.want)
		}
	}
}

func TestWatchNarrowBins(t *testing.T) {
	input := writeAccuracyInput(t, "tiny.csv", "x\n0\n0.000002\n")
	_, dump := runAccuracyCLI(t, "watch", "-y", "-B", "2", "-f", "1", input)
	if !strings.Contains(dump, "0\t0\t1e-06\t1\n1\t1e-06\t2e-06\t1\n") {
		t.Fatal(dump)
	}
}

func TestWatchIntegerBoundaries(t *testing.T) {
	h := newWatchHistogram("v", 10)
	for i := 1; i <= 11; i++ {
		h.add(float64(i))
	}
	if err := h.prepare(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.Counts, []float64{2, 1, 1, 1, 1, 1, 1, 1, 1, 1}) {
		t.Fatalf("boundaries %v, counts %v", h.BinEnd, h.Counts)
	}
}

func TestWatchCollapsedBoundaries(t *testing.T) {
	// The endpoints are two float64 steps apart, so three bins cannot fit.
	h := newWatchHistogram("v", 3)
	h.add(1e16)
	h.add(1e16 + 4)
	if err := h.prepare(); err == nil {
		t.Fatalf("accepted collapsed bins: %v", h.BinEnd)
	}
}

func TestWatchKeepsLastImageOnInputError(t *testing.T) {
	input := writeAccuracyInput(t, "bad.csv", "v\n1\n2\n3,4\n")
	dir := t.TempDir()
	image := filepath.Join(dir, "report.png")
	table := filepath.Join(dir, "pass.csv")
	assertInputError(t, "wrong number of fields", "watch", "--quiet", "-f", "1", "-p", "2", "-W", "0", "-O", image, "-x", "-o", table, input)
	if b, err := os.ReadFile(image); err != nil || !strings.HasPrefix(string(b), "\x89PNG") {
		t.Fatalf("missing successful image: %v", err)
	}
	if _, err := os.Stat(table); !os.IsNotExist(err) {
		t.Fatalf("unexpected pass output: %v", err)
	}
}
