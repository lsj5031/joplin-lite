package main

import (
	_ "embed"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// The native shell draws DESIGN.md. This file is the one place its tokens
// live: the palette, the type scale, the spacing rhythm, the motion and the
// theme that carries them into MyGO's widgets, so a screen never picks a
// color or a size of its own.

//go:embed fonts/Overpass.ttf
var overpassTTF []byte

//go:embed fonts/OverpassMono.ttf
var overpassMonoTTF []byte

// Field Notes: sage binding, warm paper, green ink. Semantic colors remain
// distinct so warnings and failures are never merely decorative.
var (
	darkPalette = false
	activeWash  = "sage"

	paper       = ui.Hex("#F9FAF5") // warm paper
	paperSunken = ui.Hex("#E9EEE3") // sage binding
	paperRaised = ui.Hex("#F9FAF5") // dialog and menu surfaces
	paperCard   = ui.Hex("#FCFCF8") // the raised editor and Ask cards
	inkNavy     = ui.Hex("#344238") // deep green ink
	inkSoft     = ui.Hex("#606F5A") // secondary text: at least 4.5:1 on sage and paper

	hairline       = ui.Hex("#DCE3D6")
	hairlineStrong = ui.Hex("#A8B69F")

	navyDeep = paperRaised
	navyLine = hairline
	navyText = inkSoft

	routeBlue     = ui.Hex("#566C4A") // primary actions and focus
	routeBlueSoft = routeBlue
	routeBlueDeep = ui.Hex("#485C3D")
	routeBlueDown = ui.Hex("#3C4E32")

	moss       = ui.Hex("#276B43") // synced
	mossBright = moss

	signalRed     = ui.Hex("#C8322B") // conflict and disruption
	signalRedSoft = signalRed

	amberInk    = ui.Hex("#8A5A12") // degraded, locked, waiting
	amberBright = amberInk

	violet = routeBlue // selection: rows, caret, text selection

	shadowPopover = ui.RGBA(15, 29, 45, 0.22) // the one shadow vocabulary entry
)

// applyPalette switches the Field Notes tokens between light and dark mode.
func applyPalette(dark bool) {
	darkPalette = dark
	if dark {
		paper = ui.Hex("#20271F")
		paperSunken = ui.Hex("#151B14")
		paperRaised = ui.Hex("#20271F")
		paperCard = ui.Hex("#262E26")
		inkNavy = ui.Hex("#E8ECDF")
		inkSoft = ui.Hex("#AFBAA5")
		hairline = ui.Hex("#364130")
		hairlineStrong = ui.Hex("#67765C")
		navyDeep = paperRaised
		navyLine = hairline
		navyText = inkSoft
		routeBlue = ui.Hex("#C1D2AD")
		routeBlueSoft = routeBlue
		routeBlueDeep = ui.Hex("#D1E0C0")
		routeBlueDown = ui.Hex("#A8BC93")
		moss = ui.Hex("#6BC48A")
		mossBright = moss
		signalRed = ui.Hex("#F06A63")
		signalRedSoft = signalRed
		amberInk = ui.Hex("#E5A94C")
		amberBright = amberInk
		violet = routeBlue
		shadowPopover = ui.RGBA(0, 0, 0, 0.45)
		return
	}
	paper = ui.Hex("#F9FAF5")
	paperSunken = ui.Hex("#E9EEE3")
	paperRaised = ui.Hex("#F9FAF5")
	paperCard = ui.Hex("#FCFCF8")
	inkNavy = ui.Hex("#344238")
	inkSoft = ui.Hex("#606F5A")
	hairline = ui.Hex("#DCE3D6")
	hairlineStrong = ui.Hex("#A8B69F")
	navyDeep = paperRaised
	navyLine = hairline
	navyText = inkSoft
	routeBlue = ui.Hex("#566C4A")
	routeBlueSoft = routeBlue
	routeBlueDeep = ui.Hex("#485C3D")
	routeBlueDown = ui.Hex("#3C4E32")
	moss = ui.Hex("#276B43")
	mossBright = moss
	signalRed = ui.Hex("#C8322B")
	signalRedSoft = signalRed
	amberInk = ui.Hex("#8A5A12")
	amberBright = amberInk
	violet = routeBlue
	shadowPopover = ui.RGBA(15, 29, 45, 0.22)
}

// Installed Humanist families with bundled Overpass fallbacks for reading and
// brand headings, while chrome and controls use the native OS UI font.
var (
	fontSans    = "Overpass"
	fontHeading = "Overpass"
)

const fontMono = "Overpass Mono"

// Spacious reading text, compact controls, and quiet sentence-case labels.
// Metadata never falls below 12 DIP: counts, timestamps and section labels are
// the text that helps someone find a note and trust sync.
var (
	sizeDisplay = float32(36)
	sizeTitle   = float32(24)
	sizeBody    = float32(17)
	sizeUI      = float32(13)
	sizeSmall   = float32(12)
	sizeLabel   = float32(12)
	sizeMono    = float32(12)
	sizeMonoSm  = float32(12)
)

var designPreferences ui.Preferences

// applyDesignPreferences follows applyPalette on each frame, so preferences
// can change live without compounding the palette or typography adjustments.
func applyDesignPreferences(c *ui.Context) {
	designPreferences = c.Preferences()
	sizeDisplay, sizeTitle, sizeBody = scaledText(c, 36), scaledText(c, 24), scaledText(c, 17)
	sizeUI, sizeSmall = scaledText(c, 13), scaledText(c, 12)
	sizeLabel, sizeMono, sizeMonoSm = sizeSmall, sizeSmall, sizeSmall
	if designPreferences.HighContrast {
		inkSoft = inkSoft.Mix(inkNavy, 0.4)
		hairline = hairline.Mix(inkNavy, 0.45)
		hairlineStrong = hairlineStrong.Mix(inkNavy, 0.45)
		navyLine, navyText = hairline, inkSoft
	}
}

// scaledText is for literal font sizes; the shared size tokens already scale.
func scaledText(c *ui.Context, size float32) float32 {
	if scale := c.Preferences().TextScale; scale > 0 {
		return size * scale
	}
	return size
}

// Two panes by default; notebook management opens on demand.
const (
	railWidth    = float32(260)
	railMinWidth = float32(200)
	railMaxWidth = float32(380)
	listWidth    = float32(300)
	listMinWidth = float32(240)
	listMaxWidth = float32(460)
	topBarHeight = float32(56)
	narrowWidth  = float32(1024)
	// Below this much editor content, opening Ask temporarily hides the rail
	// rather than squeezing the note into an unreadable column.
	minEditorBesideAsk = float32(480)
	rowHeight          = float32(36)
	cardGap            = float32(8)
	radiusControl      = float32(6)
	radiusSmall        = float32(4)
	radiusPanel        = float32(9)
	radiusCard         = float32(11)
)

// Motion runs only in response to interaction and respects reduced motion.
var (
	motionFade        = ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}
	motionHover       = ui.Animation{Duration: 110 * time.Millisecond, Ease: ui.EaseOut}
	motionEnterFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 170 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}
	motionBackdropFrames = []ui.Keyframe{
		{At: 0, Value: 0},
		{At: 140 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	}

	// motionPress is the shared feedback for a control whose fill changes on
	// hover or press. It moves no layout.
	motionPress = ui.ElementTransition{
		Duration: motionHover.Duration,
		Ease:     motionHover.Ease,
		Colors:   true,
		Shadows:  true,
	}
	// motionCrossfade fades between the two views of a pane:
	// writing and preview, or the narrow list and editor. Only opacity changes;
	// the destination is usable while it fades in.
	motionCrossfade = ui.ElementTransition{
		Duration: motionFade.Duration,
		Ease:     motionFade.Ease,
		Colors:   true,
		Enter:    &ui.Motion{},
		Exit:     &ui.Motion{},
	}
)

// Keep the transition registered when preferences change. Removing it tells
// MyGO the pane left and starts fading a copy of the still-visible pane.
func paneFade(c *ui.Context) ui.ElementTransition {
	if c.Preferences().ReduceMotion {
		return ui.ElementTransition{Duration: -1}
	}
	return motionCrossfade
}

var fontsOnce sync.Once

// registerFonts adds the two vendored families. Called once at startup, before
// the first window; a failure is logged rather than fatal, because the widget
// toolkit falls back to the system family and the app still works.
func registerFonts() {
	fontsOnce.Do(func() {
		if err := ui.RegisterFont(overpassTTF, "Overpass"); err != nil {
			slog.Warn("cannot register Overpass; falling back to the system font", "error", err)
		}
		if err := ui.RegisterFont(overpassMonoTTF, fontMono); err != nil {
			slog.Warn("cannot register Overpass Mono; falling back to the system font", "error", err)
		}
		// Use installed fonts without redistributing Apple's font files. Other
		// platforms retain the bundled family rather than relying on a silent fallback.
		for _, family := range ui.FontFamilies() {
			switch family.Name {
			case "Avenir Next":
				fontSans = family.Name
			case "Optima":
				fontHeading = family.Name
			}
		}
	})
}

// designTheme carries Field Notes into MyGo's standard widgets.
func designTheme() *ui.Theme {
	t := ui.LightTheme()
	if darkPalette {
		t = ui.DarkTheme()
	}
	t.Background = paper
	t.Surface = paperRaised
	t.SurfaceHover = paperSunken
	t.SurfacePressed = hairline
	t.Border = hairline
	t.Text = inkNavy
	t.TextMuted = inkSoft
	t.Accent = violet
	t.AccentHover = routeBlueDeep
	t.AccentPressed = routeBlueDown
	t.AccentText = paper
	if darkPalette {
		t.AccentText = paperSunken
	}
	t.Dark = darkPalette
	t.Danger = signalRed
	t.Warning = amberInk
	t.Success = moss
	t.Selection = violet.Alpha(0.25)
	t.Focus = routeBlue.Alpha(0.6)
	if designPreferences.HighContrast {
		t.Focus = routeBlue
	}
	t.Inverse = inkNavy
	t.InverseText = paper
	t.Scrollbar = hairlineStrong
	t.ScrollbarWidth = 6
	t.Radius = radiusControl
	t.Spacing = 4
	t.FontSize = sizeUI
	if windowsChrome {
		t.FontSize = 14
		if scale := designPreferences.TextScale; scale > 0 {
			t.FontSize *= scale
		}
	}
	return t
}

// listTheme keeps ui.List's outer row wrapper transparent so noteRow's own
// chosenPill and bulk-selection styling control the visual state without a
// duplicate outer selection box.
func listTheme() *ui.Theme {
	t := designTheme()
	t.SurfaceHover = ui.Transparent
	t.Accent = ui.Transparent
	t.AccentHover = ui.Transparent
	t.AccentPressed = ui.Transparent
	t.AccentText = inkNavy
	return t
}

// actionTheme carries sage through primary controls and their hover states.
func actionTheme() *ui.Theme {
	t := designTheme()
	t.Accent = routeBlue
	t.AccentHover = routeBlueDeep
	t.AccentPressed = routeBlueDown
	t.AccentText = paper
	if darkPalette {
		t.AccentText = paperSunken
	}
	return t
}

// primaryAction is the sage-accented primary button. MyGO colors primary buttons
// from the accent, so the action theme goes on for the construction only.
func primaryAction(c *ui.Context, label string) ui.Element {
	return underTheme(c, actionTheme, func() ui.Element { return ui.PrimaryButton(c, label) }).
		Transition(motionPress)
}

// actionButton is a secondary button with the same hover and press feedback as
// the primary action. MyGO's plain button changes face between frames; the
// color transition lets the fill settle instead of blinking.
func actionButton(c *ui.Context, label string) ui.Element {
	return ui.Button(c, label).Transition(motionPress)
}

// modal is the shared dialog frame. It gives every dialog the same entrance
// (the backdrop deepens while the sheet fades and rises once). Its keyed
// overlay owns the keyframes for this opening.
func (a *nativeApp) modal(c *ui.Context, key string, open *bool, fn func()) {
	if !*open {
		return
	}
	ui.DialogBase(c.Key("modal:"+key), open, func(back, panel ui.Element) {
		width, height := c.Size()
		v := back.Keyframes("scrim", motionBackdropFrames)
		back.Background(inkNavy.Alpha(0.30 * v))
		panel.Padding(20).Gap(12).Radius(radiusPanel).Background(paperRaised).
			Border(1, hairline).MaxWidth(width-40).MaxHeight(height-40).
			Shadow(0, 10, 30, 0, shadowPopover)
		panelIn(panel)
		fn()
	})
}

// underTheme builds make with t as the theme, then puts the design theme back.
func underTheme(c *ui.Context, t func() *ui.Theme, make func() ui.Element) ui.Element {
	c.SetTheme(t())
	el := make()
	c.SetTheme(designTheme())
	return el
}

// dangerTheme is designTheme with signal red on the accent, for the destructive
// button of a confirmation that deletes something: destroying work is red,
// never the sage selection or primary action.
func dangerTheme() *ui.Theme {
	t := designTheme()
	t.Accent = ui.Hex("#C8322B")
	t.AccentHover = ui.Hex("#AD2A24")
	t.AccentPressed = ui.Hex("#93231E")
	t.AccentText = ui.Hex("#F9FAF5")
	return t
}

// confirmDialog asks for one explicit choice in a modal. It initially
// focuses Cancel so Enter cannot destroy work unintentionally.
// The action's label names what it destroys, and it is one Tab away.
// It returns 1 for the action, 0 for
// Cancel, or -1 otherwise.
func (a *nativeApp) confirmDialog(c *ui.Context, key string, theme func() *ui.Theme, open *bool, title, message, action string) int {
	chosen := -1
	a.modal(c, key, open, func() {
		ui.Text(c, title).FontSize(sizeBody).Bold()
		ui.Text(c, message).MaxWidth(320).TextColor(inkSoft)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").AutoFocus().Clicked() {
				chosen = 0
				*open = false
			}
			act := underTheme(c, theme, func() ui.Element { return ui.PrimaryButton(c, action) }).
				Transition(motionPress)
			if act.Clicked() {
				chosen = 1
				*open = false
			}
		})
		if c.Shortcut(0, ui.KeyEscape) {
			chosen = 0
			*open = false
		}
	})
	return chosen
}

// washOptions owns both the ordered picker entries and their gradient colors.
var washOptions = []struct {
	id        string
	label     string
	light     []string
	lightGlow ui.Color
	dark      []string
	darkGlow  ui.Color
}{
	{
		id: "sage", label: "Sage",
		light:     []string{"#d7e6d8", "#e3ede0", "#efefe2", "#f5efd6"},
		lightGlow: ui.RGBA(206, 228, 204, 0.80),
		dark:      []string{"#141d16", "#19221a", "#1f221a"},
		darkGlow:  ui.RGBA(86, 122, 82, 0.28),
	},
	{
		id: "linen", label: "Linen",
		light:     []string{"#e5e2d7", "#edeae0", "#f4f1e6", "#f8f4e3"},
		lightGlow: ui.RGBA(238, 232, 214, 0.80),
		dark:      []string{"#191b17", "#1d1f1a", "#22211b"},
		darkGlow:  ui.RGBA(115, 112, 92, 0.24),
	},
	{
		id: "mist", label: "Mist",
		light:     []string{"#d4e5e3", "#e2eeeb", "#efefe5", "#f5efe0"},
		lightGlow: ui.RGBA(204, 232, 228, 0.78),
		dark:      []string{"#131c1c", "#172120", "#1c211c"},
		darkGlow:  ui.RGBA(74, 124, 118, 0.26),
	},
	{
		id: "kero", label: "Kero",
		light:     []string{"#ded8f3", "#ebe5f0", "#f6ede3", "#f6efcf"},
		lightGlow: ui.RGBA(247, 220, 241, 0.85),
		dark:      []string{"#171622", "#1a1720", "#1c1916"},
		darkGlow:  ui.RGBA(110, 75, 115, 0.28),
	},
}

// validWash returns the named preset, or Sage when the name is empty or
// unknown, so a stale or hand-edited setting cannot leave the window unwashed.
func validWash(id string) string {
	for _, opt := range washOptions {
		if opt.id == id {
			return id
		}
	}
	return "sage"
}

// washes returns the two Oklab linear gradients of a Kero-style backdrop: the
// vertical multi-stop wash and the diagonal top-right corner glow.
func washes(id string, dark bool) (base, glow ui.LinearGradient) {
	spec := washOptions[0]
	for _, opt := range washOptions {
		if opt.id == id {
			spec = opt
			break
		}
	}
	hexes, g := spec.light, spec.lightGlow
	if dark {
		hexes, g = spec.dark, spec.darkGlow
	}
	stops := make([]ui.GradientStop, len(hexes))
	for i, h := range hexes {
		at := float32(0)
		if len(hexes) > 1 {
			at = float32(i) / float32(len(hexes)-1)
		}
		stops[i] = ui.GradientStop{Color: ui.Hex(h), At: at}
	}
	base = ui.LinearGradient{Angle: 180, Oklab: true, Stops: stops}
	glow = ui.LinearGradient{
		Angle: 225,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: g, At: 0},
			{Color: g.Alpha(0), At: 0.55},
		},
	}
	return base, glow
}

// backdrop paints the two-layer Oklab gradient wash on the window root and the
// workspace container, letting macOS window vibrancy breathe through when active.
func backdrop(c *ui.Context, root ui.Element) {
	id := activeWash
	if id == "" {
		id = "sage"
	}
	base, glow := washes(id, darkPalette)
	if c.Vibrancy() && !designPreferences.ReduceTransparency {
		for i := range base.Stops {
			base.Stops[i].Color = base.Stops[i].Color.Alpha(0.95)
		}
	}
	c.Root().LinearGradient(base)
	root.LinearGradient(glow)
}

// iconButton renders a quiet borderless 28×28 native icon button that reveals
// a refractive Liquid Glass lens on hover/press while keeping an accessible
// Label for tests and screen readers. Its lens and ink crossfade instead of
// switching in one frame.
func iconButton(c *ui.Context, key string, icon *ui.SVG, label, tip string) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		Size(28, 28).
		Radius(radiusControl).
		AlignItems(ui.Center).
		Justify(ui.Center).
		Label(label).
		Tooltip(tip)
	hot := btn.Hovered() || btn.Pressed()
	tint := routeBlueSoft.Alpha(0.18)
	if btn.Pressed() {
		tint = routeBlue.Alpha(0.26)
	}
	tint = btn.AnimateColor("tint", tint, motionHover)
	lens := btn.Animate("lens", boolF(hot), motionHover.Duration)
	fg := inkSoft
	if hot {
		fg = inkNavy
	}
	fg = btn.AnimateColor("ink", fg, motionHover)
	btn.Children(func() {
		if lens > 0 {
			material := glass.Glass{Tint: tint, Interactive: !c.Preferences().ReduceMotion}
			// The button owns the interaction. Give its decorative layer only
			// the painter, so MyGO doesn't bind the glass to that layer again.
			paint := struct{ ui.Material }{material.BuildMaterial(btn)}
			ui.Box(c.Key("lens")).Absolute().Top(0).Bottom(0).Left(0).Right(0).Radius(radiusControl).
				Material(paint).Opacity(lens).IgnoreInput(true).AccessHidden(true)
		}
		ui.Icon(c.Key("icon"), icon).Size(15, 15).TextColor(fg)
	})
	return btn
}

// toolbarIconButton renders a compact toolbar button with an embedded 14×14 SVG
// icon, visible text label, and interactive Liquid Glass optics (specular rim,
// edge refraction, and press expansion). Fill and ink follow the same 110ms
// response so a hover never looks half-applied.
func toolbarIconButton(c *ui.Context, key string, icon *ui.SVG, text, label, tip string) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).
		MinHeight(28).
		Padding(4, 9).
		Gap(5).
		Radius(radiusControl).
		AlignItems(ui.Center).
		Label(label).
		Tooltip(tip)
	base := routeBlueSoft.Alpha(0.16)
	if btn.Pressed() {
		base = routeBlue.Alpha(0.28)
	} else if btn.Hovered() {
		base = routeBlueSoft.Alpha(0.26)
	}
	tint := btn.AnimateColor("bg", base, motionHover)
	btn.Material(glass.Glass{
		Style:       glass.Regular,
		Tint:        tint,
		Interactive: !c.Preferences().ReduceMotion,
	})
	fg := inkSoft
	if btn.Hovered() || btn.Pressed() {
		fg = inkNavy
	}
	fg = btn.AnimateColor("ink", fg, motionHover)
	btn.Children(func() {
		ui.Icon(c, icon).Size(13, 13).Shrink(0).TextColor(fg)
		ui.Text(c, text).TextColor(inkNavy).SingleLine().MinWidth(0).Shrink(1)
	})
	return btn
}

// elevateCard styles the floating primary workspace card with a subtle border
// (or top-lit linear gradient in dark mode) and soft ambient shadow, matching
// Kero's raised card treatment over the Oklab gradient backdrop.
func elevateCard(p ui.Element) ui.Element {
	fill := paperCard.Alpha(0.96)
	if darkPalette {
		fill = paperCard.Alpha(0.94)
	}
	if windowsChrome || designPreferences.ReduceTransparency {
		fill = paperCard
	}
	p = p.Background(fill).Radius(radiusCard).Clip()
	if darkPalette {
		return p.Border(1, hairline).
			BorderLinearGradient(ui.LinearGradient{
				From:  ui.Hex("#FFFFFF").Alpha(0.09),
				To:    hairline.Alpha(0.85),
				Angle: 180,
			}).
			Shadow(0, 4, 16, 0, ui.RGBA(0, 0, 0, 0.34))
	}
	return p.Border(1, ui.RGBA(15, 29, 20, 0.08)).
		Shadow(0, 1, 2, 0, ui.RGBA(15, 29, 20, 0.05)).
		Shadow(0, 4, 14, 0, ui.RGBA(15, 29, 20, 0.06))
}

// elevateSurface styles transient popovers, menus, and floating palettes with
// Liquid Glass refraction, backdrop blur, dual-layer shadows in light mode,
// and a top-lit border highlight in dark mode.
func elevateSurface(p ui.Element) ui.Element {
	tint := paperRaised.Alpha(0.28)
	if darkPalette {
		tint = paperRaised.Alpha(0.22)
	}
	p = p.Background(tint).Radius(radiusPanel).Material(glass.Glass{
		Style: glass.Regular,
		Tint:  tint,
	})
	if darkPalette {
		return p.Border(1, hairline).
			BorderLinearGradient(ui.LinearGradient{
				From:  ui.Hex("#FFFFFF").Alpha(0.14),
				To:    hairline.Alpha(0.9),
				Angle: 180,
			}).
			Shadow(0, 8, 24, 0, shadowPopover)
	}
	return p.Shadow(0, 2, 5, 0, ui.RGBA(15, 29, 20, 0.06)).
		Shadow(0, 8, 22, 0, shadowPopover)
}

type pillLook struct {
	tint, border ui.Color
	frost        float32
}

// The selected row changes while stepping through notes. Repaint its glass
// for the short fade without rebuilding the list and Markdown preview.
type pillFrost struct {
	from, shown, to, target pillLook
	started                 time.Time
}

func (g *pillFrost) PaintMaterial(p *ui.Painter, r ui.Rect, radii [4]float32) {
	now := p.Now()
	if g.to != g.target {
		g.from, g.to, g.started = g.shown, g.target, now
	}
	g.shown = g.to
	if elapsed := now.Sub(g.started); elapsed < motionHover.Duration {
		t := motionHover.Ease(float32(elapsed) / float32(motionHover.Duration))
		g.shown.tint = g.from.tint.MixOklab(g.to.tint, t)
		g.shown.border = g.from.border.MixOklab(g.to.border, t)
		g.shown.frost = g.from.frost + (g.to.frost-g.from.frost)*t
		p.After(min(time.Second/60, motionHover.Duration-elapsed))
	}
	if g.shown.frost > 0 && !p.Preferences().ReduceTransparency {
		glass.Blur{Radius: 2 * g.shown.frost}.PaintMaterial(p, r, radii)
	}
	if g.shown.tint.A > 0 {
		p.FillRadii(r, radii, g.shown.tint)
	}
	if g.shown.border.A > 0 {
		p.Stroke(r, g.shown.border, radii[0], 1)
	}
}

// navigationTint is the one backdrop the rail and the note list share, so the
// seam between them is a hairline in an intentional surface rather than a glass
// pane meeting bare wash. The editor card sits above it on paperCard.
func navigationTint() ui.Color {
	if darkPalette {
		return ui.RGBA(0, 0, 0, 0.20)
	}
	return paperSunken.Alpha(0.62)
}

// contextPill is note context (its notebook or tags) in the editor header: a
// quiet text control that never wears the glass capsule the header's actions
// use. Hover adds a tonal wash.
func contextPill(c *ui.Context, key string, icon *ui.SVG, text, label, tip string) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).MinHeight(26).Padding(4, 8).Gap(5).
		Radius(radiusControl).AlignItems(ui.Center).Label(label).Tooltip(tip)
	base := ui.Color{}
	if btn.Hovered() || btn.Pressed() {
		base = navigationTint().Alpha(0.55)
		if darkPalette {
			base = ui.RGBA(255, 255, 255, 0.07)
		}
	}
	btn.Background(btn.AnimateColor("bg", base, motionHover))
	ink := inkSoft
	if btn.Hovered() || btn.Pressed() {
		ink = inkNavy
	}
	ink = btn.AnimateColor("ink", ink, motionHover)
	btn.Children(func() {
		ui.Icon(c, icon).Size(12, 12).TextColor(ink).Shrink(0)
		ui.Text(c, text).FontSize(sizeSmall).TextColor(ink).SingleLine().MinWidth(0).Shrink(1)
	})
	return btn
}

// footerAction is a footer control that reads as a button at rest, not as
// another line of status text.
func footerAction(c *ui.Context, text, tip string) ui.Element {
	return actionButton(c, text).Label(text).Tooltip(tip).
		Padding(3, 8).Radius(radiusControl).
		Border(1, hairlineStrong)
}

// chosenPill styles a sidebar row as a high-contrast rounded glass pill
// on top of the gradient wash so the active notebook, tag, or note is
// unmistakable. The tint crosses between chosen, hovered and resting states;
// selection is not a hard cut from one frame to the next.
func chosenPill(row ui.Element, chosen, hovered bool) ui.Element {
	base := ui.Color{}
	border := ui.Color{}
	if chosen {
		base = violet.Alpha(0.24)
		border = violet.Alpha(0.38)
		if darkPalette {
			// The darker binding has more room than the light palette; use it
			// so the chosen row does not disappear into the wash.
			base = violet.Alpha(0.34)
			border = violet.Alpha(0.62)
		}
	} else if hovered {
		if darkPalette {
			base = ui.RGBA(255, 255, 255, 0.06)
		} else {
			base = ui.RGBA(15, 29, 20, 0.055)
		}
	}
	if chosen && designPreferences.ReduceTransparency {
		base = paperRaised.Mix(violet, float32(base.A)/255)
	}
	look := pillLook{tint: base, border: border, frost: boolF(chosen)}
	frost := ui.Local(row, "pill", func() pillFrost { return pillFrost{shown: look, to: look} })
	frost.target = look
	return row.Material(frost).Border(1, ui.Transparent)
}

// segmentedControl renders a sunken pill track whose selected segment uses a
// high-contrast accent fill and bold text so the active option stands out
// clearly. Hover, selection and ink crossfade over the shared 110ms response.
func segmentedControl(c *ui.Context, groupLabel string, selected *int, labels ...string) bool {
	parts := ui.SegmentedBase(c.Key("seg-track:"+groupLabel), selected, len(labels))
	track := parts.Track.FillWidth().Wrap().AlignItems(ui.Stretch).
		Padding(3).Gap(4).Radius(radiusControl+2).
		Background(paperSunken).Border(1, hairline).Label(groupLabel)
	track.Children(func() {
		for i, text := range labels {
			i, text := i, text
			active := selected != nil && i == *selected
			seg := parts.Segment(i).
				Label(text).
				Grow(1).
				Justify(ui.Center).
				AlignItems(ui.Center).
				Padding(5, 10).
				Radius(radiusControl)
			target := ui.Color{}
			ink := inkSoft
			switch {
			case seg.Pressed():
				target, ink = violet.Alpha(0.30), inkNavy
			case active:
				target, ink = violet.Alpha(0.16), inkNavy
			case seg.Hovered():
				target, ink = paperRaised.Alpha(0.65), inkNavy
			}
			seg.Background(target).Border(1, ui.Transparent).Transition(motionPress)
			if active {
				seg.Border(1, violet.Alpha(0.50)).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, 0.12))
			}
			seg.Children(func() {
				lbl := ui.Text(c, text)
				if active {
					lbl.FontWeight(600)
				}
				lbl.TextColor(lbl.AnimateColor("ink", ink, motionHover))
			})
		}
	})
	return track.Changed()
}

// label renders a quiet 12px sentence-case section heading (DESIGN.md).
func label(c *ui.Context, text string) ui.Element {
	return labelOn(c, text, inkSoft)
}

func labelOn(c *ui.Context, text string, color ui.Color) ui.Element {
	return ui.Text(c, text).
		FontSize(sizeLabel).
		TextColor(color)
}

// hairlineRule is the 1px separator resting surfaces use instead of a shadow
// (the Hairline Rule). MyGO's Divider is one pixel of the theme's border color.
func hairlineRule(c *ui.Context) ui.Element {
	return ui.Divider(c)
}

// --- Transient surfaces -----------------------------------------------------

// Keyframes start on mount and settle immediately when Reduce Motion is on.
func panelIn(p ui.Element) {
	v := p.Keyframes("entrance", motionEnterFrames)
	p.Opacity(v).Translate(0, (1-v)*8)
}

// panelStyle is the one floating surface of the depth system: paper-raised
// over the chrome, a 9px radius, a hairline/top-lit edge and the popover
// shadow (DESIGN.md's Shadow Vocabulary).
func panelStyle(p ui.Element, width float32) ui.Element {
	p = elevateSurface(p).Gap(2)
	if width > 0 {
		p = p.Width(width)
	}
	return p
}

// menuRow is a row of a menu: 13px, 6px radius, a sunken hover fill that fades
// in over 110ms. Hovering a menu is never route blue — that color is for the
// primary action and focus (the Service Color Rule) — and the chosen row keeps
// the violet selection tint.
func menuRow(c *ui.Context, key string, chosen bool) ui.Element {
	row := ui.ButtonBase(c.Key(key)).Justify(ui.Start).Padding(6, 10).Radius(radiusControl).Gap(6)
	base := ui.Color{}
	if chosen {
		base = violet.Alpha(0.12)
	} else if row.Pressed() {
		base = hairline
	} else if row.Hovered() {
		base = paperSunken
	}
	bg := row.AnimateColor("bg", base, motionHover)
	row.Background(bg)
	if chosen {
		row.TextColor(violet)
	}
	return row
}

// fmtCount renders a count the machine way: mono, tabular, and with a "+"
// when the list is still paged.
func fmtCount(n int, more bool) string {
	if more {
		return fmt.Sprintf("%d+", n)
	}
	return fmt.Sprintf("%d", n)
}
