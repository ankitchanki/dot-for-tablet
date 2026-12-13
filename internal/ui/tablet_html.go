//go:build (android && dottablet) || tabletpreview

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"

	"dot/internal/settings"
)

const maxStyledHTMLBytes = 8 << 20

// Defense in depth. The Android view also rejects resource requests outside
// this isolated document, has no JS or permissions, and has no native bridge.
const styledHTMLPolicy = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-src 'none'; object-src 'none'"

func isStyledHTMLPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

var localHTMLPresenter = presentStyledHTML

func (a *App) importStyledHTML(r io.Reader, name, dir string) func() {
	body, err := prepareStyledHTML(r)
	if err != nil {
		return func() { a.notify("Couldn't import HTML: " + err.Error()) }
	}
	path, err := saveStyledHTML(body, dir, name)
	if err != nil {
		return func() { a.notify("Couldn't keep a local copy of this HTML.") }
	}
	return func() { a.openStyledHTML(path, nil) }
}

func (a *App) openStyledHTML(path string, then func()) {
	if a.pageNotesParent != nil || !a.closePageNotes() {
		return
	}
	a.switchToImport(func() {
		if err := localHTMLPresenter(path); err != nil {
			a.notify("Couldn't show formatted HTML: " + err.Error())
			return
		}
		a.cfg.AddRecent(path)
		if err := settings.Save(a.collectSettings()); err != nil {
			a.notify("HTML opened, but couldn't save to Recents.")
		}
		if then != nil {
			then()
		}
	})
}

func saveStyledHTML(body []byte, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	// File is published only after all its bytes are written and closed.
	f, err := os.CreateTemp(dir, ".html-import-")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(body)
	if err = errors.Join(err, f.Close()); err != nil {
		return "", err
	}
	stem := safeImportStem(name)
	for i := 1; i <= 999; i++ {
		suffix := ""
		if i > 1 {
			suffix = fmt.Sprintf(" %d", i)
		}
		dst := filepath.Join(dir, stem+suffix+".html")
		if err := publishSharedPDF(tmp, dst); err == nil {
			return dst, nil
		} else if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		info, err := os.Lstat(dst)
		if err == nil && info.Mode().IsRegular() && info.Size() == int64(len(body)) {
			if existing, err := os.ReadFile(dst); err == nil && bytes.Equal(existing, body) {
				return dst, nil
			}
		}
	}
	return "", errors.New("too many HTML files with this name")
}

func wordSet(s string) map[string]bool {
	m := make(map[string]bool)
	for _, word := range strings.Fields(s) {
		m[word] = true
	}
	return m
}

var styledHTMLElements = wordSet(`
	html head body title style
	main section article header footer aside nav address div p span br wbr hr
	h1 h2 h3 h4 h5 h6 figure figcaption
	details summary a b i u s em strong mark small big ins del sub sup q cite abbr bdi bdo time
	blockquote pre code kbd samp var ruby rt rp font center
	ul ol li dl dt dd
	table caption thead tbody tfoot tr th td colgroup col
	img noscript
	svg g defs symbol use text tspan title desc path rect circle ellipse line polyline polygon
	lineargradient radialgradient stop clippath mask pattern marker image filter feblend
	fecolormatrix fecomponenttransfer fecomposite fedropshadow feflood fefunca fefuncb fefuncg
	fefuncr fegaussianblur femerge femergenode feoffset
`)

var styledHTMLDrop = wordSet(`
	base link meta script iframe frame frameset object embed param
	audio video source track portal template applet foreignobject math
	canvas form input button textarea select option datalist
`)

var styledHTMLAttributes = wordSet(`
	id class style title role lang dir hidden open alt
	width height align valign bgcolor color border cellpadding cellspacing
	rowspan colspan scope span headers size face start reversed type value datetime
	viewbox preserveaspectratio x y x1 x2 y1 y2 cx cy r rx ry dx dy rotate d points transform
	fill fill-opacity fill-rule stroke stroke-width stroke-linejoin stroke-linecap
	stroke-miterlimit stroke-dasharray stroke-dashoffset stroke-opacity opacity paint-order
	clip-path clip-rule clippathunits mask maskunits maskcontentunits vector-effect
	font-size font-weight font-family text-anchor dominant-baseline
	gradienttransform gradientunits spreadmethod fx fy fr offset stop-color stop-opacity
	patternunits patterncontentunits patterntransform marker-start marker-mid marker-end
	markerunits markerwidth markerheight refx refy orient filter filterunits primitiveunits
	in in2 out result flood-color flood-opacity stddeviation mode operator k1 k2 k3 k4
	values slope intercept amplitude exponent tablevalues
`)

func fragmentRef(s string) bool {
	if len(s) < 2 || s[0] != '#' {
		return false
	}
	return strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) < 0
}

func rasterData(s string) bool {
	l, _, found := strings.Cut(s, ",")
	if !found {
		return false
	}
	switch strings.ToLower(l) {
	case "data:image/png;base64", "data:image/jpeg;base64", "data:image/gif;base64", "data:image/webp;base64", "data:image/avif;base64":
		return true
	}
	return false
}

func prepareStyledHTML(r io.Reader) ([]byte, error) {
	src, err := io.ReadAll(io.LimitReader(r, maxStyledHTMLBytes+1))
	if err != nil {
		return nil, err
	}
	if len(src) > maxStyledHTMLBytes {
		return nil, errors.New("HTML exceeds 8 MiB")
	}
	src = bytes.TrimPrefix(src, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(src) || bytes.IndexFunc(src, func(r rune) bool {
		return r < 32 && r != '\n' && r != '\r' && r != '\t' && r != '\f'
	}) >= 0 || bytes.HasPrefix(src, []byte("%PDF-")) {
		return nil, errors.New("choose a UTF-8 HTML file")
	}
	// The renderer has JS disabled. Parsing in the same mode means supplied
	// <noscript> fallback charts are promoted to the safe display tree.
	tree, err := html.ParseWithOptions(bytes.NewReader(src), html.ParseOptionEnableScripting(false))
	if err != nil {
		return nil, errors.New("invalid HTML document")
	}
	var head *html.Node
	count, meaningful := 0, false
	var clean func(*html.Node, int, bool) error
	clean = func(n *html.Node, depth int, body bool) error {
		count++
		if count > 70000 || depth > 128 {
			return errors.New("HTML is too complex to show safely")
		}
		if n.Type == html.TextNode && body && strings.TrimSpace(n.Data) != "" {
			meaningful = true
		}
		name := strings.ToLower(n.Data)
		if n.Type == html.ElementNode {
			switch name {
			case "head":
				head = n
			case "body":
				body = true
			case "style", "title", "desc":
				body = false
			}
			attrs := n.Attr[:0]
			for _, att := range n.Attr {
				k, v := strings.ToLower(att.Key), strings.TrimSpace(att.Val)
				switch {
				case k == "href" && (att.Namespace == "" || att.Namespace == "xlink"):
					if (name == "a" || n.Namespace == "svg" && name == "use") && fragmentRef(v) ||
						n.Namespace == "svg" && name == "image" && rasterData(v) {
						att.Val = v
						attrs = append(attrs, att)
						if name == "image" && body {
							meaningful = true
						}
					}
				case att.Namespace != "":
					// No xml:base or any foreign namespace attributes.
				case k == "src":
					if name == "img" && rasterData(v) {
						att.Val = v
						attrs = append(attrs, att)
						if body {
							meaningful = true
						}
					}
				case styledHTMLAttributes[k], strings.HasPrefix(k, "aria-"), strings.HasPrefix(k, "data-"):
					attrs = append(attrs, att)
				}
			}
			n.Attr = attrs
			if body && n.Namespace == "svg" {
				switch name {
				case "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "use":
					meaningful = true
				}
			}
		}
		for ch := n.FirstChild; ch != nil; {
			next := ch.NextSibling
			if ch.Type == html.CommentNode || ch.Type == html.ElementNode &&
				(styledHTMLDrop[strings.ToLower(ch.Data)] || ch.Namespace != "" && ch.Namespace != "svg") {
				n.RemoveChild(ch)
			} else if ch.Type == html.ElementNode && !styledHTMLElements[strings.ToLower(ch.Data)] {
				// Preserve visible contents of unknown layout wrappers, but
				// strip the element itself and all its attribute semantics.
				if err := clean(ch, depth+1, body); err != nil {
					return err
				}
				for ch.FirstChild != nil {
					item := ch.FirstChild
					ch.RemoveChild(item)
					n.InsertBefore(item, ch)
				}
				n.RemoveChild(ch)
			} else if err := clean(ch, depth+1, body); err != nil {
				return err
			}
			ch = next
		}
		return nil
	}
	if err := clean(tree, 0, false); err != nil {
		return nil, err
	}
	if head == nil || !meaningful {
		return nil, errors.New("no readable HTML or static chart found")
	}
	insert := func(name string, attrs ...html.Attribute) {
		head.InsertBefore(&html.Node{Type: html.ElementNode, Data: name, Attr: attrs}, head.FirstChild)
	}
	attr := func(k, v string) html.Attribute { return html.Attribute{Key: k, Val: v} }
	insert("meta", attr("name", "viewport"), attr("content", "width=device-width, initial-scale=1"))
	insert("meta", attr("http-equiv", "Content-Security-Policy"), attr("content", styledHTMLPolicy))
	insert("meta", attr("charset", "utf-8"))

	if tree.FirstChild == nil || tree.FirstChild.Type != html.DoctypeNode {
		tree.InsertBefore(&html.Node{Type: html.DoctypeNode, Data: "html"}, tree.FirstChild)
	}
	var out bytes.Buffer
	if err := html.Render(&out, tree); err != nil {
		return nil, err
	}
	if out.Len() > maxStyledHTMLBytes {
		return nil, errors.New("formatted HTML exceeds 8 MiB")
	}
	return out.Bytes(), nil
}
