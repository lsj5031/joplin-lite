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
				X: 10, Y: 10, W: 400, H: 200, Pad: [4]float32{6, 8, 9, 8}},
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
	if len(tokens.Elevations["light"]) != 2 || len(tokens.Elevations["dark"]) != 2 {
		t.Fatalf("want two elevation levels per theme, got %+v", tokens.Elevations)
	}
	raised, floating := tokens.Elevations["light"][0], tokens.Elevations["light"][1]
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
