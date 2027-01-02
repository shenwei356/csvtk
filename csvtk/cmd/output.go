package cmd

import (
	"errors"
	"io"

	"github.com/shenwei356/util/cliutil/output"
	"github.com/shenwei356/xopen"
)

// One command owns the pending outputs. checkError aborts them explicitly
// because os.Exit bypasses deferred calls, including those in other goroutines.
var outputFiles = output.New()

func openOutput(path string) (*xopen.Writer, error) {
	name, err := outputFiles.Prepare(path)
	if err != nil {
		return nil, err
	}
	w, err := xopen.Wopen(name)
	if err != nil {
		return nil, errors.Join(err, outputFiles.AbortFile(path))
	}
	return w, nil
}

func outputPath(path string) string {
	name, err := outputFiles.Prepare(path)
	checkError(err)
	return name
}

// closeOutput reports errors from the final buffered writes and compression
// trailers. Call it with defer, after the output has been opened successfully.
func closeOutput(out io.Closer) {
	checkError(out.Close())
}

// textOutput opens the destination when a formatter emits data. A successful
// empty conversion still replaces any stale output on Close.
type textOutput struct {
	path string
	out  *xopen.Writer
}

func (w *textOutput) open() *xopen.Writer {
	if w.out == nil {
		out, err := openOutput(w.path)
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
