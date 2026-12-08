package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The three charts a note actually carries: a flowchart running down with a
// decision and labelled edges, one running across, and a sequence diagram with
// a note and a loop frame.
const (
	mermaidFlowFixture = `flowchart TD
  A[Start] --> B{Ready?}
  B -->|yes| C[Ship it]
  B -->|no| D[Wait]
  D --> C
`

	mermaidLRFixture = `flowchart LR
  note[Note] --> sync[Sync engine]
  sync -->|writes| store[(Storage)]
  store -- reads --> note
`

	mermaidSequenceFixture = `sequenceDiagram
  participant U as User
  participant S as Server
  Note over U,S: handshake
  loop every 5s
    U->>S: ping
    S-->>U: pong
  end
`
)

// drawDiagram renders img and returns the distinct colors it painted, which is
// how a test tells a drawing from a blank frame.
func drawDiagram(t *testing.T, img *ui.SVG) int {
	t.Helper()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(designTheme())
		ui.Column(c).Padding(8).Children(func() { ui.Image(c, img) })
	}, 720, 720)
	tt.Frame()
	shot := tt.Image()
	seen := map[uint32]bool{}
	for i := 0; i+3 < len(shot.Pix); i += 4 {
		seen[uint32(shot.Pix[i])<<24|uint32(shot.Pix[i+1])<<16|uint32(shot.Pix[i+2])<<8|uint32(shot.Pix[i+3])] = true
	}
	return len(seen)
}

func TestMermaidRendersTheChartsANoteCarries(t *testing.T) {
	registerFonts()
	for _, tc := range []struct {
		name   string
		src    string
		labels []string
	}{
		{"td", mermaidFlowFixture, []string{"Start", "Ready?", "Ship it", "Wait", "yes", "no"}},
		{"lr", mermaidLRFixture, []string{"Note", "Sync engine", "Storage", "writes", "reads"}},
		{"seq", mermaidSequenceFixture, []string{"User", "Server", "handshake", "[every 5s]", "ping", "pong"}},
	} {
		svg, err := mermaidSVG(tc.src)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		for _, label := range tc.labels {
			if !strings.Contains(svg, ">"+label+"<") {
				t.Errorf("%s: the drawing is missing its label %q", tc.name, label)
			}
		}
		// What MyGO draws is paths, shapes and text: a drawing that needs a
		// marker, a filter or a web renderer would come out empty.
		for _, unsupported := range []string{"<foreignObject", "<marker", "<filter", "<image"} {
			if strings.Contains(svg, unsupported) {
				t.Errorf("%s: the SVG uses %s", tc.name, unsupported)
			}
		}
		img := mermaidRender(tc.src)
		if img == nil {
			t.Fatalf("%s: MyGO could not draw it", tc.name)
		}
		if w, h := img.Size(); w <= 0 || h <= 0 {
			t.Fatalf("%s: MyGO reads %gx%g", tc.name, w, h)
		}
		if colors := drawDiagram(t, img); colors < 4 {
			t.Fatalf("%s: the drawing is blank (%d colors)", tc.name, colors)
		}
	}
}

func TestMermaidDrawsTheTypesTheLibraryAdds(t *testing.T) {
	registerFonts()
	// The old reader drew flowcharts and sequence diagrams only. The bundled
	// renderer knows every Mermaid type, and the preview follows it.
	for _, src := range []string{
		"pie\n  \"One\" : 1\n  \"Two\" : 2\n",
		"classDiagram\n  A <|-- B\n",
		"stateDiagram-v2\n  [*] --> Idle\n  Idle --> Busy\n",
		"gantt\n  title A plan\n  dateFormat YYYY-MM-DD\n  section One\n  Task :a1, 2024-01-01, 3d\n",
	} {
		if img := mermaidRender(src); img == nil {
			t.Fatalf("%q should draw", src)
		}
	}
}

func TestMermaidKeepsWhatItCannotDraw(t *testing.T) {
	for _, src := range []string{
		"",
		"not a diagram at all",
		"flowchart TD\n  A[unclosed\n",
		"sequenceDiagram\n  participant\n",
	} {
		if img := mermaidRender(src); img != nil {
			t.Fatalf("%q should keep its code block", src)
		}
	}
}

func TestMermaidPaletteIsWrittenIntoTheDrawing(t *testing.T) {
	applyPalette(false)
	light, err := mermaidSVG(mermaidLRFixture)
	if err != nil {
		t.Fatalf("light: %v", err)
	}
	applyPalette(true)
	dark, err := mermaidSVG(mermaidLRFixture)
	if err != nil {
		t.Fatalf("dark: %v", err)
	}
	applyPalette(false)
	if light == dark {
		t.Fatal("the drawing did not follow the appearance")
	}
	// No color is left for a page stylesheet to resolve.
	if strings.Contains(light, "var(--_") || strings.Contains(dark, "var(--_") {
		t.Fatal("a palette variable reached the drawing")
	}
	if !strings.Contains(light, mermaidHex(inkNavy)) {
		t.Fatalf("the light drawing is missing the app's ink: %s", light[:120])
	}
	// A light and a dark chart must not share a cache entry.
	lightKey := mermaidCacheKey(mermaidLRFixture)
	darkPalette = !darkPalette
	darkKey := mermaidCacheKey(mermaidLRFixture)
	darkPalette = !darkPalette
	if lightKey == darkKey {
		t.Fatal("the cache key ignores the appearance")
	}
}

func TestMermaidDiagramIsParsedOnce(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.prepareMarkdownOptions()
	if app.md.Code[mermaidFence] == nil {
		t.Fatal("the preview does not draw Mermaid fences")
	}
	cache := newMermaidCache()
	key := mermaidCacheKey("flowchart TD\n A-->B\n")
	if _, hit := cache.get(key); hit {
		t.Fatal("a diagram was in the cache before it was shown")
	}
	// A chart that draws nothing is remembered as nothing, so a note
	// holding one does not render it on every frame.
	cache.put(key, nil)
	if img, hit := cache.get(key); !hit || img != nil {
		t.Fatal("a chart that draws nothing is not remembered as nothing")
	}
}

func TestMermaidPreviewDrawsTheChartNotItsCode(t *testing.T) {
	registerFonts()
	app, _ := openNativeTestApp(t)
	note := addTestNote(t, app.svc, "", "Diagram", "Before\n\n```mermaid\n"+mermaidFlowFixture+"```\n\nAfter\n")
	app.showNote(note.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	texts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(texts, "Before") || !strings.Contains(texts, "After") {
		t.Fatalf("the note's text is missing: %q", texts)
	}
	if strings.Contains(texts, "flowchart TD") {
		t.Fatal("the fence still shows as code")
	}
	if app.mermaid == nil {
		t.Fatal("the diagram was not drawn")
	}

	// The capitalized fence some notes write draws the same chart.
	capitalized := addTestNote(t, app.svc, "", "Capitalized", "```Mermaid\nflowchart TD\n A-->B\n```\n")
	app.showNote(capitalized.ID)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), "flowchart TD") {
		t.Fatal("a capitalized fence still shows as code")
	}

	// A block still being typed keeps its code until the closing fence.
	typing := addTestNote(t, app.svc, "", "Typing", "```mermaid\nflowchart TD\n A-->B\n")
	app.showNote(typing.ID)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "flowchart TD") {
		t.Fatal("a block still being written lost its code")
	}

	// A chart that does not parse keeps its code, so nothing is lost.
	broken := addTestNote(t, app.svc, "", "Broken", "```mermaid\nflowchart TD\n A[unclosed\n```\n")
	app.showNote(broken.ID)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), "A[unclosed") {
		t.Fatal("a chart that cannot be drawn lost its code")
	}
}
