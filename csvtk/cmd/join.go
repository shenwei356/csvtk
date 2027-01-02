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
	"slices"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// joinCmd represents the join command
var joinCmd = &cobra.Command{
	GroupID: "set",

	Use:     "join",
	Aliases: []string{"merge"},
	Short:   "join files by selected fields (inner, left and outer join)",
	Long: `join files by selected fields (inner, left and outer join).

The default is an inner join. Use --left-join or --outer-join to keep
unmatched rows. A header-only input contributes columns and zero rows.
All join modes accept streams. Only one input may come from stdin.

Use one key list for all inputs, or separate per-file lists with semicolons.
For example, -f '"a,b",x;"c;d",x' joins on a,b and x in the first file and
c;d and x in the second. Each key column may be selected once per input.

With -H, a named key implies a header for its input. If the first table has
a header, headerless tables get names such as c2 based on column position.
Use -p or -s to include headers from later inputs when the first has none.
With -P and -p or -s, name conflicts get suffixes such as -2 and -3.
`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) < 2 {
			checkError(fmt.Errorf("two or more files needed"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)
		allFields := joinFieldLists(getFlagString(cmd, "fields"))
		if len(allFields) == 0 {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		} else if len(allFields) == 1 {
			s := make([][]string, len(files))
			for i := range files {
				s[i] = allFields[0]
			}
			allFields = s
		} else if len(allFields) != len(files) {
			checkError(fmt.Errorf("number of fields (%d) should be equal to number of files (%d)", len(allFields), len(files)))
		}

		ignoreCase := getFlagBool(cmd, "ignore-case")
		filenameAsPrefix := getFlagBool(cmd, "prefix-filename")
		trimeExtention := getFlagBool(cmd, "prefix-trim-ext")
		onlyDuplicates := getFlagBool(cmd, "only-duplicates")
		suffixes := getFlagStringSlice(cmd, "suffix")

		addSuffix := len(suffixes) > 0
		if addSuffix && len(suffixes) != len(files) {
			checkError(fmt.Errorf("number of suffixes (%d) should be equal to number of files (%d)", len(suffixes), len(files)))
		}
		if filenameAsPrefix && addSuffix {
			checkError(fmt.Errorf("the flag -p/--prefix-filename and -s/--suffix are incompatible"))
		}

		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")
		leftJoin := getFlagBool(cmd, "left-join")
		keepUnmatched := getFlagBool(cmd, "keep-unmatched")
		outerJoin := getFlagBool(cmd, "outer-join")
		na := getFlagString(cmd, "na")
		ignoreNull := getFlagBool(cmd, "ignore-null")

		if outerJoin && leftJoin {
			checkError(fmt.Errorf("flag -O/--outer-join and -L/--left-join are exclusive"))
		}

		keepUnmatched = keepUnmatched || outerJoin || leftJoin
		stdin := false
		for _, file := range files {
			if isStdin(file) {
				if stdin {
					checkError(fmt.Errorf("stdin can only be used once"))
				}
				stdin = true
			}
		}

		writer := commandCSVWriter{config: config}
		defer writer.close()

		var HeaderRow []string
		var decorated []string
		var Data [][]string
		var Fields []int
		firstFile := true
		var withHeaderRow bool

		var key string
		var items []string

		// Unmatchable rows from later tables follow all joinable keys.
		// Null-key rows from the first table stay in their input positions.
		var outerNullRows int

		var ok bool
		for i, file := range files {
			_, fields, _, headerRow, data, err := parseCSVColumns(config, file, ReadOption{FieldList: allFields[i], FuzzyFields: fuzzyFields}, false, true)

			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk join: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}

			if len(data) == 0 {
				if config.Verbose {
					log.Warningf("no data found in file: %s", file)
				}
				// A header-only input is a zero-row table in every join mode.
				if len(headerRow) == 0 {
					continue
				}
			}
			checkError(validateJoinKeyFields(fields))
			nCols := len(headerRow)
			if len(data) > 0 {
				nCols = len(data[0])
			}
			if !firstFile && len(fields) != len(Fields) {
				checkError(fmt.Errorf("number of join key fields differs between files: %d and %d", len(Fields), len(fields)))
			}
			fieldsMap := make(map[int]struct{}, len(fields))
			for _, f := range fields {
				fieldsMap[f] = struct{}{}
			}

			// Keep raw and decorated names aligned so later inputs can reserve
			// their original names before any duplicate is renamed.
			leftCols := len(HeaderRow)
			if len(Data) > 0 {
				leftCols = len(Data[0])
			}
			if (firstFile && len(headerRow) > 0) || withHeaderRow || filenameAsPrefix || addSuffix {
				base := filepath.Base(file)
				if filenameAsPrefix && trimeExtention {
					base, _, _ = filepathTrimExtension2(base, nil)
				}
				keyIndex := 0
				for j := range nCols {
					_, isKey := fieldsMap[j+1]
					if isKey {
						if !firstFile {
							continue
						}
						keyIndex++
					}
					var name string
					switch {
					case len(headerRow) > 0:
						name = headerRow[j]
					case isKey:
						name = fmt.Sprintf("key%d", keyIndex)
					default:
						name = fmt.Sprintf("c%d", j+1)
					}
					HeaderRow = append(HeaderRow, name)
					if filenameAsPrefix || addSuffix {
						switch {
						case isKey:
						case filenameAsPrefix:
							name = base + "-" + name
						default:
							name += "-" + suffixes[i]
						}
						decorated = append(decorated, name)
					}
				}
			}
			if firstFile {
				Data, Fields = data, fields
				firstFile = false
				if len(HeaderRow) > 0 {
					withHeaderRow = true
				}

				continue
			}

			keysMaps := make(map[string][][]string)
			var rightKeys []string
			var rightNulls [][]string
			items = make([]string, len(fields))
			for _, record := range data {
				for i, f := range fields {
					items[i] = record[f-1]
				}
				if ignoreNull && hasEmptyField(items) {
					if outerJoin {
						rightNulls = append(rightNulls, record)
					}
					continue
				}
				key = encodeFields(items, ignoreCase)
				if outerJoin && keysMaps[key] == nil {
					rightKeys = append(rightKeys, key)
				}
				keysMaps[key] = append(keysMaps[key], record)
			}

			var matched map[string]struct{}
			if outerJoin {
				matched = make(map[string]struct{})
			}

			Data2 := [][]string{}
			items = make([]string, len(Fields))
			var records [][]string
			var record2 []string
			for _, record0 := range Data {
				for i, f := range Fields {
					items[i] = record0[f-1]
				}
				if ignoreNull && hasEmptyField(items) {
					ok = false
				} else {
					key = encodeFields(items, ignoreCase)
					records, ok = keysMaps[key]
				}
				if ok {
					if outerJoin {
						matched[key] = struct{}{}
					}
					for _, record2 = range records {
						record := make([]string, len(record0))
						copy(record, record0)
						for f, v := range record2 {
							if _, ok = fieldsMap[f+1]; !ok {
								record = append(record, v)
							}
						}
						Data2 = append(Data2, record)
					}
				} else {
					if keepUnmatched {
						record := make([]string, len(record0))
						copy(record, record0)
						for i = 1; i <= nCols-len(fieldsMap); i++ {
							record = append(record, na)
						}
						Data2 = append(Data2, record)
					}
				}
			}
			if outerJoin {
				// Add new keys in right-table order, preserving the first
				// spelling for all duplicates when joining case-insensitively.
				var added [][]string
				for _, key := range rightKeys {
					if _, exists := matched[key]; exists {
						continue
					}
					records := keysMaps[key]
					for _, source := range records {
						added = append(added, unmatchedRightRow(source, records[0], Fields, fields, fieldsMap, leftCols, na))
					}
				}
				Data2 = slices.Insert(Data2, len(Data2)-outerNullRows, added...)
				for _, source := range rightNulls {
					Data2 = append(Data2, unmatchedRightRow(source, source, Fields, fields, fieldsMap, leftCols, na))
				}
				outerNullRows += len(rightNulls)
			}
			Data = Data2
		}

		if !config.NoOutHeader && withHeaderRow {
			if len(decorated) > 0 {
				if onlyDuplicates {
					resolveJoinDuplicates(HeaderRow, decorated, Fields)
				}
				HeaderRow = decorated
			}
			checkError(writer.Write(HeaderRow))
		}
		for _, record := range Data {
			checkError(writer.Write(record))
		}

	},
}

func init() {
	RootCmd.AddCommand(joinCmd)
	joinCmd.Flags().StringP("fields", "f", "1", "Semicolon-separated key fields of all files, "+
		`if only one set is given, all files are assumed to have the same key columns. `+
		`Fields of different files should be separated by ";", e.g., -f "1;2" or -f "A,B;C,D" or -f id`)
	joinCmd.Flags().BoolP("ignore-case", "i", false, `ignore case`)
	joinCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
	joinCmd.Flags().BoolP("keep-unmatched", "k", false, `keep unmatched data of the first file (left join)`)
	joinCmd.Flags().BoolP("left-join", "L", false, `left join, equivalent to -k/--keep-unmatched, mutually exclusive with --outer-join`)
	joinCmd.Flags().BoolP("outer-join", "O", false, `outer join, mutually exclusive with --left-join`)
	joinCmd.Flags().StringP("na", "", "", "content for filling NA data")
	joinCmd.Flags().BoolP("ignore-null", "n", false, "do not match rows with an empty key field")
	joinCmd.Flags().BoolP("prefix-filename", "p", false, "add each filename as a prefix to each colname. If there's no header row, we'll add one")
	joinCmd.Flags().BoolP("prefix-trim-ext", "e", false, "trim extension when adding filename as colname prefix")
	joinCmd.Flags().BoolP("only-duplicates", "P", false, "add filenames as colname prefixes or add custom suffixes only for duplicated colnames")
	joinCmd.Flags().StringSliceP("suffix", "s", []string{}, "add suffixes to colnames from each file")
}

// unmatchedRightRow fills preceding columns while placing the key into the
// first table's physical columns in selector order.
func unmatchedRightRow(source, keyRow []string, leftFields, rightFields []int, rightKeys map[int]struct{}, leftWidth int, na string) []string {
	record := make([]string, leftWidth, leftWidth+len(source)-len(rightFields))
	for i := range record {
		record[i] = na
	}
	for i, field := range leftFields {
		record[field-1] = keyRow[rightFields[i]-1]
	}
	for i, value := range source {
		if _, isKey := rightKeys[i+1]; !isKey {
			record = append(record, value)
		}
	}
	return record
}

// validateJoinKeyFields ensures each encoded key component has a distinct destination.
func validateJoinKeyFields(fields []int) error {
	seen := make(map[int]struct{}, len(fields))
	for _, field := range fields {
		if _, exists := seen[field]; exists {
			return fmt.Errorf("join key field selected more than once: %d", field)
		}
		seen[field] = struct{}{}
	}
	return nil
}

// resolveJoinDuplicates prefers the first physical key column with each name.
// Reserve even later originals before assigning generated names.
func resolveJoinDuplicates(raw, decorated []string, keys []int) {
	owners := make(map[string]int, len(raw))
	for _, field := range keys {
		i := field - 1
		if previous, exists := owners[raw[i]]; !exists || i < previous {
			owners[raw[i]] = i
		}
	}
	for i, name := range raw {
		if _, exists := owners[name]; !exists {
			owners[name] = i
		}
	}
	next := make(map[string]int)
	for i, name := range raw {
		if owners[name] == i {
			decorated[i] = name
			continue
		}
		base := decorated[i]
		for n := max(2, next[base]); ; n++ {
			if _, exists := owners[decorated[i]]; !exists {
				break
			}
			decorated[i] = fmt.Sprintf("%s-%d", base, n)
			next[base] = n + 1
		}
		owners[decorated[i]] = i
	}
}

// Only unquoted semicolons separate inputs. Doubled quotes toggle twice,
// leaving the enclosing quote state unchanged. fieldList validates each set.
func joinFieldLists(spec string) [][]string {
	var sets [][]string
	start, quoted := 0, false
	for i, c := range spec {
		switch c {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				if start < i {
					sets = append(sets, fieldList(spec[start:i]))
				}
				start = i + 1
			}
		}
	}
	if start < len(spec) {
		sets = append(sets, fieldList(spec[start:]))
	}
	return sets
}
