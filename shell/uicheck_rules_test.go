//go:build uicheck

package main

import "testing"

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
		},
	}
	tokens := uiTokens{Sizes: []float32{12, 13, 17, 24, 36}, Motion: []float64{110, 160}}
	res := runUIRules([]uiTree{tree}, tokens)
	want := map[string]bool{
		"grid/4px":               false,
		"space/padding-symmetry": false,
		"layout/overlap":         false,
		"target/macos-min":       false,
		"target/cursor":          false,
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

func uiSeverityOf(rule string) string {
	for _, r := range uiRules {
		if r.ID == rule {
			return r.Severity
		}
	}
	return ""
}
