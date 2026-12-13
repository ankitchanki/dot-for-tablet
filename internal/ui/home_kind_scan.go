package ui

import (
	"context"
	"encoding/xml"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"dot/internal/document"
)

type libraryFileKind uint8

const (
	libraryKindUnknown libraryFileKind = iota
	libraryKindOther
	libraryKindInk
	libraryKindPlainPDF
	libraryKindPDFNotes
)

// Determine type from saved notebook structure, not title, pen font or
// thumbnail. Read only bounded XML; never extract attachments for this.
func savedNotebookKind(ctx context.Context, p string) libraryFileKind {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".dott", ".ink", ".xopp", ".xoj":
	default:
		return libraryKindOther
	}
	source, _, close, err := openLibraryNotebookXML(p)
	if err != nil {
		return libraryKindUnknown
	}
	defer close()
	boundary := &io.LimitedReader{R: source, N: 4 << 20}
	d := xml.NewDecoder(boundary)
	depth, pageDepth, layerDepth, itemDepth := 0, 0, 0, 0
	actualPage, pdfBackground, marked, handwriting, itemInk := false, false, false, false, false
	stroke := false
	itemHasData := false
	for ctx.Err() == nil {
		tok, err := d.Token()
		if err != nil {
			if err != io.EOF || boundary.N <= 0 || !actualPage {
				return libraryKindUnknown
			}
			switch {
			case pdfBackground && marked:
				return libraryKindPDFNotes
			case pdfBackground:
				return libraryKindPlainPDF
			case handwriting:
				return libraryKindInk
			default:
				return libraryKindOther
			}
		}
		switch e := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 && e.Name.Local != "xournal" {
				return libraryKindUnknown
			}
			switch {
			case e.Name.Local == "page" && pageDepth == 0:
				pageDepth = depth
				actualPage = true
			case e.Name.Local == "background" && pageDepth > 0 && depth == pageDepth+1:
				for _, a := range e.Attr {
					if a.Name.Local == "type" && a.Value == "pdf" {
						pdfBackground = true
					}
				}
			case e.Name.Local == "layer" && pageDepth > 0 && depth == pageDepth+1:
				layerDepth = depth
			case layerDepth > 0 && depth == layerDepth+1:
				switch e.Name.Local {
				case "stroke", "text", "image", document.StickyName, document.StudyLinkName:
					itemDepth = depth
					itemHasData = false
					stroke = e.Name.Local == "stroke"
					itemInk = stroke
					for _, a := range e.Attr {
						switch a.Name.Local {
						case "tool":
							if a.Value != "" && a.Value != string(document.ToolPen) {
								itemInk = false
							}
						case "inkShape", "fillColor":
							if a.Value != "" {
								itemInk = false
							}
						case "fill":
							if a.Value != "" && a.Value != "0" {
								itemInk = false
							}
						}
					}
				}
			}
		case xml.CharData:
			if itemDepth > 0 && len(strings.TrimSpace(string(e))) > 0 {
				itemHasData = itemHasData || !stroke || validKindStroke(string(e))
			}
		case xml.EndElement:
			switch depth {
			case itemDepth:
				if itemHasData {
					marked = true
					handwriting = handwriting || itemInk
				}
				itemDepth = 0
			case layerDepth:
				layerDepth = 0
			case pageDepth:
				pageDepth = 0
			}
			depth--
		}
		// Once both are known, further data cannot change this result.
		if pdfBackground && marked {
			return libraryKindPDFNotes
		}
	}
	return libraryKindUnknown
}

func validKindStroke(text string) bool {
	fields := strings.FieldsSeq(text)
	i := 0
	for f := range fields {
		n, err := strconv.ParseFloat(f, 32)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return false
		}
		i++
		if i == 2 {
			return true
		}
	}
	return false
}
