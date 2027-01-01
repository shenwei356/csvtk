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
	"strings"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// replaceCmd represents the replace command
var replaceCmd = &cobra.Command{
	GroupID: "edit",

	Use:   "replace",
	Short: "replace data in selected fields using regular expressions",
	Long: `replace data in selected fields using regular expressions

Note that the replacement supports capture variables.
e.g., $1 represents the text of the first submatch.
ATTENTION: use SINGLE quotes, not double quotes, on *nix systems.

Examples: Adding a space to cell values.

  csvtk replace -p "(.)" -r '$1 '

Or use the \ escape character.

  csvtk replace -p "(.)" -r "\$1 "

More at: http://shenwei356.github.io/csvtk/usage/#replace

Special replacement symbols:

  {nr}    Record number, starting from 1
  {gnr}   Record number within a group,    defined by value(s) of field(s) via -g/--group
  {enr}   Enumeration numbering of groups, defined by value(s) of field(s) via -g/--group
  {rnr}   Running numbering of groups,     defined by value(s) of field(s) via -g/--group

          Examples:
            group   {nr}   {gnr}   {enr}   {rnr}
            A        1       1       1       1
            A        2       2       1       1
            B        3       1       2       2
            B        4       2       2       2
            A        5       3       1       3
            C        6       1       3       4

  {kv}    Corresponding value of the key (captured variable $n) from the key-value file;
          n can be specified by flag --key-capt-idx (default: 1)

Each selected column is updated once, even when selectors overlap.
For duplicate keys, the last matching line wins, including with -i.
An out-of-range number causes an error when a matching field needs it.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		pattern := getFlagString(cmd, "pattern")
		replacement := getFlagString(cmd, "replacement")
		ignoreCase := getFlagBool(cmd, "ignore-case")
		if pattern == "" {
			checkError(fmt.Errorf("flags -p (--pattern) needed"))
		}

		p := pattern
		if ignoreCase {
			p = "(?i)" + p
		}
		patternRegexp, err := regexp.Compile(p)
		checkError(err)

		kvFile := getFlagString(cmd, "kv-file")
		keepKey := getFlagBool(cmd, "keep-key")
		keyCaptIdx := getFlagPositiveInt(cmd, "key-capt-idx")
		keyMissRepl := getFlagString(cmd, "key-miss-repl")
		nrFormat := recordNumberFormat(cmd)
		startNum := getFlagNonNegativeInt(cmd, "start-num")
		incrNum := getFlagPositiveInt(cmd, "incr-num")

		kvFileAllLeftColumnsAsValue := getFlagBool(cmd, "kv-file-all-left-columns-as-value")

		var replaceWithNR bool
		if reNR.MatchString(replacement) {
			replaceWithNR = true
		}

		var replaceWithKV bool
		var kvs map[string]string
		if reKV.MatchString(replacement) {
			replaceWithKV = true
			if !regexp.MustCompile(`\(.+\)`).MatchString(pattern) {
				checkError(fmt.Errorf(`value of -p (--pattern) must contains "(" and ")" to capture data which is used specify the KEY`))
			}
			if kvFile == "" {
				checkError(fmt.Errorf(`since replacement symbol "{kv}"/"{KV}" found in value of flag -r (--replacement), tab-delimited key-value file should be given by flag -k (--kv-file)`))
			}

			if config.Verbose {
				log.Infof("read key-value file: %s", kvFile)
			}
			checkError(checkInputOutputFiles([]string{kvFile}, config.OutFile))
			kvs, err = readKVs(kvFile, kvFileAllLeftColumnsAsValue, ignoreCase)
			if err != nil {
				checkError(fmt.Errorf("read key-value file: %s", err))
			}
			if len(kvs) == 0 {
				checkError(fmt.Errorf("no valid data in key-value file: %s", kvFile))
			}

			if config.Verbose {
				log.Infof("%d pairs of key-value loaded", len(kvs))
			}
		}

		fieldStr := getFlagString(cmd, "fields")
		if fieldStr == "" {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}
		groups := getFlagStringSlice(cmd, "group")
		setGroup := len(groups) > 0
		targetSelection := newFieldSelection(fieldStr)
		var groupSelection fieldSelection
		if setGroup {
			groupSelection = newFieldSelection(strings.Join(groups, ","))
		}

		if reGNR.MatchString(replacement) || reENR.MatchString(replacement) || reRNR.MatchString(replacement) {
			if !setGroup {
				checkError(fmt.Errorf(`flag -g (--group) needed for using "{gnr}", "{enr}", and "{rnr}"`))
			}
		} else if setGroup {
			checkError(fmt.Errorf(`flag -g (--group) given, but "{gnr}", "{enr}", "{rnr}" not found in -r/--replacement: %s`, replacement))
		}

		replaceWithGNR := reGNR.MatchString(replacement) && setGroup
		replaceWithENR := reENR.MatchString(replacement) && setGroup
		replaceWithRNR := reRNR.MatchString(replacement) && setGroup
		_replaceWithXNR := replaceWithGNR || replaceWithENR || replaceWithRNR

		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")

		writer := commandCSVWriter{config: config}
		defer writer.close()

		for _, file := range files {
			csvReader, err := newCSVReaderByConfig(config, file)

			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk replace: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}

			// Column names in either selection imply a header, even with -H.
			if len(targetSelection.names)+len(groupSelection.names) > 0 {
				if csvReader.NoHeaderRow && config.Verbose {
					log.Warningf("colnames detected, flag -H (--no-header-row) ignored")
				}
				csvReader.NoHeaderRow = false
			}
			csvReader.Read(ReadOption{
				FieldStr: fieldStr, FuzzyFields: fuzzyFields, DoNotAllowDuplicatedColumnName: true,
				SkipSelected: true, UniqColumn: true,
			})

			var i int
			var r string
			var ok bool
			var found []string
			var founds [][]string
			var k string
			nr := startNum

			var group string
			var groupColData []string
			var mg map[string]int
			if replaceWithGNR {
				mg = make(map[string]int)
			}
			var me map[string]int
			if replaceWithENR {
				me = make(map[string]int)
			}

			var iGroup, gnr, enr, rnr int
			iGroup = startNum
			rnr = startNum
			var groupPre string
			var hasGroupPre bool

			var fields, groupFields []int

			checkFirstLine := true
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if checkFirstLine {
					checkFirstLine = false

					fields = record.Fields
					if _replaceWithXNR {
						groupFields = groupSelection.resolve(record.All, fuzzyFields)
						if len(groupFields) == 0 {
							checkError(fmt.Errorf("no group fields matched: %s", strings.Join(groups, ",")))
						}
						groupColData = make([]string, len(groupFields))
					}
					if len(fields) == 0 {
						continue
					}

					if !config.NoHeaderRow || record.IsHeaderRow { // do not replace head line
						if config.NoOutHeader {
							continue
						}
						checkError(writer.Write(record.All))
						continue
					}
				}

				if len(fields) == 0 {
					continue
				}
				if _replaceWithXNR {
					for i, field := range groupFields {
						groupColData[i] = record.All[field-1]
					}
					group = encodeFields(groupColData, false)

					if replaceWithGNR {
						if previous, exists := mg[group]; exists {
							gnr = nextNumber(previous, incrNum)
						} else {
							gnr = startNum
						}
						mg[group] = gnr
					}
					if replaceWithENR {
						if _, ok = me[group]; !ok {
							me[group] = iGroup
							iGroup = nextNumber(iGroup, incrNum)
						}
						enr = me[group]
					}
					if replaceWithRNR {
						if hasGroupPre && group != groupPre {
							rnr = nextNumber(rnr, incrNum)
						}
						groupPre = group
						hasGroupPre = true
					}
				}

				for _, i = range fields {
					i--

					r = replacement

					r = reTab.ReplaceAllString(r, "\t")

					if nr < 0 || gnr < 0 || enr < 0 || rnr < 0 {
						if !patternRegexp.MatchString(record.All[i]) {
							continue
						}
						token := "{nr}"
						switch {
						case gnr < 0:
							token = "{gnr}"
						case enr < 0:
							token = "{enr}"
						case rnr < 0:
							token = "{rnr}"
						}
						checkError(fmt.Errorf("record number %s overflows; reduce --start-num or --incr-num", token))
					}
					if replaceWithNR {
						r = reNR.ReplaceAllString(r, fmt.Sprintf(nrFormat, nr))
					}

					if replaceWithGNR {
						r = reGNR.ReplaceAllString(r, fmt.Sprintf(nrFormat, gnr))
					}

					if replaceWithENR {
						r = reENR.ReplaceAllString(r, fmt.Sprintf(nrFormat, enr))
					}

					if replaceWithRNR {
						r = reRNR.ReplaceAllString(r, fmt.Sprintf(nrFormat, rnr))
					}

					if replaceWithKV {
						founds = patternRegexp.FindAllStringSubmatch(record.All[i], -1)
						if len(founds) > 1 {
							checkError(fmt.Errorf(`pattern "%s" matches multiple targets in "%s", this will cause chaos`, p, record.All[i]))
						}
						if len(founds) > 0 {
							found = founds[0]
							if keyCaptIdx > len(found)-1 {
								checkError(fmt.Errorf("value of flag -I (--key-capt-idx) overflows"))
							}
							k = string(found[keyCaptIdx])
							if ignoreCase {
								k = strings.ToLower(k)
							}
							if _, ok = kvs[k]; ok {
								r = replaceLiteralKV(r, kvs[k])
							} else if keepKey {
								r = replaceLiteralKV(r, found[keyCaptIdx])
							} else {
								r = replaceLiteralKV(r, keyMissRepl)
							}
						}
					}

					record.All[i] = patternRegexp.ReplaceAllString(record.All[i], r)
				}
				checkError(writer.Write(record.All))

				if replaceWithNR {
					nr = nextNumber(nr, incrNum)
				}
			}

			readerReport(&config, csvReader, file)
		}
	},
}

func init() {
	RootCmd.AddCommand(replaceCmd)
	replaceCmd.Flags().StringP("fields", "f", "1", `select only these fields. e.g., -f 1,2 or -f columnA,columnB`)
	replaceCmd.Flags().StringSliceP("group", "g", []string{}, `select field(s) for group-specific record numbering, including {gnr}, {enr}, {rnr}. At least one group field must match. Ranges and exclusions are independent of -f/--fields`)
	replaceCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
	replaceCmd.Flags().StringP("pattern", "p", ".*", "search regular expression")
	replaceCmd.Flags().StringP("replacement", "r", "",
		"replacement supporting capture variables. "+
			"For example, $1 represents the text of the first submatch. "+
			"ATTENTION: on *nix systems, use SINGLE quotes, not double quotes, or "+
			`use the \ escape character. Record numbers are also supported by "{nr}". `+
			`Use ${1} instead of $1 when {kv} is given. Values inserted with {kv} are treated literally.`)
	replaceCmd.Flags().BoolP("ignore-case", "i", false, "ignore case")
	replaceCmd.Flags().StringP("kv-file", "k", "",
		`tab-delimited key-value file for replacing key with value when using "{kv}" in -r (--replacement)`)
	replaceCmd.Flags().BoolP("keep-key", "K", false, "keep the key as the value when no value is found for the key")
	replaceCmd.Flags().IntP("key-capt-idx", "", 1, "capture variable index of key (1-based)")
	replaceCmd.Flags().StringP("key-miss-repl", "", "", "replacement for key with no corresponding value")
	addRecordWidthFlag(replaceCmd, "{nr}, {gnr}, {enr}, {rnr}")
	replaceCmd.Flags().IntP("start-num", "n", 1, `starting number when using {nr}, {gnr}, {enr}, {rnr} in replacement`)
	replaceCmd.Flags().IntP("incr-num", "", 1, `increment number when using  {nr}, {gnr}, {enr}, {rnr} in replacement`)

	replaceCmd.Flags().BoolP("kv-file-all-left-columns-as-value", "A", false, "treat all columns except the 1st as the value for a kv-file with more than 2 columns")
}

// Bound user-supplied padding before fmt can allocate a large buffer or
// emit a formatting diagnostic instead of a record number.
const maxRecordWidth = 1024

func addRecordWidthFlag(cmd *cobra.Command, tokens string) {
	cmd.Flags().Int("nr-width", 1, fmt.Sprintf("minimum width for %s in the replacement (1-%d). Use 3 to format 1 as 001", tokens, maxRecordWidth))
}

func recordNumberFormat(cmd *cobra.Command) string {
	width := getFlagPositiveInt(cmd, "nr-width")
	if width > maxRecordWidth {
		checkError(fmt.Errorf("--nr-width must be at most %d", maxRecordWidth))
	}
	return fmt.Sprintf("%%0%dd", width)
}

var reNR = regexp.MustCompile(`\{(NR|nr)\}`)
var reGNR = regexp.MustCompile(`\{(GNR|gnr)\}`)
var reENR = regexp.MustCompile(`\{(ENR|enr)\}`)
var reRNR = regexp.MustCompile(`\{(RNR|rnr)\}`)
var reKV = regexp.MustCompile(`\{(KV|kv)\}`)
var reTab = regexp.MustCompile(`\\t`)

// replaceLiteralKV preserves dollars in mapped data while leaving capture
// variables elsewhere in the user's replacement template active.
func replaceLiteralKV(template, value string) string {
	value = strings.ReplaceAll(value, "$", "$$")
	return reKV.ReplaceAllStringFunc(template, func(string) string { return value })
}

// nextNumber keeps overflow sticky until a matching field needs the number.
func nextNumber(n, step int) int {
	if n < 0 || n > math.MaxInt-step {
		return -1
	}
	return n + step
}
