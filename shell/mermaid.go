package main

import (
	"context"
	"errors"
	"hash/fnv"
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
// and a source the library cannot parse, keep their code block, so an
// unreadable chart never shows as an empty frame.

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
	src := b.Code()
	img := a.mermaidDiagram(src)
	if img == nil {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	w, h := img.Size()
	// A diagram shows at its own size, across a line of its own so that it
	// keeps that size rather than stretching to the column, and narrows to
	// fit when the column is narrower.
	ui.Row(c).FillWidth().Gap(0).Children(func() {
		ui.Image(c, img).MaxWidthPercent(100).AspectRatio(w / h).AlignSelf(ui.Start).
			Role(ui.RoleImage).Label(mermaidAlt(src))
	})
}

// mermaidAlt is what a screen reader says for a diagram: its title when it
// has one, since the chart itself is a picture.
func mermaidAlt(src string) string {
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
func (a *nativeApp) mermaidDiagram(src string) *ui.SVG {
	if a.mermaid == nil {
		a.mermaid = newMermaidCache()
	}
	key := mermaidCacheKey(src)
	if img, hit := a.mermaid.get(key); hit {
		return img
	}
	img := mermaidRender(src)
	// A source with no diagram is remembered as none, so a note holding a
	// chart that does not draw does not render it on every frame.
	a.mermaid.put(key, img)
	return img
}

// mermaidRender draws src and returns it parsed, or nil when the library
// cannot read it, the drawing is too large, or MyGO cannot draw the SVG.
func mermaidRender(src string) (img *ui.SVG) {
	defer func() {
		// The library promises not to panic, and a broken chart still must
		// leave the note's code rather than the frame.
		if recover() != nil {
			img = nil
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
	return drawn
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

// mermaidTheme writes the app's palette into the document. The library leaves
// its colors to the page's stylesheet, as it does in a browser, and the
// preview parses the SVG itself, so the variables are replaced with the
// current appearance's colors.
func mermaidTheme(svg string) string {
	values := [...]struct{ name, value string }{
		{"--_bg", mermaidHex(paper)},         // behind an edge label, as the page would be
		{"--_fg", mermaidHex(inkNavy)},       // labels
		{"--_m", mermaidHex(inkSoft)},        // muted text, arrow heads
		{"--_l", mermaidHex(hairlineStrong)}, // edges
		{"--_s", mermaidHex(paperSunken)},    // node fill
		{"--_a", mermaidHex(hairline)},       // notes, actor headers, alternate surfaces
		{"--_b", mermaidHex(hairlineStrong)}, // borders
		{"--_c", mermaidHex(routeBlue)},      // accents
		{"--_r", "4"},                        // corner radius, in the diagram's units
		{"--_hw", "bold"},                    // a frame's heading weight
		{"--_fm", "monospace"},               // the monospace family
	}
	replacer := make([]string, 0, len(values)*2)
	for _, v := range values {
		replacer = append(replacer, "var("+v.name+")", v.value)
	}
	return strings.NewReplacer(replacer...).Replace(svg)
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
	entries map[uint64]*ui.SVG
}

// mermaidCacheMax bounds what a long session over many notes keeps.
const mermaidCacheMax = 64

func newMermaidCache() *mermaidCache {
	return &mermaidCache{entries: make(map[uint64]*ui.SVG)}
}

func (m *mermaidCache) get(key uint64) (*ui.SVG, bool) {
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

func (m *mermaidCache) put(key uint64, img *ui.SVG) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[key]; !ok {
		m.order = append(m.order, key)
	}
	m.entries[key] = img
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
