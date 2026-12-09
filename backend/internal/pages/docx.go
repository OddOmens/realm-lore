// Package pages brings chapters written in Apple Pages into Realm Lore.
// Pages exports a Word (.docx) copy; this package reads its text, paragraph
// styles and comments, splits it into chapters and writes them into a world.
package pages

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Para is one paragraph of the document.
type Para struct {
	Text  string
	Style string // the paragraph style's name, e.g. "Heading 1" or "Title"
}

// Comment is a Pages comment and the paragraph it's attached to.
type Comment struct {
	Text string
	Para int // index into Doc.Paras, -1 if unknown
}

type Doc struct {
	Paras    []Para
	Comments []Comment
}

const maxXMLPart = 64 << 20 // a novel's document.xml is a few MB; refuse zip bombs

var ErrNotDocx = errors.New("that file isn't a Word document Realm Lore can read; in Pages use Share → Send a Copy → Word")

// ParseDocx reads a .docx file.
func ParseDocx(data []byte) (*Doc, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNotDocx
	}
	part := func(name string) ([]byte, error) {
		for _, f := range zr.File {
			if f.Name == name {
				if f.UncompressedSize64 > maxXMLPart {
					return nil, fmt.Errorf("%s is too large", name)
				}
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, maxXMLPart+1))
			}
		}
		return nil, nil
	}

	docXML, err := part("word/document.xml")
	if err != nil {
		return nil, err
	}
	if docXML == nil {
		return nil, ErrNotDocx
	}
	stylesXML, _ := part("word/styles.xml")
	commentsXML, _ := part("word/comments.xml")

	styleNames := parseStyles(stylesXML)
	doc, anchors, err := parseBody(docXML, styleNames)
	if err != nil {
		return nil, err
	}
	for _, c := range parseComments(commentsXML) {
		p, ok := anchors[c.id]
		if !ok {
			p = -1
		}
		doc.Comments = append(doc.Comments, Comment{Text: c.text, Para: p})
	}
	return doc, nil
}

// ParseText reads a plain-text export: one paragraph per line.
func ParseText(data []byte) *Doc {
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")
	doc := &Doc{}
	for _, line := range strings.Split(text, "\n") {
		doc.Paras = append(doc.Paras, Para{Text: strings.TrimRight(line, " \t")})
	}
	return doc
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// parseStyles maps style ids to their display names.
func parseStyles(data []byte) map[string]string {
	names := map[string]string{}
	if data == nil {
		return names
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var cur string
	for {
		tok, err := dec.Token()
		if err != nil {
			return names
		}
		if se, ok := tok.(xml.StartElement); ok {
			switch se.Name.Local {
			case "style":
				cur = attr(se, "styleId")
			case "name":
				if cur != "" {
					names[cur] = attr(se, "val")
				}
			}
		}
	}
}

// parseBody collects paragraphs and which paragraph each comment starts in.
func parseBody(data []byte, styleNames map[string]string) (*Doc, map[string]int, error) {
	doc := &Doc{}
	anchors := map[string]int{}
	dec := xml.NewDecoder(bytes.NewReader(data))

	var (
		inPara, inText, deleted bool
		depth                   int // nesting of <w:p> (text boxes hold paragraphs inside paragraphs)
		buf                     strings.Builder
		style                   string
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, ErrNotDocx
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				depth++
				if depth == 1 {
					inPara = true
					buf.Reset()
					style = ""
				}
			case "pStyle":
				if depth == 1 {
					id := attr(t, "val")
					if n, ok := styleNames[id]; ok {
						style = n
					} else {
						style = id
					}
				}
			case "t":
				inText = true
			case "del":
				deleted = true // tracked deletions aren't part of the text
			case "tab":
				if inPara {
					buf.WriteByte('\t')
				}
			case "br", "cr":
				if inPara && attr(t, "type") != "page" && attr(t, "type") != "column" {
					buf.WriteByte('\n')
				}
			case "commentRangeStart", "commentReference":
				id := attr(t, "id")
				if _, seen := anchors[id]; !seen {
					anchors[id] = len(doc.Paras)
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "p":
				if depth == 1 {
					doc.Paras = append(doc.Paras, Para{Text: buf.String(), Style: style})
					inPara = false
				}
				if depth > 0 {
					depth--
				}
			case "t":
				inText = false
			case "del":
				deleted = false
			}
		case xml.CharData:
			if inPara && inText && !deleted {
				buf.Write(t)
			}
		}
	}
	return doc, anchors, nil
}

type rawComment struct{ id, text string }

func parseComments(data []byte) []rawComment {
	if data == nil {
		return nil
	}
	var out []rawComment
	dec := xml.NewDecoder(bytes.NewReader(data))
	var cur *rawComment
	var inText bool
	var paras []string
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "comment":
				cur = &rawComment{id: attr(t, "id")}
				paras = nil
			case "p":
				buf.Reset()
			case "t":
				inText = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				if cur != nil {
					paras = append(paras, buf.String())
				}
			case "comment":
				if cur != nil {
					cur.text = strings.TrimSpace(strings.Join(paras, "\n"))
					out = append(out, *cur)
					cur = nil
				}
			}
		case xml.CharData:
			if cur != nil && inText {
				buf.Write(t)
			}
		}
	}
}
