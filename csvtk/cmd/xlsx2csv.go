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
	"runtime"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"github.com/xuri/excelize/v2"
)

// xlsx2csvCmd represents the seq command
var xlsx2csvCmd = &cobra.Command{
	GroupID: "format",

	Use:   "xlsx2csv",
	Short: "convert XLSX to CSV format",
	Long: `convert XLSX to CSV format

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

		outfh, err := xopen.Wopen(config.OutFile)
		checkError(err)
		defer closeOutput(outfh)

		xlsx, err := excelize.OpenFile(files[0])
		checkError(err)

		// Sheet IDs in the workbook do not follow the order once sheets are deleted or moved.
		sheets := xlsx.GetSheetList()

		if listSheets {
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
			checkError(xlsx.Close())
			return
		}

		if sheetName == "" {
			if sheetIndex > len(sheets) {
				checkError(fmt.Errorf(`%dth sheet does not exist in file: %s`, sheetIndex, files[0]))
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
				checkError(fmt.Errorf(`Sheet '%s' does not exist in file: %s`, sheetName, files[0]))
			}
		}

		outOpt := config.csvOutputOptions()

		writer := newCSVOutputWriter(outfh, outOpt)
		if config.OutTabs || config.Tabs {
			if config.OutDelimiter == ',' {
				writer.Comma = '\t'
			} else {
				writer.Comma = config.OutDelimiter
			}
		} else {
			writer.Comma = config.OutDelimiter
		}
		defer func() {
			writer.Flush()
			checkError(writer.Error())
		}()

		rows, err := xlsx.GetRows(sheetName, excelize.Options{RawCellValue: true})
		checkError(err)

		var nColsMax int = -1
		var nCols int
		for _, row := range rows {
			nCols = len(row)
			if nColsMax < nCols {
				nColsMax = nCols
			}
		}
		if nColsMax < 0 {
			nColsMax = 0
		}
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
		checkError(xlsx.Close())

		if config.IgnoreEmptyRow {
			if config.Verbose {
				log.Warningf("file '%s': %d empty rows ignored", files[0], numEmptyRows)
			}
		}
	},
}

func init() {
	RootCmd.AddCommand(xlsx2csvCmd)

	xlsx2csvCmd.Flags().StringP("sheet-name", "n", "", "sheet to retrieve")
	xlsx2csvCmd.Flags().BoolP("list-sheets", "a", false, "list all sheets")
	xlsx2csvCmd.Flags().IntP("sheet-index", "i", 1, "Nth sheet to retrieve")
}
