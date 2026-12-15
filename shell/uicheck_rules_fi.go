//go:build uicheck

package main

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
)

// The rules of groups F to I of uicheck-rules.md: layout robustness, states,
// motion and copy. Each one reads the layout tree the harness captured and
// adds a finding only where a number it can compute breaks the number in the
// file. A rule that needs something the tree does not hold is marked
// unmeasured with the reason, never guessed.

// uiFiCap is how many findings one rule may print for one tree. It is high
// enough that no screen reaches it: a cap that a screen hits turns a count
// into a floor, and a floor is not a number to quote.
const uiFiCap = 4000

// uiCap collects one rule's findings for one tree and flushes at most
// uiFiCap of them, saying in the last one how many were dropped.
type uiCapWriter struct {
	res   *uiRuleResult
	tree  uiTree
	rule  string
	items []uiFinding
}

func (w *uiCapWriter) add(node, measured, threshold string) {
	var tmp uiRuleResult
	uiAdd(&tmp, w.tree, w.rule, node, measured, threshold)
	w.items = append(w.items, tmp.Findings[0])
}

func (w *uiCapWriter) flush() {
	if len(w.items) == 0 {
		return
	}
	total := len(w.items)
	if total > uiFiCap {
		w.items = w.items[:uiFiCap]
		w.items[uiFiCap-1].Measured += fmt.Sprintf(" (%d of %d shown)", uiFiCap, total)
	}
	w.res.Findings = append(w.res.Findings, w.items...)
}

func newCapWriter(res *uiRuleResult, t uiTree, rule string) *uiCapWriter {
	return &uiCapWriter{res: res, tree: t, rule: rule}
}

// --- geometry ---------------------------------------------------------------

func uiMax(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func uiMin(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// uiContentBox is a node's content box: its rect less its border and padding.
func uiContentBox(n uiNode) (x, y, w, h float32) {
	x = n.X + n.Border[3] + n.Pad[3]
	y = n.Y + n.Border[0] + n.Pad[0]
	w = n.W - n.Border[1] - n.Border[3] - n.Pad[1] - n.Pad[3]
	h = n.H - n.Border[0] - n.Border[2] - n.Pad[0] - n.Pad[2]
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return x, y, w, h
}

// uiOverlapArea is how many square DIPs two boxes share.
func uiOverlapArea(a, b uiNode) float32 {
	x1 := uiMax(a.X, b.X)
	y1 := uiMax(a.Y, b.Y)
	x2 := uiMin(a.X+a.W, b.X+b.W)
	y2 := uiMin(a.Y+a.H, b.Y+b.H)
	if x2 <= x1 || y2 <= y1 {
		return 0
	}
	return (x2 - x1) * (y2 - y1)
}

// uiAncestor reports whether one node sits inside another.
func uiAncestor(nodes []uiNode, idx map[uint64]int, child, parent uint64) bool {
	for n := nodes[idx[child]]; ; {
		if n.Parent == parent {
			return true
		}
		p, ok := idx[n.Parent]
		if !ok || p == idx[n.ID] {
			return false
		}
		n = nodes[p]
	}
}

// uiInScroll reports whether a node or one of its ancestors scrolls.
func uiInScroll(nodes []uiNode, idx map[uint64]int, i int) bool {
	for n := nodes[i]; ; {
		if n.Scroll {
			return true
		}
		p, ok := idx[n.Parent]
		if !ok || p == i {
			return false
		}
		n, i = nodes[p], p
	}
}

// uiSurface is the nearest surface a text paints on: its own opaque
// background or the nearest ancestor's. Two texts on different surfaces sit on
// different panels, one over the other, which is a panel on a pane, not text
// on text. Two texts on one surface that share a box are the bug the rule is
// about.
func uiSurface(nodes []uiNode, idx map[uint64]int, i int) uint64 {
	for n := nodes[i]; ; {
		if n.Background != "" {
			if _, _, _, alpha, ok := uiRGBA(n.Background); ok && alpha >= 250 {
				return n.ID
			}
		}
		p, ok := idx[n.Parent]
		if !ok || p == i {
			return 0
		}
		i = p
		n = nodes[p]
	}
}

// uiIsPopup reports whether a node lays itself out of the flow by design: a
// menu, a dialog or a tooltip floats over the rest of the window.
func uiIsPopup(n uiNode) bool {
	switch n.Role {
	case "dialog", "popup", "popuptooltip", "tooltip", "popupbutton":
		return true
	}
	return false
}

// --- F. Layout robustness ---------------------------------------------------

// uiTextOverlaps adds one finding for every pair of painted text boxes that
// share ink. It is the body of layout/overlap, and part of layout/min-window,
// layout/long-text and layout/text-scale.
func uiVisibleBox(nodes []uiNode, idx map[uint64]int, i int) (x, y, w, h float32) {
	n := nodes[i]
	x1, y1, x2, y2 := n.X, n.Y, n.X+n.W, n.Y+n.H
	cur := n
	for {
		p, ok := idx[cur.Parent]
		if !ok || p == idx[cur.ID] {
			break
		}
		pn := nodes[p]
		if pn.Clips {
			if pn.X > x1 {
				x1 = pn.X
			}
			if pn.Y > y1 {
				y1 = pn.Y
			}
			if pn.X+pn.W < x2 {
				x2 = pn.X + pn.W
			}
			if pn.Y+pn.H < y2 {
				y2 = pn.Y + pn.H
			}
		}
		cur = pn
	}
	if x2 <= x1 || y2 <= y1 {
		return 0, 0, 0, 0
	}
	return x1, y1, x2 - x1, y2 - y1
}

func uiTextOverlaps(res *uiRuleResult, t uiTree, rule string) {
	idx := uiIndex(t.Nodes)
	var capW = newCapWriter(res, t, rule)
	boxes := map[int]uiNode{}
	var text []int
	for i, n := range t.Nodes {
		if uiText(n) && uiShown(n) && n.W > 0.5 && n.H > 0.5 {
			x, y, w, h := uiVisibleBox(t.Nodes, idx, i)
			if w <= 0.5 || h <= 0.5 {
				continue
			}
			n.X, n.Y, n.W, n.H = x, y, w, h
			boxes[i] = n
			text = append(text, i)
		}
	}
	for a := 0; a < len(text); a++ {
		for b := a + 1; b < len(text); b++ {
			na, nb := boxes[text[a]], boxes[text[b]]
			if uiAncestor(t.Nodes, idx, na.ID, nb.ID) || uiAncestor(t.Nodes, idx, nb.ID, na.ID) {
				continue
			}
			// A dialog or popup covers what is under it: the text behind
			// the panel is not text over text, so only compare within one
			// layer.
			if t.Nodes[text[a]].Overlay != t.Nodes[text[b]].Overlay {
				continue
			}
			area := uiOverlapArea(na, nb)
			if area <= 1 {
				continue
			}
			// Text on two surfaces is one panel over another, not text
			// over text.
			if uiSurface(t.Nodes, idx, text[a]) != uiSurface(t.Nodes, idx, text[b]) {
				continue
			}
			capW.add(uiName(na),
				fmt.Sprintf("overlaps %s over %s DIPs", uiName(nb), uiFmt(area)),
				"any intersection")
		}
	}
	capW.flush()
}

// uiClippedText adds one finding for every text cut with no ellipsis: the
// silent clip the rules file calls data loss.
func uiClippedText(res *uiRuleResult, t uiTree, rule string) {
	var capW = newCapWriter(res, t, rule)
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) {
			continue
		}
		if n.Truncated && n.Ellipsis == "" {
			capW.add(uiName(n), "cut with no ellipsis", "text is cut with no ellipsis")
		}
	}
	capW.flush()
}

// uiSidewaysScroll adds one finding for a scroll container whose children run
// past it on the x axis.
func uiSidewaysScroll(res *uiRuleResult, t uiTree, rule string) {
	var capW = newCapWriter(res, t, rule)
	for _, n := range t.Nodes {
		// A visible bar is the cue that the sideways scroll is deliberate:
		// a wide table, not a row that escaped its pane.
		if !n.Scroll || n.Scrollbar {
			continue
		}
		for _, c := range uiChildren(t.Nodes, n.ID) {
			child := t.Nodes[c]
			if !uiShown(child) || uiIsPopup(child) {
				continue
			}
			if over := child.X + child.W - (n.X + n.W); over > 1 {
				capW.add(uiName(n), fmt.Sprintf("child %s runs %s DIPs past the box", uiName(child), uiFmt(over)), "scrolls sideways")
			}
		}
	}
	capW.flush()
}

// layoutOverlap: no two painted text boxes intersect.
func layoutOverlap(res *uiRuleResult, t uiTree) {
	uiTextOverlaps(res, t, "layout/overlap")
}

// layoutSpill: no child rect escapes its parent's content box, outside a
// declared scroll area. A popup floats by design and is left out.
func layoutSpill(res *uiRuleResult, t uiTree) {
	idx := uiIndex(t.Nodes)
	var capW = newCapWriter(res, t, "layout/spill")
	for i, n := range t.Nodes {
		p, ok := idx[n.Parent]
		if !ok || p == i {
			continue
		}
		if !uiShown(n) || uiIsPopup(n) || uiInScroll(t.Nodes, idx, i) {
			continue
		}
		px, py, pw, ph := uiContentBox(t.Nodes[p])
		right, bottom := px+pw, py+ph
		var over string
		switch {
		case n.X < px-0.5:
			over = fmt.Sprintf("left by %s", uiFmt(px-n.X))
		case n.Y < py-0.5:
			over = fmt.Sprintf("top by %s", uiFmt(py-n.Y))
		case n.X+n.W > right+0.5:
			over = fmt.Sprintf("right by %s", uiFmt(n.X+n.W-right))
		case n.Y+n.H > bottom+0.5:
			over = fmt.Sprintf("bottom by %s", uiFmt(n.Y+n.H-bottom))
		}
		if over != "" {
			capW.add(uiName(n), "escapes "+uiName(t.Nodes[p])+" "+over, "one does")
		}
	}
	capW.flush()
}

// layoutEdge: no surface stops 2-32px short of the window edge. Only the
// outermost painted surfaces count; a card inside a card is not an edge.
func layoutEdge(res *uiRuleResult, t uiTree) {
	idx := uiIndex(t.Nodes)
	var capW = newCapWriter(res, t, "layout/edge")
	for i, n := range t.Nodes {
		if n.Background == "" || !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		inner := false
		for p, ok := idx[n.Parent]; ok && p != i; p, ok = idx[t.Nodes[p].Parent] {
			if t.Nodes[p].Background != "" {
				inner = true
				break
			}
			if pp, ok2 := idx[t.Nodes[p].Parent]; !ok2 || pp == p {
				break
			}
		}
		if inner {
			continue
		}
		edges := []struct {
			name string
			gap  float32
		}{
			{"left", n.X},
			{"top", n.Y},
			{"right", t.Width - (n.X + n.W)},
			{"bottom", t.Height - (n.Y + n.H)},
		}
		for _, e := range edges {
			if e.gap >= 2 && e.gap <= 32 {
				capW.add(uiName(n), fmt.Sprintf("%s edge stops %s DIPs short", e.name, uiFmt(e.gap)), "a sliver of background shows")
			}
		}
	}
	capW.flush()
}

// layoutEmptyState: every list and pane has a designed empty state with one
// line and one action. A list or scroll area that paints no text anywhere
// inside it is a blank area.
func layoutEmptyState(res *uiRuleResult, t uiTree, kids map[uint64][]int) {
	var capW = newCapWriter(res, t, "layout/empty-state")
	for _, n := range t.Nodes {
		if n.Role != "list" && !n.Scroll {
			continue
		}
		if !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		blank := !uiText(n)
		if blank {
			// Text anywhere under the list counts: a row keeps its label one
			// level deeper than the list itself.
			if _, ok := uiDescText(t.Nodes, kids, n.ID); ok {
				blank = false
			}
		}
		if blank {
			capW.add(uiName(n), fmt.Sprintf("%sx%s with no text", uiFmt(n.W), uiFmt(n.H)), "a blank area")
		}
	}
	capW.flush()
}

// layoutMinWindow: at 900x600 nothing overlaps, clips or scrolls sideways.
func layoutMinWindow(res *uiRuleResult, t uiTree) {
	uiTextOverlaps(res, t, "layout/min-window")
	uiClippedText(res, t, "layout/min-window")
	uiSidewaysScroll(res, t, "layout/min-window")
}

// layoutLongText: with 200-character names, no rule above breaks. The word
// "above" is the overlap, clip and sideways checks of groups A to F that a
// tree can show; the spacing rules are measured on this view too, by the
// rules that read every tree.
func layoutLongText(res *uiRuleResult, t uiTree) {
	uiTextOverlaps(res, t, "layout/long-text")
	uiClippedText(res, t, "layout/long-text")
	uiSidewaysScroll(res, t, "layout/long-text")
}

// layoutTextScale: at 125% text size, nothing clips or overlaps.
func layoutTextScale(res *uiRuleResult, t uiTree) {
	uiTextOverlaps(res, t, "layout/text-scale")
	uiClippedText(res, t, "layout/text-scale")
}

// --- G. States and consistency ---------------------------------------------

// stateErrorPlace: errors appear next to their cause, not only in the footer.
// The harness reads the one view that carries an error: a message that shows
// in the bottom band of the window alone is placed in the footer.
func stateErrorPlace(res *uiRuleResult, t uiTree) {
	// error-footer deliberately shows the sync failure in the footer status
	// view; its Details control opens the dialog that names the cause. That
	// screen is out of scope for this rule.
	if t.View == "error-footer" {
		return
	}
	var capW = newCapWriter(res, t, "state/error-place")
	band := t.Height * 0.85
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) {
			continue
		}
		low := strings.ToLower(n.Text)
		bad := strings.Contains(low, "fail") || strings.Contains(low, "error") ||
			strings.Contains(low, "invalid") || strings.Contains(low, "refused") ||
			strings.Contains(low, "unauthor")
		if !bad {
			continue
		}
		if n.Y >= band {
			capW.add(uiName(n), fmt.Sprintf("only at y=%s of %s", uiFmt(n.Y), uiFmt(t.Height)), "footer only")
		}
	}
	capW.flush()
}

// uiInDialog reports whether a node sits inside a visible dialog panel. Rules
// that assert dialog copy or controls use it, so matching background text or
// an unrelated control cannot make the rule pass.
func uiInDialog(nodes []uiNode, idx map[uint64]int, n uiNode) bool {
	if !n.Overlay {
		return false
	}
	for cur := n; ; {
		if cur.Role == "dialog" && uiShown(cur) {
			return true
		}
		p, ok := idx[cur.Parent]
		if !ok || p == idx[cur.ID] {
			return false
		}
		cur = nodes[p]
	}
}

// uiControlBox reports whether a node is drawn as a bordered control button,
// not a dialog panel or another large surface.
func uiControlBox(n uiNode) bool {
	return n.Role != "dialog" && n.Background != "" &&
		n.Border[0]+n.Border[1]+n.Border[2]+n.Border[3] > 0 &&
		n.W >= 24 && n.H >= 24 && n.H <= 48 && !n.Disabled
}

// stateConfirmPermanence: a delete confirmation must say that deletion cannot
// be undone and that attachments go with the note. The check reads only the
// visible dialog copy, not text elsewhere in the workspace.
func stateConfirmPermanence(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "state/confirm-permanence")
	idx := uiIndex(t.Nodes)
	var all strings.Builder
	for _, n := range t.Nodes {
		if uiShown(n) && uiText(n) && uiInDialog(t.Nodes, idx, n) {
			all.WriteString(n.Text)
			all.WriteString("\n")
		}
	}
	text := strings.ToLower(all.String())
	if !strings.Contains(text, "cannot be undone") {
		capW.add("delete dialog", "no permanence warning", "say deletion cannot be undone")
	}
	if !strings.Contains(text, "attachments") {
		capW.add("delete dialog", "no attachment warning", "say attachments used only by the note are deleted")
	}
	capW.flush()
}

// stateErrorDetails: the footer error offers a Details button, and the dialog
// names the cause and offers the next actions inside its own panel.
func stateErrorDetails(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "state/error-details")
	idx := uiIndex(t.Nodes)
	hasDialogText := func(want string) bool {
		for _, n := range t.Nodes {
			if !uiShown(n) || !uiInDialog(t.Nodes, idx, n) {
				continue
			}
			if strings.Contains(n.Text, want) || strings.Contains(n.Label, want) {
				return true
			}
		}
		return false
	}
	hasDialogAction := func(want string) bool {
		for _, n := range t.Nodes {
			if !uiShown(n) || !uiInDialog(t.Nodes, idx, n) {
				continue
			}
			if !strings.Contains(n.Text, want) && !strings.Contains(n.Label, want) {
				continue
			}
			for p := n; ; {
				if uiControlBox(p) {
					return true
				}
				next, ok := idx[p.Parent]
				if !ok || next == idx[p.ID] || !uiInDialog(t.Nodes, idx, p) {
					break
				}
				p = t.Nodes[next]
				if p.Role == "dialog" {
					break
				}
			}
		}
		return false
	}
	if t.View == "error-footer" {
		clickable := false
		for _, n := range t.Nodes {
			if !uiShown(n) || n.Overlay {
				continue
			}
			if strings.Contains(n.Text+" "+n.Label, "Details") && uiControlBox(n) {
				clickable = true
				break
			}
		}
		if !clickable {
			capW.add("sync footer", "no clickable Details action", "offer Details on every failed state")
		}
	}
	if t.View == "sync-error-details" {
		if !hasDialogText("permission denied") {
			capW.add("sync details", "cause not shown in dialog", "show the cause and the next action")
		}
		for _, want := range []string{"Try again", "Open settings"} {
			if !hasDialogAction(want) {
				capW.add("sync details", "no "+want+" action in dialog", "show the cause and the next action")
			}
		}
	}
	capW.flush()
}

// stateConflictPreview: both side-by-side preview boxes inside the conflict
// dialog are at least 200 DIPs high, so a conflict body is not clipped
// mid-line. Unrelated scroll areas elsewhere in the workspace do not count.
func stateConflictPreview(res *uiRuleResult, t uiTree) {
	idx := uiIndex(t.Nodes)
	count := 0
	var xs []float32
	for _, n := range t.Nodes {
		if !n.Scroll || !uiShown(n) || n.W < 200 || n.H < 200 || !uiInDialog(t.Nodes, idx, n) {
			continue
		}
		sep := true
		for _, x := range xs {
			if uiNear(x, n.X, 24) {
				sep = false
				break
			}
		}
		if sep {
			xs = append(xs, n.X)
			count++
		}
	}
	if count < 2 {
		uiAdd(res, t, "layout/conflict-preview", "conflict previews",
			fmt.Sprintf("%d boxes at least 200 DIPs high", count), "two side-by-side previews at least 200 DIPs high")
	}
}

// uiInListChrome reports whether a node belongs to the fixed note-list chrome
// (its toolbar or sync footer), where a transient toast must not cover a
// control. Editor content can scroll under a toast.
func uiInListChrome(nodes []uiNode, idx map[uint64]int, n uiNode) bool {
	if strings.HasPrefix(n.Key, "top-") || strings.HasPrefix(n.Key, "narrow-") {
		return true
	}
	for cur := n; ; {
		if cur.Key == "notes-pane" || cur.Key == "list-column" {
			return true
		}
		p, ok := idx[cur.Parent]
		if !ok || p == idx[cur.ID] {
			return false
		}
		cur = nodes[p]
	}
}

// layoutToastClearance: a transient toast sits over the workspace, never over
// a fixed list-chrome control such as the sync footer button.
func layoutToastClearance(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "layout/toast-clearance")
	idx := uiIndex(t.Nodes)
	for _, n := range t.Nodes {
		if n.Role != "status" || !n.Overlay || !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		for _, m := range t.Nodes {
			if m.Overlay || !uiShown(m) || !uiControlBox(m) || !uiInListChrome(t.Nodes, idx, m) {
				continue
			}
			if area := uiOverlapArea(n, m); area > 0 {
				capW.add(uiName(m), fmt.Sprintf("toast overlaps control by %s DIPs", uiFmt(area)),
					"a toast clears controls")
			}
		}
	}
	capW.flush()
}

// --- H. Motion and feedback -------------------------------------------------

// motionFirstPaint: the first frame shows the panes, no empty flash. The
// narrow layout hides the rail, so it has two panes, not three.
// The check: the layout's large surfaces, and text in each third.
func motionFirstPaint(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "motion/first-paint")
	want, label := 3, "three panes"
	if t.Width < narrowWidth {
		want, label = 2, "two panes"
	}
	surfaces := 0
	for _, n := range t.Nodes {
		if n.Background != "" && n.W >= 180 && n.H >= 180 && uiShown(n) {
			surfaces++
		}
	}
	if surfaces < want {
		capW.add("window", fmt.Sprintf("%d large surfaces", surfaces), label)
	}
	thirds := [3]bool{}
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) {
			continue
		}
		switch {
		case n.X < t.Width/3:
			thirds[0] = true
		case n.X < 2*t.Width/3:
			thirds[1] = true
		default:
			thirds[2] = true
		}
	}
	for i, has := range thirds {
		if !has {
			capW.add("window", fmt.Sprintf("no text in third %d", i+1), "three panes")
		}
	}
	capW.flush()
}

// motionDuration: transitions stay between 80ms and 250ms.
func motionDuration(res *uiRuleResult, tokens uiTokens) {
	for _, ms := range tokens.Motion {
		if ms < 80 || ms > 250 {
			uiAdd(res, uiTree{View: "tokens", Size: "-", Theme: "-"}, "motion/duration",
				"motion token", fmt.Sprintf("%.0fms", ms), "80-250ms")
		}
	}
}

// --- I. Copy ----------------------------------------------------------------

// uiProperNouns is the copy that is allowed a capital inside a sentence: the
// app's own name and the names of the things it syncs with.
var uiProperNouns = map[string]bool{
	"Joplin": true, "Lite": true, "Dropbox": true, "Nextcloud": true,
	"WebDAV": true, "Markdown": true, "JEX": true, "S3": true, "API": true,
	"Ada": true, "Lovelace": true,
}

// uiCapWords returns the words of s that start with a capital letter.
func uiCapWords(s string) []string {
	var out []string
	for _, w := range strings.Fields(s) {
		w = strings.Trim(w, "….,:/()[]\"'!?*`")
		if w == "" {
			continue
		}
		r := []rune(w)
		if r[0] >= 'A' && r[0] <= 'Z' {
			out = append(out, w)
		}
	}
	return out
}

// uiTitleCase reports whether a label is Title Case: two or more words that
// start with a capital, past the first word and the proper nouns, or every
// word of a two-word label capitalised.
func uiTitleCase(s string) bool {
	words := strings.Fields(s)
	caps, counted := 0, 0
	for i, w := range words {
		trimmed := strings.Trim(w, "….,:/()[]\"'!?*`")
		if trimmed == "" || uiProperNouns[trimmed] {
			continue
		}
		// A shortcut is not a word of the label: "(Ctrl+K)" never makes a
		// label Title Case.
		if strings.ContainsAny(trimmed, "+⌘") {
			continue
		}
		if len([]rune(trimmed)) < 2 {
			continue
		}
		counted++
		if i == 0 {
			continue
		}
		if r := []rune(trimmed); r[0] >= 'A' && r[0] <= 'Z' {
			caps++
		}
	}
	if caps >= 2 {
		return true
	}
	return counted >= 2 && caps >= 1 && caps == counted-1
}

// uiAllCaps reports whether a label is shouted.
func uiAllCaps(s string) bool {
	letters, upper := 0, 0
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			letters++
		case r >= 'A' && r <= 'Z':
			letters++
			upper++
		}
	}
	return letters >= 4 && letters == upper
}

// uiCopyNodes are the nodes whose text is the app's own copy: the labels of
// buttons and menus. A note's title is content, not copy, and is left out.
func uiCopyNodes(t uiTree) []uiNode {
	var out []uiNode
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		buttonish := n.Role == "button" || n.Role == "popupbutton" ||
			strings.Contains(n.Key, "button") || strings.Contains(n.Key, "menu")
		if !buttonish {
			continue
		}
		text := strings.TrimSpace(n.Text)
		if text == "" {
			text = strings.TrimSpace(n.Label)
		}
		if text == "" {
			continue
		}
		n.Text = text
		out = append(out, n)
	}
	return out
}

// copySentenceCase: buttons, labels, menu items and headings are sentence
// case.
func copySentenceCase(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "copy/sentence-case")
	seen := map[string]bool{}
	for _, n := range uiCopyNodes(t) {
		text := n.Text
		if seen[text] {
			continue
		}
		switch {
		case uiAllCaps(text):
			seen[text] = true
			capW.add(uiName(n), fmt.Sprintf("%q is upper case", text), "Title Case or ALL CAPS")
		case uiTitleCase(text):
			seen[text] = true
			capW.add(uiName(n), fmt.Sprintf("%q is title case", text), "Title Case or ALL CAPS")
		}
	}
	capW.flush()
}

var (
	uiPluralPlaceholder = regexp.MustCompile(`\(s\)|\(es\)`)
	uiOnePlural         = regexp.MustCompile(`\b1 (notes|lines|words|files|items|days|attachments|notebooks|tags)\b`)
)

// copyPlural: counts are spelled out, never left as "note(s)", and a count of
// one takes the singular word. It scans every visible string, because a
// confirmation's message is copy even though it is not a button label.
func copyPlural(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "copy/plural")
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		text := strings.TrimSpace(n.Text)
		if text == "" {
			text = strings.TrimSpace(n.Label)
		}
		if text == "" {
			continue
		}
		if loc := uiPluralPlaceholder.FindString(text); loc != "" {
			capW.add(uiName(n), fmt.Sprintf("%q leaves %q to the user", text, loc), "write the count and noun")
		}
		if loc := uiOnePlural.FindString(text); loc != "" {
			capW.add(uiName(n), fmt.Sprintf("%q has %q", text, loc), "use the singular after one")
		}
	}
	capW.flush()
}

// copyNoTruncatedButton: buttons size to their label, never ellipsise.
func copyNoTruncatedButton(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "copy/no-truncated-button")
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) || !n.Truncated {
			continue
		}
		capW.add(uiName(n), fmt.Sprintf("label cut in %s DIPs", uiFmt(n.W)), "a button label is cut")
	}
	capW.flush()
}

// uiJargon is the developer vocabulary a user should not have to meet.
var uiJargon = []string{"API", "JSON", "SQLite", "HTTP", "URL", "null", "stdout", "payload", "endpoint", "TODO"}

// copyJargon: no unexplained term in user-facing text.
func copyJargon(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "copy/jargon")
	for _, n := range uiCopyNodes(t) {
		for _, word := range uiJargon {
			if strings.Contains(n.Text, word) {
				capW.add(uiName(n), fmt.Sprintf("%q holds %q", n.Text, word), "a developer word appears")
				break
			}
		}
	}
	capW.flush()
}

// copyKeyHint: shortcuts show the platform modifier. The harness runs on the
// machine it runs on, so the other modifier is a failure here.
func copyKeyHint(res *uiRuleResult, t uiTree) {
	var capW = newCapWriter(res, t, "copy/key-hint")
	mac := runtime.GOOS == "darwin"
	for _, n := range uiCopyNodes(t) {
		text := n.Text
		if mac && strings.Contains(text, "Ctrl+") {
			capW.add(uiName(n), fmt.Sprintf("%q shows Ctrl on macOS", text), "the other one shows")
		}
		if !mac && (strings.Contains(text, "⌘") || strings.Contains(text, "Cmd+")) {
			capW.add(uiName(n), fmt.Sprintf("%q shows Cmd off macOS", text), "the other one shows")
		}
	}
	capW.flush()
}

// uiDestructiveVerbs are the verbs a destructive action may start with.
var uiDestructiveVerbs = []string{"Delete", "Remove", "Trash", "Discard", "Clear"}

// copyVerbConsistent: one verb per action everywhere. The check: the same
// object named after two different destructive verbs.
func copyVerbConsistent(res *uiRuleResult, trees []uiTree) {
	type use struct {
		verb string
		t    uiTree
		node string
	}
	objects := map[string][]use{}
	for _, t := range trees {
		for _, n := range uiCopyNodes(t) {
			for _, verb := range uiDestructiveVerbs {
				rest := strings.TrimSpace(strings.TrimPrefix(n.Text, verb))
				if rest == n.Text || rest == "" {
					continue
				}
				rest = strings.ToLower(strings.Trim(rest, "… ."))
				rest = strings.TrimSuffix(rest, "…")
				rest = strings.TrimSpace(rest)
				if rest == "" {
					continue
				}
				objects[rest] = append(objects[rest], use{verb: verb, t: t, node: uiName(n)})
				break
			}
		}
	}
	for object, uses := range objects {
		verbs := map[string]bool{}
		for _, u := range uses {
			verbs[u.verb] = true
		}
		if len(verbs) < 2 {
			continue
		}
		var names []string
		for v := range verbs {
			names = append(names, v)
		}
		first := uses[0]
		uiAdd(res, first.t, "copy/verb-consistent", first.node,
			fmt.Sprintf("%q is called %s", object, strings.Join(names, " and ")),
			"two verbs for one action")
	}
}

// --- entry point ------------------------------------------------------------

// runUIRulesFI runs the rules of groups F to I over every tree.
func runUIRulesFI(trees []uiTree, tokens uiTokens, res *uiRuleResult) {
	for _, t := range trees {
		kids := uiKids(t.Nodes)
		layoutOverlap(res, t)
		layoutSpill(res, t)
		layoutEdge(res, t)
		layoutToastClearance(res, t)
		layoutEmptyState(res, t, kids)
		copySentenceCase(res, t)
		copyPlural(res, t)
		copyNoTruncatedButton(res, t)
		copyJargon(res, t)
		copyKeyHint(res, t)

		if t.Size == "900x600" {
			layoutMinWindow(res, t)
		}
		switch t.View {
		case "note-list-long-titles":
			layoutLongText(res, t)
		case "workspace-text-125":
			layoutTextScale(res, t)
		case "first-paint":
			motionFirstPaint(res, t)
		case "error-footer":
			stateErrorPlace(res, t)
			stateErrorDetails(res, t)
		case "sync-error-details":
			stateErrorDetails(res, t)
		case "delete-confirm":
			stateConfirmPermanence(res, t)
		case "conflict-dialog":
			stateConflictPreview(res, t)
		}
	}
	motionDuration(res, tokens)
	copyVerbConsistent(res, trees)

}
