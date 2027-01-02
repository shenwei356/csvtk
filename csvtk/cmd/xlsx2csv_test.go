package cmd

import (
	"bytes"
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

func TestXLSX2CSVValidatesBeforeOpeningOutput(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		flag, value, err string
	}{
		{"-i", "99", "99th sheet does not exist"},
		{"-n", "missing", "does not exist"},
	} {
		output := writeAccuracyInput(t, "output.csv", "previous output\n")
		assertInputError(t, test.err, "xlsx2csv", input, test.flag, test.value, "-o", output)
		got, err := os.ReadFile(output)
		if err != nil || string(got) != "previous output\n" {
			t.Fatalf("xlsx2csv %s changed the existing output to %q: %v", test.flag, got, err)
		}
	}
}

// TestXLSX2CSVDateAndNumberFormats checks that date styles are applied without rounding numbers.
func TestXLSX2CSVDateAndNumberFormats(t *testing.T) {
	input := filepath.Join(t.TempDir(), "formats.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Date data"
	if _, err := book.NewSheet(sheet); err != nil {
		t.Fatal(err)
	}
	customDate := "yyyy-mm-dd hh:mm:ss"
	numericLabel := `0.00" months"`
	for _, cell := range []struct {
		name  string
		value interface{}
		style excelize.Style
	}{
		{"A1", 44433.5, excelize.Style{CustomNumFmt: &customDate}},
		{"B1", 0.5, excelize.Style{NumFmt: 21}},
		{"C1", 1.23456789e-28, excelize.Style{NumFmt: 2}},
		{"D1", 0.125, excelize.Style{NumFmt: 9}},
		{"E1", 1.23456, excelize.Style{CustomNumFmt: &numericLabel}},
		{"F1", "0044433", excelize.Style{CustomNumFmt: &customDate}},
		{"A3", 44434.5, excelize.Style{CustomNumFmt: &customDate}},
	} {
		if err := book.SetCellValue(sheet, cell.name, cell.value); err != nil {
			t.Fatal(err)
		}
		style, err := book.NewStyle(&cell.style)
		if err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellStyle(sheet, cell.name, cell.name, style); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	out, _ := runAccuracyCLI(t, "xlsx2csv", "-n", sheet, input)
	const want = "2021-08-25 12:00:00,12:00:00,0.000000000000000000000000000123456789,0.125,1.23456,0044433\n,,,,,\n2021-08-26 12:00:00,,,,,\n"
	if out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	const wantRaw = "44433.5,0.5,0.000000000000000000000000000123456789,0.125,1.23456,0044433\n,,,,,\n44434.5,,,,,\n"
	if out, _ := runAccuracyCLI(t, "xlsx2csv", "-n", sheet, "--raw", input); out != wantRaw {
		t.Fatalf("raw output: got %q, want %q", out, wantRaw)
	}
}

func TestXLSX2CSVOverriddenBuiltInDateFormat(t *testing.T) {
	input := filepath.Join(t.TempDir(), "overridden.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	code := "yyyy/mm/dd"
	if _, err := book.NewStyle(&excelize.Style{CustomNumFmt: &code}); err != nil {
		t.Fatal(err)
	}
	style, err := book.NewStyle(&excelize.Style{NumFmt: 14})
	if err != nil {
		t.Fatal(err)
	}
	book.Styles.NumFmts.NumFmt[0].NumFmtID = 14
	if err := book.SetCellValue("Sheet1", "A1", 45293); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A1", "A1", style); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if out, _ := runAccuracyCLI(t, "xlsx2csv", input); out != "2024/01/02\n" {
		t.Fatalf("got %q, want the workbook's date format", out)
	}
}

func TestXLSX2CSVEffectiveNumberFormats(t *testing.T) {
	input := filepath.Join(t.TempDir(), "overridden.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	const sheet = "Sheet1"
	for _, tc := range []struct {
		cell       string
		value      float64
		builtIn    int
		code       string
		officeCode string
	}{
		{"A1", 123.456789, 14, "0.0", ""},
		{"B1", 45293, 2, "yyyy/mm/dd", ""},
		{"C1", 45293, 0, "0.00", "yyyy-mm-dd"},
		{"D1", 123.456789, 0, "dd-mmm-yyyy", "0.000"},
	} {
		style, err := book.NewStyle(&excelize.Style{CustomNumFmt: &tc.code})
		if err != nil {
			t.Fatal(err)
		}
		formats := book.Styles.NumFmts.NumFmt
		format := formats[len(formats)-1]
		format.FormatCode16 = tc.officeCode
		if tc.builtIn != 0 {
			style, err = book.NewStyle(&excelize.Style{NumFmt: tc.builtIn})
			if err != nil {
				t.Fatal(err)
			}
			format.NumFmtID = tc.builtIn
		}
		if err := book.SetCellValue(sheet, tc.cell, tc.value); err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellStyle(sheet, tc.cell, tc.cell, style); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	const want = "123.456789,2024/01/02,2024-01-02,123.456789\n"
	if out, _ := runAccuracyCLI(t, "xlsx2csv", input); out != want {
		t.Errorf("got %q, want %q", out, want)
	}
	const wantRaw = "123.456789,45293,45293,123.456789\n"
	if out, _ := runAccuracyCLI(t, "xlsx2csv", "--raw", input); out != wantRaw {
		t.Errorf("raw output: got %q, want %q", out, wantRaw)
	}

	// Merged sheets use the cell lookup path for the same effective formats.
	if err := book.MergeCell(sheet, "E1", "F1"); err != nil {
		t.Fatal(err)
	}
	merged := filepath.Join(t.TempDir(), "merged.xlsx")
	if err := book.SaveAs(merged); err != nil {
		t.Fatal(err)
	}
	if out, _ := runAccuracyCLI(t, "xlsx2csv", merged); out != want {
		t.Errorf("merged sheet: got %q, want %q", out, want)
	}
}

// TestXLSX2CSVMixedNumberFormats checks that only the selected date section is applied.
func TestXLSX2CSVMixedNumberFormats(t *testing.T) {
	input := filepath.Join(t.TempDir(), "mixed-formats.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	date1904 := true
	if err := book.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &date1904}); err != nil {
		t.Fatal(err)
	}
	const sheet = "Sheet1"
	for _, column := range []struct {
		name   string
		format string
		values []float64
	}{
		{"A", `[>=100]0.00;yyyy-mm-dd\;`, []float64{123.456789, 92, 100, 99}},
		{"B", `0.00;0.00;hh:mm:ss`, []float64{1.23456789, -1.23456789, 0, 2}},
		{"C", `[>100]0.00;[<0]0.00;yyyy-mm-dd`, []float64{123.456789, -1.23456789, 100, 99}},
		{"D", `[>100]yyyy-mm-dd;[<0]0.00`, []float64{101, -1.23456789, 100, 99.123456}},
	} {
		style, err := book.NewStyle(&excelize.Style{CustomNumFmt: &column.format})
		if err != nil {
			t.Fatal(err)
		}
		for index, value := range column.values {
			cell := column.name + strconv.Itoa(index+1)
			if err := book.SetCellValue(sheet, cell, value); err != nil {
				t.Fatal(err)
			}
			if err := book.SetCellStyle(sheet, cell, cell, style); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	const want = "123.456789,1.23456789,123.456789,1904-04-11\n1904-04-02;,-1.23456789,-1.23456789,-1.23456789\n100,00:00:00,1904-04-10,100\n1904-04-09;,2,1904-04-09,99.123456\n"
	if out, _ := runAccuracyCLI(t, "xlsx2csv", input); out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	const wantRaw = "123.456789,1.23456789,123.456789,101\n92,-1.23456789,-1.23456789,-1.23456789\n100,0,100,100\n99,2,99,99.123456\n"
	if out, _ := runAccuracyCLI(t, "xlsx2csv", "--raw", input); out != wantRaw {
		t.Fatalf("raw output: got %q, want %q", out, wantRaw)
	}
}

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
				if err == nil || !strings.Contains(string(out), nth(len(tc.sheets)+1)+" sheet does not exist") {
					t.Errorf("%s %s %s: got error %v, output %q", command, flag, index, err, out)
				}
			}
		})
	}
}

func TestXLSX2CSVTrailingEmptyCells(t *testing.T) {
	for _, text := range []string{"a,b,c\n1,,\n,,\n", "v\nx\n\"\"\n\"\"\n", "a,,\nx,,\n"} {
		input := writeAccuracyInput(t, "x.csv", text)
		output := filepath.Join(t.TempDir(), "x.xlsx")
		runAccuracyCLI(t, "csv2xlsx", "-o", output, input)
		out, _ := runAccuracyCLI(t, "xlsx2csv", output)
		if out != text {
			t.Errorf("got %q, want %q", out, text)
		}
	}
}

// Older workbooks may leave the reported dimension at A1. Formatting alone
// must not extend the CSV, while an explicit empty string must survive.
func TestXLSX2CSVEmptyCellAndStyle(t *testing.T) {
	for _, explicit := range []bool{true, false} {
		book := excelize.NewFile()
		if err := book.SetCellValue("Sheet1", "A1", "x"); err != nil {
			t.Fatal(err)
		}
		want := "x\n"
		if explicit {
			if err := book.SetCellValue("Sheet1", "B2", ""); err != nil {
				t.Fatal(err)
			}
			want = "x,\n,\n"
		} else {
			style, err := book.NewStyle(&excelize.Style{NumFmt: 1})
			if err != nil {
				t.Fatal(err)
			}
			if err := book.SetCellStyle("Sheet1", "B2", "B2", style); err != nil {
				t.Fatal(err)
			}
		}
		path := filepath.Join(t.TempDir(), "x.xlsx")
		if err := book.SaveAs(path); err != nil {
			t.Fatal(err)
		}
		if err := book.Close(); err != nil {
			t.Fatal(err)
		}
		out, _ := runAccuracyCLI(t, "xlsx2csv", path)
		if out != want {
			t.Errorf("got %q, want %q", out, want)
		}
	}
}

// Keep the archive intact so the worksheet reader must detect the damage.
func TestInvalidWorksheetPreservesOutput(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellStr("Sheet1", "A1", "id"); err != nil {
		t.Fatal(err)
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	const sheetStart = `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:A2"/><sheetData>`
	const sheetEnd = `</sheetData></worksheet>`
	const sharedCell = `<row r="1"><c r="A1" t="s"><v>0</v></c></row>`
	// Each comment is small, but the XML part exceeds Excelize's spill limit.
	padding := strings.Repeat("<!--"+strings.Repeat(" ", 4096)+"-->", 4096)
	for _, tc := range []struct {
		name, worksheet, sst, want string
	}{
		{"truncated", "<worksheet><sheetData><row", "", "unexpected EOF"},
		{"truncated-after-sheetdata", sheetStart + sharedCell + "</sheetData>", "", "unexpected EOF"},
		{"truncated-large-worksheet", sheetStart + sharedCell + padding, "", "unexpected EOF"},
		{"mismatched-worksheet", sheetStart + sharedCell + "</sheetData><extLst></worksheet>", "", "worksheet XML"},
		{"index-too-large", sheetStart + strings.Replace(sharedCell, ">0<", ">99999<", 1) + sheetEnd, "", "shared string index"},
		{"index-negative", sheetStart + strings.Replace(sharedCell, ">0<", ">-1<", 1) + sheetEnd, "", "shared string index"},
		{"index-not-an-integer", sheetStart + strings.Replace(sharedCell, ">0<", ">NaN<", 1) + sheetEnd, "", "shared string index"},
		{"index-overflow", sheetStart + strings.Replace(sharedCell, ">0<", ">999999999999999999999<", 1) + sheetEnd, "", "shared string index"},
		{"missing-sst", sheetStart + sharedCell + sheetEnd, "omit", "shared string table"},
		{"index-beyond-actual-count", sheetStart + strings.Replace(sharedCell, ">0<", ">1<", 1) + sheetEnd,
			`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" uniqueCount="2"><si><t>id</t></si></sst>`, "shared string index"},
		{"index-in-large-sst", sheetStart + strings.Replace(sharedCell, ">0<", ">1<", 1) + sheetEnd,
			`<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><si><t>id</t></si>` + padding + `</sst>`, "shared string index"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			damaged, err := excelize.OpenReader(strings.NewReader(buf.String()))
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(t.TempDir(), "input.xlsx")
			damaged.Pkg.Store("xl/worksheets/sheet1.xml", []byte(tc.worksheet))
			switch tc.sst {
			case "":
			case "omit":
				damaged.Pkg.Delete("xl/sharedStrings.xml")
			default:
				damaged.Pkg.Store("xl/sharedStrings.xml", []byte(tc.sst))
			}
			if err := damaged.SaveAs(input); err != nil {
				t.Fatal(err)
			}
			if err := damaged.Close(); err != nil {
				t.Fatal(err)
			}
			for _, command := range []string{"xlsx2csv", "splitxlsx"} {
				t.Run(command, func(t *testing.T) {
					output := writeAccuracyInput(t, "result.xlsx", "old")
					assertInputError(t, tc.want, command, input, "-o", output)
					if got, err := os.ReadFile(output); err != nil || string(got) != "old" {
						t.Fatalf("output changed: %q, %v", got, err)
					}
				})
			}
		})
	}
}

func TestXLSX2CSVDefaultDateStyle(t *testing.T) {
	for _, layout := range []string{"plain", "merged", "column-style"} {
		t.Run(layout, func(t *testing.T) {
			book := excelize.NewFile()
			defer book.Close()
			const sheet = "Sheet1"
			if err := book.SetCellInt(sheet, "A1", 45658); err != nil {
				t.Fatal(err)
			}
			want, wantRaw := "01-01-25\n", "45658\n"
			switch layout {
			case "merged":
				if err := book.MergeCell(sheet, "B1", "C1"); err != nil {
					t.Fatal(err)
				}
			case "column-style":
				style, err := book.NewStyle(&excelize.Style{NumFmt: 2})
				if err != nil {
					t.Fatal(err)
				}
				if err := book.SetColStyle(sheet, "B", style); err != nil {
					t.Fatal(err)
				}
				if err := book.SetCellInt(sheet, "B1", 45658); err != nil {
					t.Fatal(err)
				}
				want, wantRaw = "01-01-25,45658\n", "45658,45658\n"
			}
			format := 14
			book.Styles.CellXfs.Xf[0].NumFmtID = &format
			input := filepath.Join(t.TempDir(), "input.xlsx")
			if err := book.SaveAs(input); err != nil {
				t.Fatal(err)
			}
			out, _ := runAccuracyCLI(t, "xlsx2csv", input)
			if out != want {
				t.Errorf("formatted output: %q", out)
			}
			out, _ = runAccuracyCLI(t, "xlsx2csv", "--raw", input)
			if out != wantRaw {
				t.Errorf("raw output: %q", out)
			}
		})
	}
}

func TestXLSXISODateFormatting(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	code := "yyyy-mm-dd"
	style, err := book.NewStyle(&excelize.Style{CustomNumFmt: &code})
	if err != nil {
		t.Fatal(err)
	}
	// The same day is stored once as an ISO date and once as a serial.
	data := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<dimension ref="A1:B3"/><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>group</t></is></c><c r="B1" t="inlineStr"><is><t>date</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>A</t></is></c><c r="B2" t="d" s="STYLE"><v>2025-01-01T12:30:00</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>B</t></is></c><c r="B3" t="n" s="STYLE"><v>45658.8125</v></c></row>
</sheetData></worksheet>`
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	fixture.Pkg.Store("xl/worksheets/sheet1.xml", []byte(strings.ReplaceAll(data, "STYLE", strconv.Itoa(style))))
	input, output := filepath.Join(t.TempDir(), "input.xlsx"), filepath.Join(t.TempDir(), "split.xlsx")
	if err := fixture.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if got, _ := runAccuracyCLI(t, "xlsx2csv", input); got != "group,date\nA,2025-01-01\nB,2025-01-01\n" {
		t.Errorf("formatted output: %q", got)
	}
	if got, _ := runAccuracyCLI(t, "xlsx2csv", "--raw", input); got != "group,date\nA,2025-01-01T12:30:00\nB,45658.8125\n" {
		t.Errorf("raw output: %q", got)
	}
	runAccuracyCLI(t, "splitxlsx", "-f", "date", "-o", output, input)
	if got, _ := runAccuracyCLI(t, "xlsx2csv", "-a", output); got != "index\tsheet\n1\tSheet1\n2\t2025-01-01\n" {
		t.Errorf("formatted grouping: %q", got)
	}
	runAccuracyCLI(t, "splitxlsx", "--raw", "-f", "date", "-o", output, input)
	if got, _ := runAccuracyCLI(t, "xlsx2csv", "-a", output); got != "index\tsheet\n1\tSheet1\n2\t2025-01-01T12_30_00\n3\t45658.8125\n" {
		t.Errorf("raw grouping: %q", got)
	}
}
