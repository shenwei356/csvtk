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

Attention:

  1. Select at least one key column in each nonempty input. Each key column
     may be selected only once.
  2. The default operation is an inner join. Use --left-join for a left join
     and --outer-join for an outer join.
  3. An input containing only a header contributes its columns and zero data rows.
     Inputs without CSV records are skipped.
  4. With -H, a named key implies a header only for that input. If the first
     table has a header, later headerless tables contribute names such as c2
     and c3 based on their original column positions. With -p or -s, later
     tables with headers contribute their column names even if the first table
     has no header.
  5. With -P and -p or -s, original names take priority. If a generated
     name is already taken, csvtk appends -2, -3, and so on.
  6. Semicolons separate inputs only outside double quotes. For example,
     -f '"a,b",x;"c;d",x' joins on a,b and x in the first file and c;d and x
     in the second.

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

		if outerJoin {
			keepUnmatched = true
			for _, file := range files {
				if isStdin(file) {
					checkError(fmt.Errorf("stdin not allowed when using -O/--outer-join"))
				}
			}
		}
		if leftJoin {
			keepUnmatched = true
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

		var keys map[string]bool
		// The keys as written in the files, in the order of their first appearance.
		// Keys in the map above are in lower case if ignoreCase is on.
		var orderedKeys []string
		if outerJoin {
			keys = make(map[string]bool)
			expectedKeyFields := 0
			for i, file := range files {
				// Only retain distinct keys on the discovery pass. The second
				// pass loads full rows and reports skipped records and warnings.
				pass := config
				pass.Verbose = false
				reader, err := newCSVReaderByConfig(pass, file)
				if err == xopen.ErrNoContent {
					continue
				}
				checkError(err)
				reader.Read(ReadOption{FieldList: allFields[i], FuzzyFields: fuzzyFields, DoNotAllowDuplicatedColumnName: true})
				first := true
				for record := range reader.Ch {
					checkError(record.Err)
					if first {
						first = false
						checkError(validateJoinKeyFields(record.Fields))
						if expectedKeyFields == 0 {
							expectedKeyFields = len(record.Fields)
						} else if len(record.Fields) != expectedKeyFields {
							checkError(fmt.Errorf("number of join key fields differs between files: %d and %d", expectedKeyFields, len(record.Fields)))
						}
						if record.IsHeaderRow {
							continue
						}
					}
					items := record.Selected
					if ignoreNull && hasEmptyField(items) {
						continue
					}
					key = encodeFields(items, ignoreCase)
					if _, ok := keys[key]; ok {
						continue
					}
					keys[key] = false
					if ignoreCase {
						key = encodeFields(items, false)
					}
					orderedKeys = append(orderedKeys, key)
				}
			}
		}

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

				if !outerJoin {
					continue
				}

				items = make([]string, len(fields))
				for _, record := range Data {
					for i, f := range fields {
						items[i] = record[f-1]
					}
					if ignoreNull && hasEmptyField(items) {
						continue
					}
					key = encodeFields(items, ignoreCase)
					keys[key] = true
				}

				for _, key = range orderedKeys {
					// Encoded keys follow selection order, not physical column order.
					items2 := decodeFields(key)
					if !keys[encodeFields(items2, ignoreCase)] {
						record := make([]string, nCols)
						for i = range record {
							record[i] = na
						}
						for j, f := range fields {
							record[f-1] = items2[j]
						}
						Data = append(Data, record)
					}
				}

				continue
			}

			// csv to map
			keysMaps := make(map[string][][]string)
			items = make([]string, len(fields))
			for _, record := range data {
				for i, f := range fields {
					items[i] = record[f-1]
				}
				if ignoreNull && hasEmptyField(items) {
					continue
				}
				key = encodeFields(items, ignoreCase)
				if _, ok = keysMaps[key]; !ok {
					keysMaps[key] = [][]string{}
				}
				keysMaps[key] = append(keysMaps[key], record)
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
			if outerJoin && ignoreNull {
				for _, source := range data {
					for j, f := range fields {
						items[j] = source[f-1]
					}
					if !hasEmptyField(items) {
						continue
					}
					record := make([]string, leftCols)
					for j := range record {
						record[j] = na
					}
					for j, f := range Fields {
						record[f-1] = source[fields[j]-1]
					}
					for f, v := range source {
						if _, isKey := fieldsMap[f+1]; !isKey {
							record = append(record, v)
						}
					}
					Data2 = append(Data2, record)
				}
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

// resolveJoinDuplicates preserves key names and the first occurrence of each
// other name. Reserve even later originals before assigning generated names.
func resolveJoinDuplicates(raw, decorated []string, keys []int) {
	owners := make(map[string]int, len(raw))
	for _, field := range keys {
		owners[raw[field-1]] = field - 1
	}
	for i, name := range raw {
		if _, exists := owners[name]; !exists {
			owners[name] = i
		}
	}
	next := make(map[string]int)
	for i, name := range raw {
		if owners[name] == i || decorated[i] == name {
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
