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
)

// fixCmd represents the pretty command
var fixCmd = &cobra.Command{
	GroupID: "edit",

	Use:   "fix",
	Short: "fix CSV/TSV with different numbers of columns in rows",
	Long: `fix CSV/TSV with different numbers of columns in rows

How to:
  1. The first -n/--buf-rows rows are read to check the maximum number of columns.
     The default value 0 means all rows will be read.
     With a positive value, only these initial rows are buffered.
  2. Buffered and remaining rows with fewer columns are padded with the value
     of --na (empty by default) before output.
  3. An error will be reported if the number of columns of any remaining row
     is larger than the maximum number of columns.
  4. With -Y, a single field in the first accepted record enables blank-line
     preservation. Later wider rows do not change this decision.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		bufRows := getFlagNonNegativeInt(cmd, "buf-rows")
		na := getFlagString(cmd, "na")

		var buf [][]string
		var readAll bool
		if bufRows > 0 {
			buf = make([][]string, 0, bufRows)
		} else {
			readAll = true
			buf = make([][]string, 0, 1024)
		}

		outfh, err := xopen.Wopen(config.OutFile)
		checkError(err)
		defer closeOutput(outfh)

		outOpt := config.csvOutputOptions()

		writer := newCSVOutputWriter(outfh, outOpt)
		if config.OutTabs || config.Tabs {
			if config.OutDelimiter == ',' { // default value, no other value given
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

		// Retain the header during width inference, suppressing it only at output.
		skipHeader := config.NoOutHeader && !config.NoHeaderRow
		writeRow := func(row []string) {
			if skipHeader {
				skipHeader = false
				return
			}
			checkError(writer.Write(row))
		}

		file := files[0]

		csvReader, err := newCSVReaderByConfig(config, file)

		if err != nil {
			if err == xopen.ErrNoContent {
				if config.Verbose {
					log.Warningf("csvtk pretty: skipping empty input file: %s", file)
				}
				return
			}
			checkError(err)
		}

		// very important.
		// If FieldsPerRecord is negative, no check is made and
		// records may have a variable number of fields.
		csvReader.Reader.FieldsPerRecord = -1

		csvReader.Read(ReadOption{
			FieldStr: "1-",
		})

		var n int // number of loaded rows
		var maxN int
		var checkedMaxNcols bool
		var row []string
		var ncol int
		var empty []string
		var i int
		for record := range csvReader.Ch {
			if record.Err != nil {
				checkError(record.Err)
			}

			n++

			if readAll {
				buf = append(buf, record.All)
				continue
			}

			if !checkedMaxNcols {
				buf = append(buf, record.All)
				if n == bufRows {
					maxN = maxNcols(buf)
					if config.Verbose {
						log.Infof("the maximum number of columns in first %d rows: %d", bufRows, maxN)
					}
					checkedMaxNcols = true
					empty = make([]string, maxN)
					// Use the configured fill value for buffered and remaining rows.
					for i = range empty {
						empty[i] = na
					}

					for _, row = range buf {
						ncol = len(row)
						if ncol < maxN {
							row = append(row, empty[0:maxN-ncol]...)
						}
						writeRow(row)
					}
					// Later rows are written directly; release the sampled records.
					buf = nil
				}

				continue
			}

			ncol = len(record.All)
			if ncol > maxN {
				checkError(fmt.Errorf("line %d: the number of columns is larger than %d, please increase the value of -n/--buf-rows (%d)", n, maxN, bufRows))
			} else if ncol < maxN {
				record.All = append(record.All, empty[0:maxN-ncol]...)
			}
			writeRow(record.All)
		}

		if readAll || !checkedMaxNcols {
			maxN = maxNcols(buf)
			empty = make([]string, maxN)
			for i = range empty {
				empty[i] = na
			}

			if config.Verbose {
				log.Infof("the maximum number of columns in all %d rows: %d", len(buf), maxN)
			}

			for _, row = range buf {
				ncol = len(row)
				if ncol < maxN {
					row = append(row, empty[0:maxN-ncol]...)
				}
				writeRow(row)
			}
		}

		readerReport(&config, csvReader, file)
	},
}

func maxNcols(buf [][]string) int {
	maxN := 0
	var ncol int
	for _, row := range buf {
		ncol = len(row)
		if ncol > maxN {
			maxN = ncol
		}
	}
	return maxN
}

func init() {
	RootCmd.AddCommand(fixCmd)

	fixCmd.Flags().IntP("buf-rows", "n", 0, "the number of rows to determine the maximum number of columns. 0 for all rows.")
	fixCmd.Flags().StringP("na", "", "", "content for filling missing (NA) data")
}
