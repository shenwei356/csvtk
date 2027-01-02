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
	"crypto/sha256"
	"errors"
	"fmt"
	"iter"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// splitCmd represents the split command
var splitCmd = &cobra.Command{
	GroupID: "set",

	Use:   "split",
	Short: "split CSV/TSV by column values, rows per chunk, or number of chunks",
	Long: `split CSV/TSV by column values, rows per chunk, or number of chunks

Notes:

  1. flag -o/--out-file can specify the output directory for split files.
  2. flag -s/--prefix-as-subdir can create subdirectories with prefixes of
     keys of length X, to avoid writing too many files in the output directory.
  3. Special characters in key values are percent-encoded in output file names.
     Long encoded names use a hash. With -p "", an empty encoded key becomes
     ~empty and a lone hyphen becomes ~dash.
  4. flag -n/--nlines splits the input into chunks of up to N records instead of
     splitting by key values. The header row, when present, is written to every chunk
     unless -U/--delete-header is set.
  5. flag -c/--nchunks splits the input into N chunks in a round-robin manner.
  6. An explicit output directory must not be the current directory, its ancestor,
     or a directory containing an input file, even with --force. Symlink aliases
     are checked. Paths that traverse a symlink and then return through ".."
     are rejected. With --force, regular files redirected to stdin are checked too.
     Without -o, split files are written to the current directory.
  7. Generated output files must not overwrite an input file or the input file list.
  8. With --force, a nonempty -o directory is replaced only after all files
     have been written and closed. This needs space for both sets of files
     and write access to the parent directory. New or empty directories and
     the default current directory receive files directly, so errors can leave
     partial output. Existing files in the current directory may be overwritten.
  9. Inputs without CSV records leave existing results untouched. With only
     a header, only -c produces files. The output prefix must not contain
     path separators. With -n, leave room for the largest chunk number.
 10. To prevent groups or chunks from overwriting each other, csvtk rejects
     dangling symlinks and symlinks to regular files. On Unix and Windows,
     it also rejects regular output files with multiple hard links.
 11. Neither the -o directory itself nor a generated subdirectory may be
     a symlink. With -s, a filename that could also be a subdirectory is
     placed inside it. For example, with -p "" -s 1 and no file extension,
     keys A and AB produce A/A and A/AB.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		nlines := getFlagInt(cmd, "nlines")
		if nlines < 0 || (cmd.Flags().Lookup("nlines").Changed && nlines == 0) {
			checkError(fmt.Errorf("value of flag --nlines should be greater than 0"))
		}
		nchunks := getFlagInt(cmd, "nchunks")
		if nchunks < 0 || (cmd.Flags().Lookup("nchunks").Changed && nchunks == 0) {
			checkError(fmt.Errorf("value of flag --nchunks should be greater than 0"))
		}

		selectors := fieldList(getFlagString(cmd, "fields"))
		if nlines == 0 && nchunks == 0 && len(selectors) == 0 {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}

		fuzzyFields := getFlagBool(cmd, "fuzzy-fields")
		ignoreCase := getFlagBool(cmd, "ignore-case")
		bufRowsSize := getFlagNonNegativeInt(cmd, "buf-rows")
		bufGroupsSize := getFlagNonNegativeInt(cmd, "buf-groups")
		gzipped := getFlagBool(cmd, "out-gzip")
		outPrefix := getFlagString(cmd, "out-prefix")
		if dir, _ := filepath.Split(outPrefix); dir != "" {
			checkError(fmt.Errorf("output prefix must not contain a directory: %q", outPrefix))
		}
		subdirLen := getFlagNonNegativeInt(cmd, "prefix-as-subdir")
		force := getFlagBool(cmd, "force")

		protectedPaths := append([]string(nil), files...)
		if list := getFlagString(cmd, "infile-list"); list != "" {
			protectedPaths = append(protectedPaths, list)
		}
		output := splitOutputs{config: config, dir: ".", inputs: make(map[string]os.FileInfo)}
		if config.OutFile != "-" {
			dir, err := splitDir(config.OutFile)
			checkError(err)
			checkError(checkOutputDirectory(dir, protectedPaths, force))
			output.original, err = splitDirInfo(dir)
			checkError(err)
			output.dir = dir
		}
		// stdin may already be closed by the time a group is flushed.
		for _, path := range protectedPaths {
			var info os.FileInfo
			var err error
			if isStdin(path) {
				info, err = os.Stdin.Stat()
			} else {
				info, err = os.Stat(path)
			}
			checkError(err)
			output.inputs[path] = info
		}

		file := files[0]
		var outFilePrefix, outFileSuffix string
		if isStdin(file) {
			if config.OutTabs || config.Tabs {
				outFilePrefix, outFileSuffix = "stdin", ".tsv"
			} else {
				outFilePrefix, outFileSuffix = "stdin", ".csv"
			}
		} else {
			outFilePrefix, outFileSuffix = filepathTrimExtension(filepath.Base(file))
		}
		if gzipped &&
			!strings.HasSuffix(strings.ToLower(outFileSuffix), ".gz") {
			outFileSuffix = outFileSuffix + ".gz"
		}

		if outPrefix != "" || cmd.Flags().Lookup("out-prefix").Changed {
			outFilePrefix = outPrefix
		} else {
			outFilePrefix += "-"
		}

		maxKeyLength := 255 - len(outFilePrefix) - len(outFileSuffix)
		required := 2 // A shortened key needs at least the marker and one hex digit.
		if nlines > 0 {
			// The number of chunks is unknown for streaming inputs.
			required = len(strconv.Itoa(math.MaxInt))
		} else if nchunks > 0 {
			required = len(strconv.Itoa(nchunks))
		}
		if maxKeyLength < required {
			checkError(fmt.Errorf("output file prefix is too long"))
		}

		emptyInput := func() {
			if config.Verbose {
				log.Warningf("csvtk split: skipping empty input file: %s", file)
			}
			if config.OutFile != "-" {
				checkError(os.MkdirAll(output.dir, 0777))
			}
		}
		csvReader, err := newCSVReaderByConfig(config, file)
		if err == xopen.ErrNoContent {
			emptyInput()
			return
		}
		checkError(err)

		if nlines > 0 || nchunks > 0 {
			csvReader.Read(ReadOption{FieldStr: "1-", SkipSelected: true})
		} else {
			csvReader.Read(ReadOption{
				FieldList:   selectors,
				FuzzyFields: fuzzyFields,

				DoNotAllowDuplicatedColumnName: true,
			})
		}

		// Validate the schema and first data row before creating any chunks.
		first, ok := <-csvReader.Ch
		checkError(first.Err)
		if first.IsHeaderRow {
			output.header = first.All
			first, ok = <-csvReader.Ch
			checkError(first.Err)
		}
		// Only -c produces files from a header alone. xopen retains close
		// errors after the reader releases the input and closes its channel.
		if !ok && (output.header == nil || nchunks == 0) {
			checkError(csvReader.fh.Close())
			readerReport(&config, csvReader, file)
			emptyInput()
			return
		}
		records := func(yield func(Record) bool) {
			if ok && !yield(first) {
				return
			}
			for record := range csvReader.Ch {
				if !yield(record) {
					return
				}
			}
			if err := csvReader.fh.Close(); err != nil {
				yield(Record{Err: err})
			}
		}
		output.prefix, output.suffix = outFilePrefix, outFileSuffix
		checkError(output.run(force, func() error {
			switch {
			case nlines > 0:
				return output.byLines(records, nlines)
			case nchunks > 0:
				return output.byChunks(records, nchunks)
			default:
				return output.byGroup(records, ignoreCase, subdirLen, maxKeyLength, bufRowsSize, bufGroupsSize)
			}
		}))
		readerReport(&config, csvReader, file)
	},
}

func init() {
	RootCmd.AddCommand(splitCmd)
	splitCmd.Flags().StringP("fields", "f", "1", `comma-separated key fields, column name or index. e.g. -f 1-3 or -f id,id2 or -F -f "group*"`)
	splitCmd.Flags().BoolP("fuzzy-fields", "F", false, `use fuzzy fields, e.g., -F -f "*name" or -F -f "id123*"`)
	splitCmd.Flags().BoolP("ignore-case", "i", false, `ignore case`)
	splitCmd.Flags().BoolP("out-gzip", "G", false, `force gzipped output`)
	splitCmd.Flags().IntP("buf-rows", "b", 100000, `buffer N rows for each group before writing to a file`)
	splitCmd.Flags().IntP("buf-groups", "g", 100, `buffer N groups before writing to a file`)
	splitCmd.Flags().StringP("out-prefix", "p", "", `output file prefix, the default value is the input file's base name. use -p "" to omit the prefix`)
	splitCmd.Flags().IntP("prefix-as-subdir", "s", 0, `create subdirectories with prefixes of keys of length X, to avoid writing too many files in the output directory`)
	splitCmd.Flags().BoolP("force", "", false, `overwrite existing output directory (given by -o).`)
	splitCmd.Flags().IntP("nlines", "n", 0, `split into chunks of up to N records; incompatible with field-grouping options`)
	splitCmd.Flags().IntP("nchunks", "c", 0, `split into N chunks in a round-robin manner; incompatible with field-grouping options`)
	splitCmd.MarkFlagsMutuallyExclusive("nlines", "nchunks")
	for _, flag := range []string{"fields", "fuzzy-fields", "ignore-case", "buf-rows", "buf-groups", "prefix-as-subdir"} {
		splitCmd.MarkFlagsMutuallyExclusive("nlines", flag)
		splitCmd.MarkFlagsMutuallyExclusive("nchunks", flag)
	}
}

// Each group has one writer per batch. Wait for all writes before reusing
// the buffer or opening the same file for another compressed stream.
func (s *splitOutputs) byGroup(records iter.Seq[Record], ignoreCase bool, subdirLen, maxKeyLength, bufRowsSize, bufGroupsSize int) error {
	type group struct {
		path    string
		written bool
	}
	groups := make(map[string]*group)
	usedFilenames := make(map[string]struct{})
	rowsBuf := make(map[*group][][]string)
	write := func(g *group, rows [][]string) error {
		err := s.batch(g.path, rows, g.written)
		g.written = true
		return err
	}
	flush := func() error {
		var wg sync.WaitGroup
		var once sync.Once
		var firstErr error
		tokens := make(chan struct{}, min(s.config.NumCPUs, len(rowsBuf)))
		for g, rows := range rowsBuf {
			tokens <- struct{}{}
			wg.Go(func() {
				if err := write(g, rows); err != nil {
					once.Do(func() { firstErr = err })
				}
				<-tokens
			})
		}
		wg.Wait()
		clear(rowsBuf)
		return firstErr
	}
	outFilePrefix, outFileSuffix := s.prefix, s.suffix
	for record := range records {
		if record.Err != nil {
			return record.Err
		}
		key := encodeFields(record.Selected, ignoreCase)
		g := groups[key]
		if g == nil {
			base := encodeFilenameFields(record.Selected, ignoreCase)
			// Avoid hidden files, the directory itself, and the stdout sentinel.
			// Literal tildes in the input are already percent-encoded.
			if base == "" {
				emptyName := outFilePrefix + outFileSuffix
				if outFilePrefix == "" || emptyName == "-" || emptyName == "." || emptyName == ".." {
					base = "~empty"
				}
			} else if base == "-" && outFilePrefix == "" {
				base = "~dash"
			}
			if len(base) > maxKeyLength {
				base = fmt.Sprintf("~%x", sha256.Sum256([]byte(key)))
				if len(base) > maxKeyLength {
					base = base[:maxKeyLength]
				}
			}
			name := base
			for n := 2; ; n++ {
				if _, used := usedFilenames[strings.ToLower(name)]; !used {
					break
				}
				suffix := fmt.Sprintf("~%d", n)
				if len(suffix) > maxKeyLength {
					return fmt.Errorf("too many output file names for the available key length")
				}
				if len(base)+len(suffix) > maxKeyLength {
					name = base[:maxKeyLength-len(suffix)] + suffix
				} else {
					name = base + suffix
				}
			}

			usedFilenames[strings.ToLower(name)] = struct{}{}
			path := outFilePrefix + name + outFileSuffix
			if subdirLen > 0 {
				if len(name) > subdirLen {
					path = filepath.Join(name[:subdirLen], path)
				} else if len(path) == subdirLen && !strings.Contains(path, ".") {
					// A root file named A would block the directory for AB.
					path = filepath.Join(path, path)
				}
			}
			g = &group{path: path}
			groups[key] = g
		}
		if s.config.ImmediateOutput || bufRowsSize == 1 {
			if err := write(g, [][]string{record.All}); err != nil {
				return err
			}
			continue
		}
		rowsBuf[g] = append(rowsBuf[g], record.All)
		if bufRowsSize > 0 && len(rowsBuf[g]) >= bufRowsSize {
			if err := write(g, rowsBuf[g]); err != nil {
				return err
			}
			delete(rowsBuf, g)
		}
		if bufGroupsSize > 0 && len(rowsBuf) >= bufGroupsSize {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func (s *splitOutputs) chunk(i int) string {
	return s.prefix + strconv.Itoa(i) + s.suffix
}

func (s *splitOutputs) byLines(records iter.Seq[Record], nlines int) (err error) {
	var output *commandCSVWriter
	defer func() {
		if output != nil {
			err = errors.Join(err, output.finish())
		}
	}()
	chunk, rows := 1, 0
	for record := range records {
		if record.Err != nil {
			return record.Err
		}
		if output == nil {
			output, err = s.open(s.chunk(chunk), false)
			if err != nil {
				return err
			}
		}
		if err := output.Write(record.All); err != nil {
			return err
		}
		rows++
		if rows == nlines {
			err = output.finish()
			output = nil
			if err != nil {
				return err
			}
			chunk++
			rows = 0
		}
	}
	return nil
}

// Keep small splits streaming and bound open files and buffered data for large ones.
func (s *splitOutputs) byChunks(records iter.Seq[Record], nchunks int) (err error) {
	const maxOpenChunks = 8
	var outputs []*commandCSVWriter
	if nchunks <= maxOpenChunks {
		outputs = make([]*commandCSVWriter, 0, nchunks)
		defer func() {
			for _, w := range outputs {
				err = errors.Join(err, w.finish())
			}
		}()
	}
	// Create even chunks receiving no data, with exactly one header.
	for i := 0; i < nchunks; i++ {
		w, err := s.open(s.chunk(i+1), false)
		if err != nil {
			return err
		}
		if outputs != nil {
			outputs = append(outputs, w)
		} else if err := w.finish(); err != nil {
			return err
		}
	}
	buffer := make(map[int][][]string)
	bufferedRows, bufferedBytes := 0, 0
	flush := func() error {
		for chunk, rows := range buffer {
			if err := s.batch(s.chunk(chunk+1), rows, true); err != nil {
				return err
			}
			delete(buffer, chunk)
		}
		bufferedRows, bufferedBytes = 0, 0
		return nil
	}
	chunk := 0
	for record := range records {
		if record.Err != nil {
			return record.Err
		}
		if outputs != nil {
			if err := outputs[chunk].Write(record.All); err != nil {
				return err
			}
		} else {
			buffer[chunk] = append(buffer[chunk], record.All)
			bufferedRows++
			for _, field := range record.All {
				bufferedBytes += len(field)
			}
			if s.config.ImmediateOutput || bufferedRows >= 4096 || bufferedBytes >= 4<<20 {
				if err := flush(); err != nil {
					return err
				}
			}
		}
		chunk = (chunk + 1) % nchunks
	}
	return flush()
}
