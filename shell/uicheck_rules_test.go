//go:build uicheck

package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// TestUIRulesFireOnABrokenTree proves the rules can fail: a synthetic tree
// with one known break per group must produce a finding with the rule's own
// id and severity. Without this, a rule that silently finds nothing would
// look like a clean screen.
func TestUIRulesFireOnABrokenTree(t *testing.T) {
	tree := uiTree{
		View: "synthetic", Size: "1280x800", Theme: "light",
		Width: 1280, Height: 800,
		Nodes: []uiNode{
			// A card surface with asymmetric padding off the 4px grid.
			{ID: 1, Key: "card", Role: "group", Background: "#F9FAFA",
				X: 10, Y: 10, W: 400, H: 200, Pad: [4]float32{0, 8, 9, 8}},
			// Two texts on that surface sharing a box: text over text.
			{ID: 2, Parent: 1, Role: "text", Text: "one", X: 20, Y: 20, W: 200, H: 20,
				Colour: "#344238", FontSize: 13, LineHeight: 16, Siblings: 2},
			{ID: 3, Parent: 1, Role: "text", Text: "two", X: 30, Y: 24, W: 200, H: 20,
				Colour: "#344238", FontSize: 13, LineHeight: 16, Siblings: 2},
			// A button under the 20x20 minimum, with no pointer cursor.
			{ID: 4, Parent: 1, Key: "tiny", Role: "button", Clickable: true,
				X: 20, Y: 100, W: 12, H: 12, Cursor: "default", Siblings: 1},
			// A faint styled run, a faint placeholder, and a radius, border and
			// sideways overflow off the shared scale.
			{ID: 5, Parent: 1, Key: "faint-span", Role: "text", Text: "span", X: 20, Y: 120, W: 200, H: 20,
				Colour: "#344238", FontSize: 13, LineHeight: 16, Siblings: 1,
				Spans: []uiSpan{{Text: "faint", Colour: "#BBBBBB", FontSize: 13}}},
			{ID: 6, Parent: 1, Key: "placeholder", Role: "textbox", Placeholder: true,
				InkText: "Placeholder", Colour: "#BBBBBB", X: 20, Y: 140, W: 200, H: 20, Siblings: 1},
			{ID: 7, Parent: 1, Key: "off-scale", Role: "auto", Background: "#EEEEEE",
				X: 20, Y: 160, W: 80, H: 20, Radius: 5.1, Border: [4]float32{2, 0, 0, 0}, Siblings: 1},
			{ID: 8, Parent: 1, Key: "sideways", Role: "auto", X: 20, Y: 180, W: 80, H: 20,
				Scroll: true, OverflowX: true, Siblings: 1},
			// A dialog whose card and field sit off its content column.
			{ID: 9, Parent: 1, Key: "dialog", Role: "dialog", Background: "#FFFFFF",
				X: 1, Y: 1, W: 500, H: 300, Pad: [4]float32{24, 24, 24, 24}, Border: [4]float32{1, 1, 1, 1},
				Radius: 9, Siblings: 1},
			{ID: 10, Parent: 9, Key: "dialog-card", Role: "auto", Background: "#EEEEEE",
				X: 26, Y: 30, W: 440, H: 100, Pad: [4]float32{8, 8, 8, 8}, Border: [4]float32{1, 1, 1, 1},
				Radius: 6, Siblings: 1},
			{ID: 11, Parent: 10, Key: "card-field", Role: "textbox", Background: "#FFFFFF",
				X: 35, Y: 40, W: 400, H: 30, Radius: 6, Siblings: 1},
		},
	}
	tokens := uiTokens{Sizes: []float32{12, 13, 17, 24, 36}, Motion: []float64{110, 160}}
	res := runUIRules([]uiTree{tree}, tokens, nil)
	want := map[string]bool{
		"grid/4px":               false,
		"space/pad-scale":        false,
		"space/padding-symmetry": false,
		"space/inset-symmetry":   false,
		"layout/overlap":         false,
		"target/macos-min":       false,
		"target/cursor":          false,
		"contrast/span":          false,
		"contrast/placeholder":   false,
		"radius/scale":           false,
		"border/width":           false,
		"layout/overflow-cue":    false,
		"align/dialog-card":      false,
		"align/card-field":       false,
	}
	for _, f := range res.Findings {
		if _, ok := want[f.Rule]; ok {
			want[f.Rule] = true
			if f.Severity == "" {
				t.Errorf("%s: finding has no severity", f.Rule)
			}
			if got, wantSev := f.Severity, uiSeverityOf(f.Rule); got != wantSev {
				t.Errorf("%s: severity %q, want %q", f.Rule, got, wantSev)
			}
		}
	}
	for rule, fired := range want {
		if !fired {
			t.Errorf("%s did not fire on the broken tree", rule)
		}
	}
}

// TestUIInsetSymmetryRule proves the top-vs-side rule passes a symmetric
// surface and fails a top drift or a leading text off the side inset. It also
// proves the deliberate list-row, dense-control and Markdown exceptions stay
// allowlisted, and that every exception carries a reason.
func TestUIInsetSymmetryRule(t *testing.T) {
	good := uiTree{
		View: "synthetic-inset", Size: "1280x800", Theme: "light", Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Key: "surface", Role: "group", X: 0, Y: 0, W: 400, H: 200, Pad: [4]float32{24, 24, 24, 24}},
			{ID: 2, Parent: 1, Role: "text", Text: "Title", X: 24, Y: 24, W: 100, H: 20},
			{ID: 3, Key: "note-list", Role: "list", X: 0, Y: 300, W: 300, H: 100, Pad: [4]float32{4, 12, 4, 12}},
			{ID: 4, Parent: 3, Key: "note-a", X: 12, Y: 304, W: 276, H: 36, Pad: [4]float32{0, 12, 0, 12}, Radius: 6},
			{ID: 5, Parent: 4, Role: "text", Text: "Note A", X: 24, Y: 314, W: 100, H: 15},
			{ID: 6, Key: "dense", Role: "button", X: 0, Y: 500, W: 100, H: 33, Pad: [4]float32{8, 16, 8, 16}, Radius: 6},
			{ID: 7, Parent: 6, Role: "text", Text: "Dense", X: 16, Y: 509, W: 60, H: 15},
			{ID: 8, Key: "preview-box", Role: "group", X: 0, Y: 600, W: 400, H: 100},
			{ID: 9, Parent: 8, Key: "preview-code-header", X: 0, Y: 600, W: 400, H: 40, Pad: [4]float32{4, 16, 4, 16}},
			{ID: 10, Parent: 9, Role: "text", Text: "Code", X: 16, Y: 610, W: 60, H: 15},
		},
	}
	run := func(tree uiTree) []uiFinding {
		var res uiRuleResult
		ruleInsetSymmetry(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	if got := run(good); len(got) != 0 {
		t.Fatalf("space/inset-symmetry should pass the symmetric tree, got %+v", got)
	}
	badTop := good
	badTop.Nodes = append([]uiNode(nil), good.Nodes...)
	badTop.Nodes[0].Pad[0] = 8
	if got := run(badTop); len(got) == 0 {
		t.Errorf("space/inset-symmetry did not fail on a top inset 16 DIP below the side inset")
	}
	badText := good
	badText.Nodes = append([]uiNode(nil), good.Nodes...)
	badText.Nodes[1].X = 32
	if got := run(badText); len(got) == 0 {
		t.Errorf("space/inset-symmetry did not fail on leading text 8 DIP off the side inset")
	}
	for _, e := range uiInsetExempts {
		if strings.TrimSpace(e.reason) == "" {
			t.Errorf("exception %q has no reason", e.name)
		}
	}
}

// TestUIPagedRules proves the paged note list has no button or loading row in
// a tree, and that the live append probe fails each of its four conditions.
func TestUIPagedRules(t *testing.T) {
	good := uiTree{
		View: "note-list-paged", Size: "1280x800", Theme: "light", Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Key: "note-list", Role: "list", X: 0, Y: 0, W: 300, H: 600},
			{ID: 2, Parent: 1, Key: "note-a", X: 0, Y: 0, W: 300, H: 36},
			{ID: 3, Parent: 2, Role: "text", Text: "Paged note 001", X: 12, Y: 10, W: 200, H: 15},
		},
	}
	var res uiRuleResult
	rulePagedNoButton(&res, []uiTree{good})
	if len(res.Findings) != 0 {
		t.Fatalf("scroll/paged-no-button should pass a plain paged list, got %+v", res.Findings)
	}
	bad := good
	bad.Nodes = append([]uiNode(nil), good.Nodes...)
	bad.Nodes = append(bad.Nodes, uiNode{ID: 4, Parent: 1, Key: "load-more", Role: "button", Label: "Load more notes", X: 0, Y: 600, W: 300, H: 36})
	res = uiRuleResult{}
	rulePagedNoButton(&res, []uiTree{bad})
	if len(res.Findings) == 0 {
		t.Errorf("scroll/paged-no-button did not fail on a Load more button")
	}
	probe := uiProbe{View: "note-list-paged-live", Size: "1280x800", Theme: "light",
		Scroll: &uiScrollProbe{Early: true, NoButton: true, Anchor: true, Extent: true}}
	res = uiRuleResult{}
	rulePagedLive(&res, []uiProbe{probe})
	if len(res.Findings) != 0 {
		t.Fatalf("scroll/paged-live should pass a clean append, got %+v", res.Findings)
	}
	for _, tc := range []struct {
		name string
		edit func(*uiScrollProbe)
	}{
		{"early", func(p *uiScrollProbe) { p.Early = false }},
		{"button", func(p *uiScrollProbe) { p.NoButton = false }},
		{"anchor", func(p *uiScrollProbe) { p.Anchor = false }},
		{"extent", func(p *uiScrollProbe) { p.Extent = false }},
	} {
		p := probe
		sp := *probe.Scroll
		tc.edit(&sp)
		p.Scroll = &sp
		res = uiRuleResult{}
		rulePagedLive(&res, []uiProbe{p})
		if len(res.Findings) == 0 {
			t.Errorf("scroll/paged-live did not fail on %s drift", tc.name)
		}
	}
}

// TestUIEdgeFadeRule proves the note edge fade rule passes when fades match
// the scrollable edges and fails when a fade shows where nothing can scroll.
func TestUIEdgeFadeRule(t *testing.T) {
	good := uiProbe{View: "note-edge-fade", Size: "1280x800", Theme: "light and dark",
		Edge: &uiEdgeProbe{Cases: []uiEdgeCase{
			{Theme: "light", Mode: "reading", Position: "short", CanTop: false, CanBottom: false},
			{Theme: "light", Mode: "reading", Position: "top", CanTop: false, CanBottom: true, Bottom: true},
			{Theme: "light", Mode: "reading", Position: "mid", CanTop: true, CanBottom: true, Top: true, Bottom: true},
			{Theme: "dark", Mode: "writing", Position: "end", CanTop: true, CanBottom: false, Top: true},
		}}}
	var res uiRuleResult
	ruleEdgeFade(&res, []uiProbe{good})
	if len(res.Findings) != 0 {
		t.Fatalf("scroll/edge-fade should pass matching fades, got %+v", res.Findings)
	}
	for _, tc := range []struct {
		name string
		edit func(*uiEdgeCase)
	}{
		{"top at top", func(c *uiEdgeCase) { c.Top, c.CanTop = true, false }},
		{"bottom at end", func(c *uiEdgeCase) { c.Bottom, c.CanBottom = true, false }},
		{"missing top", func(c *uiEdgeCase) { c.Top, c.CanTop = false, true }},
		{"missing bottom", func(c *uiEdgeCase) { c.Bottom, c.CanBottom = false, true }},
	} {
		c := good.Edge.Cases[1]
		tc.edit(&c)
		p := uiProbe{View: "note-edge-fade", Size: "1280x800", Theme: "light and dark",
			Edge: &uiEdgeProbe{Cases: []uiEdgeCase{c}}}
		res = uiRuleResult{}
		ruleEdgeFade(&res, []uiProbe{p})
		if len(res.Findings) == 0 {
			t.Errorf("scroll/edge-fade did not fail on %s", tc.name)
		}
	}
}

// TestUISharedRecipeRulesFireOnDrift builds one correct frame for the shared
// note-list inset, editor meta pill and menu recipes, proves the rules pass on
// it, then breaks one value at a time and proves each rule fails.
func TestUISharedRecipeRulesFireOnDrift(t *testing.T) {
	shadow := uiShadow{Y: 8, Blur: 22, Colour: "#0F1D142E"}
	good := uiTree{
		View: "synthetic-recipes", Size: "1280x800", Theme: "light", Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Key: "notes-pane", X: 100, Y: 50, W: 300, H: 600, Border: [4]float32{1, 1, 1, 1}},
			{ID: 2, Key: "list-column", X: 100, W: 300, H: 50},
			{ID: 3, Parent: 2, Key: "search-field", X: 100, W: 300, H: 34, Border: [4]float32{1, 1, 1, 1}},
			{ID: 4, Parent: 3, Key: "search-kbd", X: 352, Y: 7, W: 28, H: 20},
			{ID: 5, Parent: 1, Key: "notes-header", X: 101, Y: 51, W: 298, H: 36, Pad: [4]float32{4, 12, 4, 12}},
			{ID: 6, Parent: 1, Key: "note-list", Role: "list", X: 101, Y: 87, W: 298, H: 460, Pad: [4]float32{4, 12, 4, 12}},
			{ID: 7, Parent: 6, Key: "note-a", X: 113, Y: 91, W: 274, H: 36, Pad: [4]float32{0, 12, 0, 12}, Radius: 6, Background: "#34423812"},
			{ID: 8, Parent: 1, Key: "notes-footer", X: 101, Y: 547, W: 298, H: 36, Pad: [4]float32{4, 12, 4, 12}},

			{ID: 20, Key: "editor-meta-bar", X: 500, W: 600, H: 44, Pad: [4]float32{8, 48, 8, 48}},
			{ID: 21, Parent: 20, Key: "editor-meta-context", X: 548, Y: 8, W: 200, H: 28, Background: "#E9EEE3"},
			{ID: 22, Parent: 21, Key: "hdr-move", X: 548, Y: 8, W: 80, H: 28, Pad: [4]float32{4, 12, 4, 12}, GapX: 4, Radius: 14, Background: "#E9EEE3", Material: "glass tint(#E9EEE33D) interactive", Clickable: true},
			{ID: 23, Parent: 22, Text: "Notebook", X: 568, Y: 14, W: 50, H: 15},
			{ID: 24, Parent: 21, Key: "hdr-tags", X: 636, Y: 8, W: 60, H: 28, Pad: [4]float32{4, 12, 4, 12}, GapX: 4, Radius: 14, Background: "#E9EEE3", Material: "glass tint(#E9EEE33D) interactive", Clickable: true},
			{ID: 25, Parent: 21, Key: "hdr-mode", X: 704, Y: 8, W: 60, H: 28, Pad: [4]float32{4, 12, 4, 12}, GapX: 4, Radius: 14, Background: "#E9EEE3", Material: "glass tint(#E9EEE33D) interactive", Clickable: true},
			{ID: 26, Parent: 20, Key: "note-actions", X: 1060, Y: 8, W: 29, H: 28, Pad: [4]float32{4, 12, 4, 12}, GapX: 4, Radius: 14, Background: "#E9EEE3", Material: "glass tint(#E9EEE33D) interactive", Clickable: true},
			{ID: 27, Key: "title-field", X: 548, Y: 61, W: 400, H: 32},

			{ID: 30, Key: "menu-panel", Overlay: true, X: 800, Y: 0, W: 200, H: 150, Pad: [4]float32{8, 8, 8, 8}, GapX: 4, GapY: 4, Radius: 9, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5", Shadows: []uiShadow{shadow}},
			{ID: 31, Parent: 30, Key: "menu-heading", X: 809, Y: 9, W: 182, H: 30, Pad: [4]float32{8, 8, 8, 8}},
			{ID: 32, Parent: 31, Text: "Sort by", X: 817, Y: 17, W: 60, H: 14},
			{ID: 33, Parent: 30, Key: "menu-separator", X: 809, Y: 43, W: 182, H: 1, Background: "#748569"},
			{ID: 34, Parent: 30, Key: "sort:newest", X: 809, Y: 48, W: 182, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6, Clickable: true},
			{ID: 35, Parent: 34, Text: "Updated", X: 817, Y: 58, W: 80, H: 15},
			{ID: 36, Parent: 30, Key: "sort:oldest", X: 809, Y: 88, W: 182, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6, Clickable: true},
			{ID: 37, Parent: 36, Text: "Created", X: 817, Y: 98, W: 80, H: 15},

			{ID: 40, Key: "palette-list", X: 800, Y: 200, W: 480, H: 80, GapX: 4, GapY: 4},
			{ID: 41, Parent: 40, Key: "palette:a", X: 800, Y: 200, W: 480, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6, Clickable: true},
			{ID: 42, Parent: 40, Text: "Note A", X: 808, Y: 210, W: 80, H: 15},
			{ID: 43, Parent: 40, Key: "palette:b", X: 800, Y: 240, W: 480, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6, Clickable: true},
			{ID: 44, Parent: 40, Text: "Note B", X: 808, Y: 250, W: 80, H: 15},

			{ID: 9, Parent: 8, Key: "footer-status-dot", X: 113, Y: 560, W: 7, H: 7},
			{ID: 10, Parent: 8, Key: "footer-status-text", X: 128, Y: 556, W: 60, H: 15},
			{ID: 45, Parent: 20, Key: "hdr-meta", X: 980, Y: 8, W: 60, H: 28, Pad: [4]float32{4, 12, 4, 12}, GapX: 4, Radius: 14},
			{ID: 46, Role: "textfield", X: 500, Y: 300, W: 200, H: 32, Pad: [4]float32{4, 12, 4, 12}},
		},
	}
	run := func(tree uiTree, rule func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)) []uiFinding {
		var res uiRuleResult
		rule(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	rules := []struct {
		name string
		fn   func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)
	}{
		{"align/note-list-inset", ruleNoteListInset},
		{"form/input-inset", ruleInputInset},
		{"align/editor-meta-bar", ruleEditorMetaBar},
		{"space/menu-spacing", ruleMenuSpacing},
	}
	for _, r := range rules {
		if got := run(good, r.fn); len(got) != 0 {
			t.Fatalf("%s should pass the good tree, got %+v", r.name, got)
		}
	}
	// Each mutation breaks one shared value.
	cases := []struct {
		name string
		rule func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)
		edit func([]uiNode)
	}{
		{"note-list search drift", ruleNoteListInset, func(ns []uiNode) { ns[2].X += 6 }},
		{"input inset drift", ruleInputInset, func(ns []uiNode) {
			for i := range ns {
				if ns[i].Role == "textfield" {
					ns[i].Pad[1] = 8
				}
			}
		}},
		{"note-list inset drift", ruleNoteListInset, func(ns []uiNode) { ns[5].Pad[3] = 8 }},
		{"note-list footer dot drift", ruleNoteListInset, func(ns []uiNode) {
			for i := range ns {
				if ns[i].Key == "footer-status-dot" {
					ns[i].X += 4
				}
			}
		}},
		{"meta pill height", ruleEditorMetaBar, func(ns []uiNode) { ns[10].H = 26 }},
		{"meta pill border", ruleEditorMetaBar, func(ns []uiNode) { ns[12].Border = [4]float32{1, 1, 1, 1} }},
		{"meta bar left", ruleEditorMetaBar, func(ns []uiNode) { ns[10].X = 540 }},
		{"meta metadata painted as pill", ruleEditorMetaBar, func(ns []uiNode) {
			for i := range ns {
				if ns[i].Key == "hdr-meta" {
					ns[i].Background = "#E9EEE3"
				}
			}
		}},
		{"menu row pad", ruleMenuSpacing, func(ns []uiNode) { ns[20].Pad = [4]float32{4, 12, 4, 12} }},
		{"menu panel gap", ruleMenuSpacing, func(ns []uiNode) { ns[16].GapY = 0 }},
		{"palette row height", ruleMenuSpacing, func(ns []uiNode) { ns[25].H = 30 }},
	}
	for _, tc := range cases {
		nodes := append([]uiNode(nil), good.Nodes...)
		tc.edit(nodes)
		tree := good
		tree.Nodes = nodes
		got := run(tree, tc.rule)
		if len(got) == 0 {
			t.Errorf("%s did not fail on %s", tc.name, tc.name)
		}
	}
	// A menu drawn by the toolkit has no app key; its panel and rows are
	// recognised by the shared row shape, and the same spacing must hold.
	drawn := uiTree{
		View: "synthetic-drawn-menu", Size: "1280x800", Theme: "light", Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Overlay: true, X: 0, Y: 0, W: 1280, H: 800},
			{ID: 2, Parent: 1, Overlay: true, Key: "123456", X: 426, Y: 231, W: 180, H: 130, Pad: [4]float32{8, 8, 8, 8}, GapX: 4, GapY: 4, Radius: 9, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5", Shadows: []uiShadow{shadow}},
			{ID: 3, Parent: 2, X: 435, Y: 240, W: 162, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6},
			{ID: 4, Parent: 3, Text: "Edit note", X: 443, Y: 250, W: 100, H: 15},
			{ID: 5, Parent: 2, X: 435, Y: 280, W: 162, H: 1, Background: "#748569"},
			{ID: 6, Parent: 2, X: 435, Y: 285, W: 162, H: 36, Pad: [4]float32{8, 8, 8, 8}, GapX: 8, Radius: 6},
			{ID: 7, Parent: 6, Text: "Delete note", X: 443, Y: 295, W: 100, H: 15},
		},
	}
	if got := run(drawn, ruleMenuSpacing); len(got) != 0 {
		t.Fatalf("space/menu-spacing should pass the drawn context menu, got %+v", got)
	}
	badRow := drawn
	badRow.Nodes = append([]uiNode(nil), drawn.Nodes...)
	badRow.Nodes[2].Pad = [4]float32{4, 12, 4, 12}
	if got := run(badRow, ruleMenuSpacing); len(got) == 0 {
		t.Errorf("space/menu-spacing did not fail on a drawn menu row with the wrong padding")
	}
	badSep := drawn
	badSep.Nodes = append([]uiNode(nil), drawn.Nodes...)
	badSep.Nodes[4].Y = 278
	if got := run(badSep, ruleMenuSpacing); len(got) == 0 {
		t.Errorf("space/menu-spacing did not fail on a drawn menu separator with cramped air")
	}
}

// TestUIStatusAndRailLabelRulesFireOnDrift proves the conflict status stays a
// plain label on the title spine and the top-level rail labels share one
// icon-column edge.
func TestUIStatusAndRailLabelRulesFireOnDrift(t *testing.T) {
	run := func(tree uiTree, rule func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)) []uiFinding {
		var res uiRuleResult
		rule(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	status := uiTree{View: "synthetic-status", Nodes: []uiNode{
		{ID: 1, Key: "title-field", X: 48, Y: 61, W: 400, H: 32},
		{ID: 2, Key: "conflict-status", X: 48, Y: 100, W: 80, H: 28, GapX: 4, Radius: 6},
		{ID: 3, Parent: 2, Text: "Conflict", X: 72, Y: 106, W: 50, H: 15},
		{ID: 4, Key: "resolve", X: 136, Y: 100, W: 100, H: 28, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5", Clickable: true},
	}}
	if got := run(status, ruleConflictStatus); len(got) != 0 {
		t.Fatalf("align/conflict-status should pass a plain label, got %+v", got)
	}
	for name, edit := range map[string]func([]uiNode){
		"outlined chip": func(ns []uiNode) { ns[1].Border = [4]float32{1, 1, 1, 1} },
		"filled chip":   func(ns []uiNode) { ns[1].Background = "#E9EEE3" },
		"clickable":     func(ns []uiNode) { ns[1].Clickable = true },
		"left drift":    func(ns []uiNode) { ns[1].X = 56 },
	} {
		nodes := append([]uiNode(nil), status.Nodes...)
		edit(nodes)
		tree := status
		tree.Nodes = nodes
		if got := run(tree, ruleConflictStatus); len(got) == 0 {
			t.Errorf("align/conflict-status did not fail on %s", name)
		}
	}
	rail := uiTree{View: "synthetic-rail", Nodes: []uiNode{
		{ID: 1, Key: "rail:all", X: 17, Y: 128, W: 242, H: 32, GapX: 8},
		{ID: 2, Parent: 1, Text: "All notes", X: 95, Y: 136, W: 60, H: 15},
		{ID: 3, Key: "rail:tag:t1", X: 17, Y: 405, W: 242, H: 32, GapX: 8},
		{ID: 4, Parent: 3, Key: "rail-flag", X: 25, Y: 405, W: 13, H: 32},
		{ID: 5, Parent: 4, Text: "#", X: 28, Y: 413, W: 6, H: 15},
		{ID: 6, Parent: 3, Text: "field-notes", X: 95, Y: 413, W: 70, H: 15},
	}}
	if got := run(rail, ruleRailLabels); len(got) != 0 {
		t.Fatalf("align/rail-labels should pass aligned rows, got %+v", got)
	}
	bad := rail
	bad.Nodes = append([]uiNode(nil), rail.Nodes...)
	bad.Nodes[5].X = 84
	if got := run(bad, ruleRailLabels); len(got) == 0 {
		t.Errorf("align/rail-labels did not fail on a tag label off the icon column")
	}
}

// TestUIIconTextRuleMeasuresInk proves the ink rule pairs an icon and label
// across wrapper cells and fails only on a real ink-centre difference over 1px.
func TestUIIconTextRuleMeasuresInk(t *testing.T) {
	tree := uiTree{View: "synthetic", Size: "1280x800", Theme: "light", Width: 1280, Height: 800, Nodes: []uiNode{
		{ID: 1, Role: "auto", X: 0, Y: 0, W: 100, H: 40},
		// Single-purpose icon wrapper column, as iconOnCap builds.
		{ID: 2, Parent: 1, Role: "auto", X: 10, Y: 10, W: 16, H: 20},
		{ID: 3, Parent: 2, Role: "auto", Icon: true, X: 10, Y: 10, W: 16, H: 16, IconInkTop: 11, IconInkBottom: 21},
		// Label cell: ink centre 20, icon ink centre 16 -> 4px off.
		{ID: 4, Parent: 1, Role: "text", Text: "Label", InkText: "Label", X: 32, Y: 10, W: 50, H: 20, TextInkTop: 15, TextInkBottom: 25},
	}}
	kids := uiKids(tree.Nodes)
	var res uiRuleResult
	ruleIconText(&res, tree, nil, kids)
	if len(res.Findings) != 1 || res.Findings[0].Rule != "align/icon-text" {
		t.Fatalf("expected one align/icon-text finding, got %+v", res.Findings)
	}
	tree.Nodes[3].TextInkTop, tree.Nodes[3].TextInkBottom = 11, 21
	res = uiRuleResult{}
	ruleIconText(&res, tree, nil, kids)
	if len(res.Findings) != 0 {
		t.Fatalf("aligned ink centres should pass, got %+v", res.Findings)
	}
}

// TestUIStateRulesIgnoreBackgroundDecoys proves the Round 6 state rules read
// their dialog and control semantics, not any matching text in the workspace.
func TestUIStateRulesIgnoreBackgroundDecoys(t *testing.T) {
	base := func(view string, nodes []uiNode) uiTree {
		return uiTree{View: view, Size: "1280x800", Theme: "light", Width: 1280, Height: 800, Nodes: nodes}
	}
	count := func(res uiRuleResult, rule string) int {
		n := 0
		for _, f := range res.Findings {
			if f.Rule == rule {
				n++
			}
		}
		return n
	}

	// Decoy copy outside the delete dialog must not satisfy permanence.
	tree := base("delete-confirm", []uiNode{
		{ID: 1, Role: "auto", X: 0, Y: 0, W: 1280, H: 800, Overlay: true, Siblings: 1},
		{ID: 2, Parent: 1, Role: "dialog", Overlay: true, Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 400, Y: 250, W: 400, H: 200, Siblings: 1},
		{ID: 3, Parent: 2, Role: "text", Overlay: true, Text: "Delete note?", X: 420, Y: 270, W: 200, H: 20, Siblings: 1},
		{ID: 4, Role: "text", Text: "cannot be undone attachments", X: 20, Y: 700, W: 300, H: 20, Siblings: 1},
	})
	var res uiRuleResult
	stateConfirmPermanence(&res, tree)
	if got := count(res, "state/confirm-permanence"); got != 2 {
		t.Fatalf("delete rule accepted background decoy: findings=%d, want 2", got)
	}
	tree.Nodes[2].Text = "Delete note? Attachments used only by this note are deleted too. There is no trash, so this cannot be undone."
	res = uiRuleResult{}
	stateConfirmPermanence(&res, tree)
	if got := count(res, "state/confirm-permanence"); got != 0 {
		t.Fatalf("delete rule did not accept dialog copy: %v", res.Findings)
	}

	// Plain text saying Details is not a footer action.
	footer := base("error-footer", []uiNode{
		{ID: 1, Role: "auto", X: 0, Y: 0, W: 1280, H: 800, Siblings: 1},
		{ID: 2, Parent: 1, Role: "text", Text: "Details…", X: 20, Y: 760, W: 70, H: 20, Siblings: 1},
	})
	res = uiRuleResult{}
	stateErrorDetails(&res, footer)
	if got := count(res, "state/error-details"); got != 1 {
		t.Fatalf("footer rule accepted plain Details text: findings=%d, want 1", got)
	}
	footer.Nodes = append(footer.Nodes, uiNode{ID: 3, Parent: 1, Role: "auto", Label: "Details…", Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 193, Y: 760, W: 70, H: 28, Siblings: 1})
	res = uiRuleResult{}
	stateErrorDetails(&res, footer)
	if got := count(res, "state/error-details"); got != 0 {
		t.Fatalf("footer rule rejected a Details control: %v", res.Findings)
	}

	// The sync dialog needs the cause and real actions inside its panel.
	details := base("sync-error-details", []uiNode{
		{ID: 1, Role: "auto", X: 0, Y: 0, W: 1280, H: 800, Overlay: true, Siblings: 1},
		{ID: 2, Parent: 1, Role: "dialog", Overlay: true, Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 400, Y: 300, W: 400, H: 160, Siblings: 1},
		{ID: 3, Parent: 2, Role: "text", Overlay: true, Text: "permission denied Try again Open settings", X: 420, Y: 320, W: 200, H: 20, Siblings: 1},
	})
	res = uiRuleResult{}
	stateErrorDetails(&res, details)
	if got := count(res, "state/error-details"); got != 2 {
		t.Fatalf("details rule accepted plain action text: findings=%d, want 2", got)
	}
	details.Nodes = append(details.Nodes,
		uiNode{ID: 4, Parent: 2, Role: "auto", Overlay: true, Label: "Try again", Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 500, Y: 390, W: 90, H: 33, Siblings: 2},
		uiNode{ID: 5, Parent: 2, Role: "auto", Overlay: true, Label: "Open settings", Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 600, Y: 390, W: 110, H: 33, Siblings: 2},
	)
	// Remove the combined text so the cause is not hidden in an action label.
	details.Nodes = append(details.Nodes, uiNode{ID: 6, Parent: 2, Role: "text", Overlay: true, Text: "permission denied", X: 420, Y: 350, W: 200, H: 20, Siblings: 2})
	details.Nodes[2].Text = "Sync failed"
	res = uiRuleResult{}
	stateErrorDetails(&res, details)
	if got := count(res, "state/error-details"); got != 0 {
		t.Fatalf("details rule rejected dialog cause and actions: %v", res.Findings)
	}

	// Only two side-by-side scroll boxes inside the conflict dialog count.
	conflict := base("conflict-dialog", []uiNode{
		{ID: 1, Role: "auto", X: 0, Y: 0, W: 1280, H: 800, Overlay: true, Siblings: 1},
		{ID: 2, Parent: 1, Role: "dialog", Overlay: true, Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 300, Y: 150, W: 600, H: 500, Siblings: 1},
		{ID: 3, Role: "auto", Scroll: true, X: 10, Y: 10, W: 240, H: 300, Siblings: 1},
		{ID: 4, Role: "auto", Scroll: true, X: 280, Y: 10, W: 240, H: 300, Siblings: 1},
	})
	res = uiRuleResult{}
	stateConflictPreview(&res, conflict)
	if got := count(res, "layout/conflict-preview"); got != 1 {
		t.Fatalf("conflict rule counted scroll boxes outside the dialog: findings=%d, want 1", got)
	}
	conflict.Nodes = append(conflict.Nodes,
		uiNode{ID: 5, Parent: 2, Role: "auto", Overlay: true, Scroll: true, X: 330, Y: 230, W: 240, H: 300, Siblings: 2},
		uiNode{ID: 6, Parent: 2, Role: "auto", Overlay: true, Scroll: true, X: 590, Y: 230, W: 240, H: 300, Siblings: 2},
	)
	res = uiRuleResult{}
	stateConflictPreview(&res, conflict)
	if got := count(res, "layout/conflict-preview"); got != 0 {
		t.Fatalf("conflict rule rejected two dialog previews: %v", res.Findings)
	}

	// A toast over a footer control fails; the same toast lifted clear passes.
	toast := base("toast", []uiNode{
		{ID: 1, Role: "auto", Key: "list-column", X: 0, Y: 0, W: 1280, H: 800, Siblings: 1},
		{ID: 2, Parent: 1, Role: "auto", Label: "Set up sync", Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, X: 570, Y: 755, W: 100, H: 28, Siblings: 2},
		{ID: 3, Parent: 1, Role: "status", Overlay: true, Background: "#344238", X: 550, Y: 743, W: 160, H: 33, Siblings: 1},
	})
	res = uiRuleResult{}
	layoutToastClearance(&res, toast)
	if got := count(res, "layout/toast-clearance"); got != 1 {
		t.Fatalf("toast rule missed a covering toast: findings=%d, want 1", got)
	}
	toast.Nodes[2].Y = 700
	res = uiRuleResult{}
	layoutToastClearance(&res, toast)
	if got := count(res, "layout/toast-clearance"); got != 0 {
		t.Fatalf("toast rule rejected a clear toast: %v", res.Findings)
	}
}

// TestUIGlassSurfaceRule proves the glass surface rule passes the shared
// recipe and fails a flat pane, clear glass, a missing large-pane Clarity, a
// custom border, an off-scale or stacked shadow on glass, a missing pill group
// and a doubled pane.
func TestUIGlassSurfaceRule(t *testing.T) {
	shadow := uiShadow{X: 0, Y: 2, Blur: 6, Spread: 0, Colour: "#0F1D141A"}
	arcShadow := uiShadow{X: 0, Y: 14, Blur: 34, Spread: -6, Colour: "#0F1D1429"}
	const glassPane = "glass tint(#F9FAF53D) clarity(0.35)"
	const glass = "glass tint(#F9FAF53D)"
	base := func(mutate func(nodes []uiNode) []uiNode) uiTree {
		nodes := []uiNode{
			{ID: 1, Key: "notes-pane", X: 20, Y: 20, W: 300, H: 400, Material: glassPane},
			{ID: 2, Key: "editor-pane", X: 330, Y: 20, W: 600, H: 400, Material: glassPane},
			{ID: 3, Key: "search-field", X: 30, Y: 30, W: 200, H: 34, Material: glass},
			{ID: 4, Key: "dialog-panel", Role: "dialog", X: 300, Y: 100, W: 300, H: 200, Material: glass, Shadows: []uiShadow{arcShadow}},
			{ID: 5, Key: "editor-meta-context", X: 500, Y: 20, W: 200, H: 32},
			{ID: 6, Parent: 5, Key: "hdr-move", X: 500, Y: 22, W: 80, H: 28, Background: "#FCFCF8", Material: glass + " interactive"},
			{ID: 7, Parent: 5, Key: "hdr-tags", X: 588, Y: 22, W: 60, H: 28, Background: "#FCFCF8", Material: glass + " interactive"},
		}
		if mutate != nil {
			nodes = mutate(nodes)
		}
		return uiTree{View: "synthetic-glass", Size: "1280x800", Theme: "light", Width: 1280, Height: 800, Nodes: nodes}
	}
	run := func(tree uiTree) int {
		var res uiRuleResult
		ruleSurfaceGlass(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		n := 0
		for _, f := range res.Findings {
			if f.Rule == "effect/surface-glass" {
				n++
			}
		}
		return n
	}
	if got := run(base(nil)); got != 0 {
		t.Fatalf("glass rule rejected the shared recipe: %d findings", got)
	}
	cases := []struct {
		name   string
		mutate func([]uiNode) []uiNode
		want   int
	}{
		{"flat pane", func(n []uiNode) []uiNode { n[0].Material = ""; return n }, 1},
		{"clear style", func(n []uiNode) []uiNode { n[1].Material = "glass clear clarity(0.35)"; return n }, 1},
		{"no clarity on a pane", func(n []uiNode) []uiNode { n[0].Material = glass; return n }, 1},
		{"clarity on search", func(n []uiNode) []uiNode { n[2].Material = glassPane; return n }, 1},
		{"pane border", func(n []uiNode) []uiNode { n[0].BorderColour = "#0F1D1421"; return n }, 1},
		{"pane border width", func(n []uiNode) []uiNode { n[0].Border = [4]float32{2, 2, 2, 2}; return n }, 1},
		{"pane rim", func(n []uiNode) []uiNode { n[0].Border = [4]float32{1, 1, 1, 1}; return n }, 0},
		{"glass shadow", func(n []uiNode) []uiNode { n[2].Shadows = []uiShadow{shadow}; return n }, 1},
		{"glass arc shadow", func(n []uiNode) []uiNode { n[2].Shadows = []uiShadow{arcShadow}; return n }, 0},
		{"glass stacked shadow", func(n []uiNode) []uiNode { n[2].Shadows = []uiShadow{arcShadow, arcShadow}; return n }, 1},
		{"panel shadow", func(n []uiNode) []uiNode { n[3].Shadows = []uiShadow{shadow}; return n }, 1},
		{"panel arc shadow", func(n []uiNode) []uiNode { n[3].Shadows = []uiShadow{arcShadow}; return n }, 0},
		{"floating menu without shadow", func(n []uiNode) []uiNode { n[3].Role = "menu"; n[3].Shadows = nil; return n }, 1},
		{"floating tooltip without shadow", func(n []uiNode) []uiNode { n[3].Role = "tooltip"; n[3].Shadows = nil; return n }, 1},
		{"glass context row", func(n []uiNode) []uiNode { n[4].Material = glass; return n }, 1},
		{"merged group", func(n []uiNode) []uiNode { n[4].Material = "glass group(2)"; return n }, 3},
	}
	for _, tc := range cases {
		if got := run(base(tc.mutate)); got != tc.want {
			t.Errorf("%s: %d findings, want %d", tc.name, got, tc.want)
		}
	}
}

func uiSeverityOf(rule string) string {
	for _, r := range uiRules {
		if r.ID == rule {
			return r.Severity
		}
	}
	return ""
}

// TestUIStateRulesFireOnABadProbe proves the rules that read the live pass
// can fail too: a probe with a missing ring, a flat hover, a jump, no ack, a
// busy frame that looks idle, a reset setting, a leaking dialog, a stacked
// dialog and a silent delete each produce their own finding.
func TestUIStateRulesFireOnABadProbe(t *testing.T) {
	probe := uiProbe{
		View: "synthetic", Size: "1280x800", Theme: "light",
		Focus:     []uiFocusStep{{Name: "button#1", Role: "button", Ring: false}},
		FocusLost: true,
		Hover: []uiHoverStep{
			{Name: "button#2", Role: "button", Rest: "a|b", Hover: "a|b", Press: "a|b", Hovered: true, Pressed: true, Shift: 3},
		},
		Bars:    []uiBarProbe{{Name: "list", Shown: true, Overflow: false}},
		Modal:   &uiModalProbe{Name: "dialog", StillOpen: false, BehindUnchanged: false},
		Ack:     &uiAckProbe{View: "synthetic", Action: "Next", Changed: false},
		Busy:    &uiBusyProbe{Shown: false, Disabled: false},
		Persist: &uiPersistProbe{Key: "theme", Set: "dark", Read: "light", OK: false},
		Confirm: &uiConfirmProbe{Action: "Delete note", Asked: false, StillThere: false},
		Stack:   &uiStackProbe{First: "settings", Second: "palette", OneAtATime: false},
	}
	res := runUIRules(nil, uiTokens{}, []uiProbe{probe})
	want := []string{
		"state/focus-visible", "state/interactive-full", "color/state-distinct",
		"motion/no-shift", "feedback/action-ack", "state/busy", "state/persist",
		"state/dialog-modal", "state/dialog-stack", "state/confirm-destructive",
		"layout/scrollbar",
	}
	got := map[string]bool{}
	for _, f := range res.Findings {
		got[f.Rule] = true
	}
	for _, r := range want {
		if !got[r] {
			t.Errorf("rule %s did not fire on the broken probe", r)
		}
	}
}

func TestUIThemeParityMissingDarkAssignment(t *testing.T) {
	tokens := uiThemeTokens(t)
	if _, ok := tokens.Dark["paperCard"]; !ok {
		t.Fatal("missing paperCard in real dark palette")
	}
	broken := strings.Replace(uiDesignSource, "paperCard =", "// paperCard =", 1)
	tokens.Light, tokens.Dark = uiPaletteAssignments(t, broken)
	var res uiRuleResult
	ruleThemeParity(&res, tokens)
	if len(res.Findings) != 1 || res.Findings[0].Node != "paperCard" || res.Findings[0].Severity != "E" {
		t.Fatalf("expected a missing paperCard error, got %+v", res.Findings)
	}
}

func TestUIRestMatchesPress(t *testing.T) {
	var res uiRuleResult
	ruleStateDistinct(&res, []uiProbe{{Hover: []uiHoverStep{
		{Name: "flat", Rest: "a", Hover: "b", Press: "a"},
		{Name: "distinct", Rest: "a", Hover: "b", Press: "c"},
	}}})
	if len(res.Findings) != 1 || res.Findings[0].Node != "flat" || res.Findings[0].Severity != "W" {
		t.Fatalf("expected one rest/press warning, got %+v", res.Findings)
	}
}

func TestUIModalBackgroundChanges(t *testing.T) {
	row := uiNode{ID: 1, Text: "note"}
	before := []uiNode{row}
	for _, after := range [][]uiNode{
		nil, {row, {ID: 2}}, {{ID: 2, Text: "note"}}, {{ID: 1, Text: "changed"}},
	} {
		if maps.Equal(uiModalBackground(before), uiModalBackground(after)) {
			t.Errorf("missed background change to %+v", after)
		}
	}
	if !maps.Equal(uiModalBackground(before), uiModalBackground([]uiNode{row, {ID: 2, Overlay: true}, {ID: 3, Hidden: true}})) {
		t.Error("overlay and hidden controls should be ignored")
	}
}

// TestUIElevationAndShadowClipRules proves the elevation scale and shadow
// clipping rules fire on a stacked or off-scale shadow, a pure black shadow,
// a dialog using the raised level, and a shadow cut by a clipping ancestor.
func TestUIElevationAndShadowClipRules(t *testing.T) {
	tokens := uiThemeTokens(t)
	if len(tokens.Elevations["light"]) < 2 || len(tokens.Elevations["dark"]) < 2 {
		t.Fatalf("want raised, floating and chosen recipes per theme, got %+v", tokens.Elevations)
	}
	raised, floating := tokens.Elevations["light"][0], tokens.Elevations["light"][1]
	chosenLight := tokens.Elevations["light"][3]
	chosenEdge := tokens.Elevations["light"][2]
	shadowOf := func(e uiElevationToken) uiShadow {
		return uiShadow{X: e.X, Y: e.Y, Blur: e.Blur, Spread: e.Spread, Colour: e.Colour}
	}
	tree := uiTree{View: "synthetic", Size: "1280x800", Theme: "light", Width: 400, Height: 300, Nodes: []uiNode{
		{ID: 1, Key: "clip", X: 20, Y: 20, W: 100, H: 100, Clips: true, Border: [4]float32{1, 1, 1, 1}},
		{ID: 2, Parent: 1, Key: "clipped-shadow", X: 24, Y: 24, W: 40, H: 40, Shadows: []uiShadow{shadowOf(raised)}},
		{ID: 3, Key: "dialog-raised", Modal: true, X: 140, Y: 60, W: 100, H: 60, Shadows: []uiShadow{shadowOf(raised)}},
		{ID: 4, Key: "dialog-floating", Modal: true, X: 140, Y: 160, W: 100, H: 60, Shadows: []uiShadow{shadowOf(floating)}},
		{ID: 5, Key: "black-shadow", X: 260, Y: 60, W: 20, H: 20, Shadows: []uiShadow{{X: 0, Y: 2, Blur: 6, Spread: 0, Colour: "#00000033"}}},
		{ID: 6, Key: "stacked", X: 260, Y: 100, W: 20, H: 20, Shadows: []uiShadow{shadowOf(raised), shadowOf(floating)}},
		{ID: 7, Key: "chosen-light", X: 100, Y: 160, W: 120, H: 32, Background: tokens.States["light"].RowSelected, Shadows: []uiShadow{shadowOf(chosenEdge), shadowOf(chosenLight)}},
	}}
	var res uiRuleResult
	ruleElevationScale(&res, []uiTree{tree}, tokens)
	ruleShadowClip(&res, []uiTree{tree})
	rules := map[string]int{}
	for _, f := range res.Findings {
		rules[f.Rule]++
	}
	if rules["elevation/scale"] < 3 {
		t.Fatalf("expected pure black, raised dialog and stacked shadows to fail, got %+v", res.Findings)
	}
	if rules["layout/shadow-clip"] != 1 {
		t.Fatalf("expected one clipped shadow finding, got %+v", res.Findings)
	}
}

// TestUIChosenFlatRule proves a chosen row is one clean fill: a second
// wrapper fill or a drawn border line fails, while a 1 px transparent layout
// reserve (optionally with kero chosen shadows) passes and the segmented radio
// is not treated as a row.
func TestUIChosenFlatRule(t *testing.T) {
	tokens := uiThemeTokens(t)
	fill := tokens.States["light"].RowSelected
	edge := tokens.States["light"].Chosen
	chosenEdge := tokens.Elevations["light"][2]
	chosenDrop := tokens.Elevations["light"][3]
	tree := uiTree{View: "synthetic", Size: "1280x800", Theme: "light", Width: 400, Height: 300, Nodes: []uiNode{
		{ID: 1, Key: "band", X: 17, Y: 20, W: 242, H: 32, Background: tokens.States["light"].Chosen},
		{ID: 2, Parent: 1, Key: "chosen-band", X: 37, Y: 20, W: 222, H: 32, Background: fill},
		{ID: 3, Key: "chosen-border", X: 17, Y: 70, W: 242, H: 32, Background: fill, Border: [4]float32{1, 1, 1, 1}, BorderColour: edge},
		{ID: 4, Key: "chosen-kero-shadow", X: 17, Y: 120, W: 242, H: 32, Background: fill, Border: [4]float32{1, 1, 1, 1}, Shadows: []uiShadow{{X: chosenEdge.X, Y: chosenEdge.Y, Blur: chosenEdge.Blur, Spread: chosenEdge.Spread, Colour: chosenEdge.Colour}, {X: chosenDrop.X, Y: chosenDrop.Y, Blur: chosenDrop.Blur, Spread: chosenDrop.Spread, Colour: chosenDrop.Colour}}},
		{ID: 5, Key: "clean", X: 17, Y: 170, W: 242, H: 32, Background: fill},
		{ID: 6, Key: "segment", Role: "radio", X: 17, Y: 220, W: 120, H: 28, Background: fill, Border: [4]float32{1, 1, 1, 1}, BorderColour: edge},
		{ID: 7, Key: "chosen-reserve-border", X: 17, Y: 260, W: 242, H: 32, Background: fill, Border: [4]float32{1, 1, 1, 1}},
	}}
	var res uiRuleResult
	ruleChosenFlat(&res, []uiTree{tree}, tokens)
	ruleElevationScale(&res, []uiTree{tree}, tokens)
	byNode := map[string][]uiFinding{}
	for _, f := range res.Findings {
		if f.Rule != "state/chosen-flat" && f.Rule != "elevation/scale" {
			t.Fatalf("unexpected rule %q", f.Rule)
		}
		byNode[f.Node] = append(byNode[f.Node], f)
	}
	for _, name := range []string{"chosen-band", "chosen-border"} {
		if len(byNode[name]) == 0 {
			t.Fatalf("expected %s to fail, got %+v", name, res.Findings)
		}
	}
	for _, name := range []string{"clean", "chosen-kero-shadow", "chosen-reserve-border"} {
		if len(byNode[name]) != 0 {
			t.Fatalf("%s should pass, got %+v", name, byNode[name])
		}
	}
	if len(byNode["segment"]) != 0 {
		t.Fatalf("segmented-control radio should not be treated as a row: %+v", byNode["segment"])
	}
}

// TestUIHoverScaleRule proves hover contrast must stay under selected, and
// pressed must stay darker than hover, in every palette.
func TestUIHoverScaleRule(t *testing.T) {
	tokens := uiThemeTokens(t)
	var res uiRuleResult
	ruleHoverScale(&res, tokens)
	if len(res.Findings) != 0 {
		t.Fatalf("real state scale should pass, got %+v", res.Findings)
	}
	bad := tokens
	bad.States = map[string]uiStateTokens{}
	for k, v := range tokens.States {
		v.Hover = v.Selection
		v.Pressed = v.Selection
		bad.States[k] = v
	}
	res = uiRuleResult{}
	ruleHoverScale(&res, bad)
	if len(res.Findings) < 4 {
		t.Fatalf("expected hover>selected and pressed>hover findings in both themes, got %+v", res.Findings)
	}
	for _, f := range res.Findings {
		if f.Rule != "state/hover-scale" {
			t.Fatalf("unexpected rule %q", f.Rule)
		}
	}
}

// TestUISearchFocusEdgeRule proves the search field's focused border must be
// the theme focus colour and must differ from its rest border.
func TestUISearchFocusEdgeRule(t *testing.T) {
	tokens := uiThemeTokens(t)
	ring := tokens.Rings["light"]
	good := uiProbe{View: "search-focus", Size: "1280x800", Theme: "light",
		Search: &uiSearchFocusProbe{Rest: "", Focused: ring.Colour}}
	var res uiRuleResult
	ruleSearchFocusEdge(&res, tokens, []uiProbe{good})
	if len(res.Findings) != 0 {
		t.Fatalf("state/search-focus-edge rejected a visible focus edge: %+v", res.Findings)
	}
	for name, probe := range map[string]uiProbe{
		"rest border":    {Theme: "light", Search: &uiSearchFocusProbe{Rest: "#0F1D1421", Focused: ring.Colour}},
		"wrong colour":   {Theme: "light", Search: &uiSearchFocusProbe{Focused: "#FF0000"}},
		"missing border": {Theme: "light", Search: &uiSearchFocusProbe{}},
	} {
		res = uiRuleResult{}
		ruleSearchFocusEdge(&res, tokens, []uiProbe{probe})
		if len(res.Findings) == 0 {
			t.Errorf("state/search-focus-edge accepted %s", name)
		}
	}
}

// TestUISingleBoundaryRule proves the segmented control and inset cards keep
// one boundary: a track or segment border, or a card fill, fails.
func TestUISingleBoundaryRule(t *testing.T) {
	run := func(tree uiTree) []uiFinding {
		var res uiRuleResult
		ruleSingleBoundary(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	const glass = "glass tint(#B0C89E3D)"
	good := uiTree{View: "synthetic", Nodes: []uiNode{
		{ID: 1, Key: "seg-track:Theme", X: 10, Y: 10, W: 200, H: 32, Background: "#E9EEE3"},
		{ID: 2, Parent: 1, Role: "radio", X: 12, Y: 12, W: 90, H: 28, Background: "#566C4A3D"},
		{ID: 3, Key: "conflict-copy-card", X: 10, Y: 60, W: 200, H: 100, Material: glass, Border: [4]float32{1, 1, 1, 1}},
		{ID: 4, Parent: 3, Key: "conflict-copy-preview", X: 10, Y: 60, W: 200, H: 100},
		{ID: 5, Key: "history-card", X: 10, Y: 180, W: 200, H: 100, Material: glass},
		{ID: 6, Parent: 5, Key: "history-body", X: 10, Y: 180, W: 200, H: 100},
		{ID: 7, Key: "welcome-card", X: 10, Y: 290, W: 220, H: 80, Material: glass, Border: [4]float32{1, 1, 1, 1}},
		{ID: 8, Parent: 7, Text: "Welcome to Joplin Lite", X: 20, Y: 300, W: 200, H: 20},
	}}
	if got := run(good); len(got) != 0 {
		t.Fatalf("border/single-boundary rejected one-boundary surfaces: %+v", got)
	}
	for name, edit := range map[string]func([]uiNode){
		"track border":   func(ns []uiNode) { ns[0].Border = [4]float32{1, 1, 1, 1} },
		"segment border": func(ns []uiNode) { ns[1].Border = [4]float32{1, 1, 1, 1} },
		"card border":    func(ns []uiNode) { ns[2].BorderColour = "#0F1D1421" },
		"card border 2":  func(ns []uiNode) { ns[2].Border = [4]float32{2, 2, 2, 2} },
		"preview fill":   func(ns []uiNode) { ns[2].Background = "#E9EEE3" },
		"history fill":   func(ns []uiNode) { ns[4].Background = "#E9EEE3" },
		"welcome fill":   func(ns []uiNode) { ns[6].Background = "#E9EEE3" },
	} {
		nodes := append([]uiNode(nil), good.Nodes...)
		edit(nodes)
		tree := good
		tree.Nodes = nodes
		if got := run(tree); len(got) == 0 {
			t.Errorf("border/single-boundary accepted %s", name)
		}
	}
}

// TestUIFocusRingRule proves the focus rule needs a painted ring with the
// theme's colour and width, and accepts an inward offset only when clipped.
func TestUIFocusRingRule(t *testing.T) {
	tokens := uiThemeTokens(t)
	ring := tokens.Rings["light"]
	probe := uiProbe{View: "synthetic", Size: "1280x800", Theme: "light", Focus: []uiFocusStep{
		{Name: "missing", Role: "button"},
		{Name: "wrong-colour", Role: "button", Ring: true, RingColour: "#FF0000", RingWidth: ring.Width, RingOffset: ring.Offset},
		{Name: "wrong-width", Role: "button", Ring: true, RingColour: ring.Colour, RingWidth: 1, RingOffset: ring.Offset},
		{Name: "inward-unclipped", Role: "button", Ring: true, RingColour: ring.Colour, RingWidth: ring.Width, RingOffset: -3},
		{Name: "inward-clipped", Role: "textfield", Ring: true, RingColour: ring.Colour, RingWidth: ring.Width, RingOffset: -3, Clipped: true},
		{Name: "shared", Role: "button", Ring: true, RingColour: ring.Colour, RingWidth: ring.Width, RingOffset: ring.Offset},
	}}
	var res uiRuleResult
	ruleFocusRing(&res, tokens, []uiProbe{probe})
	if len(res.Findings) != 4 {
		t.Fatalf("expected four focus-ring findings, got %+v", res.Findings)
	}
}

// TestUICopyPluralRuleFires proves the plural rule fails on a count
// placeholder or a plural after one, and passes clean copy.
func TestUICopyPluralRuleFires(t *testing.T) {
	tree := uiTree{View: "synthetic", Size: "1280x800", Theme: "light", Width: 1280, Height: 800, Nodes: []uiNode{
		{ID: 1, Role: "text", Text: "This deletes the notebook and 10 note(s) on this device.", X: 10, Y: 10, W: 300, H: 20},
		{ID: 2, Role: "text", Text: "Conflict: 16 words (1 lines) · Original: 7 words (1 lines)", X: 10, Y: 40, W: 300, H: 20},
		{ID: 3, Role: "text", Text: "This deletes the notebook and its 1 note on this device.", X: 10, Y: 70, W: 300, H: 20},
	}}
	var res uiRuleResult
	copyPlural(&res, tree)
	if len(res.Findings) != 2 {
		t.Fatalf("expected two copy/plural findings, got %+v", res.Findings)
	}
	for _, f := range res.Findings {
		if f.Rule != "copy/plural" {
			t.Errorf("rule = %q, want copy/plural", f.Rule)
		}
	}
}

// TestUICodeCommentContrast measures the syntax comment colour the Markdown
// preview hands the highlighter against the code block's surface, in both
// palettes. The default light grey was 4.05:1 on the light block.
func TestUICodeCommentContrast(t *testing.T) {
	app, db := openNativeTestApp(t)
	defer func() { _ = db.Close() }()
	for _, dark := range []bool{false, true} {
		app.dark = dark
		applyPalette(dark)
		app.mdTheme = nil
		app.mdThemeBodySize = 0
		app.body = "```go\n// a comment\nfunc f() {}\n```\n"
		app.prepareMarkdownOptions()
		if app.mdTheme == nil || app.mdTheme.CodeColors == nil {
			t.Fatal("markdown theme carries no code colours")
		}
		fg := uiHex(app.mdTheme.CodeColors.Tokens[editor.TokenComment].Color)
		bg := uiOver(uiHex(designTheme().Surface), uiHex(app.mdTheme.CodeBlockBackground))
		ratio, ok := uiContrast(fg, bg)
		if !ok || ratio < 4.5 {
			t.Fatalf("dark=%v: comment %s on %s is %.2f:1, want 4.5:1", dark, fg, bg, ratio)
		}
		t.Logf("dark=%v: comment %s on %s = %.2f:1", dark, fg, bg, ratio)
	}
}

// TestUISelectionContrast measures the primary ink of a chosen row over its
// rest, hover and pressed tints in both palettes. The dark hover tint at 46%
// TestUIBusyRuleNeedsMotion proves the busy rule accepts a moving busy trigger
// and rejects a static one.
func TestUIBusyRuleNeedsMotion(t *testing.T) {
	var res uiRuleResult
	ruleBusy(&res, []uiProbe{{Busy: &uiBusyProbe{Shown: true, Disabled: true, Moved: true}}})
	if len(res.Findings) != 0 {
		t.Fatalf("state/busy rejected a moving busy trigger: %+v", res.Findings)
	}
	res = uiRuleResult{}
	ruleBusy(&res, []uiProbe{{Busy: &uiBusyProbe{Shown: true, Disabled: true, Moved: false}}})
	got := 0
	for _, f := range res.Findings {
		if f.Rule == "state/busy" {
			got++
		}
	}
	if got != 1 {
		t.Fatalf("state/busy accepted a static busy trigger: got %d findings", got)
	}
}

// TestUISettingsRedesignRules proves the new settings invariants: one dialog
// inset and spine, no nested card, a flat chosen section, a fixed footer, and
// one token action row.
func TestUISettingsRedesignRules(t *testing.T) {
	run := func(tree uiTree, rule func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)) []uiFinding {
		var res uiRuleResult
		rule(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	good := uiTree{View: "settings", Width: 1280, Height: 800, Nodes: []uiNode{
		{ID: 1, Role: "dialog", X: 100, Y: 50, W: 785, H: 484, Pad: [4]float32{24, 24, 24, 24}, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5", Radius: 9},
		{ID: 2, Parent: 1, Key: "settings-title", X: 125, Y: 75, W: 711, H: 20},
		{ID: 3, Parent: 1, Key: "settings-body", X: 125, Y: 111, W: 735, H: 320},
		{ID: 4, Parent: 3, Key: "settings-nav", X: 125, Y: 111, W: 184, H: 320, Pad: [4]float32{8, 8, 8, 8}},
		{ID: 5, Parent: 4, Checked: true, X: 133, Y: 119, W: 168, H: 36, Background: "#34423812", Radius: 6},
		{ID: 6, Parent: 3, Key: "settings-fields", Scroll: true, X: 358, Y: 111, W: 504, H: 320},
		{ID: 7, Parent: 6, Key: "settingsCards", X: 358, Y: 111, W: 480, H: 320},
		{ID: 8, Parent: 7, Key: "settings-token", X: 358, Y: 120, W: 480, H: 32, Background: "#F9FAF5", Border: [4]float32{1, 1, 1, 1}, Radius: 6},
		{ID: 9, Parent: 7, Key: "settings-token-copy", X: 358, Y: 160, W: 65, H: 33},
		{ID: 10, Parent: 7, Key: "settings-token-regenerate", X: 431, Y: 160, W: 103, H: 33},
		{ID: 11, Parent: 1, Key: "settings-actions", X: 125, Y: 475, W: 711, H: 33},
		{ID: 13, Parent: 3, X: 125, Y: 454, W: 713, H: 1, Background: "#3442381F"},
	}}
	checks := []struct {
		name string
		run  func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)
	}{
		{"space/settings-inset", ruleSettingsInset},
		{"space/visible-inset", ruleVisibleInset},
		{"border/settings-flat", ruleSettingsFlat},
		{"state/settings-sidebar-flat", ruleSettingsSidebarFlat},
		{"layout/settings-fixed-footer", ruleSettingsFixedFooter},
		{"layout/settings-token-row", ruleSettingsTokenRow},
	}
	for _, ch := range checks {
		if got := run(good, ch.run); len(got) != 0 {
			t.Fatalf("%s rejected the clean settings tree: %+v", ch.name, got)
		}
	}
	badInset := good
	badInset.Nodes = append([]uiNode(nil), good.Nodes...)
	badInset.Nodes[0].Pad[1] = 12
	if got := run(badInset, ruleSettingsInset); len(got) == 0 {
		t.Error("space/settings-inset accepted unequal dialog padding")
	}
	badCard := good
	badCard.Nodes = append([]uiNode(nil), good.Nodes...)
	badCard.Nodes = append(badCard.Nodes, uiNode{ID: 12, Parent: 7, X: 285, Y: 210, W: 480, H: 100, Background: "#E9EEE3", Radius: 6})
	if got := run(badCard, ruleSettingsFlat); len(got) == 0 {
		t.Error("border/settings-flat accepted a filled card")
	}
	badNav := good
	badNav.Nodes = append([]uiNode(nil), good.Nodes...)
	badNav.Nodes[4].Border = [4]float32{1, 1, 1, 1}
	if got := run(badNav, ruleSettingsSidebarFlat); len(got) != 1 {
		t.Error("state/settings-sidebar-flat accepted a bordered chosen row")
	}
	for name, edit := range map[string]func(*uiNode){
		"scrollbar": func(n *uiNode) { n.Scrollbar = true },
		"overflow":  func(n *uiNode) { n.OverflowY = true },
	} {
		badRail := good
		badRail.Nodes = append([]uiNode(nil), good.Nodes...)
		edit(&badRail.Nodes[3])
		if got := run(badRail, ruleSettingsSidebarFlat); len(got) == 0 {
			t.Errorf("state/settings-sidebar-flat accepted sidebar %s", name)
		}
	}
	badFooter := good
	badFooter.Nodes = append([]uiNode(nil), good.Nodes...)
	badFooter.Nodes[10].Parent = 6
	if got := run(badFooter, ruleSettingsFixedFooter); len(got) == 0 {
		t.Error("layout/settings-fixed-footer accepted actions inside the scroll")
	}
	badToken := good
	badToken.Nodes = append([]uiNode(nil), good.Nodes...)
	badToken.Nodes[9].Y = 200
	if got := run(badToken, ruleSettingsTokenRow); len(got) == 0 {
		t.Error("layout/settings-token-row accepted actions on different rows")
	}
}

// TestUINewLayoutRulesFireOnDrift checks the rail choice inset, the settings
// scroll gutter and single-boundary card, the empty-secret placeholder, and
// the scroll-aware dialog card rule.
func TestUINewLayoutRulesFireOnDrift(t *testing.T) {
	run := func(tree uiTree, rule func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)) []uiFinding {
		var res uiRuleResult
		rule(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	rail := uiTree{
		Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Key: "rail:all", X: 10, Y: 10, W: 220, H: 32, Pad: [4]float32{0, 12, 0, 12}, Background: "#34423812"},
			{ID: 2, Key: "rail-item:nb", X: 10, Y: 42, W: 220, H: 32, Pad: [4]float32{0, 12, 0, 12}, Background: "#34423812"},
		},
	}
	if got := run(rail, ruleRailChoiceInset); len(got) != 0 {
		t.Fatalf("space/rail-choice-inset rejected a padded tint: %+v", got)
	}
	rail.Nodes[1].Pad[3] = 8
	if got := run(rail, ruleRailChoiceInset); len(got) != 1 {
		t.Fatalf("space/rail-choice-inset missed a tint padding 8, got %+v", got)
	}

	settings := uiTree{
		Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Role: "dialog", X: 50, Y: 20, W: 530, H: 700, Pad: [4]float32{24, 24, 24, 24}, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5", Radius: 9},
			{ID: 2, Parent: 1, Key: "settings-fields", Scroll: true, X: 75, Y: 60, W: 480 + settingsScrollGutter, H: 560},
			{ID: 3, Parent: 2, Key: "settingsCards", X: 75, Y: 60, W: 480, H: 560},
			{ID: 4, Parent: 3, X: 75, Y: 60, W: 480, H: 120, Pad: [4]float32{8, 8, 8, 8}, Radius: 6, Background: "#E9EEE3"},
			{ID: 5, Key: "settings-dropbox-secret", Label: "Dropbox app secret", X: 83, Y: 68, W: 464, H: 32, Placeholder: true, InkText: "Leave empty to keep the saved secret"},
		},
	}
	checks := []struct {
		name string
		run  func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)
	}{
		{"layout/settings-scroll-gutter", ruleSettingsScrollGutter},
		{"layout/settings-scrollbar-clearance", ruleSettingsScrollbarClearance},
		{"border/nested-surface", ruleBorderNestedSurface},
		{"form/secret-placeholder", ruleSecretPlaceholder},
		{"align/dialog-card", ruleDialogCard},
	}
	for _, ch := range checks {
		if got := run(settings, ch.run); len(got) != 0 {
			t.Fatalf("%s rejected the clean settings tree: %+v", ch.name, got)
		}
	}

	badGutter := settings
	badGutter.Nodes = append([]uiNode(nil), settings.Nodes...)
	badGutter.Nodes[2].W = 492
	badGutter.Nodes[2].X = 83
	if got := run(badGutter, ruleSettingsScrollGutter); len(got) == 0 {
		t.Error("layout/settings-scroll-gutter accepted a column off the scroll start")
	}
	noGutter := settings
	noGutter.Nodes = append([]uiNode(nil), settings.Nodes...)
	noGutter.Nodes[1].W = 480
	if got := run(noGutter, ruleSettingsScrollGutter); len(got) == 0 {
		t.Error("layout/settings-scroll-gutter accepted a scrollbar with no gutter")
	}
	if got := run(noGutter, ruleSettingsScrollbarClearance); len(got) == 0 {
		t.Error("layout/settings-scrollbar-clearance accepted content under the scrollbar lane")
	}
	overBar := settings
	overBar.Nodes = append([]uiNode(nil), settings.Nodes...)
	overBar.Nodes = append(overBar.Nodes, uiNode{ID: 6, Parent: 3, X: 75, Y: 60, W: 500, H: 32})
	if got := run(overBar, ruleSettingsScrollbarClearance); len(got) == 0 {
		t.Error("layout/settings-scrollbar-clearance accepted a child reaching under the bar")
	}
	barInFooter := settings
	barInFooter.Nodes = append([]uiNode(nil), settings.Nodes...)
	barInFooter.Nodes[1].H = 600
	barInFooter.Nodes = append(barInFooter.Nodes, uiNode{ID: 7, Parent: 1, Key: "settings-actions", X: 75, Y: 600, W: 711, H: 33})
	if got := run(barInFooter, ruleSettingsScrollbarClearance); len(got) == 0 {
		t.Error("layout/settings-scrollbar-clearance accepted a bar reaching the fixed footer")
	}
	badSurface := settings
	badSurface.Nodes = append([]uiNode(nil), settings.Nodes...)
	badSurface.Nodes[3].Border = [4]float32{1, 1, 1, 1}
	if got := run(badSurface, ruleBorderNestedSurface); len(got) == 0 {
		t.Error("border/nested-surface accepted a bordered card inside the dialog")
	}
	badSecret := settings
	badSecret.Nodes = append([]uiNode(nil), settings.Nodes...)
	badSecret.Nodes[4].Placeholder = false
	badSecret.Nodes[4].InkText = ""
	if got := run(badSecret, ruleSecretPlaceholder); len(got) == 0 {
		t.Error("form/secret-placeholder accepted an empty secret field without placeholder")
	}
	filledSecret := settings
	filledSecret.Nodes = append([]uiNode(nil), settings.Nodes...)
	filledSecret.Nodes[4].Placeholder = false
	filledSecret.Nodes[4].InkText = "••••"
	if got := run(filledSecret, ruleSecretPlaceholder); len(got) != 0 {
		t.Fatalf("form/secret-placeholder rejected a filled secret: %+v", got)
	}
	badCard := settings
	badCard.Nodes = append([]uiNode(nil), settings.Nodes...)
	badCard.Nodes[3].W = 400
	if got := run(badCard, ruleDialogCard); len(got) == 0 {
		t.Error("align/dialog-card accepted a card that leaves too wide a scroll gutter")
	}
}

// TestUIVisibleInsetRule proves the visible-edge rule reads real content
// boxes: a right-only scroll gutter, a title or footer off the spine, a
// left-aligned reading column in a wider card and a note-list gutter all fail,
// while the same tree with equal edges passes.
func TestUIVisibleInsetRule(t *testing.T) {
	run := func(tree uiTree) []uiFinding {
		var res uiRuleResult
		ruleVisibleInset(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	good := uiTree{View: "synthetic-visible-inset", Width: 1280, Height: 800, Nodes: []uiNode{
		{ID: 1, Key: "settings-title", X: 125, Y: 75, W: 713, H: 28},
		{ID: 2, Parent: 1, Icon: true, X: 125, Y: 80, W: 16, H: 16},
		{ID: 3, Parent: 1, Role: "text", Text: "Settings", X: 149, Y: 80, W: 70, H: 16},
		{ID: 4, Key: "settings-nav", X: 125, Y: 111, W: 184, H: 320, Pad: [4]float32{8, 0, 8, 0}},
		{ID: 5, Parent: 4, Checked: true, X: 125, Y: 119, W: 184, H: 36, Background: "#34423812"},
		{ID: 6, Key: "settings-fields", Scroll: true, X: 358, Y: 111, W: 492, H: 320},
		{ID: 7, Parent: 6, Key: "settingsCards", X: 358, Y: 111, W: 480, H: 320},
		{ID: 8, Parent: 7, Key: "settings-dropbox-key", Role: "textbox", X: 358, Y: 130, W: 480, H: 32, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5"},
		{ID: 9, Key: "settings-actions", X: 125, Y: 445, W: 713, H: 33},
		{ID: 10, Parent: 9, Key: "cancel", Clickable: true, X: 510, Y: 445, W: 70, H: 33, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5"},
		{ID: 11, Parent: 9, Key: "save", Clickable: true, X: 758, Y: 445, W: 80, H: 33, Border: [4]float32{1, 1, 1, 1}, Background: "#344238"},
		{ID: 20, Key: "preview-row", X: 365, Y: 200, W: 858, H: 100},
		{ID: 21, Parent: 20, Key: "preview-measure", X: 444, Y: 200, W: 700, H: 100},
		{ID: 22, Key: "writing", X: 365, Y: 400, W: 858, H: 100},
		{ID: 23, Parent: 22, Key: "body:n1", Role: "textbox", X: 444, Y: 400, W: 700, H: 100, Border: [4]float32{1, 1, 1, 1}, Background: "#F9FAF5"},
		{ID: 30, Key: "note-list", Role: "list", X: 21, Y: 100, W: 858, H: 300, Pad: [4]float32{4, 12, 4, 12}},
		{ID: 31, Parent: 30, Key: "note-a", X: 33, Y: 104, W: 834, H: 36, Background: "#34423812"},
	}}
	if got := run(good); len(got) != 0 {
		t.Fatalf("space/visible-inset rejected visibly symmetric edges: %+v", got)
	}
	cases := []struct {
		name string
		edit func([]uiNode)
	}{
		{"scroll gutter", func(ns []uiNode) { ns[6].W, ns[7].W = 464, 464 }},
		{"scroll content starts late", func(ns []uiNode) { ns[6].X, ns[7].X, ns[8].X = 366, 366, 366 }},
		{"title off spine", func(ns []uiNode) { ns[1].X, ns[2].X = 129, 153 }},
		{"footer off spine", func(ns []uiNode) { ns[10].X = 754 }},
		{"preview left aligned", func(ns []uiNode) { ns[12].X = 365 }},
		{"writing left aligned", func(ns []uiNode) { ns[14].X = 365 }},
		{"note-list gutter", func(ns []uiNode) { ns[16].W = 820 }},
	}
	for _, tc := range cases {
		nodes := append([]uiNode(nil), good.Nodes...)
		tc.edit(nodes)
		tree := good
		tree.Nodes = nodes
		if got := run(tree); len(got) == 0 {
			t.Errorf("space/visible-inset did not fail on %s", tc.name)
		}
	}
}

// TestUIPolishRulesFireOnDrift proves the rules added for the live polish
// round catch every regression they exist for: a hidden welcome card, a drawer
// over the top bar, a rail divider, an outlined control, repeated settings
// copy and a tooltip that repeats visible text.
func TestUIPolishRulesFireOnDrift(t *testing.T) {
	run := func(tree uiTree, fn func(*uiRuleResult, uiTree, map[uint64]int, map[uint64][]int)) []uiFinding {
		var res uiRuleResult
		fn(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	tree := func(view string, nodes ...uiNode) uiTree {
		return uiTree{View: view, Size: "1280x800", Theme: "light", Width: 1280, Height: 800, Nodes: nodes}
	}

	// layout/onboarding-visible
	welcome := tree("welcome-card", uiNode{ID: 1, Key: "welcome", Text: "Welcome to Joplin Lite", X: 100, Y: 100, W: 300, H: 24})
	if got := run(welcome, ruleOnboardingVisible); len(got) != 0 {
		t.Errorf("onboarding rule rejected a visible card: %v", got)
	}
	welcome.Nodes[0].Hidden = true
	if got := run(welcome, ruleOnboardingVisible); len(got) != 1 {
		t.Errorf("onboarding rule missed a hidden welcome card: %d", len(got))
	}

	// layout/rail-drawer
	drawer := tree("rail-open",
		uiNode{ID: 1, Key: "rail-drawer-scrim", X: 0, Y: 52, W: 640, H: 668},
		uiNode{ID: 2, Key: "rail-drawer-panel", X: 0, Y: 52, W: 640, H: 668},
		uiNode{ID: 3, Key: "rail-drawer", X: 8, Y: 60, W: 220, H: 652},
	)
	if got := run(drawer, ruleRailDrawer); len(got) != 0 {
		t.Errorf("drawer rule rejected a top-bar-clear drawer: %v", got)
	}
	drawer.Nodes[2].Y = 0
	if got := run(drawer, ruleRailDrawer); len(got) == 0 {
		t.Error("drawer rule missed a drawer at the window top")
	}

	// border/rail-section
	rail := tree("rail",
		uiNode{ID: 1, Key: "rail-body"},
		uiNode{ID: 2, Parent: 1, Key: "divider", X: 12, Y: 200, W: 200, H: 1, Background: "#DCE3D6"},
	)
	if got := run(rail, ruleRailSection); len(got) != 1 {
		t.Errorf("rail section rule missed a drawn divider: %d", len(got))
	}
	rail.Nodes[1].H = 12
	if got := run(rail, ruleRailSection); len(got) != 0 {
		t.Errorf("rail section rule rejected spacing: %v", got)
	}

	// effect/control-face
	face := uiShadow{Y: 0.5, Blur: 1.5, Colour: "#0F1D1421"}
	control := tree("settings", uiNode{ID: 1, Key: "settings-folder", Background: "#FCFCF8", Shadows: []uiShadow{face}})
	if got := run(control, ruleControlFace); len(got) != 0 {
		t.Errorf("control face rule rejected a soft face: %v", got)
	}
	control.Nodes[0].BorderColour = "#748569"
	if got := run(control, ruleControlFace); len(got) == 0 {
		t.Error("control face rule missed an outlined control")
	}
	control.Nodes[0].BorderColour = ""
	control.Nodes[0].Shadows = nil
	if got := run(control, ruleControlFace); len(got) == 0 {
		t.Error("control face rule missed a control without face shadow")
	}

	// copy/settings-duplicate
	copyTree := tree("settings",
		uiNode{ID: 1, Key: "settings-fields"},
		uiNode{ID: 2, Parent: 1, Role: "text", Text: "Repeated helper sentence.", FontSize: 12},
		uiNode{ID: 3, Parent: 1, Role: "text", Text: "Repeated helper sentence.", FontSize: 12},
	)
	if got := run(copyTree, ruleSettingsDuplicateCopy); len(got) != 1 {
		t.Errorf("duplicate copy rule missed repeated text: %d", len(got))
	}
	copyTree.Nodes[2].Text = "Different helper sentence."
	if got := run(copyTree, ruleSettingsDuplicateCopy); len(got) != 0 {
		t.Errorf("duplicate copy rule rejected unique text: %v", got)
	}

	// copy/tooltip-repeats
	tip := tree("list", uiNode{ID: 1, Role: "text", Text: "Release notes", Tooltip: "Release notes"})
	if got := run(tip, ruleTooltipRepeats); len(got) != 1 {
		t.Errorf("tooltip rule missed a repeating tooltip: %d", len(got))
	}
	tip.Nodes[0].Truncated = true
	if got := run(tip, ruleTooltipRepeats); len(got) != 0 {
		t.Errorf("tooltip rule rejected a truncated label: %v", got)
	}
}

// TestUISettingsQuietCopyRule proves the Settings footer and General identity
// reject redundant labels or helper copy, and accept the quiet version.
func TestUISettingsQuietCopyRule(t *testing.T) {
	good := uiTree{View: "settings", Size: "1280x800", Theme: "light", Nodes: []uiNode{
		{ID: 1, Key: "settings-actions"},
		{ID: 2, Parent: 1, Role: "text", Text: "Local only", FontSize: 12},
		{ID: 3, Parent: 1, Role: "button", Label: "Save settings", Text: "Save", FontSize: 13},
		{ID: 4, Key: "settings-identity"},
		{ID: 5, Parent: 4, Role: "text", Text: "Joplin Lite", FontSize: 13},
		{ID: 6, Parent: 4, Key: "settings-identity-version", Role: "text", Text: "0.9.0", FontSize: 12},
		{ID: 7, Parent: 4, Key: "settings-identity-state", Role: "text", Text: "Sync off · E2EE off", FontSize: 12},
	}}
	run := func(tr uiTree) []uiFinding {
		var res uiRuleResult
		ruleSettingsQuietCopy(&res, tr, uiIndex(tr.Nodes), uiKids(tr.Nodes))
		return res.Findings
	}
	if got := run(good); len(got) != 0 {
		t.Fatalf("quiet copy rule rejected the quiet settings: %+v", got)
	}
	bad := good
	bad.Nodes = append(append([]uiNode{}, good.Nodes...),
		uiNode{ID: 8, Parent: 1, Role: "text", Text: "Connection", FontSize: 12},
		uiNode{ID: 9, Parent: 1, Role: "text", Text: "Nothing leaves this device.", FontSize: 12},
		uiNode{ID: 10, Parent: 4, Role: "text", Text: "Your notes, your device.", FontSize: 12},
	)
	got := run(bad)
	if len(got) != 3 {
		t.Fatalf("quiet copy rule missed redundant footer/identity copy: %+v", got)
	}
	for _, f := range got {
		if f.Rule != "copy/settings-quiet" {
			t.Errorf("rule = %q, want copy/settings-quiet", f.Rule)
		}
	}
	missing := uiTree{View: "settings", Size: "1280x800", Theme: "light", Nodes: []uiNode{
		{ID: 1, Key: "settings-identity"},
		{ID: 2, Parent: 1, Role: "text", Text: "Joplin Lite", FontSize: 13},
	}}
	if got := run(missing); len(got) == 0 {
		t.Error("quiet copy rule accepted an incomplete identity block")
	}
}

// alpha dropped the title to 4.01:1; the 30/40/36% rest/hover/pressed tints
// keep hover at 4.68:1 and pressed at 5.18:1, with press darker than hover.
func TestUISelectionContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		applyPalette(dark)
		paperHex := uiHex(paper)
		inkHex := uiHex(inkNavy)
		for _, c := range []struct {
			name string
			col  ui.Color
		}{
			{"rest", selectionFill},
			{"hover", selectionFillHover},
			{"pressed", selectionFillPressed},
		} {
			bg := uiOver(paperHex, uiHex(c.col))
			ratio, ok := uiContrast(inkHex, bg)
			if !ok || ratio < 4.5 {
				t.Fatalf("dark=%v %s: ink %s on %s is %.2f:1, want 4.5:1", dark, c.name, inkHex, bg, ratio)
			}
			t.Logf("dark=%v %s: ink=%.2f:1", dark, c.name, ratio)
		}
	}
	applyPalette(false)
}

// TestUIErrorInkAndHighlightRules proves the quiet error pair clears 7:1 on
// its banner surface and the window base in both themes, and a search match
// run keeps 4.5:1 on its own tint while a low-contrast run fails.
func TestUIErrorInkAndHighlightRules(t *testing.T) {
	tokens := uiTokens{Errors: map[string]uiErrorTokens{
		"light": {Ink: "#8A231E", Surface: "#F6E8E4", Base: "#DEE6D8"},
		"dark":  {Ink: "#FFB3AD", Surface: "#3B2927", Base: "#101410"},
	}}
	var res uiRuleResult
	ruleErrorInk(&res, tokens)
	if len(res.Findings) != 0 {
		t.Fatalf("contrast/error-ink rejected the shipping pair: %+v", res.Findings)
	}
	bad := tokens
	bad.Errors = map[string]uiErrorTokens{
		"light": tokens.Errors["light"],
		"dark":  {Ink: "#AFBAA5", Surface: "#3B2927", Base: "#101410"},
	}
	res = uiRuleResult{}
	ruleErrorInk(&res, bad)
	if len(res.Findings) == 0 || res.Findings[0].Rule != "contrast/error-ink" {
		t.Fatalf("contrast/error-ink accepted secondary ink on the error surface: %+v", res.Findings)
	}

	node := uiNode{ID: 1, Key: "note-title", Role: "text", Text: "the note", Colour: "#344238", X: 10, Y: 10, W: 200, H: 24,
		Spans: []uiSpan{{Text: "the", Colour: "#344238", Background: "#566C4A3D"}}}
	tree := uiTree{Width: 400, Height: 200, Nodes: []uiNode{node}}
	res = uiRuleResult{}
	ruleSearchHighlight(&res, tree, nil, nil)
	if len(res.Findings) != 0 {
		t.Fatalf("contrast/search-highlight rejected primary ink on the tint: %+v", res.Findings)
	}
	tree.Nodes[0].Spans[0].Colour = ""
	tree.Nodes[0].Colour = "#566450"
	res = uiRuleResult{}
	ruleSearchHighlight(&res, tree, nil, nil)
	if len(res.Findings) == 0 || res.Findings[0].Rule != "contrast/search-highlight" {
		t.Fatalf("contrast/search-highlight accepted secondary ink on the tint: %+v", res.Findings)
	}
}

// TestUISurfacePaddingRule proves the audited surface padding table passes a
// clean frame and fails a drift on each surface it covers.
func TestUISurfacePaddingRule(t *testing.T) {
	good := uiTree{
		View: "synthetic-surface-padding", Size: "1280x800", Theme: "light", Width: 1280, Height: 800,
		Nodes: []uiNode{
			{ID: 1, Key: "editor-pane", X: 0, Y: 0, W: 400, H: 300, Pad: [4]float32{24, 24, 24, 24}},
			{ID: 2, Parent: 1, Key: "editor-meta-bar", X: 24, Y: 24, W: 300, H: 28},
			{ID: 3, Parent: 1, Key: "title-field", X: 24, Y: 100, W: 300, H: 32},
			{ID: 4, Parent: 1, Key: "preview-measure", X: 24, Y: 180, W: 300, H: 80},
			{ID: 5, Parent: 1, Key: "body:abc", X: 24, Y: 220, W: 300, H: 60},
			{ID: 7, Key: "note-list", Role: "list", X: 0, Y: 400, W: 300, H: 100, Pad: [4]float32{4, 12, 4, 12}},
			{ID: 70, Parent: 7, Key: "note-a", X: 12, Y: 404, W: 276, H: 36},
			{ID: 8, Parent: 70, Key: "note-a", X: 12, Y: 404, W: 276, H: 36, Pad: [4]float32{0, 12, 0, 12}, Radius: 8},
			{ID: 9, Key: "rail:all", X: 0, Y: 600, W: 200, H: 32, Pad: [4]float32{0, 12, 0, 12}, Radius: 8},
			{ID: 10, Key: "search-field", X: 0, Y: 650, W: 300, H: 34},
			{ID: 11, Parent: 10, Key: "search-row", X: 0, Y: 650, W: 300, H: 34, Pad: [4]float32{0, 12, 0, 12}},
			{ID: 12, Parent: 11, Key: "search", X: 24, Y: 655, W: 200, H: 23, Pad: [4]float32{4, 4, 4, 4}},
			{ID: 13, Parent: 11, Key: "search-kbd", X: 250, Y: 657, W: 36, H: 20, Pad: [4]float32{0, 8, 0, 8}},
			{ID: 20, Key: "settings-body", X: 0, Y: 0, W: 480, H: 172},
			{ID: 21, Parent: 20, Key: "settings-general", X: 0, Y: 0, W: 480, H: 172, Pad: [4]float32{4, 0, 4, 0}},
			{ID: 22, Parent: 21, Key: "settingsCards", X: 0, Y: 0, W: 480, H: 172},
			{ID: 23, Parent: 22, Key: "settings-identity", X: 0, Y: 128, W: 480, H: 40},
			{ID: 24, Key: "settings-nav", X: 0, Y: 0, W: 184, H: 172, Pad: [4]float32{8, 8, 8, 8}},
			{ID: 25, Key: "settings-fields", X: 0, Y: 0, W: 492, H: 172},
			{ID: 26, Parent: 25, Key: "settings-e2ee", X: 0, Y: 20, W: 480, H: 33, Pad: [4]float32{8, 12, 8, 12}},
			{ID: 27, Parent: 25, Key: "settings-token-copy", X: 0, Y: 60, W: 65, H: 33, Pad: [4]float32{8, 16, 8, 16}},
			{ID: 28, Parent: 25, Key: "settings-token-regenerate", X: 70, Y: 60, W: 100, H: 33, Pad: [4]float32{8, 16, 8, 16}},
			{ID: 30, Key: "menu-panel", Overlay: true, X: 800, Y: 0, W: 200, H: 140, Pad: [4]float32{8, 8, 8, 8}},
			{ID: 31, Parent: 30, Key: "menu-heading", X: 808, Y: 8, W: 184, H: 30, Pad: [4]float32{8, 8, 8, 8}},
			{ID: 32, Parent: 30, Key: "sort:newest", X: 808, Y: 42, W: 184, H: 36, Pad: [4]float32{8, 8, 8, 8}, Clickable: true},
			{ID: 40, Role: "dialog", Overlay: true, X: 375, Y: 190, W: 530, H: 419, Pad: [4]float32{24, 24, 24, 24}},
			{ID: 41, Parent: 40, Key: "palette-search-box", X: 399, Y: 214, W: 482, H: 40, Pad: [4]float32{8, 8, 8, 8}},
			{ID: 42, Parent: 41, Key: "palette-input", X: 407, Y: 222, W: 466, H: 23, Pad: [4]float32{4, 4, 4, 4}},
			{ID: 43, Key: "palette:a", X: 399, Y: 270, W: 480, H: 36, Pad: [4]float32{8, 8, 8, 8}, Clickable: true},
		},
	}
	run := func(tree uiTree) []uiFinding {
		var res uiRuleResult
		ruleSurfacePadding(&res, tree, uiIndex(tree.Nodes), uiKids(tree.Nodes))
		return res.Findings
	}
	if got := run(good); len(got) != 0 {
		t.Fatalf("space/surface-padding should pass the audited tree, got %+v", got)
	}
	cases := []struct {
		name string
		edit func(*uiTree)
	}{
		{"note card top inset", func(tr *uiTree) { tr.Nodes[0].Pad[0] = 8 }},
		{"writing body top inset", func(tr *uiTree) { tr.Nodes[4].Pad[0] = 48 }},
		{"reading spine", func(tr *uiTree) { tr.Nodes[3].X = 32 }},
		{"note row inset", func(tr *uiTree) { tr.Nodes[7].Pad[0] = 4 }},
		{"note row radius", func(tr *uiTree) { tr.Nodes[7].Radius = 6 }},
		{"rail row inset", func(tr *uiTree) { tr.Nodes[8].Pad[1] = 10 }},
		{"search row inset", func(tr *uiTree) { tr.Nodes[10].Pad[0] = 4 }},
		{"search input inset", func(tr *uiTree) { tr.Nodes[11].Pad[1] = 8 }},
		{"menu heading inset", func(tr *uiTree) { tr.Nodes[23].Pad[1] = 4 }},
		{"menu row inset", func(tr *uiTree) { tr.Nodes[24].Pad[1] = 12 }},
		{"palette dialog inset", func(tr *uiTree) { tr.Nodes[25].Pad[2] = 23 }},
		{"palette search box inset", func(tr *uiTree) { tr.Nodes[26].Pad[1] = 4 }},
		{"settings page inset", func(tr *uiTree) { tr.Nodes[14].Pad = [4]float32{0, 0, 0, 0} }},
		{"settings field inset", func(tr *uiTree) { tr.Nodes[19].Pad[1] = 10 }},
		{"settings identity anchor", func(tr *uiTree) { tr.Nodes[16].Y = 120 }},
	}
	for _, tc := range cases {
		tr := good
		tr.Nodes = append([]uiNode(nil), good.Nodes...)
		tc.edit(&tr)
		got := run(tr)
		fired := false
		for _, f := range got {
			if f.Rule == "space/surface-padding" {
				fired = true
				break
			}
		}
		if !fired {
			t.Errorf("space/surface-padding did not fail on %s", tc.name)
		}
	}
}
