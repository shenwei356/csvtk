package cmd

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

type xlsxDateCell struct {
	row, col int // Zero-based indexes into the raw CSV data.
	style    int
}

// Capture only the cell metadata that cannot be recovered from row values.
type xlsxSheetMetadata struct {
	textWidth, textHeight int // Explicit text cells, including empty strings trimmed by Rows.Columns.
	collectDates          bool
	dates                 []xlsxISODateCell
	formulas              map[int][]xlsxFormulaCell // keyed by zero-based worksheet row
}

type xlsxISODateCell struct {
	row, col int
	value    string
}

type xlsxFormulaCell struct {
	col                   int
	value, kind, cellType string
}

// scanXLSXDateCells reads style IDs in worksheet order without materializing
// Excelize's random-access worksheet. Complex layouts use the existing reader.
func scanXLSXDateCells(book *excelize.File, sheet string, inputInfo os.FileInfo, dateStyles map[int]xlsxDateFormat) ([]xlsxDateCell, bool) {
	return scanWorksheetXML(book, sheet, inputInfo, func(r io.Reader) ([]xlsxDateCell, bool) {
		return readXLSXDateCellStyles(r, dateStyles)
	})
}

// scanWorksheetXML serves optional fast paths. A failed scan uses Excelize
// for the operation after the input worksheet itself has been validated.
func scanWorksheetXML[T any](book *excelize.File, sheet string, inputInfo os.FileInfo, scan func(io.Reader) (T, bool)) (result T, ok bool) {
	part, err := xlsxWorksheetPart(book, sheet)
	if err != nil {
		return result, false
	}
	err = scanXLSXPart(book, inputInfo, part, func(r io.Reader) error {
		result, ok = scan(r)
		return nil
	})
	return result, ok && err == nil
}

type xlsxRelationships struct {
	XMLName xml.Name
	Items   []xlsxRelationship `xml:"Relationship"`
}

type xlsxRelationship struct {
	ID         string `xml:"Id,attr"`
	Type       string `xml:"Type,attr"`
	Target     string `xml:"Target,attr"`
	TargetMode string `xml:"TargetMode,attr,omitempty"`
}

// Resolve the workbook and worksheet part names through their package
// relationships, including workbooks stored outside the conventional xl path.
func xlsxWorksheetPart(book *excelize.File, sheet string) (string, error) {
	var workbook string
	packageRels, err := readXLSXRelationships(book, "_rels/.rels")
	if err != nil {
		return "", err
	}
	for _, rel := range packageRels.Items {
		if strings.HasSuffix(rel.Type, "/officeDocument") {
			workbook = strings.TrimPrefix(strings.ReplaceAll(rel.Target, "\\", "/"), "/")
			break
		}
	}
	if workbook == "" {
		return "", fmt.Errorf("missing XLSX workbook relationship")
	}
	dir := path.Dir(workbook)
	workbookRels, err := readXLSXRelationships(book, path.Join(dir, "_rels", path.Base(workbook)+".rels"))
	if err != nil {
		return "", err
	}
	for _, item := range book.WorkBook.Sheets.Sheet {
		if item.Name != sheet {
			continue
		}
		for _, rel := range workbookRels.Items {
			if rel.ID == item.ID {
				target := strings.ReplaceAll(rel.Target, "\\", "/")
				if strings.HasPrefix(target, "/") {
					return strings.TrimPrefix(path.Clean(target), "/"), nil
				}
				return path.Join(dir, target), nil
			}
		}
		break
	}
	return "", fmt.Errorf("missing XLSX worksheet part for %q", sheet)
}

func readXLSXRelationships(book *excelize.File, name string) (rels xlsxRelationships, err error) {
	part, ok := book.Pkg.Load(name)
	if !ok {
		return rels, fmt.Errorf("missing XLSX relationships %q", name)
	}
	err = xml.Unmarshal(part.([]byte), &rels)
	return rels, err
}

const xlsxSharedStringsPart = "xl/sharedStrings.xml"

// Read in-memory parts directly. Excelize spills large parts to private
// temporary files, so stream their entries from the same original workbook.
func scanXLSXPart(book *excelize.File, inputInfo os.FileInfo, name string, scan func(io.Reader) error) (err error) {
	if part, ok := book.Pkg.Load(name); ok {
		return scan(bytes.NewReader(part.([]byte)))
	}
	source, err := os.Open(book.Path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(inputInfo, info) || inputInfo.Size() != info.Size() || !inputInfo.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("XLSX file changed while reading: %s", book.Path)
	}
	archive, err := zip.NewReader(source, info.Size())
	if err != nil {
		return err
	}
	// Match Excelize's path normalization, including its shared string path.
	for i := len(archive.File) - 1; i >= 0; i-- {
		entry := archive.File[i]
		entryName := strings.ReplaceAll(entry.Name, "\\", "/")
		if entryName != name && !(name == xlsxSharedStringsPart && strings.EqualFold(entryName, name)) {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return err
		}
		return errors.Join(scan(reader), reader.Close())
	}
	return fmt.Errorf("missing XLSX part %q: %w", name, os.ErrNotExist)
}

// Excelize's row iterator can suppress XML errors and invalid shared string
// indices. Validate the original parts before interpreting any rows.
func validateWorksheetIntegrity(book *excelize.File, sheet string, inputInfo os.FileInfo, metadata *xlsxSheetMetadata) error {
	part, err := xlsxWorksheetPart(book, sheet)
	if err != nil {
		return err
	}
	readSharedStringCount := func() (count int, err error) {
		err = scanXLSXPart(book, inputInfo, xlsxSharedStringsPart, func(r io.Reader) error {
			var readErr error
			count, readErr = countXLSXSharedStrings(r)
			return readErr
		})
		return count, err
	}
	return scanXLSXPart(book, inputInfo, part, func(r io.Reader) error {
		return checkSheetXMLIntegrity(r, readSharedStringCount, metadata)
	})
}

// Count the actual entries. The optional uniqueCount attribute may be
// missing or stale, and validating indices must use the table Excelize reads.
func countXLSXSharedStrings(r io.Reader) (int, error) {
	d := xml.NewDecoder(r)
	count, depth := 0, 0
	rootSeen := false
	for {
		token, err := d.Token()
		if err == io.EOF && rootSeen {
			return count, nil
		}
		if err != nil {
			return 0, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if rootSeen || token.Name.Local != "sst" {
					return 0, fmt.Errorf("expected one sst root element")
				}
				rootSeen = true
			} else if depth == 1 && token.Name.Local == "si" {
				count++
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(token)) > 0 {
				return 0, fmt.Errorf("unexpected text outside sst root element")
			}
		}
	}
}

func checkSheetXMLIntegrity(r io.Reader, readSharedStringCount func() (int, error), metadata *xlsxSheetMetadata) error {
	d := xml.NewDecoder(r)
	rootSeen, inData := false, false
	var cellType string
	depth, sst := 0, -1
	row, col := 0, 0
	for {
		token, err := d.Token()
		if err == io.EOF && rootSeen {
			return nil
		}
		if err != nil {
			return fmt.Errorf("worksheet XML: %w", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			depth++
			switch {
			case depth == 1:
				if rootSeen || token.Name.Local != "worksheet" {
					return fmt.Errorf("worksheet XML: expected one worksheet root element")
				}
				rootSeen = true
			case depth == 2:
				inData = token.Name.Local == "sheetData"
			case depth == 3 && inData && token.Name.Local == "row":
				row++
				col = 0
				for _, attr := range token.Attr {
					if attr.Name.Local == "r" {
						if r, err := strconv.Atoi(attr.Value); err == nil && r > 0 {
							row = r
						}
					}
				}
			case depth == 4 && inData:
				cellType = ""
				if token.Name.Local != "c" {
					continue
				}
				col++
				for _, attr := range token.Attr {
					switch attr.Name.Local {
					case "t":
						cellType = attr.Value
					case "r":
						if c, _, err := excelize.CellNameToCoordinates(attr.Value); err == nil && c > 0 {
							col = c
						}
					}
				}
				// Some writers (including openpyxl) omit <is> for an empty string.
				if cellType == "inlineStr" {
					metadata.textWidth = max(metadata.textWidth, col)
					metadata.textHeight = max(metadata.textHeight, row)
				}
			case depth == 5 && inData && token.Name.Local == "f" && metadata.formulas != nil:
				formula := xlsxFormulaCell{col: col, cellType: cellType}
				for _, attr := range token.Attr {
					if attr.Name.Local == "t" {
						formula.kind = attr.Value
					}
				}
				if err := d.DecodeElement(&formula.value, &token); err != nil {
					return fmt.Errorf("worksheet XML: %w", err)
				}
				depth--
				metadata.formulas[row-1] = append(metadata.formulas[row-1], formula)
			case depth == 5 && inData && token.Name.Local == "v" && (cellType == "s" || (cellType == "d" && metadata.collectDates)):
				var value string
				if err := d.DecodeElement(&value, &token); err != nil {
					return fmt.Errorf("worksheet XML: %w", err)
				}
				depth-- // DecodeElement consumed the closing tag.
				if cellType == "d" {
					metadata.dates = append(metadata.dates, xlsxISODateCell{row: row - 1, col: col - 1, value: value})
					continue
				}
				if value == "" {
					continue // An empty cell has no shared string reference.
				}
				value = strings.TrimSpace(value)
				index, err := strconv.Atoi(value)
				if err != nil || index < 0 {
					return fmt.Errorf("invalid shared string index %q", value)
				}
				if sst < 0 {
					sst, err = readSharedStringCount()
					if err != nil {
						return fmt.Errorf("shared string table: %w", err)
					}
				}
				if index >= sst {
					return fmt.Errorf("shared string index %d out of range (%d entries in table)", index, sst)
				}
				metadata.textWidth = max(metadata.textWidth, col)
				metadata.textHeight = max(metadata.textHeight, row)
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(token)) > 0 {
				return fmt.Errorf("worksheet XML: unexpected text outside worksheet root element")
			}
		}
	}
}

func readXLSXDateCellStyles(reader io.Reader, dateStyles map[int]xlsxDateFormat) ([]xlsxDateCell, bool) {
	decoder := xml.NewDecoder(reader)
	var cells []xlsxDateCell
	inSheet, inData := false, false
	_, defaultDate := dateStyles[0]
	for {
		token, err := decoder.RawToken()
		if err == io.EOF {
			return cells, inSheet && !inData
		}
		if err != nil {
			return nil, false
		}
		if end, ok := token.(xml.EndElement); ok && end.Name.Local == "sheetData" {
			inData = false
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "worksheet":
			inSheet = true
		case "sheetData":
			inData = true
		case "mergeCells":
			return nil, false
		case "col", "row":
			attr := "s"
			if start.Name.Local == "col" {
				attr = "style"
			}
			for _, item := range start.Attr {
				if item.Name.Local == attr {
					id, _ := strconv.Atoi(item.Value)
					_, dateStyle := dateStyles[id]
					// A non-date row or column style can override a default date.
					if id != 0 && (dateStyle || defaultDate) {
						return nil, false
					}
				}
			}
		case "c":
			if !inData {
				continue
			}
			var ref, cellType string
			var style int
			for _, attr := range start.Attr {
				switch attr.Name.Local {
				case "s":
					style, _ = strconv.Atoi(attr.Value)
				case "r":
					ref = attr.Value
				case "t":
					cellType = attr.Value
				}
			}
			if _, ok := dateStyles[style]; !ok || (cellType != "" && cellType != "n") {
				continue
			}
			col, row, err := excelize.CellNameToCoordinates(ref)
			if err != nil {
				return nil, false
			}
			cells = append(cells, xlsxDateCell{row: row - 1, col: col - 1, style: style})
		}
	}
}

// ISO cells store calendar components directly. Render them in the workbook's
// date system so both ISO and serial dates use the same number format.
func formatXLSXISODates(book *excelize.File, sheet string, rows [][]string, firstRow int, dates []xlsxISODateCell) error {
	if len(dates) == 0 || len(rows) == 0 {
		return nil
	}
	styles := xlsxDateStyles(book)
	if len(styles) == 0 {
		return nil
	}
	renderer, err := newXLSXDateRenderer(book)
	if err != nil {
		return err
	}
	defer renderer.book.Close()
	for _, date := range dates {
		row := date.row - firstRow
		if row < 0 || row >= len(rows) || date.col < 0 || date.col >= len(rows[row]) {
			continue
		}
		cell, err := excelize.CoordinatesToCellName(date.col+1, date.row+1)
		if err != nil {
			return err
		}
		style, err := book.GetCellStyle(sheet, cell)
		if err != nil {
			return err
		}
		format, ok := styles[style]
		if !ok {
			continue
		}
		serial, ok := xlsxISOSerial(strings.TrimSpace(date.value), renderer.date1904)
		if !ok {
			continue
		}
		numberFormat := format.numberFormat(serial)
		if numberFormat == (xlsxNumberFormat{}) {
			continue
		}
		value := strconv.FormatFloat(serial, 'f', -1, 64)
		rows[row][date.col], err = renderer.render(numberFormat, value)
		if err != nil {
			return err
		}
	}
	return nil
}

func xlsxISOSerial(value string, date1904 bool) (float64, bool) {
	// Store a time-only cell as a fraction of a day.
	if t, err := time.Parse("15:04:05", value); err == nil {
		return float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400 + float64(t.Nanosecond())/86400e9, true
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", time.DateOnly} {
		t, err := time.Parse(layout, value)
		if err != nil {
			continue
		}
		epoch := time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
		if date1904 {
			epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		// Excel displays wall-clock components, without a stored timezone.
		_, offset := t.Zone()
		serial := float64(t.Unix()+int64(offset)-epoch.Unix())/86400 + float64(t.Nanosecond())/86400e9
		if !date1904 && serial >= 60 {
			serial++ // Excel assigns serial 60 to the fictitious 1900-02-29.
		}
		return serial, serial >= 0
	}
	return 0, false
}
