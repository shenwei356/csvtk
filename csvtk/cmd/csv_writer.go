package cmd

import (
	"bufio"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shenwei356/xopen"
)

// commandCSVWriter opens the destination after selector validation.
// Closing also creates the output for a successful command with no records.
type commandCSVWriter struct {
	config Config
	out    *xopen.Writer
	csv    *csvOutputWriter
}

// open reuses an existing stream for split files and colored stdout.
func (w *commandCSVWriter) open() *csvOutputWriter {
	if w.csv == nil {
		if w.out == nil {
			out, err := openOutput(w.config.OutFile)
			checkError(err)
			w.out = out
		}
		w.csv = newCSVOutputWriter(w.out, w.config)
	}
	return w.csv
}

func (w *commandCSVWriter) Write(record []string) error {
	return w.open().Write(record)
}

// flush releases buffered records without creating an unused output.
func (w *commandCSVWriter) flush() {
	if w.csv == nil {
		return
	}
	w.csv.Flush()
	checkError(w.csv.Error())
	if w.out != nil && !w.config.ImmediateOutput {
		checkError(w.out.Flush())
	}
}

func (w *commandCSVWriter) close() {
	// Standalone writers also run outside Cobra. Split calls finish directly
	// because an individual batch cannot publish the entire group.
	if failure := recover(); failure != nil {
		_ = outputFiles.AbortFile(w.config.OutFile)
		panic(failure)
	}
	checkError(w.finish())
	checkError(outputFiles.CommitFile(w.config.OutFile))
}

// finish lets split close every stream before publishing a directory.
func (w *commandCSVWriter) finish() error {
	writer := w.open()
	writer.Flush()
	err := writer.Error()
	if w.out != nil {
		return errors.Join(err, w.out.Close())
	}
	return err
}

// csvOutputWriter keeps the standard CSV writer for the default output and
// writes every field quoted when quoteAll is requested.
type csvOutputWriter struct {
	*csv.Writer
	buf             *bufio.Writer // Shared with the standard writer, for records written here.
	comment         rune
	quoteAll        bool
	immediateOutput bool         // Whether Write must make each record visible immediately.
	flushOutput     func() error // Flushes a buffered or compressed destination, when present.
	flushErr        error        // Preserve downstream flush errors for Error and subsequent writes.
}

// newCSVOutputWriter applies the shared CSV dialect and buffering settings.
func newCSVOutputWriter(out io.Writer, config Config) *csvOutputWriter {
	// The standard writer uses a bufio.Writer as it is, so both write to one buffer in order.
	buf := bufio.NewWriter(out)
	w := &csvOutputWriter{Writer: csv.NewWriter(buf), buf: buf, quoteAll: config.QuoteAll, comment: config.CommentChar}
	w.Comma = config.csvOutputDelimiter()
	w.immediateOutput = config.ImmediateOutput
	if config.ImmediateOutput {
		if flusher, ok := out.(interface{ Flush() error }); ok {
			w.flushOutput = flusher.Flush
		}
	}
	return w
}

// Write emits one CSV record and optionally flushes every output buffer.
func (w *csvOutputWriter) Write(record []string) error {
	return w.writeRecord(record, nil)
}

func (w *csvOutputWriter) writeRecord(record []string, extra map[int]int) error {
	if w.flushErr != nil {
		return w.flushErr
	}
	var err error
	// An unquoted record of one empty field is a blank line, which CSV readers skip.
	quote := w.quoteAll || (len(record) == 1 && record[0] == "" && len(extra) == 0)
	if !quote && len(record) > 0 && record[0] != "" {
		first, _ := utf8.DecodeRuneInString(record[0])
		// A literal BOM in an unquoted first field may be stripped on reread.
		quote = first == w.comment || first == '\uFEFF'
	}
	if quote || len(extra) > 0 {
		err = w.writeFields(record, quote, extra)
	} else {
		err = w.Writer.Write(record)
	}
	if err != nil {
		return err
	}
	if w.immediateOutput {
		w.Flush()
		return w.Error()
	}
	return nil
}

// writeFields handles forced quoting and runs of missing columns without
// allocating a string or field index for every blank.
func (w *csvOutputWriter) writeFields(record []string, quote bool, extra map[int]int) error {
	if !isValidCSVDelimiter(w.Comma) {
		return errors.New("csv: invalid field or comment delimiter")
	}
	for i, field := range record {
		if i > 0 {
			if _, err := w.buf.WriteRune(w.Comma); err != nil {
				return err
			}
		}
		if n := extra[i]; n > 0 {
			blank := string(w.Comma)
			if quote {
				blank = `""` + blank
			}
			for range n {
				if _, err := w.buf.WriteString(blank); err != nil {
					return err
				}
			}
		}
		if !quote {
			// Match encoding/csv quoting for ordinary fields in padded records.
			first, _ := utf8.DecodeRuneInString(field)
			if field != `\.` && !unicode.IsSpace(first) && !strings.ContainsRune(field, w.Comma) && !strings.ContainsAny(field, "\"\r\n") {
				if _, err := w.buf.WriteString(field); err != nil {
					return err
				}
				continue
			}
		}
		if err := w.buf.WriteByte('"'); err != nil {
			return err
		}
		for len(field) > 0 {
			i := strings.IndexAny(field, "\"\r\n")
			if i < 0 {
				i = len(field)
			}
			if _, err := w.buf.WriteString(field[:i]); err != nil {
				return err
			}
			field = field[i:]
			if len(field) == 0 {
				break
			}
			var err error
			switch field[0] {
			case '"':
				_, err = w.buf.WriteString(`""`)
			case '\r':
				if !w.UseCRLF {
					err = w.buf.WriteByte('\r')
				}
			case '\n':
				if w.UseCRLF {
					_, err = w.buf.WriteString("\r\n")
				} else {
					err = w.buf.WriteByte('\n')
				}
			}
			if err != nil {
				return err
			}
			field = field[1:]
		}
		if err := w.buf.WriteByte('"'); err != nil {
			return err
		}
	}
	if w.UseCRLF {
		_, err := w.buf.WriteString("\r\n")
		return err
	}
	return w.buf.WriteByte('\n')
}

// Flush releases CSV data and, in immediate mode, the destination's buffers.
func (w *csvOutputWriter) Flush() {
	if w.quoteAll {
		w.buf.Flush()
	} else {
		w.Writer.Flush()
	}
	// Flushing only the CSV buffer leaves small records in xopen's buffer.
	if w.flushOutput != nil && w.Error() == nil {
		w.flushErr = w.flushOutput()
	}
}

// Error reports formatting, write, and downstream flush failures.
func (w *csvOutputWriter) Error() error {
	if w.flushErr != nil {
		return w.flushErr
	}
	if w.quoteAll {
		_, err := w.buf.Write(nil)
		return err
	}
	return w.Writer.Error()
}

func (w *csvOutputWriter) WriteAll(records [][]string) error {
	for _, record := range records {
		if err := w.Write(record); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
