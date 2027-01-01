package cmd

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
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
