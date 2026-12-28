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
	"slices"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// interRow holds the first file's selected fields and the current input's match state.
type interRow struct {
	key    string
	fields []string
	seen   bool
}

// interCmd represents the inter command
var interCmd = &cobra.Command{
	GroupID: "set",

	Use:   "inter",
	Short: "intersection of multiple files",
	Long: `intersection of multiple files

Attention:

  1. Fields in all files should be the same.
     If not, extract them to another file using "csvtk cut".
  2. An input without data rows makes the intersection empty; no output is written.
  3. Each key is output once, in the order it first appears in the first file.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		fieldStr := getFlagString(cmd, "fields")
		if fieldStr == "" {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}

		ignoreCase := getFlagBool(cmd, "ignore-case")

		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")

		outfh, err := xopen.Wopen(config.OutFile)
		checkError(err)
		defer closeOutput(outfh)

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

		rowIndex := make(map[string]int, 10000)
		var rows []interRow // Candidates in first-file order.
		var selectedColnames []string
		var hasHeaderLine bool

		for i, file := range files {
			firstFile := i == 0
			csvReader, err := newCSVReaderByConfig(config, file)

			if err != nil {
				if err == xopen.ErrNoContent {
					// The intersection with an empty set is empty, regardless of file order.
					return
				}
				checkError(err)
			}

			csvReader.Read(ReadOption{
				FieldStr:    fieldStr,
				FuzzyFields: fuzzyFields,

				DoNotAllowDuplicatedColumnName: true,
			})

			checkFirstLine := true
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if checkFirstLine {
					checkFirstLine = false

					if !config.NoHeaderRow || record.IsHeaderRow { // do not replace head line
						if firstFile { // use colname of the first file
							selectedColnames = record.Selected
						}
						hasHeaderLine = true

						continue
					}
				}

				key := encodeFields(record.Selected, ignoreCase)
				index, exists := rowIndex[key]

				if firstFile {
					if exists {
						// Keep the key's position and the last occurrence's fields.
						rows[index].fields = record.Selected
					} else {
						rowIndex[key] = len(rows)
						rows = append(rows, interRow{key: key, fields: record.Selected})
					}
					continue
				}

				if exists {
					rows[index].seen = true
				}

			}

			readerReport(&config, csvReader, file)

			if firstFile {
				if len(rows) == 0 {
					return // Includes header-only, blank-only, and comment-only inputs.
				}
				continue
			}

			// Compact in place to preserve order and release rejected fields.
			kept := 0
			for index, row := range rows {
				if !row.seen {
					delete(rowIndex, row.key)
					continue
				}
				row.seen = false
				rows[kept] = row
				if kept != index {
					rowIndex[row.key] = kept
				}
				kept++
			}
			if kept == 0 {
				return
			}
			clear(rows[kept:])
			rows = rows[:kept]

			// Drop oversized backing storage before reading more inputs.
			if i < len(files)-1 && kept <= cap(rows)/4 {
				rows = slices.Clone(rows)
				rowIndex = make(map[string]int, kept)
				for index, row := range rows {
					rowIndex[row.key] = index
				}
			}
		}

		if hasHeaderLine && !config.NoOutHeader {
			checkError(writer.Write(selectedColnames))
		}
		for _, row := range rows {
			checkError(writer.Write(row.fields))
		}

	},
}

func init() {
	RootCmd.AddCommand(interCmd)
	interCmd.Flags().StringP("fields", "f", "1", `select these fields as the key. e.g., -f 1,2 or -f columnA,columnB`)
	interCmd.Flags().BoolP("ignore-case", "i", false, `ignore case`)
	interCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
}
