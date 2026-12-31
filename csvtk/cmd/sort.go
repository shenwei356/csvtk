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
	"cmp"
	"fmt"
	"math"
	"math/big"
	"runtime"
	"strconv"
	"strings"

	"github.com/pkg/errors"
	"github.com/shenwei356/util/stringutil"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"github.com/twotwotwo/sorts"
)

// sortCmd represents the sort command
var sortCmd = &cobra.Command{
	GroupID: "order",

	Use:   "sort",
	Short: "sort by selected fields",
	Long: `sort by selected fields

Field types:
  - Column name                  : -k name
  - Nth field                    : -k 1
  - field range:
     - All fields                : -k 1-
     - From 3rd to 5th column    : -k 3-5
     - Fields except for the 4th : -k -4
     - Fields except for 3rd-5th : -k -3--5
     - Fields before the 3rd     : -k -3-

Sort types:
  - Default: alphabetical order  : -k 1-
  - n      : numeric order       : -k 1:n
  - N      : natural order       : -k 1:N   (e.g., "a9" should be in front of "a10")
  - d      : sort by date        : -k 1:d   (supports multiple date and time formats)
  - l      : Unicode text length : -k 1:l
  - u      : custom levels       : -k 1:u -L 1:levels.txt

Combinations:
  - All sort types can be used with "r" for reversing the order, e.g., -k 1:nr
  - Multiple fields can be used, e.g., -k year:n -k name
  - Exclusions are combined, e.g., -k -1,-2 sorts by columns 3 onward.
    Use the same type for all exclusions, e.g., -k -1:n,-2:n.
    Custom levels require a single selector when excluding columns.

If two rows tie on every sort key, they keep their relative input order,
even when sorting in reverse.

` + numericFieldHelp + `
Ascending numeric order: -Inf, finite numbers, +Inf, then NaN and other text.
Numeric keys use 64-bit floating-point precision. Large integers that round
to the same finite value are compared exactly before trying the next key.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		levels := getFlagStringSlice(cmd, "levels")
		keys := getFlagStringSlice(cmd, "keys")
		ignoreCase := getFlagBool(cmd, "ignore-case")

		levelsMap := make(map[string]map[string]int)
		var items []string
		for _, level := range levels {
			items = strings.SplitN(level, ":", 2)
			if len(items) != 2 {
				checkError(fmt.Errorf("invalid level information format: %s", level))
			}
			checkError(checkInputOutputFiles([]string{items[1]}, config.OutFile))

			m := make(map[string]int)
			var i int
			// A partial level list must not silently change the requested sort order.
			err := forEachLine(items[1], func(line string) error {
				if line == "" {
					return nil
				}
				i++
				if ignoreCase {
					m[strings.ToLower(line)] = i
				} else {
					m[line] = i
				}
				return nil
			})
			checkError(errors.Wrap(err, "read level file"))
			if _, ok := levelsMap[items[0]]; ok {
				if config.Verbose {
					log.Warningf("overide user-defined level for field %s", items[0])
				}
			}
			levelsMap[items[0]] = m
		}

		sortTypes := []sortType{}
		fieldsStrs := []string{}
		var i int
		var _key, _type string
		for _, key := range keys {
			i = strings.LastIndexByte(key, ':')
			if i < 0 || i == len(key)-1 {
				_key = key
				fieldsStrs = append(fieldsStrs, _key)
				sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: false, Reverse: false})
			} else if i == 0 {
				checkError(fmt.Errorf(`invalid key: "%s"`, key))
			} else {
				_key = key[:i]
				fieldsStrs = append(fieldsStrs, _key)
				_type = key[i+1:]
				switch _type {
				case "N":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Natural: true, Reverse: false})
				case "Nr", "rN":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Natural: true, Reverse: true})
				case "n":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: true, Reverse: false})
				case "r":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: false, Reverse: true})
				case "nr", "rn":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: true, Reverse: true})
				case "d":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Date: true, Reverse: false})
				case "dr":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Date: true, Reverse: true})
				case "l":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Length: true})
				case "lr", "rl":
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Length: true, Reverse: true})
				case "u":
					if _, ok := levelsMap[_key]; !ok {
						checkError(fmt.Errorf("level file not provided for field: %s", _key))
					}
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: false, Reverse: false, UserDefined: true, Levels: levelsMap[_key]})
				case "ur", "ru":
					if _, ok := levelsMap[_key]; !ok {
						checkError(fmt.Errorf("level file not provided for field: %s", _key))
					}
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: false, Reverse: true, UserDefined: true, Levels: levelsMap[_key]})
				default:
					// checkError(fmt.Errorf("invalid sort type: %s", _type))
					_key = key
					fieldsStrs[len(fieldsStrs)-1] = _key
					sortTypes = append(sortTypes, sortType{FieldStr: _key, Number: false, Reverse: false})
				}
			}
		}

		// Resolve exclusions together. Positive selectors retain their own
		// types, including when a range expands to multiple columns.
		if len(sortTypes) == 0 {
			checkError(fmt.Errorf("at least one sort key is required"))
		}
		selections := make([]fieldSelection, 0, len(sortTypes))
		if strings.HasPrefix(fieldsStrs[0], "-") {
			first := sortTypes[0]
			for _, t := range sortTypes[1:] {
				if t.Natural != first.Natural || t.Number != first.Number || t.Date != first.Date ||
					t.Length != first.Length || t.Reverse != first.Reverse || t.UserDefined || first.UserDefined {
					checkError(fmt.Errorf("multiple exclusions require the same sort type and cannot use custom levels"))
				}
			}
			selections = append(selections, newFieldSelection(strings.Join(fieldsStrs, ",")))
		} else {
			for _, spec := range fieldsStrs {
				selection := newFieldSelection(spec)
				if selection.exclude {
					checkError(fmt.Errorf("cannot mix positive and negative sort keys"))
				}
				if len(selections) > 0 && (len(selections[0].names) > 0) != (len(selection.names) > 0) {
					checkError(fmt.Errorf("cannot mix field numbers and names"))
				}
				selections = append(selections, selection)
			}
		}
		if len(selections[0].names) > 0 && config.NoHeaderRow {
			if config.Verbose {
				log.Warningf("colnames detected, flag -H (--no-header-row) ignored")
			}
			config.NoHeaderRow = false
		}

		writer := commandCSVWriter{config: config}
		defer writer.close()

		file := files[0]
		headerRow, data, reader, err := readCSV(config, file)

		if err != nil {
			if err == xopen.ErrNoContent {
				if config.Verbose {
					log.Warningf("csvtk sort: skipping empty input file: %s", file)
				}
				return
			}
			checkError(err)
		}

		readerReport(&config, reader, file)
		columns := headerRow
		if len(columns) == 0 && len(data) > 0 {
			columns = data[0]
		}
		if len(data) == 0 {
			log.Warningf("no data to sort from file: %s", file)
		}
		if len(columns) == 0 {
			return
		}
		types := make([]stringutil.SortType, 0, len(sortTypes))
		for i, selection := range selections {
			t := sortTypes[i]
			fields := selection.resolve(columns, false)
			if len(fields) == 0 {
				checkError(fmt.Errorf("no columns selected for sorting by %s", t.FieldStr))
			}
			for _, field := range fields {
				types = append(types, stringutil.SortType{
					Index: field - 1, IgnoreCase: ignoreCase, Natural: t.Natural, Number: t.Number,
					Date: t.Date, Length: t.Length, Reverse: t.Reverse, UserDefined: t.UserDefined, Levels: t.Levels,
				})
			}
		}

		list := newSortStage(data, types)
		sorts.Quicksort(stableSorter{list})

		if len(headerRow) > 0 && !config.NoOutHeader {
			checkError(writer.Write(headerRow))
		}
		for _, i := range list.Order() {
			checkError(writer.Write(data[i]))
		}

	},
}

// Each stage ends at a key where float64 rounding could hide an integer
// difference. Ordinary tables retain a single cached multi-key sorter.
type sortStage struct {
	*stringutil.MultiKeySorter
	rows [][]string
	key  stringutil.SortType
	next *sortStage
}

func newSortStage(rows [][]string, keys []stringutil.SortType) *sortStage {
	stage := &sortStage{}
	for k, key := range keys {
		if !key.Number || key.Length || key.Natural {
			continue
		}
		for _, row := range rows {
			s := row[key.Index]
			// Even the shortest integer at 2^53 needs 16 characters.
			if len(s) < 16 {
				continue
			}
			if n, err := parseNumber(s); err == nil && math.Abs(n) >= 1<<53 {
				stage.rows, stage.key = rows, key
				if k+1 < len(keys) {
					stage.next = newSortStage(rows, keys[k+1:])
				}
				keys = keys[:k+1]
				break
			}
		}
		if stage.rows != nil {
			break
		}
	}
	stage.MultiKeySorter = stringutil.NewMultiKeySorter(rows, keys)
	return stage
}

// Keep each stage's permutation aligned with the first.
func (s *sortStage) Swap(i, j int) {
	for ; s != nil; s = s.next {
		s.MultiKeySorter.Swap(i, j)
	}
}

func (s *sortStage) Less(i, j int) bool {
	for ; s != nil; s = s.next {
		if s.MultiKeySorter.Less(i, j) {
			return true
		}
		if s.rows == nil || s.MultiKeySorter.Less(j, i) {
			return false
		}
		a, b := s.Order()[i], s.Order()[j]
		x, y := s.rows[a][s.key.Index], s.rows[b][s.key.Index]
		if x == y {
			continue
		}
		// Only refine finite numeric ties, never the shared text/NaN bucket.
		if n, err := parseNumber(x); err == nil && math.Abs(n) >= 1<<53 {
			if cmp := compareLargeNumbers(x, y); cmp != 0 {
				return (cmp < 0) != s.key.Reverse
			}
		}
	}
	return false
}

// Most collisions are adjacent integer IDs. Compare their magnitudes
// without allocating, including unsigned IDs beyond the signed range.
func compareLargeNumbers(x, y string) int {
	a, errA := strconv.ParseUint(strings.TrimLeft(x, "+-"), 10, 64)
	b, errB := strconv.ParseUint(strings.TrimLeft(y, "+-"), 10, 64)
	if errA == nil && errB == nil {
		if x[0] == '-' {
			return cmp.Compare(b, a)
		}
		return cmp.Compare(a, b)
	}

	// Rat treats leading zeros as octal on integers. Mark unprefixed
	// decimal integers explicitly, including those with separators.
	exact := func(s string) *big.Rat {
		s = strings.ReplaceAll(s, ",", "")
		if !strings.ContainsAny(s, ".eExXbBoO") {
			s += ".0"
		}
		n, _ := new(big.Rat).SetString(s)
		return n
	}
	left, right := exact(x), exact(y)
	if left == nil || right == nil {
		checkError(fmt.Errorf("cannot compare numeric sort keys %q and %q exactly", x, y))
	}
	return left.Cmp(right)
}

// stableSorter keeps rows with equal keys in input order, which sorts.Quicksort
// does not do itself. sort.Stable would, but it uses only one CPU.
type stableSorter struct {
	*sortStage
}

func (s stableSorter) Less(i, j int) bool {
	order := s.Order()
	if order[i] < order[j] {
		// The earlier row goes first unless the later one is smaller.
		return !s.sortStage.Less(j, i)
	}
	return s.sortStage.Less(i, j)
}

type sortType struct {
	FieldStr    string
	Natural     bool
	Number      bool
	Date        bool
	Length      bool
	Reverse     bool
	UserDefined bool
	Levels      map[string]int
}

func init() {
	RootCmd.AddCommand(sortCmd)
	sortCmd.Flags().StringSliceP("keys", "k", []string{"1-"}, `keys (multiple values supported). sort type supported, "N" for natural order, "n" for number, "d" for date/time, "l" for Unicode text length, "u" for user-defined order and "r" for reverse. e.g., "-k 1", "-k 2-", "-k 3-5:nr", "-k A:lr", "-k 1:nr -k 2"`)
	sortCmd.Flags().StringSliceP("levels", "L", []string{}, `user-defined level file (one level per line, multiple values supported). format: <field>:<level-file>.  e.g., "-k name:u -L name:level.txt"`)
	sortCmd.Flags().BoolP("ignore-case", "i", false, "ignore case")
}
