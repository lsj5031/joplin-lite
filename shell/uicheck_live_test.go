//go:build uicheck

package main

import (
	"fmt"
	"hash/fnv"
	"image"
	"maps"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/config"
	"github.com/lsj5031/joplin-lite/internal/store"
	"github.com/lsj5031/joplin-lite/service"
)

// The live pass drives each view through the states one frame cannot show:
// a focus walk with Tab, a hover and press walk over the controls, a press
// behind each dialog, a slow sync, a restart on a file vault, and a
// destructive action. Every probe runs in the headless tester over the app's
// own view, at 1280x800 in both themes. It is part of the full sweep and is
// left out of --fast.

func uiProbeNow() time.Time {
	return time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)
}

// uiRunProbes runs the live pass over every state and returns what it saw.
func uiRunProbes(t *testing.T) []uiProbe {
	t.Helper()
	var probes []uiProbe
	for _, st := range uiStates {
		st := st
		for _, theme := range []string{"light", "dark"} {
			app, db := openNativeTestApp(t)
			svc := service.New(db)
			tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
			st.build(t, app, svc, tt)
			tt.SetSize(1280, 800)
			app.dark = theme == "dark"
			applyPalette(app.dark)
			tt.Frame()
			tt.Advance(240 * time.Millisecond)
			tt.Frame()
			p := uiProbe{View: st.name, Size: "1280x800", Theme: theme}
			rest := uiNodes(t, tt)
			uiProbeFocus(t, tt, &p)
			uiProbeControls(t, tt, rest, &p)
			uiProbeBars(t, tt, rest, &p)
			uiProbeModal(t, tt, uiNodes(t, tt), &p)
			if st.name == "delete-confirm" {
				p.Confirm = uiProbeConfirm(rest, app)
			}
			uiProbeAck(t, tt, rest, &p)
			app.dark = false
			applyPalette(false)
			_ = db.Close()
			probes = append(probes, p)
		}
	}
	return append(probes, uiRunAppProbes(t)...)
}

// uiProbeFocus presses Tab up to sixteen times and records every stop: what
// holds the focus and whether it paints a ring. A Tab that leaves nothing
// focused after something had it is a lost focus.
func uiProbeFocus(t *testing.T, tt *ui.Tester, p *uiProbe) {
	t.Helper()
	had := false
	for i := 0; i < 16; i++ {
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		ns := uiNodes(t, tt)
		var f *uiNode
		for j := range ns {
			if ns[j].Focused {
				f = &ns[j]
				break
			}
		}
		if f == nil {
			if had {
				p.FocusLost = true
			}
			return
		}
		had = true
		idx := uiIndex(ns)
		ringNode := *f
		for cur := *f; ; {
			if cur.Ring {
				ringNode = cur
				break
			}
			pIdx, ok := idx[cur.Parent]
			if !ok || ns[pIdx].ID == cur.ID {
				break
			}
			cur = ns[pIdx]
		}
		step := uiFocusStep{Name: uiName(*f), Role: f.Role, Ring: ringNode.Ring,
			RingColour: ringNode.RingColour, RingWidth: ringNode.RingWidth, RingOffset: ringNode.RingOffset}
		if ringNode.Ring {
			for pIdx, ok := idx[ringNode.Parent]; ok && ns[pIdx].ID != ringNode.ID; {
				if ns[pIdx].Clips {
					step.Clipped = true
					break
				}
				next, ok := idx[ns[pIdx].Parent]
				if !ok || next == pIdx {
					break
				}
				pIdx = next
			}
		}
		p.Focus = append(p.Focus, step)
	}
}

func uiColour(n uiNode) string {
	return n.Background + "|" + n.Colour
}

func uiFindSame(nodes []uiNode, want uiNode) (uiNode, bool) {
	for _, n := range nodes {
		if n.ID == want.ID {
			return n, true
		}
	}
	name := uiName(want)
	for _, n := range nodes {
		if uiName(n) == name && n.Role == want.Role {
			return n, true
		}
	}
	return uiNode{}, false
}

// uiShift is the largest box move of any node between two frames of one
// view, ignoring popups that appear or go.
func uiShift(a, b []uiNode) float32 {
	byID := make(map[uint64]uiNode, len(a))
	for _, n := range a {
		byID[n.ID] = n
	}
	var d float32
	for _, n := range b {
		if n.Overlay {
			continue
		}
		o, ok := byID[n.ID]
		if !ok || !uiShown(n) || !uiShown(o) {
			continue
		}
		for _, v := range []float32{n.X - o.X, n.Y - o.Y, n.W - o.W, n.H - o.H} {
			if v < 0 {
				v = -v
			}
			if v > d {
				d = v
			}
		}
	}
	return d
}

// uiProbeControls hovers and presses each clickable control, up to twelve per
// view, and records the pixels of its box in each state and whether the
// layout moved.
func uiProbeControls(t *testing.T, tt *ui.Tester, rest []uiNode, p *uiProbe) {
	t.Helper()
	restImg := tt.Image()
	scale := float32(0)
	if restImg != nil {
		scale = float32(restImg.Bounds().Dx()) / 1280
	}
	seen := 0
	// What the pointer can reach: a control cut off by its list's edge, or one
	// behind an open dialog, never gets the pointer, so hovering it and calling
	// the result a missing state is a fault the measure invents.
	dialog := false
	for _, n := range rest {
		if n.Modal && uiShown(n) {
			dialog = true
			break
		}
	}
	idx := uiIndex(rest)
	for _, c := range rest {
		if seen >= 12 {
			break
		}
		// A chosen row is measured too: a row that is chosen is still a row a
		// person points at, and its hover and press must show over the tint.
		if !c.Clickable || !uiShown(c) || c.Disabled || c.Clipped || c.W < 4 || c.H < 4 {
			continue
		}
		if c.Overlay != dialog {
			continue
		}
		if !uiOnScreen(rest, idx, idx[c.ID]) {
			continue
		}
		switch c.Role {
		case "button", "link", "checkbox", "radio", "switch", "popupbutton", "tab", "option", "auto":
		default:
			continue
		}
		if strings.HasPrefix(c.Key, "splitter") {
			continue
		}
		seen++
		cx, cy := c.X+c.W/2, c.Y+c.H/2
		restPixels := uiHashRect(restImg, scale, c.X, c.Y, c.W, c.H)
		if restPixels == "" {
			// The box fell outside the frame: nothing to compare.
			continue
		}
		step := uiHoverStep{Name: uiName(c), Role: c.Role, Rest: restPixels}
		tt.Move(cx, cy)
		// Hover and press colours crossfade: let the transition settle
		// before the frame, or every state looks like the one before it.
		tt.Advance(160 * time.Millisecond)
		tt.Frame()
		hover := uiNodes(t, tt)
		if hn, ok := uiFindSame(hover, c); ok {
			step.Hover = uiHashRect(tt.Image(), scale, hn.X, hn.Y, hn.W, hn.H)
			step.Hovered = hn.Hovered
		}
		if d := uiShift(rest, hover); d > step.Shift {
			step.Shift = d
		}
		tt.Press(cx, cy)
		tt.Advance(120 * time.Millisecond)
		tt.Frame()
		press := uiNodes(t, tt)
		if pn, ok := uiFindSame(press, c); ok {
			step.Press = uiHashRect(tt.Image(), scale, pn.X, pn.Y, pn.W, pn.H)
			step.Pressed = pn.Pressed
		}
		if d := uiShift(rest, press); d > step.Shift {
			step.Shift = d
		}
		tt.CancelPress()
		tt.Move(2, 2)
		tt.Frame()
		p.Hover = append(p.Hover, step)
	}
}

// uiProbeBars hovers each scroll container and records whether a bar appears
// and whether there is anything to scroll.
func uiProbeBars(t *testing.T, tt *ui.Tester, rest []uiNode, p *uiProbe) {
	t.Helper()
	for _, n := range rest {
		if !n.Scroll || !uiShown(n) || n.W < 16 || n.H < 16 {
			continue
		}
		tt.Move(n.X+n.W/2, n.Y+n.H/2)
		tt.Frame()
		hover := uiNodes(t, tt)
		m, ok := uiFindSame(hover, n)
		if !ok || !m.Scrollbar {
			continue
		}
		p.Bars = append(p.Bars, uiBarProbe{Name: uiName(n), Shown: true, Overflow: m.Overflow})
	}
	tt.Move(2, 2)
	tt.Frame()
}

// uiProbeModal sends a press to the window behind the first open dialog and
// records whether the dialog stays and the text behind it is unchanged.
func uiProbeModal(t *testing.T, tt *ui.Tester, rest []uiNode, p *uiProbe) {
	t.Helper()
	var dialog *uiNode
	for i := range rest {
		if rest[i].Modal && uiShown(rest[i]) {
			dialog = &rest[i]
			break
		}
	}
	if dialog == nil {
		return
	}
	if !dialog.Overlay {
		t.Fatalf("%s: the modal was exported as part of the background", p.View)
	}
	name := uiName(*dialog)
	tt.ClickAt(40, 300)
	tt.Frame()
	after := uiNodes(t, tt)
	still := false
	for _, n := range after {
		if n.Modal && uiShown(n) {
			still = true
			break
		}
	}
	p.Modal = &uiModalProbe{Name: name, StillOpen: still,
		BehindUnchanged: maps.Equal(uiModalBackground(rest), uiModalBackground(after))}
}

// uiModalBackground is the visible text behind a dialog. It counts text and
// labels, not node IDs: a virtualized list rebuilds its rows with new IDs
// when a frame repaints, and that is not a change a person can see.
func uiModalBackground(nodes []uiNode) map[string]int {
	visible := make(map[string]int)
	for _, n := range nodes {
		if !n.Overlay && uiShown(n) {
			visible[n.Text+"\x00"+n.Label]++
		}
	}
	return visible
}

// uiProbeConfirm reads the delete-confirm view: a dialog asks, and the note
// is still open while it asks.
func uiProbeConfirm(rest []uiNode, app *nativeApp) *uiConfirmProbe {
	asked := false
	open := false
	for _, n := range rest {
		if n.Modal && uiShown(n) {
			open = true
		}
	}
	if open {
		for _, n := range rest {
			if uiShown(n) && (strings.Contains(n.Text, "Delete") || strings.Contains(n.Label, "Delete")) {
				asked = true
				break
			}
		}
	}
	return &uiConfirmProbe{Action: "Delete note", Asked: asked, StillThere: app.note != nil}
}

// uiBehindDiffers is uiTreeDiffers over what is not in an overlay: a dialog
// that closes on a miss is not the window behind it changing.
func uiBehindDiffers(a, b []uiNode) bool {
	keep := func(ns []uiNode) []uiNode {
		var out []uiNode
		for _, n := range ns {
			if !n.Overlay {
				out = append(out, n)
			}
		}
		return out
	}
	return uiTreeDiffers(keep(a), keep(b))
}

// uiTreeDiffers reports whether any painted text, colour, disabled or hidden
// state changed between two frames.
func uiTreeDiffers(a, b []uiNode) bool {
	byID := make(map[uint64]uiNode, len(a))
	for _, n := range a {
		byID[n.ID] = n
	}
	seen := map[uint64]bool{}
	for _, n := range b {
		seen[n.ID] = true
		o, ok := byID[n.ID]
		if !ok {
			if uiShown(n) && (n.Text != "" || n.Background != "") {
				return true
			}
			continue
		}
		if o.Text != n.Text || o.Label != n.Label || uiColour(o) != uiColour(n) ||
			o.Disabled != n.Disabled || uiShown(o) != uiShown(n) {
			return true
		}
	}
	for _, n := range a {
		if !seen[n.ID] && uiShown(n) && (n.Text != "" || n.Background != "") {
			return true
		}
	}
	return false
}

// uiTextChanges lists the text that differs between two frames, for the
// busy probe's note.
func uiTextChanges(a, b []uiNode) []string {
	byID := make(map[uint64]string, len(a))
	for _, n := range a {
		if uiShown(n) && n.Text != "" {
			byID[n.ID] = n.Text
		}
	}
	var out []string
	for _, n := range b {
		if !uiShown(n) || n.Text == "" {
			continue
		}
		if t, ok := byID[n.ID]; ok && t != n.Text {
			out = append(out, n.Text)
		}
	}
	return out
}

func uiDisabled(nodes []uiNode) int {
	n := 0
	for _, x := range nodes {
		if x.Disabled && uiShown(x) && (x.Clickable || x.Key != "") {
			n++
		}
	}
	return n
}

// uiProbeAck clicks the first safe control and checks that the screen
// changed within 100ms.
func uiProbeAck(t *testing.T, tt *ui.Tester, rest []uiNode, p *uiProbe) {
	t.Helper()
	if p.Ack != nil {
		return
	}
	modal := false
	for _, n := range rest {
		if n.Modal && uiShown(n) {
			modal = true
			break
		}
	}
	var pick *uiNode
	rank := func(c uiNode) int {
		switch c.Role {
		case "button", "popupbutton":
			return 3
		case "tab":
			return 2
		case "checkbox", "radio", "switch", "option":
			return 1
		}
		return 0
	}
	best := 0
	for i := range rest {
		c := rest[i]
		if !c.Clickable || !uiShown(c) || c.Disabled || c.W < 8 || c.H < 8 {
			continue
		}
		if c.Overlay != modal {
			continue
		}
		text := strings.ToLower(c.Label + " " + c.Text + " " + c.Tooltip)
		if text == " " || strings.Contains(text, "delete") || strings.Contains(text, "remove") || strings.Contains(text, "discard") {
			continue
		}
		r := rank(c)
		if r == 0 {
			if c.Role != "auto" {
				continue
			}
			r = 1
		}
		if r > best {
			best, pick = r, &rest[i]
			if r == 3 {
				break
			}
		}
	}
	if pick == nil {
		return
	}
	tt.ClickAt(pick.X+pick.W/2, pick.Y+pick.H/2)
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	after := uiNodes(t, tt)
	p.Ack = &uiAckProbe{View: p.View, Action: uiName(*pick), Changed: uiTreeDiffers(rest, after)}
}

// uiRunAppProbes runs the three probes that need their own app: a sync in
// flight, a dialog asked for over another, and a restart on a file vault.
func uiRunAppProbes(t *testing.T) []uiProbe {
	t.Helper()
	var out []uiProbe

	// state/busy: a sync in flight with a slow backend.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		idle := uiNodes(t, tt)
		st := &syncStatus{}
		st.start()
		st.progress("push")
		app.be = &backend{status: st, cfg: &config.Config{SyncTarget: 7}}
		tt.Frame()
		busy := uiNodes(t, tt)
		changes := uiTextChanges(idle, busy)
		what := strings.Join(changes, "; ")
		if len(what) > 120 {
			what = what[:120]
		}
		shown := len(changes) > 0 || uiTreeDiffers(idle, busy)
		disabled := uiDisabled(busy) > uiDisabled(idle)
		// The running trigger must visibly move: hash its pixels, advance the
		// clock, and require the drawn frame to differ.
		moved := false
		for _, n := range busy {
			if n.Key != "footer-sync-now" || n.Hidden || n.Invisible || n.W <= 0 {
				continue
			}
			img := tt.Image()
			scale := float32(img.Bounds().Dx()) / 1280
			before := uiHashRect(img, scale, n.X, n.Y, n.W, n.H)
			tt.Advance(150 * time.Millisecond)
			tt.Frame()
			after := uiHashRect(tt.Image(), scale, n.X, n.Y, n.W, n.H)
			moved = before != after
			break
		}
		// The trigger must not start a second pass. Read the flag and press it:
		// the flag alone is the element's, not the node's.
		second := true
		for _, n := range busy {
			if n.Key != "footer-sync-now" || n.Hidden || n.Invisible || n.W <= 0 {
				continue
			}
			before := app.syncState()
			tt.ClickAt(n.X+n.W/2, n.Y+n.H/2)
			tt.Frame()
			tt.Advance(120 * time.Millisecond)
			tt.Frame()
			after := app.syncState()
			second = after.Revision == before.Revision && after.Pending == before.Pending
		}
		out = append(out, uiProbe{View: "sync-busy", Size: "1280x800", Theme: "light",
			Busy: &uiBusyProbe{Shown: shown, Disabled: disabled, Moved: moved, What: what, SecondPress: second}})
		_ = db.Close()
	}

	// state/dialog-stack: a dialog asked for while another is open.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		app.openSettings()
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		app.openPalette()
		tt.Frame()
		tt.Advance(220 * time.Millisecond)
		tt.Frame()
		ns := uiNodes(t, tt)
		dialogs := 0
		for _, n := range ns {
			if n.Role == "dialog" && uiShown(n) {
				dialogs++
			}
		}
		first, second := "settings", "palette"
		if uiCountText(ns, "Settings") == 0 {
			first = "settings (closed)"
		}
		out = append(out, uiProbe{View: "settings-sync", Size: "1280x800", Theme: "light",
			Stack: &uiStackProbe{First: first, Second: second, OneAtATime: dialogs <= 1}})
		_ = db.Close()
	}

	// state/menu-item, state/menu-anchor and state/menu-dialog: a menu walked,
	// its anchor taken away, and a dialog opened over it.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		work, _, long := seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		app.showNote(long.ID)
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		menu := &uiMenuProbe{View: "note-menu"}
		click(t, tt, "Note actions")
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		img := tt.Image()
		for _, name := range []string{"Mark as To-do", "Note history…", "Delete note…"} {
			item, ok := tt.AccessByRole(ui.RoleButton, name)
			if !ok || item.Bounds.W < 4 {
				t.Fatalf("note-menu probe could not reach %q", name)
			}
			before := uiHashRect(img, float32(img.Bounds().Dx())/1280, item.Bounds.X, item.Bounds.Y, item.Bounds.W, item.Bounds.H)
			tt.Move(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
			tt.Advance(160 * time.Millisecond)
			tt.Frame()
			after := uiHashRect(tt.Image(), float32(img.Bounds().Dx())/1280, item.Bounds.X, item.Bounds.Y, item.Bounds.W, item.Bounds.H)
			menu.Items = append(menu.Items, uiMenuItem{Name: name, Disabled: item.Disabled, Changed: before != after && before != ""})
			tt.Move(2, 2)
			tt.Frame()
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		// A menu whose anchor is taken away closes with it.
		app.savedSearches = []savedSearch{{Name: "Reading", Query: "reading"}}
		app.savedMenuOpen = true
		tt.Frame()
		app.savedSearches = nil
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		menu.AnchorGone = app.savedMenuOpen
		// A dialog opened over a menu leaves one surface that takes the pointer.
		app.noteMenuOpen = true
		tt.Frame()
		app.openSettings()
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		menu.ClosedUnderDialog = !app.noteMenuOpen
		// A press outside Settings lands on the dialog's own scrim: the dialog
		// dismisses (it is not a destructive confirm) and the note behind it
		// does not change.
		tt.ClickAt(20, 300)
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
		menu.BehindUnchanged = app.note != nil && app.note.ID == long.ID
		app.openSettings()
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		if !app.settingsOpen {
			t.Fatal("note-menu probe failed to open Settings")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		menu.EscapeCloses = !app.settingsOpen
		out = append(out, uiProbe{View: "note-menu", Size: "1280x800", Theme: "light", Menu: menu})
		_ = db.Close()
	}

	// target/hit-area: the splitter draws 8px but must take the pointer across
	// 20, centred on the same line.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		hit := &uiHitProbe{View: "splitter", Key: "splitter:list"}
		var box uiNode
		found := false
		for _, n := range uiNodes(t, tt) {
			if n.Key == "splitter:list" {
				box, found = n, true
			}
		}
		if found {
			hit.W, hit.H = box.W, box.H
			cx, cy := box.X+box.W/2, box.Y+box.H/2
			// Rect.Contains includes the left and top edges and excludes the
			// right and bottom. Sample the 20 pixels in [center-10, center+10).
			for i := range hit.Hits {
				tt.Move(cx+float32(i)-10, cy)
				tt.Frame()
				hit.Hits[i] = uiHovered(uiNodes(t, tt), "splitter:list")
			}
			for i := range hit.HitsY {
				tt.Move(cx, cy+float32(i)-10)
				tt.Frame()
				hit.HitsY[i] = uiHovered(uiNodes(t, tt), "splitter:list")
			}
		}
		out = append(out, uiProbe{View: "splitter", Size: "1280x800", Theme: "light", Hit: hit})
		_ = db.Close()
	}

	// state/confirm-outside: a miss on a destructive confirm does nothing, and
	// Escape answers it.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		app.confirmDelete = true
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		tt.ClickAt(40, 300)
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		stayed := app.confirmDelete
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		out = append(out, uiProbe{View: "delete-confirm", Size: "1280x800", Theme: "light",
			Outside: &uiOutsideProbe{Name: "Delete note", Stayed: stayed, Escaped: !app.confirmDelete}})
		_ = db.Close()
	}

	// scroll/paged-live: the paged note list preloads about two screens early,
	// appends without a button or loading row, keeps the top row anchored and
	// never shrinks the extent.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		work, _, _ := seedCaptures(t, svc)
		for i := 0; i < 150; i++ {
			addTestNote(t, svc, work.ID, fmt.Sprintf("Scroll note %03d", i), "body")
		}
		app.reloadNotebooks()
		app.reloadNotes()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		viewH := app.listScroll.ViewH
		near := app.list.NearEnd
		early := viewH > 0 && near == loadMoreNearRows(viewH) && float32(near)*rowHeight/viewH >= 1.9
		noButton := !tt.HasText("Load more") && !tt.HasText("Loading")
		if _, ok := tt.AccessByRole(ui.RoleButton, "Load more notes"); ok {
			noButton = false
		}
		app.list.ScrollTo(max(0, len(app.notes)-near-2), ui.Start)
		tt.Frame()
		firstBefore, lastBefore := app.list.Visible()
		yBefore, maxBefore := app.listScroll.Y, app.listScroll.MaxY
		probe := firstBefore + max(0, (lastBefore-firstBefore)/2)
		probeTitle := noteRowTitle(app.notes[probe])
		box, ok := tt.Find(probeTitle)
		if !ok {
			t.Fatalf("scroll probe row %q not in view", probeTitle)
		}
		tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, -1)
		tt.Frame()
		firstAfter, _ := app.list.Visible()
		anchor := firstAfter == firstBefore && abs32(app.listScroll.Y-yBefore) <= 1.5
		extent := app.listScroll.MaxY >= maxBefore-0.01 && app.listScroll.MaxY > maxBefore
		noButton = noButton && !tt.HasText("Load more") && !tt.HasText("Loading")
		out = append(out, uiProbe{View: "note-list-paged-live", Size: "1280x800", Theme: "light",
			Scroll: &uiScrollProbe{Early: early, NoButton: noButton, Anchor: anchor, Extent: extent}})
		_ = db.Close()
	}

	// state/search-focus-edge: a click on the search field changes its border
	// from the rest edge to the theme focus colour, in both themes.
	for _, dark := range []bool{false, true} {
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		seedCaptures(t, svc)
		app.reloadNotebooks()
		app.reloadTags()
		app.reloadNotes()
		app.dark = dark
		applyPalette(dark)
		theme := "light"
		if dark {
			theme = "dark"
		}
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		var field *uiNode
		for _, n := range uiNodes(t, tt) {
			if n.Key == "search-field" {
				field = &n
				break
			}
		}
		if field == nil {
			t.Fatal("the search field is not in the frame")
		}
		rest := field.BorderColour
		tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
		tt.Frame()
		tt.Advance(120 * time.Millisecond)
		tt.Frame()
		focused := ""
		for _, n := range uiNodes(t, tt) {
			if n.Key == "search-field" {
				focused = n.BorderColour
				break
			}
		}
		out = append(out, uiProbe{View: "search-focus", Size: "1280x800", Theme: theme,
			Search: &uiSearchFocusProbe{Rest: rest, Focused: focused}})
		_ = db.Close()
	}

	// scroll/edge-fade: reading and writing note views show fades only on
	// edges that can scroll, in light and dark themes.
	{
		app, db := openNativeTestApp(t)
		svc := service.New(db)
		work, _, _ := seedCaptures(t, svc)
		shortNote := addTestNote(t, svc, work.ID, "Short note", "One short line.")
		var body strings.Builder
		for i := 0; i < 120; i++ {
			fmt.Fprintf(&body, "%d. Checklist item %d with enough text to wrap onto a line.\n", i+1, i+1)
		}
		mediumNote := addTestNote(t, svc, work.ID, "Medium note", body.String())
		var chunkedBody strings.Builder
		for i := 0; i < 320; i++ {
			fmt.Fprintf(&chunkedBody, "Paragraph %03d with enough ordinary words to wrap onto a line and keep the preview scrolling.\n\n", i+1)
		}
		longNote := addTestNote(t, svc, work.ID, "Long note", chunkedBody.String())
		app.reloadNotebooks()
		app.reloadTags()
		app.selectedNotebook = work.ID
		app.reloadNotes()
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: uiProbeNow()})
		edge := &uiEdgeProbe{}
		record := func(theme, mode, pos string, st *ui.ScrollState, topKey, bottomKey string) {
			tt.Frame()
			tt.Frame()
			nodes := uiNodes(t, tt)
			shown := func(key string) bool {
				for _, n := range nodes {
					if n.Key == key && uiShown(n) {
						return true
					}
				}
				return false
			}
			edge.Cases = append(edge.Cases, uiEdgeCase{
				Theme: theme, Mode: mode, Position: pos,
				Top: shown(topKey), Bottom: shown(bottomKey),
				CanTop: st.Y > 0.5, CanBottom: st.MaxY > 0.5 && st.Y < st.MaxY-0.5,
			})
		}
		recordReading := func(theme, label, id string) {
			app.showNote(id)
			app.editing = false
			tt.Frame()
			tt.Frame()
			scroll := &app.previewScroll
			if len(app.previewChunks) > 0 {
				scroll = &app.previewListScroll
			}
			if label == "chunked" && len(app.previewChunks) == 0 {
				t.Fatalf("chunked preview fixture is not virtualized: %d runes", len([]rune(app.previewBody)))
			}
			if label == "single" && len(app.previewChunks) > 0 {
				t.Fatalf("single-block preview fixture unexpectedly made %d chunks", len(app.previewChunks))
			}
			if len(app.previewChunks) > 0 {
				app.previewList.ScrollTo(0, ui.Start)
			} else {
				app.previewScroll.Y = 0
			}
			record(theme, "reading", label+"-top", scroll, "preview-edge-top", "preview-edge-bottom")
			if len(app.previewChunks) > 0 {
				app.previewList.ScrollTo(len(app.previewChunks)/2, ui.Start)
			} else {
				app.previewScroll.Y = app.previewScroll.MaxY / 2
			}
			record(theme, "reading", label+"-mid", scroll, "preview-edge-top", "preview-edge-bottom")
			if len(app.previewChunks) > 0 {
				app.previewList.ScrollToEnd()
			} else {
				app.previewScroll.Y = app.previewScroll.MaxY
			}
			record(theme, "reading", label+"-end", scroll, "preview-edge-top", "preview-edge-bottom")
		}
		for _, dark := range []bool{false, true} {
			app.dark = dark
			applyPalette(dark)
			theme := "light"
			if dark {
				theme = "dark"
			}
			app.showNote(shortNote.ID)
			app.editing = false
			record(theme, "reading", "short", &app.previewScroll, "preview-edge-top", "preview-edge-bottom")
			recordReading(theme, "single", mediumNote.ID)
			recordReading(theme, "chunked", longNote.ID)

			app.showNote(shortNote.ID)
			app.toggleEdit()
			record(theme, "writing", "short", &app.writingScroll, "writing-edge-top", "writing-edge-bottom")

			app.showNote(longNote.ID)
			app.toggleEdit()
			record(theme, "writing", "top", &app.writingScroll, "writing-edge-top", "writing-edge-bottom")
			app.writingScroll.Y = app.writingScroll.MaxY / 2
			record(theme, "writing", "mid", &app.writingScroll, "writing-edge-top", "writing-edge-bottom")
			app.writingScroll.Y = app.writingScroll.MaxY
			record(theme, "writing", "end", &app.writingScroll, "writing-edge-top", "writing-edge-bottom")
		}
		app.dark = false
		applyPalette(false)
		out = append(out, uiProbe{View: "note-edge-fade", Size: "1280x800", Theme: "light and dark", Edge: edge})
		_ = db.Close()
	}

	// state/persist: the theme is changed, the vault closed and opened again.
	{
		path := filepath.Join(t.TempDir(), "vault")
		db, err := store.Open(path)
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		if err := saveDarkSetting(db, true); err != nil {
			t.Fatalf("saveDarkSetting: %v", err)
		}
		_ = db.Close()
		db2, err := store.Open(path)
		if err != nil {
			t.Fatalf("store.Open again: %v", err)
		}
		got := loadDarkSetting(db2)
		read := "light"
		if got {
			read = "dark"
		}
		out = append(out, uiProbe{View: "restart", Size: "-", Theme: "-",
			Persist: &uiPersistProbe{Key: "theme", Set: "dark", Read: read, OK: got}})
		_ = db2.Close()
	}
	return out
}

func uiCountText(nodes []uiNode, text string) int {
	n := 0
	for _, x := range nodes {
		if uiShown(x) && (x.Text == text || x.Label == text) {
			n++
		}
	}
	return n
}

// uiHashRect hashes the pixels of one control's box in a frame: two states
// that paint the same pixels hash the same. Rows whose look comes from a
// material or a pill are still seen this way.
func uiHashRect(img *image.RGBA, scale, x, y, w, h float32) string {
	if img == nil || scale <= 0 {
		return ""
	}
	b := img.Bounds()
	x0, y0 := int(x*scale), int(y*scale)
	x1, y1 := int((x+w)*scale), int((y+h)*scale)
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	if x1 <= x0 || y1 <= y0 {
		return ""
	}
	hs := fnv.New64a()
	for yy := y0; yy < y1; yy++ {
		off := img.PixOffset(x0, yy)
		_, _ = hs.Write(img.Pix[off : off+(x1-x0)*4])
	}
	return fmt.Sprintf("%x", hs.Sum64())
}

var _ = fmt.Sprintf
