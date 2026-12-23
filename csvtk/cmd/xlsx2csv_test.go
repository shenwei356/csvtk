package cmd

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/shenwei356/xopen"
	"github.com/xuri/excelize/v2"
)

// TestXLSX2CSVListOutput sends sheet listings to the requested plain or compressed output.
func TestXLSX2CSVListOutput(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.xlsx")
	book := excelize.NewFile()
	if _, err := book.NewSheet("Second"); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	want := "index\tsheet\n1\tSheet1\n2\tSecond\n"
	out, _ := runAccuracyCLI(t, "xlsx2csv", "-a", input)
	if out != want {
		t.Fatalf("stdout: %q", out)
	}
	for _, suffix := range []string{".tsv", ".tsv.gz"} {
		output := filepath.Join(t.TempDir(), "sheets"+suffix)
		if err := os.WriteFile(output, []byte("old contents"), 0600); err != nil {
			t.Fatal(err)
		}
		out, _ = runAccuracyCLI(t, "xlsx2csv", "-a", "--immediate-output", "-o", output, input)
		if out != "" {
			t.Fatalf("unexpected stdout: %q", out)
		}
		r, err := xopen.Ropen(output)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("%s: %q", suffix, data)
		}
	}
	if runtime.GOOS == "linux" {
		assertOutputWriteError(t, []string{"xlsx2csv", "-a", "-o", "/dev/full", input}, false, "")
	}
}

// TestXLSXSheetIndexIsPosition checks that sheets are numbered by their order in
// the workbook, which differs from their IDs after a sheet is deleted or moved.
func TestXLSXSheetIndexIsPosition(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(*excelize.File) error
		sheets []string
	}{
		{"unchanged", func(*excelize.File) error { return nil }, []string{"Sheet1", "Second", "Third"}},
		{"first deleted", func(f *excelize.File) error { return f.DeleteSheet("Sheet1") }, []string{"Second", "Third"}},
		{"last moved first", func(f *excelize.File) error { return f.MoveSheet("Third", "Sheet1") }, []string{"Third", "Sheet1", "Second"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "input.xlsx")
			book := excelize.NewFile()
			for _, sheet := range []string{"Sheet1", "Second", "Third"} {
				if _, err := book.NewSheet(sheet); err != nil {
					t.Fatal(err)
				}
				// The only value of each sheet is its own name.
				if err := book.SetCellValue(sheet, "A1", "in "+sheet); err != nil {
					t.Fatal(err)
				}
			}
			if err := tc.edit(book); err != nil {
				t.Fatal(err)
			}
			if err := book.SaveAs(input); err != nil {
				t.Fatal(err)
			}
			if err := book.Close(); err != nil {
				t.Fatal(err)
			}

			listing := "index\tsheet\n"
			for i, sheet := range tc.sheets {
				listing += strconv.Itoa(i+1) + "\t" + sheet + "\n"
			}
			for _, command := range []string{"xlsx2csv", "splitxlsx"} {
				if out, _ := runAccuracyCLI(t, command, "-a", input); out != listing {
					t.Errorf("%s -a: got %q, want %q", command, out, listing)
				}
			}

			if out, _ := runAccuracyCLI(t, "xlsx2csv", input); out != "in "+tc.sheets[0]+"\n" {
				t.Errorf("xlsx2csv without -i: got %q", out)
			}
			for i, sheet := range tc.sheets {
				index := strconv.Itoa(i + 1)
				if out, _ := runAccuracyCLI(t, "xlsx2csv", "-i", index, input); out != "in "+sheet+"\n" {
					t.Errorf("xlsx2csv -i %s: got %q", index, out)
				}

				// The new sheet is named after the only value of the split one.
				output := filepath.Join(dir, "split"+index+".xlsx")
				runAccuracyCLI(t, "splitxlsx", "-H", "-N", index, "-o", output, input)
				result, err := excelize.OpenFile(output)
				if err != nil {
					t.Fatal(err)
				}
				names := result.GetSheetList()
				if err := result.Close(); err != nil {
					t.Fatal(err)
				}
				if len(names) != len(tc.sheets)+1 || names[len(names)-1] != "in "+sheet {
					t.Errorf("splitxlsx -N %s: got sheets %q", index, names)
				}
			}

			index := strconv.Itoa(len(tc.sheets) + 1)
			for command, flag := range map[string]string{"xlsx2csv": "-i", "splitxlsx": "-N"} {
				cmd := exec.Command(os.Args[0], "-test.run=^TestCLIAccuracyHelper$", "--",
					command, flag, index, "-o", filepath.Join(dir, "none.xlsx"), input)
				cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
				out, err := cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), index+"th sheet does not exist") {
					t.Errorf("%s %s %s: got error %v, output %q", command, flag, index, err, out)
				}
			}
		})
	}
}
