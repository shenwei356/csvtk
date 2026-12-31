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
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shenwei356/xopen"
)

// Record is a CSV/TSV record
type Record struct {
	Line int // line number, if the original file contains blank lines, the number would be inaccurate.
	Row  int // the row number, header row skipped
	Err  error

	IsHeaderRow        bool // is current record the header row
	SelectWithColnames bool // wether user use colnames to select fields

	All      []string
	Fields   []int    // selected fields
	Selected []string // selected columns
}

// CSVReader is
type CSVReader struct {
	file string
	fh   *xopen.Reader

	quiet bool // Suppress reader warnings according to the global quiet setting.

	NoHeaderRow   bool
	ShowRowNumber bool

	Reader     *csv.Reader
	blankLines *blankLineReader // Set only for readers with --keep-blank-lines.

	Ch chan Record

	IgnoreEmptyRow        bool
	IgnoreIllegalRow      bool
	NumEmptyRows          []int // Row numbers of ignored empty rows, retained for warnings.
	NumIllegalRows        []int // Row numbers of ignored illegal rows, retained for warnings.
	SkippedEmptyRows      int   // Total ignored empty rows, including in quiet mode.
	SkippedIllegalRows    int   // Total ignored illegal rows, including in quiet mode.
	omitSkippedRowNumbers bool  // Quiet readers count skipped rows without retaining their positions.
}

// NewCSVReader opens a CSV input with the default parsing behavior.
func NewCSVReader(file string) (*CSVReader, error) {
	return newCSVReader(file, false, 0)
}

func newCSVReader(file string, keepBlankLines bool, comment rune) (*CSVReader, error) {
	fh, err := xopen.Ropen(file)
	if err != nil {
		// if err == xopen.ErrNoContent {
		// 	return nil, fmt.Errorf("empty file: %s", file)
		// }

		return nil, err
	}

	var source io.Reader = fh
	var blankLines *blankLineReader
	if keepBlankLines {
		blankLines = &blankLineReader{source: bufio.NewReader(fh), comment: comment}
		source = blankLines
	}
	reader := csv.NewReader(source)

	ch := make(chan Record, 128)

	csvReader := &CSVReader{
		file:       file,
		fh:         fh,
		Reader:     reader,
		blankLines: blankLines,
		Ch:         ch,
	}
	return csvReader, nil
}

// blankLineReader supplies at most one physical line per Read so csv.Reader
// cannot buffer the start of the next record before CSVReader knows its width.
// The parser still decides where each record ends, including quoted fields.
type blankLineReader struct {
	source       *bufio.Reader
	comment      rune
	recordStart  bool   // Convert a blank line only before any field has started.
	continuation bool   // The next source chunk continues an oversized line.
	pending      []byte // Unread portion of the source chunk or the quoted field.
	pendingErr   error  // Report the source error after returning the pending bytes.
}

// Quoted empty records reuse the input line ending. Read only copies these bytes.
var (
	emptyFieldLF   = []byte("\"\"\n")
	emptyFieldCRLF = []byte("\"\"\r\n")
)

// Read forwards a line or part of a long line, quoting standalone blank rows.
func (r *blankLineReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(r.pending) == 0 {
		line, err := r.source.ReadSlice('\n')
		if r.recordStart && !r.continuation && len(line) > 0 {
			switch string(line) {
			case "\n":
				line = emptyFieldLF
				r.recordStart = false
			case "\r\n":
				line = emptyFieldCRLF
				r.recordStart = false
			default:
				first, _ := utf8.DecodeRune(line)
				// Comments can precede a record without starting its first field.
				r.recordStart = r.comment != 0 && first == r.comment
			}
		}
		r.continuation = err == bufio.ErrBufferFull
		if r.continuation {
			err = nil
		}
		r.pending, r.pendingErr = line, err
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	if len(r.pending) == 0 {
		return n, r.pendingErr
	}
	return n, nil
}

// ReadOption configures column selection and optional record limits.
type ReadOption struct {
	ExactFields                    int    // Required resolved field count; 0 allows any number of fields.
	MaxRecords                     uint64 // Maximum valid records to emit, including header; 0 means unlimited.
	FieldStr                       string
	FieldStrSep                    string
	FuzzyFields                    bool
	IgnoreFieldCase                bool
	DoNotAllowDuplicatedColumnName bool
	UniqColumn                     bool // deduplicate columns matched by multiple fuzzy column names
	AllowMissingColumn             bool // allow missing column
	BlankMissingColumn             bool
	ShowRowNumber                  bool

	Verbose bool
}

// Read emits records asynchronously and closes the input before closing Ch.
// Callers must consume Ch to completion; use MaxRecords for prefix reads.
func (csvReader *CSVReader) Read(opt ReadOption) {
	go func() {
		fieldStr := opt.FieldStr
		if fieldStr == "" {
			fieldStr = "1-"
		}
		fieldStrSep := opt.FieldStrSep
		if fieldStrSep == "" {
			fieldStrSep = ","
		}
		fuzzyFields := opt.FuzzyFields
		ignoreFieldCase := opt.IgnoreFieldCase
		uniqColumn := opt.UniqColumn
		allowMissingColumn := opt.AllowMissingColumn
		blankMissingColumn := opt.BlankMissingColumn
		if blankMissingColumn && !allowMissingColumn {
			allowMissingColumn = true
		}
		showRowNumber := opt.ShowRowNumber
		doNotAllowDuplicatedColumnName := opt.DoNotAllowDuplicatedColumnName

		defer func() {
			// Release the input before consumers observe the end of the channel.
			csvReader.fh.Close()
			close(csvReader.Ch)
		}()

		fields, colnames, negativeFields, needParseHeaderRow, x2ends := parseFields(fieldStr, fieldStrSep, csvReader.NoHeaderRow, !csvReader.quiet)
		var fieldsMap map[int]struct{}

		selectWithColnames := len(fields) == 0

		if len(fields) > 0 && negativeFields {
			fieldsMap = make(map[int]struct{}, len(fields))
			for _, f := range fields {
				fieldsMap[f*-1] = struct{}{}
			}
		}

		parseHeaderRow := needParseHeaderRow  // parsing header row
		parseHeaderRow2 := needParseHeaderRow // parsing header row
		handleHeaderRow := len(colnames) > 0
		var colnames2fileds map[string][]int // column name -> []field
		var colnamesMap map[string]*regexp.Regexp

		var missingNames []string // Missing selectors in output order, independent of duplicate expansion.
		var ignoreFields []bool   // only used for allowMissingColumn
		checkFields := true
		var items []string
		var noRecord bool
		var i, f int
		var col string
		var ok bool
		var re *regexp.Regexp

		var notBlank bool
		var data string
		var lineNum, row int
		ignoreIllegalRow := csvReader.IgnoreIllegalRow
		ignoreEmptyRow := csvReader.IgnoreEmptyRow

		var record []string
		var err error
		var isHeaderRow bool
		var numRecords uint64
		var singleColumn bool // Variable-width readers cannot infer this from FieldsPerRecord.

		// Limit parsing in the producer so prefix consumers can finish without
		// leaving a blocked sender or reading another record from an open pipe.
		for opt.MaxRecords == 0 || numRecords < opt.MaxRecords {
			if csvReader.blankLines != nil {
				csvReader.blankLines.recordStart = singleColumn
			}
			inferWidth := csvReader.Reader.FieldsPerRecord == 0
			record, err = csvReader.Reader.Read()
			if err == io.EOF {
				break
			}

			lineNum++
			// Empty rows do not define the table width. A width mismatch alone
			// must not prevent -E from skipping an otherwise valid empty record.
			if ignoreEmptyRow && record != nil && (err == nil || errors.Is(err, csv.ErrFieldCount)) {
				notBlank = false
				for _, data = range record {
					if data != "" {
						notBlank = true
						break
					}
				}
				if !notBlank {
					if inferWidth {
						csvReader.Reader.FieldsPerRecord = 0
					}
					csvReader.SkippedEmptyRows++
					if !csvReader.omitSkippedRowNumbers {
						csvReader.NumEmptyRows = append(csvReader.NumEmptyRows, lineNum)
					}
					continue
				}
			}
			if err != nil {
				// Only CSV syntax/width errors are recoverable. Retrying a persistent
				// I/O or decompression error can loop forever and grow the warning list.
				var parseErr *csv.ParseError
				if ignoreIllegalRow && errors.As(err, &parseErr) {
					if inferWidth {
						csvReader.Reader.FieldsPerRecord = 0 // A partial record cannot define the table width.
					}
					csvReader.SkippedIllegalRows++
					if !csvReader.omitSkippedRowNumbers {
						csvReader.NumIllegalRows = append(csvReader.NumIllegalRows, lineNum)
					}
					continue
				}
				csvReader.Ch <- Record{
					Line: lineNum,
					Err:  err,
				}
				return
			}

			if record == nil {
				continue
			}

			// ------------------------------------------------------------------

			isHeaderRow = false

			if parseHeaderRow { // parsing header row
				isHeaderRow = true

				if len(fields) == 0 { // user gives the colnames
					// colnames
					colnames2fileds = make(map[string][]int, len(record))
					for i, col = range record {
						if ignoreFieldCase {
							col = strings.ToLower(col)
						}
						if _, ok = colnames2fileds[col]; !ok {
							colnames2fileds[col] = []int{i + 1}
						} else {
							colnames2fileds[col] = append(colnames2fileds[col], i+1)
						}
					}

					// colnames from user
					colnamesMap = make(map[string]*regexp.Regexp, len(colnames))
					for _, col = range colnames {
						if ignoreFieldCase {
							col = strings.ToLower(col)
						}
						if !fuzzyFields {
							if negativeFields {
								if _, ok = colnames2fileds[col[1:]]; !ok {
									if !allowMissingColumn {
										checkError(fmt.Errorf(`column "%s" not existed in file: %s`, col[1:], csvReader.file))
									}
								} else if doNotAllowDuplicatedColumnName && len(colnames2fileds[col[1:]]) > 1 {
									checkError(fmt.Errorf("the selected colname is duplicated in the input data: %s", col))
								}
							} else {
								if _, ok = colnames2fileds[col]; !ok {
									if !allowMissingColumn {
										checkError(fmt.Errorf(`column "%s" not existed in file: %s`, col, csvReader.file))
									}
								} else if doNotAllowDuplicatedColumnName && len(colnames2fileds[col]) > 1 {
									checkError(fmt.Errorf("the selected colname is duplicated in the input data: %s", col))
								}
							}
						}
						// Literal column names need no regexp syntax or escaping.
						name := col
						if negativeFields {
							name = col[1:]
						}
						colnamesMap[name] = nil
						if fuzzyFields {
							colnamesMap[name] = fuzzyField2Regexp(name)
						}
					}

					// matching colnames
					if negativeFields {
						for columnIndex, columnName := range record {
							col = columnName
							if ignoreFieldCase {
								col = strings.ToLower(col)
							}

							ok = false
							if fuzzyFields {
								for _, re = range colnamesMap {
									if re.MatchString(col) {
										ok = true
										break
									}
								}
							} else {
								_, ok = colnamesMap[col]
							}

							if !ok {
								fields = append(fields, columnIndex+1)
							}
						}
					} else {
						if fuzzyFields {
							var flags map[int]interface{}
							if uniqColumn {
								flags = make(map[int]interface{}, len(record))
							}
							for _, col = range colnames {
								if ignoreFieldCase {
									col = strings.ToLower(col)
								}

								for columnIndex, col2 := range record {
									if ignoreFieldCase {
										col2 = strings.ToLower(col2)
									}

									if colnamesMap[col].MatchString(col2) {
										i = columnIndex + 1
										if uniqColumn {
											if _, ok = flags[i]; !ok {
												fields = append(fields, i)
												flags[i] = struct{}{}
											}
										} else {
											fields = append(fields, i)
										}
									}
								}
							}
						} else {
							for _, name := range colnames {
								col = name
								if ignoreFieldCase {
									col = strings.ToLower(col)
								}
								if len(colnames2fileds[col]) > 0 {
									fields = append(fields, colnames2fileds[col]...)
								} else if blankMissingColumn {
									fields = append(fields, -1)
									missingNames = append(missingNames, name)
								}
							}
						}
					}
				} else {
					if len(x2ends) > 0 { // user use 1-.
						fields1 := make([]int, 0, len(record))

						for i, f := range fields {
							if v, ok := x2ends[i]; ok && v == f {
								if negativeFields {
									for i = -f; i <= len(record); i++ {
										fields1 = append(fields1, i*-1)
									}
								} else {
									for i = f; i <= len(record); i++ {
										fields1 = append(fields1, i)
									}
								}
							} else {
								fields1 = append(fields1, f)
							}
						}
						fields = fields1
					}

					if ignoreFields == nil {
						ignoreFields = make([]bool, len(fields))
					}
					for i, f = range fields {
						if f > len(record) {
							if !allowMissingColumn {
								checkError(fmt.Errorf(`field (%d) out of range (%d) in file: %s`, f, len(record), csvReader.file))
							} else {
								ignoreFields[i] = true
							}
						}
					}

					if negativeFields {
						for _, f = range fields { // update fieldsMap
							fieldsMap[f*-1] = struct{}{}
						}

						fields2 := make([]int, 0, len(fields))
						var ok bool
						for i = range record {
							if _, ok = fieldsMap[i+1]; !ok {
								fields2 = append(fields2, i+1)
							}
						}
						fields = fields2
					}
				}

				checkError(validateSelectedFieldCount(len(fields), opt.ExactFields))
				if len(fields) == 0 {
					noRecord = true
					break
				}

				checkFields = false
				parseHeaderRow = false
			} else {
				row++
			}

			if checkFields {
				if len(x2ends) > 0 { // user use 1-.
					fields1 := make([]int, 0, len(record))

					for i, f := range fields {
						if v, ok := x2ends[i]; ok && v == f {
							if negativeFields {
								for i = -f; i <= len(record); i++ {
									fields1 = append(fields1, i*-1)
								}
							} else {
								for i = f; i <= len(record); i++ {
									fields1 = append(fields1, i)
								}
							}
						} else {
							fields1 = append(fields1, f)
						}
					}
					fields = fields1
				}

				if ignoreFields == nil {
					ignoreFields = make([]bool, len(fields))
				}
				for i, f = range fields {
					if f > len(record) {
						if !allowMissingColumn {
							checkError(fmt.Errorf(`field (%d) out of range (%d) in file: %s`, f, len(record), csvReader.file))
						} else {
							ignoreFields[i] = true
						}
					}
				}

				if negativeFields {
					for _, f = range fields { // update fieldsMap
						fieldsMap[f*-1] = struct{}{}
					}

					fields2 := make([]int, 0, len(fields))
					var ok bool
					for i := range record {
						if _, ok = fieldsMap[i+1]; !ok {
							fields2 = append(fields2, i+1)
						}
					}
					fields = fields2
					// Exclusion replaces the requested fields with valid physical columns.
					ignoreFields = make([]bool, len(fields))
				}

				checkError(validateSelectedFieldCount(len(fields), opt.ExactFields))
				if len(fields) == 0 {
					noRecord = true
					break
				}

				checkFields = false
			}

			if numRecords == 0 {
				singleColumn = len(record) == 1
			}
			items = make([]string, 0, len(fields))
			numRecords++

			if showRowNumber {
				if parseHeaderRow2 {
					items = append(items, "row")
					parseHeaderRow2 = false
				} else {
					items = append(items, strconv.Itoa(row))
				}
			}

			if allowMissingColumn {
				for i, f = range fields {
					if needParseHeaderRow { // using column
						if f == 0 || f > len(record) || f < 0 {
							if blankMissingColumn {
								if handleHeaderRow {
									items = append(items, missingNames[0])
									missingNames = missingNames[1:]
								} else {
									items = append(items, "")
								}

							}
							continue
						}
					} else {
						if ignoreFields[i] {
							if blankMissingColumn {
								items = append(items, "")
							}
							continue
						} else {

						}
					}

					items = append(items, record[f-1])
				}

				if handleHeaderRow {
					handleHeaderRow = false
				}

				csvReader.Ch <- Record{
					Line:     lineNum,
					Row:      row,
					All:      record, // copied values
					Fields:   fields, // the first variable
					Selected: items,  // copied values

					IsHeaderRow:        isHeaderRow,
					SelectWithColnames: selectWithColnames,
				}

				continue
			}

			if noRecord {
				break
			}

			for _, f = range fields {
				if f > len(record) { //  only occur when records have a variable number of fields
					items = append(items, "")
				} else {
					items = append(items, record[f-1])
				}
			}

			csvReader.Ch <- Record{
				Line:     lineNum,
				Row:      row,
				All:      record, // copied values
				Fields:   fields, // the first variable
				Selected: items,  // copied values. Warning: if showRowNumber is true, the first vlaue is the row number

				IsHeaderRow:        isHeaderRow,
				SelectWithColnames: selectWithColnames,
			}
		}
	}()
}

func parseFields(
	fieldsStr string,
	fieldsStrSep string,
	noHeaderRow bool,
	verbose bool,
) (
	[]int, // fields
	[]string, // colnames
	bool, // negativeFields
	bool, // parseHeaderRow
	map[int]int, // x2ends
) {
	var fields []int
	var colnames []string
	var parseHeaderRow bool
	var negativeFields bool
	var x2ends map[int]int // Map each open range's index in fields to its starting field.
	if strings.Split(fieldsStr, fieldsStrSep)[0] == "" {
		checkError(fmt.Errorf("the first field should not be empty: %s", fieldsStr))
	}
	firstField := reFields.FindAllStringSubmatch(strings.Split(fieldsStr, fieldsStrSep)[0], -1)[0][1]
	if reIntegers.MatchString(firstField) {
		fields = []int{}
		fieldsStrs := strings.Split(fieldsStr, fieldsStrSep)
		for _, s := range fieldsStrs {
			found := reIntegerRange.FindAllStringSubmatch(s, -1)
			if len(found) > 0 { // field range
				start, err := strconv.Atoi(found[0][1])
				if err != nil {
					checkError(fmt.Errorf("fail to parse field range: %s. it should be an integer", found[0][1]))
				}

				if found[0][2] == "" {
					fields = append(fields, start)
					if x2ends == nil {
						x2ends = make(map[int]int, 8)
					}
					x2ends[len(fields)-1] = start
					continue
				}

				end, err := strconv.Atoi(found[0][2])
				if err != nil {
					checkError(fmt.Errorf("fail to parse field range: %s. it should be an integer", found[0][2]))
				}
				if start == 0 || end == 0 {
					checkError(fmt.Errorf("no 0 allowed in field range: %s", s))
				}

				if start < 0 && end < 0 {
					if start < end {
						for i := start; i <= end; i++ {
							fields = append(fields, i)
						}
					} else {
						for i := end; i <= start; i++ {
							fields = append(fields, i)
						}
					}
				} else if start > 0 && end > 0 {
					if start >= end {
						checkError(fmt.Errorf("invalid field range: %s. start (%d) should be less than end (%d)", s, start, end))
					}
					for i := start; ; i++ {
						fields = append(fields, i)
						// Stop before incrementing the largest representable integer.
						if i == end {
							break
						}
					}
				} else {
					checkError(fmt.Errorf("invalid field range: %s. start (%d) and end (%d) should be both > 0 or < 0", s, start, end))
				}
			} else {
				field, err := strconv.Atoi(s)
				if err != nil {
					checkError(fmt.Errorf("failed to parse %s as a field number, you may mix the use of field numbers and column names", s))
				}
				fields = append(fields, field)
			}
		}

		for _, f := range fields {
			// Exclusion expansion negates field numbers; MinInt has no positive counterpart.
			if f == -int(^uint(0)>>1)-1 {
				checkError(fmt.Errorf("field number out of range: %d", f))
			}
			if f == 0 {
				checkError(fmt.Errorf(`field should not be 0`))
			} else if f < 0 {
				negativeFields = true
			} else {
				if negativeFields {
					checkError(fmt.Errorf(`fields should not be mixed with positive and negative fields`))
				}
			}
		}
		// 2 pass check
		if negativeFields {
			for _, f := range fields {
				if f > 0 {
					checkError(fmt.Errorf(`fields should not be mixed with positive and negative fields`))
				}
			}
		}

		if !noHeaderRow {
			parseHeaderRow = true
		}
	} else {
		colnames = strings.Split(fieldsStr, fieldsStrSep)
		for i, f := range colnames {
			if f == "" {
				checkError(fmt.Errorf(`%s filed should not be empty: %s`, nth(i+1), fieldsStr))
			} else if f[0] == '-' {
				negativeFields = true
			} else {
				if negativeFields {
					checkError(fmt.Errorf(`filed should not fixed with positive and negative fields`))
				}
			}
		}
		// 2 pass check
		if negativeFields {
			for _, f := range colnames {
				if f[0] != '-' {
					checkError(fmt.Errorf(`filed should not fixed with positive and negative fields`))
				}
			}
		}
		if noHeaderRow {
			if verbose {
				log.Warningf("colnames detected, flag -H (--no-header-row) ignored")
			}
		}
		parseHeaderRow = true
	}
	return fields, colnames, negativeFields, parseHeaderRow, x2ends
}

func fuzzyField2Regexp(field string) *regexp.Regexp {
	// Only "*" is a wildcard in a fuzzy field; every other character is
	// literal, so a column named "a.b1" is not matched by "a.b*" via "axb1",
	// and a name holding "[" does not break regexp compilation.
	parts := strings.Split(field, "*")
	for i, part := range parts {
		parts[i] = regexp.QuoteMeta(part)
	}
	re, err := regexp.Compile("(?s)^" + strings.Join(parts, ".*?") + "$")
	checkError(err)
	return re
}

func readerReport(config *Config, csvReader *CSVReader, file string) {
	if csvReader == nil {
		return
	}
	if config.IgnoreEmptyRow && csvReader.SkippedEmptyRows > 0 && config.Verbose {
		log.Warningf("file '%s': %d empty rows ignored: %d", file, csvReader.SkippedEmptyRows, csvReader.NumEmptyRows)
	}
	if config.IgnoreIllegalRow && csvReader.SkippedIllegalRows > 0 && config.Verbose {
		log.Warningf("file '%s': %d illegal rows ignored: %d", file, csvReader.SkippedIllegalRows, csvReader.NumIllegalRows)
	}
}

// the result is 1-based
func fieldRange(nFields int, _range string) []int {
	found := reIntegerRange.FindAllStringSubmatch(_range, -1)
	if len(found) == 0 {
		return nil
	}

	fields := make([]int, 0, 8)

	start, err := strconv.Atoi(found[0][1])
	if err != nil {
		checkError(fmt.Errorf("fail to parse field range: %s. it should be an integer", found[0][1]))
	}
	if start > nFields {
		checkError(fmt.Errorf("invalid field range: %s. start (%d) should be less than the number of columns (%d)", _range, start, nFields))
	}
	if start < -nFields {
		checkError(fmt.Errorf("field range %s is out of range for %d columns", _range, nFields))
	}

	if found[0][2] == "" {
		if start == 0 {
			checkError(fmt.Errorf("no 0 allowed in field range: %s", _range))
		}

		if start < 0 {
			for i := nFields + 1 + start; i <= nFields; i++ {
				fields = append(fields, i)
			}
		} else {
			for i := start; i <= nFields; i++ {
				fields = append(fields, i)
			}
		}
		return fields
	}

	end, err := strconv.Atoi(found[0][2])
	if err != nil {
		checkError(fmt.Errorf("fail to parse field range: %s. it should be an integer", found[0][2]))
	}
	if end > nFields || end < -nFields {
		checkError(fmt.Errorf("field range %s is out of range for %d columns", _range, nFields))
	}
	if start == 0 || end == 0 {
		checkError(fmt.Errorf("no 0 allowed in field range: %s", _range))
	}

	if start < 0 && end < 0 {
		if start < end {
			for i := start; i <= end; i++ {
				fields = append(fields, nFields+1+i)
			}
		} else {
			for i := end; i <= start; i++ {
				fields = append(fields, nFields+1+i)
			}
		}
	} else if start > 0 && end > 0 {
		if start >= end {
			checkError(fmt.Errorf("invalid field range: %s. start (%d) should be less than end (%d)", _range, start, end))
		}
		for i := start; i <= end; i++ {
			fields = append(fields, i)
		}
	} else {
		checkError(fmt.Errorf("invalid field range: %s. start (%d) and end (%d) should be both > 0 or < 0", _range, start, end))
	}

	return fields
}

// validateSelectedFieldCount checks command contracts after ranges and names resolve.
func validateSelectedFieldCount(actual, expected int) error {
	if expected > 0 && actual != expected {
		return fmt.Errorf("expected %d selected fields, got %d", expected, actual)
	}
	return nil
}
