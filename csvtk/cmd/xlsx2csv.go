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
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/xuri/excelize/v2"
	"github.com/xuri/nfp"
)

// xlsx2csvCmd converts a worksheet to CSV.
var xlsx2csvCmd = &cobra.Command{
	GroupID: "format",

	Use:   "xlsx2csv",
	Short: "convert XLSX to CSV format",
	Long: `convert XLSX to CSV format

Date and time cells follow their Excel number formats. Other numeric values
are exported as stored. Use --raw to export date and time serial numbers.
For rectangular sheets with an explicit empty string in the bottom-right
cell, trailing empty rows and columns are preserved. Use -E to skip empty rows.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		if files[0] == "-" {
			checkError(fmt.Errorf("stdin not supported for xlsx2csv"))
		}

		runtime.GOMAXPROCS(config.NumCPUs)

		listSheets := getFlagBool(cmd, "list-sheets")
		sheetName := getFlagString(cmd, "sheet-name")
		sheetIndex := getFlagPositiveInt(cmd, "sheet-index")
		raw := getFlagBool(cmd, "raw")
		if !listSheets && !isValidCSVDelimiter(config.csvOutputDelimiter()) {
			checkError(fmt.Errorf("csv: invalid field or comment delimiter"))
		}

		inputInfo, err := os.Stat(files[0])
		checkError(err)
		xlsx, err := excelize.OpenFile(files[0])
		if err != nil && xlsx != nil {
			xlsx.Close()
		}
		checkError(err)

		// Sheet IDs in the workbook do not follow the order once sheets are deleted or moved.
		sheets := xlsx.GetSheetList()

		if listSheets {
			checkError(xlsx.Close())
			outfh, err := openOutput(config.OutFile)
			checkError(err)
			defer closeOutput(outfh)
			if len(sheets) > 0 {
				_, err = fmt.Fprintln(outfh, "index\tsheet")
				checkError(err)
				config.flushOutput(outfh)
				for i, sheet := range sheets {
					_, err = fmt.Fprintf(outfh, "%d\t%s\n", i+1, sheet)
					checkError(err)
					config.flushOutput(outfh)
				}
			}
			return
		}

		if sheetName == "" {
			if sheetIndex > len(sheets) {
				xlsx.Close()
				checkError(fmt.Errorf(`%s sheet does not exist in file: %s`, nth(sheetIndex), files[0]))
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
				xlsx.Close()
				checkError(fmt.Errorf(`Sheet '%s' does not exist in file: %s`, sheetName, files[0]))
			}
		}

		var metadata *xlsxSheetMetadata
		if !raw {
			metadata = &xlsxSheetMetadata{}
		}
		rows, nColsMax, err := readSheetRows(xlsx, sheetName, inputInfo, true, metadata)
		if err == nil && !raw {
			err = formatXLSXDates(xlsx, sheetName, inputInfo, rows)
			if err == nil {
				err = formatXLSXISODates(xlsx, sheetName, rows, 0, metadata.dates)
			}
		}
		closeErr := xlsx.Close()
		checkError(err)
		checkError(closeErr)

		writer := commandCSVWriter{config: config}
		defer writer.close()

		emptyRow := make([]string, nColsMax)

		var notBlank bool
		var data string
		var numEmptyRows int
		handleHeaderRow := !config.NoHeaderRow
		for _, row := range rows {
			if len(row) < nColsMax {
				row = append(row, emptyRow[0:nColsMax-len(row)]...)
			}
			if config.IgnoreEmptyRow {
				notBlank = false
				for _, data = range row {
					if data != "" {
						notBlank = true
						break
					}
				}
				if !notBlank {
					numEmptyRows++
					continue
				}
			}

			if handleHeaderRow {
				handleHeaderRow = false
				if config.NoOutHeader {
					continue
				}
			}

			checkError(writer.Write(row))
		}
		if config.IgnoreEmptyRow {
			if config.Verbose {
				log.Warningf("file '%s': %d empty rows ignored", files[0], numEmptyRows)
			}
		}
	},
}

// xlsxDateStyles resolves effective date formats before reading cell styles.
func xlsxDateStyles(book *excelize.File) map[int]xlsxDateFormat {
	// Inspect workbook styles first so ordinary spreadsheets can keep using
	// the row reader without loading the worksheet for cell-by-cell access.
	if book.Styles == nil || book.Styles.CellXfs == nil {
		return nil
	}
	// Match Excelize's cell formatting precedence. GetStyle can report a
	// built-in format even when the workbook supplies a replacement code.
	customFormats := make(map[int]string)
	if book.Styles.NumFmts != nil {
		for _, format := range book.Styles.NumFmts.NumFmt {
			if format == nil {
				continue
			}
			if _, exists := customFormats[format.NumFmtID]; exists {
				continue
			}
			code := format.FormatCode
			if format.FormatCode16 != "" {
				code = format.FormatCode16
			}
			customFormats[format.NumFmtID] = code
		}
	}
	dateStyles := make(map[int]xlsxDateFormat)
	for styleID, style := range book.Styles.CellXfs.Xf {
		id := 0
		if style.NumFmtID != nil {
			id = *style.NumFmtID
		}
		spec := xlsxNumberFormat{builtIn: id}
		if code, ok := customFormats[id]; ok {
			spec = xlsxNumberFormat{code: code}
		}
		if format, ok := parseXLSXDateFormat(spec); ok {
			dateStyles[styleID] = format
		}
	}
	return dateStyles
}

// formatXLSXDates formats serial dates while leaving ordinary numbers raw.
func formatXLSXDates(book *excelize.File, sheet string, inputInfo os.FileInfo, rows [][]string) error {
	dateStyles := xlsxDateStyles(book)
	if len(dateStyles) == 0 {
		return nil
	}

	cells, ok := scanXLSXDateCells(book, sheet, inputInfo, dateStyles)
	if ok {
		if len(cells) == 0 {
			return nil
		}
		renderer, err := newXLSXDateRenderer(book)
		if err != nil {
			return err
		}
		defer renderer.book.Close()
		for _, cell := range cells {
			if cell.row >= len(rows) || cell.col >= len(rows[cell.row]) {
				continue
			}
			value := rows[cell.row][cell.col]
			number, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			format := dateStyles[cell.style].numberFormat(number)
			if format == (xlsxNumberFormat{}) {
				continue
			}
			rows[cell.row][cell.col], err = renderer.render(format, value)
			if err != nil {
				return err
			}
		}
		return nil
	}

	// Let Excelize resolve cell locations and inherited styles for complex sheets.
	var renderer *xlsxDateRenderer
	for rowIndex, row := range rows {
		for colIndex, value := range row {
			number, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			cell, err := excelize.CoordinatesToCellName(colIndex+1, rowIndex+1)
			if err != nil {
				return err
			}
			styleID, err := book.GetCellStyle(sheet, cell)
			if err != nil {
				return err
			}
			format, ok := dateStyles[styleID]
			if !ok {
				continue
			}
			numberFormat := format.numberFormat(number)
			if numberFormat == (xlsxNumberFormat{}) {
				continue
			}
			cellType, err := book.GetCellType(sheet, cell)
			if err != nil {
				return err
			}
			// Cells without an explicit type can also store numbers.
			if cellType != excelize.CellTypeNumber && cellType != excelize.CellTypeUnset {
				continue
			}
			if len(format.sections) == 0 && styleID != 0 {
				row[colIndex], err = book.GetCellValue(sheet, cell)
			} else {
				if renderer == nil {
					renderer, err = newXLSXDateRenderer(book)
					if err != nil {
						return err
					}
					defer renderer.book.Close()
				}
				// Excelize bypasses formatting for style zero, so render it explicitly.
				row[colIndex], err = renderer.render(numberFormat, value)
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// xlsxDateFormat stores the numeric sections of a custom format. A date
// format with no stored sections can be rendered directly by the workbook.
type xlsxDateFormat struct {
	sections    []xlsxFormatSection
	conditional bool
	full        xlsxNumberFormat // A built-in or single-section date format.
}

type xlsxNumberFormat struct {
	builtIn int
	code    string
}

func (format xlsxDateFormat) numberFormat(number float64) xlsxNumberFormat {
	if len(format.sections) == 0 {
		return format.full
	}
	return xlsxNumberFormat{code: format.sectionFor(number)}
}

// xlsxFormatSection stores a date format code and its optional comparison.
// An empty date code represents a section whose values must stay raw.
type xlsxFormatSection struct {
	dateCode string
	operator string
	operand  float64
}

// parseXLSXDateFormat caches the section metadata once per workbook style.
func parseXLSXDateFormat(spec xlsxNumberFormat) (format xlsxDateFormat, hasDate bool) {
	if spec.code == "" {
		switch id := spec.builtIn; {
		case id >= 14 && id <= 22, id >= 27 && id <= 36, id >= 45 && id <= 47,
			id >= 50 && id <= 58, id >= 71 && id <= 81:
			format.full.builtIn = id
			return format, true
		}
		return format, false
	}

	codes := splitXLSXFormat(spec.code)
	for i, code := range codes {
		if i == 3 { // The fourth section is for text.
			break
		}
		parser := nfp.NumberFormatParser()
		section := xlsxFormatSection{}
		tokens := parser.Parse(code)
		if len(tokens) == 1 {
			if tokens[0].Type == nfp.TokenSectionText {
				break
			}
			for _, token := range tokens[0].Items {
				switch token.TType {
				case nfp.TokenTypeDateTimes, nfp.TokenTypeElapsedDateTimes:
					section.dateCode = code
					hasDate = true
				case nfp.TokenTypeCondition:
					operand, err := strconv.ParseFloat(token.Parts[1].Token.TValue, 64)
					if err == nil {
						section.operator = token.Parts[0].Token.TValue
						section.operand = operand
						format.conditional = true
					}
				}
			}
		}
		format.sections = append(format.sections, section)
	}
	if len(format.sections) == 1 && !format.conditional {
		format.full = spec
		format.sections = nil
	}
	return format, hasDate
}

// splitXLSXFormat preserves semicolons inside literals and bracketed tokens.
func splitXLSXFormat(code string) []string {
	var sections []string
	var quoted, bracketed bool
	start := 0
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '"':
			if !bracketed {
				quoted = !quoted
			}
		case '[', ']':
			if !quoted {
				bracketed = code[i] == '['
			}
		case '\\', '_', '*':
			if !quoted && !bracketed {
				i++
			}
		case ';':
			if !quoted && !bracketed {
				sections = append(sections, code[start:i])
				start = i + 1
			}
		}
	}
	return append(sections, code[start:])
}

// sectionFor selects the matching condition or the positive, negative or zero section.
func (format xlsxDateFormat) sectionFor(number float64) string {
	if format.conditional {
		for _, section := range format.sections {
			if section.operator == "" || section.matches(number) {
				return section.dateCode
			}
		}
		return ""
	}
	switch {
	case number < 0 && len(format.sections) > 1:
		return format.sections[1].dateCode
	case number == 0 && len(format.sections) > 2:
		return format.sections[2].dateCode
	default:
		return format.sections[0].dateCode
	}
}

// matches evaluates a comparison from a bracketed Excel format condition.
func (section xlsxFormatSection) matches(number float64) bool {
	switch section.operator {
	case "<":
		return number < section.operand
	case "<=":
		return number <= section.operand
	case ">":
		return number > section.operand
	case ">=":
		return number >= section.operand
	case "=":
		return number == section.operand
	case "<>":
		return number != section.operand
	}
	return false
}

// xlsxDateRenderer lets Excelize render a selected number format on its own.
// The original workbook is left untouched and styles are reused across cells.
type xlsxDateRenderer struct {
	book     *excelize.File
	styles   map[xlsxNumberFormat]int
	date1904 bool
}

func newXLSXDateRenderer(source *excelize.File) (*xlsxDateRenderer, error) {
	props, err := source.GetWorkbookProps()
	if err != nil {
		return nil, err
	}
	book := excelize.NewFile()
	if err := book.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: props.Date1904}); err != nil {
		book.Close()
		return nil, err
	}
	return &xlsxDateRenderer{book: book, styles: make(map[xlsxNumberFormat]int), date1904: props.Date1904 != nil && *props.Date1904}, nil
}

// render formats the original serial in the reusable cell.
func (renderer *xlsxDateRenderer) render(format xlsxNumberFormat, value string) (string, error) {
	const sheet, cell = "Sheet1", "A1"
	style, ok := renderer.styles[format]
	if !ok {
		spec := excelize.Style{NumFmt: format.builtIn}
		if format.code != "" {
			spec.CustomNumFmt = &format.code
		}
		var err error
		style, err = renderer.book.NewStyle(&spec)
		if err != nil {
			return "", err
		}
		renderer.styles[format] = style
	}
	if err := renderer.book.SetCellDefault(sheet, cell, value); err != nil {
		return "", err
	}
	if err := renderer.book.SetCellStyle(sheet, cell, cell, style); err != nil {
		return "", err
	}
	return renderer.book.GetCellValue(sheet, cell)
}

func init() {
	RootCmd.AddCommand(xlsx2csvCmd)

	xlsx2csvCmd.Flags().StringP("sheet-name", "n", "", "sheet to retrieve")
	xlsx2csvCmd.Flags().BoolP("list-sheets", "a", false, "list all sheets")
	xlsx2csvCmd.Flags().Bool("raw", false, "export raw cell values, including date and time serial numbers")
	xlsx2csvCmd.Flags().IntP("sheet-index", "i", 1, "Nth sheet to retrieve")
}

// readSheetRows keeps explicit trailing empty strings that GetRows trims.
// A worksheet dimension alone can include formatting far beyond the data.
func readSheetRows(book *excelize.File, sheet string, inputInfo os.FileInfo, raw bool, metadata *xlsxSheetMetadata) ([][]string, int, error) {
	if err := validateWorksheetIntegrity(book, sheet, inputInfo, metadata); err != nil {
		return nil, 0, err
	}
	it, err := book.Rows(sheet)
	if err != nil {
		return nil, 0, err
	}
	var rows [][]string
	width, height := 0, 0
	for it.Next() {
		row, err := it.Columns(excelize.Options{RawCellValue: raw})
		if err != nil {
			it.Close()
			return nil, 0, err
		}
		rows = append(rows, row)
		if len(row) > 0 {
			height = len(rows)
			width = max(width, len(row))
		}
	}
	if err := it.Close(); err != nil {
		return nil, 0, err
	}
	if err := it.Error(); err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return nil, 0, nil
	}
	dimension, err := book.GetSheetDimension(sheet)
	if err != nil {
		return nil, 0, err
	}
	_, last, ok := strings.Cut(dimension, ":")
	if !ok {
		last = dimension
	}
	cols, _, _ := excelize.CellNameToCoordinates(last)
	if dimension == "" || dimension == "A1" {
		// Older Excelize writers leave the dimension at A1. Count physical
		// columns without materializing a second copy of the cell values.
		it, err := book.Cols(sheet)
		if err != nil {
			return nil, 0, err
		}
		cols = 0
		for it.Next() {
			cols++
		}
		if err := it.Error(); err != nil {
			return nil, 0, err
		}
	}
	cols = max(cols, width)
	if cols > 0 && (cols > width || height < len(rows)) {
		// A CSV rectangle always has a real bottom-right cell. Ignore
		// style-only cells and missing corners of sparse sheets.
		cell, err := excelize.CoordinatesToCellName(cols, len(rows))
		if err != nil {
			return nil, 0, err
		}
		kind, err := book.GetCellType(sheet, cell)
		if err != nil {
			return nil, 0, err
		}
		if kind == excelize.CellTypeSharedString || kind == excelize.CellTypeInlineString {
			width, height = cols, len(rows)
		}
	}
	return rows[:height], width, nil
}
