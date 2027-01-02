package cmd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"

	"github.com/xuri/excelize/v2"
)

// SetCellFormula keeps the cached value but always sets its type to str.
// Restore the source types after Excelize serializes the copied worksheets.
func preserveSplitXLSXCacheTypes(book *excelize.File, sheets map[string]map[string]string) {
	newWriter := book.ZipWriter
	book.ZipWriter = func(w io.Writer) excelize.ZipWriter {
		return &splitXLSXCacheWriter{ZipWriter: newWriter(w), book: book, sheets: sheets}
	}
}

type splitXLSXCacheWriter struct {
	excelize.ZipWriter
	book   *excelize.File
	sheets map[string]map[string]string
	parts  map[string]map[string]string
}

func (w *splitXLSXCacheWriter) Create(name string) (io.Writer, error) {
	if w.parts == nil {
		// The workbook relationships and XML parts include the new sheets
		// by the time Excelize asks the ZIP writer for the first entry.
		w.parts = make(map[string]map[string]string, len(w.sheets))
		for sheet, types := range w.sheets {
			part, err := xlsxWorksheetPart(w.book, sheet)
			if err != nil {
				return nil, err
			}
			w.parts[part] = types
		}
	}
	if types := w.parts[name]; len(types) > 0 {
		part, ok := w.book.Pkg.Load(name)
		if !ok {
			return nil, fmt.Errorf("missing XLSX worksheet part %q", name)
		}
		data, err := restoreSplitXLSXCacheTypes(part.([]byte), types)
		if err != nil {
			return nil, fmt.Errorf("worksheet %q: %w", name, err)
		}
		w.book.Pkg.Store(name, data)
	}
	return w.ZipWriter.Create(name)
}

// Copy the serialized XML verbatim except for the type attribute of linked cells.
func restoreSplitXLSXCacheTypes(data []byte, types map[string]string) ([]byte, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var output bytes.Buffer
	copied, remaining := 0, len(types)
	const attribute = ` t="str"`
	for remaining > 0 {
		start := int(decoder.InputOffset())
		token, err := decoder.RawToken()
		if err != nil {
			if err == io.EOF {
				return nil, fmt.Errorf("missing %d linked formula cells", remaining)
			}
			return nil, err
		}
		cell, ok := token.(xml.StartElement)
		if !ok || cell.Name.Local != "c" {
			continue
		}
		for _, attr := range cell.Attr {
			if attr.Name.Local != "r" {
				continue
			}
			cellType, ok := types[attr.Value]
			if !ok {
				break
			}
			end := int(decoder.InputOffset())
			index := bytes.Index(data[start:end], []byte(attribute))
			if index < 0 {
				return nil, fmt.Errorf("missing cached formula type at %s", attr.Value)
			}
			offset := start + index
			output.Write(data[copied:offset])
			if cellType != "" {
				output.WriteString(` t="`)
				if err := xml.EscapeText(&output, []byte(cellType)); err != nil {
					return nil, err
				}
				output.WriteByte('"')
			}
			copied = offset + len(attribute)
			remaining--
			break
		}
	}
	output.Write(data[copied:])
	return output.Bytes(), nil
}
