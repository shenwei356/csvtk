// Copyright © 2019 Oxford Nanopore Technologies.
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
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/botond-sipos/thist"
	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// watchCmd represents the seq command
var watchCmd = &cobra.Command{
	GroupID: "info",

	Use:   "watch",
	Short: "monitor the specified fields",
	Long: `monitor the specified fields

Notes:
  1. --print-freq must be positive, or -1 to report after EOF.
  2. No histogram is written when there are no finite numeric values.
  3. The image path must differ from input files, the input file list, and -o.
  4. Non-numeric values are skipped.
  5. With -O, each report saves an image, including reports printed with -y.
     If a later report or input fails, the last successful image is kept.
  6. Counts are kept for each distinct numeric value until reset. Interior
     bin boundaries belong to the bin on the left. With -y, bins narrower
     than 0.0001 use full precision for their boundaries.

` + numericFieldHelp + `
`,

	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		runtime.GOMAXPROCS(config.NumCPUs)

		printField := getFlagString(cmd, "field")
		if printField == "" {
			checkError(fmt.Errorf("flag -f (--field) needed"))
		}
		selectors := fieldList(printField)
		printPdf := getFlagString(cmd, "image")
		printFreq := getFlagInt(cmd, "print-freq")
		if printFreq != -1 && printFreq <= 0 {
			checkError(fmt.Errorf("--print-freq must be positive or -1"))
		}
		if printPdf != "" {
			// Check both destinations before either can truncate a file.
			checkError(checkCommandOutputFiles(cmd, files, printPdf))
			if !isStdin(config.OutFile) {
				checkError(checkWatchOutputPaths(config.OutFile, printPdf))
			}
			checkError(validateImagePath(printPdf))
		}
		printDump := getFlagBool(cmd, "dump")
		printLog := getFlagBool(cmd, "log")
		printQuiet := getFlagBool(cmd, "quiet")
		printDelay := getFlagInt(cmd, "delay")
		printReset := getFlagBool(cmd, "reset")
		if printDelay < 0 {
			printDelay = 0
		}
		printBins := getFlagInt(cmd, "bins")
		printPass := getFlagBool(cmd, "pass")

		writer := commandCSVWriter{config: config}
		defer writer.close()

		needHistogram := printDump || !printQuiet || printPdf != ""
		h := newWatchHistogram(printField, printBins)
		report := func() {
			if needHistogram {
				checkError(h.prepare())
			}
			if printDump {
				checkWriteString(os.Stderr, h.dump())
			} else if !printQuiet {
				_, err := os.Stderr.WriteString(thist.ClearScreenString() + h.Draw())
				checkError(err)
			}
			writer.flush()
			if printPdf != "" {
				checkError(saveWatchImage(h.Hist, printPdf))
			}
		}

		transform := func(x float64) float64 { return x }
		if printLog {
			transform = log10p1
		}

		var count int
		var p float64

		for _, file := range files {
			csvReader, err := newCSVReaderByConfig(config, file)

			if err != nil {
				if err == xopen.ErrNoContent {
					if config.Verbose {
						log.Warningf("csvtk watch: skipping empty input file: %s", file)
					}
					continue
				}
				checkError(err)
			}

			csvReader.Read(ReadOption{
				SkipSelected: true,
				ExactFields:  1,
				FieldList:    selectors,

				DoNotAllowDuplicatedColumnName: true,
			})

			checkFirstLine := true
			for record := range csvReader.Ch {
				if record.Err != nil {
					checkError(record.Err)
				}

				if checkFirstLine {
					checkFirstLine = false

					if !config.NoHeaderRow || record.IsHeaderRow {
						if printPass && !config.NoOutHeader {
							checkError(writer.Write(record.All))
						}
						continue
					}
				}

				// Passthrough preserves records even when the plotted value is unusable.
				if printPass {
					checkError(writer.Write(record.All))
				}

				p, err = parseNumber(record.All[record.Fields[0]-1])
				if err != nil {
					continue
				}
				p = transform(p)
				if math.IsNaN(p) || math.IsInf(p, 0) {
					continue
				}

				count++
				if needHistogram {
					h.add(p)
				}

				if printFreq > 0 && count%printFreq == 0 {
					report()
					if printReset {
						h = newWatchHistogram(printField, printBins)
					}
					time.Sleep(time.Duration(printDelay) * time.Second)
				}
			}
			readerReport(&config, csvReader, file)
		}

		// Empty inputs and inputs without usable numbers have no histogram.
		if count > 0 && (printFreq < 0 || count%printFreq != 0) {
			report()
		}
	},
}

// watchHistogram keeps exact input values for rebinning. thist.Update rounds
// them to the current display precision, which can merge future bins.
type watchHistogram struct {
	*thist.Hist
}

func newWatchHistogram(title string, bins int) watchHistogram {
	return watchHistogram{thist.NewHist(nil, title, "", bins, true)}
}

// Each interior boundary belongs to the bin on its left, as in thist.
func (h watchHistogram) addCount(x, count float64) {
	i := sort.SearchFloat64s(h.BinStart, x)
	h.Counts[max(0, i-1)] += count
}

func (h watchHistogram) add(x float64) {
	h.DataCount++
	h.DataMap[x]++
	if h.DataCount == 1 {
		h.DataMin, h.DataMax, h.DataMean, h.DataSd = x, x, x, 0
		return
	}
	if x < h.DataMin || x > h.DataMax {
		h.DataMin, h.DataMax = min(h.DataMin, x), max(h.DataMax, x)
		// Defer rebinning until the next report, even for sorted input.
		h.Counts = nil
	} else if len(h.Counts) > 0 {
		h.addCount(x, 1)
	}

	// Welford's population standard deviation without squaring large values.
	n := float64(h.DataCount)
	delta := x - h.DataMean
	h.DataMean += delta / n
	h.DataSd = math.Hypot(h.DataSd*math.Sqrt((n-1)/n), delta*(math.Sqrt(n-1)/n))
}

// prepare uses Scott's rule for automatic bins, bounded by the terminal width.
func (h watchHistogram) prepare() error {
	span := h.DataMax - h.DataMin
	if math.IsInf(span, 0) {
		return fmt.Errorf("histogram range is too large; rescale the data")
	}
	bins := h.MaxBins
	if span == 0 {
		bins = 1
	} else if bins <= 0 {
		width, _, err := term.GetSize(int(os.Stderr.Fd()))
		if err != nil {
			width = 80
		}
		estimate := span / h.DataSd * math.Cbrt(float64(h.DataCount)) / 3.5
		bins = max(1, int(min(estimate, float64(width-10))))
	}
	if len(h.Counts) != bins {
		w, err := histogramBinWidth(h.DataMin, h.DataMax, bins)
		if err != nil {
			return err
		}
		h.BinWidth = w
		h.Precision = min(h.MaxPrecision, max(1, 2*math.Ceil(-math.Log10(w))))
		h.BinStart = make([]float64, bins)
		h.BinEnd = make([]float64, bins)
		h.Counts = make([]float64, bins)
		h.BinStart[0], h.BinEnd[bins-1] = h.DataMin, h.DataMax
		if h.DataMin == h.DataMax {
			h.BinEnd[0] += w
		}
		if bins > 1 {
			// Compute edges from decimal endpoints and round only once per
			// edge. A rounded step can move a boundary value into the next bin.
			pos := exactNumber(strconv.FormatFloat(h.DataMin, 'g', -1, 64))
			step := exactNumber(strconv.FormatFloat(h.DataMax, 'g', -1, 64))
			step.Sub(step, pos).Quo(step, big.NewRat(int64(bins), 1))
			for i := 1; i < bins; i++ {
				edge, _ := pos.Add(pos, step).Float64()
				if edge <= h.BinStart[i-1] || edge >= h.DataMax {
					return histogramRangeError(bins)
				}
				h.BinStart[i], h.BinEnd[i-1] = edge, edge
			}
		}
		for x, count := range h.DataMap {
			h.addCount(x, count)
		}
	}
	digits := int(h.Precision)
	h.Info = fmt.Sprintf("Count: %d Mean: %.*f Stdev: %.*f Min: %.*f Max: %.*f Precision: %d Bins: %d\n",
		h.DataCount, digits, h.DataMean, digits, h.DataSd, digits, h.DataMin, digits, h.DataMax, digits, bins)
	return nil
}

// Preserve the four-decimal dump format unless it would hide bin boundaries.
func (h watchHistogram) dump() string {
	var out strings.Builder
	out.WriteString("Bin\tBinStart\tBinEnd\tCount\n")
	format := "%d\t%.4f\t%.4f\t%.0f\n"
	if h.BinWidth < 0.0001 {
		format = "%d\t%g\t%g\t%.0f\n"
	}
	for i, count := range h.Counts {
		fmt.Fprintf(&out, format, i, h.BinStart[i], h.BinEnd[i], count)
	}
	return out.String()
}

// thist panics with the error returned by plot.Save.
func saveWatchImage(h *thist.Hist, path string) (err error) {
	defer func() {
		if v := recover(); v != nil {
			e, ok := v.(error)
			if !ok {
				panic(v)
			}
			err = fmt.Errorf("save histogram %q: %w", path, e)
		}
	}()
	// Each report is an independent snapshot, visible before the next interval.
	name, err := outputFiles.Prepare(path)
	if err != nil {
		return err
	}
	h.SaveImage(name)
	return outputFiles.CommitFile(path)
}

// checkWatchOutputPaths rejects aliases between the image and tabular outputs,
// including paths that do not exist yet and aliases through parent directories.
func checkWatchOutputPaths(output, image string) error {
	a, err := resolveWatchOutputPath(output)
	if err != nil {
		return err
	}
	b, err := resolveWatchOutputPath(image)
	if err != nil {
		return err
	}
	if a == b {
		return fmt.Errorf("image and tabular output are the same file; use different output files")
	}
	left, err := os.Stat(a)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	right, err := os.Stat(b)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if left != nil && right != nil && os.SameFile(left, right) {
		return fmt.Errorf("image and tabular output are the same file; use different output files")
	}
	return nil
}

// resolveWatchOutputPath resolves existing links while allowing a new target.
func resolveWatchOutputPath(path string) (string, error) {
	// Resolve existing links before Abs or Dir can collapse link/..
	// lexically. Missing parents are allowed for either output.
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return filepath.Abs(resolved)
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	dir, name := filepath.Split(path)
	if info, statErr := os.Lstat(path); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = dir + target
		}
		return resolveWatchOutputPath(target)
	}
	if dir == "" {
		return filepath.Abs(path)
	}
	parentPath := strings.TrimRight(filepath.ToSlash(dir), "/")
	if parentPath == "" {
		parentPath = "/"
	}
	if parentPath == path {
		return "", err
	}
	parent, err := resolveWatchOutputPath(parentPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

func init() {
	RootCmd.AddCommand(watchCmd)

	watchCmd.Flags().StringP("field", "f", "", "field to watch")
	watchCmd.Flags().IntP("print-freq", "p", -1, "print/report after this many records (-1 to print after EOF)")
	watchCmd.Flags().StringP("image", "O", "", "save histogram to this PDF/image file")
	watchCmd.Flags().IntP("delay", "W", 1, "sleep this many seconds after plotting")
	watchCmd.Flags().IntP("bins", "B", -1, "number of histogram bins (automatic if non-positive)")
	watchCmd.Flags().BoolP("dump", "y", false, "print histogram data to stderr instead of plotting")
	watchCmd.Flags().BoolP("log", "L", false, "log10(x+1) transform numeric values")
	watchCmd.Flags().BoolP("reset", "R", false, "reset histogram after every report")
	watchCmd.Flags().BoolP("pass", "x", false, "passthrough mode (forward input to output)")
	watchCmd.Flags().BoolP("quiet", "Q", false, "suppress all plotting to stderr")
}
