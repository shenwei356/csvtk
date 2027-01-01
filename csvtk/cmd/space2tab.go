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
	"errors"
	"runtime"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
)

// space2tabCmd represents the space2tab command
var space2tabCmd = &cobra.Command{
	GroupID: "format",

	Use:   "space2tab",
	Short: "convert space-delimited format to TSV",
	Long: `convert space-delimited format to TSV

Lines starting with the -C comment character are skipped.

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		if config.CommentChar != 0 && !isValidCSVDelimiter(config.CommentChar) {
			checkError(errors.New("csv: invalid field or comment delimiter"))
		}

		lineBuf := getLineBuffer(cmd)

		outfh := &textOutput{path: config.OutFile}
		defer closeOutput(outfh)

		comment := []byte(string(config.CommentChar))
		for _, file := range files {
			fh, err := xopen.Ropen(file)
			if err == xopen.ErrNoContent {
				continue
			}
			checkError(err)

			scanner := lineBuf.scanner(fh)
			skipHeader := config.NoOutHeader && !config.NoHeaderRow
			for scanner.Scan() {
				line := bytes.TrimRight(scanner.Bytes(), "\r\n")
				if len(bytes.TrimSpace(line)) == 0 || (config.CommentChar != 0 && bytes.HasPrefix(line, comment)) {
					continue
				}
				if skipHeader {
					skipHeader = false
					continue
				}
				_, err = outfh.Write(spacesToTabs(line))
				checkError(err)
				checkError(outfh.WriteByte('\n'))
				config.flushOutput(outfh)
			}
			// Release each input before opening the next, independently of garbage collection.
			scanErr := scanner.Err()
			closeErr := fh.Close()
			checkError(scanErr)
			checkError(closeErr)
		}
	},
}

func init() {
	RootCmd.AddCommand(space2tabCmd)

	space2tabCmd.Flags().StringP("buffer-size", "b", "1G", lineBufferHelp)
}

// spacesToTabs compacts runs of ASCII spaces and tabs between fields in place.
func spacesToTabs(line []byte) []byte {
	written := 0
	pendingTab := false
	for _, c := range line {
		if c == ' ' || c == '\t' {
			pendingTab = written > 0
			continue
		}
		if pendingTab {
			line[written] = '\t'
			written++
			pendingTab = false
		}
		line[written] = c
		written++
	}
	return line[:written]
}
