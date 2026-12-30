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
	"math"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/shenwei356/stable"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// prettyCmd represents the pretty command
var prettyCmd = &cobra.Command{
	GroupID: "format",

	Use:   "pretty",
	Short: "convert CSV to a readable aligned table",
	Long: `convert CSV to a readable aligned table

How to:
  1. The first -n/--buf-rows rows are read to check the minimum and maximum widths
     of each column.

     You can also set the global or column-specific (the number of values must
     equal the number of columns) thresholds via -w/--min-width and -W/--max-width.

     1a. Line breaks in headers and data cells are preserved by default.
         Use --flatten to replace them with spaces. Headers and data cells
         are wrapped (default) or clipped (--clip) to the maximum width.
         Usually, the text is wrapped at spaces (-x/--wrap-delimiter). But if one
         word is longer than the -W/--max-width, it will be split.
     1b. Text is aligned left (default), center (-m/--align-center)
         or right (-r/--align-right). Users can specify columns with column names,
         field indexes or ranges.
        Examples:
          -m A,B       # columns A and B
          -m 1,2       # 1st and 2nd columns
          -m -1        # the last column (unlike unselecting in other commands)
          -m 1,3-5     # 1st, from 3rd to 5th column
          -m 1-        # 1st and later columns (all columns)
          -m -3-       # the last 3 columns
          -m -3--2     # the 2nd and 3rd to last columns
          -m 1- -r -1  # all columns are center-aligned, except the last column
                       # which is right-aligned. -r overrides -m.

  2. Remaining rows are read and output immediately, one by one, until the end.

Styles:

  Some preset styles are provided (-S/--style).

    default:

        id   size
        --   ----
        1    Huge
        2    Tiny

    plain:

        id   size
        1    Huge
        2    Tiny

    simple:

        -----------
         id   size
        -----------
         1    Huge
         2    Tiny
        -----------

    3line:

        ━━━━━━━━━━━
         id   size
        ───────────
         1    Huge
         2    Tiny
        ━━━━━━━━━━━

    grid:

        +----+------+
        | id | size |
        +====+======+
        | 1  | Huge |
        +----+------+
        | 2  | Tiny |
        +----+------+

    light:

        ┌----┬------┐
        | id | size |
        ├====┼======┤
        | 1  | Huge |
        ├----┼------┤
        | 2  | Tiny |
        └----┴------┘

    regular:

        ┌────┬──────┐
        │ id │ size │
        ├────┼──────┤
        │ 1  │ Huge │
        ├────┼──────┤
        │ 2  │ Tiny │
        └────┴──────┘

    round:

        ╭────┬──────╮
        │ id │ size │
        ├────┼──────┤
        │ 1  │ Huge │
        ├────┼──────┤
        │ 2  │ Tiny │
        ╰────┴──────╯

    bold:

        ┏━━━━┳━━━━━━┓
        ┃ id ┃ size ┃
        ┣━━━━╋━━━━━━┫
        ┃ 1  ┃ Huge ┃
        ┣━━━━╋━━━━━━┫
        ┃ 2  ┃ Tiny ┃
        ┗━━━━┻━━━━━━┛

    double:

        ╔════╦══════╗
        ║ id ║ size ║
        ╠════╬══════╣
        ║ 1  ║ Huge ║
        ╠════╬══════╣
        ║ 2  ║ Tiny ║
        ╚════╩══════╝

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		alignRights := getFlagStringSlice(cmd, "align-right")
		alignCenters := getFlagStringSlice(cmd, "align-center")
		separator := getFlagString(cmd, "separator")
		minWidths := getFlagStringSliceAsInts(cmd, "min-width")
		maxWidths := getFlagStringSliceAsInts(cmd, "max-width")
		bufRows := getFlagNonNegativeInt(cmd, "buf-rows")
		style := getFlagString(cmd, "style")
		flatten := getFlagBool(cmd, "flatten")
		clip := getFlagBool(cmd, "clip")
		clipMark := getFlagString(cmd, "clip-mark")
		wrapDelimiter := getFlagRune(cmd, "wrap-delimiter")

		if wrapDelimiter == 0 {
			checkError(fmt.Errorf("the value of flag -x/--wrap-delimiter should be a single Unicode character"))
		}

		outfh, err := xopen.Wopen(config.OutFile)
		checkError(err)
		defer closeOutput(outfh)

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

		csvReader.Read(ReadOption{
			FieldStr:      "1-",
			ShowRowNumber: config.ShowRowNumber,
		})

		styles := map[string]*stable.TableStyle{
			"default": &stable.TableStyle{
				Name:            "default",
				LineBelowHeader: stable.LineStyle{Begin: "", Hline: "-", Sep: separator, End: ""},

				HeaderRow: stable.RowStyle{Begin: "", Sep: separator, End: ""},
				DataRow:   stable.RowStyle{Begin: "", Sep: separator, End: ""},
				Padding:   "",
			},
			"plain":   stable.StylePlain,
			"simple":  stable.StyleSimple,
			"3line":   stable.StyleThreeLine,
			"grid":    stable.StyleGrid,
			"light":   stable.StyleLight,
			"regular": stable.StyleRegular,
			"round":   stable.StyleRound,
			"bold":    stable.StyleBold,
			"double":  stable.StyleDouble,
		}

		if style == "" {
			style = "default"
		}

		tbl := stable.New().LimitHeaderWidth()
		if !flatten {
			tbl.Multiline()
		}

		_, err = tbl.WrapDelimiter(wrapDelimiter)
		checkError(err)

		if _style, ok := styles[strings.ToLower(style)]; ok {
			tbl.Style(_style)
		} else {
			checkError(fmt.Errorf("style not available: %s. available values: default, plain, simple, 3line, grid, light, round, regular, bold, double", style))
		}

		if len(minWidths) == 1 {
			tbl.MinWidth(minWidths[0])
		}
		if len(maxWidths) == 1 {
			tbl.MaxWidth(maxWidths[0])
		}

		if clip {
			tbl.ClipCell(clipMark)
		}

		_bufRow := uint(bufRows)
		if bufRows == 0 {
			_bufRow = math.MaxUint
		}

		tbl.Writer(outfh, _bufRow)

		checkFirstLine := true
		var hasHeaderRow bool
		var header []stable.Column
		var negativeField = regexp.MustCompile(`^(-\d+)$`)
		for record := range csvReader.Ch {
			if record.Err != nil {
				checkError(record.Err)
			}

			if checkFirstLine {
				checkFirstLine = false

				ncols := len(record.All)

				if len(minWidths) > 1 && len(minWidths) != ncols {
					checkError(fmt.Errorf("the number of values from --min-width (%d) need equal to the number of columns (%d)", len(minWidths), ncols))
				}
				if len(maxWidths) > 1 && len(maxWidths) != ncols {
					checkError(fmt.Errorf("the number of values from --max-width (%d) need equal to the number of columns (%d)", len(maxWidths), ncols))
				}

				if config.ShowRowNumber {
					ncols++
				}
				header = make([]stable.Column, ncols)

				var i, w int

				if len(minWidths) > 1 {
					for i, w = range minWidths {
						if config.ShowRowNumber {
							i++
						}
						header[i].MinWidth = w
					}
				}
				if len(maxWidths) > 1 {
					for i, w = range maxWidths {
						if config.ShowRowNumber {
							i++
						}
						header[i].MaxWidth = w
					}
				}

				// the fields is 1-based
				colnames2fileds := make(map[string][]int, ncols)

				var col string
				var ok bool
				if !config.NoHeaderRow || record.IsHeaderRow {
					hasHeaderRow = true
					for i, col = range record.All {
						if _, ok = colnames2fileds[col]; !ok {
							colnames2fileds[col] = []int{i + 1}
						} else {
							colnames2fileds[col] = append(colnames2fileds[col], i+1)
						}
					}

					for i, col = range record.Selected {
						// stable applies its default character conversions to data cells.
						if flatten {
							col = strings.ReplaceAll(strings.ReplaceAll(col, "\r", ""), "\n", " ")
						}
						header[i].Header = col
					}
				}

				for i = range record.All {
					col = strconv.Itoa(i + 1)
					if _, ok = colnames2fileds[col]; !ok {
						colnames2fileds[col] = []int{i + 1}
					} else {
						colnames2fileds[col] = append(colnames2fileds[col], i+1)
					}
				}

				var _range []int

				for _, col = range alignCenters {
					if negativeField.MatchString(col) { // negatvie field
						found := negativeField.FindAllStringSubmatch(col, -1)
						f, _ := strconv.Atoi(found[0][1])
						_range = []int{len(record.All) + 1 + f}
					} else if reIntegerRange.MatchString(col) { // field range
						_range = fieldRange(len(record.All), col)
					} else { // colname
						_range = colnames2fileds[col]
					}
					for _, i = range _range {
						if i < 1 || i > len(record.All) {
							checkError(fmt.Errorf("alignment field %q is out of range for %d columns", col, len(record.All)))
						}
						if config.ShowRowNumber {
							i++
						}
						header[i-1].Align = stable.AlignCenter
					}
				}

				for _, col = range alignRights {
					if negativeField.MatchString(col) { // negatvie field
						found := negativeField.FindAllStringSubmatch(col, -1)
						f, _ := strconv.Atoi(found[0][1])
						_range = []int{len(record.All) + 1 + f}
					} else if reIntegerRange.MatchString(col) { // field range
						_range = fieldRange(len(record.All), col)
					} else { // colname
						_range = colnames2fileds[col]
					}
					for _, i = range _range {
						if i < 1 || i > len(record.All) {
							checkError(fmt.Errorf("alignment field %q is out of range for %d columns", col, len(record.All)))
						}
						if config.ShowRowNumber {
							i++
						}
						header[i-1].Align = stable.AlignRight
					}
				}

				// Keep column formatting while suppressing header text and its separator.
				if config.NoOutHeader {
					for i := range header {
						header[i].Header = ""
					}
				}
				tbl.HeaderWithFormat(header)

				if !hasHeaderRow {
					tbl.AddRowStringSlice(record.Selected)
				}
				config.flushOutput(outfh)

				continue
			}

			tbl.AddRowStringSlice(record.Selected)
			config.flushOutput(outfh)
		}
		tbl.Flush()

		readerReport(&config, csvReader, file)
	},
}

func init() {
	RootCmd.AddCommand(prettyCmd)
	prettyCmd.Flags().StringP("separator", "s", "   ", "field/column separator")
	prettyCmd.Flags().StringSliceP("align-right", "r", []string{}, `align right for selected columns (field index/range or column name, type "csvtk pretty -h" for examples)`)
	prettyCmd.Flags().StringSliceP("align-center", "m", []string{}, `align center for selected columns (field index/range or column name, type "csvtk pretty -h" for examples)`)
	prettyCmd.Flags().StringSliceP("min-width", "w", []string{}, "min width, multiple values (min widths for each column, 0 for no limit) should be separated by commas. E.g., -w 0,10,10 limits the min widths of 2nd and 3rd columns")
	prettyCmd.Flags().StringSliceP("max-width", "W", []string{}, "max width, multiple values (max widths for each column, 0 for no limit) should be separated by commas. E.g., -W 40,20,0 limits the max widths of 1st and 2nd columns")

	prettyCmd.Flags().StringP("wrap-delimiter", "x", " ", "delimiter for wrapping cells (one Unicode character)")
	prettyCmd.Flags().IntP("buf-rows", "n", 1024, "the number of rows to determine the min and max widths (0 for all rows)")
	prettyCmd.Flags().StringP("style", "S", "", "output style. available values: default, plain, simple, 3line, grid, light, round, regular, bold, double. check https://github.com/shenwei356/stable")
	prettyCmd.Flags().Bool("flatten", false, "replace line breaks in headers and data cells with spaces")
	prettyCmd.Flags().BoolP("clip", "", false, "clip longer cells instead of wrapping")
	prettyCmd.Flags().StringP("clip-mark", "", "...", "clip mark")
}
