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
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pkg/errors"
	"github.com/shenwei356/util/pathutil"
	"github.com/shenwei356/util/stringutil"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

func checkError(err error) {
	if err != nil {
		log.Error(err)
		os.Exit(-1)
	}
}

func checkWriteString(out io.Writer, s string) {
	_, err := io.WriteString(out, s)
	checkError(err)
}

func checkFprintf(out io.Writer, format string, args ...interface{}) {
	_, err := fmt.Fprintf(out, format, args...)
	checkError(err)
}

func makeOutputParent(path string, perm os.FileMode) error {
	// Preserve symlink traversal when the original path contains "..".
	dir, _ := filepath.Split(path)
	if dir == "" {
		return nil
	}
	return os.MkdirAll(dir, perm)
}

// closeOutput reports errors from the final buffered writes and compression
// trailers. Call it with defer, after the output has been opened successfully.
func closeOutput(out io.Closer) {
	checkError(out.Close())
}

// encodeFields keeps field boundaries unambiguous even when values contain the
// separator text previously used by commands that group on multiple fields.
func encodeFields(fields []string, ignoreCase bool) string {
	var b strings.Builder
	for _, field := range fields {
		if ignoreCase {
			field = strings.ToLower(field)
		}
		b.WriteString(strconv.Itoa(len(field)))
		b.WriteByte(':')
		b.WriteString(field)
	}
	return b.String()
}

// decodeFields is only called with keys produced by encodeFields.
func decodeFields(key string) []string {
	fields := make([]string, 0, 2)
	for len(key) > 0 {
		sep := strings.IndexByte(key, ':')
		if sep < 0 {
			panic("invalid encoded fields")
		}
		n, err := strconv.Atoi(key[:sep])
		key = key[sep+1:]
		if err != nil || n < 0 || n > len(key) {
			panic("invalid encoded fields")
		}
		fields = append(fields, key[:n])
		key = key[n:]
	}
	return fields
}

func hasEmptyField(fields []string) bool {
	for _, field := range fields {
		if field == "" {
			return true
		}
	}
	return false
}

// encodeFilenameFields escapes bytes that could make field boundaries
// ambiguous or turn data into path components. Common alphanumeric names stay
// readable; percent escapes are themselves escaped.
func encodeFilenameFields(fields []string, ignoreCase bool) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i, field := range fields {
		if i > 0 {
			b.WriteByte('-')
		}
		if ignoreCase {
			field = strings.ToLower(field)
		}
		for j := 0; j < len(field); j++ {
			c := field[j]
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
				b.WriteByte(c)
			} else {
				b.WriteByte('%')
				b.WriteByte(hex[c>>4])
				b.WriteByte(hex[c&15])
			}
		}
	}
	name := b.String()
	// Windows reserves these names even when a file extension is present.
	upper := strings.ToUpper(name)
	if upper == "CON" || upper == "PRN" || upper == "AUX" || upper == "NUL" ||
		len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) && upper[3] >= '1' && upper[3] <= '9' {
		return "%" + name
	}
	return name
}

// Check every input before any command can truncate its destination.
func checkInputFile(file string) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("input is a directory: %s", file)
	}
	return nil
}

func getFileList(args []string, checkFile bool) []string {
	files := make([]string, 0, 1000)
	if len(args) == 0 {
		files = append(files, "-")
	} else {
		for _, file := range args {
			if isStdin(file) {
				continue
			}
			if !checkFile {
				continue
			}
			checkError(checkInputFile(file))
		}
		files = args
	}
	return files
}

func getFileListFromFile(file string, checkFile bool) ([]string, error) {
	var fh *os.File
	var err error
	if file == "-" {
		fh = os.Stdin
	} else {
		fh, err = os.Open(file)
		if err != nil {
			return nil, fmt.Errorf("read file list from '%s': %s", file, err)
		}
	}

	// Keep stdin open for later file identity checks, including split --force.
	if file != "-" {
		defer fh.Close()
	}
	reader, err := xopen.Buf(struct{ io.Reader }{fh})
	if err == xopen.ErrNoContent {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read file list from %q: %w", file, err)
	}
	var lists []string
	err = readLines(reader, file, func(path string) error {
		if strings.TrimSpace(path) == "" {
			return nil
		}
		if checkFile && !isStdin(path) {
			if err := checkInputFile(path); err != nil {
				return fmt.Errorf("check file '%s': %w", path, err)
			}
		}
		lists = append(lists, path)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read file list from '%s': %w", file, err)
	}
	return lists, nil
}

func getFileListFromArgsAndFile(cmd *cobra.Command, args []string, checkFileFromArgs bool, flag string, checkFileFromFile bool) []string {
	infileList := getFlagString(cmd, flag)
	files := getFileList(args, checkFileFromArgs)
	if infileList != "" {
		_files, err := getFileListFromFile(infileList, checkFileFromFile)
		checkError(err)
		if len(_files) == 0 {
			if !getFlagBool(cmd, "quiet") {
				log.Warningf("no files found in file list: %s", infileList)
			}
		} else if len(args) == 0 { // Replace only the implicit stdin input.
			files = _files
		} else {
			files = append(files, _files...)
		}
	}
	// Reject aliases before any command opens its output with truncation.
	checkError(checkCommandOutputFiles(cmd, files, getFlagString(cmd, "out-file")))
	return files
}

// checkCommandOutputFiles protects primary inputs and the file list, including derived output paths.
func checkCommandOutputFiles(cmd *cobra.Command, files []string, output string) error {
	if err := checkInputOutputFiles(files, output); err != nil {
		return err
	}
	if list := getFlagString(cmd, "infile-list"); list != "" {
		return checkInputOutputFiles([]string{list}, output)
	}
	return nil
}

// checkInputOutputFiles compares file identities, including symlinks and hardlinks.
// Only regular files need protection; streams and output directories are unchanged.
func checkInputOutputFiles(files []string, output string) error {
	if isStdin(output) {
		return nil
	}
	outInfo, err := os.Stat(output)
	if os.IsNotExist(err) {
		// MkdirAll may make a previously missing path such as new/../in.csv
		// refer to an input. Check the raw prefix without cleaning symlinks.
		if i := strings.LastIndex(filepath.ToSlash(output), "/../"); i >= 0 {
			if _, err := os.Stat(output[:i+len("/..")]); err != nil {
				return fmt.Errorf("output %q traverses a missing directory before ..: %w", output, err)
			}
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !outInfo.Mode().IsRegular() {
		return nil
	}
	for _, file := range files {
		var inInfo os.FileInfo
		if isStdin(file) {
			inInfo, err = os.Stdin.Stat()
		} else {
			inInfo, err = os.Stat(file)
		}
		if err != nil {
			return err
		}
		if os.SameFile(inInfo, outInfo) {
			return fmt.Errorf("input %q and output %q are the same file; use a different output file", file, output)
		}
	}
	return nil
}

func getFlagInt(cmd *cobra.Command, flag string) int {
	value, err := cmd.Flags().GetInt(flag)
	checkError(err)
	return value
}

func getFlagPositiveInt(cmd *cobra.Command, flag string) int {
	value, err := cmd.Flags().GetInt(flag)
	checkError(err)
	if value <= 0 {
		checkError(fmt.Errorf("value of flag --%s should be greater than 0", flag))
	}
	return value
}

func getFlagPositiveFloat64(cmd *cobra.Command, flag string) float64 {
	value, err := cmd.Flags().GetFloat64(flag)
	checkError(err)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		checkError(fmt.Errorf("value of flag --%s should be finite", flag))
	}
	if value <= 0 {
		checkError(fmt.Errorf("value of flag --%s should be greater than 0", flag))
	}
	return value
}

// The smallest positive float64, 2^-1074, needs 1074 decimal places for exact output.
const maxDecimalWidth = 1074

func addDecimalWidthFlag(cmd *cobra.Command, short string) {
	cmd.Flags().IntP("decimal-width", short, 2, fmt.Sprintf("number of decimal places (0-%d)", maxDecimalWidth))
}

func getDecimalWidth(cmd *cobra.Command) int {
	width := getFlagNonNegativeInt(cmd, "decimal-width")
	if width > maxDecimalWidth {
		checkError(fmt.Errorf("--decimal-width must be at most %d", maxDecimalWidth))
	}
	return width
}

func getFlagNonNegativeInt(cmd *cobra.Command, flag string) int {
	value, err := cmd.Flags().GetInt(flag)
	checkError(err)
	if value < 0 {
		checkError(fmt.Errorf("value of flag --%s should be greater than or equal to 0", flag))
	}
	return value
}

func getFlagNonNegativeFloat64(cmd *cobra.Command, flag string) float64 {
	value, err := cmd.Flags().GetFloat64(flag)
	checkError(err)
	if math.IsNaN(value) || math.IsInf(value, 0) {
		checkError(fmt.Errorf("value of flag --%s should be finite", flag))
	}
	if value < 0 {
		checkError(fmt.Errorf("value of flag --%s should be greater than or equal to 0", flag))
	}
	return value
}

func getFlagBool(cmd *cobra.Command, flag string) bool {
	value, err := cmd.Flags().GetBool(flag)
	checkError(err)
	return value
}

func getFlagString(cmd *cobra.Command, flag string) string {
	value, err := cmd.Flags().GetString(flag)
	checkError(err)
	return value
}

func getFlagCommaSeparatedStrings(cmd *cobra.Command, flag string) []string {
	value, err := cmd.Flags().GetString(flag)
	checkError(err)
	return stringutil.Split(value, ",")
}

func getFlagSemicolonSeparatedStrings(cmd *cobra.Command, flag string) []string {
	value, err := cmd.Flags().GetString(flag)
	checkError(err)
	return stringutil.Split(value, ";")
}

func getFlagCommaSeparatedInts(cmd *cobra.Command, flag string) []int {
	filedsStrList := getFlagCommaSeparatedStrings(cmd, flag)
	fields := make([]int, len(filedsStrList))
	for i, value := range filedsStrList {
		v, err := strconv.Atoi(value)
		if err != nil {
			checkError(fmt.Errorf("value of flag --%s should be comma separated integers", flag))
		}
		fields[i] = v
	}
	return fields
}

func getFlagRune(cmd *cobra.Command, flag string) rune {
	value, err := cmd.Flags().GetString(flag)
	checkError(err)
	if !utf8.ValidString(value) {
		checkError(fmt.Errorf("value of flag --%s should be valid UTF-8", flag))
	}
	if utf8.RuneCountInString(value) > 1 {
		checkError(fmt.Errorf("value of flag --%s should has length of 1", flag))
	}
	var v rune
	for _, r := range value {
		v = r
		break
	}
	return v
}

func isValidCSVDelimiter(r rune) bool {
	return r != 0 && r != '"' && r != '\r' && r != '\n' && utf8.ValidRune(r) && r != utf8.RuneError
}

func getFlagFloat64(cmd *cobra.Command, flag string) float64 {
	value, err := cmd.Flags().GetFloat64(flag)
	checkError(err)
	return value
}

func getFlagInt64(cmd *cobra.Command, flag string) int64 {
	value, err := cmd.Flags().GetInt64(flag)
	checkError(err)
	return value
}

func getFlagStringSlice(cmd *cobra.Command, flag string) []string {
	value, err := cmd.Flags().GetStringSlice(flag)
	checkError(err)
	return value
}

func getFlagStringSliceAsInts(cmd *cobra.Command, flag string) []int {
	values, err := cmd.Flags().GetStringSlice(flag)
	checkError(err)

	ints := make([]int, len(values))
	for i, s := range values {
		v, err := strconv.Atoi(s)
		if err != nil {
			checkError(fmt.Errorf("the value of %s should be a number: %s", flag, s))
		}
		ints[i] = v
	}
	return ints
}

func unshift(list *[]string, val string) {
	if len(*list) == 0 {
		list = &[]string{val}
		return
	}
	*list = append(*list, "")
	copy((*list)[1:], (*list)[0:len(*list)-1])
	(*list)[0] = val
}

// Config is the struct containing all global flags
type Config struct {
	Verbose bool

	NumCPUs int

	Delimiter    rune
	OutDelimiter rune
	// QuoteChar   rune
	CommentChar rune
	LazyQuotes  bool

	Tabs        bool
	OutTabs     bool
	NoHeaderRow bool
	NoOutHeader bool

	ShowRowNumber bool

	OutFile string

	IgnoreEmptyRow   bool
	KeepBlankLines   bool // Preserve physical blank records after detecting a single input column.
	IgnoreIllegalRow bool

	QuoteAll bool

	ImmediateOutput bool // Flush output after each record or raw chunk.

	Version bool
}

func isTrue(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "0" || strings.ToLower(s) == "false" {
		return false
	}
	return true
}

func getConfigs(cmd *cobra.Command) Config {
	if getFlagBool(cmd, "version") {
		fmt.Printf("csvtk v%s\n", VERSION)
		os.Exit(0)
	}

	var val string

	var tabs bool
	if val = os.Getenv("CSVTK_T"); val != "" {
		tabs = isTrue(val)
	} else if filepath.Base(os.Args[0]) == "tsvtk" {
		tabs = true
	} else {
		tabs = getFlagBool(cmd, "tabs")
	}

	var noHeaderRow bool
	if val = os.Getenv("CSVTK_H"); val != "" {
		noHeaderRow = isTrue(val)
	} else {
		noHeaderRow = getFlagBool(cmd, "no-header-row")
	}

	var verbose bool
	if val = os.Getenv("CSVTK_QUIET"); val != "" {
		verbose = !isTrue(val)
	} else {
		verbose = !getFlagBool(cmd, "quiet")
	}

	threads := getFlagPositiveInt(cmd, "num-cpus")
	if threads >= 1000 {
		checkError(fmt.Errorf("are your seriously? %d threads? It will exhaust your RAM", threads))
	} else if threads < 1 {
		threads = runtime.NumCPU()
	}

	config := Config{
		Verbose: verbose,
		NumCPUs: threads,

		Delimiter:    getFlagRune(cmd, "delimiter"),
		OutDelimiter: getFlagRune(cmd, "out-delimiter"),
		// QuoteChar:   getFlagRune(cmd, "quote-char"),
		CommentChar: getFlagRune(cmd, "comment-char"),
		LazyQuotes:  getFlagBool(cmd, "lazy-quotes"),

		Tabs:        tabs,
		OutTabs:     getFlagBool(cmd, "out-tabs"),
		NoHeaderRow: noHeaderRow,
		NoOutHeader: getFlagBool(cmd, "delete-header"),

		ShowRowNumber: getFlagBool(cmd, "show-row-number"),

		OutFile: getFlagString(cmd, "out-file"),

		IgnoreEmptyRow:   getFlagBool(cmd, "ignore-empty-row"),
		KeepBlankLines:   getFlagBool(cmd, "keep-blank-lines"),
		IgnoreIllegalRow: getFlagBool(cmd, "ignore-illegal-row"),

		QuoteAll:        getFlagBool(cmd, "quote-all"),
		ImmediateOutput: getFlagBool(cmd, "immediate-output"),
	}
	config.validateDelimiters(cmd.Name())
	return config
}

// Validate the effective CSV dialect before commands can truncate their output.
func (config Config) validateDelimiters(command string) {
	switch command {
	case "cat", "space2tab", "fix-quotes", "xlsx2csv", "splitxlsx":
		// These commands use their own input and output formats.
		return
	}

	input := config.Delimiter
	if config.Tabs || command == "tab2csv" {
		input = '\t'
	}
	if !isValidCSVDelimiter(input) || config.CommentChar == input ||
		(config.CommentChar != 0 && !isValidCSVDelimiter(config.CommentChar)) {
		checkError(fmt.Errorf("csv: invalid field or comment delimiter"))
	}
	switch command {
	case "tab2csv", "csv2tab", "csv2html", "csv2json", "csv2md", "csv2rst", "csv2xlsx",
		"bar", "box", "hist", "line", "del-quotes", "dim", "headers", "ncol", "nrow", "pretty":
		return // These commands do not use the configured CSV output delimiter.
	}
	if !isValidCSVDelimiter(config.csvOutputDelimiter()) {
		checkError(fmt.Errorf("csv: invalid field or comment delimiter"))
	}
}

// -T always wins. With -t, only the default comma becomes a tab.
func (config Config) csvOutputDelimiter() rune {
	if config.OutTabs || config.Tabs && config.OutDelimiter == ',' {
		return '\t'
	}
	return config.OutDelimiter
}

// flushOutput releases a complete text record or raw chunk when requested.
// CSV output handles both its own buffer and the underlying writer separately.
func (config Config) flushOutput(out interface{ Flush() error }) {
	if config.ImmediateOutput {
		checkError(out.Flush())
	}
}

func newCSVReaderByConfig(config Config, file string) (*CSVReader, error) {
	reader, err := newCSVReader(file, config.KeepBlankLines, config.CommentChar)
	if err != nil {
		return nil, err
	}
	if config.Tabs {
		reader.Reader.Comma = '\t'
	} else {
		reader.Reader.Comma = config.Delimiter
	}
	reader.Reader.Comment = config.CommentChar
	reader.Reader.LazyQuotes = config.LazyQuotes
	reader.IgnoreEmptyRow = config.IgnoreEmptyRow
	reader.IgnoreIllegalRow = config.IgnoreIllegalRow
	reader.omitSkippedRowNumbers = !config.Verbose

	reader.NoHeaderRow = config.NoHeaderRow
	reader.quiet = !config.Verbose

	return reader, nil
}

// NewCSVWriterChanByConfig returns a channel for writing CSV records.
func NewCSVWriterChanByConfig(config Config) (chan []string, error) {
	outfh, err := xopen.Wopen(config.OutFile)
	if err != nil {
		return nil, err
	}

	ch := make(chan []string, config.NumCPUs)

	writer := commandCSVWriter{config: config, out: outfh}
	go func() {
		defer writer.close()
		for record := range ch {
			if err := writer.Write(record); err != nil {
				log.Fatal("error writing record to csv:", err)
			}
		}
	}()

	return ch, nil
}

var reFields = regexp.MustCompile(`([^,]+)(,[^,]+)*,?`)
var reDigitals = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)

// reDigitalsComma requires at least one group of three digits after a comma.
var reDigitalsComma = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+(\.\d*)?([eE][+-]?\d+)?$`)

// reDigitalsCapt captures only the mantissa and optional exponent, in that order.
var reDigitalsCapt = regexp.MustCompile(`^([+-]?(?:\d+(?:\.\d*)?|\.\d+))([eE][+-]?\d+)?$`)
var reIntegers = regexp.MustCompile(`^[\-\+\d]+$`)
var reIntegerRange = regexp.MustCompile(`^([\-\d]+?)\-([\-\d]*?)$`)
var reIntegerRange2 = regexp.MustCompile(`^(\d+)\-(\d+)$`)
var reIntegerRangeOnlyStart = regexp.MustCompile(`^(\d+)\-$`)

func getFlagFields(cmd *cobra.Command, flag string) string {
	fieldsStr, err := cmd.Flags().GetString(flag)
	checkError(err)
	if fieldsStr == "" {
		checkError(fmt.Errorf("flag --%s needed", flag))
	}
	if !reFields.MatchString(fieldsStr) {
		checkError(fmt.Errorf("invalid value of flag %s", flag))
	}
	return fieldsStr
}

func nth(i int) string {
	suffix := "th"
	if i%100 < 11 || i%100 > 13 {
		switch i % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return fmt.Sprintf("%d%s", i, suffix)
}

func readCSV(config Config, file string) ([]string, [][]string, *CSVReader, error) {
	csvReader, err := newCSVReaderByConfig(config, file)
	if err != nil {
		return nil, nil, nil, err
	}

	csvReader.Read(ReadOption{FieldStr: "1-", SkipSelected: true})

	var headerRow []string
	data := make([][]string, 0, 1024)

	parseHeaderRow := !config.NoHeaderRow
	for record := range csvReader.Ch {
		if record.Err != nil {
			checkError(record.Err)
		}

		if parseHeaderRow {
			headerRow = record.All
			parseHeaderRow = false
			continue
		}
		data = append(data, record.All)
	}
	return headerRow, data, csvReader, nil
}

// dataFrameColumns derives the column keys used to align concat inputs without
// loading their rows. Original names are retained for the output header.
func dataFrameColumns(config Config, file string, headerRow []string, width int, ignoreCase bool) ([]string, map[string]string) {
	var colnames []string

	// in case that col names are not unique in headerRow
	colname2headerRow := make(map[string]string, len(headerRow))

	var newName string
	if len(headerRow) > 0 {
		// in case that col names are not unique in headerRow
		colnames = make([]string, len(headerRow))
		colnamesCount := make(map[string]int, len(headerRow))
		for i, col := range headerRow {
			key := col
			if ignoreCase {
				key = strings.ToLower(col)
			}
			newName = key
			if count := colnamesCount[key]; count > 0 {
				if config.Verbose {
					log.Warningf(`duplicated colname (%s) in file: %s. this may bring incorrect result`, col, file)
				}

				newName = fmt.Sprintf("%s_%d", key, count)
			}
			colnamesCount[key]++
			colname2headerRow[newName] = col
			colnames[i] = newName
		}
	} else {
		if width > 0 {
			colnames = make([]string, width)
			for i := 0; i < width; i++ {
				newName = fmt.Sprintf("%d", i+1)
				colname2headerRow[newName] = newName
				colnames[i] = newName
			}
		}
	}

	return colnames, colname2headerRow
}

func parseCSVfile(cmd *cobra.Command, config Config, file string,
	fieldStr string, fuzzyFields bool, returnSelectedData, returnAllData bool) ([]string, []int, [][]string, []string, [][]string, error) {

	csvReader, err := newCSVReaderByConfig(config, file)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}

	csvReader.Read(ReadOption{
		SkipSelected: !returnSelectedData,
		FieldStr:     fieldStr,
		FuzzyFields:  fuzzyFields,

		DoNotAllowDuplicatedColumnName: true,
	})

	var fields []int
	var HeaderRow []string
	var HeaderRowAll []string
	var Data [][]string
	if returnSelectedData {
		Data = make([][]string, 0, 1024)
	}
	var DataAll [][]string

	checkFirstLine := true
	for record := range csvReader.Ch {
		if record.Err != nil {
			checkError(record.Err)
		}

		if checkFirstLine {
			checkFirstLine = false

			fields = record.Fields
			DataAll = make([][]string, 0, 1024)

			if !config.NoHeaderRow || record.IsHeaderRow { // do not replace head line
				HeaderRowAll, HeaderRow = record.All, record.Selected
				continue
			}
		}

		if returnAllData {
			DataAll = append(DataAll, record.All)
		}
		if returnSelectedData {
			Data = append(Data, record.Selected)
		}
	}

	readerReport(&config, csvReader, file)
	return HeaderRow, fields, Data, HeaderRowAll, DataAll, nil
}

// numericFieldHelp describes input values, independent of expression syntax.
const numericFieldHelp = `Numeric fields accept decimals, scientific notation, thousands separators
(1,000), Go digit separators (1_11), binary (0b101), octal (0o17), hex (0xFF)
and hex floats (0x1p4). Prefixes are case-insensitive. 010 means ten.`

// parseNumber accepts finite numeric fields. Syntax errors denote text,
// while range errors must reach callers that report numeric overflow.
func parseNumber(value string) (float64, error) {
	s := value
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		s = s[1:]
	}
	// Avoid allocating a ParseFloat error for ordinary text columns.
	if len(s) == 0 || (s[0] != '.' && (s[0] < '0' || s[0] > '9')) {
		return 0, strconv.ErrSyntax
	}
	if strings.Contains(value, ",") {
		if !reDigitalsComma.MatchString(value) {
			return 0, strconv.ErrSyntax
		}
		value = strings.ReplaceAll(value, ",", "")
	} else if len(s) > 2 && s[0] == '0' {
		switch s[1] {
		case 'B', 'b', 'O', 'o', 'X', 'x':
			// Hexadecimal floats use a binary exponent. ParseUint with
			// base zero validates prefixes and Go digit separators.
			if !strings.ContainsAny(s, "pP") {
				n, err := strconv.ParseUint(s, 0, 64)
				if err != nil {
					if errors.Is(err, strconv.ErrSyntax) {
						return 0, strconv.ErrSyntax
					}
					return 0, err
				}
				if value[0] == '-' {
					return -float64(n), nil
				}
				return float64(n), nil
			}
		}
	}
	v, err := strconv.ParseFloat(value, 64)
	if err != nil && errors.Is(err, strconv.ErrSyntax) {
		return 0, strconv.ErrSyntax
	}
	return v, err
}

// Matrix bounds can be infinite. Treat infinity as numeric but keep NaN
// subject to --keep-non-numeric.
func parseMatrixNumber(value string) (float64, error) {
	number, err := parseNumber(value)
	if err != strconv.ErrSyntax || value == "" {
		return number, err
	}
	magnitude := value
	if value[0] == '+' || value[0] == '-' {
		magnitude = value[1:]
	}
	if strings.EqualFold(magnitude, "inf") || strings.EqualFold(magnitude, "infinity") {
		if value[0] == '-' {
			return math.Inf(-1), nil
		}
		return math.Inf(1), nil
	}
	return number, err
}

// formatExpressionFloat preserves float64 precision in both expression engines.
// govaluate needs decimal notation; a decimal point keeps whole values as floats
// in Expr, including values beyond the integer range. The value must be finite.
func formatExpressionFloat(value float64) string {
	literal := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.ContainsRune(literal, '.') {
		literal += ".0"
	}
	return literal
}

// govaluateStringEscaper escapes backslashes before quotes without reprocessing
// inserted escapes. Unlike Expr, govaluate requires literal control characters.
var govaluateStringEscaper = strings.NewReplacer(`\`, `\\`, `'`, `\'`, `"`, `\"`)

// quoteGovaluateString preserves field contents in a govaluate string literal.
func quoteGovaluateString(value string) string {
	return "'" + govaluateStringEscaper.Replace(value) + "'"
}

// expressionPart stores either literal expression text or a column reference.
type expressionPart struct {
	text     string // Literal text or the parameter key for a column reference.
	variable bool   // Whether text names a parameter to fill in for each row.
	quoted   bool   // Whether a variable occurs inside quotes in the original expression.
}

// expressionTemplate records replacement locations once, so inserted column
// values are never scanned for more variable references.
type expressionTemplate []expressionPart

// newExpressionTemplate locates references, preferring longer names when
// columns share a prefix (for example, $reads_mapped and $reads).
func newExpressionTemplate(source string, parameters map[string]string) expressionTemplate {
	keys := make([]string, 0, len(parameters))
	for key := range parameters {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	parts := make(expressionTemplate, 0, 2*len(keys)+1)
	for len(source) > 0 {
		position, key := len(source), ""
		for _, candidate := range keys {
			if i := strings.Index(source, candidate); i >= 0 && i < position {
				position, key = i, candidate
			}
		}
		if position > 0 {
			parts = append(parts, expressionPart{text: source[:position]})
		}
		if key == "" {
			break
		}
		parts = append(parts, expressionPart{text: key, variable: true})
		source = source[position+len(key):]
	}
	return parts
}

// render fills the original reference positions with this row's column values.
func (parts expressionTemplate) render(parameters map[string]string) string {
	// Reserve the complete result to avoid copying large field values on growth.
	size := 0
	for _, part := range parts {
		if part.variable {
			size += len(parameters[part.text])
		} else {
			size += len(part.text)
		}
	}
	var result strings.Builder
	result.Grow(size)
	for _, part := range parts {
		if part.variable {
			result.WriteString(parameters[part.text])
		} else {
			result.WriteString(part.text)
		}
	}
	return result.String()
}

// forEachLine streams auxiliary files without a Scanner token-size limit and
// reports read, decompression, callback, and close errors instead of treating them as EOF.
func forEachLine(file string, fn func(string) error) (err error) {
	reader, err := xopen.Ropen(file)
	if err == xopen.ErrNoContent {
		return nil
	}
	if err != nil {
		return err
	}
	return readLines(reader, file, fn)
}

// readLines consumes and closes a decoded auxiliary input.
func readLines(reader *xopen.Reader, file string, fn func(string) error) (err error) {
	defer func() {
		if closeErr := reader.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close file %q: %w", file, closeErr)
		}
	}()
	for {
		line, readErr := reader.ReadString('\n')
		// ReadString may return the final unterminated line together with EOF.
		if len(line) > 0 {
			if err = fn(strings.TrimRight(line, "\r\n")); err != nil {
				return err
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}
			return fmt.Errorf("read file %q: %w", file, readErr)
		}
	}
}

// readKVs ignores lines without a tab and retains the last value of duplicate keys.
func readKVs(file string, allLeftAsValue, ignoreCase bool) (map[string]string, error) {
	kvs := make(map[string]string)
	err := forEachLine(file, func(line string) error {
		key, value, ok := strings.Cut(line, "\t")
		if !ok {
			return nil
		}
		if !allLeftAsValue {
			value, _, _ = strings.Cut(value, "\t")
		}
		// Normalize before insertion so the last matching line always wins.
		if ignoreCase {
			key = strings.ToLower(key)
		}
		kvs[key] = value
		return nil
	})
	return kvs, err
}

type orderedField struct {
	field int
	order int
}

type orderedFields []orderedField

func (s orderedFields) Len() int           { return len(s) }
func (s orderedFields) Less(i, j int) bool { return s[i].order < s[j].order }
func (s orderedFields) Swap(i, j int)      { s[i], s[j] = s[j], s[i] }

func isStdin(file string) bool {
	return file == "-"
}

func filepathTrimExtension(file string) (string, string) {
	gz := strings.HasSuffix(file, ".gz") || strings.HasSuffix(file, ".GZ")
	if gz {
		file = file[0 : len(file)-3]
	}
	extension := filepath.Ext(file)
	name := file[0 : len(file)-len(extension)]
	if gz {
		extension += ".gz"
	}
	return name, extension
}

func filepathTrimExtension2(file string, suffixes []string) (string, string, string) {
	if suffixes == nil {
		suffixes = []string{".gz", ".xz", ".zst"}
	}

	var e, e1, e2 string
	f := strings.ToLower(file)
	for _, s := range suffixes {
		e = strings.ToLower(s)
		if strings.HasSuffix(f, e) {
			e2 = e
			file = file[0 : len(file)-len(e)]
			break
		}
	}

	e1 = filepath.Ext(file)
	name := file[0 : len(file)-len(e1)]

	return name, e1, e2
}

// lineBufferHelp describes the shared physical-line limit for fix-quotes and space2tab.
const lineBufferHelp = `maximum line length excluding the line ending (K, M, G). The buffer grows as needed. Increase the value if a "bufio.Scanner: token too long" error is reported.`

// lineBuffer reuses the initial scanner buffer across input files in one command.
type lineBuffer struct {
	initial []byte // Short lines fit here without growing the scanner.
	limit   int    // Maximum number of bytes before the line ending.
}

// getLineBuffer validates --buffer-size before the command opens its output.
func getLineBuffer(cmd *cobra.Command) lineBuffer {
	value := getFlagString(cmd, "buffer-size")
	size, err := ParseByteSize(value)
	if err != nil || size < 1 || size > int64(math.MaxInt) {
		checkError(fmt.Errorf("invalid buffer size: %s; expected a positive size fitting this platform (units: K, M, G)", value))
	}
	initial := min(int(size), bufio.MaxScanTokenSize)
	return lineBuffer{initial: make([]byte, initial+2), limit: int(size)}
}

// scanner allows an exact-limit line followed by LF, CRLF, or EOF.
func (b lineBuffer) scanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(b.initial, b.limit+min(2, math.MaxInt-b.limit))
	s.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		advance, line, err := bufio.ScanLines(data, atEOF)
		if len(line) > b.limit {
			return 0, nil, bufio.ErrTooLong
		}
		return advance, line, err
	})
	return s
}

// ParseByteSize parses a finite, nonnegative byte count with an optional binary unit.
func ParseByteSize(val string) (int64, error) {
	val = strings.TrimSpace(val)
	if val == "" {
		return 0, nil
	}
	unit := float64(1)
	number := val
	switch val[len(val)-1] {
	case 'B', 'b':
		number = val[:len(val)-1]
	case 'K', 'k':
		unit, number = 1<<10, val[:len(val)-1]
	case 'M', 'm':
		unit, number = 1<<20, val[:len(val)-1]
	case 'G', 'g':
		unit, number = 1<<30, val[:len(val)-1]
	case 'T', 't':
		unit, number = 1<<40, val[:len(val)-1]
	}
	size, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
	size *= unit
	// Conversion at or above 2^63 is outside int64, including rounded overflow.
	if err != nil || math.IsNaN(size) || math.IsInf(size, 0) || size < 0 || size >= 1<<63 {
		return 0, fmt.Errorf("invalid byte size: %s", val)
	}
	return int64(size), nil
}

// UniqInts sort the list first and compute uniq values
func UniqInts(list []int) []int {
	if len(list) == 0 {
		return []int{}
	} else if len(list) == 1 {
		return []int{list[0]}
	}

	sort.Ints(list)

	s := make([]int, 0, len(list))
	p := list[0]
	s = append(s, p)
	for _, v := range list[1:] {
		if v != p {
			s = append(s, v)
		}
		p = v
	}
	return s
}

// checkOutputDirectory rejects directories whose removal could destroy the
// working directory or a named input, including symbolic-link aliases.
func checkOutputDirectory(outDir string, files []string, force bool) error {
	outInfo, err := os.Stat(outDir)
	if os.IsNotExist(err) {
		// A not-yet-created component followed by ".." can still name an
		// existing protected directory once directory creation cleans the path.
		cleaned, absErr := filepath.Abs(outDir)
		if absErr != nil {
			return absErr
		}
		outInfo, err = os.Stat(cleaned)
		if os.IsNotExist(err) {
			return nil
		}
	}
	if err != nil {
		return err
	}
	if !outInfo.IsDir() {
		return fmt.Errorf("output path is not a directory: %s", outDir)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if contains, err := directoryContainsPath(outInfo, cwd); err != nil {
		return err
	} else if contains {
		return fmt.Errorf("output directory must not be the current directory or its ancestor: %s", outDir)
	}
	for _, file := range files {
		if isStdin(file) {
			if force {
				if err := checkRedirectedInput(outDir); err != nil {
					return err
				}
			}
			continue
		}
		if contains, err := directoryContainsPath(outInfo, file); err != nil {
			return err
		} else if contains {
			return fmt.Errorf("output directory %q contains input %q", outDir, file)
		}
	}
	return nil
}

// Redirected stdin has no portable pathname. Compare file identities before
// forced removal, without traversing symlinks or scanning for pipes.
func checkRedirectedInput(outDir string) error {
	stdin, err := os.Stdin.Stat()
	if err != nil || !stdin.Mode().IsRegular() {
		return err
	}
	return filepath.WalkDir(outDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if os.SameFile(stdin, info) {
			return fmt.Errorf("output directory %q contains input redirected from %q", outDir, path)
		}
		return nil
	})
}

// directoryContainsPath checks both lexical and resolved ancestors, protecting
// symlink entries as well as their targets. File identities also handle case aliases.
func directoryContainsPath(dir os.FileInfo, path string) (bool, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	for _, candidate := range []string{path, resolved} {
		candidate, err = filepath.Abs(candidate)
		if err != nil {
			return false, err
		}
		for {
			info, err := os.Stat(candidate)
			if err != nil {
				return false, err
			}
			if os.SameFile(dir, info) {
				return true, nil
			}
			parent := filepath.Dir(candidate)
			if parent == candidate {
				break
			}
			candidate = parent
		}
	}
	return false, nil
}

// makeOutDir prepares an output directory after checkOutputDirectory succeeds.
func makeOutDir(outDir string, force bool, logname string, verbose bool) {
	existed, err := pathutil.DirExists(outDir)
	checkError(errors.Wrap(err, outDir))
	if existed {
		empty, err := pathutil.IsEmpty(outDir)
		checkError(errors.Wrap(err, outDir))
		if !empty && !force {
			checkError(fmt.Errorf("%s not empty: %s, use --force to overwrite", logname, outDir))
		}
		if !empty && verbose {
			log.Infof("removing old output directory: %s", outDir)
		}
		checkError(os.RemoveAll(outDir))
	}
	checkError(os.MkdirAll(outDir, 0777))
}

// textOutput delays truncation until a formatter emits data. A successful
// empty conversion still replaces any stale output on Close.
type textOutput struct {
	path string
	out  *xopen.Writer
}

func (w *textOutput) open() *xopen.Writer {
	if w.out == nil {
		out, err := xopen.Wopen(w.path)
		checkError(err)
		w.out = out
	}
	return w.out
}

func (w *textOutput) Write(p []byte) (int, error)       { return w.open().Write(p) }
func (w *textOutput) WriteString(s string) (int, error) { return w.open().WriteString(s) }
func (w *textOutput) WriteByte(b byte) error            { return w.open().WriteByte(b) }
func (w *textOutput) Close() error                      { return w.open().Close() }
func (w *textOutput) Flush() error {
	if w.out == nil {
		return nil
	}
	return w.out.Flush()
}

// log10p1 retains small inputs for which 1+x rounds to 1.
func log10p1(x float64) float64 { return math.Log1p(x) / math.Ln10 }
