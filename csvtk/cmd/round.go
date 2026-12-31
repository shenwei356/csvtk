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
	"strings"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// roundCmd represents the round command
var roundCmd = &cobra.Command{
	GroupID: "edit",

	Use:   "round",
	Short: "round floats to n decimal places",
	Long: `round floats to n decimal places

Scientific notation is preserved; -n rounds the mantissa.
Decimal ties round to the nearest even digit (0.125 becomes 0.12,
and 0.135 becomes 0.14 with -n 2).

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		decimalWidth := getFlagNonNegativeInt(cmd, "decimal-width")
		// Keep the precision limit of the previous fmt-based path.
		const maxDecimalWidth = 1_000_000
		if decimalWidth > maxDecimalWidth {
			checkError(fmt.Errorf("--decimal-width must be at most %d", maxDecimalWidth))
		}

		allFields := getFlagBool(cmd, "all-fields")

		fieldStr := getFlagString(cmd, "fields")
		if fieldStr == "" {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}
		if allFields {
			fieldStr = "1-"
		}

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

		for _, file := range files {
			csvReader, err := newCSVReaderByConfig(config, file)

			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk round: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}

			csvReader.Read(ReadOption{
				FieldStr:    fieldStr,
				FuzzyFields: fuzzyFields,
			})

			checkFirstLine := true
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if checkFirstLine {
					checkFirstLine = false

					if !config.NoHeaderRow || record.IsHeaderRow { // do not replace head line
						if config.NoOutHeader {
							continue
						}
						checkError(writer.Write(record.All))
						continue
					}
				}

				for _, f := range record.Fields {
					if found := reDigitalsCapt.FindStringSubmatch(record.All[f-1]); found != nil {
						record.All[f-1] = roundDecimal(found[1], found[2], decimalWidth)
					}
				}
				checkError(writer.Write(record.All))
			}

			readerReport(&config, csvReader, file)
		}
	},
}

// roundDecimal rounds a validated mantissa directly so its spelling cannot
// change the rounding decision. The reserved leading zero absorbs a carry.
func roundDecimal(mantissa, exponent string, width int) string {
	negative := mantissa[0] == '-'
	whole, fraction, _ := strings.Cut(strings.TrimLeft(mantissa, "+-"), ".")
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}

	buf := make([]byte, 0, 3+len(whole)+width+len(exponent))
	buf = append(buf, '0')
	buf = append(buf, whole...)
	if width > 0 {
		buf = append(buf, '.')
		buf = append(buf, fraction[:min(width, len(fraction))]...)
		for i := len(fraction); i < width; i++ {
			buf = append(buf, '0')
		}
	}
	if len(fraction) > width {
		last := len(buf) - 1
		next := fraction[width]
		if next > '5' || (next == '5' && (buf[last]%2 != 0 || strings.Trim(fraction[width+1:], "0") != "")) {
			for i := last; i >= 0; i-- {
				if buf[i] == '.' {
					continue
				}
				if buf[i] != '9' {
					buf[i]++
					break
				}
				buf[i] = '0'
			}
		}
	}
	if buf[0] == '0' {
		if negative {
			buf[0] = '-'
		} else {
			buf = buf[1:]
		}
	} else if negative {
		buf = append([]byte{'-'}, buf...)
	}
	return string(append(buf, exponent...))
}

func init() {
	RootCmd.AddCommand(roundCmd)
	roundCmd.Flags().StringP("fields", "f", "1", `select only these fields. e.g., -f 1,2 or -f columnA,columnB`)
	roundCmd.Flags().BoolP("all-fields", "a", false, "all fields, overrides -f/--fields")
	roundCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
	roundCmd.Flags().IntP("decimal-width", "n", 2, "limit floats to N decimal places")

}
