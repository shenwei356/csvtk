package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestSplitXLSXRawGrouping(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	for cell, value := range map[string]float64{"A1": 7, "A2": 1.11, "A3": 1.12} {
		if err := book.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	headerFormat, dataFormat := `"group "0`, "0.0"
	headerStyle, err := book.NewStyle(&excelize.Style{CustomNumFmt: &headerFormat})
	if err != nil {
		t.Fatal(err)
	}
	dataStyle, err := book.NewStyle(&excelize.Style{CustomNumFmt: &dataFormat})
	if err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A1", "A1", headerStyle); err != nil {
		t.Fatal(err)
	}
	if err := book.SetCellStyle("Sheet1", "A2", "A3", dataStyle); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		flags  []string
		sheets []string
		values [][][]string
	}{
		{"displayed", nil, []string{"Sheet1", "1.1"}, [][][]string{{{"7"}, {"1.11"}, {"1.12"}}}},
		{"raw", []string{"--raw"}, []string{"Sheet1", "1.11", "1.12"}, [][][]string{{{"7"}, {"1.11"}}, {{"7"}, {"1.12"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(dir, tc.name+".xlsx")
			args := []string{"splitxlsx", "-f", "group 7", "-o", output, input}
			runAccuracyCLI(t, append(args, tc.flags...)...)
			result, err := excelize.OpenFile(output)
			if err != nil {
				t.Fatal(err)
			}
			defer result.Close()
			if got := result.GetSheetList(); !reflect.DeepEqual(got, tc.sheets) {
				t.Fatalf("sheets: got %q, want %q", got, tc.sheets)
			}
			for i, sheet := range tc.sheets[1:] {
				got, err := result.GetRows(sheet, excelize.Options{RawCellValue: true})
				if err != nil || !reflect.DeepEqual(got, tc.values[i]) {
					t.Fatalf("sheet %q: got %q, want %q: %v", sheet, got, tc.values[i], err)
				}
				if display, err := result.GetCellValue(sheet, "A2"); err != nil || display != "1.1" {
					t.Fatalf("sheet %q lost the number format: %q, %v", sheet, display, err)
				}
			}
		})
	}
}

// TestSplitXLSXDefaultOutputAlias keeps the source workbook intact when the default output is a hard link.
func TestSplitXLSXDefaultOutputAlias(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.xlsx")
	book := excelize.NewFile()
	for i, value := range []string{"group", "a", "b"} {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(input, filepath.Join(dir, "input.split.xlsx")); err != nil {
		t.Fatal(err)
	}
	assertInputError(t, "same file", "splitxlsx", "-f", "1", input)
	got, err := os.ReadFile(input)
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("source workbook changed: %v", err)
	}
}

// TestSplitXLSXMissingCells checks actual output sheets for trailing empty key
// cells, entirely blank rows, and key buffers reused after nonempty values.
func TestSplitXLSXMissingCells(t *testing.T) {
	byGroup := map[string][]int{"A": {0, 1, 6}, "B": {3}, "NA": {2, 4, 5, 7}}
	byBatch := map[string][]int{"x": {0, 6}, "y": {3}, "z": {5}, "NA": {1, 2, 4, 7}}
	byPair := map[string][]int{"A-x": {0, 6}, "A-": {1}, "B-y": {3}, "-": {2, 4, 7}, "-z": {5}}
	shortFirst := [][]interface{}{{"r3"}, {"r1", "A", "x"}, nil, {"r2", "A"}, {"r4", "B", "y"}, {"r5", "", "z"}, {"r6", "A", "x"}, {"r7"}}
	emptyFirst := append([][]interface{}(nil), shortFirst...)
	emptyFirst[0] = nil
	sparseFirstGroups := map[string][]int{"x": {1, 6}, "y": {4}, "z": {5}, "NA": {0, 2, 3, 7}}
	cases := []struct {
		name, fields    string
		noHeader, fuzzy bool
		data            [][]interface{}
		groups          map[string][]int
	}{
		{"column name", "group", false, false, nil, byGroup},
		{"column number", "2", false, false, nil, byGroup},
		{"last column", "3", false, false, nil, byBatch},
		{"multiple names", "group,batch", false, false, nil, byPair},
		{"column range", "2-3", false, false, nil, byPair},
		{"open range", "2-", false, false, nil, byPair},
		{"fuzzy single column", "g*", false, true, nil, byGroup},
		{"fuzzy last column", "b*", false, true, nil, byBatch},
		{"excluded column", "-1", false, false, nil, byPair},
		{"fuzzy names", "g*,b*", false, true, nil, byPair},
		{"no header", "2", true, false, nil, byGroup},
		{"short first row", "3", true, false, shortFirst, sparseFirstGroups},
		{"empty first row", "3", true, false, emptyFirst, sparseFirstGroups},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := [][]interface{}{{"r1", "A", "x"}, {"r2", "A"}, {"r3"}, {"r4", "B", "y"}, nil, {"r5", "", "z"}, {"r6", "A", "x"}, {"r7"}}
			if tc.data != nil {
				data = tc.data
			}
			offset := 0
			rows := data
			if !tc.noHeader {
				offset = 1
				rows = append([][]interface{}{{"id", "group", "batch"}}, data...)
			}
			dir := t.TempDir()
			input, output := filepath.Join(dir, "input.xlsx"), filepath.Join(dir, "output.xlsx")
			book := excelize.NewFile()
			for i, row := range rows {
				cell, err := excelize.CoordinatesToCellName(1, i+1)
				if err != nil {
					t.Fatal(err)
				}
				if err := book.SetSheetRow("Sheet1", cell, &row); err != nil {
					t.Fatal(err)
				}
				if row == nil {
					if err := book.SetRowHeight("Sheet1", i+1, 24); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := book.SaveAs(input); err != nil {
				t.Fatal(err)
			}
			original, err := book.GetRows("Sheet1")
			if err != nil {
				t.Fatal(err)
			}
			if err := book.Close(); err != nil {
				t.Fatal(err)
			}
			// Ensure the fixture actually exposes Excelize's omitted trailing cells.
			for i, row := range data {
				if len(original[i+offset]) != len(row) {
					t.Fatalf("fixture row %d was not trimmed as expected: %q", i, original[i+offset])
				}
			}
			args := []string{"splitxlsx", "-f", tc.fields, "-o", output}
			if tc.noHeader {
				args = append(args, "-H")
			}
			if tc.fuzzy {
				args = append(args, "-F")
			}
			runAccuracyCLI(t, append(args, input)...)
			result, err := excelize.OpenFile(output)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := result.Close(); err != nil {
					t.Error(err)
				}
			}()
			wantSheets := []string{"Sheet1"}
			for sheet, indices := range tc.groups {
				wantSheets = append(wantSheets, sheet)
				var want [][]string
				if offset > 0 {
					want = append(want, original[0])
				}
				for i, index := range indices {
					want = append(want, original[index+offset])
					if data[index] == nil {
						height, err := result.GetRowHeight(sheet, i+offset+1)
						if err != nil || height != 24 {
							t.Fatalf("blank row lost its height in sheet %q: %g, %v", sheet, height, err)
						}
					}
				}
				got, err := result.GetRows(sheet)
				if err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("sheet %q: got %q, want %q: %v", sheet, got, want, err)
				}
			}
			names := result.GetSheetList()
			sort.Strings(names)
			sort.Strings(wantSheets)
			if !reflect.DeepEqual(names, wantSheets) {
				t.Fatalf("got sheets %q, want %q", names, wantSheets)
			}
			if got, err := result.GetRows("Sheet1"); err != nil || !reflect.DeepEqual(got, original) {
				t.Fatalf("source sheet changed: %q, %v", got, err)
			}
		})
	}
}

// TestSplitXLSXMissingCellsFieldRange retains validation for columns beyond all
// data, even when the first row is shorter than the worksheet's actual width.
func TestSplitXLSXMissingCellsFieldRange(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "input.xlsx"), filepath.Join(dir, "output.xlsx")
	book := excelize.NewFile()
	for cell, value := range map[string]string{"A1": "short", "A2": "wide", "C2": "value"} {
		if err := book.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	args := []string{"splitxlsx", "-H", "-f", "4", "-o", output, input}
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestCLIAccuracyHelper$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatal("out-of-range field did not fail")
	} else if _, ok := err.(*exec.ExitError); !ok {
		t.Fatalf("could not run csvtk: %v", err)
	}
	if !strings.Contains(stderr.String(), "field (4) out of range (3)") {
		t.Fatalf("missing worksheet-width diagnostic: %s", stderr.String())
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unexpected output after field validation failed: %v", err)
	}
}

// TestSplitXLSXHeaderAndListing checks output routing and generated sheet headers.
func TestSplitXLSXHeaderAndListing(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.xlsx")
	book := excelize.NewFile()
	for i, row := range [][]interface{}{{"group", "value"}, {"A", "1"}, {"A", "2"}} {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := book.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	if err := book.Close(); err != nil {
		t.Fatal(err)
	}
	listing := filepath.Join(dir, "sheets.tsv")
	out, _ := runAccuracyCLI(t, "splitxlsx", "-a", "-o", listing, input)
	data, err := os.ReadFile(listing)
	if out != "" || err != nil || string(data) != "index\tsheet\n1\tSheet1\n" {
		t.Fatalf("listing stdout %q, file %q, error %v", out, data, err)
	}
	output := filepath.Join(dir, "output.xlsx")
	runAccuracyCLI(t, "splitxlsx", "-U", "-f", "group", "-o", output, input)
	result, err := excelize.OpenFile(output)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := result.Close(); err != nil {
			t.Error(err)
		}
	}()
	rows, err := result.GetRows("A")
	want := [][]string{{"A", "1"}, {"A", "2"}}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows %q, want %q: %v", rows, want, err)
	}
	rows, err = result.GetRows("Sheet1")
	if err != nil || len(rows) != 3 || rows[0][0] != "group" {
		t.Fatalf("source sheet changed: %q, %v", rows, err)
	}
}

func TestSplitXLSXTrailingEmptyRecords(t *testing.T) {
	input := writeAccuracyInput(t, "input.csv", "id,x,\na,1,\nb,2,\n,,\n,,\n")
	book := filepath.Join(t.TempDir(), "input.xlsx")
	runAccuracyCLI(t, "csv2xlsx", "-o", book, input)
	for _, flags := range [][]string{nil, {"--raw", "-U"}} {
		output := filepath.Join(t.TempDir(), "split.xlsx")
		runAccuracyCLI(t, append([]string{"splitxlsx", "-f", "1", "-o", output, book}, flags...)...)
		for sheet, want := range map[string]string{"a": "a,1,\n", "b": "b,2,\n", "NA": ",,\n,,\n"} {
			if len(flags) == 0 {
				want = "id,x,\n" + want
			}
			out, _ := runAccuracyCLI(t, "xlsx2csv", "-n", sheet, output)
			if out != want {
				t.Errorf("%s %v: got %q, want %q", sheet, flags, out, want)
			}
		}
	}
}

// Check the workbook itself: the CSV projection cannot distinguish text IDs,
// numeric cells, frozen panes or formulas.
func TestSplitXLSXCellTypes(t *testing.T) {
	for _, formula := range []bool{false, true} {
		input := writeAccuracyInput(t, "input.csv", "group,id,n\na,001,2\nb,002,3\na,003,4\n")
		book := filepath.Join(t.TempDir(), "source.xlsx")
		runAccuracyCLI(t, "csv2xlsx", input, "-o", book)
		f, err := excelize.OpenFile(book)
		if err != nil {
			t.Fatal(err)
		}
		if err = f.SetCellInt("Sheet1", "C4", 4); err != nil {
			t.Fatal(err)
		}
		if formula {
			if err = f.SetCellFormula("Sheet1", "C2", "2+3"); err != nil {
				t.Fatal(err)
			}
		}
		if err = f.Save(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		output := filepath.Join(t.TempDir(), "split.xlsx")
		runAccuracyCLI(t, "splitxlsx", book, "-o", output)
		got, err := excelize.OpenFile(output)
		if err != nil {
			t.Fatal(err)
		}
		defer got.Close()
		if pane, err := got.GetPanes("a"); err != nil || !pane.Freeze || pane.YSplit != 1 {
			t.Fatalf("lost frozen header: %+v %v", pane, err)
		}
		if text, err := got.GetCellValue("a", "B3"); err != nil || text != "003" {
			t.Fatalf("lost text ID: %q %v", text, err)
		}
		if kind, err := got.GetCellType("a", "C3"); err != nil || kind == excelize.CellTypeSharedString {
			t.Fatalf("lost numeric type: %v %v", kind, err)
		}
		if value, err := got.GetCellValue("a", "C3"); err != nil || value != "4" {
			t.Fatalf("lost number: %q %v", value, err)
		}
		if formula {
			if value, err := got.GetCellFormula("a", "C2"); err != nil || value != "2+3" {
				t.Fatalf("lost formula: %q %v", value, err)
			}
		}
	}
}

func TestSplitXLSXControlNames(t *testing.T) {
	input := writeAccuracyInput(t, "in.csv", "k,v\nA\v,one\nA\x01,two\nA_,three\n")
	book := filepath.Join(t.TempDir(), "new", "in.xlsx")
	out := filepath.Join(t.TempDir(), "new", "out.xlsx")
	runAccuracyCLI(t, "csv2xlsx", input, "-o", book)
	runAccuracyCLI(t, "splitxlsx", book, "-o", out)
	for index, want := range map[string]string{"2": "A\v,one", "3": "A\x01,two", "4": "A_,three"} {
		got, _ := runAccuracyCLI(t, "xlsx2csv", "-i", index, "-U", out)
		if got != want+"\n" {
			t.Errorf("sheet %s: %q", index, got)
		}
	}
}

func TestSplitXLSXCrossGroupFormulas(t *testing.T) {
	const source = "Source table"
	input := filepath.Join(t.TempDir(), "input.xlsx")
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", source); err != nil {
		t.Fatal(err)
	}
	for i, row := range [][]any{
		{"group", "n", "calculation"},
		{"A", 1, nil},
		{"B", 2, nil},
		{"A", 3, nil},
	} {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.SetSheetRow(source, cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	for cell, formula := range map[string]string{
		"C2": "B3*2",
		"C3": "SUM(B2:B4)",
		"C4": "B4*2",
		"D4": "ROW()",
	} {
		if err := f.SetCellFormula(source, cell, formula); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "split.xlsx")
	runAccuracyCLI(t, "splitxlsx", input, "-o", output)
	got, err := excelize.OpenFile(output)
	if err != nil {
		t.Fatal(err)
	}
	defer got.Close()
	for _, test := range []struct{ sheet, cell, formula, value string }{
		{source, "C2", "B3*2", "4"},
		{"A", "C2", "'Source table'!C2", "4"},
		{"A", "C3", "B3*2", "6"},
		{"A", "D3", "'Source table'!D4", "4"},
		{"B", "C2", "'Source table'!C3", "6"},
	} {
		formula, err := got.GetCellFormula(test.sheet, test.cell)
		if err != nil || formula != test.formula {
			t.Errorf("%s!%s formula: got %q, want %q, err %v", test.sheet, test.cell, formula, test.formula, err)
		}
		value, err := got.CalcCellValue(test.sheet, test.cell)
		if err != nil || value != test.value {
			t.Errorf("%s!%s value: got %q, want %q, err %v", test.sheet, test.cell, value, test.value, err)
		}
	}
}

func TestSplitXLSXIgnoreEmptyRows(t *testing.T) {
	csv := writeAccuracyInput(t, "input.csv", ",\ngroup,value\nA,1\n,\n,2\nB,3\n,\n")
	input, output := filepath.Join(t.TempDir(), "input.xlsx"), filepath.Join(t.TempDir(), "split.xlsx")
	runAccuracyCLI(t, "csv2xlsx", csv, "-o", input)
	runAccuracyCLI(t, "splitxlsx", "-E", "-f", "group", input, "-o", output)
	for _, test := range []struct{ sheet, want string }{
		{"A", "group,value\nA,1\n"},
		{"B", "group,value\nB,3\n"},
		{"NA", "group,value\n,2\n"},
		{"Sheet1", ",\ngroup,value\nA,1\n,\n,2\nB,3\n,\n"},
	} {
		got, _ := runAccuracyCLI(t, "xlsx2csv", "-n", test.sheet, output)
		if got != test.want {
			t.Errorf("%s: got %q, want %q", test.sheet, got, test.want)
		}
	}
}

func TestSplitXLSXLinkedFormulaCacheTypes(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	style, err := book.NewStyle(&excelize.Style{NumFmt: 14})
	if err != nil {
		t.Fatal(err)
	}
	data := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
<sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>group</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>A</t></is></c><c r="B2" s="STYLE"><f>B3+45000</f><v>45292</v></c>
<c r="C2" t="b"><f>B3&gt;0</f><v>1</v></c><c r="D2" t="e"><f>1/(B3-292)</f><v>#DIV/0!</v></c>
<c r="E2" t="str"><f>TEXT(B3,"0")</f><v>292</v></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>B</t></is></c><c r="B3"><v>292</v></c></row>
</sheetData></worksheet>`
	input := writeSplitXLSXFixture(t, book, strings.ReplaceAll(data, "STYLE", strconv.Itoa(style)))
	output := filepath.Join(t.TempDir(), "split.xlsx")
	runAccuracyCLI(t, "splitxlsx", input, "-o", output)
	if got, _ := runAccuracyCLI(t, "xlsx2csv", "-n", "A", output); got != "group,,,,\nA,01-01-24,1,#DIV/0!,292\n" {
		t.Errorf("formatted export: %q", got)
	}
	result, err := excelize.OpenFile(output)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	for _, cell := range []string{"B2", "C2", "D2", "E2"} {
		sourceType, err := result.GetCellType("Sheet1", cell)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := result.GetCellType("A", cell); err != nil || got != sourceType {
			t.Errorf("%s type: got %v, want %v, err %v", cell, got, sourceType, err)
		}
		if got, err := result.GetCellFormula("A", cell); err != nil || got != "'Sheet1'!"+cell {
			t.Errorf("%s linked formula: %q, %v", cell, got, err)
		}
	}
}

func TestSplitXLSXSparseTrailingEmptyString(t *testing.T) {
	input := filepath.Join(t.TempDir(), "input.xlsx")
	book := excelize.NewFile()
	defer book.Close()
	for cell, value := range map[string]string{
		"A1": "group", "B1": "middle", "C1": "last",
		"A2": "A", "C2": "1", "A3": "B", "C3": "2",
		"A4": "",
	} {
		if err := book.SetCellStr("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SetSheetDimension("Sheet1", "A1:C4"); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "split.xlsx")
	runAccuracyCLI(t, "splitxlsx", "--raw", "-o", output, input)
	if got, _ := runAccuracyCLI(t, "xlsx2csv", input); got != "group,middle,last\nA,,1\nB,,2\n,,\n" {
		t.Errorf("source export: %q", got)
	}
	for sheet, want := range map[string]string{"A": "group,middle,last\nA,,1\n", "B": "group,middle,last\nB,,2\n"} {
		if got, _ := runAccuracyCLI(t, "xlsx2csv", "-n", sheet, output); got != want {
			t.Errorf("%s: got %q, want %q", sheet, got, want)
		}
	}
	sheets, _ := runAccuracyCLI(t, "xlsx2csv", "-a", output)
	if strings.HasSuffix(sheets, "4\tNA\n") {
		got, _ := runAccuracyCLI(t, "xlsx2csv", "-n", "NA", output)
		if got != "group,middle,last\n,,\n" {
			t.Errorf("NA: got %q", got)
		}
	} else {
		t.Errorf("missing empty-key sheet: %q", sheets)
	}
	runAccuracyCLI(t, "splitxlsx", "-E", "-o", output, input)
	if sheets, _ := runAccuracyCLI(t, "xlsx2csv", "-a", output); strings.Contains(sheets, "\tNA\n") {
		t.Errorf("-E kept the empty group: %q", sheets)
	}
}

func TestSplitXLSXCleansUpSpilledWorksheetOnError(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	data := `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>group</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>A</t></is></c></row>
</sheetData></worksheet>` + strings.Repeat(" ", excelize.StreamChunkSize)
	input := writeSplitXLSXFixture(t, book, data)
	for _, tc := range []struct{ flag, value, message string }{
		{"--sheet-index", "2", "2nd sheet does not exist"},
		{"-f", "unknown", `column "unknown" not found`},
		{"-f", "2-", "field (2) out of range"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			tmp := t.TempDir()
			cmd := exec.Command(os.Args[0], "-test.run=^TestCLIAccuracyHelper$", "--", "splitxlsx", tc.flag, tc.value, input)
			cmd.Env = append(os.Environ(), "CSVTK_ACCURACY_HELPER=1", "TMPDIR="+tmp, "TMP="+tmp)
			if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), tc.message) {
				t.Fatalf("got %q, %v", out, err)
			}
			entries, err := os.ReadDir(tmp)
			if err != nil || len(entries) != 0 {
				t.Errorf("temporary directory contains %v: %v", entries, err)
			}
		})
	}
}

func writeSplitXLSXFixture(t *testing.T, book *excelize.File, worksheet string) string {
	t.Helper()
	base, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := excelize.OpenReader(bytes.NewReader(base.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()
	fixture.Pkg.Store("xl/worksheets/sheet1.xml", []byte(worksheet))
	input := filepath.Join(t.TempDir(), "input.xlsx")
	if err := fixture.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	return input
}

func TestSplitXLSXBareInlineEmptyString(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	input := writeSplitXLSXFixture(t, book, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>group</t></is></c><c r="B1" t="inlineStr"><is><t>value</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>A</t></is></c><c r="B2"><v>1</v></c></row>
<row r="4"><c r="C4" t="inlineStr"></c></row>
</sheetData></worksheet>`)
	for _, flags := range [][]string{nil, {"--raw"}} {
		got, _ := runAccuracyCLI(t, append([]string{"xlsx2csv", input}, flags...)...)
		if got != "group,value,\nA,1,\n,,\n,,\n" {
			t.Errorf("conversion %v: got %q", flags, got)
		}
		output := filepath.Join(t.TempDir(), "split.xlsx")
		runAccuracyCLI(t, append([]string{"splitxlsx", "-o", output, input}, flags...)...)
		got, _ = runAccuracyCLI(t, "xlsx2csv", "-n", "NA", output)
		if got != "group,value,\n,,\n,,\n" {
			t.Errorf("empty group %v: got %q", flags, got)
		}
	}
}

func TestSplitXLSXSheetPositionFormulaInSingleGroup(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	input := writeSplitXLSXFixture(t, book, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>group</t></is></c><c r="B1" t="inlineStr"><is><t>position</t></is></c></row>
<row r="2"><c r="A2" t="inlineStr"><is><t>A</t></is></c><c r="B2"><f>SHEET()</f><v>1</v></c></row>
</sheetData></worksheet>`)
	output := filepath.Join(t.TempDir(), "split.xlsx")
	runAccuracyCLI(t, "splitxlsx", "-o", output, input)
	result, err := excelize.OpenFile(output)
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	if got, err := result.CalcCellValue("A", "B2"); got != "1" || err != nil {
		t.Fatalf("recalculated value: %q, %v", got, err)
	}
}

func TestSplitXLSXMovesNotesWithRows(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	for _, row := range []struct{ cell, group string }{{"A1", "group"}, {"A2", "A"}, {"A3", "B"}} {
		if err := book.SetCellStr("Sheet1", row.cell, row.group); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SetCellInt("Sheet1", "B3", 20); err != nil {
		t.Fatal(err)
	}
	if err := book.AddComment("Sheet1", excelize.Comment{Cell: "B3", Author: "Author", Paragraph: []excelize.RichTextRun{{Text: "Note", Font: &excelize.Font{Bold: true}}}}); err != nil {
		t.Fatal(err)
	}
	const link = "https://example.org/"
	if err := book.SetCellHyperLink("Sheet1", "B3", link, "External"); err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(t.TempDir(), "input.xlsx"), filepath.Join(t.TempDir(), "out.xlsx")
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		flags []string
		cell  string
	}{{nil, "B2"}, {[]string{"-U"}, "B1"}} {
		runAccuracyCLI(t, append([]string{"splitxlsx", "-o", output, input}, tc.flags...)...)
		result, err := excelize.OpenFile(output)
		if err != nil {
			t.Fatal(err)
		}
		for sheet, want := range map[string]string{"Sheet1": "B3", "A": "", "B": tc.cell} {
			notes, err := result.GetComments(sheet)
			if err != nil {
				t.Fatal(err)
			}
			if want == "" {
				if len(notes) != 0 {
					t.Errorf("sheet %s has unexpected notes: %v", sheet, notes)
				}
				continue
			}
			if len(notes) != 1 || notes[0].Cell != want || notes[0].Author != "Author" ||
				len(notes[0].Paragraph) != 1 || notes[0].Paragraph[0].Text != "Note" ||
				notes[0].Paragraph[0].Font == nil || !notes[0].Paragraph[0].Font.Bold {
				t.Errorf("sheet %s: got notes %v, want one at %s", sheet, notes, want)
			}
			if ok, got, err := result.GetCellHyperLink(sheet, want); !ok || got != link || err != nil {
				t.Errorf("sheet %s cell %s hyperlink: %v, %q, %v", sheet, want, ok, got, err)
			}
		}
		if err := result.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSplitXLSXKeepsTrailingNoteOnlyRow(t *testing.T) {
	book := excelize.NewFile()
	defer book.Close()
	for i, value := range []string{"group", "A", "B"} {
		if err := book.SetCellStr("Sheet1", "A"+strconv.Itoa(i+1), value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.AddComment("Sheet1", excelize.Comment{Cell: "C4", Author: "Author", Text: "Trailing note"}); err != nil {
		t.Fatal(err)
	}
	input, output := filepath.Join(t.TempDir(), "input.xlsx"), filepath.Join(t.TempDir(), "out.xlsx")
	if err := book.SaveAs(input); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		flags []string
		cell  string
	}{
		{nil, "C2"}, {[]string{"--raw", "-U"}, "C1"},
	} {
		runAccuracyCLI(t, append([]string{"splitxlsx", "-o", output, input}, tc.flags...)...)
		result, err := excelize.OpenFile(output)
		if err != nil {
			t.Fatal(err)
		}
		for sheet, want := range map[string]string{"Sheet1": "C4", "NA": tc.cell} {
			notes, err := result.GetComments(sheet)
			if err != nil || len(notes) != 1 || notes[0].Cell != want || notes[0].Text != "Trailing note" {
				t.Errorf("%v %s: got %v (%v), want one note at %s", tc.flags, sheet, notes, err, want)
			}
		}
		if err := result.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
