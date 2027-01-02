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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"github.com/xuri/excelize/v2"
)

// csv2xlsxCmd represents the seq command
var csv2xlsxCmd = &cobra.Command{
	GroupID: "format",

	Use:   "csv2xlsx",
	Short: "convert CSV/TSV files to an XLSX file",
	Long: `convert CSV/TSV files to an XLSX file

Attention:

  1. Multiple CSV/TSV files are saved as separate sheets in an .xlsx file.
  2. All input files should be CSV or TSV.
  3. The first row of each sheet is frozen unless '-H/--no-header-row' is given.
  4. XLSX sheets support up to 16,384 columns and 1,048,576 rows, including the
     output header row and any row-number column. Exceeding these limits causes an error.
  5. Sheet names are derived from input filenames and made valid and unique.
  6. Text longer than 32,767 UTF-16 code units per cell causes an error.
     Characters outside the Basic Multilingual Plane count as two units.
     XML control characters such as vertical tabs are stored as Excel escapes.
  7. With -f, only plain decimal and scientific notation are converted.
     Values such as 1_11, 0b101, 0o17, 0xFF, 0x1p4 and Inf stay text, as do
     values with more than 15 significant digits or outside Excel's numeric range.
  
`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)

		formatNumbers := getFlagBool(cmd, "format-numbers")

		runtime.GOMAXPROCS(config.NumCPUs)

		singleInput := len(files) == 1

		outFile := config.OutFile
		if isStdin(outFile) {
			if singleInput && !isStdin(files[0]) {
				outFile = files[0] + ".xlsx"
			} else {
				outFile = "stdin.xlsx"
			}
		}
		checkError(checkCommandOutputFiles(cmd, files, outFile))

		xlsx := excelize.NewFile()
		defer closeOutput(xlsx)

		var sheet, cell, val string
		var col, line int
		var nSheets int
		var idx, firstIdx int
		usedSheetNames := make(map[string]struct{}, len(files)) // Names already assigned to input files.
		for i, file := range files {
			csvReader, err := newCSVReaderByConfig(config, file)
			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk csv2xlsx: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}
			nSheets++

			csvReader.Read(ReadOption{
				FieldStr:      "1-",
				ShowRowNumber: config.ShowRowNumber,
			})

			if singleInput {
				sheet = "Sheet1"

				firstIdx, err = xlsx.GetSheetIndex(sheet)
				checkError(err)
			} else {
				sheet, _ = filepathTrimExtension(filepath.Base(file))
				sheet = uniqueSheetName(sheet, usedSheetNames)
				if nSheets == 1 {
					checkError(xlsx.SetSheetName("Sheet1", sheet))
				} else {
					idx, err = xlsx.NewSheet(sheet)
					checkError(err)

					if i == 0 {
						firstIdx = idx
					}
				}
			}

			if !config.NoHeaderRow && !config.NoOutHeader {
				checkError(xlsx.SetPanes(sheet, &excelize.Panes{
					Freeze:      true,
					Split:       false,
					XSplit:      0,
					YSplit:      1,
					TopLeftCell: "A2",
					ActivePane:  "bottomLeft",
				}))
			}

			line = 1
			handleHeaderRow := !config.NoHeaderRow
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if handleHeaderRow {
					handleHeaderRow = false
					if config.NoOutHeader {
						continue
					}
				}

				for col, val = range record.Selected {
					// Validate XLSX limits and convert the zero-based CSV column index.
					cell, err = excelize.CoordinatesToCellName(col+1, line)
					checkError(err)
					// ParseFloat also accepts text such as 1_11, inf and 0x1p4.
					var valFloat float64
					var numeric bool
					if formatNumbers {
						valFloat, numeric = xlsxNumber(val)
					}
					if numeric {
						err = xlsx.SetCellFloat(sheet, cell, valFloat, -1, 64)
					} else {
						// Excelize silently truncates strings beyond this UTF-16 limit.
						if len(val) > excelize.TotalCellChars && exceedsCellLimit(val) {
							checkError(fmt.Errorf("%s: cell %s exceeds the XLSX limit of %d UTF-16 code units", file, cell, excelize.TotalCellChars))
						}
						// Excelize 2.11.1 stores unescaped text in shared strings.
						// Use inline text for literal XLSX escapes to avoid decoding them.
						if escaped := escapeXLSXText(val); escaped != val {
							err = xlsx.SetCellDefault(sheet, cell, escaped)
						} else {
							err = xlsx.SetCellValue(sheet, cell, val)
						}
					}
					// A failed cell write must not produce a successful, incomplete workbook.
					checkError(err)
				}
				line++
			}

			if line > 1 {
				// Record the full rectangle even when the last cells contain empty strings.
				checkError(xlsx.SetSheetDimension(sheet, "A1:"+cell))
			}
			readerReport(&config, csvReader, file)
		}

		xlsx.SetActiveSheet(firstIdx)
		checkError(makeOutputParent(outFile, 0755))
		checkError(saveWorkbook(xlsx, outFile))
	},
}

func init() {
	RootCmd.AddCommand(csv2xlsxCmd)

	csv2xlsxCmd.Flags().BoolP("format-numbers", "f", false, `save numbers in numeric format, instead of text`)

}

const xmlForbidden = `[\x00-\x08\x0B\x0C\x0E-\x1F\x{FFFE}\x{FFFF}]`

// An encoded control also supplies a trailing underscore for a literal _xHHHH.
var xlsxEscape = regexp.MustCompile(`_x[0-9a-fA-F]{4}(_|` + xmlForbidden + `)|` + xmlForbidden)

// Escape each leading underscore, including the one shared by two
// overlapping sequences such as _x005F_x0041_.
func escapeXLSXText(s string) string {
	if !strings.Contains(s, "_x") && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 0xfffe || r == 0xffff }) < 0 {
		return s
	}
	var b strings.Builder
	for {
		match := xlsxEscape.FindStringIndex(s)
		if match == nil {
			break
		}
		b.WriteString(s[:match[0]])
		if s[match[0]] == '_' {
			b.WriteString("_x005F_")
			s = s[match[0]+1:]
		} else {
			// XML 1.0 cannot represent these characters directly.
			r, _ := utf8.DecodeRuneInString(s[match[0]:])
			fmt.Fprintf(&b, "_x%04X_", r)
			s = s[match[1]:]
		}
	}
	if b.Len() == 0 {
		return s
	}
	b.WriteString(s)
	return b.String()
}

// Count significant digits before conversion, ignoring the decimal point,
// exponent and insignificant zeros. ParseFloat can silently underflow to zero.
func xlsxNumber(value string) (float64, bool) {
	if !reDigitals.MatchString(value) {
		return 0, false
	}
	digits := 0
	for _, c := range value {
		if c == 'e' || c == 'E' {
			break
		}
		if c < '0' || c > '9' || (digits == 0 && c == '0') {
			continue
		}
		digits++
		if c != '0' && digits > 15 {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(value, 64)
	// Excel does not support subnormal numbers.
	return v, err == nil && (digits == 0 || v >= 0x1p-1022 || v <= -0x1p-1022)
}

// Supplementary characters occupy a surrogate pair in an XLSX string.
func exceedsCellLimit(value string) bool {
	units := 0
	for _, r := range value {
		units++
		if r > 0xffff {
			units++
		}
		if units > excelize.TotalCellChars {
			return true
		}
	}
	return false
}

// SaveAs discards file close errors. Keep the original extension for Excelize
// and check the final close before publishing the workbook.
func saveWorkbook(book *excelize.File, path string) error {
	if len(path) > excelize.MaxFilePathLength && len(utf16.Encode([]rune(path))) > excelize.MaxFilePathLength {
		return excelize.ErrMaxFilePathLength
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx", ".xlsm", ".xltx", ".xltm", ".xlam":
	default:
		return excelize.ErrWorkbookFileFormat
	}
	book.Path = path
	f, err := os.Create(outputPath(path))
	if err != nil {
		return err
	}
	return errors.Join(book.Write(f), f.Close())
}
