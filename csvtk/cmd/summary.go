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
	"maps"
	"math"
	"math/big"
	"math/rand"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/shenwei356/xopen"
	"github.com/spf13/cobra"
	"gonum.org/v1/gonum/floats"
	"gonum.org/v1/gonum/stat"
)

// summaryCmd represents the stat2 command
var summaryCmd = &cobra.Command{
	GroupID: "info",

	Use:   "summary",
	Short: "summary statistics of selected numeric or text fields (grouped by group fields)",
	Long: `summary statistics of selected numeric or text fields (grouped by group fields)

` + numericFieldHelp + `

Use -g for grouping columns and -f for data columns and operations.
Select different columns for grouping and data. The default operation is count.
For example, -f 2-5:sum sums columns 2 through 5, and -f '"a,b:sum"' sums
the column named a,b. The last colon separates the column from the
operation, so -f x:y:sum sums the column named x:y.

Most common numeric operations (including sum, mean and prod) use constant
space per group and column. Quantiles and collapse may retain all values.

argmin and argmax return 1-based positions among numeric values in each
group and column. With -i, skipped values do not count. The extrema and
their positions distinguish integers that round to the same float64 value.

uniq, unique and collapse warn if a value contains the list separator.
Use -s to change it. Use --rand-seed to reproduce rand results.

Available operations:
 
  # numeric/statistical operations
  countn (count numeric values), min, max, sum, argmin, argmax,
  mean, stdev, variance, median, q1, q2, q3,
  entropy (Shannon entropy of counts or proportions, natural logarithm),
  prod (product of the elements)

  # textual/numeric operations
  count, first, last, rand, unique/uniq, collapse, countunique

`,
	Run: func(cmd *cobra.Command, args []string) {
		config := getConfigs(cmd)
		decimalWidth := getDecimalWidth(cmd)
		files := getFileListFromArgsAndFile(cmd, args, true, "infile-list", true)
		if len(files) > 1 {
			checkError(fmt.Errorf("no more than one file should be given"))
		}
		runtime.GOMAXPROCS(config.NumCPUs)

		ignore := getFlagBool(cmd, "ignore-non-numbers")
		decimalFormat := fmt.Sprintf("%%.%df", decimalWidth)
		decimalFormatScientificE := fmt.Sprintf("%%.%dE", decimalWidth)
		decimalFormatScientifice := fmt.Sprintf("%%.%de", decimalWidth)
		groupsStr := getFlagString(cmd, "groups")
		separater := getFlagString(cmd, "separater")
		if separater == "" {
			checkError(fmt.Errorf("flag -s (--separater) needed"))
		}
		seed := getFlagInt64(cmd, "rand-seed")
		// Keep seeded selection local; global rand.Seed is a no-op in recent Go versions.
		random := rand.New(rand.NewSource(seed))
		ops := expandFieldStrSlice(getFlagStringArray(cmd, "fields"))
		if len(ops) == 0 {
			checkError(fmt.Errorf("flag -f (--fields) needed"))
		}
		names := getFlagStringSlice(cmd, "names")

		statsList := make([][]string, 0, len(ops)) // [ [stats] ]
		statsI := make(map[int][]string)           //  field -> [stats]

		var groupSelection fieldSelection
		if groupsStr != "" {
			groupSelection = newFieldSelection(groupsStr)
		}

		fieldsStrsD := []string{}
		for _, key := range ops {
			field, operation := key, "count"
			if i := strings.LastIndexByte(key, ':'); i >= 0 {
				field, operation = key[:i], key[i+1:]
			}
			if field == "" {
				checkError(fmt.Errorf("invalid field: %s", key))
			}

			// Summary also accepts a single-column range such as 2-2.
			if reIntegerRange2.MatchString(field) {
				left, right, _ := strings.Cut(field, "-")
				start, err := strconv.Atoi(left)
				checkError(err)
				end, err := strconv.Atoi(right)
				checkError(err)
				if start > end {
					checkError(fmt.Errorf("invalid field range: %s, start should be <= end", field))
				}
				if start == end {
					field = left
				}
			} else if reIntegerRangeOnlyStart.MatchString(field) {
				checkError(fmt.Errorf("invalid field range: %s, end field is needed, e.g. 1-2", field))
			}

			if !slices.Contains(allStatsList, operation) {
				checkError(fmt.Errorf(`invalid operation: %s. run "csvtk summary --help" for help`, operation))
			}

			fieldsStrsD = append(fieldsStrsD, field)
			statsList = append(statsList, []string{field, operation})
		}

		// Each operation retains its own selector, including exclusions.
		dataSelections := make([]fieldSelection, len(fieldsStrsD))
		needsHeader := len(groupSelection.names) > 0
		for i, spec := range fieldsStrsD {
			dataSelections[i] = fieldSelectionFromList([]string{spec})
			needsHeader = needsHeader || len(dataSelections[i].names) > 0
		}

		writer := commandCSVWriter{config: config}
		defer writer.close()

		file := files[0]
		csvReader, err := newCSVReaderByConfig(config, file)

		if err != nil {
			if err == xopen.ErrNoContent {
				if config.Verbose {
					log.Warningf("csvtk summary: skipping empty input file: %s", file)
				}

				readerReport(&config, csvReader, file)
				return
			}
			checkError(err)
		}

		if needsHeader {
			if csvReader.NoHeaderRow && config.Verbose {
				log.Warningf("colnames detected, flag -H (--no-header-row) ignored")
			}
			csvReader.NoHeaderRow = false
		}
		csvReader.Read(ReadOption{SkipSelected: true, FieldStr: "1-"})

		var HeaderRow []string

		data := make(map[string][]summaryColumn)
		var fieldsG, fieldsD, separatorFields []int
		var groupValues []string
		var plans []summaryPlan
		index := make(map[int]int) // Physical field to accumulator position.

		var hasHeaderLine bool
		checkFirstLine := true

		for record := range csvReader.Ch {
			if record.Err != nil {
				checkError(record.Err)
			}

			if checkFirstLine {
				checkFirstLine = false

				if groupsStr != "" {
					fieldsG = groupSelection.resolve(record.All, false)
					if len(fieldsG) == 0 {
						checkError(fmt.Errorf("no group fields matched: %s", groupsStr))
					}
				}
				groupValues = make([]string, len(fieldsG))
				groupFields := make(map[int]struct{}, len(fieldsG))
				for _, f := range fieldsG {
					groupFields[f] = struct{}{}
				}
				var expandedStats [][]string
				for i, selection := range dataSelections {
					fields := selection.resolve(record.All, false)
					if len(fields) == 0 {
						checkError(fmt.Errorf("no data fields matched: %s", fieldsStrsD[i]))
					}
					for _, f := range fields {
						if _, overlap := groupFields[f]; overlap {
							checkError(fmt.Errorf("duplicated field in group field and data field: %d", f))
						}
						fieldsD = append(fieldsD, f)
						expandedStats = append(expandedStats, statsList[i])
					}
				}
				statsList = expandedStats
				checkError(validateSummaryNames(names, len(statsList)))

				for i, f := range fieldsD {
					statsI[f] = append(statsI[f], statsList[i][1])
				}
				for _, f := range slices.Sorted(maps.Keys(statsI)) {
					plan := summaryPlan{field: f}
					for _, op := range statsI[f] {
						switch op {
						case "count":
						case "first":
							plan.first = true
						case "last":
							plan.last = true
						case "rand", "collapse":
							plan.text = true
						case "uniq", "unique", "countuniq", "countunique":
							plan.distinct = true
						case "countn":
							plan.numeric = true
						case "sum", "mean":
							plan.numeric, plan.sum = true, true
						case "prod":
							plan.numeric, plan.product = true, true
						case "min", "argmin":
							plan.numeric, plan.minimum = true, true
						case "max", "argmax":
							plan.numeric, plan.maximum = true, true
						case "q1", "q2", "q3", "median":
							plan.numeric, plan.values = true, true
						default:
							plan.numeric, plan.values, plan.keepOrder = true, true, true
						}
						if config.Verbose && (op == "uniq" || op == "unique" || op == "collapse") {
							separatorFields = append(separatorFields, f)
						}
					}
					index[f] = len(plans)
					plans = append(plans, plan)
				}

				if !config.NoHeaderRow || record.IsHeaderRow {
					HeaderRow = record.All
					hasHeaderLine = true
					continue
				}
			}

			for _, f := range separatorFields {
				if strings.Contains(record.All[f-1], separater) {
					log.Warningf("csvtk summary: column %d contains the list separator %q; use -s to choose a separator absent from the input values", f, separater)
					separatorFields = nil
					break
				}
			}

			for i, f := range fieldsG {
				groupValues[i] = record.All[f-1]
			}
			group := encodeFields(groupValues, false)
			columns := data[group]
			if columns == nil {
				columns = make([]summaryColumn, len(plans))
				data[group] = columns
			}
			for i, p := range plans {
				columns[i].add(record.All[p.field-1], p, ignore)
			}
		}

		readerReport(&config, csvReader, file)

		colsOut := len(fieldsG) + len(fieldsD)
		if hasHeaderLine && !config.NoOutHeader {
			record := make([]string, 0, colsOut)
			if len(fieldsG) > 0 {
				for _, i := range fieldsG {
					record = append(record, HeaderRow[i-1])
				}
			}

			for i, ss := range statsList {
				if len(names) > 0 {
					record = append(record, names[i])
				} else {
					record = append(record, HeaderRow[fieldsD[i]-1]+":"+ss[1])
				}
			}

			checkError(writer.Write(record))
		}

		groups := make([]string, 0, len(data))
		groupFields := make(map[string][]string, len(data))
		for group := range data {
			groups = append(groups, group)
			groupFields[group] = decodeFields(group)
		}
		sort.Slice(groups, func(i, j int) bool {
			return slices.Compare(groupFields[groups[i]], groupFields[groups[j]]) < 0
		})

		for _, group := range groups {
			record := make([]string, 0, colsOut)
			if len(fieldsG) > 0 {
				record = append(record, groupFields[group]...)
			}

			for i, ss := range statsList {
				idx := index[fieldsD[i]]
				col := &data[group][idx]
				format := decimalFormat
				switch col.scientific {
				case 'E':
					format = decimalFormatScientificE
				case 'e':
					format = decimalFormatScientifice
				}
				record = append(record, col.result(ss[1], plans[idx].keepOrder, format, decimalFormat, separater, random))
			}
			checkError(writer.Write(record))
			delete(data, group) // Release sorted copies before processing the next group.
		}

	},
}

// summaryPlan records what must survive each row for one physical column.
type summaryPlan struct {
	field                                        int
	first, last, text, distinct                  bool
	numeric, minimum, maximum, values, keepOrder bool
	sum, product                                 bool
}

type summaryExtreme struct {
	value    float64
	text     string // Retain the original literal to refine large integer ties.
	position int
}

// summaryColumn is shared by all operations on one column in a group.
type summaryColumn struct {
	count, countn    int
	first, last      string
	unique           map[string]struct{}
	text             []string
	minimum, maximum summaryExtreme
	values, sorted   []float64
	scientific       byte
	total            summaryTotal
	product          float64
	productExp       int // Power of two factored out until the final result.
}

func (c *summaryColumn) add(text string, p summaryPlan, ignore bool) {
	c.count++
	// encoding/csv fields share the entire row. Copy only retained text.
	keepFirst := p.first && c.count == 1
	keepDistinct := false
	if p.distinct {
		_, exists := c.unique[text]
		keepDistinct = !exists
	}
	if keepFirst || p.last || p.text || keepDistinct {
		text = strings.Clone(text)
	}
	if keepFirst {
		c.first = text
	}
	if p.last {
		c.last = text
	}
	if p.text {
		c.text = append(c.text, text)
	}
	if keepDistinct {
		if c.unique == nil {
			c.unique = make(map[string]struct{})
		}
		c.unique[text] = struct{}{}
	}
	if !p.numeric {
		return
	}
	v, err := parseNumber(text)
	if err == strconv.ErrSyntax {
		if ignore {
			return
		}
		checkError(fmt.Errorf("column %d has non-numeric data: %s, you can use flag -i/--ignore-non-numbers to skip these data", p.field, text))
	}
	checkError(err)
	c.countn++
	if p.sum {
		c.total.add(text, v)
	}
	if p.product {
		if c.countn == 1 {
			c.product = 1
		}
		// Keep both factors normalized even for subnormal inputs.
		fraction, exponent := math.Frexp(v)
		product, shift := math.Frexp(c.product * fraction)
		c.product = product
		c.productExp += exponent + shift
	}
	if p.minimum && (c.countn == 1 || compareNumbers(text, c.minimum.text, v, c.minimum.value) < 0) {
		c.minimum = newSummaryExtreme(v, text, c.countn)
	}
	if p.maximum && (c.countn == 1 || compareNumbers(text, c.maximum.text, v, c.maximum.value) > 0) {
		c.maximum = newSummaryExtreme(v, text, c.countn)
	}
	if p.values {
		c.values = append(c.values, v)
	}
	// E and e can be hexadecimal digits.
	if !strings.ContainsAny(text, "xX") {
		if strings.Contains(text, "E") {
			c.scientific = 'E'
		} else if strings.Contains(text, "e") {
			c.scientific = 'e'
		}
	}
}

func (c *summaryColumn) result(op string, keepOrder bool, format, decimal, sep string, random *rand.Rand) string {
	switch op {
	case "count":
		return strconv.Itoa(c.count)
	case "countn":
		return strconv.Itoa(c.countn)
	case "sum", "mean":
		if c.countn == 0 {
			return "NaN"
		}
		divisor := 1
		if op == "mean" {
			divisor = c.countn
		}
		return c.total.format(format, divisor)
	case "prod":
		if c.countn == 0 {
			return fmt.Sprintf(format, 1.0)
		}
		return fmt.Sprintf(format, math.Ldexp(c.product, c.productExp))
	case "first":
		return c.first
	case "last":
		return c.last
	case "rand":
		return c.text[random.Intn(len(c.text))]
	case "collapse":
		return strings.Join(c.text, sep)
	case "countuniq", "countunique":
		return strconv.Itoa(len(c.unique))
	case "uniq", "unique":
		return strings.Join(slices.Sorted(maps.Keys(c.unique)), sep)
	case "min", "max", "argmin", "argmax":
		if c.countn == 0 {
			return "NaN"
		}
		e := c.minimum
		if op == "max" || op == "argmax" {
			e = c.maximum
		}
		if op == "argmin" || op == "argmax" {
			return fmt.Sprintf(decimal, float64(e.position))
		}
		if math.Abs(e.value) >= 1<<53 {
			// Preserve all integer digits through fixed or scientific formatting.
			n := exactNumber(e.text)
			if n.IsInt() {
				return fmt.Sprintf(format, new(big.Float).SetInt(n.Num()))
			}
		}
		return fmt.Sprintf(format, e.value)
	case "q1", "q2", "q3", "median":
		if c.sorted == nil {
			c.sorted = c.values
			// Preserve the input order for statistics that still use the sample.
			if keepOrder {
				c.sorted = slices.Clone(c.values)
			}
			sort.Float64s(c.sorted)
		}
		return fmt.Sprintf(format, allStats[op](c.sorted))
	default:
		return fmt.Sprintf(format, allStats[op](c.values))
	}
}

var allStats map[string]func([]float64) float64
var allStatsList []string

func init() {
	allStats = make(map[string]func([]float64) float64)
	allStats["stdev"] = scaledStatistic(stat.StdDev, 1, 0x1p-511)
	allStats["entropy"] = entropy
	allStats["variance"] = scaledStatistic(stat.Variance, 2, 0)
	allStats["median"] = func(s []float64) float64 {
		if len(s) == 0 {
			return math.NaN()
		}
		return median(s)
	}
	allStats["q1"] = func(s []float64) float64 {
		if len(s) == 0 {
			return math.NaN()
		}
		return percentileValue(s, 0.25)
	}
	allStats["q2"] = func(s []float64) float64 {
		if len(s) == 0 {
			return math.NaN()
		}
		return median(s)
	}
	allStats["q3"] = func(s []float64) float64 {
		if len(s) == 0 {
			return math.NaN()
		}
		return percentileValue(s, 0.75)
	}

	allStatsList = []string{"count", "countn", "sum", "mean", "prod", "min", "max", "argmin", "argmax", "first", "last", "rand", "unique", "uniq", "countunique", "countuniq", "collapse"}
	for k := range allStats {
		allStatsList = append(allStatsList, k)
	}
	sort.Strings(allStatsList)

	RootCmd.AddCommand(summaryCmd)
	summaryCmd.Flags().StringP("groups", "g", "", `group via fields. e.g., -g 1,2 or -g columnA,columnB`)
	summaryCmd.Flags().StringArrayP("fields", "f", []string{}, fmt.Sprintf(`operations on these fields. e.g., "-f 1:count,1:sum", "-f 2-5:sum", or "-f colA:mean". available operations: %s`, strings.Join(allStatsList, ", ")))
	summaryCmd.Flags().StringSliceP("names", "n", []string{}, "new names for the summary columns")
	summaryCmd.Flags().BoolP("ignore-non-numbers", "i", false, `ignore non-numeric values like "NA" or "N/A"`)
	addDecimalWidthFlag(summaryCmd, "w")
	summaryCmd.Flags().StringP("separater", "s", "; ", "separator for collapsed data")
	summaryCmd.Flags().Int64P("rand-seed", "S", 11, `random seed for operation "rand"`)
}

func validateSummaryNames(names []string, n int) error {
	if len(names) > 0 && len(names) != n {
		return fmt.Errorf("number of names (%d) should be equal to number of summary columns (%d)", len(names), n)
	}
	return nil
}

// scaledStatistic retries in power-of-two units on overflow. For standard
// deviation, also retry below sqrt(min normal) where variance loses precision.
func scaledStatistic(fn func([]float64, []float64) float64, power int, minMagnitude float64) func([]float64) float64 {
	return func(values []float64) float64 {
		result := fn(values, nil)
		if len(values) < 2 || (math.Abs(result) >= minMagnitude && !math.IsInf(result, 0)) {
			return result
		}
		if result == 0 && allEqual(values) {
			return 0
		}
		var largest float64
		for _, v := range values {
			largest = math.Max(largest, math.Abs(v))
		}
		_, exp := math.Frexp(largest)
		scaled := make([]float64, len(values))
		for i, v := range values {
			scaled[i] = math.Ldexp(v, -exp)
		}
		return math.Ldexp(fn(scaled, nil), power*exp)
	}
}

func allEqual(values []float64) bool {
	for _, v := range values[1:] {
		if v != values[0] {
			return false
		}
	}
	return true
}

// entropy returns the Shannon entropy of counts or proportions.
// stat.Entropy expects a distribution, so the values are scaled to a sum of 1.
func entropy(values []float64) float64 {
	total := floats.Sum(values)
	if !(total > 0) {
		return stat.Entropy(values) // Nothing to scale; negative values give NaN.
	}
	// Scale a copy, other operations share the values.
	p := make([]float64, len(values))
	if math.IsInf(total, 1) {
		// Divide by the largest count first so the sum stays finite.
		largest := slices.Max(values)
		if math.IsInf(largest, 1) {
			return math.NaN()
		}
		for i, v := range values {
			if v < 0 {
				return math.NaN()
			}
			p[i] = v / largest
		}
		total = floats.Sum(p)
		values = p
	}
	for i, v := range values {
		p[i] = v / total
	}
	return stat.Entropy(p)
}

// median uses the same overflow-safe interpolation as the other quantiles.
func median(sorted []float64) float64 {
	return percentileValue(sorted, 0.5)
}

/*
This implementation follows R's summary () and quantile (type=7) functions.

	See discussion here:
	http://tolstoy.newcastle.edu.au/R/e17/help/att-1067/Quartiles_in_R.pdf
*/
func percentileValue(sorted []float64, percentile float64) float64 {
	l := len(sorted)
	if l == 0 || percentile < 0 || percentile > 1 {
		return 0
	}
	if l == 1 {
		return sorted[0]
	}

	h := float64(l-1) * percentile
	fh := math.Floor(h)
	left := sorted[int(fh)]
	weight := h - fh
	if weight == 0 {
		return left // Includes the last endpoint, which has no right neighbor.
	}
	right := sorted[int(fh)+1]
	if weight == 0.5 {
		// Add before halving to retain subnormal midpoint rounding. Only
		// halve first when the sum overflows, where underflow is impossible.
		if sum := left + right; !math.IsInf(sum, 0) {
			return sum / 2
		}
		return left/2 + right/2
	}
	if math.Signbit(left) != math.Signbit(right) {
		// Subtracting opposite-sign finite values can overflow.
		return (1-weight)*left + weight*right
	}
	// This form also preserves equal subnormal values without underflow.
	return left + weight*(right-left)
}

// Original digits are only needed when an integer tie could be inexact.
func newSummaryExtreme(value float64, text string, position int) summaryExtreme {
	e := summaryExtreme{value: value, position: position}
	if math.Abs(value) >= 1<<53 {
		e.text = strings.Clone(text)
	}
	return e
}

// summaryTotal uses compensated summation for ordinary values. A wide
// accumulator preserves large integers and handles intermediate overflow.
type summaryTotal struct {
	sum, correction float64
	wide            *big.Float
	exactInteger    bool
}

func (t *summaryTotal) add(text string, x float64) {
	if math.Abs(x) >= 1<<53 {
		exact := exactNumber(text)
		if exact.IsInt() {
			t.widen()
			t.exactInteger = true
			var term big.Float
			t.wide.Add(t.wide, term.SetInt(exact.Num()))
			return
		}
	}
	if t.wide != nil {
		var term big.Float
		t.wide.Add(t.wide, term.SetFloat64(x))
		return
	}
	sum := t.sum + x
	if math.IsInf(sum, 0) {
		t.widen()
		var term big.Float
		t.wide.Add(t.wide, term.SetFloat64(x))
		return
	}
	if math.Abs(t.sum) >= math.Abs(x) {
		t.correction += (t.sum - sum) + x
	} else {
		t.correction += (x - sum) + t.sum
	}
	t.sum = sum
}

func (t *summaryTotal) widen() {
	if t.wide != nil {
		return
	}
	// Cover bits from the smallest subnormal through the largest sum of
	// up to MaxInt finite float64 values. Scaling would discard small terms.
	t.wide = new(big.Float).SetPrec(1074 + 1024 + 63).SetFloat64(t.sum)
	var correction big.Float
	t.wide.Add(t.wide, correction.SetFloat64(t.correction))
}

func (t *summaryTotal) format(format string, divisor int) string {
	// Even exactly represented input integers can produce a sum whose low
	// digits survive only in the compensated term.
	if t.wide == nil && math.Abs(t.sum) >= 1<<53 && t.correction != 0 {
		t.widen()
		t.exactInteger = true
	}
	if t.wide == nil {
		return fmt.Sprintf(format, (t.sum+t.correction)/float64(divisor))
	}
	var quotient, denominator big.Float
	quotient.Quo(t.wide, denominator.SetInt64(int64(divisor)))
	value, _ := quotient.Float64()
	if t.exactInteger && !math.IsInf(value, 0) {
		return fmt.Sprintf(format, &quotient)
	}
	return fmt.Sprintf(format, value)
}
