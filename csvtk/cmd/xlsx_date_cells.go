package cmd

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type xlsxDateCell struct {
	row, col int // Zero-based indexes into the raw CSV data.
	style    int
}

// scanXLSXDateCells reads style IDs in worksheet order without materializing
// Excelize's random-access worksheet. Complex layouts use the existing reader.
func scanXLSXDateCells(book *excelize.File, sheet string, inputInfo os.FileInfo, dateStyles map[int]xlsxDateFormat) ([]xlsxDateCell, bool) {
	return scanWorksheetXML(book, sheet, inputInfo, func(r io.Reader) ([]xlsxDateCell, bool) {
		return readXLSXDateCellStyles(r, dateStyles)
	})
}

// scanWorksheetXML resolves workbook relationships once for either an
// in-memory worksheet or an XML part spilled to disk by Excelize.
func scanWorksheetXML[T any](book *excelize.File, sheet string, inputInfo os.FileInfo, scan func(io.Reader) (T, bool)) (T, bool) {
	var zero T
	relPart, ok := book.Pkg.Load("xl/_rels/workbook.xml.rels")
	if !ok || book.WorkBook == nil {
		return zero, false
	}
	sheetID := ""
	for _, item := range book.WorkBook.Sheets.Sheet {
		if item.Name == sheet {
			sheetID = item.ID
			break
		}
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if sheetID == "" || xml.Unmarshal(relPart.([]byte), &rels) != nil {
		return zero, false
	}
	for _, rel := range rels.Items {
		if rel.ID != sheetID {
			continue
		}
		target := rel.Target
		if strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(path.Clean(target), "/")
		} else {
			target = path.Join("xl", target)
		}
		if part, ok := book.Pkg.Load(target); ok {
			return scan(bytes.NewReader(part.([]byte)))
		}
		// Excelize spills large worksheet parts to private temporary files.
		// Reopen the original ZIP entry to keep this pass streaming.
		source, err := os.Open(book.Path)
		if err != nil {
			return zero, false
		}
		defer source.Close()
		info, err := source.Stat()
		if err != nil || !os.SameFile(inputInfo, info) ||
			inputInfo.Size() != info.Size() || !inputInfo.ModTime().Equal(info.ModTime()) {
			return zero, false
		}
		archive, err := zip.NewReader(source, info.Size())
		if err != nil {
			return zero, false
		}
		reader, err := archive.Open(target)
		if err != nil {
			return zero, false
		}
		defer reader.Close()
		return scan(reader)
	}
	return zero, false
}

// validateWorksheetIntegrity checks that the worksheet XML was not truncated
// and that all shared-string cell indices are within the SST table bounds.
// It only inspects parts already loaded into memory by Excelize; spilled parts
// from large valid files are skipped. Excelize's row iterator silently stops
// at XML errors without surfacing them through it.Error().
func validateWorksheetIntegrity(book *excelize.File, sheet string) error {
	xmlData := inMemoryWorksheetXML(book, sheet)
	if xmlData == nil {
		return nil // spilled to disk from a valid file; skip
	}
	sst := inMemorySSTSize(book)
	return checkSheetXMLIntegrity(xmlData, sst)
}

// inMemoryWorksheetXML returns the raw worksheet XML bytes from book.Pkg, or
// nil when the part is not in memory (spilled to disk by Excelize).
func inMemoryWorksheetXML(book *excelize.File, sheet string) []byte {
	relPart, ok := book.Pkg.Load("xl/_rels/workbook.xml.rels")
	if !ok || book.WorkBook == nil {
		return nil
	}
	sheetID := ""
	for _, item := range book.WorkBook.Sheets.Sheet {
		if item.Name == sheet {
			sheetID = item.ID
			break
		}
	}
	if sheetID == "" {
		return nil
	}
	var rels struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if xml.Unmarshal(relPart.([]byte), &rels) != nil {
		return nil
	}
	for _, rel := range rels.Items {
		if rel.ID != sheetID {
			continue
		}
		target := rel.Target
		if strings.HasPrefix(target, "/") {
			target = strings.TrimPrefix(path.Clean(target), "/")
		} else {
			target = path.Join("xl", target)
		}
		if part, ok := book.Pkg.Load(target); ok {
			return part.([]byte)
		}
		return nil // spilled; skip validation
	}
	return nil
}

// inMemorySSTSize returns the number of unique shared strings from the
// in-memory sharedStrings.xml, or -1 when no SST is present.
func inMemorySSTSize(book *excelize.File) int {
	part, ok := book.Pkg.Load("xl/sharedStrings.xml")
	if !ok {
		return -1
	}
	d := xml.NewDecoder(bytes.NewReader(part.([]byte)))
	siCount := 0
	for {
		token, err := d.RawToken()
		if err != nil {
			break
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if start.Name.Local == "sst" {
			// Prefer the declared unique count; fall through to counting <si> on miss.
			for _, a := range start.Attr {
				if a.Name.Local == "uniqueCount" {
					if n, err := strconv.Atoi(a.Value); err == nil {
						return n
					}
				}
			}
		}
		if start.Name.Local == "si" {
			siCount++
		}
	}
	return siCount
}

// checkSheetXMLIntegrity scans worksheet XML in a single pass and returns an
// error if the XML is truncated or any shared-string index exceeds sst (the
// number of unique entries). Pass sst=-1 to skip index validation.
func checkSheetXMLIntegrity(data []byte, sst int) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	inData, sheetClosed := false, false
	inValue, cellShared := false, false
	for {
		token, err := d.RawToken()
		if err == io.EOF {
			// sheetClosed guarantees the root element ended cleanly, catching
			// truncation anywhere before </worksheet>, including after sheetData.
			if !sheetClosed || inData {
				return fmt.Errorf("unexpected EOF in worksheet XML")
			}
			return nil
		}
		if err != nil {
			// Malformed XML mid-element (e.g. truncated start tag).
			return fmt.Errorf("unexpected EOF in worksheet XML: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sheetData":
				inData = true
			case "c":
				cellShared = false
				for _, a := range t.Attr {
					if a.Name.Local == "t" && a.Value == "s" {
						cellShared = true
					}
				}
			case "v":
				inValue = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "worksheet":
				sheetClosed = true
			case "sheetData":
				inData = false
			case "v":
				inValue = false
				cellShared = false
			}
		case xml.CharData:
			if inValue && cellShared && sst >= 0 {
				idx, err := strconv.Atoi(strings.TrimSpace(string(t)))
				if err == nil && idx >= sst {
					return fmt.Errorf("shared string index %d out of range (%d entries in table)", idx, sst)
				}
			}
		}
	}
}

func readXLSXDateCellStyles(reader io.Reader, dateStyles map[int]xlsxDateFormat) ([]xlsxDateCell, bool) {
	decoder := xml.NewDecoder(reader)
	var cells []xlsxDateCell
	inSheet, inData := false, false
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
					if _, ok := dateStyles[id]; ok {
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
