//go:build (android && dottablet) || tabletpreview

package ui

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	nethtml "golang.org/x/net/html"
)

const bookZipLimit = 24 << 20
const bookPartLimit = 3 << 20

type bookArchive map[string]*zip.File

func readBookArchive(r io.Reader) (bookArchive, error) {
	data, err := io.ReadAll(io.LimitReader(r, bookZipLimit+1))
	if err != nil || len(data) > bookZipLimit {
		return nil, errors.New("book exceeds 24 MiB or couldn't be read")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) > 4096 {
		return nil, errors.New("invalid or oversized book archive")
	}
	a := make(bookArchive)
	var size uint64
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if name == "" || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") ||
			strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:\x00") || f.Flags&1 != 0 {
			return nil, errors.New("archive contains an unsafe or encrypted entry")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if !f.Mode().IsRegular() || a[name] != nil || f.UncompressedSize64 > 48<<20 || size > 48<<20-f.UncompressedSize64 {
			return nil, errors.New("invalid or oversized expanded book")
		}
		size += f.UncompressedSize64
		a[name] = f
	}
	return a, nil
}

func (a bookArchive) read(name string) ([]byte, error) {
	f := a[name]
	if f == nil || f.UncompressedSize64 > bookPartLimit {
		return nil, errors.New("missing or oversized book section")
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, bookPartLimit+1))
	if len(b) > bookPartLimit {
		err = errors.New("oversized book section")
	}
	return b, err
}

func scopedBookPath(base, ref string) string {
	u, err := url.Parse(ref)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Opaque != "" || u.RawQuery != "" ||
		u.Path == "" || strings.HasPrefix(u.Path, "/") || strings.ContainsAny(u.Path, "\\:\x00") {
		return ""
	}
	p := path.Join(base, u.Path)
	if p == ".." || strings.HasPrefix(p, "../") {
		return ""
	}
	return p
}

func prepareBook(r io.Reader, ext string) ([]byte, error) {
	a, err := readBookArchive(r)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html><head><style>body{color:#292521;background:#faf6ed;max-width:46rem;margin:0 auto;padding:1.25rem;font:1.16rem/1.66 Georgia,serif;overflow-wrap:anywhere}h1,h2,h3{line-height:1.25}img{max-width:100%;height:auto}section+section{margin-top:3rem}@media(prefers-color-scheme:dark){body{color:#e9e0d0;background:#1d1b18}}</style></head><body>`)
	if ext == ".epub" {
		err = a.epub(&b)
	} else {
		err = a.docx(&b)
	}
	if err != nil {
		return nil, err
	}
	b.WriteString("</body></html>")
	return prepareStyledHTML(&b)
}

func (a bookArchive) epub(b *bytes.Buffer) error {
	if a["META-INF/encryption.xml"] != nil || a["META-INF/rights.xml"] != nil {
		return errors.New("encrypted or rights-managed EPUB entries aren't supported")
	}
	typ, err := a.read("mimetype")
	if err != nil || string(typ) != "application/epub+zip" {
		return errors.New("not an EPUB book")
	}
	// The root path is an attribute on rootfile, not nested child text.
	var container struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	data, err := a.read("META-INF/container.xml")
	if err != nil || xml.Unmarshal(data, &container) != nil || len(container.Roots) != 1 {
		return errors.New("unsupported EPUB container")
	}
	root := scopedBookPath(".", container.Roots[0].Path)
	data, err = a.read(root)
	var pkg struct {
		Items []struct {
			ID    string `xml:"id,attr"`
			Href  string `xml:"href,attr"`
			Media string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			ID string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if err != nil || xml.Unmarshal(data, &pkg) != nil || len(pkg.Spine) == 0 || len(pkg.Spine) > 200 {
		return errors.New("invalid or oversized EPUB reading order")
	}
	items := map[string]string{}
	for _, item := range pkg.Items {
		if item.Media == "application/xhtml+xml" || item.Media == "text/html" {
			if item.ID == "" || items[item.ID] != "" {
				return errors.New("invalid EPUB manifest")
			}
			items[item.ID] = scopedBookPath(path.Dir(root), item.Href)
		}
	}
	imageBudget := 3 << 20
	for _, ref := range pkg.Spine {
		location := items[ref.ID]
		data, err := a.read(location)
		if err != nil {
			return err
		}
		tree, err := nethtml.ParseWithOptions(bytes.NewReader(data), nethtml.ParseOptionEnableScripting(false))
		if err != nil {
			return err
		}
		b.WriteString("<section>")
		nodes := []*nethtml.Node{tree}
		for len(nodes) > 0 {
			n := nodes[len(nodes)-1]
			nodes = nodes[:len(nodes)-1]
			if n.Type == nethtml.ElementNode && n.Data == "body" {
				for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
					if err := a.writeChapterNode(b, ch, path.Dir(location), &imageBudget, 0); err != nil {
						return err
					}
				}
				break
			}
			for ch := n.LastChild; ch != nil; ch = ch.PrevSibling {
				nodes = append(nodes, ch)
			}
		}
		b.WriteString("</section>")
	}
	return nil
}

func (a bookArchive) docx(b *bytes.Buffer) error {
	types, err := a.read("[Content_Types].xml")
	if err != nil || !bytes.Contains(types, []byte("application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml")) ||
		a["word/vbaProject.bin"] != nil {
		return errors.New("choose a standard macro-free DOCX")
	}
	data, err := a.read("word/document.xml")
	if err != nil {
		return err
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	var para strings.Builder
	inParagraph, heading, inText := false, 0, false
	depth := 0
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch x := t.(type) {
		case xml.StartElement:
			depth++
			if depth > 128 {
				return errors.New("DOCX structure too deep")
			}
			if !wordNamespace(x.Name.Space) {
				continue
			}
			switch x.Name.Local {
			case "p":
				if inParagraph {
					return errors.New("unsupported nested DOCX paragraphs")
				}
				inParagraph, heading = true, 0
			case "pStyle":
				for _, a := range x.Attr {
					if wordNamespace(a.Name.Space) && a.Name.Local == "val" && len(a.Value) == 8 && strings.EqualFold(a.Value[:7], "heading") && a.Value[7] >= '1' && a.Value[7] <= '6' {
						heading = int(a.Value[7] - '0')
					}
				}
			case "t":
				inText = inParagraph
			case "tab":
				if inParagraph {
					para.WriteByte(' ')
				}
			case "br", "cr":
				if inParagraph {
					para.WriteString("<br>")
				}
			}
		case xml.CharData:
			if inText {
				para.WriteString(html.EscapeString(string(x)))
			}
		case xml.EndElement:
			depth--
			if !wordNamespace(x.Name.Space) {
				continue
			}
			switch x.Name.Local {
			case "t":
				inText = false
			case "p":
				tag := "p"
				if heading > 0 {
					tag = fmt.Sprintf("h%d", heading)
				}
				fmt.Fprintf(b, "<%s>%s</%s>", tag, para.String(), tag)
				inParagraph = false
				para.Reset()
				if b.Len() > maxStyledHTMLBytes {
					return errors.New("formatted book exceeds 8 MiB")
				}
			}
		}
	}
	return nil
}

func wordNamespace(s string) bool {
	return s == "http://schemas.openxmlformats.org/wordprocessingml/2006/main" || s == "http://purl.oclc.org/ooxml/wordprocessingml/main"
}

func (a bookArchive) writeChapterNode(b *bytes.Buffer, n *nethtml.Node, base string, budget *int, depth int) error {
	if depth > 110 || b.Len() > maxStyledHTMLBytes {
		return errors.New("oversized or complex EPUB chapter")
	}
	if n.Type == nethtml.TextNode {
		b.WriteString(html.EscapeString(n.Data))
		return nil
	}
	if n.Type != nethtml.ElementNode || n.Namespace != "" || styledHTMLDrop[n.Data] || n.Data == "style" {
		return nil
	}
	if n.Data == "img" {
		var src, alt string
		for _, attr := range n.Attr {
			switch attr.Key {
			case "src":
				src = attr.Val
			case "alt":
				alt = attr.Val
			}
		}
		location := scopedBookPath(base, src)
		if f := a[location]; f != nil && f.UncompressedSize64 <= uint64(*budget) {
			data, err := a.read(location)
			if err == nil {
				*budget -= len(data)
				typ := http.DetectContentType(data)
				if typ == "image/png" || typ == "image/jpeg" || typ == "image/gif" {
					cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
					if err == nil && cfg.Width > 0 && cfg.Height > 0 && cfg.Width <= 4096 && cfg.Height <= 4096 {
						fmt.Fprintf(b, `<img alt="%s" src="data:%s;base64,%s">`, html.EscapeString(alt), typ, base64.StdEncoding.EncodeToString(data))
						return nil
					}
				}
			}
		}
		b.WriteString(html.EscapeString(alt))
		return nil
	}
	allowed := styledHTMLElements[n.Data] && n.Data != "html" && n.Data != "head" && n.Data != "body"
	if allowed {
		fmt.Fprintf(b, "<%s>", n.Data)
	}
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		if err := a.writeChapterNode(b, ch, base, budget, depth+1); err != nil {
			return err
		}
	}
	if allowed && n.Data != "br" && n.Data != "hr" && n.Data != "wbr" && n.Data != "col" {
		fmt.Fprintf(b, "</%s>", n.Data)
	}
	return nil
}
