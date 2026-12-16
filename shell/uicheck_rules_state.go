//go:build uicheck

package main

import (
	"fmt"
	"sort"
	"strings"
)

// The rules of the state, motion and feedback groups that need more than one
// frame: a focus walk, a hover and press walk, a dialog with a press behind
// it, a slow backend, a restart, and the scrollbar a scroll area paints when
// hovered. The live probes in uicheck_live_test.go capture the frames; the
// rules here read them the way the other rules read a tree.

func uiProbeTree(p uiProbe) uiTree {
	return uiTree{View: p.View, Size: p.Size, Theme: p.Theme, Width: 1280, Height: 800}
}

// space/section-rhythm: every section heading in one view has the same space
// above it. Only headings that have content above them count: the first
// heading of a card sets the card, it does not follow anything.
func ruleSectionRhythm(res *uiRuleResult, trees []uiTree) {
	for _, t := range trees {
		kids := uiKids(t.Nodes)
		idx := uiIndex(t.Nodes)
		var gaps []float32
		for i, n := range t.Nodes {
			if n.Role != "heading" || !uiShown(n) {
				continue
			}
			p, ok := idx[n.Parent]
			if !ok || p == i {
				continue
			}
			prev := float32(0)
			found := false
			for _, c := range kids[t.Nodes[p].ID] {
				s := t.Nodes[c]
				if s.ID == n.ID || !uiShown(s) {
					continue
				}
				if s.Y+s.H <= n.Y+0.5 && s.Y+s.H > prev {
					prev, found = s.Y+s.H, true
				}
			}
			if !found {
				continue
			}
			gap := n.Y - prev
			if gap < 0 {
				gap = 0
			}
			gaps = append(gaps, gap)
		}
		if len(gaps) < 2 {
			continue
		}
		lo, hi := gaps[0], gaps[0]
		for _, g := range gaps {
			if g < lo {
				lo = g
			}
			if g > hi {
				hi = g
			}
		}
		if hi-lo >= 1 {
			uiAdd(res, t, "space/section-rhythm", "section headings",
				fmt.Sprintf("space above is %s and %s", uiFmt(lo), uiFmt(hi)),
				"two different values in one view")
		}
	}
}

// color/theme-parity: every token key the light palette sets, the dark one
// sets too, and the other way round.
func ruleThemeParity(res *uiRuleResult, tokens uiTokens) {
	if tokens.Light == nil || tokens.Dark == nil {
		uiUnmeasured(res, "color/theme-parity", "the token list carries both palettes as one list without their keys")
		return
	}
	tree := uiTree{View: "tokens", Size: "-", Theme: "-"}
	seen := map[string]bool{}
	var keys []string
	for k := range tokens.Light {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range tokens.Dark {
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		_, l := tokens.Light[k]
		_, d := tokens.Dark[k]
		if l == d {
			continue
		}
		where := "only in the dark palette"
		if l {
			where = "only in the light palette"
		}
		uiAdd(res, tree, "color/theme-parity", k, where, "a missing key")
	}
}

// layout/scrollbar: a scroll area paints a bar only when its content is
// larger than its box. The probe hovers each scroll container; the static
// trees add any bar that is already painted.
// scroll/paged-no-button: the paged note list never shows a Load more button
// or a loading row. The live probe below checks the append itself; this rule
// keeps the static paged state honest in every sweep, including --fast.
func rulePagedNoButton(res *uiRuleResult, trees []uiTree) {
	for _, t := range trees {
		idx := uiIndex(t.Nodes)
		for _, n := range t.Nodes {
			if !uiShown(n) {
				continue
			}
			if !uiAncestorKey(t, idx, n, "note-list") && n.Key != "note-list" {
				continue
			}
			text := strings.ToLower(n.Text + " " + n.Label)
			if strings.Contains(text, "load more") || strings.Contains(text, "loading") {
				uiAdd(res, t, "scroll/paged-no-button", uiName(n),
					fmt.Sprintf("%q in the note list", strings.TrimSpace(n.Text+" "+n.Label)),
					"no button or loading row")
			}
		}
	}
}

// scroll/paged-live: the live append probe preloads about two screens early,
// shows no button or loading row, keeps the top row anchored and never shrinks
// the scroll extent.
func rulePagedLive(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Scroll == nil {
			continue
		}
		if !p.Scroll.Early {
			uiAdd(res, uiProbeTree(p), "scroll/paged-live", "note-list",
				"preload starts later than two screens", "about two screens before the end")
		}
		if !p.Scroll.NoButton {
			uiAdd(res, uiProbeTree(p), "scroll/paged-live", "note-list",
				"a Load more button or loading row appeared", "no button or loading row")
		}
		if !p.Scroll.Anchor {
			uiAdd(res, uiProbeTree(p), "scroll/paged-live", "note-list",
				"the top row moved when the page appended", "the top row stays anchored")
		}
		if !p.Scroll.Extent {
			uiAdd(res, uiProbeTree(p), "scroll/paged-live", "note-list",
				"the scroll extent shrank or did not grow on append", "the extent only grows")
		}
	}
}

// scroll/edge-fade: the reading and writing note views show a top fade only
// when scrolled below the top, and a bottom fade only when more content is
// below the visible area. A fade on an edge that cannot scroll is a failure.
func ruleEdgeFade(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Edge == nil {
			continue
		}
		for _, c := range p.Edge.Cases {
			name := c.Theme + " " + c.Mode + " " + c.Position
			if c.Top && !c.CanTop {
				uiAdd(res, uiProbeTree(p), "scroll/edge-fade", name,
					"top fade shown at the top", "no top fade when there is nothing above")
			}
			if c.Bottom && !c.CanBottom {
				uiAdd(res, uiProbeTree(p), "scroll/edge-fade", name,
					"bottom fade shown at the end", "no bottom fade when there is nothing below")
			}
			if c.CanTop && !c.Top {
				uiAdd(res, uiProbeTree(p), "scroll/edge-fade", name,
					"top fade missing with content above", "show the top fade while scrolled down")
			}
			if c.CanBottom && !c.Bottom {
				uiAdd(res, uiProbeTree(p), "scroll/edge-fade", name,
					"bottom fade missing with content below", "show the bottom fade while more continues")
			}
		}
	}
}

func ruleScrollbar(res *uiRuleResult, trees []uiTree, probes []uiProbe) {
	for _, p := range probes {
		for _, b := range p.Bars {
			if b.Shown && !b.Overflow {
				uiAdd(res, uiProbeTree(p), "layout/scrollbar", b.Name,
					"bar painted with nothing to scroll", "it appears with nothing to scroll")
			}
		}
	}
	for _, t := range trees {
		for _, n := range t.Nodes {
			if !uiShown(n) || !n.Scrollbar || n.Overflow {
				continue
			}
			uiAdd(res, t, "layout/scrollbar", uiName(n),
				"bar painted with nothing to scroll", "it appears with nothing to scroll")
		}
	}
}

// state/focus-visible: the keyboard focus always paints a ring, and a Tab
// never drops it while there is something left to focus.
func ruleFocusVisible(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		for _, f := range p.Focus {
			if !f.Ring {
				uiAdd(res, uiProbeTree(p), "state/focus-visible", f.Name,
					fmt.Sprintf("%s focused with no ring", f.Role), "focus paints nothing")
			}
		}
		if p.FocusLost {
			uiAdd(res, uiProbeTree(p), "state/focus-visible", "focus",
				fmt.Sprintf("lost after %d stops", len(p.Focus)), "focus paints nothing")
		}
	}
}

// state/interactive-full: every control shows a hover look and a pressed
// look. A control that looks the same at rest and under the pointer has no
// hover state; one that looks the same hovered and pressed has no press.
func ruleInteractiveFull(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		for _, h := range p.Hover {
			if h.Rest == "" || h.Hover == "" || h.Press == "" {
				continue
			}
			switch {
			case !h.Hovered:
				uiAdd(res, uiProbeTree(p), "state/interactive-full", h.Name,
					fmt.Sprintf("%s under the pointer does not report hover", h.Role), "any missing")
			case h.Rest == h.Hover:
				uiAdd(res, uiProbeTree(p), "state/interactive-full", h.Name,
					fmt.Sprintf("%s hover paints the rest frame (%s)", h.Role, h.Rest), "any missing")
			case !h.Pressed:
				uiAdd(res, uiProbeTree(p), "state/interactive-full", h.Name,
					fmt.Sprintf("%s under a press does not report press", h.Role), "any missing")
			case h.Hover == h.Press:
				uiAdd(res, uiProbeTree(p), "state/interactive-full", h.Name,
					fmt.Sprintf("%s press paints the hover frame (%s)", h.Role, h.Hover), "any missing")
			}
		}
	}
}

// color/state-distinct: rest, hover and pressed never paint the same pixels.
func ruleStateDistinct(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		for _, h := range p.Hover {
			if h.Rest == "" || h.Hover == "" || h.Press == "" {
				continue
			}
			if h.Rest == h.Hover {
				uiAdd(res, uiProbeTree(p), "color/state-distinct", h.Name,
					"rest and hover paint "+h.Rest, "two states paint the same pixels")
			}
			if h.Rest == h.Press {
				uiAdd(res, uiProbeTree(p), "color/state-distinct", h.Name,
					"rest and press paint "+h.Rest, "two states paint the same pixels")
			}
			if h.Hover == h.Press {
				uiAdd(res, uiProbeTree(p), "color/state-distinct", h.Name,
					"hover and press paint "+h.Hover, "two states paint the same pixels")
			}
		}
	}
}

// motion/no-shift: hovering or pressing a control does not move the layout.
func ruleNoShift(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		for _, h := range p.Hover {
			if h.Shift >= 1 {
				uiAdd(res, uiProbeTree(p), "motion/no-shift", h.Name,
					fmt.Sprintf("layout moves %s DIPs", uiFmt(h.Shift)), "layout jumps")
			}
		}
	}
}

// feedback/action-ack: 100ms after a committed action, the screen shows it.
func ruleActionAck(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Ack == nil {
			continue
		}
		if !p.Ack.Changed {
			uiAdd(res, uiProbeTree(p), "feedback/action-ack", p.Ack.Action,
				"nothing changes 100ms after the press", "nothing changes")
		}
	}
}

// state/busy: while sync runs, something says so and a control that starts
// work goes quiet.
func ruleBusy(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Busy == nil {
			continue
		}
		if !p.Busy.Shown {
			uiAdd(res, uiProbeTree(p), "state/busy", "sync footer",
				"the running frame looks like the idle frame", "nothing changes")
		}
		if !p.Busy.Disabled {
			uiAdd(res, uiProbeTree(p), "state/busy", "sync controls",
				"nothing is disabled while sync runs", "nothing changes")
		}
		if !p.Busy.Moved {
			uiAdd(res, uiProbeTree(p), "state/busy", "sync trigger",
				"the busy icon stays still across frames", "the running sync icon moves")
		}
	}
}

// target/hit-area: a control's hit region, not its drawn size, is at least
// 20px in both directions. A control that draws 8px but takes the pointer
// across 20 passes; one that draws 20 and takes the pointer across 8 does not.
func ruleHitArea(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Hit == nil {
			continue
		}
		h := p.Hit
		for i, ok := range h.Hits {
			if !ok {
				uiAdd(res, uiProbeTree(p), "target/hit-area", h.Key,
					fmt.Sprintf("the pointer misses at horizontal offset %+dpx", i-10),
					"a hit region under 20px in either direction")
			}
		}
		for i, ok := range h.HitsY {
			if !ok {
				uiAdd(res, uiProbeTree(p), "target/hit-area", h.Key,
					fmt.Sprintf("the pointer misses at vertical offset %+dpx", i-10),
					"a hit region under 20px in either direction")
			}
		}
	}
}

// state/busy-fighters: a sync in flight disables the control that would start
// a second one.
func ruleBusyFighters(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Busy == nil {
			continue
		}
		if !p.Busy.SecondPress {
			uiAdd(res, uiProbeTree(p), "state/busy-fighters", "footer-sync-now",
				"a press while a pass runs started another", "a control that starts a second sync stays live")
		}
	}
}

// state/persist: a setting changed, the vault closed and opened again, reads
// back as the value that was saved.
func rulePersist(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Persist == nil {
			continue
		}
		if !p.Persist.OK {
			uiAdd(res, uiProbeTree(p), "state/persist", p.Persist.Key,
				fmt.Sprintf("saved %s, read %s after restart", p.Persist.Set, p.Persist.Read), "it resets")
		}
	}
}

// state/dialog-modal: a press on the window behind an open dialog never
// lands, and the dialog stays open.
func ruleDialogModal(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Modal == nil {
			continue
		}
		if !p.Modal.BehindUnchanged {
			uiAdd(res, uiProbeTree(p), "state/dialog-modal", p.Modal.Name,
				"a press behind it changed the window", "any leaks through")
		}
	}
}

// state/dialog-stack: a second dialog asked for while one is open leaves one
// dialog on the screen, not two.
func ruleDialogStack(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Stack == nil {
			continue
		}
		if !p.Stack.OneAtATime {
			uiAdd(res, uiProbeTree(p), "state/dialog-stack", p.Stack.Second,
				fmt.Sprintf("%s and %s are both open", p.Stack.First, p.Stack.Second), "one can")
		}
	}
}

// state/confirm-destructive: a destructive action asks before it deletes,
// and the item is still there while it asks.
func ruleConfirmDestructive(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Confirm == nil {
			continue
		}
		if !p.Confirm.Asked {
			uiAdd(res, uiProbeTree(p), "state/confirm-destructive", p.Confirm.Action,
				"no confirm dialog", "it does not")
		}
		if !p.Confirm.StillThere {
			uiAdd(res, uiProbeTree(p), "state/confirm-destructive", p.Confirm.Action,
				"the note is gone before the confirm", "it does not")
		}
	}
}

// state/confirm-outside: a confirm for a destructive action is answered with
// Cancel or Escape, never by a press outside it.
func ruleConfirmOutside(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Outside == nil {
			continue
		}
		if !p.Outside.Stayed {
			uiAdd(res, uiProbeTree(p), "state/confirm-outside", p.Outside.Name,
				"a press outside dismissed it", "a miss answers it")
		}
		if !p.Outside.Escaped {
			uiAdd(res, uiProbeTree(p), "state/confirm-outside", p.Outside.Name,
				"Escape did not close it", "a miss answers it")
		}
	}
}

// state/menu-item: an item of an open menu answers the pointer, and an item
// that cannot be chosen does not pretend it can.
func ruleMenuItem(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Menu == nil {
			continue
		}
		for _, it := range p.Menu.Items {
			switch {
			case it.Disabled && it.Changed:
				uiAdd(res, uiProbeTree(p), "state/menu-item", it.Name,
					"a disabled item paints a hover frame", "any missing or a dead item that looks live")
			case !it.Disabled && !it.Changed:
				uiAdd(res, uiProbeTree(p), "state/menu-item", it.Name,
					"an item under the pointer paints the rest frame", "any missing or a dead item that looks live")
			}
		}
	}
}

// state/menu-anchor: a menu whose anchor went away closes with it.
func ruleMenuAnchor(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Menu == nil || !p.Menu.AnchorGone {
			continue
		}
		uiAdd(res, uiProbeTree(p), "state/menu-anchor", "menu",
			"a menu stays open with no anchor", "it stays")
	}
}

// state/menu-dialog: a dialog opened over a menu leaves one surface that takes
// the pointer, and Escape closes that one.
func ruleMenuDialog(res *uiRuleResult, probes []uiProbe) {
	for _, p := range probes {
		if p.Menu == nil {
			continue
		}
		m := p.Menu
		if !m.ClosedUnderDialog {
			uiAdd(res, uiProbeTree(p), "state/menu-dialog", "menu",
				"the menu is still open under the dialog", "it stays or answers the wrong one")
		}
		if !m.BehindUnchanged {
			uiAdd(res, uiProbeTree(p), "state/menu-dialog", "window",
				"a press behind the dialog changed the window", "it stays or answers the wrong one")
		}
		if !m.EscapeCloses {
			uiAdd(res, uiProbeTree(p), "state/menu-dialog", "dialog",
				"Escape did not close the dialog", "it stays or answers the wrong one")
		}
	}
}

func uiSameRGBA(a, b string) bool {
	ar, ag, ab, aa, aok := uiRGBA(a)
	br, bg, bb, ba, bok := uiRGBA(b)
	return aok && bok && ar == br && ag == bg && ab == bb && aa == ba
}

func uiAbs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// elevation/scale: every painted shadow matches a theme recipe: one ArcMD
// floating shadow for glass layers, the kero chosen-row recipe (faint ring
// plus tiny drop in light; tight dark shadows in dark), or the kero control
// face recipe. A chosen row or a control face may carry its recipe; any other
// stacked shadow, and any pure black shadow, fails.
func ruleElevationScale(res *uiRuleResult, trees []uiTree, tokens uiTokens) {
	if len(tokens.Elevations) == 0 {
		uiUnmeasured(res, "elevation/scale", "the token list carries no elevation recipes")
		return
	}
	for _, t := range trees {
		allowed := tokens.Elevations[t.Theme]
		st := tokens.States[t.Theme]
		chosenRows := map[string]bool{}
		for _, c := range []string{st.Chosen, st.ChosenHover, st.ChosenPressed, st.Selection, st.SelectionHover, st.SelectionPressed, st.RowSelected, st.RowSelectedHover, st.RowSelectedPressed} {
			if c != "" {
				chosenRows[c] = true
			}
		}
		for _, n := range t.Nodes {
			if !uiShown(n) || len(n.Shadows) == 0 {
				continue
			}
			count, chosenOnly, faceOnly := 0, true, true
			for _, sh := range n.Shadows {
				if !sh.Inset {
					count++
				}
			}
			for _, sh := range n.Shadows {
				if sh.Inset {
					continue
				}
				if r, g, b, _, ok := uiRGBA(sh.Colour); ok && r == 0 && g == 0 && b == 0 {
					uiAdd(res, t, "elevation/scale", uiName(n), "pure black shadow "+sh.Colour, "a theme-tinted shadow")
					continue
				}
				match, level := false, ""
				for _, a := range allowed {
					if uiNear(sh.X, a.X, 0.01) && uiNear(sh.Y, a.Y, 0.01) && uiNear(sh.Blur, a.Blur, 0.01) && uiNear(sh.Spread, a.Spread, 0.01) && uiSameRGBA(sh.Colour, a.Colour) {
						// The dark face recipe shares its geometry with the chosen
						// row recipe; prefer face so a primary control on accent
						// fill is accepted as a control face, not a chosen row.
						if !match || a.Level == "face" {
							match, level = true, a.Level
						}
					}
				}
				if !match {
					uiAdd(res, t, "elevation/scale", uiName(n),
						fmt.Sprintf("shadow (%s,%s,%s,%s) %s", uiFmt(sh.X), uiFmt(sh.Y), uiFmt(sh.Blur), uiFmt(sh.Spread), sh.Colour),
						"the floating glass, kero chosen-row or control-face theme recipe")
					chosenOnly, faceOnly = false, false
					continue
				}
				if level != "chosen" {
					chosenOnly = false
				}
				if level != "face" {
					faceOnly = false
				}
				if n.Modal && level != "floating" {
					uiAdd(res, t, "elevation/scale", uiName(n), "dialog uses the "+level+" shadow", "the floating dialog shadow")
				}
			}
			if count > 1 && !(chosenOnly && chosenRows[n.Background]) && !faceOnly {
				uiAdd(res, t, "elevation/scale", uiName(n), fmt.Sprintf("%d stacked shadows", count), "one floating shadow, the kero chosen-row recipe or the control-face recipe")
			}
		}
	}
}

// layout/shadow-clip: a shadow never reaches past a clipping ancestor or the
// window edge. The conservative reach matches MyGO's shadow margin.
func ruleShadowClip(res *uiRuleResult, trees []uiTree) {
	for _, t := range trees {
		idx := uiIndex(t.Nodes)
		for i, n := range t.Nodes {
			if !uiShown(n) || len(n.Shadows) == 0 {
				continue
			}
			var margin float32
			for _, sh := range n.Shadows {
				if sh.Inset {
					continue
				}
				if m := uiAbs32(sh.X) + uiAbs32(sh.Y) + sh.Blur + max(sh.Spread, 0); m > margin {
					margin = m
				}
			}
			if margin <= 0 {
				continue
			}
			sx0, sy0 := n.X-margin, n.Y-margin
			sx1, sy1 := n.X+n.W+margin, n.Y+n.H+margin
			if sx0 < -0.5 || sy0 < -0.5 || sx1 > t.Width+0.5 || sy1 > t.Height+0.5 {
				uiAdd(res, t, "layout/shadow-clip", uiName(n),
					fmt.Sprintf("shadow reaches %.1f,%.1f to %.1f,%.1f in a %.0fx%.0f window", sx0, sy0, sx1, sy1, t.Width, t.Height),
					"inside the window edge")
			}
			// A chosen row's small elevation shadow may be cut by the pane or
			// scroll viewport around its list, as the row itself is when it
			// scrolls half out. Floating surfaces still keep every clip and the
			// window edge.
			chosenRow := len(n.Shadows) > 1
			if len(n.Shadows) == 1 && n.Shadows[0].Blur <= 3 && uiAbs32(n.Shadows[0].Y) <= 4 {
				chosenRow = true
			}
			for p, ok := idx[n.Parent]; ok && !chosenRow && p != i; {
				a := t.Nodes[p]
				if a.Clips {
					ax0 := a.X + a.Border[3]
					ay0 := a.Y + a.Border[0]
					ax1 := a.X + a.W - a.Border[1]
					ay1 := a.Y + a.H - a.Border[2]
					if sx0 < ax0-0.5 || sy0 < ay0-0.5 || sx1 > ax1+0.5 || sy1 > ay1+0.5 {
						uiAdd(res, t, "layout/shadow-clip", uiName(n), "shadow clipped by "+uiName(a), "inside every clipping ancestor")
						break
					}
				}
				next, ok := idx[a.Parent]
				if !ok || next == p {
					break
				}
				p = next
			}
		}
	}
}

// state/hover-scale: hover contrast stays under quiet selected contrast, quiet
// selected stays under strong selected, and pressed is darker than hover, in
// both palettes.
func ruleHoverScale(res *uiRuleResult, tokens uiTokens) {
	if len(tokens.States) == 0 {
		uiUnmeasured(res, "state/hover-scale", "the token list carries no state colours")
		return
	}
	for _, theme := range []string{"light", "dark"} {
		st, ok := tokens.States[theme]
		if !ok || st.Surface == "" {
			continue
		}
		tree := uiTree{View: "tokens", Size: "-", Theme: theme}
		lum := func(c string) (float64, bool) {
			if c == "" {
				return 0, false
			}
			s := uiOver(st.Surface, c)
			r, g, b, _, ok := uiRGBA(s)
			if !ok {
				return 0, false
			}
			return uiLuminance(r, g, b), true
		}
		base, ok := lum(st.Surface)
		if !ok {
			continue
		}
		delta := func(l float64) float64 {
			d := l - base
			if d < 0 {
				return -d
			}
			return d
		}
		hover, okH := lum(st.Hover)
		pressed, okP := lum(st.Pressed)
		chosen, okC := lum(st.Chosen)
		chosenHover, okCH := lum(st.ChosenHover)
		chosenPressed, okCP := lum(st.ChosenPressed)
		selection, okS := lum(st.Selection)
		selectionHover, okSH := lum(st.SelectionHover)
		selectionPressed, okSP := lum(st.SelectionPressed)
		if !okH || !okP || !okC || !okCH || !okCP || !okS || !okSH || !okSP {
			uiUnmeasured(res, "state/hover-scale", theme+" state tokens are incomplete")
			continue
		}
		if delta(hover) >= delta(chosen) {
			uiAdd(res, tree, "state/hover-scale", theme,
				fmt.Sprintf("hover contrast %.3f is not under selected %.3f", delta(hover), delta(chosen)),
				"hover contrast under selected")
		}
		if delta(chosen) >= delta(selection) {
			uiAdd(res, tree, "state/hover-scale", theme,
				fmt.Sprintf("quiet selected contrast %.3f is not under strong selected %.3f", delta(chosen), delta(selection)),
				"hover under quiet selected under strong selected")
		}
		if pressed >= hover {
			uiAdd(res, tree, "state/hover-scale", theme,
				fmt.Sprintf("pressed luma %.3f is not darker than hover %.3f", pressed, hover),
				"pressed darker than hover")
		}
		if chosenPressed >= chosenHover {
			uiAdd(res, tree, "state/hover-scale", theme,
				fmt.Sprintf("pressed selected luma %.3f is not darker than hover %.3f", chosenPressed, chosenHover),
				"pressed darker than hover")
		}
		if selectionPressed >= selectionHover {
			uiAdd(res, tree, "state/hover-scale", theme,
				fmt.Sprintf("pressed strong selected luma %.3f is not darker than hover %.3f", selectionPressed, selectionHover),
				"pressed darker than hover")
		}
	}
}

// state/chosen-flat: a chosen row draws one clean fill. Its wrapper paints
// no second band behind it and the row paints no drawn border line. A 1 px
// transparent border may reserve layout space; the small chosen elevation
// shadows are checked by elevation/scale. The same holds for a hovered or
// pressed highlight row (the pill-fill material).
func ruleChosenFlat(res *uiRuleResult, trees []uiTree, tokens uiTokens) {
	if len(tokens.States) == 0 {
		uiUnmeasured(res, "state/chosen-flat", "the token list carries no state colours")
		return
	}
	for _, t := range trees {
		st, ok := tokens.States[t.Theme]
		if !ok {
			continue
		}
		chosen := map[string]bool{}
		for _, c := range []string{st.Chosen, st.ChosenHover, st.ChosenPressed, st.Selection, st.SelectionHover, st.SelectionPressed, st.RowSelected, st.RowSelectedHover, st.RowSelectedPressed} {
			if c != "" {
				chosen[c] = true
			}
		}
		idx := uiIndex(t.Nodes)
		for i, n := range t.Nodes {
			if !uiShown(n) || (!chosen[n.Background] && n.Material != "pill fill") {
				continue
			}
			// A segmented control's segment is a radio with its own checked
			// edge and fill, not a list row; its track draws separately.
			if n.Role == "radio" {
				continue
			}
			// A 1 px transparent border may stay as a layout reserve so choosing a
			// row never moves text; a visible border line fails. kero chosen
			// shadows are checked by elevation/scale against the theme recipes.
			if n.BorderColour != "" || (uiBordered(n) && !(n.Border == [4]float32{1, 1, 1, 1} && n.BorderColour == "")) {
				detail := "chosen row paints a border"
				if n.BorderColour != "" {
					detail += " " + n.BorderColour
				}
				uiAdd(res, t, "state/chosen-flat", uiName(n), detail, "plain fill with no drawn line")
			}
			for p, ok := idx[n.Parent]; ok && p != i; {
				a := t.Nodes[p]
				if uiShown(a) && a.Background != "" && a.H <= n.H+4 && a.Y <= n.Y+2 && a.Y+a.H >= n.Y+n.H-2 {
					uiAdd(res, t, "state/chosen-flat", uiName(n),
						fmt.Sprintf("chosen row sits on a second fill %s behind it", a.Background), "one flat fill, no outer band")
					break
				}
				next, ok := idx[a.Parent]
				if !ok || next == p {
					break
				}
				p = next
			}
		}
	}
}

// state/focus-ring: every focus stop paints the one shared theme ring: same
// colour and width everywhere, at the theme offset unless it sits inside a
// clipping ancestor and rings inward.
func ruleFocusRing(res *uiRuleResult, tokens uiTokens, probes []uiProbe) {
	if len(tokens.Rings) == 0 {
		uiUnmeasured(res, "state/focus-ring", "the token list carries no focus ring tokens")
		return
	}
	for _, p := range probes {
		ring, ok := tokens.Rings[p.Theme]
		if !ok || ring.Colour == "" {
			continue
		}
		for _, f := range p.Focus {
			if !f.Ring {
				uiAdd(res, uiProbeTree(p), "state/focus-ring", f.Name,
					"no focus ring painted", "the shared theme focus ring")
				continue
			}
			if !uiSameRGBA(f.RingColour, ring.Colour) || !uiNear(f.RingWidth, ring.Width, 0.01) || (!uiNear(f.RingOffset, ring.Offset, 0.01) && !(f.RingOffset < 0 && f.Clipped)) {
				uiAdd(res, uiProbeTree(p), "state/focus-ring", f.Name,
					fmt.Sprintf("ring %s %s wide at offset %s", f.RingColour, uiFmt(f.RingWidth), uiFmt(f.RingOffset)),
					fmt.Sprintf("theme ring %s %s wide at offset %s", ring.Colour, uiFmt(ring.Width), uiFmt(ring.Offset)))
			}
		}
	}
}

// state/search-focus-edge: a focused search field shows the theme's focus
// edge, so focus is visible even when the caret is easy to miss on the glass
// fill. At rest the field has no custom border; MyGO's rim is its edge.
func ruleSearchFocusEdge(res *uiRuleResult, tokens uiTokens, probes []uiProbe) {
	if len(tokens.Rings) == 0 {
		uiUnmeasured(res, "state/search-focus-edge", "the token list carries no focus ring tokens")
		return
	}
	for _, p := range probes {
		if p.Search == nil {
			continue
		}
		ring, ok := tokens.Rings[p.Theme]
		if !ok {
			continue
		}
		if p.Search.Focused == "" {
			uiAdd(res, uiProbeTree(p), "state/search-focus-edge", "search-field",
				"the focused search field paints no border", "the theme focus edge")
			continue
		}
		if !uiSameRGB(p.Search.Focused, ring.Colour) {
			uiAdd(res, uiProbeTree(p), "state/search-focus-edge", "search-field",
				"focused border "+p.Search.Focused, "the theme focus colour "+ring.Colour)
		}
		if p.Search.Rest != "" {
			uiAdd(res, uiProbeTree(p), "state/search-focus-edge", "search-field",
				"resting search field paints border "+p.Search.Rest, "the glass rim alone, no custom border")
		}
	}
}

// runUIRulesState runs the rules that need probes, or marks them unmeasured
// on a run that has none.
func runUIRulesState(trees []uiTree, tokens uiTokens, probes []uiProbe, res *uiRuleResult) {
	ruleSectionRhythm(res, trees)
	ruleThemeParity(res, tokens)
	ruleErrorInk(res, tokens)
	ruleElevationScale(res, trees, tokens)
	ruleShadowClip(res, trees)
	ruleHoverScale(res, tokens)
	ruleChosenFlat(res, trees, tokens)
	rulePagedNoButton(res, trees)
	ruleScrollbar(res, trees, probes)
	if len(probes) == 0 {
		for _, r := range []string{
			"state/focus-visible", "state/focus-ring", "state/interactive-full", "color/state-distinct",
			"motion/no-shift", "feedback/action-ack", "state/busy", "state/persist",
			"state/dialog-modal", "state/dialog-stack", "state/confirm-destructive",
			"state/confirm-outside", "state/menu-item", "state/menu-anchor",
			"state/menu-dialog", "state/busy-fighters", "target/hit-area",
			"state/search-focus-edge", "scroll/paged-live", "scroll/edge-fade",
		} {
			uiUnmeasured(res, r, "needs the live pass: run bash shell/uicheck.sh without --fast")
		}
		return
	}
	ruleFocusVisible(res, probes)
	ruleFocusRing(res, tokens, probes)
	ruleSearchFocusEdge(res, tokens, probes)
	ruleInteractiveFull(res, probes)
	ruleStateDistinct(res, probes)
	ruleNoShift(res, probes)
	ruleActionAck(res, probes)
	ruleBusy(res, probes)
	ruleBusyFighters(res, probes)
	rulePersist(res, probes)
	ruleDialogModal(res, probes)
	ruleDialogStack(res, probes)
	ruleConfirmDestructive(res, probes)
	ruleConfirmOutside(res, probes)
	ruleMenuItem(res, probes)
	ruleMenuAnchor(res, probes)
	ruleMenuDialog(res, probes)
	ruleHitArea(res, probes)
	rulePagedLive(res, probes)
	ruleEdgeFade(res, probes)
}
