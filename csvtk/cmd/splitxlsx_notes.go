package cmd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type splitXLSXNotes struct {
	relationships xlsxRelationships
	comments      xlsxRelationship
	drawingID     string
	dir           string
}

func xlsxPartRelationships(part string) string {
	return path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
}

func readSplitXLSXNotes(book *excelize.File, sheet string, info os.FileInfo) (*splitXLSXNotes, error) {
	part, err := xlsxWorksheetPart(book, sheet)
	if err != nil {
		return nil, err
	}
	relsPart := xlsxPartRelationships(part)
	if _, ok := book.Pkg.Load(relsPart); !ok {
		return nil, nil
	}
	rels, err := readXLSXRelationships(book, relsPart)
	if err != nil {
		return nil, err
	}
	notes := &splitXLSXNotes{relationships: rels, dir: path.Dir(part)}
	for _, rel := range rels.Items {
		if strings.HasSuffix(rel.Type, "/comments") {
			notes.comments = rel
			break
		}
	}
	if notes.comments.ID == "" {
		return nil, nil
	}
	// Only the worksheet's legacy drawing contains notes. Header and footer
	// drawings can have separate VML relationships.
	err = scanXLSXPart(book, info, part, func(r io.Reader) error {
		d := xml.NewDecoder(r)
		for {
			token, err := d.Token()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if element, ok := token.(xml.StartElement); ok && element.Name.Local == "legacyDrawing" {
				for _, attr := range element.Attr {
					if attr.Name.Local == "id" {
						notes.drawingID = attr.Value
					}
				}
				return nil
			}
		}
	})
	return notes, err
}

// A note can anchor a cell after the last value in the worksheet.
func (notes *splitXLSXNotes) bounds(book *excelize.File) (width, height int, err error) {
	part, data, err := notes.part(book, notes.comments.Target)
	if err != nil {
		return 0, 0, err
	}
	var comments struct {
		Cells []struct {
			Ref string `xml:"ref,attr"`
		} `xml:"commentList>comment"`
	}
	if err := xml.Unmarshal(data, &comments); err != nil {
		return 0, 0, fmt.Errorf("XLSX note part %q: %w", part, err)
	}
	for _, comment := range comments.Cells {
		col, row, err := excelize.CellNameToCoordinates(comment.Ref)
		if err != nil {
			return 0, 0, fmt.Errorf("XLSX note part %q: %w", part, err)
		}
		width, height = max(width, col), max(height, row)
	}
	return width, height, nil
}

func (notes *splitXLSXNotes) part(book *excelize.File, target string) (string, []byte, error) {
	source := strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(source, "/") {
		source = strings.TrimPrefix(path.Clean(source), "/")
	} else {
		source = path.Join(notes.dir, source)
	}
	original, ok := book.Pkg.Load(source)
	if !ok {
		return "", nil, fmt.Errorf("missing XLSX note part %q", source)
	}
	return source, original.([]byte), nil
}

// CopySheet shares the source's note parts. Give each generated sheet its own
// parts, remapping or removing notes before Excelize deletes worksheet rows.
func (notes *splitXLSXNotes) copyTo(book *excelize.File, targetID int, rows []int) error {
	rels := notes.relationships
	rels.Items = slices.Clone(rels.Items)
	emptyComments := false
	for i, rel := range rels.Items {
		isComment := rel.ID == notes.comments.ID
		if !isComment && rel.ID != notes.drawingID {
			continue
		}
		source, original, err := notes.part(book, rel.Target)
		if err != nil {
			return err
		}
		var data []byte
		if isComment {
			data, emptyComments, err = remapXLSXComments(original, rows)
		} else {
			data, err = remapXLSXNoteDrawing(original, rows)
		}
		if err != nil {
			return fmt.Errorf("XLSX note part %q: %w", source, err)
		}
		if isComment && emptyComments {
			continue
		}

		ext := path.Ext(source)
		base := strings.TrimSuffix(source, ext)
		target := fmt.Sprintf("%s-csvtk-%d%s", base, targetID, ext)
		for n := 2; ; n++ {
			if _, exists := book.Pkg.Load(target); !exists {
				break
			}
			target = fmt.Sprintf("%s-csvtk-%d-%d%s", base, targetID, n, ext)
		}
		book.Pkg.Store(target, data)
		// Non-note shapes can still refer to resources through the drawing's
		// relationships. Both drawings are in the same package directory.
		if drawingRels, ok := book.Pkg.Load(xlsxPartRelationships(source)); ok {
			book.Pkg.Store(xlsxPartRelationships(target), drawingRels)
		}
		types := book.ContentTypes
		for _, override := range types.Overrides {
			if override.PartName == "/"+source {
				override.PartName = "/" + target
				types.Overrides = append(types.Overrides, override)
				break
			}
		}
		rels.Items[i].Target = "/" + target
		if relative, ok := strings.CutPrefix(target, "xl/"); ok {
			rels.Items[i].Target = "../" + relative
		}
	}
	if emptyComments {
		rels.Items = slices.DeleteFunc(rels.Items, func(rel xlsxRelationship) bool { return rel.ID == notes.comments.ID })
	}
	data, err := xml.Marshal(rels)
	if err != nil {
		return err
	}
	book.Pkg.Store(xlsxPartRelationships(fmt.Sprintf("xl/worksheets/sheet%d.xml", targetID)), data)
	return nil
}

var xlsxCommentRef = regexp.MustCompile(`[ \t\r\n]ref[ \t\r\n]*=[ \t\r\n]*(?:"[^"]*"|'[^']*')`)

func remapXLSXComments(data []byte, rows []int) ([]byte, bool, error) {
	empty := true
	result, err := rewriteXLSXNoteElements(data, "comment", func(start xml.StartElement, tag, body []byte) ([]byte, error) {
		for _, attr := range start.Attr {
			if attr.Name.Local != "ref" {
				continue
			}
			col, old, err := excelize.CellNameToCoordinates(attr.Value)
			if err != nil {
				return nil, err
			}
			row, keep := slices.BinarySearch(rows, old-1)
			if !keep {
				return nil, nil
			}
			cell, err := excelize.CoordinatesToCellName(col, row+1)
			if err != nil {
				return nil, err
			}
			empty = false
			return append(xlsxCommentRef.ReplaceAll(tag, []byte(` ref="`+cell+`"`)), body...), nil
		}
		return nil, fmt.Errorf("comment without a cell reference")
	})
	return result, empty, err
}

func remapXLSXNoteDrawing(data []byte, rows []int) ([]byte, error) {
	return rewriteXLSXNoteElements(data, "shape", func(_ xml.StartElement, tag, body []byte) ([]byte, error) {
		var shape struct {
			Client struct {
				Kind string `xml:"ObjectType,attr"`
				Row  int    `xml:"Row"`
			} `xml:"ClientData"`
		}
		element := make([]byte, 0, len(tag)+len(body))
		element = append(append(element, tag...), body...)
		if err := xml.Unmarshal(element, &shape); err != nil {
			return nil, err
		}
		if shape.Client.Kind != "Note" {
			return element, nil
		}
		newRow, keep := slices.BinarySearch(rows, shape.Client.Row)
		if !keep {
			return nil, nil
		}
		if newRow == shape.Client.Row {
			return element, nil
		}
		element, err := rewriteXLSXNoteElements(element, "Row", func(_ xml.StartElement, tag, body []byte) ([]byte, error) {
			return replaceXLSXNoteText(tag, body, strconv.Itoa(newRow))
		})
		if err != nil {
			return nil, err
		}
		return rewriteXLSXNoteElements(element, "Anchor", func(_ xml.StartElement, tag, body []byte) ([]byte, error) {
			end := bytes.LastIndexByte(body, '<')
			if end < 0 {
				return append(bytes.Clone(tag), body...), nil
			}
			anchor := strings.Split(string(body[:end]), ",")
			if len(anchor) != 8 {
				return nil, fmt.Errorf("expected eight coordinates in VML note anchor")
			}
			shift := newRow - shape.Client.Row
			for _, i := range []int{2, 6} {
				row, err := strconv.Atoi(strings.TrimSpace(anchor[i]))
				if err != nil {
					return nil, err
				}
				anchor[i] = strconv.Itoa(max(0, row+shift))
			}
			return replaceXLSXNoteText(tag, body, strings.Join(anchor, ","))
		})
	})
}

func replaceXLSXNoteText(tag, body []byte, value string) ([]byte, error) {
	end := bytes.LastIndexByte(body, '<')
	if end < 0 {
		return nil, fmt.Errorf("missing XLSX note coordinate")
	}
	result := make([]byte, 0, len(tag)+len(value)+len(body))
	return append(append(append(result, tag...), value...), body[end:]...), nil
}

// Leave untouched XML, including namespace declarations and rich text, verbatim.
func rewriteXLSXNoteElements(data []byte, name string, rewrite func(xml.StartElement, []byte, []byte) ([]byte, error)) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	copied := int64(0)
	for {
		start := d.InputOffset()
		token, err := d.Token()
		if err == io.EOF {
			out.Write(data[copied:])
			return out.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
		element, ok := token.(xml.StartElement)
		if !ok || element.Name.Local != name {
			continue
		}
		tagEnd := d.InputOffset()
		if err := d.Skip(); err != nil {
			return nil, err
		}
		end := d.InputOffset()
		replacement, err := rewrite(element, data[start:tagEnd], data[tagEnd:end])
		if err != nil {
			return nil, err
		}
		out.Write(data[copied:start])
		out.Write(replacement)
		copied = end
	}
}
