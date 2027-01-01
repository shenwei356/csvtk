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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// Keep occurrence numbers separate from literal names such as x_1.
type concatColumn struct {
	name       string
	occurrence int
}

// concatCmd represents the concat command
var concatCmd = &cobra.Command{
	GroupID: "set",

	Use:   "concat",
	Short: "concatenate CSV/TSV files by rows",
	Long: `concatenate CSV/TSV files by rows

If there's only one input file, it will be output directly.

With --original-file, append an original_file column containing the basename
of each input file. Standard input is labeled "-".

If multiple input files are provided, the second and subsequent files will be
concatenated to the first one by rows. Only columns matching those of the
first file are kept.
Rows are streamed after the column mapping is established. Repeated names
match by occurrence, so the second x matches the second x, never x_1.
With -i, case is ignored when counting occurrences.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		ignoreCase := getFlagBool(cmd, "ignore-case")
		keepUnmatched := getFlagBool(cmd, "keep-unmatched")
		UnmatchedRepl := getFlagString(cmd, "unmatched-repl")
		printLineNumber := config.ShowRowNumber
		originalFile := getFlagBool(cmd, "original-file")

		writer := commandCSVWriter{config: config}
		defer writer.close()

		// -----------------------------------------------------------------------------

		if len(files) == 1 {
			file := files[0]
			csvReader, err := newCSVReaderByConfig(config, file)

			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk concat: skipping empty input file: %s", file)
					}
					return
				}
				checkError(err)
			}

			csvReader.Read(ReadOption{FieldStr: "1-", SkipSelected: true})

			isHeaderLine := !config.NoHeaderRow
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if isHeaderLine {
					isHeaderLine = false
					if originalFile {
						for _, col := range record.All {
							if strings.EqualFold(col, "original_file") {
								checkError(fmt.Errorf("input already has an original_file column: %s", file))
							}
						}
					}
					if config.NoOutHeader {
						continue
					}
					if printLineNumber {
						unshift(&record.All, "row")
					}
					if originalFile {
						record.All = append(record.All, "original_file")
					}
				} else {
					if printLineNumber {
						unshift(&record.All, strconv.Itoa(record.Row))
					}
					if originalFile {
						record.All = append(record.All, filepath.Base(file))
					}
				}

				checkError(writer.Write(record.All))
			}

			readerReport(&config, csvReader, file)
			return
		}

		// -----------------------------------------------------------------------------

		var columns []concatColumn // Output column keys, fixed by the first nonempty input.
		var row []string
		var rowNumber int
		for _, file := range files {
			csvReader, err := newCSVReaderByConfig(config, file)
			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk concat: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}
			csvReader.Read(ReadOption{SkipSelected: true, FieldStr: "1-"})

			var indexes []int // Output column to input position; -1 means unmatched.
			var keepFile bool
			firstRecord := true
			for record := range csvReader.Ch {
				checkError(record.Err)
				if firstRecord {
					firstRecord = false
					header := record.All
					if config.NoHeaderRow {
						header = make([]string, len(record.All))
						for i := range header {
							header[i] = strconv.Itoa(i + 1)
						}
					}
					names := make([]concatColumn, len(header))
					positions := make(map[concatColumn]int, len(header))
					counts := make(map[string]int, len(header))
					for i, name := range header {
						if ignoreCase {
							name = strings.ToLower(name)
						}
						counts[name]++
						names[i] = concatColumn{name, counts[name]}
						positions[names[i]] = i
					}
					if columns == nil {
						columns = names
						outHeader := make([]string, 0, len(columns)+2)
						if printLineNumber {
							outHeader = append(outHeader, "row")
						}
						for _, name := range header {
							if originalFile && !config.NoHeaderRow && strings.EqualFold(name, "original_file") {
								checkError(fmt.Errorf("input already has an original_file column: %s", file))
							}
							outHeader = append(outHeader, name)
						}
						if originalFile {
							outHeader = append(outHeader, "original_file")
						}
						row = make([]string, len(outHeader))
						if !config.NoHeaderRow && !config.NoOutHeader {
							checkError(writer.Write(outHeader))
						}
					}

					indexes = make([]int, len(columns))
					keepFile = keepUnmatched
					for i, col := range columns {
						if index, ok := positions[col]; ok {
							indexes[i] = index
							keepFile = true
						} else {
							indexes[i] = -1
						}
					}
					if !config.NoHeaderRow {
						continue
					}
				}
				// Drain skipped files too, so input errors and reader cleanup are preserved.
				if !keepFile {
					continue
				}
				rowNumber++
				offset := 0
				if printLineNumber {
					row[0] = strconv.Itoa(rowNumber)
					offset = 1
				}
				for i, index := range indexes {
					if index < 0 {
						row[offset+i] = UnmatchedRepl
					} else {
						row[offset+i] = record.All[index]
					}
				}
				if originalFile {
					row[len(row)-1] = filepath.Base(file)
				}
				checkError(writer.Write(row))
			}
			readerReport(&config, csvReader, file)
		}
		if columns == nil && config.Verbose {
			log.Warningf("csvtk concat: no input data")
		}

	},
}

func init() {
	RootCmd.AddCommand(concatCmd)

	concatCmd.Flags().BoolP("ignore-case", "i", false, `ignore case (column name)`)
	concatCmd.Flags().BoolP("keep-unmatched", "k", false, `keep blanks even if no data from a file matches`)
	concatCmd.Flags().StringP("unmatched-repl", "u", "", "replacement for unmatched data")
	concatCmd.Flags().Bool("original-file", false, "append an original_file column with each input file's basename")
}
