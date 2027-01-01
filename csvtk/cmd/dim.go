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
	"runtime"

	"github.com/shenwei356/stable"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// dimCmd represents the stat command
var dimCmd = &cobra.Command{
	GroupID: "info",

	Use:     "dim",
	Aliases: []string{"size", "stats", "stat"},
	Short:   "dimensions of a CSV file",
	Long: `dimensions of a CSV file

With --cols, only the first record of each input is inspected.
Inputs without records have zero rows and columns. --cols and --rows are mutually exclusive.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		tabular := getFlagBool(cmd, "tabular")
		cols := getFlagBool(cmd, "cols")
		var maxRecords uint64
		if cols {
			maxRecords = 1 // Column counts only need the first record.
		}
		rows := getFlagBool(cmd, "rows")
		noFiles := getFlagBool(cmd, "no-files")

		outfh := &textOutput{path: config.OutFile}
		defer closeOutput(outfh)

		var tbl *stable.Table
		style := &stable.TableStyle{
			Name: "plain",

			HeaderRow: stable.RowStyle{Begin: "", Sep: "  ", End: ""},
			DataRow:   stable.RowStyle{Begin: "", Sep: "  ", End: ""},
			Padding:   "",
		}
		if tabular && !rows && !cols {
			if !noFiles {
				checkWriteString(outfh, "file\t")
			}
			checkWriteString(outfh, "num_cols\tnum_rows\n")
			config.flushOutput(outfh)
		} else if !rows && !cols {
			tbl = stable.New()
			_, err := tbl.HeaderWithFormat([]stable.Column{
				{Header: "file"},
				{Header: "num_cols", Align: stable.AlignRight, HumanizeNumbers: true},
				{Header: "num_rows", Align: stable.AlignRight, HumanizeNumbers: true},
			})
			checkError(err)
		}

		for _, file := range files {
			var numCols, numRows int

			// Empty, comment-only and fully skipped inputs all have zero dimensions.
			reader, err := newCSVReaderByConfig(config, file)
			if err != xopen.ErrNoContent {
				checkError(err)
				reader.Read(ReadOption{FieldStr: "1-", MaxRecords: maxRecords, SkipSelected: true})
				for record := range reader.Ch {
					checkError(record.Err)
					numCols, numRows = len(record.All), record.Row
				}
				readerReport(&config, reader, file)
			}
			if tbl != nil {
				checkError(tbl.AddRow([]interface{}{file, numCols, numRows}))
				continue
			}
			if !noFiles {
				checkFprintf(outfh, "%s\t", file)
			}
			switch {
			case cols:
				checkFprintf(outfh, "%d\n", numCols)
			case rows:
				checkFprintf(outfh, "%d\n", numRows)
			default:
				checkFprintf(outfh, "%d\t%d\n", numCols, numRows)
			}
			config.flushOutput(outfh)
		}

		if tbl != nil {
			_, err := outfh.Write(tbl.Render(style))
			checkError(err)
		}
	},
}

func init() {
	dimCmd.Flags().BoolP("tabular", "", false, `output in machine-friendly tabular format`)
	dimCmd.Flags().BoolP("cols", "", false, `only print the number of columns (or use "csvtk ncol")`)
	dimCmd.Flags().BoolP("rows", "", false, `only print the number of rows (or use "csvtk nrow")`)
	dimCmd.Flags().BoolP("no-files", "n", false, "do not print file names (with --cols, --rows or --tabular)")

	dimCmd.MarkFlagsMutuallyExclusive("cols", "rows")
	RootCmd.AddCommand(dimCmd)

}
