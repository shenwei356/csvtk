// Copyright © 2016-2023 Wei Shen <shenwei356@gmail.com>
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package cmd

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/spf13/cobra"
	"github.com/xuri/efp"
	"github.com/xuri/excelize/v2"
)

// splitXlsxCmd represents the splitXlsx command
var splitXlsxCmd = &cobra.Command{
	GroupID: "format",

	Use:   "splitxlsx",
	Short: "split an XLSX sheet by selected columns",
	Long: `split an XLSX sheet by selected columns

Rows are grouped by their displayed values. For example, 1.11 and 1.12
go into the same sheet if Excel displays both as 1.1. Use --raw to group
them separately by their stored values.

Missing cells count as empty values. Empty rows belong to the empty-key
group unless -E is set. Control characters in sheet names become underscores.
Duplicate sheet names get numeric suffixes.

The source sheet is kept and its formatting is copied. Notes move with their
cells, including those after the last value. Use -U to omit headers from
generated sheets. Formulas that depend on removed rows or the source sheet
may link to the original calculation.
Merged cells and multi-row headers have limited support.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		if files[0] == "-" {
			checkError(fmt.Errorf("stdin not supported for splitxlsx"))
		}

		runtime.GOMAXPROCS(config.NumCPUs)

		listSheets := getFlagBool(cmd, "list-sheets")
		sheetName := getFlagString(cmd, "sheet-name")
		sheetIndex := getFlagPositiveInt(cmd, "sheet-index")
		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")
		ignoreCase := getFlagBool(cmd, "ignore-case")
		rawValues := getFlagBool(cmd, "raw")

		fieldStr := getFlagString(cmd, "fields")
		if fieldStr == "" {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}

		var selection fieldSelection
		if !listSheets {
			selection = newFieldSelection(fieldStr)
			if config.OutFile == "-" {
				prefix, _ := filepathTrimExtension(files[0])
				config.OutFile = fmt.Sprintf("%s.split.xlsx", prefix)
				checkError(checkCommandOutputFiles(cmd, files, config.OutFile))
			}
		}

		inputInfo, err := os.Stat(files[0])
		checkError(err)
		xlsx, err := excelize.OpenFile(files[0])
		if err != nil && xlsx != nil {
			err = errors.Join(err, xlsx.Close())
		}
		checkError(err)
		// checkError exits without running defers. Close the workbook on errors
		// as well so Excelize can remove any spilled XML.
		checkWorkbook := func(err error) {
			if err != nil {
				checkError(errors.Join(err, xlsx.Close()))
			}
		}
		defer func() { checkError(xlsx.Close()) }()

		// Sheet IDs in the workbook do not follow the order once sheets are deleted or moved.
		sheets := xlsx.GetSheetList()

		if listSheets {
			outfh, err := openOutput(config.OutFile)
			checkWorkbook(err)

			if len(sheets) > 0 {
				_, err = fmt.Fprintln(outfh, "index\tsheet")
				checkWorkbook(err)
				if config.ImmediateOutput {
					checkWorkbook(outfh.Flush())
				}
				for i, sheet := range sheets {
					_, err = fmt.Fprintf(outfh, "%d\t%s\n", i+1, sheet)
					checkWorkbook(err)
					if config.ImmediateOutput {
						checkWorkbook(outfh.Flush())
					}
				}
			}
			checkWorkbook(outfh.Close())
			return
		}

		if sheetName == "" {
			if sheetIndex > len(sheets) {
				checkWorkbook(fmt.Errorf(`%s sheet does not exist in file: %s`, nth(sheetIndex), files[0]))
			}
			sheetName = sheets[sheetIndex-1]
		} else {
			var existed bool
			for _, sheet := range sheets {
				if sheet == sheetName {
					existed = true
				}
			}
			if !existed {
				checkWorkbook(fmt.Errorf(`Sheet '%s' does not exist in file: %s`, sheetName, files[0]))
			}
		}

		if config.NoHeaderRow && len(selection.names) > 0 && config.Verbose {
			log.Warningf("colnames detected, flag -H (--no-header-row) ignored")
		}
		hasHeader := !config.NoHeaderRow || len(selection.names) > 0

		groupRows := make(map[string][]int)
		keysList := make([]string, 0, 10)
		keySheetNames := make(map[string]string, 10)
		usedSheetNames := make(map[string]struct{}, len(sheets))
		for _, name := range sheets {
			usedSheetNames[name] = struct{}{}
		}
		// Include explicit trailing empty records in both grouping and row removal.
		metadata := xlsxSheetMetadata{collectDates: !rawValues || len(selection.names) > 0, formulas: make(map[int][]xlsxFormulaCell)}
		notes, err := readSplitXLSXNotes(xlsx, sheetName, inputInfo)
		checkWorkbook(err)
		var noteHeight int
		if notes != nil {
			var width int
			width, noteHeight, err = notes.bounds(xlsx)
			checkWorkbook(err)
			metadata.textWidth, metadata.textHeight = width, noteHeight
		}
		rows, nFields, err := readSheetRows(xlsx, sheetName, inputInfo, rawValues, &metadata)
		if err == nil && !rawValues {
			err = formatXLSXISODates(xlsx, sheetName, rows, 0, metadata.dates)
		}
		checkWorkbook(err)
		// Some writers store a note without a corresponding worksheet row.
		if noteHeight > len(rows) {
			rows = append(rows, make([][]string, noteHeight-len(rows))...)
		}
		// Keep original row indexes for copying, including when -E skips the
		// rows before the first nonempty header.
		first := 0
		if config.IgnoreEmptyRow {
			for first < len(rows) && emptySplitXLSXRow(rows[first], metadata.formulas[first]) {
				first++
			}
		}
		header := make([]string, nFields)
		if hasHeader && first < len(rows) {
			headerValues := rows[first]
			if rawValues && len(selection.names) > 0 {
				// Raw grouping still resolves named columns against displayed headers.
				sheetRows, err := xlsx.Rows(sheetName)
				checkWorkbook(err)
				for i := 0; i <= first && sheetRows.Next(); i++ {
					if i == first {
						headerValues, err = sheetRows.Columns()
					}
				}
				closeErr := sheetRows.Close()
				checkWorkbook(errors.Join(err, sheetRows.Error(), closeErr))
				checkWorkbook(formatXLSXISODates(xlsx, sheetName, [][]string{headerValues}, first, metadata.dates))
			}
			copy(header, headerValues)
		}
		var fields []int
		if first < len(rows) {
			fields, err = selection.resolveChecked(header, fuzzyFields)
			checkWorkbook(err)
		}
		// Sheet labels and grouping retain the original physical column order.
		sort.Ints(fields)
		fields = UniqInts(fields)
		if first < len(rows) && len(fields) == 0 {
			checkWorkbook(fmt.Errorf("no fields matched in sheet: %s", sheetName))
		}
		items := make([]string, len(fields))
		for rowIndex := first; rowIndex < len(rows); rowIndex++ {
			record := rows[rowIndex]
			if config.IgnoreEmptyRow && emptySplitXLSXRow(record, metadata.formulas[rowIndex]) {
				continue
			}
			if rowIndex == first && hasHeader {
				continue
			}

			for i, f := range fields {
				// Reset omitted cells on every row; items is reused between groups.
				if f > len(record) {
					items[i] = ""
				} else {
					items[i] = record[f-1]
				}
			}

			key := encodeFields(items, ignoreCase)

			if _, ok := groupRows[key]; !ok {
				keysList = append(keysList, key)
				if hasHeader && !config.NoOutHeader {
					groupRows[key] = append(groupRows[key], first)
				}
				label := strings.Join(items, "-")
				if ignoreCase {
					label = strings.ToLower(label)
				}
				keySheetNames[key] = uniqueSheetName(label, usedSheetNames)
			}

			groupRows[key] = append(groupRows[key], rowIndex)
		}

		from, err := xlsx.GetSheetIndex(sheetName)
		checkWorkbook(err)
		// Avoid copying the full sheet and deleting rows one at a time
		// when a plain table can be rebuilt directly in source row order.
		var panes excelize.Panes
		plain := false
		if notes == nil && len(keysList) > 1 {
			hasPane := false
			if plainSharedStrings(xlsx) {
				hasPane, plain = scanWorksheetXML(xlsx, sheetName, inputInfo, plainWorksheet)
			}
			if plain && hasPane {
				panes, err = xlsx.GetPanes(sheetName)
				checkWorkbook(err)
			}
		}
		if !plain && len(keysList) > 0 {
			// CopySheet expects a view even though a worksheet may omit it.
			_, err := xlsx.GetSheetView(sheetName, 0)
			checkWorkbook(err)
		}
		var links []splitXLSXFormulaLink
		for _, key := range keysList {
			name := keySheetNames[key]
			to, err := xlsx.NewSheet(name)
			checkWorkbook(err)
			indices := groupRows[key]
			if plain {
				checkWorkbook(copyPlainRows(xlsx, sheetName, name, rows, indices, nFields, panes))
				continue
			}
			checkWorkbook(xlsx.CopySheet(from, to))
			if notes != nil {
				checkWorkbook(notes.copyTo(xlsx, xlsx.WorkBook.Sheets.Sheet[to].SheetID, indices))
			}
			links, err = prepareSplitXLSXFormulaLinks(xlsx, sheetName, name, indices, len(indices) != len(rows), metadata.formulas, links)
			checkWorkbook(err)
			for i := len(rows) - 1; i >= 0; i-- {
				if len(indices) > 0 && indices[len(indices)-1] == i {
					indices = indices[:len(indices)-1]
					continue
				}
				checkWorkbook(xlsx.RemoveRow(name, i+1))
			}
		}
		cacheTypes := make(map[string]map[string]string)
		for _, link := range links {
			checkWorkbook(xlsx.SetCellFormula(link.sheet, link.cell, link.formula))
			if link.cellType == "str" {
				continue
			}
			if cacheTypes[link.sheet] == nil {
				cacheTypes[link.sheet] = make(map[string]string)
			}
			cacheTypes[link.sheet][link.cell] = link.cellType
		}
		if len(cacheTypes) > 0 {
			preserveSplitXLSXCacheTypes(xlsx, cacheTypes)
		}
		if config.Verbose {
			log.Infof("Sheet %s is split into %d sheets", sheetName, len(keysList))
		}

		xlsx.SetActiveSheet(from)
		checkWorkbook(saveWorkbook(xlsx, config.OutFile))
	},
}

func emptySplitXLSXRow(values []string, formulas []xlsxFormulaCell) bool {
	// A formula without a cached result still makes the row nonempty.
	return len(formulas) == 0 && !slices.ContainsFunc(values, func(value string) bool { return value != "" })
}

// Keep formulas with missing dependencies linked to the original calculation.
// Install the links after all row deletions so Excelize never rewrites them.
type splitXLSXFormulaLink struct {
	sheet, cell, formula, cellType string
}

func prepareSplitXLSXFormulaLinks(book *excelize.File, source, target string, rows []int, rowsRemoved bool, formulas map[int][]xlsxFormulaCell, links []splitXLSXFormulaLink) ([]splitXLSXFormulaLink, error) {
	if len(formulas) == 0 {
		return links, nil
	}
	qualified := "'" + strings.ReplaceAll(source, "'", "''") + "'!"
	for targetRow, row := range rows {
		for _, formula := range formulas[row] {
			// Normal formulas may depend on the sheet identity even without row deletions.
			normal := formula.kind == "" || formula.kind == "normal"
			if normal && splitXLSXFormulaKeepsReferences(formula.value, rows) || !normal && !rowsRemoved {
				continue
			}
			from, err := excelize.CoordinatesToCellName(formula.col, row+1)
			if err != nil {
				return nil, err
			}
			to, err := excelize.CoordinatesToCellName(formula.col, targetRow+1)
			if err != nil {
				return nil, err
			}
			if err := book.SetCellFormula(target, from, ""); err != nil {
				return nil, err
			}
			links = append(links, splitXLSXFormulaLink{target, to, qualified + from, formula.cellType})
		}
	}
	return links, nil
}

func splitXLSXFormulaKeepsReferences(formula string, rows []int) bool {
	parser := efp.ExcelParser()
	tokens := parser.Parse(formula)
	for _, token := range tokens {
		switch token.TType {
		case efp.TokenTypeUnknown:
			return false
		case efp.TokenTypeFunction:
			name := strings.ToUpper(token.TValue)
			name = name[strings.LastIndexByte(name, '.')+1:]
			switch name {
			case "INDIRECT", "OFFSET", "CELL", "ROW", "SHEET", "SHEETS", "FORMULATEXT":
				return false
			}
		case efp.TokenTypeOperand:
			if token.TSubType != efp.TokenSubTypeRange || strings.Contains(token.TValue, "!") {
				continue
			}
			left, right, rangeRef := strings.Cut(token.TValue, ":")
			if !rangeRef {
				right = left
			}
			_, a, errA := excelize.CellNameToCoordinates(strings.ReplaceAll(left, "$", ""))
			_, b, errB := excelize.CellNameToCoordinates(strings.ReplaceAll(right, "$", ""))
			if errA != nil || errB != nil {
				return false // Whole rows, columns, defined names and structured references.
			}
			start, end := min(a, b)-1, max(a, b)-1
			i, found := slices.BinarySearch(rows, start)
			if !found || i+end-start >= len(rows) || rows[i+end-start] != end {
				return false
			}
		}
	}
	return len(tokens) > 0
}

func uniqueSheetName(label string, used map[string]struct{}) string {
	// Sanitize before checking uniqueness: XML replaces forbidden characters.
	label = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0xfffe || r == 0xffff || strings.ContainsRune(":\\/?*[]", r) {
			return '_'
		}
		return r
	}, label)
	label = strings.Trim(label, "'")
	if label == "" {
		label = "NA"
	}
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf("-%d", n)
		}
		name := strings.Trim(truncateSheetName(label, 31-len(suffix)), "'") + suffix
		exists := false
		for previous := range used {
			if strings.EqualFold(previous, name) {
				exists = true
				break
			}
		}
		if !exists {
			used[name] = struct{}{}
			return name
		}
	}
}

func truncateSheetName(name string, limit int) string {
	units := 0
	for i, r := range name {
		n := utf16.RuneLen(r)
		if units+n > limit {
			return name[:i]
		}
		units += n
	}
	return name
}

func init() {
	RootCmd.AddCommand(splitXlsxCmd)
	splitXlsxCmd.Flags().StringP("fields", "f", "1", `grouping columns by name or index (e.g., 1-3 or id,group)`)
	splitXlsxCmd.Flags().BoolP("fuzzy-fields", "F", false, `match column names using * (e.g., -F -f "group*")`)
	splitXlsxCmd.Flags().BoolP("ignore-case", "i", false, "ignore case when grouping")
	splitXlsxCmd.Flags().Bool("raw", false, "group by stored cell values, including date and time serials")
	splitXlsxCmd.Flags().StringP("sheet-name", "n", "", "source sheet name")
	splitXlsxCmd.Flags().BoolP("list-sheets", "a", false, "list all sheets")
	splitXlsxCmd.Flags().IntP("sheet-index", "N", 1, "source sheet position (1-based)")
}

// Rich text and Excel escapes need the original shared string entries.
// Fall back as well when the shared string table was spilled to disk.
func plainSharedStrings(book *excelize.File) bool {
	part, ok := book.Pkg.Load("xl/sharedStrings.xml")
	if !ok {
		return false
	}
	data := part.([]byte)
	return !bytes.Contains(data, []byte("<r")) && !bytes.Contains(data, []byte(":r>")) && !xlsxEscape.Match(data)
}

// Only rebuild plain worksheets with default geometry and optional frozen
// panes. Formulas, styles, merges and other metadata require CopySheet.
func plainWorksheet(r io.Reader) (hasPane, ok bool) {
	d := xml.NewDecoder(r)
	seenView := false
	seenData := false
	for {
		token, err := d.Token()
		if err != nil {
			return hasPane, err == io.EOF && seenData
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "worksheet", "dimension", "sheetViews", "v":
		case "sheetData":
			seenData = true
		case "sheetFormatPr":
			for _, a := range start.Attr {
				if a.Name.Local != "defaultRowHeight" || a.Value != "15" {
					return false, false
				}
			}
		case "sheetView":
			if seenView {
				return false, false
			}
			seenView = true
			for _, a := range start.Attr {
				if a.Name.Local != "tabSelected" && a.Name.Local != "workbookViewId" {
					return false, false
				}
			}
		case "pane":
			hasPane = true
		case "row", "c":
			for _, a := range start.Attr {
				if a.Name.Local == "r" || (a.Name.Local == "t" && (a.Value == "s" || a.Value == "n")) {
					continue
				}
				return false, false
			}
		default:
			return false, false
		}
	}
}

// Copy explicit empty string cells too, even when Rows.Columns trimmed them.
func copyPlainRows(book *excelize.File, source, dest string, rows [][]string, indices []int, width int, panes excelize.Panes) error {
	if panes.Freeze || panes.Split {
		if err := book.SetPanes(dest, &panes); err != nil {
			return err
		}
	}
	for i, index := range indices {
		for j := range width {
			from, err := excelize.CoordinatesToCellName(j+1, index+1)
			if err != nil {
				return err
			}
			kind, err := book.GetCellType(source, from)
			if err != nil {
				return err
			}
			value := ""
			if j < len(rows[index]) {
				value = rows[index][j]
			}
			if value == "" && kind != excelize.CellTypeSharedString {
				continue
			}
			to, err := excelize.CoordinatesToCellName(j+1, i+1)
			if err != nil {
				return err
			}
			if kind == excelize.CellTypeSharedString {
				if err := book.SetCellStr(dest, to, value); err != nil {
					return err
				}
			} else {
				// Retain numeric precision without a float64 round trip.
				raw, err := book.GetCellValue(source, from, excelize.Options{RawCellValue: true})
				if err != nil {
					return err
				}
				if err := book.SetCellDefault(dest, to, raw); err != nil {
					return err
				}
			}
		}
	}
	last, err := excelize.CoordinatesToCellName(width, len(indices))
	if err != nil {
		return err
	}
	return book.SetSheetDimension(dest, "A1:"+last)
}
