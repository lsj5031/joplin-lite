package main

import (
	"context"
	"errors"
	"hash/fnv"
	"html"
	"strings"
	"sync"
	"time"

	pele "github.com/Broderick-Westrope/pele-go"
	_ "github.com/Broderick-Westrope/pele-go/all" // every diagram type Mermaid has
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// A ```mermaid fence draws its diagram in the preview. Joplin renders these
// with Mermaid's JavaScript in a web renderer; this app has no browser, so
// pele-go — a pure-Go port of Pele, the renderer Obsidian ships, which follows
// Mermaid 1.10.0 — parses the diagram and writes it as the SVG that MyGO draws
// like any other vector image. The diagram therefore stays sharp at any width,
// follows the light and dark palettes, and costs no second process and no
// JavaScript runtime.
//
// Every diagram type the library knows is drawn. A block still being written,
// a source the library cannot parse, and a drawing MyGO would show incomplete
// keep their code block, so a chart never shows as a frame missing part of
// what it says.

// mermaidFence is the fence language a diagram is written in.
const mermaidFence = "mermaid"

// mermaidRenderTimeout bounds one render. A clean chart takes milliseconds;
// this only stops a pathological source from holding the frame.
const mermaidRenderTimeout = 2 * time.Second

// mermaidMaxSVG bounds the drawing kept for one chart, in bytes. A diagram
// past it keeps its code, as a chart over the old box cap did.
const mermaidMaxSVG = 1_000_000

// mermaidView builds a fenced diagram in place of its code. A block still
// being written keeps its code until the closing fence comes, so the preview
// does not redraw a half-typed chart on every keystroke, and a chart the
// library cannot read keeps it too rather than showing nothing.
func (a *nativeApp) mermaidView(c *ui.Context, b *markdown.CodeBlockView) {
	if b.Open {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	drawing := a.mermaidDiagram(b.Code())
	if drawing == nil {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	w, h := drawing.img.Size()
	// A diagram shows at its own size, across a line of its own so that it
	// keeps that size rather than stretching to the column, and narrows to
	// fit when the column is narrower.
	ui.Row(c).FillWidth().Gap(0).Children(func() {
		ui.Image(c, drawing.img).MaxWidthPercent(100).AspectRatio(w / h).AlignSelf(ui.Start).
			Role(ui.RoleImage).Label(drawing.alt)
	})
}

// mermaidDrawing is a diagram MyGO can draw whole, with the label that names
// it for a screen reader.
type mermaidDrawing struct {
	img *ui.SVG
	alt string
}

// mermaidAlt names a drawing by the accessible title the library wrote into
// it, so a chart's own words reach the reader rather than a generic label.
// Without one the source's title line, then "Diagram", name it.
func mermaidAlt(src, svg string) string {
	if title := mermaidTitle(svg); title != "" {
		return title
	}
	return mermaidSourceAlt(src)
}

// mermaidTitle is the text of the SVG's <title> element, which the library
// writes from the chart's accTitle.
func mermaidTitle(svg string) string {
	start := strings.Index(svg, "<title")
	if start < 0 {
		return ""
	}
	start += len("<title")
	gt := strings.IndexByte(svg[start:], '>')
	if gt < 0 {
		return ""
	}
	start += gt + 1
	end := strings.Index(svg[start:], "</title>")
	if end < 0 {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(svg[start : start+end]))
}

// mermaidSourceAlt is what names a diagram whose drawing carries no
// accessible title: its title line when it has one, since the chart itself is
// a picture, and "Diagram" when it has none.
func mermaidSourceAlt(src string) string {
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(line)
		if title, ok := strings.CutPrefix(line, "title:"); ok && strings.TrimSpace(title) != "" {
			return "Diagram: " + strings.TrimSpace(title)
		}
		if title, ok := strings.CutPrefix(line, "title "); ok && strings.TrimSpace(title) != "" {
			return "Diagram: " + strings.TrimSpace(title)
		}
	}
	return "Diagram"
}

// mermaidDiagram returns the drawn diagram of src, parsed once per source and
// appearance: the preview asks on every frame the note shows, and a parsed
// diagram draws again without rendering.
func (a *nativeApp) mermaidDiagram(src string) *mermaidDrawing {
	if a.mermaid == nil {
		a.mermaid = newMermaidCache()
	}
	key := mermaidCacheKey(src)
	if drawing, hit := a.mermaid.get(key); hit {
		return drawing
	}
	drawing := mermaidRender(src)
	// A source with no diagram is remembered as none, so a note holding a
	// chart that does not draw does not render it on every frame.
	a.mermaid.put(key, drawing)
	return drawing
}

// mermaidRender draws src and returns it parsed, or nil when the library
// cannot read it, the drawing is too large, or MyGO cannot draw all of it.
func mermaidRender(src string) (drawing *mermaidDrawing) {
	defer func() {
		// The library promises not to panic, and a broken chart still must
		// leave the note's code rather than the frame.
		if recover() != nil {
			drawing = nil
		}
	}()
	svg, err := mermaidSVG(src)
	if err != nil {
		return nil
	}
	drawn, err := ui.ParseSVG([]byte(svg))
	if err != nil {
		return nil
	}
	// MyGO leaves out embedded images, patterns and filters, so a drawing
	// that uses one would show without that part while the preview hid the
	// source that says what is missing. The picture is only worth showing
	// when it is the whole diagram, so anything left out keeps the code.
	if missing := drawn.Unsupported(); len(missing) > 0 {
		return nil
	}
	return &mermaidDrawing{img: drawn, alt: mermaidAlt(src, svg)}
}

// mermaidSVG is the drawing of src in the current palette, as SVG.
func mermaidSVG(src string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mermaidRenderTimeout)
	defer cancel()
	res, err := pele.Render(ctx, src, pele.Options{OutputLimit: pele.Ptr(float64(mermaidMaxSVG))})
	if err != nil {
		return "", err
	}
	if res.SVG == "" {
		return "", errors.New("mermaid: the library drew nothing")
	}
	return mermaidTheme(res.SVG), nil
}

// mermaidTheme sets the app's palette on the drawing's root element. The
// library leaves its colors to the page's stylesheet, as it does in a browser:
// it writes var(--_fg) and the like, each falling back to a --pele-* variable
// the host may set. Declaring those on the root lets them inherit into the
// drawing, and leaves every text node alone, so a label an author wrote as
// "var(--_fg)" still reads that way rather than turning into a color.
func mermaidTheme(svg string) string {
	values := [...]struct{ name, value string }{
		{"bg", mermaidHex(paper)},              // behind an edge label, as the page would be
		{"fg", mermaidHex(inkNavy)},            // labels
		{"muted", mermaidHex(inkSoft)},         // muted text, arrow heads
		{"line", mermaidHex(hairlineStrong)},   // edges
		{"surface", mermaidHex(paperSunken)},   // node fill
		{"surface-alt", mermaidHex(hairline)},  // notes, actor headers, alternate surfaces
		{"border", mermaidHex(hairlineStrong)}, // borders
		{"accent", mermaidHex(routeBlue)},      // accents
	}
	var decls strings.Builder
	for _, v := range values {
		decls.WriteString("--pele-" + v.name + ":" + v.value + ";")
	}
	return mermaidRootStyle(svg, decls.String())
}

// mermaidRootStyle adds declarations to the root element's style attribute, or
// gives it one when it has none, and returns the document otherwise as it is.
func mermaidRootStyle(svg, decls string) string {
	tag := strings.Index(svg, "<svg")
	if tag < 0 {
		return svg
	}
	gt := strings.IndexByte(svg[tag:], '>')
	if gt < 0 {
		return svg
	}
	head, rest := svg[:tag+gt], svg[tag+gt:]
	if at := strings.Index(head, ` style="`); at >= 0 {
		at += len(` style="`)
		return head[:at] + decls + head[at:] + rest
	}
	// A root with no style attribute: add one, before a closing slash.
	body := strings.TrimRight(head, "/")
	return body + ` style="` + decls + `"` + head[len(body):] + rest
}

// mermaidHex writes a palette color as the SVG names it.
func mermaidHex(c ui.Color) string {
	return "#" + hexByte(c.R) + hexByte(c.G) + hexByte(c.B)
}

func hexByte(v uint8) string {
	const digits = "0123456789abcdef"
	return digits[v>>4:v>>4+1] + digits[v&0x0f:v&0x0f+1]
}

// mermaidCache keeps the diagrams the preview rendered, keyed by their source
// and the appearance they were drawn in, so an edit and an appearance switch
// back show what the note already showed.
type mermaidCache struct {
	mu      sync.Mutex
	order   []uint64 // least recently used first
	entries map[uint64]*mermaidDrawing
}

// mermaidCacheMax bounds what a long session over many notes keeps.
const mermaidCacheMax = 64

func newMermaidCache() *mermaidCache {
	return &mermaidCache{entries: make(map[uint64]*mermaidDrawing)}
}

func (m *mermaidCache) get(key uint64) (*mermaidDrawing, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	img, ok := m.entries[key]
	if !ok {
		return nil, false
	}
	for i, k := range m.order {
		if k == key {
			copy(m.order[i:], m.order[i+1:])
			m.order[len(m.order)-1] = key
			break
		}
	}
	return img, true
}

func (m *mermaidCache) put(key uint64, drawing *mermaidDrawing) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[key]; !ok {
		m.order = append(m.order, key)
	}
	m.entries[key] = drawing
	for len(m.order) > mermaidCacheMax {
		delete(m.entries, m.order[0])
		m.order = append(m.order[:0], m.order[1:]...)
	}
}

// mermaidCacheKey names a diagram by its source and its appearance, which is
// where its colors come from.
func mermaidCacheKey(src string) uint64 {
	h := fnv.New64a()
	if darkPalette {
		h.Write([]byte{'d'})
	}
	h.Write([]byte(src))
	return h.Sum64()
}
