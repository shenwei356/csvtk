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
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/shenwei356/natsort"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"gonum.org/v1/gonum/stat/combin"
)

// combCmd represents the comb command
var combCmd = &cobra.Command{
	GroupID: "set",

	Use:     "comb",
	Aliases: []string{"combination"},
	Short:   "compute combinations of items in each row",
	Long: `compute combinations of items in each row

Rows may have different numbers of fields. Quoted fields may span multiple lines.
Empty fields and repeated items within each row are ignored.

With -n 0, a row with k distinct non-empty items yields 2^k - 1 output rows.
For example, 20 distinct non-empty items yield 1,048,575 output rows from one
input row.

For fixed sizes, an overflow while counting combinations causes an error
before any combinations from that row are written.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		sortItems := getFlagBool(cmd, "sort")
		sortItemsNatSort := getFlagBool(cmd, "nat-sort")
		number0 := getFlagNonNegativeInt(cmd, "number")
		ignoreCase := getFlagBool(cmd, "ignore-case")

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

		var item string
		var items []string
		var m map[string]interface{}
		var comb []int // Reused indices for the current combination.
		var result []string
		var n int
		var ok bool
		var i int
		var number int

		writeComb := func() {
			result = result[:0]
			for _, i = range comb {
				result = append(result, items[i])
			}

			if sortItems {
				sort.Strings(result)
			} else if sortItemsNatSort {
				natsort.Sort(result)
			}
			checkError(writer.Write(result))
		}

		items = make([]string, 1024)
		result = make([]string, 1024)
		m = make(map[string]interface{}, 1024)

		for _, file := range files {
			reader, err := newCSVReaderByConfig(config, file)
			if err != nil {
				checkError(fmt.Errorf("reading file %s: %s", file, err))
			}
			// Each record is an independent set and may contain a different number
			// of fields. The shared reader handles quoted newlines and closes inputs.
			reader.Reader.FieldsPerRecord = -1
			reader.Read(ReadOption{FieldStr: "1-"})
			n = 0
			for record := range reader.Ch {
				checkError(record.Err)
				if record.IsHeaderRow {
					continue
				}
				n++

				items = items[:0]
				for _, item = range record.All {
					if item == "" {
						continue
					}
					if ignoreCase {
						item = strings.ToLower(item)
					}
					if _, ok = m[item]; !ok {
						items = append(items, item)
						m[item] = struct{}{}
					}
				}

				if len(items) == 0 {
					continue
				}

				// Generate one combination at a time instead of retaining the entire set.
				if number0 == 0 {
					for comb = nextSubset(comb[:0], len(items)); len(comb) > 0; comb = nextSubset(comb, len(items)) {
						writeComb()
					}
				} else {
					number = min(number0, len(items))
					checkError(checkCombinationCount(len(items), number))
					generator := combin.NewCombinationGenerator(len(items), number)
					comb = slices.Grow(comb[:0], number)[:number]
					for generator.Next() {
						generator.Combination(comb)
						writeComb()
					}
				}

				for item = range m {
					delete(m, item)
				}
			}
			readerReport(&config, reader, file)
			if n == 0 {
				log.Warning("no input? or only one row? you may need switch on '-H' for single-line input")
			}
		}
	},
}

// Gonum's Binomial multiplies before dividing. Even a representable count
// can overflow at that intermediate step and silently truncate the iterator.
func checkCombinationCount(n, k int) error {
	size := k
	k = min(k, n-k)
	count := 1
	for i := 1; i <= k; i++ {
		factor := n - k + i
		if count > math.MaxInt/factor {
			return fmt.Errorf("combination count overflow for %d items and size %d", n, size)
		}
		count = count * factor / i
	}
	return nil
}

// nextSubset replaces the ascending indices in subset with the next non-empty
// subset of n items, and returns an empty slice after the last one. Subsets are
// ordered like binary numbers in which bit i stands for item i, so all subsets
// of the first k items come before any subset with item k.
func nextSubset(subset []int, n int) []int {
	// Count the consecutive set bits starting at bit 0. Their indices form
	// the prefix [0, 1, ..., low-1], so low is the first unset bit.
	low := 0
	for low < len(subset) && subset[low] == low {
		low++
	}
	if low == n {
		// All n bits are set. Adding one would exceed the available bits.
		return subset[:0]
	}
	if low == 0 {
		// Bit 0 is unset, so adding one sets it without a carry.
		return slices.Insert(subset, 0, 0)
	}
	// Reuse the last slot in the prefix for the newly set bit, then remove
	// the other low bits. For example, [0, 1, 3] -> [0, 2, 3] -> [2, 3].
	subset[low-1] = low
	return slices.Delete(subset, 0, low-1)
}

func init() {
	RootCmd.AddCommand(combCmd)

	combCmd.Flags().BoolP("sort", "s", false, `sort items in a combination`)
	combCmd.Flags().BoolP("nat-sort", "S", false, `sort items in natural order`)
	combCmd.Flags().IntP("number", "n", 2, `number of items in a combination, or 0 for all non-empty combinations`)
	combCmd.Flags().BoolP("ignore-case", "i", false, "ignore case")
}
