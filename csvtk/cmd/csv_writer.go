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

// commandCSVWriter delays truncation until selectors have been validated.
// Closing also creates the output for a successful command with no records.
type commandCSVWriter struct {
	config Config
	out    *xopen.Writer
	csv    *csvOutputWriter
}

func (w *commandCSVWriter) open() {
	out, err := xopen.Wopen(w.config.OutFile)
	checkError(err)
	w.out = out
	w.csv = newCSVOutputWriter(out, w.config.csvOutputOptions())
	w.csv.Comma = w.config.csvOutputDelimiter()
}

func (w *commandCSVWriter) Write(record []string) error {
	if w.csv == nil {
		w.open()
	}
	return w.csv.Write(record)
}

func (w *commandCSVWriter) close() {
	if w.csv == nil {
		w.open()
	}
	w.csv.Flush()
	checkError(w.csv.Error())
	if w.out != nil {
		closeOutput(w.out)
	}
}

// csvOutputOption contains options for CSV output writer.
type csvOutputOption struct {
	Comment         rune // Protect records that would be read as comments.
	QuoteAll        bool
	ImmediateOutput bool // Flush each complete record, including downstream buffers.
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

// newCSVOutputWriter retains downstream flushing when immediate output is enabled.
func newCSVOutputWriter(out io.Writer, opt csvOutputOption) *csvOutputWriter {
	// The standard writer uses a bufio.Writer as it is, so both write to one buffer in order.
	buf := bufio.NewWriter(out)
	w := &csvOutputWriter{Writer: csv.NewWriter(buf), buf: buf, quoteAll: opt.QuoteAll, comment: opt.Comment}
	w.immediateOutput = opt.ImmediateOutput
	if opt.ImmediateOutput {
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
	if !quote && w.comment != 0 && len(record) > 0 && record[0] != "" {
		first, _ := utf8.DecodeRuneInString(record[0])
		quote = first == w.comment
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
