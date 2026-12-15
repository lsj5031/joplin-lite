//go:build uicheck

package main

import (
	"fmt"
	"sort"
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

// runUIRulesState runs the rules that need probes, or marks them unmeasured
// on a run that has none.
func runUIRulesState(trees []uiTree, tokens uiTokens, probes []uiProbe, res *uiRuleResult) {
	ruleSectionRhythm(res, trees)
	ruleThemeParity(res, tokens)
	ruleScrollbar(res, trees, probes)
	if len(probes) == 0 {
		for _, r := range []string{
			"state/focus-visible", "state/interactive-full", "color/state-distinct",
			"motion/no-shift", "feedback/action-ack", "state/busy", "state/persist",
			"state/dialog-modal", "state/dialog-stack", "state/confirm-destructive",
			"state/confirm-outside", "state/menu-item", "state/menu-anchor",
			"state/menu-dialog", "state/busy-fighters", "target/hit-area",
		} {
			uiUnmeasured(res, r, "needs the live pass: run bash shell/uicheck.sh without --fast")
		}
		return
	}
	ruleFocusVisible(res, probes)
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
}
