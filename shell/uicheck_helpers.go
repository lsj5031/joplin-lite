//go:build uicheck

package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Helpers the rules share: colour maths, the tree's shape and the name a
// finding gives a node.

// uiRGBA parses #RRGGBB or #RRGGBBAA. ok is false for an empty or unknown
// value, which a rule treats as "no colour painted".
func uiRGBA(s string) (r, g, b, a uint8, ok bool) {
	s = strings.TrimSpace(s)
	if len(s) != 7 && len(s) != 9 {
		return 0, 0, 0, 0, false
	}
	if s[0] != '#' {
		return 0, 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	if len(s) == 7 {
		return uint8(v >> 16), uint8(v >> 8), uint8(v), 255, true
	}
	return uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// uiSameRGB reports whether two colours have the same RGB channels.
func uiSameRGB(a, b string) bool {
	ar, ag, ab, _, aok := uiRGBA(a)
	br, bg, bb, _, bok := uiRGBA(b)
	return aok && bok && ar == br && ag == bg && ab == bb
}

// uiLuminance is WCAG 2.2's relative luminance of a colour over white.
func uiLuminance(r, g, b uint8) float64 {
	lin := func(v uint8) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// uiContrast is the WCAG contrast ratio of two colours. A translucent
// foreground is composited over the background first. ok is false when either
// colour is unknown.
func uiContrast(fg, bg string) (ratio float64, ok bool) {
	fr, fg2, fb, fa, fok := uiRGBA(fg)
	br, bg2, bb, ba, bok := uiRGBA(bg)
	if !fok || !bok {
		return 0, false
	}
	if fa < 255 {
		alpha := float64(fa) / 255
		fr = uint8(float64(fr)*alpha + float64(br)*(1-alpha))
		fg2 = uint8(float64(fg2)*alpha + float64(bg2)*(1-alpha))
		fb = uint8(float64(fb)*alpha + float64(bb)*(1-alpha))
	}
	if ba < 255 {
		// A translucent background sits on the window base; treat it as
		// opaque over white so the ratio is not overstated.
		alpha := float64(ba) / 255
		br = uint8(float64(br)*alpha + 255*(1-alpha))
		bg2 = uint8(float64(bg2)*alpha + 255*(1-alpha))
		bb = uint8(float64(bb)*alpha + 255*(1-alpha))
	}
	l1, l2 := uiLuminance(fr, fg2, fb), uiLuminance(br, bg2, bb)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05), true
}

// uiIndex maps a node id to its place in the tree.
func uiIndex(nodes []uiNode) map[uint64]int {
	m := make(map[uint64]int, len(nodes))
	for i, n := range nodes {
		m[n.ID] = i
	}
	return m
}

// uiChildren returns the places of a node's children.
func uiChildren(nodes []uiNode, parent uint64) []int {
	var out []int
	for i, n := range nodes {
		if n.Parent == parent {
			out = append(out, i)
		}
	}
	return out
}

// uiBackground is the opaque colour painted behind a node: every background
// on its chain of parents composited onto the one below it, over the window's
// base when none is painted. A translucent panel over a dark one is measured
// as the colour a person sees, not as the panel alone over white.
func uiBackground(nodes []uiNode, idx map[uint64]int, i int) string {
	var layers []string
	for n := nodes[i]; ; {
		if n.Background != "" {
			layers = append(layers, n.Background)
		}
		p, ok := idx[n.Parent]
		if !ok || p == i {
			break
		}
		i = p
		n = nodes[p]
	}
	out := "#FFFFFF"
	for k := len(layers) - 1; k >= 0; k-- {
		out = uiOver(out, layers[k])
	}
	return out
}

// uiOver composites fg over bg, in the #RRGGBB form the rules compare.
func uiOver(bg, fg string) string {
	br, bgc, bb, _, bok := uiRGBA(bg)
	fr, fgc, fb, fa, fok := uiRGBA(fg)
	if !bok || !fok {
		return bg
	}
	a := float64(fa) / 255
	r := uint8(float64(fr)*a + float64(br)*(1-a))
	g := uint8(float64(fgc)*a + float64(bgc)*(1-a))
	b := uint8(float64(fb)*a + float64(bb)*(1-a))
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// uiName is how a finding names a node: its key, else its role and the start
// of its text.
func uiName(n uiNode) string {
	if n.Key != "" {
		return n.Key
	}
	text := strings.TrimSpace(n.Text)
	if text == "" {
		text = strings.TrimSpace(n.Label)
	}
	if text != "" {
		if r := []rune(text); len(r) > 32 {
			text = string(r[:32]) + "…"
		}
		return fmt.Sprintf("%s %q", n.Role, text)
	}
	return fmt.Sprintf("%s#%d", n.Role, n.ID)
}

// uiHovered reports whether the node with this key is under the pointer.
func uiHovered(nodes []uiNode, key string) bool {
	for _, n := range nodes {
		if n.Key == key && n.Hovered {
			return true
		}
	}
	return false
}

// uiOnScreen reports whether a node's box lies inside every scroll container
// above it: a row scrolled past its list's edge is in the tree but the pointer
// cannot reach it, so a hover probe on it would measure nothing and mean
// nothing.
func uiOnScreen(nodes []uiNode, idx map[uint64]int, i int) bool {
	n := nodes[i]
	for p, ok := idx[n.Parent]; ok && p != i; {
		a := nodes[p]
		if a.Scroll || a.ID == n.ID {
			if n.Y < a.Y-0.5 || n.Y+n.H > a.Y+a.H+0.5 || n.X < a.X-0.5 || n.X+n.W > a.X+a.W+0.5 {
				return false
			}
		}
		next, ok := idx[a.Parent]
		if !ok || next == p {
			break
		}
		p = next
	}
	return true
}

// uiText reports whether a node paints text.
func uiText(n uiNode) bool { return strings.TrimSpace(n.Text) != "" }

// uiShown reports whether a node is in the frame at all.
func uiShown(n uiNode) bool { return !n.Invisible && !n.Hidden }

// uiMod4 reports whether v sits on the 4px grid.
func uiMod4(v float32) bool { return math.Abs(float64(v)-math.Round(float64(v)/4)*4) < 0.01 }

// uiNear reports whether two values are within d of each other.
func uiNear(a, b, d float32) bool { return math.Abs(float64(a-b)) <= float64(d) }

// uiAdd appends a finding with the rule's own severity.
func uiAdd(res *uiRuleResult, t uiTree, rule, node, measured, threshold string) {
	sev := "W"
	for _, r := range uiRules {
		if r.ID == rule {
			sev = r.Severity
			break
		}
	}
	res.Findings = append(res.Findings, uiFinding{
		Rule: rule, Severity: sev, View: t.View, Size: t.Size, Theme: t.Theme,
		Node: node, Measured: measured, Threshold: threshold,
	})
}

// uiUnmeasured marks a rule the harness cannot measure, with one line on what
// is missing.
func uiUnmeasured(res *uiRuleResult, rule, reason string) {
	if res.Unmeasured == nil {
		res.Unmeasured = map[string]string{}
	}
	res.Unmeasured[rule] = reason
}

// uiFmt formats a float for the report without trailing zeros.
func uiFmt(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) }
