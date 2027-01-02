package cmd

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// fieldList decodes one CSV record, just like a StringSlice flag. Most
// arguments contain no quotes and need no buffered CSV reader.
func fieldList(spec string) []string {
	if spec == "" {
		return nil
	}
	if !strings.ContainsAny(spec, "\"\r\n") {
		return strings.Split(spec, ",")
	}
	r := csv.NewReader(strings.NewReader(spec))
	fields, err := r.Read()
	if err != nil {
		checkError(fmt.Errorf("invalid field list %q: %w", spec, err))
	}
	if _, err := r.Read(); err != io.EOF {
		checkError(fmt.Errorf("expected one CSV record in field list %q", spec))
	}
	return fields
}

// expandFieldStrSlice applies fieldList to each flag value and flattens the
// result. StringArray flags keep whole values so newlines reach fieldList's
// one-record check instead of being silently dropped by slice CSV decoding.
func expandFieldStrSlice(strs []string) []string {
	fields := make([]string, 0, len(strs))
	for _, spec := range strs {
		fields = append(fields, fieldList(spec)...)
	}
	return fields
}

// Anchor flags historically accept a single literal name, including commas.
// Also accept the same quoting as a one-element field list.
func anchorName(spec string) string {
	if !strings.HasPrefix(spec, `"`) {
		return spec
	}
	fields := fieldList(spec)
	if len(fields) != 1 || fields[0] == "" {
		checkError(fmt.Errorf("expected one column name in %q", spec))
	}
	return fields[0]
}

// fieldSelection keeps one field argument independent of other selections.
// In particular, exclusions apply to this selection alone, not to joined flags.
type fieldSelection struct {
	numbers   []int       // One-based requested columns, negative for exclusions.
	names     []string    // Literal or fuzzy column names, including exclusion prefixes.
	exclude   bool        // Whether the result is the complement of the requested fields.
	rangeEnds map[int]int // Range position to inclusive end, or zero for an open range.
}

// newFieldSelection parses syntax before any input or output is opened.
func newFieldSelection(spec string) fieldSelection {
	return fieldSelectionFromList(fieldList(spec))
}

// StringSlice flags have already decoded CSV quoting, including literal commas.
func fieldSelectionFromList(fields []string) fieldSelection {
	numbers, names, exclude, _, rangeEnds := parseFields(fields, true, false)
	return fieldSelection{numbers: numbers, names: names, exclude: exclude, rangeEnds: rangeEnds}
}

// resolve returns one-based columns in requested order, retaining explicit repeats.
// Exclusions instead return the remaining physical columns in input order.
func (s fieldSelection) resolve(header []string, fuzzy bool) []int {
	fields, err := s.resolveChecked(header, fuzzy)
	checkError(err)
	return fields
}

func (s fieldSelection) resolveChecked(header []string, fuzzy bool) ([]int, error) {
	var fields []int
	if len(s.names) > 0 {
		for _, name := range s.names {
			if s.exclude {
				name = name[1:]
			}
			matches := 0
			match := func(column string) bool { return column == name }
			if fuzzy {
				match = fuzzyField2Regexp(name).MatchString
			}
			for i, column := range header {
				if match(column) {
					fields = append(fields, i+1)
					matches++
				}
			}
			if !fuzzy && matches == 0 {
				return nil, fmt.Errorf("column %q not found", name)
			}
			if !fuzzy && matches > 1 {
				return nil, fmt.Errorf("the selected colname is duplicated in the input data: %s", name)
			}
		}
	} else {
		numbers, _, err := expandFieldRangesChecked(s.numbers, s.rangeEnds, len(header), false, false)
		if err != nil {
			return nil, err
		}
		for _, field := range numbers {
			if s.exclude {
				field = -field
			}
			if !s.exclude && field > len(header) {
				return nil, fmt.Errorf("field (%d) out of range (%d)", field, len(header))
			}
			fields = append(fields, field)
		}
	}
	if !s.exclude {
		return fields, nil
	}
	excluded := make(map[int]struct{}, len(fields))
	for _, field := range fields {
		excluded[field] = struct{}{}
	}
	fields = fields[:0]
	for i := range header {
		if _, skip := excluded[i+1]; !skip {
			fields = append(fields, i+1)
		}
	}
	return fields, nil
}

// expandFieldRanges waits for the physical width before allocating columns.
// Keep one missing field per closed range. cut -b streams any extra blanks.
func expandFieldRanges(numbers []int, ends map[int]int, width int, allowMissing, blankMissing bool) ([]int, map[int]int) {
	fields, extra, err := expandFieldRangesChecked(numbers, ends, width, allowMissing, blankMissing)
	checkError(err)
	return fields, extra
}

func expandFieldRangesChecked(numbers []int, ends map[int]int, width int, allowMissing, blankMissing bool) ([]int, map[int]int, error) {
	if len(ends) == 0 {
		return numbers, nil, nil
	}
	// Most commands select the entire row with "1-". Allocate once for
	// that common case without sizing buffers from an unchecked endpoint.
	capacity := len(numbers)
	if len(numbers) == 1 && numbers[0] == 1 {
		end := ends[0]
		if end == 0 {
			end = width
		}
		capacity = min(width, end)
	}
	fields := make([]int, 0, capacity)
	var extra map[int]int
	for i, start := range numbers {
		end, ranged := ends[i]
		if !ranged {
			fields = append(fields, start)
			continue
		}
		sign := 1
		if start < 0 {
			start, end, sign = -start, -end, -1
		}
		if sign > 0 && !allowMissing && (start > width || end > width) {
			return nil, nil, fmt.Errorf("field (%d) out of range (%d)", max(start, width+1), width)
		}
		if end == 0 {
			end = width
		}
		for j := start; j <= min(end, width); j++ {
			fields = append(fields, sign*j)
		}
		if sign > 0 && end > width {
			first := max(start, width+1)
			if blankMissing && first < end {
				if extra == nil {
					extra = make(map[int]int)
				}
				extra[len(fields)] = end - first
			}
			fields = append(fields, first)
		}
	}
	return fields, extra, nil
}
