//go:build uicheck

package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// The rules of groups A to E of uicheck-rules.md: grid and spacing,
// alignment, type, colour and contrast, targets and pointer. Each rule is a
// function over one laid-out tree, plus the app's tokens. The ids, the
// severities and the numbers are the file's; uiAdd looks the severity up.

// uiCapAE bounds how many findings one rule reports for one tree, so a noisy
// rule cannot drown the report. The last finding says the list was cut.
const uiCapAE = 40

// uiCapCount counts the findings of one rule in one tree.
type uiCapCount struct {
	shown, total int
}

// uiFail records one failed check under the cap.
func uiFail(res *uiRuleResult, t uiTree, rule, node, measured, threshold string, c *uiCapCount) {
	c.total++
	if c.shown >= uiCapAE {
		return
	}
	c.shown++
	if c.shown == uiCapAE && c.total > uiCapAE {
		measured += fmt.Sprintf(" (capped at %d; more follow)", uiCapAE)
	}
	uiAdd(res, t, rule, node, measured, threshold)
}

// runUIRulesAE runs groups A to E over every tree.
func runUIRulesAE(trees []uiTree, tokens uiTokens, res *uiRuleResult) {
	for _, t := range trees {
		if len(t.Nodes) == 0 {
			continue
		}
		idx := uiIndex(t.Nodes)
		kids := uiKids(t.Nodes)
		ruleGrid4px(res, t, idx, kids)
		ruleGridScale(res, t, idx, kids)
		rulePadScale(res, t, idx, kids)
		rulePaddingSymmetry(res, t, idx, kids)
		ruleInsetSymmetry(res, t, idx, kids)
		ruleSurfacePadding(res, t, idx, kids)
		ruleVisibleInset(res, t, idx, kids)
		ruleGutterEqual(res, t, idx, kids)
		rulePaneInner(res, t, idx, kids)
		ruleNoteListInset(res, t, idx, kids)
		ruleRailChoiceInset(res, t, idx, kids)
		ruleSettingsScrollGutter(res, t, idx, kids)
		ruleSettingsScrollbarClearance(res, t, idx, kids)
		ruleSettingsInset(res, t, idx, kids)
		ruleSettingsFlat(res, t, idx, kids)
		ruleSettingsSidebarFlat(res, t, idx, kids)
		ruleSettingsFixedFooter(res, t, idx, kids)
		ruleSettingsTokenRow(res, t, idx, kids)
		ruleSettingsRows(res, t, idx, kids)
		ruleInputInset(res, t, idx, kids)
		ruleEditorMetaBar(res, t, idx, kids)
		ruleOnboardingVisible(res, t, idx, kids)
		ruleRailDrawer(res, t, idx, kids)
		ruleRailSection(res, t, idx, kids)
		ruleControlFace(res, t, idx, kids)
		ruleSettingsDuplicateCopy(res, t, idx, kids)
		ruleSettingsQuietCopy(res, t, idx, kids)
		ruleTooltipRepeats(res, t, idx, kids)
		ruleConflictStatus(res, t, idx, kids)
		ruleRailLabels(res, t, idx, kids)
		ruleSingleBoundary(res, t, idx, kids)
		ruleMenuSpacing(res, t, idx, kids)
		ruleSurfaceGlass(res, t, idx, kids)
		ruleRowHeight(res, t, idx, kids)
		ruleControlHeight(res, t, idx, kids)

		ruleColumnEdge(res, t, idx, kids)
		ruleDialogCard(res, t, idx, kids)
		ruleCardField(res, t, idx, kids)
		ruleBaseline(res, t, idx, kids)
		ruleCenter(res, t, idx, kids)
		ruleIconText(res, t, idx, kids)
		ruleTrailing(res, t, idx, kids)
		ruleHeadingBody(res, t, idx, kids)

		ruleTokenSize(res, t, tokens, idx, kids)
		ruleMinSize(res, t, idx, kids)
		ruleLineHeight(res, t, idx, kids)
		ruleTruncate(res, t, idx, kids)
		ruleMeasure(res, t, idx, kids)
		ruleWrapHeight(res, t, idx, kids)
		ruleHeadingOrder(res, t, tokens, idx, kids)

		ruleContrastText(res, t, idx, kids)
		ruleContrastSpan(res, t, idx, kids)
		ruleContrastPlaceholder(res, t, idx, kids)
		ruleContrastNonText(res, t, idx, kids)
		ruleSearchHighlight(res, t, idx, kids)
		ruleContrastDisabled(res, t, idx, kids)
		ruleTokenOnly(res, t, tokens, idx, kids)
		rulePureEnds(res, t, idx, kids)

		ruleRadiusScale(res, t, idx, kids)
		ruleBorderWidth(res, t, idx, kids)
		ruleBorderNestedSurface(res, t, idx, kids)
		ruleSecretPlaceholder(res, t, idx, kids)
		ruleOverflowCue(res, t, idx, kids)
		ruleMacOSMin(res, t, idx, kids)
		ruleTinyGap(res, t, idx, kids)
		rulePaddingBezel(res, t, idx, kids)
		ruleInvisibleHit(res, t, idx, kids)
		ruleCursor(res, t, idx, kids)
	}

	// Two rules of this half cannot be measured from one frame of a tree.
	// Both stay in the report, marked, rather than being dropped or faked.
}

// uiKids maps a parent's id to the places of its children.
func uiKids(nodes []uiNode) map[uint64][]int {
	m := make(map[uint64][]int, len(nodes))
	for i, n := range nodes {
		m[n.Parent] = append(m[n.Parent], i)
	}
	return m
}

// uiDesc reports whether any descendant of a node paints text, and the
// descendant that does.
func uiDescText(nodes []uiNode, kids map[uint64][]int, id uint64) (uiNode, bool) {
	stack := append([]int(nil), kids[id]...)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if uiText(nodes[i]) && uiShown(nodes[i]) {
			return nodes[i], true
		}
		stack = append(stack, kids[nodes[i].ID]...)
	}
	return uiNode{}, false
}

// uiFramed reports whether a node paints a frame of its own: a fill, a
// border or a rounded surface.
func uiFramed(n uiNode) bool {
	return n.Background != "" || n.BorderColour != "" || n.Border[0] > 0 || n.Border[1] > 0
}

// uiBordered reports whether a node paints a border.
func uiBordered(n uiNode) bool {
	return n.Border[0] > 0 || n.Border[1] > 0 || n.Border[2] > 0 || n.Border[3] > 0
}

// uiRowKids reports whether a parent's children sit side by side: they share
// one y closely and differ in x.
func uiRowKids(nodes []uiNode, list []int) bool {
	if len(list) < 2 {
		return false
	}
	first := nodes[list[0]]
	spreadY, spreadX := float32(0), float32(0)
	for _, i := range list[1:] {
		d := nodes[i].Y - first.Y
		spreadY = max(spreadY, float32(math.Abs(float64(d))))
		e := nodes[i].X - first.X
		spreadX = max(spreadX, float32(math.Abs(float64(e))))
	}
	return spreadY <= 4 && spreadX > 4
}

// uiColumnKids reports whether a parent's children stack: they share one x
// closely and differ in y.
func uiColumnKids(nodes []uiNode, list []int) bool {
	if len(list) < 2 {
		return false
	}
	first := nodes[list[0]]
	spreadX, spreadY := float32(0), float32(0)
	for _, i := range list[1:] {
		d := nodes[i].X - first.X
		spreadX = max(spreadX, float32(math.Abs(float64(d))))
		e := nodes[i].Y - first.Y
		spreadY = max(spreadY, float32(math.Abs(float64(e))))
	}
	return spreadX <= 4 && spreadY > 4
}

// --- A. Grid and spacing -----------------------------------------------------

// grid/4px: padding, gaps, line heights and border widths sit on the 4px
// grid. A 1 or 2px border is allowed. Box position and size follow text
// metrics and auto layout, so absolute edges are not spacing tokens and are
// not checked here; spacing values are.
func ruleGrid4px(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		var bad []string
		check := func(name string, v float32) {
			if v != 0 && !uiMod4(v) {
				bad = append(bad, name+" "+uiFmt(v))
			}
		}
		check("pad top", n.Pad[0])
		check("pad right", n.Pad[1])
		check("pad bottom", n.Pad[2])
		check("pad left", n.Pad[3])
		check("gap x", n.GapX)
		check("gap y", n.GapY)
		if uiText(n) {
			check("line height", n.LineHeight)
		}
		for _, b := range n.Border {
			if b > 0 && b != 1 && b != 2 && !uiMod4(b) {
				bad = append(bad, "border "+uiFmt(b))
			}
		}
		if len(bad) > 0 {
			uiFail(res, t, "grid/4px", uiName(n), strings.Join(bad, ", "), "mod 4 = 0, or a 1-2px border", &c)
		}
	}
}

// grid/scale: padding and gaps come from the token scale.
func ruleGridScale(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	onScale := func(v float32) bool {
		switch v {
		case 0, 4, 8, 12, 16, 24, 32, 48:
			return true
		}
		return false
	}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		var bad []string
		for i, name := range []string{"pad top", "pad right", "pad bottom", "pad left"} {
			if !onScale(n.Pad[i]) {
				bad = append(bad, name+" "+uiFmt(n.Pad[i]))
			}
		}
		if !onScale(n.GapX) {
			bad = append(bad, "gap x "+uiFmt(n.GapX))
		}
		if !onScale(n.GapY) {
			bad = append(bad, "gap y "+uiFmt(n.GapY))
		}
		if len(bad) > 0 {
			uiFail(res, t, "grid/scale", uiName(n), strings.Join(bad, ", "), "one of 4, 8, 12, 16, 24, 32, 48", &c)
		}
	}
}

// space/padding-symmetry: a container's top and bottom padding agree, and so
// do its left and right.
func rulePaddingSymmetry(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || len(kids[n.ID]) == 0 {
			continue
		}
		if d := float32(math.Abs(float64(n.Pad[0] - n.Pad[2]))); d >= 1 {
			uiFail(res, t, "space/padding-symmetry", uiName(n),
				"pad top "+uiFmt(n.Pad[0])+", bottom "+uiFmt(n.Pad[2]), "1px", &c)
			continue
		}
		if d := float32(math.Abs(float64(n.Pad[1] - n.Pad[3]))); d >= 1 {
			uiFail(res, t, "space/padding-symmetry", uiName(n),
				"pad left "+uiFmt(n.Pad[3])+", right "+uiFmt(n.Pad[1]), "1px", &c)
		}
	}
}

// uiInsetTolerance is one spacing step. A surface may differ by this much
// between its top and side inset; a larger difference is a drift.
const uiInsetTolerance = space1

// uiInsetExempt is one deliberate exception to space/inset-symmetry. The
// reason is kept beside the match so the report and the next reader can see
// why the case is allowed instead of loosening the rule for every node.
type uiInsetExempt struct {
	name, reason string
	match        func(t uiTree, idx map[uint64]int, n uiNode) bool
}

// uiInsetExempts are the deliberate exceptions: fixed-height list rows,
// dense controls, chrome rows and rendered Markdown blocks. Each keeps a
// reason; the rule itself stays at one 4 DIP tolerance for everything else.
var uiInsetExempts = []uiInsetExempt{
	{"note-list chrome", "the note-list header, footer, bulk bar and virtual list hug fixed-height controls: 4 DIP vertical air, 12 DIP horizontal inset", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		switch n.Key {
		case "notes-header", "notes-footer", "bulk-bar", "note-list":
			return true
		}
		return false
	}},
	{"note-list rows", "list rows are a fixed 36 DIP high: the row height supplies the vertical air, and the 12 DIP side inset shares the list gutter", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return uiAncestorKey(t, idx, n, "note-list") && n.H <= rowHeight+0.5 &&
			n.Pad[0] == 0 && n.Pad[2] == 0 && n.Pad[3] == noteListInset && n.Pad[1] == noteListInset
	}},
	{"rail rows", "rail rows are a fixed 32 DIP high around a chosen pill: 12 DIP horizontal inset and no vertical padding", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return uiAncestorKey(t, idx, n, "rail-scroll") && n.H <= 36 &&
			n.Pad[0] == 0 && n.Pad[2] == 0 && n.Pad[3] == 12 && n.Pad[1] == 12
	}},
	{"rail chrome", "the rail titlebar and section header match the 44 DIP chrome row and carry only horizontal inset", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return n.Key == "rail-titlebar" || n.Key == "rail-header"
	}},
	{"top bar chrome", "the titlebar and narrow search row match the window chrome height and carry only horizontal inset", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		switch n.Key {
		case "topbar-header", "narrow-topbar", "narrow-search":
			return true
		}
		return false
	}},
	{"search controls", "the search field row and its shortcut badge center their content in fixed 34 DIP and 20 DIP heights", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return n.Key == "search-kbd" || uiAncestorKey(t, idx, n, "search-field")
	}},
	{"single-line controls and banners", "buttons, pills, segmented options and banners use a compact 4 or 8 DIP vertical inset with a wider 12 or 16 DIP horizontal inset so one line fits the control height", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		rounded := n.Radius <= radiusControl || uiNear(n.Radius, metaPillRadius, 0.01)
		return rounded && n.H <= 40 && n.Pad[0] == n.Pad[2] && n.Pad[0] > 0 &&
			n.Pad[1] == n.Pad[3] && n.Pad[1] > n.Pad[0]
	}},
	{"settings actions", "the right-aligned dialog actions share the form's right edge; the row is right-aligned on purpose and the buttons carry their own height", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return n.Key == "settings-actions"
	}},
	{"markdown preview blocks", "rendered Markdown blockquotes and code-block headers keep the renderer's 16 DIP typographic inset and tight vertical pad; they are content typography, not app cards", func(t uiTree, idx map[uint64]int, n uiNode) bool {
		return uiAncestorKey(t, idx, n, "preview-box") && (n.Pad[3] >= 16 || n.Pad[1] >= 16)
	}},
}

// uiAncestorKey reports whether key is on a node's ancestor chain.
func uiAncestorKey(t uiTree, idx map[uint64]int, n uiNode, key string) bool {
	for p, ok := idx[n.Parent]; ok; {
		a := t.Nodes[p]
		if a.ID == n.ID {
			return false
		}
		if a.Key == key {
			return true
		}
		next, ok := idx[a.Parent]
		if !ok || next == p {
			return false
		}
		p = next
	}
	return false
}

// uiInsetExemptFor returns the exception that covers n, if any.
func uiInsetExemptFor(t uiTree, idx map[uint64]int, n uiNode) (uiInsetExempt, bool) {
	for _, e := range uiInsetExempts {
		if e.match(t, idx, n) {
			return e, true
		}
	}
	return uiInsetExempt{}, false
}

// space/inset-symmetry: a padded container's top inset matches its side
// inset, and the leading text starts on that side inset. Fixed-height rows,
// dense controls, chrome rows and rendered Markdown blocks are explicit
// exceptions above; the rule itself keeps one 4 DIP tolerance.
func ruleInsetSymmetry(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || len(kids[n.ID]) == 0 {
			continue
		}
		if n.Pad[3] <= 0 && n.Pad[1] <= 0 {
			continue
		}
		if _, exempt := uiInsetExemptFor(t, idx, n); exempt {
			continue
		}
		if !uiNear(n.Pad[0], n.Pad[3], uiInsetTolerance) || !uiNear(n.Pad[0], n.Pad[1], uiInsetTolerance) {
			uiFail(res, t, "space/inset-symmetry", uiName(n),
				fmt.Sprintf("pad top %s, left %s, right %s", uiFmt(n.Pad[0]), uiFmt(n.Pad[3]), uiFmt(n.Pad[1])),
				fmt.Sprintf("top within %s DIP of the sides", uiFmt(uiInsetTolerance)), &c)
		}
		// The leading text of a padded container starts on its side inset.
		// A centered label is aligned to the middle, not to the left edge.
		var first *uiNode
		for _, ci := range kids[n.ID] {
			child := t.Nodes[ci]
			if !uiShown(child) {
				continue
			}
			if first == nil || child.X < first.X {
				copy := child
				first = &copy
			}
		}
		if first == nil || !uiText(*first) || (first.TextAlign != "" && first.TextAlign != "start" && first.TextAlign != "left") {
			continue
		}
		left := n.X + n.Border[3] + n.Pad[3]
		right := n.X + n.W - n.Border[1] - n.Pad[1]
		if !uiNear(first.X, left, 1) && !uiNear(first.X-left, right-(first.X+first.W), 2) {
			uiFail(res, t, "space/inset-symmetry", uiName(*first),
				fmt.Sprintf("text left %s, container content left %s", uiFmt(first.X), uiFmt(left)),
				"the container's side inset", &c)
		}
	}
}

// uiPaintsInsetEdge reports whether a node leaves visible ink or a visible
// frame in the layout tree. Layout-only wrappers are skipped, so a full-width
// wrapper cannot hide a one-sided gutter.
func uiPaintsInsetEdge(n uiNode) bool {
	if !uiShown(n) || n.W <= 0 || n.H <= 0 {
		return false
	}
	if uiText(n) || strings.TrimSpace(n.InkText) != "" || n.Icon || n.Clickable || uiBordered(n) {
		return true
	}
	if n.Background != "" {
		if _, _, _, a, ok := uiRGBA(n.Background); !ok || a > 0 {
			return true
		}
	}
	return false
}

// uiEdgeBounds returns the painted (or direct) horizontal bounds of a node's
// visible children. Painted bounds read the real boxes of the controls and
// text, not the padding declared on an ancestor wrapper.
func uiEdgeBounds(t uiTree, kids map[uint64][]int, root uiNode, painted bool) (minX, maxX float32, ok bool) {
	take := func(n uiNode) {
		if painted && !uiPaintsInsetEdge(n) {
			return
		}
		if !uiShown(n) || n.W <= 0 || n.H <= 0 {
			return
		}
		if !ok {
			minX, maxX, ok = n.X, n.X+n.W, true
			return
		}
		minX, maxX = min(minX, n.X), max(maxX, n.X+n.W)
	}
	stack := append([]int(nil), kids[root.ID]...)
	seen := map[uint64]bool{root.ID: true}
	if !painted {
		for _, ci := range stack {
			take(t.Nodes[ci])
		}
		return minX, maxX, ok
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := t.Nodes[i]
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		take(n)
		stack = append(stack, kids[n.ID]...)
	}
	return minX, maxX, ok
}

// space/visible-inset compares the true left and right edge gaps of visible
// content, not the padding declared on a wrapper. A scroll column with a
// right-only gutter, a right-aligned footer that drifts from the fields, or a
// reading column stuck to the left of a wide card all fail. Direct-child
// surfaces check their visible children; the reading columns check the box of
// the measure itself inside its parent.
func ruleVisibleInset(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, key := range []string{"settings-fields", "settings-nav", "note-list"} {
		parent, ok := uiKeyNode(t, key)
		if !ok || !uiShown(parent) {
			continue
		}
		minX, maxX, ok := uiEdgeBounds(t, kids, parent, false)
		if !ok {
			continue
		}
		cx, _, cw, _ := uiContentBox(parent)
		left := max(float32(0), minX-cx)
		right := max(float32(0), (cx+cw)-maxX)
		wantRight := left
		if key == "settings-fields" {
			// The scrollbar lane is deliberate right-hand room, not a drift:
			// the form column starts at the scroll edge and leaves the bar
			// its own gutter on the right.
			wantRight = left + settingsScrollGutter
		}
		if float32(math.Abs(float64(right-wantRight))) > 2 {
			uiFail(res, t, "space/visible-inset", uiName(parent),
				fmt.Sprintf("visible content left gap %s, right gap %s", uiFmt(left), uiFmt(right)),
				"2px between the left and right edge gaps (plus the scrollbar gutter)", &c)
		}
	}
	if title, ok := uiKeyNode(t, "settings-title"); ok && uiShown(title) {
		if minX, _, have := uiEdgeBounds(t, kids, title, true); have {
			cx, _, _, _ := uiContentBox(title)
			if lead := minX - cx; lead > 2 {
				uiFail(res, t, "space/visible-inset", "settings-title",
					fmt.Sprintf("visible content starts %s after the title edge", uiFmt(lead)),
					"on the dialog content spine", &c)
			}
		}
	}
	if actions, ok := uiKeyNode(t, "settings-actions"); ok && uiShown(actions) {
		if _, maxX, have := uiEdgeBounds(t, kids, actions, true); have {
			cx, _, cw, _ := uiContentBox(actions)
			if trail := (cx + cw) - maxX; trail > 2 {
				uiFail(res, t, "space/visible-inset", "settings-actions",
					fmt.Sprintf("visible content ends %s before the footer edge", uiFmt(trail)),
					"on the dialog content spine", &c)
			}
		}
	}
	for _, n := range t.Nodes {
		if !uiShown(n) || n.W <= 0 {
			continue
		}
		measure := n.Key == "preview-measure" || n.Key == "editor-header-column" ||
			n.Key == "writing-tools-measure" || strings.HasPrefix(n.Key, "body:")
		if !measure {
			continue
		}
		pi, ok := idx[n.Parent]
		if !ok {
			continue
		}
		px, _, pw, _ := uiContentBox(t.Nodes[pi])
		left := n.X - px
		right := (px + pw) - (n.X + n.W)
		if float32(math.Abs(float64(left-right))) > 2 {
			uiFail(res, t, "space/visible-inset", uiName(n),
				fmt.Sprintf("reading column left gap %s, right gap %s", uiFmt(left), uiFmt(right)),
				"2px between the left and right gaps", &c)
		}
	}
}

// space/gutter-equal: in a row, the space before a framed element equals the
// space after it.
func ruleGutterEqual(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		list := kids[n.ID]
		if len(list) < 2 || !uiRowKids(t.Nodes, list) {
			continue
		}
		order := append([]int(nil), list...)
		sort.Slice(order, func(a, b int) bool { return t.Nodes[order[a]].X < t.Nodes[order[b]].X })
		for k := 1; k < len(order)-1; k++ {
			mid := t.Nodes[order[k]]
			if !uiFramed(mid) || mid.W <= 0 {
				continue
			}
			prev, next := t.Nodes[order[k-1]], t.Nodes[order[k+1]]
			left := mid.X - (prev.X + prev.W)
			right := next.X - (mid.X + mid.W)
			if left < 0 || right < 0 {
				continue
			}
			if float32(math.Abs(float64(left-right))) > 2 {
				uiFail(res, t, "space/gutter-equal", uiName(mid),
					fmt.Sprintf("gutter left %s, right %s", uiFmt(left), uiFmt(right)), "2px", &c)
			}
		}
	}
}

// uiPaneKeys are the three panes' scroll and body containers, by key.
var uiPaneKeys = map[string]bool{
	"rail-scroll":  true,
	"list-scroll":  true,
	"writing":      true,
	"preview-box":  true,
	"empty-editor": true,
}

// space/pane-inner: the panes share one inner padding value per size.
func rulePaneInner(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	type pane struct {
		name string
		pad  float32
	}
	var panes []pane
	for _, n := range t.Nodes {
		if uiPaneKeys[n.Key] && uiShown(n) {
			panes = append(panes, pane{uiName(n), n.Pad[3]})
		}
	}
	if len(panes) < 2 {
		return
	}
	first := panes[0].pad
	for _, p := range panes[1:] {
		if !uiNear(p.pad, first, 0.5) {
			uiFail(res, t, "space/pane-inner", p.name,
				fmt.Sprintf("inner pad %s, %s has %s", uiFmt(p.pad), panes[0].name, uiFmt(first)), "0", &c)
		}
	}
}

// uiKeyNode returns the first shown node with key.
func uiKeyNode(t uiTree, key string) (uiNode, bool) {
	for _, n := range t.Nodes {
		if n.Key == key && uiShown(n) {
			return n, true
		}
	}
	return uiNode{}, false
}

// uiSubtree returns the places of every descendant of id.
func uiSubtree(nodes []uiNode, kids map[uint64][]int, id uint64) []int {
	var out []int
	stack := append([]int(nil), kids[id]...)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out = append(out, i)
		stack = append(stack, kids[nodes[i].ID]...)
	}
	return out
}

// uiLeftText returns the leftmost visible text descendant of id.
func uiLeftText(nodes []uiNode, kids map[uint64][]int, id uint64) (uiNode, bool) {
	var best uiNode
	found := false
	for _, i := range uiSubtree(nodes, kids, id) {
		n := nodes[i]
		if !uiText(n) || !uiShown(n) {
			continue
		}
		if !found || n.X < best.X {
			best, found = n, true
		}
	}
	return best, found
}

// align/note-list-inset: the note list's search field spans the list card,
// while the header controls, rows (and their pills) and footer share one
// left/right inset, written down as noteListInset. The search field keeps the
// card's edges in both the wide and narrow layouts.
func ruleNoteListInset(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	pane, pok := uiKeyNode(t, "notes-pane")
	if !pok {
		return
	}
	header, hok := uiKeyNode(t, "notes-header")
	list, lok := uiKeyNode(t, "note-list")
	footer, fok := uiKeyNode(t, "notes-footer")
	if !hok || !lok || !fok {
		return
	}
	inner := func(n uiNode) (float32, float32) {
		return n.X + n.Border[3] + n.Pad[3], n.X + n.W - n.Border[1] - n.Pad[1]
	}
	for _, item := range []struct {
		name string
		n    uiNode
	}{{"notes-header", header}, {"note-list", list}, {"notes-footer", footer}} {
		if !uiNear(item.n.Pad[3], noteListInset, 0.5) || !uiNear(item.n.Pad[1], noteListInset, 0.5) {
			uiFail(res, t, "align/note-list-inset", item.name,
				fmt.Sprintf("pad left %s, right %s", uiFmt(item.n.Pad[3]), uiFmt(item.n.Pad[1])),
				fmt.Sprintf("shared inset %s", uiFmt(noteListInset)), &c)
		}
	}
	left, right := inner(header)
	for _, item := range []struct {
		name string
		n    uiNode
	}{{"note-list", list}, {"notes-footer", footer}} {
		l, r := inner(item.n)
		if !uiNear(l, left, 0.5) || !uiNear(r, right, 0.5) {
			uiFail(res, t, "align/note-list-inset", item.name,
				fmt.Sprintf("content edges %s..%s, header %s..%s", uiFmt(l), uiFmt(r), uiFmt(left), uiFmt(right)),
				"the shared header edge", &c)
		}
	}
	rowW := right - left
	for _, di := range uiSubtree(t.Nodes, kids, list.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || n.Key == "" || !uiNear(n.H, rowHeight, 0.5) || !uiNear(n.W, rowW, 0.5) {
			continue
		}
		if !uiNear(n.X, left, 0.5) || !uiNear(n.X+n.W, right, 0.5) {
			uiFail(res, t, "align/note-list-inset", uiName(n),
				fmt.Sprintf("row pill %s..%s, shared %s..%s", uiFmt(n.X), uiFmt(n.X+n.W), uiFmt(left), uiFmt(right)),
				"the note-list inset", &c)
		}
	}
	// The footer status dot and its text start on the same gutter as the
	// header and rows, instead of drifting inward with their own gap.
	if dot, ok := uiKeyNode(t, "footer-status-dot"); ok {
		if !uiNear(dot.X, left, 0.5) || dot.X+dot.W > right+0.5 {
			uiFail(res, t, "align/note-list-inset", "footer-status-dot",
				fmt.Sprintf("dot %s..%s, shared %s..%s", uiFmt(dot.X), uiFmt(dot.X+dot.W), uiFmt(left), uiFmt(right)),
				"the shared note-list gutter", &c)
		}
		if txt, ok := uiKeyNode(t, "footer-status-text"); ok {
			if txt.X < dot.X+dot.W || txt.X+txt.W > right+0.5 {
				uiFail(res, t, "align/note-list-inset", "footer-status-text",
					fmt.Sprintf("text %s..%s after dot ending %s, shared right %s", uiFmt(txt.X), uiFmt(txt.X+txt.W), uiFmt(dot.X+dot.W), uiFmt(right)),
					"beside the status dot inside the gutter", &c)
			}
		}
	}
	search, sok := uiKeyNode(t, "search-field")
	if sok {
		cardLeft := pane.X
		cardRight := pane.X + pane.W
		if !uiNear(search.X, cardLeft, 0.5) || !uiNear(search.X+search.W, cardRight, 0.5) {
			uiFail(res, t, "align/note-list-inset", "search-field",
				fmt.Sprintf("search %s..%s, card %s..%s", uiFmt(search.X), uiFmt(search.X+search.W), uiFmt(cardLeft), uiFmt(cardRight)),
				"the note-list card edge", &c)
		}
		if kbd, ok := uiKeyNode(t, "search-kbd"); ok {
			if kbd.X < search.X-0.5 || kbd.X+kbd.W > search.X+search.W+0.5 || kbd.Y < search.Y-0.5 || kbd.Y+kbd.H > search.Y+search.H+0.5 {
				uiFail(res, t, "align/note-list-inset", "search-kbd",
					fmt.Sprintf("badge %s..%s x %s..%s inside field %s..%s x %s..%s",
						uiFmt(kbd.X), uiFmt(kbd.X+kbd.W), uiFmt(kbd.Y), uiFmt(kbd.Y+kbd.H),
						uiFmt(search.X), uiFmt(search.X+search.W), uiFmt(search.Y), uiFmt(search.Y+search.H)),
					"inside the search field", &c)
			}
		}
	}
}

// align/editor-meta-bar: the editor meta bar starts on the title/body spine and
// every item in it (the notebook, tags, todo, timestamp, Edit/Preview and the
// actions trigger) shares the 28 DIP geometry of metaPill. Interactive pills
// paint a flat fill; the non-interactive metadata (hdr-meta) keeps the
// geometry but paints no fill or border and is not clickable, so it reads as
// metadata rather than a button. A bare text or control outside a pill, or a
// pill with another height, radius or inset, fails.
func ruleEditorMetaBar(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	bar, ok := uiKeyNode(t, "editor-meta-bar")
	if !ok {
		return
	}
	context, cok := uiKeyNode(t, "editor-meta-context")
	if !cok {
		uiFail(res, t, "align/editor-meta-bar", "editor-meta-context", "missing", "the meta bar's context row", &c)
		return
	}
	if title, tok := uiKeyNode(t, "title-field"); tok && !uiNear(context.X, title.X, 0.5) {
		uiFail(res, t, "align/editor-meta-bar", "editor-meta-context",
			fmt.Sprintf("meta left %s, title left %s", uiFmt(context.X), uiFmt(title.X)),
			"the title and body spine", &c)
	}
	if start := bar.X + bar.Border[3] + bar.Pad[3]; !uiNear(context.X, start, 0.5) {
		uiFail(res, t, "align/editor-meta-bar", "editor-meta-context",
			fmt.Sprintf("meta left %s, bar inset %s", uiFmt(context.X), uiFmt(start)),
			"the bar's own content start", &c)
	}
	pillKeys := []string{"hdr-move", "hdr-tags", "hdr-todo", "hdr-meta", "hdr-mode", "note-actions"}
	wanted := map[string]bool{}
	for _, k := range pillKeys {
		wanted[k] = true
	}
	pills := map[uint64]string{}
	byKey := map[string]uiNode{}
	for _, di := range uiSubtree(t.Nodes, kids, bar.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || !wanted[n.Key] {
			continue
		}
		pills[n.ID] = n.Key
		byKey[n.Key] = n
	}
	for _, k := range []string{"hdr-move", "hdr-tags", "hdr-mode", "note-actions"} {
		if _, ok := byKey[k]; !ok {
			uiFail(res, t, "align/editor-meta-bar", k, "missing", "one pill of the meta bar", &c)
		}
	}
	minX, haveChild := float32(0), false
	for _, ci := range kids[context.ID] {
		child := t.Nodes[ci]
		if !uiShown(child) {
			continue
		}
		if !haveChild || child.X < minX {
			minX, haveChild = child.X, true
		}
	}
	if haveChild && !uiNear(minX, context.X, 0.5) {
		uiFail(res, t, "align/editor-meta-bar", "editor-meta-context",
			fmt.Sprintf("first control left %s, context left %s", uiFmt(minX), uiFmt(context.X)),
			"the meta bar's content start", &c)
	}
	for _, k := range pillKeys {
		n, ok := byKey[k]
		if !ok {
			continue
		}
		var bad []string
		if !uiNear(n.H, metaPillHeight, 0.5) {
			bad = append(bad, "height "+uiFmt(n.H))
		}
		if !uiNear(n.Radius, metaPillRadius, 0.01) {
			bad = append(bad, "radius "+uiFmt(n.Radius))
		}
		if !uiNear(n.Pad[0], metaPillPadY, 0.5) || !uiNear(n.Pad[2], metaPillPadY, 0.5) ||
			!uiNear(n.Pad[1], metaPillPadX, 0.5) || !uiNear(n.Pad[3], metaPillPadX, 0.5) {
			bad = append(bad, fmt.Sprintf("pad [%s %s %s %s]", uiFmt(n.Pad[0]), uiFmt(n.Pad[1]), uiFmt(n.Pad[2]), uiFmt(n.Pad[3])))
		}
		if k == "hdr-meta" {
			if n.Clickable {
				bad = append(bad, "clickable metadata")
			}
			if n.Background != "" {
				bad = append(bad, "metadata painted as a control pill")
			}
			if n.Border[0] != 0 || n.Border[1] != 0 || n.Border[2] != 0 || n.Border[3] != 0 {
				bad = append(bad, "border")
			}
		} else {
			if n.Border[0] != 0 || n.Border[1] != 0 || n.Border[2] != 0 || n.Border[3] != 0 {
				bad = append(bad, "border")
			}
			if uiGroupAncestor(t, idx, n) {
				if strings.Contains(n.Material, "glass") {
					bad = append(bad, "pane doubles the group glass")
				}
			} else {
				if n.Background == "" {
					bad = append(bad, "no pill fill")
				}
				if !strings.Contains(n.Material, "glass") {
					bad = append(bad, "no glass material")
				}
				if !strings.Contains(n.Material, "interactive") {
					bad = append(bad, "not interactive glass")
				}
			}
		}
		if !uiNear(n.GapX, metaPillGap, 0.5) {
			bad = append(bad, "gap "+uiFmt(n.GapX))
		}
		if len(bad) > 0 {
			uiFail(res, t, "align/editor-meta-bar", uiName(n), strings.Join(bad, ", "), "the shared meta pill recipe", &c)
		}
	}
	for _, di := range uiSubtree(t.Nodes, kids, bar.ID) {
		if !uiText(t.Nodes[di]) || !uiShown(t.Nodes[di]) {
			continue
		}
		inside := false
		for cur := t.Nodes[di]; ; {
			if _, ok := pills[cur.ID]; ok {
				inside = true
				break
			}
			if cur.ID == bar.ID || cur.Parent == 0 || cur.Parent == cur.ID {
				break
			}
			pi, ok := idx[cur.Parent]
			if !ok || pi == di {
				break
			}
			cur = t.Nodes[pi]
		}
		if !inside {
			uiFail(res, t, "align/editor-meta-bar", uiName(t.Nodes[di]), "bare text outside a pill", "one of the shared meta pills", &c)
		}
	}
}

// align/conflict-status: the conflict status is a label on the title spine,
// not a third outlined control beside Resolve conflict and View original. It
// keeps the 28 DIP height of the actions but paints no border or fill and
// takes no click.
func ruleConflictStatus(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	status, ok := uiKeyNode(t, "conflict-status")
	if !ok || !uiShown(status) {
		return
	}
	var c uiCapCount
	var bad []string
	if status.Clickable {
		bad = append(bad, "clickable")
	}
	if status.Border[0] != 0 || status.Border[1] != 0 || status.Border[2] != 0 || status.Border[3] != 0 {
		bad = append(bad, "border")
	}
	if status.Background != "" {
		bad = append(bad, "fill")
	}
	if !uiNear(status.H, metaPillHeight, 0.5) {
		bad = append(bad, "height "+uiFmt(status.H))
	}
	if title, tok := uiKeyNode(t, "title-field"); tok && !uiNear(status.X, title.X, 0.5) {
		bad = append(bad, fmt.Sprintf("left %s, title left %s", uiFmt(status.X), uiFmt(title.X)))
	}
	if len(bad) > 0 {
		uiFail(res, t, "align/conflict-status", "conflict-status", strings.Join(bad, ", "),
			"a plain status label on the title spine", &c)
	}
}

// align/rail-labels: the top-level rail rows (All notes, Conflicts) and tag
// rows put their labels on one icon-column edge. The tag # flag takes the same
// slot width as an icon instead of shifting its label left; notebook tree rows
// keep their own arrow-gutter indent.
func ruleRailLabels(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	type railLabel struct {
		name string
		x    float32
	}
	var labels []railLabel
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Key == "" {
			continue
		}
		if n.Key != "rail:all" && n.Key != "rail:conflicts" && !strings.HasPrefix(n.Key, "rail:tag:") {
			continue
		}
		left, found := float32(0), false
		for _, di := range uiSubtree(t.Nodes, kids, n.ID) {
			d := t.Nodes[di]
			if d.ID == n.ID || !uiShown(d) || !uiText(d) {
				continue
			}
			inFlag := false
			cur := d
			for steps := 0; steps < 64; steps++ {
				if cur.Key == "rail-flag" {
					inFlag = true
					break
				}
				if cur.ID == n.ID || cur.Parent == 0 || cur.Parent == cur.ID {
					break
				}
				pi, ok := idx[cur.Parent]
				if !ok {
					break
				}
				cur = t.Nodes[pi]
			}
			if inFlag {
				continue
			}
			if !found || d.X < left {
				left, found = d.X, true
			}
		}
		if found {
			labels = append(labels, railLabel{name: uiName(n), x: left})
		}
	}
	if len(labels) < 2 {
		return
	}
	base := labels[0].x
	for _, l := range labels[1:] {
		if math.Abs(float64(l.x-base)) > 0.5 {
			uiFail(res, t, "align/rail-labels", l.name,
				fmt.Sprintf("label left %s, first row %s", uiFmt(l.x), uiFmt(base)),
				"one icon-column edge", &c)
		}
	}
}

// space/menu-spacing: every menu panel, heading, row, separator, palette row
// and drawn context menu uses the same recipe: 8 DIP panel inset, 4 DIP panel
// gap, 36 DIP rows with 8/12 padding and 6 DIP radius, a 12 DIP heading inset
// aligned with the labels, and a separator with air on both sides.
func ruleMenuSpacing(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	rowShape := func(n uiNode) bool {
		return uiNear(n.H, menuRowHeight, 0.5) &&
			uiNear(n.Pad[0], menuRowPadY, 0.5) && uiNear(n.Pad[2], menuRowPadY, 0.5) &&
			uiNear(n.Pad[1], menuRowPadX, 0.5) && uiNear(n.Pad[3], menuRowPadX, 0.5) &&
			uiNear(n.Radius, radiusControl, 0.01) && uiNear(n.GapX, menuRowGap, 0.5)
	}
	// drawnRow recognizes a row of a toolkit-drawn menu without depending on
	// every value the rule checks, so a drifted row is still measured.
	drawnRow := func(n uiNode) bool {
		return uiShown(n) && n.Pad[3] > 0 && n.Radius > 0 &&
			(uiNear(n.Radius, radiusControl, 0.01) || (n.H >= 24 && n.H <= 48))
	}
	isMenuKey := func(key string) bool {
		if key == "menu-heading" || key == "menu-separator" {
			return true
		}
		for _, p := range []string{"sort:", "note-action:", "note-tag:", "move:", "saved:", "saved-apply:", "save-current-search"} {
			if strings.HasPrefix(key, p) {
				return true
			}
		}
		return false
	}
	for _, p := range t.Nodes {
		if !uiShown(p) || !p.Overlay || !uiNear(p.Radius, radiusPanel, 0.01) || p.Role == "dialog" {
			continue
		}
		desc := uiSubtree(t.Nodes, kids, p.ID)
		menu := false
		for _, di := range desc {
			if isMenuKey(t.Nodes[di].Key) {
				menu = true
				break
			}
		}
		// Menus drawn by the toolkit (context menus, the sync-target picker)
		// have no app key; their panel is recognised by the shared row shape.
		if !menu {
			for _, ci := range kids[p.ID] {
				child := t.Nodes[ci]
				if !drawnRow(child) {
					continue
				}
				if _, ok := uiDescText(t.Nodes, kids, child.ID); ok {
					menu = true
					break
				}
			}
		}
		if !menu {
			continue
		}
		var panelBad []string
		if !uiNear(p.Pad[0], menuPanelInset, 0.5) || !uiNear(p.Pad[1], menuPanelInset, 0.5) ||
			!uiNear(p.Pad[2], menuPanelInset, 0.5) || !uiNear(p.Pad[3], menuPanelInset, 0.5) {
			panelBad = append(panelBad, fmt.Sprintf("pad [%s %s %s %s]", uiFmt(p.Pad[0]), uiFmt(p.Pad[1]), uiFmt(p.Pad[2]), uiFmt(p.Pad[3])))
		}
		if !uiNear(p.GapX, menuPanelGap, 0.5) || !uiNear(p.GapY, menuPanelGap, 0.5) {
			panelBad = append(panelBad, fmt.Sprintf("gap %s x %s", uiFmt(p.GapX), uiFmt(p.GapY)))
		}
		if len(panelBad) > 0 {
			uiFail(res, t, "space/menu-spacing", uiName(p), strings.Join(panelBad, ", "), "the shared menu panel recipe", &c)
		}
		var rows []uiNode
		var heading *uiNode
		var seps []uiNode
		for _, di := range desc {
			n := t.Nodes[di]
			if !uiShown(n) {
				continue
			}
			switch n.Key {
			case "menu-heading":
				copy := n
				heading = &copy
			case "menu-separator":
				seps = append(seps, n)
			default:
				if n.Parent == p.ID && n.H > 0 && n.H <= 1.5 && n.W > 0 && n.Background != "" && !n.Clickable {
					seps = append(seps, n)
					continue
				}
			}
			if !(n.Clickable || drawnRow(n) || rowShape(n)) || n.Key == "menu-separator" || n.Role == "textbox" || strings.Contains(n.Key, "filter") || n.W <= 0 || n.H <= 0 {
				continue
			}
			if _, ok := uiDescText(t.Nodes, kids, n.ID); ok {
				rows = append(rows, n)
			}
		}
		sort.SliceStable(rows, func(a, b int) bool {
			if rows[a].Y != rows[b].Y {
				return rows[a].Y < rows[b].Y
			}
			return rows[a].X < rows[b].X
		})
		if heading != nil {
			var bad []string
			if !uiNear(heading.Pad[0], menuHeadPadY, 0.5) || !uiNear(heading.Pad[2], menuHeadPadY, 0.5) ||
				!uiNear(heading.Pad[1], menuHeadPadX, 0.5) || !uiNear(heading.Pad[3], menuHeadPadX, 0.5) {
				bad = append(bad, fmt.Sprintf("pad [%s %s %s %s]", uiFmt(heading.Pad[0]), uiFmt(heading.Pad[1]), uiFmt(heading.Pad[2]), uiFmt(heading.Pad[3])))
			}
			if len(rows) > 0 {
				if ht, hok := uiLeftText(t.Nodes, kids, heading.ID); hok {
					if rt, rok := uiLeftText(t.Nodes, kids, rows[0].ID); rok && !uiNear(ht.X, rt.X, 0.5) {
						bad = append(bad, fmt.Sprintf("heading left %s, row label left %s", uiFmt(ht.X), uiFmt(rt.X)))
					}
				}
			}
			if len(bad) > 0 {
				uiFail(res, t, "space/menu-spacing", uiName(*heading), strings.Join(bad, ", "), "the shared menu heading recipe", &c)
			}
		}
		innerLeft := p.X + p.Border[3] + p.Pad[3]
		innerRight := p.X + p.W - p.Border[1] - p.Pad[1]
		for _, s := range seps {
			var bad []string
			if s.H > 1.5 {
				bad = append(bad, "height "+uiFmt(s.H))
			}
			if !uiNear(s.X, innerLeft, 1) || !uiNear(s.X+s.W, innerRight, 1) {
				bad = append(bad, fmt.Sprintf("edges %s..%s, panel inset %s..%s", uiFmt(s.X), uiFmt(s.X+s.W), uiFmt(innerLeft), uiFmt(innerRight)))
			}
			sibs := append([]int(nil), kids[s.Parent]...)
			sort.SliceStable(sibs, func(a, b int) bool { return t.Nodes[sibs[a]].Y < t.Nodes[sibs[b]].Y })
			for k, si := range sibs {
				if t.Nodes[si].ID != s.ID {
					continue
				}
				if k > 0 {
					prev := t.Nodes[sibs[k-1]]
					if uiShown(prev) && s.Y-(prev.Y+prev.H) < menuPanelGap-0.5 {
						bad = append(bad, "cramped after separator")
					}
				}
				if k+1 < len(sibs) {
					next := t.Nodes[sibs[k+1]]
					if uiShown(next) && next.Y-(s.Y+s.H) < menuPanelGap-0.5 {
						bad = append(bad, "cramped before separator")
					}
				}
				break
			}
			if len(bad) > 0 {
				uiFail(res, t, "space/menu-spacing", "menu-separator", strings.Join(bad, ", "), "the shared menu separator recipe", &c)
			}
		}
		for _, r := range rows {
			var bad []string
			if !uiNear(r.H, menuRowHeight, 0.5) {
				bad = append(bad, "height "+uiFmt(r.H))
			}
			if !uiNear(r.Pad[0], menuRowPadY, 0.5) || !uiNear(r.Pad[2], menuRowPadY, 0.5) ||
				!uiNear(r.Pad[1], menuRowPadX, 0.5) || !uiNear(r.Pad[3], menuRowPadX, 0.5) {
				bad = append(bad, fmt.Sprintf("pad [%s %s %s %s]", uiFmt(r.Pad[0]), uiFmt(r.Pad[1]), uiFmt(r.Pad[2]), uiFmt(r.Pad[3])))
			}
			if !uiNear(r.Radius, radiusControl, 0.01) {
				bad = append(bad, "radius "+uiFmt(r.Radius))
			}
			if !uiNear(r.GapX, menuRowGap, 0.5) {
				bad = append(bad, "gap "+uiFmt(r.GapX))
			}
			if r.X < innerLeft-0.5 || r.X+r.W > innerRight+0.5 {
				bad = append(bad, fmt.Sprintf("row %s..%s outside panel inset %s..%s", uiFmt(r.X), uiFmt(r.X+r.W), uiFmt(innerLeft), uiFmt(innerRight)))
			}
			if len(bad) > 0 {
				uiFail(res, t, "space/menu-spacing", uiName(r), strings.Join(bad, ", "), "the shared menu row recipe", &c)
			}
		}
		for k := 1; k < len(rows); k++ {
			prev, cur := rows[k-1], rows[k]
			gap := cur.Y - (prev.Y + prev.H)
			if gap < -1 {
				continue
			}
			if gap < menuPanelGap-0.5 {
				uiFail(res, t, "space/menu-spacing", uiName(cur),
					fmt.Sprintf("gap %s after %q", uiFmt(gap), uiShort(prev.Label+prev.Text, 24)),
					fmt.Sprintf("at least %s", uiFmt(menuPanelGap)), &c)
			}
		}
	}
	// The palette's command rows use the same menu row geometry and rhythm.
	var paletteRows []uiNode
	var paletteList *uiNode
	if pl, ok := uiKeyNode(t, "palette-list"); ok {
		copy := pl
		paletteList = &copy
	}
	for _, n := range t.Nodes {
		if uiShown(n) && strings.HasPrefix(n.Key, "palette:") && n.Clickable {
			paletteRows = append(paletteRows, n)
		}
	}
	if len(paletteRows) > 0 {
		if paletteList != nil {
			if !uiNear(paletteList.GapX, menuPanelGap, 0.5) || !uiNear(paletteList.GapY, menuPanelGap, 0.5) {
				uiFail(res, t, "space/menu-spacing", "palette-list",
					fmt.Sprintf("gap %s x %s", uiFmt(paletteList.GapX), uiFmt(paletteList.GapY)),
					fmt.Sprintf("at least %s", uiFmt(menuPanelGap)), &c)
			}
		}
		sort.SliceStable(paletteRows, func(a, b int) bool { return paletteRows[a].Y < paletteRows[b].Y })
		for _, r := range paletteRows {
			var bad []string
			if !uiNear(r.H, menuRowHeight, 0.5) {
				bad = append(bad, "height "+uiFmt(r.H))
			}
			if !uiNear(r.Pad[0], menuRowPadY, 0.5) || !uiNear(r.Pad[2], menuRowPadY, 0.5) ||
				!uiNear(r.Pad[1], menuRowPadX, 0.5) || !uiNear(r.Pad[3], menuRowPadX, 0.5) {
				bad = append(bad, fmt.Sprintf("pad [%s %s %s %s]", uiFmt(r.Pad[0]), uiFmt(r.Pad[1]), uiFmt(r.Pad[2]), uiFmt(r.Pad[3])))
			}
			if !uiNear(r.Radius, radiusControl, 0.01) {
				bad = append(bad, "radius "+uiFmt(r.Radius))
			}
			if !uiNear(r.GapX, menuRowGap, 0.5) {
				bad = append(bad, "gap "+uiFmt(r.GapX))
			}
			if paletteList != nil && !uiNear(r.X, paletteList.X, 1) {
				bad = append(bad, fmt.Sprintf("row left %s, list left %s", uiFmt(r.X), uiFmt(paletteList.X)))
			}
			if len(bad) > 0 {
				uiFail(res, t, "space/menu-spacing", uiName(r), strings.Join(bad, ", "), "the shared menu row recipe", &c)
			}
		}
		for k := 1; k < len(paletteRows); k++ {
			prev, cur := paletteRows[k-1], paletteRows[k]
			if gap := cur.Y - (prev.Y + prev.H); gap >= -1 && gap < menuPanelGap-0.5 {
				uiFail(res, t, "space/menu-spacing", uiName(cur),
					fmt.Sprintf("gap %s after palette row", uiFmt(gap)),
					fmt.Sprintf("at least %s", uiFmt(menuPanelGap)), &c)
			}
		}
	}
}

// space/row-height: rows of one list share one height. A child that carries
// wrapped text is left out. Only the children of a list, or rows that share a
// key prefix, are rows: a dialog's label, field and button are not.
func ruleRowHeight(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 3 {
			continue
		}
		isList := parent.Role == "list" || parent.Role == "listbox"
		groups := map[string][]uiNode{}
		for _, i := range list {
			n := t.Nodes[i]
			if !uiShown(n) || uiText(n) || n.H <= 0 {
				continue
			}
			if _, ok := uiDescText(t.Nodes, kids, n.ID); !ok {
				continue
			}
			if uiWrappedRow(t.Nodes, kids, n.ID) {
				continue
			}
			key := uiRowPrefix(n.Key)
			if isList {
				key = ""
			}
			if key == "" && !isList {
				continue
			}
			groups[key] = append(groups[key], n)
		}
		for _, rows := range groups {
			if len(rows) < 3 {
				continue
			}
			median := uiMedianHeight(rows)
			for _, n := range rows {
				if float32(math.Abs(float64(n.H-median))) >= 1 {
					uiFail(res, t, "space/row-height", uiName(n),
						fmt.Sprintf("row height %s, others %s", uiFmt(n.H), uiFmt(median)), "1px", &c)
				}
			}
		}
	}
}

// uiWrappedRow reports whether a row holds truncated or multi-line text.
// A two-line row is 2 x its text line height, so anything past 1.5 x is
// wrapped, wherever in the row the text sits.
func uiWrappedRow(nodes []uiNode, kids map[uint64][]int, id uint64) bool {
	stack := append([]int(nil), kids[id]...)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := nodes[i]
		if !uiShown(n) {
			continue
		}
		if n.Truncated || n.TextLines > 1 {
			return true
		}
		if uiText(n) {
			if n.LineHeight > 0 && n.H > 1.5*n.LineHeight {
				return true
			}
			if n.LineHeight <= 0 && n.FontSize > 0 && n.H > 1.8*n.FontSize {
				return true
			}
		}
		stack = append(stack, kids[n.ID]...)
	}
	return false
}

// uiRowPrefix is a key up to its last colon: "palette:note:5b4a" gives
// "palette:note:". Rows of one list share it; a dialog's children do not.
func uiRowPrefix(key string) string {
	if i := strings.LastIndexByte(key, ':'); i > 0 {
		return key[:i+1]
	}
	return ""
}

func uiMedianHeight(rows []uiNode) float32 {
	hs := make([]float32, len(rows))
	for i, r := range rows {
		hs[i] = r.H
	}
	sort.Slice(hs, func(a, b int) bool { return hs[a] < hs[b] })
	return hs[len(hs)/2]
}

// space/control-height: controls of one variant share a height.
func ruleControlHeight(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	type group struct {
		heights map[float32][]uiNode
	}
	groups := map[string]*group{}
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) || n.H <= 0 {
			continue
		}
		border := "flat"
		if uiBordered(n) {
			border = "bordered"
		}
		key := fmt.Sprintf("%s|%s|%s|%s", n.Role, uiFmt(n.FontSize), uiFmt(n.Radius), border)
		g := groups[key]
		if g == nil {
			g = &group{heights: map[float32][]uiNode{}}
			groups[key] = g
		}
		g.heights[n.H] = append(g.heights[n.H], n)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		if len(g.heights) < 2 {
			continue
		}
		// The variant's height is the one the most controls use; the
		// others are the slip.
		var majority float32
		best := -1
		for h, list := range g.heights {
			if len(list) > best {
				best, majority = len(list), h
			}
		}
		hs := make([]float32, 0, len(g.heights))
		for h := range g.heights {
			hs = append(hs, h)
		}
		sort.Slice(hs, func(a, b int) bool { return hs[a] < hs[b] })
		for _, h := range hs {
			if h == majority {
				continue
			}
			for _, n := range g.heights[h] {
				uiFail(res, t, "space/control-height", uiName(n),
					fmt.Sprintf("height %s, variant %s uses %s", uiFmt(h), strings.ReplaceAll(k, "|", " "), uiFmt(majority)), "1px", &c)
			}
		}
	}
}

// --- B. Alignment ------------------------------------------------------------

// align/column-edge: the left edges of the items of a column share one x.
func ruleColumnEdge(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 3 || !uiColumnKids(t.Nodes, list) {
			continue
		}
		var xs []float32
		var named uiNode
		for _, i := range list {
			n := t.Nodes[i]
			if !uiShown(n) || n.TextAlign == "center" || n.TextAlign == "end" {
				continue
			}
			if !uiText(n) && len(kids[n.ID]) == 0 {
				continue
			}
			xs = append(xs, n.X)
			if named.ID == 0 {
				named = n
			}
		}
		if len(xs) < 3 {
			continue
		}
		lo, hi := xs[0], xs[0]
		for _, x := range xs[1:] {
			lo, hi = min(lo, x), max(hi, x)
		}
		if hi-lo >= 2 {
			uiFail(res, t, "align/column-edge", uiName(parent),
				fmt.Sprintf("left edges from %s to %s in %q", uiFmt(lo), uiFmt(hi), uiName(named)), "2px", &c)
		}
	}
}

// align/baseline: text in a row shares one baseline.
func ruleBaseline(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 2 || !uiRowKids(t.Nodes, list) {
			continue
		}
		var bases []float32
		var named uiNode
		for _, i := range list {
			n := t.Nodes[i]
			if !uiText(n) || !uiShown(n) || n.FontSize <= 0 {
				continue
			}
			// The baseline of a line box sits about 80% down it.
			bases = append(bases, n.Y+0.8*n.LineHeight)
			named = n
		}
		if len(bases) < 2 {
			continue
		}
		lo, hi := bases[0], bases[0]
		for _, b := range bases[1:] {
			lo, hi = min(lo, b), max(hi, b)
		}
		if hi-lo >= 2 {
			uiFail(res, t, "align/baseline", uiName(parent),
				fmt.Sprintf("baselines from %s to %s near %q", uiFmt(lo), uiFmt(hi), uiName(named)), "2px", &c)
		}
	}
}

// align/center: the single line of a framed control sits in its middle.
func ruleCenter(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !n.Clickable || !uiFramed(n) || !uiShown(n) || n.H <= 0 {
			continue
		}
		list := kids[n.ID]
		if len(list) != 1 || !uiText(t.Nodes[list[0]]) {
			continue
		}
		txt := t.Nodes[list[0]]
		if txt.LineHeight <= 0 {
			continue
		}
		boxMid := n.Y + n.H/2
		lineMid := txt.Y + txt.LineHeight/2
		if d := float32(math.Abs(float64(boxMid - lineMid))); d > 1 {
			uiFail(res, t, "align/center", uiName(n),
				fmt.Sprintf("line middle %s, box middle %s", uiFmt(lineMid), uiFmt(boxMid)), "1px", &c)
		}
	}
}

// align/icon-text: the painted ink of an icon beside a label sits level with
// the cap-height ink middle of that label, within 1px. It measures the real
// SVG artwork and font cap metrics exported with the debug tree, not layout
// boxes, and pairs across single-purpose wrapper cells (a column holding only
// the icon, or a column holding the label).
func ruleIconText(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	type inkCell struct {
		icons  []int
		labels []int
	}
	for _, parent := range t.Nodes {
		if !uiShown(parent) {
			continue
		}
		list := kids[parent.ID]
		if len(list) < 2 {
			continue
		}
		cells := make([]inkCell, 0, len(list))
		for _, ci := range list {
			var cell inkCell
			var collect func(i int)
			collect = func(i int) {
				n := &t.Nodes[i]
				if !uiShown(*n) {
					return
				}
				if n.IconInkBottom > n.IconInkTop {
					cell.icons = append(cell.icons, i)
				}
				if n.TextInkBottom > n.TextInkTop {
					cell.labels = append(cell.labels, i)
				}
				for _, j := range kids[n.ID] {
					collect(j)
				}
			}
			collect(ci)
			cells = append(cells, cell)
		}
		for _, ic := range cells {
			// A subtree holding both icon and label is a control of its own;
			// its own children are the pair to check.
			if len(ic.icons) != 1 || len(ic.labels) != 0 {
				continue
			}
			icon := &t.Nodes[ic.icons[0]]
			iconMid := (icon.IconInkTop + icon.IconInkBottom) / 2
			best, bestScore := -1, float64(1<<30)
			for _, lc := range cells {
				if len(lc.labels) == 0 || len(lc.icons) != 0 {
					continue
				}
				for _, li := range lc.labels {
					label := &t.Nodes[li]
					gap := float32(0)
					switch {
					case icon.X+icon.W <= label.X:
						gap = label.X - (icon.X + icon.W)
					case label.X+label.W <= icon.X:
						gap = icon.X - (label.X + label.W)
					default:
						continue
					}
					if gap > 16 {
						continue
					}
					if min(icon.Y+icon.H, label.Y+label.H) <= max(icon.Y, label.Y) {
						continue
					}
					labelMid := (label.TextInkTop + label.TextInkBottom) / 2
					score := float64(gap) + math.Abs(float64(iconMid-labelMid))
					if score < bestScore {
						best, bestScore = li, score
					}
				}
			}
			if best < 0 {
				continue
			}
			label := &t.Nodes[best]
			labelMid := (label.TextInkTop + label.TextInkBottom) / 2
			if d := float32(math.Abs(float64(iconMid - labelMid))); d > 1 {
				name := uiName(*icon)
				if strings.HasPrefix(name, "auto#") || strings.HasPrefix(name, "group#") {
					if label.InkText != "" {
						name = fmt.Sprintf("%s beside %q", name, label.InkText)
					}
				}
				uiFail(res, t, "align/icon-text", name,
					fmt.Sprintf("icon ink middle %s, label ink middle %s", uiFmt(iconMid), uiFmt(labelMid)), "1px", &c)
			}
		}
	}
}

// align/trailing: right-aligned numbers and hints share one right edge.
func ruleTrailing(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 2 {
			continue
		}
		var rights []float32
		var named uiNode
		for _, i := range list {
			n := t.Nodes[i]
			if !uiShown(n) || !uiText(n) {
				continue
			}
			trailing := n.TextAlign == "end" || strings.Contains(strings.ToLower(n.FontFamily), "mono")
			if !trailing {
				continue
			}
			rights = append(rights, n.X+n.W)
			named = n
		}
		if len(rights) < 2 {
			continue
		}
		lo, hi := rights[0], rights[0]
		for _, r := range rights[1:] {
			lo, hi = min(lo, r), max(hi, r)
		}
		if hi-lo >= 1 {
			uiFail(res, t, "align/trailing", uiName(parent),
				fmt.Sprintf("right edges from %s to %s near %q", uiFmt(lo), uiFmt(hi), uiName(named)), "1px", &c)
		}
	}
}

// align/heading-body: a heading's left edge equals its body's.
func ruleHeadingBody(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 2 {
			continue
		}
		var heading, body *uiNode
		for _, i := range list {
			n := t.Nodes[i]
			if !uiText(n) || !uiShown(n) || n.TextAlign == "center" {
				continue
			}
			if n.FontSize >= 17 && heading == nil {
				heading = &n
			}
			if n.FontSize <= 13 && body == nil {
				body = &n
			}
		}
		if heading == nil || body == nil {
			continue
		}
		if d := float32(math.Abs(float64(heading.X - body.X))); d > 0.5 {
			uiFail(res, t, "align/heading-body", uiName(*heading),
				fmt.Sprintf("heading left %s, body left %s", uiFmt(heading.X), uiFmt(body.X)), "0", &c)
		}
	}
}

// --- C. Type -----------------------------------------------------------------

// type/token-size: every font size is one of the theme's sizes.
func ruleTokenSize(res *uiRuleResult, t uiTree, tokens uiTokens, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	if len(tokens.Sizes) == 0 {
		return
	}
	scale := float32(t.Scale)
	if scale <= 0 {
		scale = 1
	}
	found := func(size float32) bool {
		for _, s := range tokens.Sizes {
			if float32(math.Abs(float64(size-s*scale))) <= 0.05 {
				return true
			}
		}
		return false
	}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		if uiText(n) && n.FontSize > 0 && !found(n.FontSize) {
			uiFail(res, t, "type/token-size", uiName(n), uiFmt(n.FontSize)+"pt", "one of the theme's type sizes", &c)
		}
		for _, sp := range n.Spans {
			if sp.FontSize > 0 && !found(sp.FontSize) {
				uiFail(res, t, "type/token-size", uiName(n)+" span "+uiShort(sp.Text, 24), uiFmt(sp.FontSize)+"pt", "one of the theme's type sizes", &c)
			}
		}
	}
}

// uiShort cuts a span's text for a finding name.
func uiShort(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// space/pad-scale: every padding side is a multiple of 4.
func rulePadScale(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		for _, p := range n.Pad {
			q := float64(p) / 4
			if p > 0 && math.Abs(q-math.Round(q)) > 0.01 {
				uiFail(res, t, "space/pad-scale", uiName(n), uiFmt(p)+" DIP", "a multiple of 4", &c)
				break
			}
		}
	}
}

// radius/scale: a corner radius is one of the shared steps: 1.5 for a rail,
// 3.5 for a round dot, 4 for a small box, 6 for a control, 8 for a segmented
// track, 9 for a popover, 12 for a card and 14 for a capsule pill.
func ruleRadiusScale(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	allowed := []float32{1.5, 3, 3.5, 4, 6, 8, 9, 12, 14}
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Radius <= 0 {
			continue
		}
		ok := false
		for _, r := range allowed {
			if math.Abs(float64(n.Radius-r)) <= 0.01 {
				ok = true
				break
			}
		}
		if !ok {
			uiFail(res, t, "radius/scale", uiName(n), uiFmt(n.Radius)+" DIP", "one of 1.5, 3, 3.5, 4, 6, 8, 9, 12, 14", &c)
		}
	}
}

// border/width: a border is the 1 DIP hairline or the 4 DIP quote bar.
func ruleBorderWidth(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		for _, b := range n.Border {
			if b > 0 && b != 1 && b != 4 {
				uiFail(res, t, "border/width", uiName(n), uiFmt(b)+" DIP", "1 or 4 DIP", &c)
				break
			}
		}
	}
}

// align/dialog-card: a card in a dialog fills the dialog's content column.
// A card inside the dialog's scroll body aligns with the scroll content and
// may leave a small gutter on the right for the scroll bar.
func ruleDialogCard(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Radius < 6 || n.Background == "" || n.W < 200 {
			continue
		}
		// The preview's code and table blocks keep the 700 DIP document
		// measure inside the wider editor card; that gutter is the measure,
		// not a dialog card off its column.
		if uiAncestorKey(t, idx, n, "preview-box") {
			continue
		}
		var scroll *uiNode
		for p := n.Parent; p != 0; {
			pi, ok := idx[p]
			if !ok {
				break
			}
			anc := t.Nodes[pi]
			if anc.Scroll && scroll == nil {
				copy := anc
				scroll = &copy
			}
			if anc.Radius >= 9 && anc.Pad[1] > 0 && anc.Background != "" {
				innerX := anc.X + anc.Border[3] + anc.Pad[3]
				innerW := anc.W - anc.Border[1] - anc.Border[3] - anc.Pad[1] - anc.Pad[3]
				if scroll != nil {
					sx := scroll.X + scroll.Border[3] + scroll.Pad[3]
					sw := scroll.W - scroll.Border[1] - scroll.Border[3] - scroll.Pad[1] - scroll.Pad[3]
					if math.Abs(float64(n.X-sx)) <= 1 && n.W > 0.5*sw && (n.W > sw+1 || sw-n.W > 24) {
						uiFail(res, t, "align/dialog-card", uiName(n),
							fmt.Sprintf("x %s w %s in scroll content x %s w %s", uiFmt(n.X), uiFmt(n.W), uiFmt(sx), uiFmt(sw)),
							"the scroll content column with at most a 24 DIP gutter", &c)
					}
					break
				}
				if math.Abs(float64(n.X-innerX)) <= 1 && n.W > 0.5*innerW && math.Abs(float64(n.W-innerW)) > 1 {
					uiFail(res, t, "align/dialog-card", uiName(n),
						fmt.Sprintf("x %s w %s in content x %s w %s", uiFmt(n.X), uiFmt(n.W), uiFmt(innerX), uiFmt(innerW)),
						"the dialog content column", &c)
				}
				break
			}
			p = anc.Parent
		}
	}
}

// align/card-field: a field in a card fills the card's content column.
func ruleCardField(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || n.W < 200 {
			continue
		}
		if n.Key == "settings-title" || n.Key == "settings-actions" || n.Key == "settings-body" {
			continue
		}
		field := n.Role == "textbox" || n.Role == "popupbutton" || strings.HasPrefix(n.Key, "settings-")
		if !field {
			continue
		}
		for p := n.Parent; p != 0; {
			pi, ok := idx[p]
			if !ok {
				break
			}
			anc := t.Nodes[pi]
			if anc.Radius >= 6 && anc.Pad[1] > 0 && anc.Background != "" {
				innerX := anc.X + anc.Border[3] + anc.Pad[3]
				innerW := anc.W - anc.Border[1] - anc.Border[3] - anc.Pad[1] - anc.Pad[3]
				if math.Abs(float64(n.X-innerX)) <= 1 && n.W > 0.5*innerW && math.Abs(float64(n.W-innerW)) > 1 {
					uiFail(res, t, "align/card-field", uiName(n),
						fmt.Sprintf("x %s w %s in content x %s w %s", uiFmt(n.X), uiFmt(n.W), uiFmt(innerX), uiFmt(innerW)),
						"the card content column", &c)
				}
				break
			}
			p = anc.Parent
		}
	}
}

// layout/overflow-cue: a sideways scroll area keeps its bar visible, so a cut
// column reads as more content rather than as content that ends there.
func ruleOverflowCue(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || !n.Scroll || !n.OverflowX || n.Scrollbar {
			continue
		}
		uiFail(res, t, "layout/overflow-cue", uiName(n), "content overflows sideways with no bar", "a visible scrollbar", &c)
	}
}

// type/min-size: no text below 11pt.
func ruleMinSize(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.FontSize <= 0 {
			continue
		}
		if n.FontSize < 11 {
			uiFail(res, t, "type/min-size", uiName(n), uiFmt(n.FontSize)+"pt", "11pt", &c)
		}
	}
}

// type/line-height: a line is a multiple of 4 and at least 1.3 times its size.
func ruleLineHeight(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.LineHeight <= 0 || n.FontSize <= 0 {
			continue
		}
		var bad []string
		if !uiMod4(n.LineHeight) {
			bad = append(bad, "line height "+uiFmt(n.LineHeight)+" is not a multiple of 4")
		}
		if n.LineHeight < 1.3*n.FontSize {
			bad = append(bad, fmt.Sprintf("line height %s is under 1.3 x %s", uiFmt(n.LineHeight), uiFmt(n.FontSize)))
		}
		if len(bad) > 0 {
			uiFail(res, t, "type/line-height", uiName(n), strings.Join(bad, ", "), "multiple of 4 and >= 1.3 x size", &c)
		}
	}
}

// effect/surface-glass: the rail, note list, note card and search field use
// the one glass material and shared edge; every shadowed panel is glass too,
// and the three workspace panes share one raised shadow.
func uiGroupAncestor(t uiTree, idx map[uint64]int, n uiNode) bool {
	for p, ok := idx[n.Parent]; ok; {
		a := t.Nodes[p]
		if strings.Contains(a.Material, "glass group(") {
			return true
		}
		if a.ID == n.ID || a.Parent == 0 || a.Parent == a.ID {
			return false
		}
		next, ok := idx[a.Parent]
		if !ok || next == p {
			return false
		}
		p = next
	}
	return false
}

// layout/onboarding-visible: whenever the welcome surface is on screen, its
// title copy must be laid out and shown inside the window. The narrow layout
// used to hide the editor pane and drop the whole card.
func ruleOnboardingVisible(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	welcome := t.View == "welcome-card"
	for _, n := range t.Nodes {
		if n.Key == "welcome-pane" || n.Key == "welcome" {
			welcome = true
		}
	}
	if !welcome {
		return
	}
	for _, n := range t.Nodes {
		if uiShown(n) && uiText(n) && strings.Contains(n.Text, "Welcome to Joplin Lite") &&
			n.W > 0 && n.H > 0 && n.X >= 0 && n.Y >= 0 && n.X+n.W <= t.Width+0.5 && n.Y+n.H <= t.Height+0.5 {
			return
		}
	}
	uiFail(res, t, "layout/onboarding-visible", "welcome-card",
		"Welcome to Joplin Lite is missing or off-window", "the visible welcome card in every layout", &c)
}

// layout/rail-drawer: the narrow notebook drawer sits below the top bar and
// inside the window frame, with its scrim starting below the same top bar. It
// must not cover the window controls or the title strip.
func ruleRailDrawer(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	rail, ok := uiKeyNode(t, "rail-drawer")
	if !ok {
		return
	}
	if rail.Y <= 0 || rail.X < 0 || rail.Y+rail.H > t.Height+0.5 || rail.X+rail.W > t.Width+0.5 {
		uiFail(res, t, "layout/rail-drawer", uiName(rail),
			fmt.Sprintf("drawer rect %.1f,%.1f %.1fx%.1f", rail.X, rail.Y, rail.W, rail.H),
			"below the top bar and inside the window", &c)
	}
	if panel, ok := uiKeyNode(t, "rail-drawer-panel"); ok && panel.Y <= 0 {
		uiFail(res, t, "layout/rail-drawer", uiName(panel),
			fmt.Sprintf("panel top %.1f", panel.Y), "below the top bar", &c)
	}
	if scrim, ok := uiKeyNode(t, "rail-drawer-scrim"); ok && scrim.Y <= 0 {
		uiFail(res, t, "layout/rail-drawer", uiName(scrim),
			fmt.Sprintf("scrim top %.1f", scrim.Y), "below the top bar", &c)
	}
}

// border/rail-section: the notebook and tag groups in the rail are separated
// by spacing and a quiet heading, not a drawn 1 px divider.
func ruleRailSection(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	body, ok := uiKeyNode(t, "rail-body")
	if !ok {
		return
	}
	for _, di := range uiSubtree(t.Nodes, kids, body.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || n.Background == "" {
			continue
		}
		if (n.H <= 1.5 && n.W > 80) || (n.W <= 1.5 && n.H > 80) {
			uiFail(res, t, "border/rail-section", uiName(n),
				fmt.Sprintf("drawn divider %.1fx%.1f", n.W, n.H), "spacing and the Tags heading alone", &c)
		}
	}
}

// effect/control-face: buttons, fields, selects and choices on the control
// face paint no visible border line and stand on soft fill with the face
// shadow recipe. This covers Settings, the command palette field, and dialog
// inputs.
func ruleControlFace(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	faceKeys := map[string]bool{
		"settings-folder": true, "settings-url": true, "settings-user": true,
		"settings-pass": true, "settings-webdav-url": true, "settings-webdav-user": true,
		"settings-webdav-pass": true, "settings-dropbox-key": true, "settings-dropbox-secret": true,
		"settings-s3-url": true, "settings-s3-region": true, "settings-s3-bucket": true,
		"settings-s3-key": true, "settings-s3-secret": true, "settings-e2ee": true,
		"settings-target": true, "settings-token": true, "settings-token-copy": true,
		"settings-token-regenerate": true, "tag-name": true, "notebook-name": true,
		"saved-search-name": true, "tag-filter": true,
	}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		check := faceKeys[n.Key]
		if strings.HasPrefix(n.Key, "notebook-filter:") || strings.HasPrefix(n.Key, "inline-rename:") {
			check = true
		}
		if n.Key == "palette-input" {
			check = true
		}
		if !check {
			continue
		}
		var bad []string
		if n.BorderColour != "" {
			bad = append(bad, "visible border "+n.BorderColour)
		}
		target := n
		if n.Key == "palette-input" {
			if pi, ok := idx[n.Parent]; ok {
				target = t.Nodes[pi]
			}
		}
		if len(target.Shadows) == 0 {
			bad = append(bad, "no face shadow")
		}
		if target.Background == "" {
			bad = append(bad, "no face fill")
		}
		if len(bad) > 0 {
			uiFail(res, t, "effect/control-face", uiName(n), strings.Join(bad, ", "),
				"the kero control face: soft fill, no drawn border, face shadow", &c)
		}
	}
}

// copy/settings-duplicate: one Settings page never repeats the same helper
// sentence or label in two places. The layout carries the meaning instead.
func ruleSettingsDuplicateCopy(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	body, ok := uiKeyNode(t, "settings-fields")
	if !ok {
		return
	}
	seen := map[string]int{}
	for _, di := range uiSubtree(t.Nodes, kids, body.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || !uiText(n) {
			continue
		}
		txt := strings.TrimSpace(n.Text)
		if len(txt) < 4 {
			continue
		}
		key := strings.ToLower(txt)
		if seen[key] > 0 {
			uiFail(res, t, "copy/settings-duplicate", uiName(n),
				fmt.Sprintf("duplicate copy %q", txt), "one place for the sentence", &c)
		}
		seen[key]++
	}
}

// copy/settings-quiet: the Settings footer carries only its status and actions,
// and General's identity block carries only the name, version and one state
// line. Leftover helper copy and a "Connection" label are not allowed back.
func ruleSettingsQuietCopy(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	if actions, ok := uiKeyNode(t, "settings-actions"); ok {
		for _, di := range uiSubtree(t.Nodes, kids, actions.ID) {
			n := t.Nodes[di]
			if !uiShown(n) || !uiText(n) {
				continue
			}
			txt := strings.TrimSpace(n.Text)
			switch txt {
			case "Connection":
				uiFail(res, t, "copy/settings-quiet", uiName(n), "redundant footer label \"Connection\"", "the status and action alone", &c)
			case "Nothing leaves this device.", "Save to apply changes.":
				uiFail(res, t, "copy/settings-quiet", uiName(n), "helper copy \""+txt+"\"", "the footer status and action alone", &c)
			}
		}
	}
	ident, ok := uiKeyNode(t, "settings-identity")
	if !ok {
		return
	}
	name, version, state, extra := false, false, false, ""
	n := 0
	for _, di := range uiSubtree(t.Nodes, kids, ident.ID) {
		node := t.Nodes[di]
		if !uiShown(node) || !uiText(node) {
			continue
		}
		txt := strings.TrimSpace(node.Text)
		if txt == "" {
			continue
		}
		n++
		switch {
		case txt == "Joplin Lite":
			name = true
		case node.Key == "settings-identity-version":
			version = uiVersionText(txt)
		case node.Key == "settings-identity-state":
			state = strings.HasPrefix(txt, "Sync ") && strings.Contains(txt, " · E2EE ")
		default:
			if extra == "" {
				extra = txt
			}
		}
	}
	if extra != "" {
		uiFail(res, t, "copy/settings-quiet", uiName(ident), "extra identity copy \""+extra+"\"", "name, version and one state line", &c)
	} else if !name || !version || !state || n != 3 {
		uiFail(res, t, "copy/settings-quiet", uiName(ident),
			fmt.Sprintf("identity text name=%v version=%v state=%v count=%d", name, version, state, n),
			"name, version and one state line", &c)
	}
}

func uiVersionText(s string) bool {
	if s == "" {
		return false
	}
	dots := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r == '.':
			dots++
		default:
			return false
		}
	}
	return dots == 2
}

// copy/tooltip-repeats: a tooltip never just repeats visible, untruncated text.
// Only a cut label or description needs the full text on hover.
func ruleTooltipRepeats(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Tooltip == "" || n.Text == "" || n.Icon {
			continue
		}
		if !n.Truncated && strings.EqualFold(strings.TrimSpace(n.Tooltip), strings.TrimSpace(n.Text)) {
			uiFail(res, t, "copy/tooltip-repeats", uiName(n),
				"tooltip repeats visible text", "a tooltip only on truncated text", &c)
		}
	}
}

// effect/surface-glass: glass panes share one material and tint, ArcMD's
// 1 px gradient rim and at most ONE soft floating shadow (Y 14, blur 34,
// spread -6). Large panes add Clarity; the search field keeps the plain
// regular material. Each header meta pill carries its own interactive glass
// face; a merged glass group bezel drew a notch between pills and fails. The
// chosen settings row is a plain fill, not glass.
func ruleSurfaceGlass(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	required := map[string]bool{"rail-pane": true, "notes-pane": true, "editor-pane": true, "search-field": true}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		isGlass := strings.Contains(n.Material, "glass")
		if isGlass && len(n.Shadows) > 1 {
			uiFail(res, t, "effect/surface-glass", uiName(n),
				fmt.Sprintf("glass stacks %d shadows", len(n.Shadows)), "one ArcMD floating shadow", &c)
		}
		if isGlass && len(n.Shadows) == 1 {
			sh := n.Shadows[0]
			if sh.Inset || !uiNear(sh.X, 0, 0.01) || !uiNear(sh.Y, 14, 0.01) || !uiNear(sh.Blur, 34, 0.01) || !uiNear(sh.Spread, -6, 0.01) {
				uiFail(res, t, "effect/surface-glass", uiName(n),
					fmt.Sprintf("glass shadow (%s,%s,%s,%s)", uiFmt(sh.X), uiFmt(sh.Y), uiFmt(sh.Blur), uiFmt(sh.Spread)), "the one ArcMD (0,14,34,-6) shadow", &c)
			}
			if r, g, b, _, ok := uiRGBA(sh.Colour); ok && r == 0 && g == 0 && b == 0 {
				uiFail(res, t, "effect/surface-glass", uiName(n), "pure black glass shadow "+sh.Colour, "a theme-tinted shadow", &c)
			}
		}
		// Every floating glass layer is lifted by the one ArcMD shadow: a
		// dialog, a menu and a tooltip share the same raised depth.
		if isGlass && len(n.Shadows) == 0 && (n.Role == "dialog" || n.Role == "menu" || n.Role == "tooltip") {
			uiFail(res, t, "effect/surface-glass", uiName(n), "floating glass with no shadow", "the one ArcMD (0,14,34,-6) shadow", &c)
		}
		if isGlass && (n.BorderColour != "" || (uiBordered(n) && n.Border != [4]float32{1, 1, 1, 1})) && n.Key != "search-field" {
			uiFail(res, t, "effect/surface-glass", uiName(n),
				"glass paints a custom border instead of the 1 px gradient rim", "the lit gradient rim alone", &c)
		}
		if isGlass && uiGroupAncestor(t, idx, n) {
			uiFail(res, t, "effect/surface-glass", uiName(n),
				"glass pane inside a glass group", "one shared group bezel", &c)
		}
		if required[n.Key] {
			if !isGlass {
				uiFail(res, t, "effect/surface-glass", uiName(n),
					fmt.Sprintf("background %s material %q", n.Background, n.Material), "the shared glass material", &c)
			} else if strings.Contains(n.Material, "clear") {
				uiFail(res, t, "effect/surface-glass", uiName(n), n.Material,
					"glass Regular with the shared tint", &c)
			}
			if n.Key == "search-field" {
				if strings.Contains(n.Material, "clarity(") {
					uiFail(res, t, "effect/surface-glass", uiName(n), n.Material,
						"plain regular glass, no clarity on a control", &c)
				}
			} else if isGlass && !strings.Contains(n.Material, "clarity(") {
				uiFail(res, t, "effect/surface-glass", uiName(n), n.Material,
					"glass Clarity on a large pane", &c)
			}
		}
		if isGlass && strings.Contains(n.Material, "glass group(") {
			uiFail(res, t, "effect/surface-glass", uiName(n),
				"merged glass group bezel", "one clean glass face per control", &c)
		}
		if n.Key == "editor-meta-context" && strings.Contains(n.Material, "glass") && !strings.Contains(n.Material, "glass group(") {
			uiFail(res, t, "effect/surface-glass", uiName(n),
				"material "+n.Material, "a plain row with one glass face per pill", &c)
		}
		if n.Checked {
			for _, id := range settingsSectionIDs {
				if n.Key == id {
					if isGlass {
						uiFail(res, t, "effect/surface-glass", uiName(n),
							"chosen settings row uses glass", "a plain selected fill", &c)
					} else if n.Background == "" {
						uiFail(res, t, "effect/surface-glass", uiName(n),
							"chosen settings row paints no fill", "a plain selected fill", &c)
					}
				}
			}
		}
	}
}

// type/truncate-not-clip: cut text carries an ellipsis and a full-text
// affordance.
func ruleTruncate(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	affordance := func(n uiNode) bool {
		if n.Tooltip != "" || n.Label != "" {
			return true
		}
		for p, ok := idx[n.Parent]; ok; p, ok = idx[t.Nodes[p].Parent] {
			if t.Nodes[p].Tooltip != "" || t.Nodes[p].Label != "" {
				return true
			}
			if t.Nodes[p].Parent == 0 {
				break
			}
		}
		return false
	}
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || !n.Truncated {
			continue
		}
		if n.Ellipsis == "" {
			uiFail(res, t, "type/truncate-not-clip", uiName(n),
				fmt.Sprintf("%q is cut with no ellipsis", uiName(n)), "an ellipsis", &c)
			continue
		}
		if !affordance(n) {
			uiFail(res, t, "type/truncate-not-clip", uiName(n),
				fmt.Sprintf("%q is cut with %q and no tooltip or label", uiName(n), n.Ellipsis), "a tooltip or label", &c)
		}
	}
}

// type/measure: body lines stay under about 90 characters.
func ruleMeasure(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.FontSize < 16 || n.W <= 0 {
			continue
		}
		// An average glyph is about half the size wide. Measure the painted
		// text's widest line, not a grown box that stretches past it.
		painted := n.TextWidth
		if painted <= 0 {
			painted = n.W
		}
		perLine := painted / (0.5 * n.FontSize)
		if perLine > 90 {
			uiFail(res, t, "type/measure", uiName(n),
				fmt.Sprintf("about %.0f characters per line", perLine), "90", &c)
		}
	}
}

// type/wrap-height: a fixed one-line row that holds wrapped text grows
// instead of hiding the lines. Text that carries an ellipsis truncates on
// purpose and is the truncate rule's business.
func ruleWrapHeight(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.W <= 0 || n.LineHeight <= 0 || n.FontSize <= 0 || n.Ellipsis != "" {
			continue
		}
		if n.H > 1.6*n.LineHeight {
			continue
		}
		runes := len([]rune(n.Text))
		perLine := max(1.0, float64(n.W/(0.5*n.FontSize)))
		lines := math.Ceil(float64(runes) / perLine)
		if lines >= 3 {
			uiFail(res, t, "type/wrap-height", uiName(n),
				fmt.Sprintf("about %.0f lines in a %s box, one line is %s", lines, uiFmt(n.H), uiFmt(n.LineHeight)), "1px", &c)
		}
	}
}

// type/heading-order: heading sizes never skip a step inside one view.
func ruleHeadingOrder(res *uiRuleResult, t uiTree, tokens uiTokens, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	if len(tokens.Sizes) < 2 {
		return
	}
	present := map[float32]bool{}
	for _, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.FontSize < 17 {
			continue
		}
		present[n.FontSize] = true
	}
	var used []float32
	for s := range present {
		used = append(used, s)
	}
	if len(used) < 2 {
		return
	}
	sort.Slice(used, func(a, b int) bool { return used[a] > used[b] })
	// Every token size between the largest and smallest heading used must
	// appear too, or the view skips a step.
	for _, s := range tokens.Sizes {
		if s < used[len(used)-1] || s > used[0] {
			continue
		}
		hit := false
		for _, u := range used {
			if float32(math.Abs(float64(u-s))) <= 0.51 {
				hit = true
				break
			}
		}
		if !hit {
			uiFail(res, t, "type/heading-order", "headings", fmt.Sprintf("no %spt step between %s and %s", uiFmt(s), uiFmt(used[len(used)-1]), uiFmt(used[0])), "no skipped step", &c)
		}
	}
}

// --- D. Colour and contrast ---------------------------------------------------

// ruleContrastText: text on its background meets 4.5:1, or 3:1 when large.
func ruleContrastText(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || n.Disabled || n.Colour == "" {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" {
			continue
		}
		ratio, ok := uiContrast(n.Colour, bg)
		if !ok {
			continue
		}
		need := 4.5
		if n.FontSize >= 24 || (n.FontSize >= 18.66 && n.FontWeight >= 700) {
			need = 3
		}
		if ratio < need {
			uiFail(res, t, "contrast/text", uiName(n),
				fmt.Sprintf("%.2f:1 %s on %s", ratio, n.Colour, bg), fmt.Sprintf("%.1f:1", need), &c)
		}
	}
}

// ruleContrastSpan: every styled run of rich text meets the text floor
// against its own background, not only the element's colour.
func ruleContrastSpan(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiShown(n) || n.Disabled || len(n.Spans) == 0 {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" {
			continue
		}
		for _, sp := range n.Spans {
			fg := sp.Colour
			if fg == "" {
				fg = n.Colour
			}
			if fg == "" {
				continue
			}
			sbg := bg
			if sp.Background != "" {
				sbg = uiOver(bg, sp.Background)
			}
			ratio, ok := uiContrast(fg, sbg)
			if !ok {
				continue
			}
			size := sp.FontSize
			if size == 0 {
				size = n.FontSize
			}
			weight := sp.FontWeight
			if weight == 0 {
				weight = n.FontWeight
			}
			need := 4.5
			if size >= 24 || (size >= 18.66 && weight >= 700) {
				need = 3
			}
			if ratio < need {
				uiFail(res, t, "contrast/span", uiName(n)+" span "+uiShort(sp.Text, 24),
					fmt.Sprintf("%.2f:1 %s on %s", ratio, fg, sbg), fmt.Sprintf("%.1f:1", need), &c)
			}
		}
	}
}

// ruleContrastPlaceholder: an input's placeholder meets the body text floor.
func ruleContrastPlaceholder(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiShown(n) || !n.Placeholder || n.Disabled || n.Colour == "" {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" {
			continue
		}
		ratio, ok := uiContrast(n.Colour, bg)
		if !ok {
			continue
		}
		if ratio < 4.5 {
			uiFail(res, t, "contrast/placeholder", uiName(n),
				fmt.Sprintf("%.2f:1 %s on %s", ratio, n.Colour, bg), "4.5:1", &c)
		}
	}
}

// ruleContrastNonText: borders and icons meet 3:1 against what is next to
// them. WCAG 1.4.11 covers controls and meaningful graphics, so a decorative
// separator or card edge on a non-interactive surface is out of scope; a
// clickable control, a focus ring and an icon are always measured.
func ruleContrastNonText(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		if !n.Icon && !n.Clickable && !n.FocusVisible {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" || n.BorderColour == "" {
			continue
		}
		bordered := uiBordered(n)
		if !bordered && !n.Icon {
			continue
		}
		ink := n.BorderColour
		if n.Icon && n.Colour != "" {
			// An icon paints with its ink, not with a border colour.
			ink = n.Colour
		}
		if n.Background != "" && uiSameRGB(ink, n.Background) {
			// A filled control whose border matches its fill shows its edge by
			// the fill against what sits behind it, not the border against
			// itself.
			if p, ok := idx[n.Parent]; ok {
				bg = uiBackground(t.Nodes, idx, p)
			}
		}
		ratio, ok := uiContrast(ink, bg)
		if !ok {
			continue
		}
		if ratio < 3 {
			kind := "border"
			if n.Icon {
				kind = "icon"
			}
			uiFail(res, t, "contrast/nontext", uiName(n),
				fmt.Sprintf("%s %.2f:1 %s on %s", kind, ratio, ink, bg), "3:1", &c)
		}
	}
}

// ruleSearchHighlight: a search match run keeps at least 4.5:1 between its ink
// and its own tinted highlight, so the matched word stays easy to read.
func ruleSearchHighlight(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiShown(n) || n.Disabled || len(n.Spans) == 0 {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" {
			continue
		}
		for _, sp := range n.Spans {
			if sp.Background == "" {
				continue
			}
			fg := sp.Colour
			if fg == "" {
				fg = n.Colour
			}
			if fg == "" {
				continue
			}
			sbg := uiOver(bg, sp.Background)
			ratio, ok := uiContrast(fg, sbg)
			if !ok {
				continue
			}
			if ratio < 4.5 {
				uiFail(res, t, "contrast/search-highlight", uiName(n)+" match "+uiShort(sp.Text, 24),
					fmt.Sprintf("%.2f:1 %s on %s", ratio, fg, sbg), "4.5:1", &c)
			}
		}
	}
}

// ruleErrorInk: the quiet error ink reads at 7:1 on its own banner surface
// and on the window base in both themes, so error strips never turn loud or
// drop back to secondary ink.
func ruleErrorInk(res *uiRuleResult, tokens uiTokens) {
	t := uiTree{View: "tokens", Size: "-", Theme: "-"}
	if len(tokens.Errors) == 0 {
		uiUnmeasured(res, "contrast/error-ink", "the token list carries no error pair")
		return
	}
	for _, theme := range []string{"light", "dark"} {
		e, ok := tokens.Errors[theme]
		if !ok || e.Ink == "" || e.Surface == "" || e.Base == "" {
			uiAdd(res, t, "contrast/error-ink", theme+" error pair", "missing error tokens", "ink, surface and window base")
			continue
		}
		for _, pair := range []struct {
			name, bg string
		}{{"banner", e.Surface}, {"window", e.Base}} {
			ratio, ok := uiContrast(e.Ink, pair.bg)
			if !ok {
				continue
			}
			if ratio < 7 {
				uiAdd(res, t, "contrast/error-ink", theme+" error ink on "+pair.name,
					fmt.Sprintf("%.2f:1 %s on %s", ratio, e.Ink, pair.bg), "7.0:1")
			}
		}
	}
}

// ruleContrastDisabled: disabled text still reads at 2.5:1.
func ruleContrastDisabled(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for i, n := range t.Nodes {
		if !uiText(n) || !uiShown(n) || !n.Disabled || n.Colour == "" {
			continue
		}
		bg := uiBackground(t.Nodes, idx, i)
		if bg == "" {
			continue
		}
		ratio, ok := uiContrast(n.Colour, bg)
		if !ok {
			continue
		}
		if ratio < 2.5 {
			uiFail(res, t, "contrast/disabled-exempt", uiName(n),
				fmt.Sprintf("%.2f:1 %s on %s", ratio, n.Colour, bg), "2.5:1", &c)
		}
	}
}

// ruleTokenOnly: every colour is a theme token, none written inline. A
// translucent token is still the token's colour, so the RGB triple decides.
func ruleTokenOnly(res *uiRuleResult, t uiTree, tokens uiTokens, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	if len(tokens.Colours) == 0 {
		return
	}
	known := map[string]bool{}
	for _, s := range tokens.Colours {
		if r, g, b, _, ok := uiRGBA(s); ok {
			known[fmt.Sprintf("#%02X%02X%02X", r, g, b)] = true
		}
	}
	check := func(n uiNode, kind, value string) {
		r, g, b, _, ok := uiRGBA(value)
		if !ok {
			return
		}
		if !known[fmt.Sprintf("#%02X%02X%02X", r, g, b)] {
			uiFail(res, t, "color/token-only", uiName(n), kind+" "+value+" is not a token", "a theme token", &c)
		}
	}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		check(n, "text", n.Colour)
		check(n, "background", n.Background)
		check(n, "border", n.BorderColour)
	}
}

// rulePureEnds: no #000000 or #FFFFFF as a surface or ink colour.
func rulePureEnds(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		for _, p := range []struct{ kind, value string }{
			{"text", n.Colour}, {"background", n.Background}, {"border", n.BorderColour},
		} {
			if !strings.HasPrefix(p.value, "#") || len(p.value) < 7 {
				continue
			}
			// ArcMD selected rows are translucent white fills (white 74% /
			// 13%), not an opaque pure white surface.
			if len(p.value) >= 9 && !strings.EqualFold(p.value[7:9], "FF") {
				continue
			}
			rgb := strings.ToUpper(p.value[1:7])
			if rgb == "000000" || rgb == "FFFFFF" {
				uiFail(res, t, "color/pure-black-white", uiName(n), p.kind+" "+p.value, "a tinted colour", &c)
			}
		}
	}
}

// --- E. Targets and pointer ---------------------------------------------------

// target/macos-min: every clickable node is at least 20x20.
func ruleMacOSMin(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		if n.W < 20 || n.H < 20 {
			uiFail(res, t, "target/macos-min", uiName(n),
				fmt.Sprintf("%s x %s", uiFmt(n.W), uiFmt(n.H)), "20 x 20", &c)
		}
	}
}

// target/tiny-gap: a control under 24x24 keeps 24px of room, so its circles
// do not overlap.
func ruleTinyGap(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, parent := range t.Nodes {
		list := kids[parent.ID]
		if len(list) < 2 {
			continue
		}
		for a := 0; a < len(list)-1; a++ {
			na := t.Nodes[list[a]]
			if !na.Clickable || !uiShown(na) || (na.W >= 24 && na.H >= 24) {
				continue
			}
			for b := a + 1; b < len(list); b++ {
				nb := t.Nodes[list[b]]
				if !nb.Clickable || !uiShown(nb) || (nb.W >= 24 && nb.H >= 24) {
					continue
				}
				dx := (na.X + na.W/2) - (nb.X + nb.W/2)
				dy := (na.Y + na.H/2) - (nb.Y + nb.H/2)
				d := float32(math.Hypot(float64(dx), float64(dy)))
				if d < 24 {
					uiFail(res, t, "target/tiny-gap", uiName(na),
						fmt.Sprintf("%s from %q", uiFmt(d), uiName(nb)), "24", &c)
				}
			}
		}
	}
}

// space/rail-choice-inset: a rail row's chosen or hovered tint keeps the
// icon clear of its left edge, at every depth, matching the note-list pill.
func ruleRailChoiceInset(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Background == "" {
			continue
		}
		if !strings.HasPrefix(n.Key, "rail:") && !strings.HasPrefix(n.Key, "rail-item:") {
			continue
		}
		if n.Pad[3]+0.5 < railChoiceInset || n.Pad[1]+0.5 < railChoiceInset {
			uiFail(res, t, "space/rail-choice-inset", uiName(n),
				fmt.Sprintf("tinted row pad left %s, right %s", uiFmt(n.Pad[3]), uiFmt(n.Pad[1])),
				fmt.Sprintf("at least %s inside the tint", uiFmt(railChoiceInset)), &c)
		}
	}
}

// space/surface-padding: locks the audited padding and rhythm table of the
// main surfaces so a future change cannot drift. It checks the note card's
// one equal inset and reading-column spine, the writing body's zero inset,
// note-list rows, rail rows, the search field, every settings page and field,
// the menu panel/heading/rows, and the command palette's dialog and search.
func ruleSurfacePadding(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	check := func(name string, n uiNode, want [4]float32) {
		if uiNear(n.Pad[0], want[0], 0.5) && uiNear(n.Pad[1], want[1], 0.5) &&
			uiNear(n.Pad[2], want[2], 0.5) && uiNear(n.Pad[3], want[3], 0.5) {
			return
		}
		uiFail(res, t, "space/surface-padding", name,
			fmt.Sprintf("pad [%s %s %s %s]", uiFmt(n.Pad[0]), uiFmt(n.Pad[1]), uiFmt(n.Pad[2]), uiFmt(n.Pad[3])),
			fmt.Sprintf("pad [%s %s %s %s]", uiFmt(want[0]), uiFmt(want[1]), uiFmt(want[2]), uiFmt(want[3])), &c)
	}
	// The note card has one shared inset, and the meta bar, title, writing
	// tools, writing body and preview measure sit on one reading spine.
	if pane, ok := uiKeyNode(t, "editor-pane"); ok {
		p := pane.Pad[0]
		if !uiNear(p, surfaceInsetCompact, 0.5) && !uiNear(p, surfaceInsetWide, 0.5) {
			uiFail(res, t, "space/surface-padding", "editor-pane",
				fmt.Sprintf("pad [%s %s %s %s]", uiFmt(pane.Pad[0]), uiFmt(pane.Pad[1]), uiFmt(pane.Pad[2]), uiFmt(pane.Pad[3])),
				fmt.Sprintf("one equal %s or %s inset on all four sides", uiFmt(surfaceInsetCompact), uiFmt(surfaceInsetWide)), &c)
		} else {
			check("editor-pane", pane, [4]float32{p, p, p, p})
		}
		var sx, sw float32
		haveSpine := false
		for _, key := range []string{"editor-meta-bar", "title-field", "writing-tools-measure", "preview-measure"} {
			n, ok := uiKeyNode(t, key)
			if !ok || !uiShown(n) {
				continue
			}
			if !haveSpine {
				sx, sw, haveSpine = n.X, n.W, true
				continue
			}
			if !uiNear(n.X, sx, 0.5) || !uiNear(n.W, sw, 0.5) {
				uiFail(res, t, "space/surface-padding", key,
					fmt.Sprintf("x %s w %s, reading spine x %s w %s", uiFmt(n.X), uiFmt(n.W), uiFmt(sx), uiFmt(sw)),
					"one reading-column spine", &c)
			}
		}
		for _, n := range t.Nodes {
			if !uiShown(n) || !strings.HasPrefix(n.Key, "body:") {
				continue
			}
			check("writing body", n, [4]float32{0, 0, 0, 0})
			if haveSpine && !uiNear(n.X, sx, 0.5) {
				uiFail(res, t, "space/surface-padding", "writing body",
					fmt.Sprintf("left %s, reading spine %s", uiFmt(n.X), uiFmt(sx)), "the reading-column spine", &c)
			}
		}
		if bar, ok := uiKeyNode(t, "editor-meta-bar"); ok {
			check("editor-meta-bar", bar, [4]float32{0, 0, 0, 0})
		}
	}
	// Note-list rows and rail rows are fixed-height centered rows: their side
	// inset is the shared choice inset and their vertical air comes from height.
	if list, ok := uiKeyNode(t, "note-list"); ok {
		for _, ci := range kids[list.ID] {
			wrap := t.Nodes[ci]
			if !uiShown(wrap) || wrap.Key == "" || !uiNear(wrap.H, rowHeight, 0.5) {
				continue
			}
			var row *uiNode
			for _, ri := range kids[wrap.ID] {
				d := t.Nodes[ri]
				if uiShown(d) && d.Key == wrap.Key && uiNear(d.H, rowHeight, 0.5) {
					copy := d
					row = &copy
					break
				}
			}
			if row == nil {
				uiFail(res, t, "space/surface-padding", "note row", "no row content inside the list item wrapper", "a 36 DIP row with the shared inset", &c)
				continue
			}
			check("note row", *row, [4]float32{0, noteListInset, 0, noteListInset})
			if !uiNear(row.Radius, rowRadius, 0.01) {
				uiFail(res, t, "space/surface-padding", "note row",
					"radius "+uiFmt(row.Radius), "the shared row radius "+uiFmt(rowRadius), &c)
			}
		}
	}
	for _, n := range t.Nodes {
		if !uiShown(n) {
			continue
		}
		if !strings.HasPrefix(n.Key, "rail:") && !strings.HasPrefix(n.Key, "rail-item:") {
			continue
		}
		if !uiNear(n.H, navRowHeight, 0.5) {
			uiFail(res, t, "space/surface-padding", "rail row",
				"height "+uiFmt(n.H), "the rail row height "+uiFmt(navRowHeight), &c)
		}
		check("rail row", n, [4]float32{0, railChoiceInset, 0, railChoiceInset})
		if !uiNear(n.Radius, rowRadius, 0.01) {
			uiFail(res, t, "space/surface-padding", "rail row",
				"radius "+uiFmt(n.Radius), "the shared row radius "+uiFmt(rowRadius), &c)
		}
	}
	// The list search field: a 34 DIP glass box with a 12 DIP side row, a 4 DIP
	// input inset and a 20 DIP shortcut badge with an 8 DIP side inset.
	if field, ok := uiKeyNode(t, "search-field"); ok {
		if !uiNear(field.H, 34, 0.5) {
			uiFail(res, t, "space/surface-padding", "search-field",
				"height "+uiFmt(field.H), "34 DIP", &c)
		}
		for _, ci := range kids[field.ID] {
			row := t.Nodes[ci]
			if !uiShown(row) || row.H <= 0 {
				continue
			}
			check("search-field row", row, [4]float32{0, noteListInset, 0, noteListInset})
		}
		if in, ok := uiKeyNode(t, "search"); ok {
			check("search input", in, [4]float32{space1, space1, space1, space1})
		}
		if kbd, ok := uiKeyNode(t, "search-kbd"); ok {
			check("search-kbd", kbd, [4]float32{0, space2, 0, space2})
			if !uiNear(kbd.H, 20, 0.5) {
				uiFail(res, t, "space/surface-padding", "search-kbd",
					"height "+uiFmt(kbd.H), "20 DIP", &c)
			}
		}
	}
	// Every settings sheet: one equal page inset, the flat 8 DIP nav inset,
	// 8/12 DIP fields, 8/16 DIP action buttons, and General's bottom identity.
	for _, key := range []string{"settings-general", "settings-sync", "settings-security", "settings-clipper"} {
		n, ok := uiKeyNode(t, key)
		if !ok {
			continue
		}
		check(key, n, [4]float32{space1, 0, space1, 0})
		if key != "settings-general" {
			continue
		}
		body, bok := uiKeyNode(t, "settings-body")
		cards, cok := uiKeyNode(t, "settingsCards")
		ident, iok := uiKeyNode(t, "settings-identity")
		if !iok {
			uiFail(res, t, "space/surface-padding", "settings-general", "app identity block missing", "the General identity anchor", &c)
			continue
		}
		if !uiNear(ident.W, settingsCardWidth, 0.5) || (cok && !uiNear(ident.X, cards.X, 0.5)) {
			uiFail(res, t, "space/surface-padding", "settings-identity",
				fmt.Sprintf("x %s w %s, form spine x %s", uiFmt(ident.X), uiFmt(ident.W), uiFmt(cards.X)),
				"the form spine at "+uiFmt(settingsCardWidth)+" DIP wide", &c)
		}
		if bok && !uiNear(ident.Y+ident.H, body.Y+body.H-space1, 0.5) {
			uiFail(res, t, "space/surface-padding", "settings-identity",
				fmt.Sprintf("bottom %s, page content bottom %s", uiFmt(ident.Y+ident.H), uiFmt(body.Y+body.H-space1)),
				"the General page bottom inset", &c)
		}
	}
	if nav, ok := uiKeyNode(t, "settings-nav"); ok {
		check("settings-nav", nav, [4]float32{space2, space2, space2, space2})
	}
	for _, n := range t.Nodes {
		if !uiShown(n) || !uiAncestorKey(t, idx, n, "settings-fields") || !strings.HasPrefix(n.Key, "settings-") {
			continue
		}
		if n.Key == "settings-token-copy" || n.Key == "settings-token-regenerate" {
			check(n.Key, n, [4]float32{space2, space4, space2, space4})
			continue
		}
		if n.Pad[1] > 0 || n.Pad[3] > 0 {
			check(n.Key, n, [4]float32{space2, space3, space2, space3})
		}
	}
	// Menus: the panel and heading share the 8 DIP inset and the rows keep
	// one equal inset on all four sides.
	for _, panel := range t.Nodes {
		if !uiShown(panel) || panel.Key != "menu-panel" {
			continue
		}
		check("menu-panel", panel, [4]float32{menuPanelInset, menuPanelInset, menuPanelInset, menuPanelInset})
		for _, di := range uiSubtree(t.Nodes, kids, panel.ID) {
			d := t.Nodes[di]
			if !uiShown(d) {
				continue
			}
			if d.Key == "menu-heading" {
				check("menu-heading", d, [4]float32{menuHeadPadY, menuHeadPadX, menuHeadPadY, menuHeadPadX})
				continue
			}
			if d.Clickable && uiNear(d.H, menuRowHeight, 0.5) && (d.Pad[0] > 0 || d.Pad[1] > 0) {
				check("menu row", d, [4]float32{menuRowPadY, menuRowPadX, menuRowPadY, menuRowPadX})
			}
		}
	}
	// The command palette: one 24 DIP dialog inset, an equal 8 DIP search box
	// around the 8/8 search field, and 8/8 palette rows.
	if input, ok := uiKeyNode(t, "palette-input"); ok {
		check("palette-input", input, [4]float32{space1, space1, space1, space1})
		if pi, ok := idx[input.Parent]; ok {
			check("palette search box", t.Nodes[pi], [4]float32{space2, space2, space2, space2})
		}
		for p := input.Parent; p != 0; {
			pi, ok := idx[p]
			if !ok {
				break
			}
			anc := t.Nodes[pi]
			if anc.Role == "dialog" {
				check("palette dialog", anc, [4]float32{space5, space5, space5, space5})
				break
			}
			p = anc.Parent
		}
	}
	for _, n := range t.Nodes {
		if uiShown(n) && strings.HasPrefix(n.Key, "palette:") {
			check("palette row", n, [4]float32{menuRowPadY, menuRowPadX, menuRowPadY, menuRowPadX})
		}
	}
}

// space/settings-inset: the settings dialog keeps one equal inset on all four
// sides, and its title, body and footer share one content spine.
func ruleSettingsInset(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	title, ok := uiKeyNode(t, "settings-title")
	if !ok {
		return
	}
	var dialog uiNode
	found := false
	for p := title.Parent; p != 0; {
		pi, ok := idx[p]
		if !ok {
			break
		}
		anc := t.Nodes[pi]
		if anc.Role == "dialog" {
			dialog, found = anc, true
			break
		}
		p = anc.Parent
	}
	if !found {
		return
	}
	if !uiNear(dialog.Pad[0], dialog.Pad[1], 0.5) || !uiNear(dialog.Pad[1], dialog.Pad[2], 0.5) ||
		!uiNear(dialog.Pad[2], dialog.Pad[3], 0.5) || dialog.Pad[0] <= 0 {
		uiFail(res, t, "space/settings-inset", "settings dialog",
			fmt.Sprintf("pad %v", dialog.Pad), "one equal inset on all four sides", &c)
	}
	innerX := dialog.X + dialog.Border[3] + dialog.Pad[3]
	innerW := dialog.W - dialog.Border[1] - dialog.Border[3] - dialog.Pad[1] - dialog.Pad[3]
	for _, key := range []string{"settings-title", "settings-body", "settings-actions"} {
		n, ok := uiKeyNode(t, key)
		if !ok {
			uiFail(res, t, "space/settings-inset", key, "missing", "the dialog content spine", &c)
			continue
		}
		wantW := innerW - settingsScrollGutter
		if key == "settings-body" {
			wantW = innerW
		}
		if !uiNear(n.X, innerX, 0.5) || !uiNear(n.W, wantW, 0.5) {
			uiFail(res, t, "space/settings-inset", key,
				fmt.Sprintf("x %s w %s", uiFmt(n.X), uiFmt(n.W)),
				fmt.Sprintf("the dialog content x %s w %s", uiFmt(innerX), uiFmt(wantW)), &c)
		}
	}
}

// border/settings-flat: a settings page is a flat column. No filled, rounded
// card sits inside the dialog; fields, buttons and the appearance choices are
// controls, not nested surfaces.
func ruleSettingsFlat(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	scroll, ok := uiKeyNode(t, "settings-fields")
	if !ok {
		return
	}
	for _, di := range uiSubtree(t.Nodes, kids, scroll.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || n.Background == "" || n.Radius < 6 || n.W < 200 {
			continue
		}
		switch n.Role {
		case "dialog", "radio", "button", "popupbutton", "textbox":
			continue
		}
		if strings.HasPrefix(n.Key, "settings-") {
			continue
		}
		uiFail(res, t, "border/settings-flat", uiName(n),
			"filled rounded card inside the settings page", "one flat page", &c)
	}
}

// state/settings-sidebar-flat: the chosen section row is the rail's quiet tint,
// with no border and no card around it. The rail never shows a scrollbar or
// reserves a gutter for one.
func ruleSettingsSidebarFlat(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	nav, ok := uiKeyNode(t, "settings-nav")
	if !ok {
		return
	}
	if nav.Scrollbar || nav.OverflowY {
		uiFail(res, t, "state/settings-sidebar-flat", uiName(nav),
			"sidebar paints a scrollbar or overflows", "a fixed rail with no scrollbar", &c)
	}
	for _, di := range uiSubtree(t.Nodes, kids, nav.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || !n.Checked {
			continue
		}
		if n.Background == "" {
			uiFail(res, t, "state/settings-sidebar-flat", uiName(n),
				"chosen row paints no tint", "the flat rail tint", &c)
		}
		if uiBordered(n) {
			uiFail(res, t, "state/settings-sidebar-flat", uiName(n),
				"chosen row paints a border", "the flat rail tint", &c)
		}
		if !uiNear(n.Radius, radiusControl, 0.01) {
			uiFail(res, t, "state/settings-sidebar-flat", uiName(n),
				"radius "+uiFmt(n.Radius), "the shared control radius", &c)
		}
	}
}

// layout/settings-fixed-footer: the title and the actions stay outside the
// section scroll, above and below it.
func ruleSettingsFixedFooter(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	scroll, ok := uiKeyNode(t, "settings-fields")
	if !ok {
		return
	}
	inside := func(n uiNode) bool {
		for p := n.Parent; p != 0; {
			if p == scroll.ID {
				return true
			}
			pi, ok := idx[p]
			if !ok {
				return false
			}
			p = t.Nodes[pi].Parent
		}
		return false
	}
	title, tok := uiKeyNode(t, "settings-title")
	actions, aok := uiKeyNode(t, "settings-actions")
	if !tok || !aok {
		return
	}
	if inside(title) || inside(actions) {
		uiFail(res, t, "layout/settings-fixed-footer", "settings",
			"title or actions scroll with the page", "a fixed title and footer", &c)
	}
	if title.Y+title.H > scroll.Y+0.5 {
		uiFail(res, t, "layout/settings-fixed-footer", "settings-title",
			"title overlaps the scroll", "a fixed title above it", &c)
	}
	if actions.Y < scroll.Y+scroll.H-0.5 {
		uiFail(res, t, "layout/settings-fixed-footer", "settings-actions",
			"actions overlap the scroll", "a fixed footer below it", &c)
	}
	if actions.Background != "" || len(actions.Shadows) > 0 {
		uiFail(res, t, "layout/settings-fixed-footer", "settings-actions",
			"footer paints a box", "a footer separated by a hairline, not a box", &c)
	}
	hairline := false
	for _, n := range t.Nodes {
		if !uiShown(n) || n.W < actions.W-1 || n.H <= 0 || n.H > 1.5 {
			continue
		}
		if n.Y < scroll.Y+scroll.H-0.5 || n.Y+n.H > actions.Y+0.5 {
			continue
		}
		if n.Background != "" || n.BorderColour != "" {
			hairline = true
			break
		}
	}
	if !hairline {
		uiFail(res, t, "layout/settings-fixed-footer", "settings",
			"no hairline between the scroll and the footer", "a separate footer with a hairline", &c)
	}
}

// layout/settings-rows: one simple setting is one row with its control flush
// with the form's right edge. A row may carry a quiet one-line description on
// the left, but where the label already carries the meaning (Appearance) the
// description is optional and must not wrap. Full-width fields use their own
// field helper.
func ruleSettingsRows(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || !strings.HasPrefix(n.Key, "settings-row-") {
			continue
		}
		controlRight := float32(-1)
		for _, di := range uiSubtree(t.Nodes, kids, n.ID) {
			d := t.Nodes[di]
			if !uiShown(d) {
				continue
			}
			if uiText(d) && d.Text != "" && d.FontSize > 0 && d.FontSize <= sizeSmall+0.6 {
				if d.TextLines > 1 {
					uiFail(res, t, "layout/settings-rows", uiName(n),
						fmt.Sprintf("description wraps to %d lines", d.TextLines), "one line", &c)
				}
			}
			switch d.Role {
			case "popupbutton", "textfield", "textbox", "radio", "checkbox", "switch":
				controlRight = max(controlRight, d.X+d.W)
			default:
				if d.Clickable || d.Label != "" {
					controlRight = max(controlRight, d.X+d.W)
				}
			}
		}
		if controlRight < n.X+n.W-1 {
			uiFail(res, t, "layout/settings-rows", uiName(n),
				fmt.Sprintf("control right %.1f, row right %.1f", controlRight, n.X+n.W), "the control flush right", &c)
		}
	}
}

// layout/settings-token-row: Copy and Regenerate share one row under the
// token field, and both stay inside its width.
func ruleSettingsTokenRow(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	token, ok := uiKeyNode(t, "settings-token")
	if !ok {
		return
	}
	copyBtn, cok := uiKeyNode(t, "settings-token-copy")
	regen, rok := uiKeyNode(t, "settings-token-regenerate")
	if !cok || !rok {
		uiFail(res, t, "layout/settings-token-row", "settings-token",
			"Copy or Regenerate is missing", "one aligned action row", &c)
		return
	}
	if !uiNear(copyBtn.Y, regen.Y, 0.5) || !uiNear(copyBtn.H, regen.H, 0.5) {
		uiFail(res, t, "layout/settings-token-row", "settings-token-actions",
			fmt.Sprintf("Copy y %s h %s, Regenerate y %s h %s", uiFmt(copyBtn.Y), uiFmt(copyBtn.H), uiFmt(regen.Y), uiFmt(regen.H)),
			"one aligned row", &c)
	}
	if copyBtn.Y < token.Y+token.H-0.5 {
		uiFail(res, t, "layout/settings-token-row", "settings-token-actions",
			"actions overlap the token field", "one row under the field", &c)
	}
	if copyBtn.X < token.X-0.5 || regen.X+regen.W > token.X+token.W+0.5 {
		uiFail(res, t, "layout/settings-token-row", "settings-token-actions",
			"actions run past the token field", "inside the field's width", &c)
	}
}

// layout/settings-scroll-gutter: the settings form column sits at the scroll
// start and leaves a reserved right-hand gutter for the scrollbar, so the
// fields, title and footer keep one symmetric content edge.
func ruleSettingsScrollGutter(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	scroll, ok := uiKeyNode(t, "settings-fields")
	if !ok {
		return
	}
	col, cok := uiKeyNode(t, "settingsCards")
	if !cok {
		uiFail(res, t, "layout/settings-scroll-gutter", "settings-fields",
			"the card column is missing", "a card column inside the scroll", &c)
		return
	}
	sx := scroll.X + scroll.Border[3] + scroll.Pad[3]
	sw := scroll.W - scroll.Border[1] - scroll.Border[3] - scroll.Pad[1] - scroll.Pad[3]
	gutter := sw - col.W
	if !uiNear(col.X, sx, 0.5) || col.W < 200 || gutter < settingsScrollBarWidth+space1 || gutter > space5 {
		uiFail(res, t, "layout/settings-scroll-gutter", "settingsCards",
			fmt.Sprintf("column x %s w %s in scroll x %s w %s, gutter %s", uiFmt(col.X), uiFmt(col.W), uiFmt(sx), uiFmt(sw), uiFmt(gutter)),
			"the form column at the scroll start with a reserved scrollbar gutter", &c)
	}
}

// layout/settings-scrollbar-clearance: the settings scrollbar keeps its own
// reserved gutter inside the settings body. No visible content sits under the
// bar's vertical lane, and the lane stays clear of the fixed title and footer.
func ruleSettingsScrollbarClearance(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	scroll, ok := uiKeyNode(t, "settings-fields")
	if !ok {
		return
	}
	barLeft := scroll.X + scroll.W - settingsScrollStyle().TrackWidth
	barRight := scroll.X + scroll.W
	barTop := scroll.Y
	barBottom := scroll.Y + scroll.H
	for _, di := range uiSubtree(t.Nodes, kids, scroll.ID) {
		n := t.Nodes[di]
		if !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		if n.X+n.W > barLeft+0.5 {
			uiFail(res, t, "layout/settings-scrollbar-clearance", uiName(n),
				fmt.Sprintf("right %s reaches the scrollbar lane at x %s", uiFmt(n.X+n.W), uiFmt(barLeft)),
				"content ending before the reserved scrollbar gutter", &c)
		}
	}
	if body, ok := uiKeyNode(t, "settings-body"); ok {
		if barTop < body.Y-0.5 || barBottom > body.Y+body.H+0.5 {
			uiFail(res, t, "layout/settings-scrollbar-clearance", "settings-fields",
				fmt.Sprintf("scrollbar lane y %s to %s outside body y %s to %s", uiFmt(barTop), uiFmt(barBottom), uiFmt(body.Y), uiFmt(body.Y+body.H)),
				"the scrollbar lane inside the settings body", &c)
		}
	}
	for _, key := range []string{"settings-title", "settings-actions"} {
		n, ok := uiKeyNode(t, key)
		if !ok {
			continue
		}
		overlapX := barLeft < n.X+n.W-0.5 && barRight > n.X+0.5
		overlapY := barTop < n.Y+n.H-0.5 && barBottom > n.Y+0.5
		if overlapX && overlapY {
			uiFail(res, t, "layout/settings-scrollbar-clearance", key,
				fmt.Sprintf("scrollbar lane %s,%s to %s,%s overlaps %s", uiFmt(barLeft), uiFmt(barTop), uiFmt(barRight), uiFmt(barBottom), uiName(n)),
				"the fixed title and footer clear of the scrollbar", &c)
		}
	}
}

// border/nested-surface: a filled settings card inside the bordered dialog
// paints no border of its own. One boundary per surface: the dialog keeps the
// outline and the card is a tonal fill.
func ruleBorderNestedSurface(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	col, ok := uiKeyNode(t, "settingsCards")
	if !ok {
		return
	}
	for _, ki := range kids[col.ID] {
		n := t.Nodes[ki]
		if !uiShown(n) || n.Background == "" || n.Radius < 6 || n.W < 200 || !uiBordered(n) {
			continue
		}
		borderedDialog := false
		for p := n.Parent; p != 0; {
			pi, ok := idx[p]
			if !ok {
				break
			}
			anc := t.Nodes[pi]
			if anc.Role == "dialog" && anc.Background != "" && uiBordered(anc) {
				borderedDialog = true
				break
			}
			p = anc.Parent
		}
		if borderedDialog {
			uiFail(res, t, "border/nested-surface", uiName(n),
				"settings card paints a border inside the bordered dialog", "one boundary per surface", &c)
		}
	}
}

// border/single-boundary: the segmented control is fills only, and an inset
// well card keeps one hairline boundary without a second tonal fill. This is
// the Round 9 one-boundary recipe for the Appearance switch, conflict and
// history previews, and the welcome card.
func ruleSingleBoundary(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || !strings.HasPrefix(n.Key, "seg-track:") {
			continue
		}
		if uiBordered(n) {
			uiFail(res, t, "border/single-boundary", uiName(n),
				"segmented track paints a border", "one fill boundary", &c)
		}
		for _, ci := range kids[n.ID] {
			seg := t.Nodes[ci]
			if uiShown(seg) && seg.Role == "radio" && uiBordered(seg) {
				uiFail(res, t, "border/single-boundary", uiName(seg),
					"segmented choice paints a border", "one fill boundary", &c)
			}
		}
	}
	checkCard := func(name string, n uiNode) {
		if !strings.Contains(n.Material, "glass") {
			uiFail(res, t, "border/single-boundary", name,
				"inset card material "+n.Material, "one glass surface with its lit rim", &c)
		}
		if n.BorderColour != "" || (uiBordered(n) && !(n.Border == [4]float32{1, 1, 1, 1} && n.BorderColour == "")) {
			uiFail(res, t, "border/single-boundary", name,
				"inset card paints a custom border", "one glass rim, no custom border", &c)
		}
		if n.Background != "" {
			uiFail(res, t, "border/single-boundary", name,
				"inset card paints a fill "+n.Background, "one glass surface, no extra fill", &c)
		}
	}
	for _, key := range []string{"conflict-copy-preview", "conflict-orig-preview", "history-body"} {
		if n, ok := uiKeyNode(t, key); ok {
			if p, ok := idx[n.Parent]; ok {
				checkCard(key+" card", t.Nodes[p])
			}
		}
	}
	for i, n := range t.Nodes {
		if n.Text != "Welcome to Joplin Lite" {
			continue
		}
		for p := n.Parent; p != 0; {
			pi, ok := idx[p]
			if !ok || pi == i {
				break
			}
			anc := t.Nodes[pi]
			if uiBordered(anc) || strings.Contains(anc.Material, "glass") || anc.Key == "welcome-card" {
				checkCard("welcome-card", anc)
				break
			}
			p = anc.Parent
		}
	}
}

// form/secret-placeholder: every empty password or secret field shows a
// placeholder. A filled secret shows its masked value instead, so only an
// empty field with no placeholder text fails.
func ruleSecretPlaceholder(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || !strings.HasPrefix(n.Key, "settings-") {
			continue
		}
		label := strings.ToLower(n.Label)
		secret := strings.Contains(n.Key, "pass") || strings.Contains(n.Key, "secret") ||
			strings.Contains(label, "password") || strings.Contains(label, "secret")
		if !secret || n.Placeholder || n.InkText != "" {
			continue
		}
		uiFail(res, t, "form/secret-placeholder", uiName(n),
			"empty secret field shows no placeholder", "a placeholder in every empty secret field", &c)
	}
}

// form/input-inset: every single-line text field keeps the same left and
// right padding, so a long value ends at the same inset on both sides.
func ruleInputInset(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !uiShown(n) || n.Role != "textfield" {
			continue
		}
		if !uiNear(n.Pad[3], n.Pad[1], 0.5) {
			uiFail(res, t, "form/input-inset", uiName(n),
				fmt.Sprintf("pad left %s, right %s", uiFmt(n.Pad[3]), uiFmt(n.Pad[1])),
				"the same left and right input inset", &c)
		}
	}
}

// target/padding-bezel: a control keeps at least 8px inside its own edge.
// An inline link is text in a sentence; padding it would break the line flow,
// and WCAG 2.5.8 exempts inline targets.
func rulePaddingBezel(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) || len(kids[n.ID]) == 0 {
			continue
		}
		if n.Role == "link" && uiText(n) && n.Background == "" && !uiBordered(n) {
			continue
		}
		inset := min(min(n.Pad[0], n.Pad[2]), min(n.Pad[1], n.Pad[3]))
		if inset < 8 {
			kind := "borderless"
			if uiBordered(n) {
				kind = "bordered"
			}
			uiFail(res, t, "target/padding-bezel", uiName(n),
				fmt.Sprintf("%s control, smallest inset %s", kind, uiFmt(inset)), "8", &c)
		}
	}
}

// target/invisible-hit: a small icon's hit region is larger than its drawing.
func ruleInvisibleHit(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) || n.W <= 0 || n.H <= 0 {
			continue
		}
		for _, i := range kids[n.ID] {
			icon := t.Nodes[i]
			if !icon.Icon || !uiShown(icon) || icon.W <= 0 || icon.H <= 0 {
				continue
			}
			if uiNear(n.W, icon.W, 1) && uiNear(n.H, icon.H, 1) {
				uiFail(res, t, "target/invisible-hit", uiName(n),
					fmt.Sprintf("hit %s x %s equals the icon %s x %s", uiFmt(n.W), uiFmt(n.H), uiFmt(icon.W), uiFmt(icon.H)), "hit region larger than the drawing", &c)
			}
		}
	}
}

// target/cursor: a clickable node shows a pointer or an I-beam.
func ruleCursor(res *uiRuleResult, t uiTree, idx map[uint64]int, kids map[uint64][]int) {
	var c uiCapCount
	for _, n := range t.Nodes {
		if !n.Clickable || !uiShown(n) {
			continue
		}
		switch n.Cursor {
		case "pointer", "text", "move", "ew", "ns", "nwse", "nesw":
			continue
		}
		uiFail(res, t, "target/cursor", uiName(n), "cursor "+n.Cursor, "pointer or text", &c)
	}
}
