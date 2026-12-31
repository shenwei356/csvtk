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
	"bytes"
	"fmt"
	"io"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/fatih/color"
	"github.com/mattn/go-colorable"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// grepCmd represents the grep command
var grepCmd = &cobra.Command{
	GroupID: "set",

	Use:   "grep",
	Short: "grep data by selected fields with patterns/regular expressions",
	Long: `grep data by selected fields with patterns/regular expressions

Attention:

  1. By default, we directly compare the column value with patterns.
     Use "-r/--use-regexp" for partial matching.
  2. Multiple patterns can be given by setting '-p/--pattern' more than once,
     or giving comma-separated values (CSV format).
     Therefore, please use double quotation marks for patterns containing
     commas, e.g., -p '"A{2,}"'
  3. For overlapping regular expressions, the first match wins in -p order,
     followed by -P file order. With --delete-matched, only that pattern is
     removed. Identical patterns are counted once.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		fieldStr := getFlagString(cmd, "fields")
		if fieldStr == "" {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}

		patterns := getFlagStringSlice(cmd, "pattern")
		patternFile := getFlagString(cmd, "pattern-file")
		if len(patterns) == 0 && patternFile == "" {
			checkError(fmt.Errorf("one of flags -p (--pattern) or -P (--pattern-file) should be given"))
		}

		ignoreCase := getFlagBool(cmd, "ignore-case")
		useRegexp := getFlagBool(cmd, "use-regexp")
		invert := getFlagBool(cmd, "invert")
		// verbose := getFlagBool(cmd, "verbose") || config.Verbose
		noHighlight := getFlagBool(cmd, "no-highlight")
		printLineNumber := getFlagBool(cmd, "line-number") || config.ShowRowNumber
		deleteMatched := getFlagBool(cmd, "delete-matched")

		patternsMap := make(map[string]struct{})
		var regexps []*regexp.Regexp
		addPattern := func(pattern string) error {
			if ignoreCase && !useRegexp {
				pattern = strings.ToLower(pattern)
			}
			if _, exists := patternsMap[pattern]; exists {
				return nil
			}
			patternsMap[pattern] = struct{}{}
			if useRegexp {
				if ignoreCase {
					pattern = "(?i)" + pattern
				}
				re, err := regexp.Compile(pattern)
				if err != nil {
					return err
				}
				regexps = append(regexps, re)
			}
			return nil
		}
		for _, pattern := range patterns {
			checkError(addPattern(pattern))
		}
		if patternFile != "" {
			checkError(checkInputOutputFiles([]string{patternFile}, config.OutFile))
			noHighlight = true
			checkError(forEachLine(patternFile, func(pattern string) error {
				if pattern == "" {
					return nil
				}
				return addPattern(pattern)
			}))
		}
		if useRegexp {
			patternsMap = nil // Only needed to deduplicate patterns during compilation.
		}

		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")

		var writer *csvOutputWriter
		var outfhStd io.Writer
		var outfhFile *xopen.Writer
		var err error
		isstdin := isStdin(config.OutFile)
		outOpt := config.csvOutputOptions()
		if isstdin {
			outfhStd = colorable.NewColorableStdout()
			writer = newCSVOutputWriter(outfhStd, outOpt)
		} else {
			noHighlight = true
			outfhFile, err = xopen.Wopen(config.OutFile)
			checkError(err)
			defer closeOutput(outfhFile)
			writer = newCSVOutputWriter(outfhFile, outOpt)
		}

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
						log.Warningf("csvtk grep: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}

			csvReader.Read(ReadOption{
				FieldStr:    fieldStr,
				FuzzyFields: fuzzyFields,
			})

			var k string
			var ok bool

			var target string
			var hitOne, hit bool
			var reHit *regexp.Regexp
			var hitPattern string
			var i, j int
			var c string
			var buf bytes.Buffer
			var found []int

			checkFirstLine := true
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if checkFirstLine {
					checkFirstLine = false

					if !config.NoHeaderRow || record.IsHeaderRow {
						if config.NoOutHeader {
							continue
						}
						if printLineNumber {
							unshift(&record.All, "row")
						}
						checkError(writer.Write(record.All))
						continue
					}
				}

				// if verbose && record.Row&8191 == 0 {
				// 	log.Infof("processed records: %d", record.Row)
				// }

				hit = false
				for i, target = range record.Selected {
					hitOne = false
					if useRegexp {
						for index, re := range regexps {
							if re.MatchString(target) {
								hitOne = true
								reHit = re
								if deleteMatched && !invert {
									// Ordered input often matches the first remaining pattern.
									if index == 0 {
										regexps[0] = nil
										regexps = regexps[1:]
									} else {
										regexps = slices.Delete(regexps, index, index+1)
									}
								}
								break
							}
						}
					} else {
						k = target
						if ignoreCase {
							k = strings.ToLower(k)
						}
						if _, ok = patternsMap[k]; ok {
							hitOne = true
							hitPattern = target
							if deleteMatched && !invert {
								delete(patternsMap, k)
							}
						}
					}

					if hitOne {
						hit = true
						break
					}
				}

				if invert {
					if hit {
						continue
					}
				} else {
					if !hit {
						continue
					}
				}

				if !noHighlight && hitOne {
					for _, i = range record.Fields {
						i--
						c = record.All[i]

						if useRegexp {
							j = 0
							buf.Reset()

							for _, found = range reHit.FindAllStringIndex(c, -1) {
								buf.WriteString(c[j:found[0]])
								buf.WriteString(redText(c[found[0]:found[1]]))
								j = found[1]
							}
							buf.WriteString(c[j:])
							record.All[i] = buf.String()
						} else if c == hitPattern {
							record.All[i] = redText(c)
						}
					}
				}

				if printLineNumber {
					unshift(&record.All, strconv.Itoa(record.Row))
				}
				checkError(writer.Write(record.All))
			}

			readerReport(&config, csvReader, file)
		}
	},
}

var redText = color.New(color.FgHiRed).SprintFunc()

func init() {
	RootCmd.AddCommand(grepCmd)
	grepCmd.Flags().StringP("fields", "f", "1", `comma-separated key fields, column name or index. e.g. -f 1-3 or -f id,id2 or -F -f "group*"`)
	grepCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
	grepCmd.Flags().StringSliceP("pattern", "p", []string{""}, `query pattern (multiple values supported). Attention: use double quotation marks for patterns containing commas, e.g., -p '"A{2,}"'`)
	grepCmd.Flags().StringP("pattern-file", "P", "", `pattern files (one pattern per line)`)
	grepCmd.Flags().BoolP("ignore-case", "i", false, `ignore case`)
	grepCmd.Flags().BoolP("use-regexp", "r", false, `patterns are regular expressions`)
	grepCmd.Flags().BoolP("invert", "v", false, `invert match`)
	grepCmd.Flags().BoolP("no-highlight", "N", false, `no highlight`)
	// grepCmd.Flags().BoolP("verbose", "", false, `verbose output`)
	grepCmd.Flags().BoolP("line-number", "n", false, `print the line number as the first column ("row")`)
	grepCmd.Flags().BoolP("delete-matched", "", false, "delete a pattern right after it is matched; this keeps the first matching data and speeds up searches with regular expressions")
}
