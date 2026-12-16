package main

import (
	_ "embed"
	"fmt"
	"log/slog"
	"math"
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

	// glassPaneClarity is the large-pane frost: light panes keep the soft 0.35
	// frost, while dark panes use a clearer pane so the shader's dark lift
	// cannot turn near-black fills gray.
	glassPaneClarity = float32(0.35)

	windowBase  = ui.Hex("#DEE6D8") // the flat window base the cards sit on
	paper       = ui.Hex("#F9FAF5") // warm paper
	paperSunken = ui.Hex("#E9EEE3") // sage binding and code/table wells
	paperRaised = ui.Hex("#F9FAF5") // dialog and menu surfaces
	paperCard   = ui.Hex("#FCFCF8") // the raised editor card

	// Glass surfaces use one material (Regular) and one tint strength
	// (glassTintAmount). Each surface has its own tone and matching tint: the
	// tone is the visible background token the checks read, and the tint is
	// the glass tint that paints it over the window base. Separating the
	// tones keeps the rail, list and card hierarchy readable instead of
	// stacking more glass.
	glassRailTone   = ui.Hex("#D6E2CF")
	glassRailTint   = ui.Hex("#65934A")
	glassListTone   = ui.Hex("#E6EEE0")
	glassListTint   = ui.Hex("#B0C89E")
	glassCardTone   = ui.Hex("#F6F9F3")
	glassCardTint   = ui.Hex("#FCFCF8")
	glassRaisedTone = ui.Hex("#F6F9F3")
	glassRaisedTint = ui.Hex("#FCFCF8")
	glassWellTint   = ui.Hex("#B0C89E")
	glassFieldTint  = ui.Hex("#F9FAF5") // search field glass tint
	codeFunction    = ui.Hex("#7A43D6") // code function and metadata ink
	inkNavy         = ui.Hex("#344238") // deep green ink
	inkSoft         = ui.Hex("#566450") // secondary text: at least 4.5:1 on sage and paper

	hairline       = ui.Hex("#DCE3D6")
	hairlineStrong = ui.Hex("#A8B69F")

	// outlineControl is the edge a control draws: at least 3:1 against the
	// surface it sits on, in both palettes. Separators stay on the quiet
	// hairline; a field or a button edge is not decoration.
	outlineControl      = ui.Hex("#748569")
	outlineControlHover = ui.Hex("#64745D")

	// The one glass surface language: one style and one tint strength for
	// every surface. Glass panes cast no shadow and draw no custom border: the
	// plugin's lit rim is their edge. Large panes use Clarity so their frost
	// lets more of the window base read through instead of turning solid.
	glassTintAmount   = float32(0.24)
	glassEdge         = ui.RGBA(15, 29, 20, 0.13)             // legacy edge token, not painted on glass
	fieldFill         = glassFieldTint.Alpha(glassTintAmount) // search field fill, light
	fieldEdge         = glassEdge
	tintHover         = ui.RGBA(15, 29, 20, 0.04)    // kero hover fill, light
	tintPressed       = ui.RGBA(15, 29, 20, 0.10)    // pressed fill, light
	tintChosen        = ui.RGBA(255, 255, 255, 0.48) // quiet selected row fill, light
	tintChosenHover   = ui.RGBA(255, 255, 255, 0.56)
	tintChosenPressed = ui.RGBA(255, 255, 255, 0.42)

	// ArcMD selected rows are plain white fills with no border: 74% in light
	// and 13% in dark. The hover fill is the quieter kero tint above.
	rowSelected        = ui.RGBA(255, 255, 255, 0.74)
	rowSelectedHover   = ui.RGBA(255, 255, 255, 0.82)
	rowSelectedPressed = ui.RGBA(255, 255, 255, 0.64)

	// kero chosen elevation: a faint even ring plus a tiny drop below in light;
	// tight dark shadows under a lit gradient edge in dark.
	chosenRingShadow = ui.RGBA(15, 29, 20, 0.06)
	chosenDropShadow = ui.RGBA(15, 29, 20, 0.05)
	chosenDarkShadow = ui.RGBA(3, 8, 4, 0.20)
	chosenDarkDeep   = ui.RGBA(3, 8, 4, 0.24)

	// kero control face: soft white fill with a tiny drop and faint ring in
	// light; a lighter fill inside a lit edge with tight shadows in dark.
	faceDropShadow  = ui.RGBA(15, 29, 20, 0.13)
	faceRingShadow  = ui.RGBA(15, 29, 20, 0.05)
	facePlaceholder = inkNavy.Mix(inkSoft, 0.35)

	// ArcMD glass: one lit rim, one diagonal sheen and one soft shadow.
	glassRimHi  = ui.RGBA(255, 255, 255, 0.96)
	glassRimDim = ui.RGBA(52, 66, 56, 0.10)
	glassRimLo  = ui.RGBA(255, 255, 255, 0.76)
	sheenTop    = ui.RGBA(255, 255, 255, 0.22)
	sheenBot    = ui.RGBA(255, 255, 255, 0.06)
	glassShadow = ui.RGBA(15, 29, 20, 0.16)

	navyDeep = paperRaised
	navyLine = hairline
	navyText = inkSoft

	routeBlue     = ui.Hex("#566C4A") // primary actions and focus
	routeBlueSoft = routeBlue
	routeBlueDeep = ui.Hex("#485C3D")
	routeBlueDown = ui.Hex("#3C4E32")

	moss       = ui.Hex("#276B43") // synced
	mossBright = moss

	signalRed        = ui.Hex("#B02822") // conflict and disruption
	signalRedSoft    = signalRed
	signalRedHover   = ui.Hex("#9B231E")
	signalRedPressed = ui.Hex("#841D18")
	signalRedText    = paperRaised
	// Error ink and its quiet banner surface: readable on the window base
	// and inside the raised glass without turning the banner into a red block.
	errorInk     = ui.Hex("#8A231E")
	errorSurface = ui.Hex("#F6E8E4")

	amberInk    = ui.Hex("#8A5A12") // degraded, locked, waiting
	amberBright = amberInk

	violet = routeBlue // selection: rows, caret, text selection

	// One selection scale: strong for the focused pane, quiet for the rest.
	selectionFill        = violet.Alpha(0.24)
	selectionFillHover   = violet.Alpha(0.34)
	selectionFillPressed = violet.Alpha(0.38)
	selectionEdge        = violet.Alpha(0.38)
	selectionEdgeHover   = violet.Alpha(0.52)
	selectionEdgePressed = violet.Alpha(0.56)

	// Legacy elevation tokens stay in the theme for non-glass surfaces and
	// checks, but no glass pane uses them. MyGO glass casts no shadow.
	shadowRaised   = ui.RGBA(15, 29, 20, 0.10)
	shadowFloating = ui.RGBA(15, 29, 20, 0.18)
	elevatedEdge   = glassEdge
	scrim          = ui.RGBA(15, 29, 20, 0.30)
)

// applyPalette switches the Field Notes tokens between light and dark mode.
func applyPalette(dark bool) {
	darkPalette = dark
	if dark {
		paper = ui.Hex("#1A1B1E")
		paperSunken = ui.Hex("#111214")
		windowBase = ui.Hex("#07070A")
		paperRaised = ui.Hex("#1C1D20")
		paperCard = ui.Hex("#202225")
		glassRailTone = ui.Hex("#0F1013")
		glassRailTint = ui.Hex("#010102")
		glassListTone = ui.Hex("#141518")
		glassListTint = ui.Hex("#060709")
		glassCardTone = ui.Hex("#1E2024")
		glassCardTint = ui.Hex("#2E3138")
		glassRaisedTone = ui.Hex("#08080A")
		glassRaisedTint = ui.Hex("#060708")
		glassWellTint = ui.Hex("#060708")
		glassFieldTint = ui.Hex("#52555D")
		codeFunction = ui.Hex("#D2A8FF")
		inkNavy = ui.Hex("#EEF0F4")
		inkSoft = ui.Hex("#B0B4BC")
		hairline = ui.Hex("#2C2E33")
		hairlineStrong = ui.Hex("#5C6068")
		outlineControl = ui.Hex("#6E737C")
		outlineControlHover = ui.Hex("#8C919A")
		glassTintAmount = float32(0.24)
		glassPaneClarity = float32(0.85)
		glassEdge = ui.RGBA(232, 236, 240, 0.14)
		fieldFill = glassFieldTint.Alpha(glassTintAmount)
		fieldEdge = glassEdge
		tintHover = ui.RGBA(232, 236, 240, 0.06)
		tintPressed = ui.RGBA(4, 5, 8, 0.20)
		tintChosen = ui.RGBA(255, 255, 255, 0.07)
		tintChosenHover = ui.RGBA(255, 255, 255, 0.11)
		tintChosenPressed = ui.RGBA(255, 255, 255, 0.05)
		rowSelected = ui.RGBA(255, 255, 255, 0.10)
		rowSelectedHover = ui.RGBA(255, 255, 255, 0.15)
		rowSelectedPressed = ui.RGBA(255, 255, 255, 0.07)
		chosenRingShadow = ui.RGBA(4, 5, 8, 0.22)
		chosenDropShadow = ui.RGBA(4, 5, 8, 0.22)
		chosenDarkShadow = ui.RGBA(4, 5, 8, 0.22)
		chosenDarkDeep = ui.RGBA(4, 5, 8, 0.28)
		faceDropShadow = ui.RGBA(4, 5, 8, 0.16)
		faceRingShadow = ui.RGBA(4, 5, 8, 0.08)
		facePlaceholder = inkNavy.Mix(inkSoft, 0.35)
		glassRimHi = ui.RGBA(255, 255, 255, 0.96)
		glassRimDim = ui.RGBA(238, 240, 244, 0.10)
		glassRimLo = ui.RGBA(255, 255, 255, 0.76)
		sheenTop = ui.RGBA(255, 255, 255, 0.10)
		sheenBot = ui.RGBA(255, 255, 255, 0.03)
		glassShadow = ui.RGBA(4, 5, 8, 0.48)
		navyDeep = paperRaised
		navyLine = hairline
		navyText = inkSoft
		routeBlue = ui.Hex("#C1D2AD")
		routeBlueSoft = routeBlue
		routeBlueDeep = ui.Hex("#D1E0C0")
		routeBlueDown = ui.Hex("#A8BC93")
		moss = ui.Hex("#6BC48A")
		mossBright = moss
		signalRed = ui.Hex("#FF918B")
		signalRedSoft = signalRed
		signalRedHover = ui.Hex("#FFA6A0")
		signalRedPressed = ui.Hex("#F57D76")
		signalRedText = paperSunken
		errorInk = ui.Hex("#FFB3AD")
		errorSurface = ui.Hex("#3B2927")
		amberInk = ui.Hex("#E5A94C")
		amberBright = amberInk
		violet = routeBlue
		selectionFill = violet.Alpha(0.24)
		selectionFillHover = violet.Alpha(0.34)
		selectionFillPressed = violet.Alpha(0.30)
		selectionEdge = violet.Alpha(0.62)
		selectionEdgeHover = violet.Alpha(0.78)
		selectionEdgePressed = violet.Alpha(0.70)
		shadowRaised = ui.RGBA(4, 5, 8, 0.32)
		shadowFloating = ui.RGBA(4, 5, 8, 0.42)
		elevatedEdge = glassEdge
		scrim = ui.RGBA(4, 5, 8, 0.58)
		return
	}
	paper = ui.Hex("#F9FAF5")
	paperSunken = ui.Hex("#E9EEE3")
	windowBase = ui.Hex("#E7ECE4")
	paperRaised = ui.Hex("#F9FAF5")
	paperCard = ui.Hex("#FCFCF8")
	glassRailTone = ui.Hex("#DBE5D4")
	glassRailTint = ui.Hex("#65934A")
	glassListTone = ui.Hex("#E9F0E4")
	glassListTint = ui.Hex("#B0C89E")
	glassCardTone = ui.Hex("#FDFEFC")
	glassCardTint = ui.Hex("#FDFEFF")
	glassRaisedTone = ui.Hex("#FAFCF8")
	glassRaisedTint = ui.Hex("#FDFDFB")
	glassWellTint = ui.Hex("#B0C89E")
	glassFieldTint = ui.Hex("#F9FAF5")
	codeFunction = ui.Hex("#7A43D6")
	inkNavy = ui.Hex("#344238")
	inkSoft = ui.Hex("#566450")
	hairline = ui.Hex("#DCE3D6")
	hairlineStrong = ui.Hex("#A8B69F")
	outlineControl = ui.Hex("#748569")
	outlineControlHover = ui.Hex("#64745D")
	glassTintAmount = float32(0.24)
	glassPaneClarity = float32(0.35)
	glassEdge = ui.RGBA(15, 29, 20, 0.13)
	fieldFill = glassFieldTint.Alpha(glassTintAmount)
	fieldEdge = glassEdge
	tintHover = ui.RGBA(15, 29, 20, 0.04)
	tintPressed = ui.RGBA(15, 29, 20, 0.10)
	tintChosen = ui.RGBA(255, 255, 255, 0.58)
	tintChosenHover = ui.RGBA(255, 255, 255, 0.66)
	tintChosenPressed = ui.RGBA(255, 255, 255, 0.50)
	rowSelected = ui.RGBA(255, 255, 255, 0.82)
	rowSelectedHover = ui.RGBA(255, 255, 255, 0.90)
	rowSelectedPressed = ui.RGBA(255, 255, 255, 0.74)
	chosenRingShadow = ui.RGBA(15, 29, 20, 0.06)
	chosenDropShadow = ui.RGBA(15, 29, 20, 0.05)
	chosenDarkShadow = ui.RGBA(3, 8, 4, 0.20)
	chosenDarkDeep = ui.RGBA(3, 8, 4, 0.24)
	faceDropShadow = ui.RGBA(15, 29, 20, 0.13)
	faceRingShadow = ui.RGBA(15, 29, 20, 0.05)
	facePlaceholder = inkNavy.Mix(inkSoft, 0.35)
	glassRimHi = ui.RGBA(255, 255, 255, 0.96)
	glassRimDim = ui.RGBA(52, 66, 56, 0.10)
	glassRimLo = ui.RGBA(255, 255, 255, 0.76)
	sheenTop = ui.RGBA(255, 255, 255, 0.22)
	sheenBot = ui.RGBA(255, 255, 255, 0.06)
	glassShadow = ui.RGBA(15, 29, 20, 0.16)
	navyDeep = paperRaised
	navyLine = hairline
	navyText = inkSoft
	routeBlue = ui.Hex("#566C4A")
	routeBlueSoft = routeBlue
	routeBlueDeep = ui.Hex("#485C3D")
	routeBlueDown = ui.Hex("#3C4E32")
	moss = ui.Hex("#276B43")
	mossBright = moss
	signalRed = ui.Hex("#B02822")
	signalRedSoft = signalRed
	signalRedHover = ui.Hex("#9B231E")
	signalRedPressed = ui.Hex("#841D18")
	signalRedText = paperRaised
	errorInk = ui.Hex("#8A231E")
	errorSurface = ui.Hex("#F6E8E4")
	amberInk = ui.Hex("#8A5A12")
	amberBright = amberInk
	violet = routeBlue
	selectionFill = violet.Alpha(0.24)
	selectionFillHover = violet.Alpha(0.34)
	selectionFillPressed = violet.Alpha(0.38)
	selectionEdge = violet.Alpha(0.38)
	selectionEdgeHover = violet.Alpha(0.52)
	selectionEdgePressed = violet.Alpha(0.56)
	shadowRaised = ui.RGBA(15, 29, 20, 0.10)
	shadowFloating = ui.RGBA(15, 29, 20, 0.18)
	elevatedEdge = glassEdge
	scrim = ui.RGBA(15, 29, 20, 0.30)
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
	sizeDisplay    = float32(36)
	sizeTitle      = float32(28)
	sizeBrand      = float32(20)
	sizeBody       = float32(17)
	sizeMarkdownH4 = float32(15)
	sizeUI         = float32(13)
	sizeSmall      = float32(12)
	sizeLabel      = float32(12)
	sizeMono       = float32(12)
	sizeMonoSm     = float32(12)
)

var designPreferences ui.Preferences

// applyDesignPreferences follows applyPalette on each frame, so preferences
// can change live without compounding the palette or typography adjustments.
func applyDesignPreferences(c *ui.Context) {
	designPreferences = c.Preferences()
	sizeDisplay, sizeTitle, sizeBrand = scaledText(c, 36), scaledText(c, 28), scaledText(c, 20)
	sizeBody, sizeMarkdownH4 = scaledText(c, 17), scaledText(c, 15)
	sizeUI, sizeSmall = scaledText(c, 13), scaledText(c, 12)
	sizeLabel, sizeMono, sizeMonoSm = sizeSmall, sizeSmall, sizeSmall
	if designPreferences.HighContrast {
		inkSoft = inkSoft.Mix(inkNavy, 0.4)
		hairline = hairline.Mix(inkNavy, 0.45)
		hairlineStrong = hairlineStrong.Mix(inkNavy, 0.45)
		outlineControl = outlineControl.Mix(inkNavy, 0.45)
		outlineControlHover = outlineControlHover.Mix(inkNavy, 0.45)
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

// gridLineHeight returns a line height on the 4px grid and at least 1.4x
// fontSize, so text rows keep their rhythm at every text scale.
func gridLineHeight(fontSize float32) float32 {
	return float32(math.Ceil(float64(fontSize*1.4)/4) * 4)
}

// The spacing rhythm: every fixed distance is a multiple of 4. Padding, gaps
// and margins come from these five steps; type sizes, line heights and control
// heights do not.
const (
	space1 = float32(4)  // a tight pair: icon to its label, or a chip inset
	space2 = float32(8)  // the normal gap inside a group
	space3 = float32(12) // the gap between groups
	space4 = float32(16) // a section gap
	space5 = float32(24) // a section gap, and the window margin
)

// The shared inner padding of a card/document surface. Top, right, bottom
// and left use this same value, so the title and body sit the same distance
// from the card's top and sides. A narrow editor takes the compact step; a
// wide one takes the full document margin.
const (
	surfaceInsetCompact = space5
	surfaceInsetWide    = float32(48)
)

// Two panes by default; notebook management opens on demand.
const (
	railWidth     = float32(260)
	railMinWidth  = float32(200)
	railMaxWidth  = float32(380)
	listWidth     = float32(300)
	listMinWidth  = float32(240)
	listMaxWidth  = float32(460)
	topBarHeight  = float32(56)
	narrowWidth   = float32(1024)
	rowHeight     = float32(36)
	rowRadius     = float32(8)
	cardGap       = float32(8)
	radiusControl = float32(6)
	radiusSmall   = float32(4)
	radiusPanel   = float32(9)
	radiusCard    = float32(12)
)

// Shared insets and recipes. These are written down once so the note list,
// the editor meta bar and every menu cannot drift apart from each other.
const (
	// noteListInset is the one left/right inset from the note-list card's
	// content edge for the header controls, the search field, the list rows
	// (and their pills) and the footer.
	noteListInset = space3

	// railChoiceInset is the horizontal breathing room inside a rail row's
	// chosen or hovered pill. The note list's pills use space3 too, so a
	// selected row reads the same in both panes.
	railChoiceInset = space3

	// metaPillHeight, pad, radius and gap are the editor meta bar's one pill
	// recipe: a capsule like the library's interactive glass buttons, with
	// the search field's horizontal padding.
	metaPillHeight = float32(28)
	metaPillRadius = metaPillHeight / 2
	metaPillPadY   = space1
	metaPillPadX   = space3
	metaPillGap    = space1
	metaPillIcon   = float32(13)

	// Menu recipe: every popup, list menu, palette and drawn context menu
	// shares the panel inset, row geometry, heading and separator rhythm.
	menuPanelInset = space2
	menuPanelGap   = space1
	menuRowHeight  = float32(36)
	menuRowPadY    = space2
	menuRowPadX    = space2
	menuRowGap     = space2
	menuHeadPadY   = space2
	menuHeadPadX   = space2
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
	t.Background = windowBase
	t.Surface = paperRaised
	t.SurfaceHover = tintHover
	t.SurfacePressed = tintPressed
	t.Border = outlineControl
	t.BorderHover = outlineControlHover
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
	t.Danger = errorInk
	t.Warning = amberInk
	t.Success = moss
	t.Selection = violet.Alpha(0.25)
	t.Focus = routeBlue
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Inverse = inkNavy
	t.InverseText = paper
	t.MenuMaterial = glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)}
	t.TooltipMaterial = glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)}
	t.MenuShadow = glassShadow
	t.TooltipShadow = glassShadow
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

// listTheme keeps ui.List's and ui.Outline's outer row wrapper transparent so
// the row's own chosenPill and bulk-selection styling control the visual
// state without a duplicate outer selection box or hover band.
func listTheme() *ui.Theme {
	t := designTheme()
	t.SurfaceHover = ui.Transparent
	t.SurfacePressed = ui.Transparent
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

// faceSurface, faceHover and facePressed are the kero control face colours:
// white in light, a lighter white tint in dark, and darker tonal steps for
// hover and press. Every control stands on one of these fills, not a line.
func faceSurface() ui.Color {
	if darkPalette {
		return rowSelected
	}
	return paperCard
}

func faceHover() ui.Color {
	if darkPalette {
		return rowSelectedHover
	}
	return paperRaised
}

func facePressed() ui.Color {
	if darkPalette {
		return tintChosenPressed
	}
	return paperSunken
}

// controlTheme is designTheme for a face control: soft fill, transparent
// border, so the control shows its edge by fill and shadow alone.
func controlTheme() *ui.Theme {
	t := designTheme()
	t.Surface = faceSurface()
	t.SurfaceHover = faceHover()
	t.SurfacePressed = facePressed()
	t.Border = ui.Transparent
	t.BorderHover = ui.Transparent
	return t
}

// faceShadow adds the kero face elevation: the tiny drop and faint ring in
// light, or the lit gradient edge and tight dark shadows in dark.
func faceShadow(el ui.Element) ui.Element {
	el = el.Border(1, ui.Transparent)
	if darkPalette {
		return el.BorderLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{inkNavy.Alpha(0.18), 0}, {inkNavy.Alpha(0.06), 1},
		}}).
			Shadow(0, 1, 1, 0, chosenDarkShadow).
			Shadow(0, 2, 2, -1, chosenDarkShadow).
			Shadow(0, 4, 6, -3, chosenDarkDeep)
	}
	return el.Shadow(0, 0.5, 1.5, 0, faceDropShadow).
		Shadow(0, 0, 0, 0.5, faceRingShadow)
}

// faceInput builds a MyGO text field on the control face, so its fill and
// edge match every other control instead of painting an outlined box.
func faceInput(c *ui.Context, key string, value *string) ui.Element {
	el := underTheme(c, controlTheme, func() ui.Element {
		return ui.TextInput(c.Key(key), value).PlaceholderColor(facePlaceholder)
	})
	return faceShadow(el)
}

// faceFormInput is faceInput with the compact settings form's fixed height,
// so the field keeps the macOS-measured height when the font metrics differ.
func faceFormInput(c *ui.Context, key string, value *string) ui.Element {
	return faceInput(c, key, value).Height(settingsFormInputHeight)
}

// primaryAction is the sage-accented primary button. MyGO colors primary buttons
// from the accent, so the action theme goes on for the construction only.
func primaryAction(c *ui.Context, label string) ui.Element {
	return faceShadow(underTheme(c, actionTheme, func() ui.Element { return ui.PrimaryButton(c, label) })).
		Transition(motionPress)
}

// actionButton is a secondary button with the same hover and press feedback as
// the primary action. It stands on the kero control face with no drawn border.
func actionButton(c *ui.Context, label string) ui.Element {
	return faceShadow(underTheme(c, controlTheme, func() ui.Element { return ui.Button(c, label) })).
		Transition(motionPress)
}

// dialogPrimary is the primary action of a dialog. MyGO gives the primary
// button the same spacing and 1px border as a bordered action button, in the
// active and inactive window, so both keep one height and padding.
func dialogPrimary(c *ui.Context, label string, theme func() *ui.Theme) ui.Element {
	return faceShadow(underTheme(c, theme, func() ui.Element { return ui.PrimaryButton(c, label) })).Transition(motionPress)
}

// modal is the shared dialog frame. It gives every dialog the same entrance
// (the backdrop deepens while the sheet fades and rises once). Its keyed
// overlay owns the keyframes for this opening.
func (a *nativeApp) modal(c *ui.Context, key string, open *bool, fn func()) {
	a.modalFrame(c, key, open, space5, space3, fn)
}

// modalFrame is the shared dialog frame with a caller's padding and gap. Most
// dialogs take the roomy default; a dense form such as Settings uses space4
// and space2 so its fields fit the window without losing the footer.
func (a *nativeApp) modalFrame(c *ui.Context, key string, open *bool, pad, gap float32, fn func()) {
	a.modalFrameAt(c, key, open, pad, gap, false, fn)
}

// modalFrameTop is modalFrame with the panel's top edge held at the position
// of the tallest page, so a dialog whose height follows its content does not
// jump vertically and shift its rail when the page changes. The footer still
// sits on the panel's bottom edge.
func (a *nativeApp) modalFrameTop(c *ui.Context, key string, open *bool, pad, gap float32, fn func()) {
	a.modalFrameAt(c, key, open, pad, gap, true, fn)
}

func (a *nativeApp) modalFrameAt(c *ui.Context, key string, open *bool, pad, gap float32, topAnchored bool, fn func()) {
	if !*open {
		return
	}
	// A surface over the workspace closes every popover: two panels, one of
	// them not dimmed and not usable, is the state this prevents.
	a.closeMenus()
	ui.DialogBase(c.Key("modal:"+key), open, func(back, panel ui.Element) {
		width, height := c.Size()
		v := back.Keyframes("scrim", motionBackdropFrames)
		back.Background(scrim.Alpha(float32(scrim.A) / 255 * v))
		panel.Padding(pad).Gap(gap).MaxWidth(width - 2*floatingMargin).MaxHeight(height - 2*floatingMargin)
		if topAnchored {
			back.Justify(ui.Start)
			maxBody := min(settingsSyncBodyHeight, max(float32(180), height-2*floatingMargin-176))
			panel.MarginTop(max(float32(0), (height-(maxBody+156))/2))
		}
		floatingSurface(panel)
		panelIn(panel)
		fn()
	})
}

// toastViewport builds the app's toasts as floating glass panels, lifted
// clear of the note-list footer so a transient message never covers its
// controls. MyGO's default bottom placement sits over the sync actions.
func (a *nativeApp) toastViewport(c *ui.Context) {
	t := c.Theme()
	_, text := paperRaised, inkNavy
	width, _ := c.Size()
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		if len(toasts) == 0 {
			return
		}
		viewport.AlignItems(ui.Center).Gap(space2)
		for i, ts := range toasts {
			p := ui.ToastBase(c, ts)
			box := p.Root.Row().AlignItems(ui.Center).Gap(space3).Padding(space2).
				Radius(radiusControl).MaxWidth(width - 2*floatingMargin).Background(glassRaisedTone).TextColor(text).
				Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)})
			box = arcGlassFinish(box, radiusControl).Shadow(0, 14, 34, -6, glassShadow)
			if i == len(toasts)-1 {
				// Clear the note-list footer and its sync controls.
				box.MarginBottom(space5*2 + space1)
			}
			box.Children(func() {
				if ts.Description == "" {
					ui.Text(c, ts.Title).FontSize(sizeUI).TextColor(text)
				} else {
					ui.Column(c).Shrink(1).Gap(space1).Children(func() {
						ui.Text(c, ts.Title).FontSize(sizeUI).FontWeight(600).TextColor(text)
						ui.Text(c, ts.Description).FontSize(sizeUI).TextColor(text.Alpha(0.75))
					})
				}
				if ts.Action == "" {
					return
				}
				b := p.ActionButton().Padding(space1, space2).Radius(radiusControl).
					TextColor(t.Accent.Mix(text, 0.35)).FontWeight(600).Transition(motionPress)
				if b.Hovered() {
					b.Background(text.Alpha(0.12))
				}
				b.Children(func() { ui.Text(c, ts.Action).TextColor(t.Accent.Mix(text, 0.35)) })
			})
		}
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
	t.Accent = signalRed
	t.AccentHover = signalRedHover
	t.AccentPressed = signalRedPressed
	t.AccentText = signalRedText
	return t
}

// confirmDialog asks for one explicit choice in a modal. It initially
// focuses Cancel so Enter cannot destroy work unintentionally.
// The action's label names what it destroys, and it is one Tab away.
// It returns 1 for the action, 0 for
// Cancel, or -1 otherwise.
func (a *nativeApp) confirmDialog(c *ui.Context, key string, theme func() *ui.Theme, open *bool, title, message, action string) int {
	chosen := -1
	if !*open {
		return chosen
	}
	// The dialog's own flag: a press outside it closes this and nothing else,
	// so a destructive question is answered with Cancel or Escape, never by a
	// miss. Escape reads the key rather than the overlay, which answers it
	// first.
	shown := true
	a.modal(c, key, &shown, func() {
		if c.KeyDown(ui.KeyEscape) {
			chosen = 0
			*open = false
		}
		ui.Text(c, title).FontSize(sizeBody).Bold()
		ui.Text(c, message).MaxWidth(320).TextColor(inkSoft)
		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").AutoFocus().Clicked() {
				chosen = 0
				*open = false
			}
			if dialogPrimary(c, action, theme).Clicked() {
				chosen = 1
				*open = false
			}
		})
	})
	return chosen
}

// iconOnCap places an icon's painted ink on the cap-height ink middle of a
// label of labelSize, using the font's real cap-height metrics and the SVG's
// painted bounds instead of the line box. Pass 0 for an icon-only control.
func iconOnCap(c *ui.Context, icon *ui.SVG, size, labelSize float32, ink ui.Color) ui.Element {
	return ui.LabelIcon(c, icon, size, labelSize, ink)
}

// iconButton uses the shared toolbar hover and pressed fills behind the icon.
func iconButton(c *ui.Context, key string, icon *ui.SVG, label, tip string) ui.Element {
	return iconButtonInk(c, key, icon, inkNavy, label, tip)
}

// iconButtonInk is iconButton with a chosen icon ink, for a control that is
// spent rather than live: a history arrow with nowhere to go, say, which keeps
// its shape at a quiet color instead of fading into the surface.
func iconButtonInk(c *ui.Context, key string, icon *ui.SVG, ink ui.Color, label, tip string) ui.Element {
	btn := chromeButton(c.Key(key), "").Size(28, 28).Padding(0).Label(label).Tooltip(tip)
	btn.Children(func() { iconOnCap(c, icon, 15, 0, ink) })
	return btn
}

// syncNowButton is the footer sync trigger. While a pass runs the button goes
// busy: it names the state for assistive technology, disables a second press,
// takes a quiet blue tint and turns its icon, then settles back to the idle
// glyph when the pass finishes. Reduced motion keeps the tint and the label
// but stops the turn.
func syncNowButton(c *ui.Context, busy bool) ui.Element {
	if !busy {
		return iconButton(c, "footer-sync-now", iconSync, "Sync now", "Synchronize now (Cmd/Ctrl+R)")
	}
	btn := chromeButton(c.Key("footer-sync-now"), "").Size(28, 28).Padding(0).
		Label("Syncing").Tooltip("A sync is running").
		Background(routeBlue.Alpha(0.16)).Disabled(true).DimDisabled(false)
	btn.Children(func() {
		ic := iconOnCap(c, iconSync, 15, 0, routeBlue)
		if !c.Preferences().ReduceMotion {
			ic.Rotate(ic.Loop("sync-spin", 900*time.Millisecond, ui.Linear) * 360)
		}
	})
	return btn
}

func toolbarIconButton(c *ui.Context, key string, icon *ui.SVG, text, label, tip string) ui.Element {
	btn := chromeButton(c.Key(key), "").MinHeight(28).Padding(space1, space2).Gap(space1).Label(label).Tooltip(tip)
	btn.Children(func() {
		iconOnCap(c, icon, 13, sizeUI, inkNavy)
		ui.Text(c, text).SingleLine().MinWidth(0).Shrink(1)
	})
	return btn
}

// --- Elevation ---------------------------------------------------------------

// floatingMargin is the room a floating surface keeps from the window edge,
// at least as wide as ArcMD's (0,14,34,-6) shadow, so the shadow is never cut
// by the window.
const floatingMargin = float32(48)

// raisedElevation and floatingElevation are the theme elevation recipes the
// checks inspect. The floating recipe is ArcMD's one soft shadow: Y 14,
// blur 34, spread -6.
func raisedElevation() (x, y, blur, spread float32, colour ui.Color) {
	return 0, 2, 6, 0, shadowRaised
}

func floatingElevation() (x, y, blur, spread float32, colour ui.Color) {
	return 0, 14, 34, -6, glassShadow
}

// glassRimGradient is ArcMD's 1 px lit rim: bright top-left, dim sides,
// slightly bright bottom-right, at 145 degrees.
func glassRimGradient() ui.LinearGradient {
	return ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{
		{glassRimHi, 0},
		{glassRimDim, 0.48},
		{glassRimLo, 1},
	}}
}

// glassSheenGradient is ArcMD's diagonal sheen: light at 0, transparent at
// the middle and a whisper of light at 1.
func glassSheenGradient() ui.LinearGradient {
	return ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
		{sheenTop, 0},
		{ui.Color{}, 0.50},
		{sheenBot, 1},
	}}
}

// arcGlassFinish adds ArcMD's gradient rim and painted diagonal sheen to a
// glass surface. The sheen paints under the children so text contrast stays
// untouched, clipped to the shared corner radius.
func arcGlassFinish(p ui.Element, radius float32) ui.Element {
	p = p.Border(1, ui.Transparent).BorderLinearGradient(glassRimGradient()).Radius(radius)
	return p.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Clip(r, radius, func() {
			painter.FillGradient(r, glassSheenGradient(), radius)
		})
	})
}

// glassTint is the one tint strength of the surface language: every surface
// keeps the same alpha and varies only its palette hue.
func glassTint(c ui.Color) ui.Color {
	return c.Alpha(glassTintAmount)
}

// glassSurface paints one surface with the shared glass material, ArcMD's lit
// gradient rim and its diagonal sheen. surface is the visible tone; tint is
// the matching glass tint.
func glassSurface(p ui.Element, surface, tint ui.Color) ui.Element {
	p = p.Background(surface).Material(glass.Glass{Style: glass.Regular, Tint: glassTint(tint)})
	return arcGlassFinish(p, radiusControl)
}

// glassPaneSurface is glassSurface for a large pane (rail, list, editor). It
// uses the plugin's Clarity so the frost stays readable instead of turning
// solid, with the same ArcMD rim and sheen.
func glassPaneSurface(p ui.Element, surface, tint ui.Color) ui.Element {
	p = p.Background(surface).Material(glass.Glass{Style: glass.Regular, Tint: glassTint(tint), Clarity: glassPaneClarity})
	return arcGlassFinish(p, radiusCard)
}

// floatingSurface is the one floating panel: menus, popovers, the sync target
// list and every dialog. It carries ArcMD's rim, diagonal sheen and ONE soft
// shadow (Y 14, blur 34, spread -6), never stacked shadows.
func floatingSurface(p ui.Element) ui.Element {
	p = p.Background(glassRaisedTone).
		Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRaisedTint)})
	p = arcGlassFinish(p, radiusPanel)
	return p.Shadow(0, 14, 34, -6, glassShadow)
}

// wellCard is the one inset card inside a pane or dialog: conflict and
// history previews, attachment rows and the welcome card. It paints glass
// with ArcMD's rim and sheen and no extra shadow.
func wellCard(p ui.Element) ui.Element {
	p = p.Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassWellTint)})
	return arcGlassFinish(p, radiusControl)
}

// glassBanner is the one inline banner surface for status and error strips.
func glassBanner(p ui.Element) ui.Element {
	return glassSurface(p, glassRaisedTone, glassRaisedTint).Radius(radiusControl).NoShadow()
}

// errorBanner is the quiet error strip: the same glass recipe, on errorSurface
// with errorInk text, so it separates from the window without a loud red fill.
func errorBanner(p ui.Element) ui.Element {
	return glassSurface(p, errorSurface, errorSurface).Radius(radiusControl).NoShadow()
}

// cardShell is the one card shape: the shared 12 DIP corner and a clip, so a
// pane's content never paints into the gap around it.
func cardShell(p ui.Element) ui.Element {
	return p.Radius(radiusCard).Clip()
}

// railCard is the notebook rail pane: glass with Clarity, no custom shadow or
// border. The tone separates it from the list and editor.
func railCard(p ui.Element) ui.Element {
	return glassPaneSurface(cardShell(p), glassRailTone, glassRailTint)
}

// listCard is the note list pane: glass with Clarity, no custom shadow or
// border. Its tone separates it from the rail and the editor.
func listCard(p ui.Element) ui.Element {
	return glassPaneSurface(cardShell(p), glassListTone, glassListTint)
}

// editorCard is the note/editor pane: glass with Clarity, no custom shadow or
// border. All three panes share one material recipe.
func editorCard(p ui.Element) ui.Element {
	return glassPaneSurface(cardShell(p), glassCardTone, glassCardTint)
}

// Menus use opaque paper so text underneath cannot show through the options.
func elevateSurface(p ui.Element) ui.Element {
	return floatingSurface(p)
}

// Every workspace pane is a card. They share one corner radius, one gap, one
// glass material, one edge and one raised elevation, so all three sit on the
// flat window base at the same depth. Their palette hues supply the hierarchy:
// the sage rail, the warm list and the lighter editor reading surface.
func railSurface() ui.Color {
	return glassRailTone
}

func listSurface() ui.Color {
	return glassListTone
}

func editorSurface() ui.Color {
	return glassCardTone
}

// listEdgeFade lays a short gradient over the last rows of a scrolling pane, so
// a row cut off at the bottom edge reads as "the list continues" instead of
// clipped. It takes no input; the wheel and the keyboard still work under it.
func listEdgeFade(c *ui.Context, key string, background ui.Color) ui.Element {
	return ui.Box(c.Key(key)).Absolute().Left(0).Right(0).Bottom(0).Height(26).
		PassThrough().IgnoreInput(true).AccessHidden(true).
		Material(glass.ScrollEdge{Background: background, Bottom: true})
}

// scrollEdgeVisible says whether a scrollable note view hides content past an
// edge: above only when scrolled down from the top, below only when the
// content continues past the viewport. The fade is painted from the scroll
// state at paint time, after layout has measured the content.
func scrollEdgeVisible(st *ui.ScrollState, bottom bool) bool {
	if st == nil {
		return false
	}
	if bottom {
		return st.MaxY > 0.5 && st.Y < st.MaxY-0.5
	}
	return st.Y > 0.5
}

type scrollEdgeFade struct {
	background ui.Color
	bottom     bool
	scroll     *ui.ScrollState
}

func (f scrollEdgeFade) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	if !scrollEdgeVisible(f.scroll, f.bottom) {
		return
	}
	glass.ScrollEdge{Background: f.background, Bottom: f.bottom}.PaintMaterial(p, box, radii)
}

// noteScrollEdge lays a fade over one edge of a note view. The element stays
// in the tree so a scroll step, a resize or a shorter note changes the fade at
// paint time; the key is present only while the fade is shown, so the check
// harness can verify that an edge which cannot scroll has no fade.
func noteScrollEdge(c *ui.Context, key string, background ui.Color, st *ui.ScrollState, bottom bool) {
	ctx := c
	if scrollEdgeVisible(st, bottom) {
		ctx = c.Key(key)
	}
	box := ui.Box(ctx).Absolute().Left(0).Right(0).Height(18).
		PassThrough().IgnoreInput(true).AccessHidden(true).
		Material(scrollEdgeFade{background: background, bottom: bottom, scroll: st})
	if bottom {
		box.Bottom(0)
	} else {
		box.Top(0)
	}
}

// metaPillFrame is the one geometry of the editor meta bar's pills: every
// control (and the timestamp) is a 28 DIP pill with the same inset, radius,
// gap and centered content.
func metaPillFrame(row ui.Element) ui.Element {
	return row.MinHeight(metaPillHeight).Padding(metaPillPadY, metaPillPadX).
		Radius(metaPillRadius).Gap(metaPillGap).AlignItems(ui.Center)
}

// metaPill is one interactive pill of the editor meta bar: a notebook, tag or
// todo chip, Edit/Preview or the note-actions trigger. It paints the search
// field's glass with no custom border or shadow; Interactive makes it grow on
// press and light its rim on hover. The focus ring comes from the control
// itself.
func metaPill(c *ui.Context, key string, icon *ui.SVG, text, label, tip string) ui.Element {
	return metaPillBuild(c, key, icon, text, label, tip, false, false)
}

// metaPillTone is metaPill with an active state for a pill that carries a
// chosen value (a completed todo), using the same geometry.
func metaPillTone(c *ui.Context, key string, icon *ui.SVG, text, label, tip string, active bool) ui.Element {
	return metaPillBuild(c, key, icon, text, label, tip, active, false)
}

// metaPillPane and metaPillPaneTone keep the same geometry as metaPill for
// each header pill; every pill is its own clean glass face, never a merged
// bezel with a notch between neighbours.
func metaPillPane(c *ui.Context, key string, icon *ui.SVG, text, label, tip string) ui.Element {
	return metaPill(c, key, icon, text, label, tip)
}

// metaPillPaneTone is metaPillPane with an active state.
func metaPillPaneTone(c *ui.Context, key string, icon *ui.SVG, text, label, tip string, active bool) ui.Element {
	return metaPillTone(c, key, icon, text, label, tip, active)
}

func metaPillBuild(c *ui.Context, key string, icon *ui.SVG, text, label, tip string, active, grouped bool) ui.Element {
	btn := metaPillFrame(ui.ButtonBase(c.Key(key)).Justify(ui.Start))
	btn.Label(label).Tooltip(tip)
	rest, hover, press := faceSurface(), faceHover(), facePressed()
	if active {
		rest, hover, press = selectionFill, selectionFillHover, selectionFillPressed
	}
	_ = grouped
	base := rest
	if btn.Pressed() {
		base = press
	} else if btn.Hovered() {
		base = hover
	}
	bg := btn.AnimateColor("bg", base, motionHover)
	tint := glassTint(rest)
	if active {
		tint = glassTint(selectionFill)
	}
	btn.Background(bg).Material(glass.Glass{Style: glass.Regular, Tint: tint, Interactive: true})
	// On the dark control face the white-tinted fill raises the local
	// background, so quiet text needs the primary ink to stay readable.
	ink := inkSoft
	if darkPalette || active || btn.Hovered() || btn.Pressed() {
		ink = inkNavy
	}
	ink = btn.AnimateColor("ink", ink, motionHover)
	btn.Children(func() {
		if icon != nil {
			labelSize := float32(0)
			if text != "" {
				labelSize = sizeSmall
			}
			iconOnCap(c, icon, metaPillIcon, labelSize, ink)
		}
		if text != "" {
			ui.Text(c, text).FontSize(sizeSmall).TextColor(ink).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		}
	})
	return btn
}

// metaPillGroup is the plain row that holds the header pills. Each pill
// carries its own clean glass face; a merged bezel drew a notch between
// neighbours and a pointed diamond on a lone pill.
func metaPillGroup(c *ui.Context, key string) ui.Element {
	return ui.Row(c.Key(key)).AlignItems(ui.Center).Gap(space2)
}

// metaPillText is the non-interactive metadata of the editor meta bar: the
// timestamp and word count keep the bar's height, padding and vertical rhythm
// so they line up with the pills, but paint no fill or border and take no
// hover or click, so they read as metadata rather than another button.
func metaPillText(c *ui.Context, key, text string) ui.Element {
	row := metaPillFrame(ui.Row(c.Key(key)))
	row.Children(func() {
		ui.Text(c, text).Font(fontMono).FontFeatures("tnum").FontSize(sizeMonoSm).
			TextColor(inkSoft).SingleLine().Shrink(0)
	})
	return row
}

// footerAction is a footer control that reads as a button at rest, not as
// another line of status text. The shared secondary button recipe draws its
// one outline; the footer only sets its tighter padding and radius.
func footerAction(c *ui.Context, text, tip string) ui.Element {
	return actionButton(c, text).Label(text).Tooltip(tip).
		Padding(space1, space2).Radius(radiusControl)
}

// pillFill paints chosenPill's one flat tint. It runs in PaintMaterial so the
// selection fade repaints the row without rebuilding the note list or the
// Markdown preview; the fill is the highlight, with no glass rim or border
// around it.
type pillFill struct {
	from, shown, to, target ui.Color
	started                 time.Time
}

func (g *pillFill) PaintMaterial(p *ui.Painter, r ui.Rect, radii [4]float32) {
	now := p.Now()
	if p.Preferences().ReduceMotion {
		g.from, g.shown, g.to = g.target, g.target, g.target
	} else {
		if g.to != g.target {
			g.from, g.to, g.started = g.shown, g.target, now
		}
		g.shown = g.to
	}
	if elapsed := now.Sub(g.started); !p.Preferences().ReduceMotion && elapsed < motionHover.Duration {
		t := motionHover.Ease(float32(elapsed) / float32(motionHover.Duration))
		g.shown = g.from.MixOklab(g.to, t)
		p.After(min(time.Second/60, motionHover.Duration-elapsed))
	}
	if g.shown.A > 0 {
		p.FillRadii(r, radii, g.shown)
	}
}

// String lets the UI check see that a chosen row paints one flat tint.
func (g *pillFill) String() string {
	return "pill fill"
}

// chosenPill styles a row that is chosen in its pane. strong is the pane the
// keyboard is in: it gets the stronger tinted fill. The other pane still
// marks where you are, quietly, with the lighter tonal step, so two rows never
// compete for the same emphasis. Both states are one flat tinted fill with no
// border or shadow; the keyboard focus ring comes from the row itself, and
// the tint crosses between chosen, hovered and resting states rather than
// cutting from frame to frame.
func chosenPill(row ui.Element, chosen, strong, hovered, pressed bool) ui.Element {
	base := ui.Color{}
	// A press deepens whatever state the row is in, and a hover steps a chosen
	// row up from its rest tint: no row is silent under the pointer, and the
	// chosen one still reads as chosen under it. The caller reads the press
	// after its own click, because reading it first takes the click away.
	if chosen && strong {
		base = rowSelected
		if hovered {
			base = rowSelectedHover
		}
		if pressed {
			base = rowSelectedPressed
		}
	} else if chosen {
		base = tintChosen
		if hovered {
			base = tintChosenHover
		}
		if pressed {
			base = tintChosenPressed
		}
	} else if pressed {
		base = tintPressed
	} else if hovered {
		base = tintHover
	}
	// Reserve a transparent 1 px edge on every row so choosing a row never
	// moves its text by a pixel.
	row = row.Border(1, ui.Transparent)
	if designPreferences.ReduceMotion {
		row = row.Background(base)
	} else {
		fill := ui.Local(row, "pill", func() pillFill { return pillFill{shown: base, to: base} })
		fill.target = base
		row = row.Background(base).Material(fill)
	}
	if !chosen {
		return row
	}
	// kero chosen elevation: light is a faint even ring shadow plus a tiny
	// drop, with no drawn line; dark is a lit gradient edge over tight dark
	// shadows.
	if darkPalette {
		row = row.BorderLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{inkNavy.Alpha(0.18), 0}, {inkNavy.Alpha(0.06), 1},
		}}).
			Shadow(0, 1, 1, 0, chosenDarkShadow).
			Shadow(0, 2, 2, -1, chosenDarkShadow).
			Shadow(0, 4, 6, -3, chosenDarkDeep)
	} else {
		row = row.Shadow(0, 0, 0, 0.5, chosenRingShadow).
			Shadow(0, 0.5, 2, 0, chosenDropShadow)
	}
	return row
}

// segmentedControl renders a sunken pill track whose selected segment uses a
// tonal selection fill and bold text so the active option stands out clearly.
// The track and the selected segment are flat fills without borders: the
// switch is one surface inside the card, not three nested boxes. Hover,
// selection and ink crossfade over the shared 110ms response; the keyboard
// focus ring stays.
func segmentedControl(c *ui.Context, groupLabel string, selected *int, labels ...string) bool {
	parts := ui.SegmentedBase(c.Key("seg-track:"+groupLabel), selected, len(labels))
	track := parts.Track.FillWidth().Wrap().AlignItems(ui.Stretch).
		Padding(space1).Gap(space1).Radius(radiusControl + 2).
		Material(glass.Glass{Style: glass.Regular, Tint: glassTint(glassRailTint)}).
		Background(glassRailTone).Label(groupLabel)
	track.Children(func() {
		for i, text := range labels {
			i, text := i, text
			active := selected != nil && i == *selected
			seg := parts.Segment(i).
				Label(text).
				Grow(1).
				Justify(ui.Center).
				AlignItems(ui.Center).
				Padding(space2, space3).
				Radius(radiusControl)
			target := ui.Color{}
			ink := inkSoft
			switch {
			case seg.Pressed():
				if active {
					target, ink = selectionFillPressed, inkNavy
				} else {
					target, ink = tintPressed, inkNavy
				}
			case active:
				target, ink = selectionFill, inkNavy
				if seg.Hovered() {
					target = selectionFillHover
				}
			case seg.Hovered():
				target, ink = tintHover, inkNavy
			}
			seg.Background(target).Transition(motionPress)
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

// The settings dialog's content grid: a 184 DIP section sidebar and a 480 DIP
// form column, separated by one hairline with 24 DIP on both sides. The scroll
// viewport is exactly as wide as the form, so fields, title and footer share
// the same right edge; its scroll bar paints over the form edge as an overlay
// instead of reserving a one-sided gutter.
const (
	settingsCardWidth   = float32(480)
	settingsCardContent = settingsCardWidth
	// Two short sync fields can share one row: each gets half the form
	// spine, so the dense WebDAV and S3 forms keep every field above the
	// fold and the connection row stays in the fixed footer.
	settingsFieldPairWidth = (settingsCardWidth - space4) / 2
	// One fixed header line height keeps plain and secret fields aligned.
	settingsLabelRowHeight = float32(20)

	// The compact settings forms pin their text boxes to the macOS-measured
	// grid so the same rows fit each form's fixed height budget on every
	// platform. Avenir Next measures 13 DIP text at 15.3 DIP, 12 DIP helper
	// text at 14.1 DIP, a 15 DIP section heading at 17.7 DIP, and a padded
	// 13 DIP input at 33.3 DIP. Linux falls back to Overpass, whose line
	// boxes round up to 17 and 15 DIP and add 6 to 11 DIP to the tallest
	// forms. Explicit heights keep the macOS layout and fit Linux too.
	settingsFormLabelHeight    = float32(15.3)
	settingsFormHelperHeight   = float32(14.1)
	settingsFormInputHeight    = float32(33.3)
	settingsSectionLabelHeight = float32(17.7)

	settingsNavWidth = float32(184)

	// The scroll viewport is wider than the form card by one gutter so the
	// scrollbar never paints over the right edge of a field.
	settingsScrollGutter = space3
	settingsScrollWidth  = settingsCardWidth + settingsScrollGutter

	// The form spine is the title, fields and footer edge. The body row adds
	// the scrollbar gutter at its right, inside the dialog padding; the
	// scrollbar lives in that lane and never paints over a field.
	settingsDialogContentWidth = settingsNavWidth + space5 + 1 + space5 + settingsCardWidth
	settingsBodyWidth          = settingsDialogContentWidth + settingsScrollGutter

	// Each page keeps the smallest calm viewport that holds its content. The
	// dialog fits the page instead of leaving a large hollow body on General,
	// Security or Clipper; a long sync form gets the taller scrolling frame.
	settingsGeneralBodyHeight  = float32(172)
	settingsStandardBodyHeight = float32(180)
	settingsSyncBodyHeight     = float32(360) // tallest sync form
	settingsClipperBodyHeight  = float32(200)

	// settingsChoiceWidth is the compact right-hand control width for a
	// one-row setting (the sync target picker and the appearance choice).
	settingsChoiceWidth = float32(240)
)

// settingsNavTheme is the flat section sidebar: rows are plain fills with a
// hover tint and an ArcMD white chosen fill, with no glass and no border.
func settingsNavTheme() *ui.Theme {
	t := designTheme()
	t.Surface = ui.Transparent
	t.SurfaceHover = tintHover
	t.SurfacePressed = rowSelected
	t.Accent = rowSelected
	t.AccentText = inkNavy
	t.Border = ui.Transparent
	t.SidebarItemMaterial = nil
	return t
}

// settingsSectionLabel is the heading of one settings page: one step above
// the field labels, so the page reads as sections rather than a flat form.
func settingsSectionLabel(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(sizeMarkdownH4).FontWeight(600).TextColor(inkNavy).
		Height(settingsSectionLabelHeight).Role(ui.RoleHeading).Level(3)
}

// settingsFieldLabel is the label directly above one field.
func settingsFieldLabel(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).FontSize(sizeSmall).FontWeight(600).TextColor(inkNavy)
}

// settingsScrollStyle is the quiet overlay scroll bar of the settings form: a
// 4 DIP thumb in an 8 DIP hit area with a transparent track. It sits on the
// form's right edge without taking layout width from the fields.
func settingsScrollStyle() ui.ScrollbarStyle {
	thumb := hairlineStrong.Alpha(0.55)
	return ui.ScrollbarStyle{
		TrackWidth: 8, ThumbWidth: 4, Radius: 2, MinLength: 24,
		Thumb: thumb, Hover: thumb, Active: outlineControl,
	}
}

// settingsCard is one card of the settings dialog. The card's height follows
// its content and it never shrinks, so a helper line that wraps to a second or
// third line stays inside the same bottom padding as every other card.
func settingsCard(c *ui.Context, gap float32, fn func()) ui.Element {
	card := ui.Column(c).Width(settingsCardWidth).Padding(space2).Gap(gap).Shrink(0).
		Background(paperSunken).Radius(radiusControl)
	card.Children(fn)
	return card
}

// settingsCheckbox is the settings form's check box: a borderless tonal square
// and its label. The card already marks one surface, so the box is a fill, not
// another outlined tier; it still toggles by click and Space and reports its
// checked state to assistive technology.
func settingsCheckbox(c *ui.Context, checked *bool, label string) ui.Element {
	row := ui.CheckboxBase(c, checked).Gap(space2).AlignItems(ui.Center).Shrink(0).
		FocusRing(true)
	row.Children(func() {
		square := ui.Row(c).Size(16, 16).Radius(4).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center)
		fill := outlineControl.Alpha(0.20)
		ink := paperRaised
		switch {
		case *checked && row.Pressed():
			fill = routeBlueDown
		case *checked && row.Hovered():
			fill = routeBlueDeep
		case *checked:
			fill = routeBlue
		case row.Pressed():
			fill = outlineControl.Alpha(0.38)
		case row.Hovered():
			fill = outlineControl.Alpha(0.32)
		}
		square.Background(square.AnimateColor("fill", fill, motionHover))
		square.Children(func() {
			if *checked {
				ui.Text(c, "✓").FontSize(sizeMonoSm).TextColor(ink)
			}
		})
		ui.Text(c, label).FontSize(sizeUI).TextColor(inkNavy)
	})
	return row
}

// settingsFieldRow is a settings row that can carry trailing buttons, and the
// one place that decides how a field and its buttons share a row. The buttons
// travel as one group: beside the field when both fit, under it together when
// the field needs the whole line, so no button is squeezed and no value loses
// room to them. With no actions, the field has the row.
func settingsFieldRow(c *ui.Context, field, actions func()) ui.Element {
	row := ui.Row(c).Width(settingsCardContent).Gap(space2).GapY(space2).Wrap().AlignItems(ui.Center)
	row.Children(func() {
		field()
		if actions != nil {
			buttons := ui.Row(c).Gap(space2).Shrink(0).AlignItems(ui.Center)
			buttons.Children(actions)
		}
	})
	return row
}

// settingsFieldInset is the room a field keeps inside its own box: the text
// input's horizontal padding and its border, taken from the same theme the
// input itself takes them from, so a value starts and ends the same distance
// from the field's edges on every field of the page.
func settingsFieldInset(t *ui.Theme) float32 {
	return t.Space(3) + 1
}

// tokenInnerWidth is the room a value has inside one settings field: the row's
// whole width less that inset on both sides.
func tokenInnerWidth(t *ui.Theme) float32 {
	return settingsCardContent - 2*settingsFieldInset(t)
}

// tokenMinSize is the smallest size the token is still readable at: three
// quarters of the mono size.
func tokenMinSize() float32 {
	return max(float32(9), sizeMono*0.75)
}

// tokenMaxSize is the largest size the token is drawn at. A whole row leaves
// room to fill, so it may go above the mono size; it stops where a bigger value
// would start to read as a heading rather than a value.
func tokenMaxSize() float32 {
	return sizeMono * 1.6
}

// tokenFitSlack is the room kept at the end of the value, so that glyph
// rounding never pushes its last character past the field's inset.
const tokenFitSlack = float32(0.2)

// tokenFontSize is the largest size in the readable range at which the value
// fits the room inside one full-width field, measured in the mono face it
// paints in. Because the field is as wide as every other field on the page, a
// 48-character token grows to fill it and so starts and ends the same distance
// from its edges; a value too long for the smallest readable size stays there
// and is cut in the middle.
func tokenFontSize(c *ui.Context, t *ui.Theme, value string) float32 {
	limit := tokenInnerWidth(t) - tokenFitSlack
	ref, _ := c.MeasureText(0, ui.Span{Text: value, Font: fontMono, Size: sizeMono})
	if ref <= 0 {
		return sizeMono
	}
	// The mono face advances the same per character at every size, so one
	// measurement says where the value reaches the limit; the steps below only
	// absorb its rounding.
	size := min(sizeMono*limit/ref, tokenMaxSize())
	size = max(size, tokenMinSize())
	size = float32(math.Floor(float64(size)*20)) / 20
	for size > tokenMinSize() {
		if w, _ := c.MeasureText(0, ui.Span{Text: value, Font: fontMono, Size: size}); w <= limit {
			break
		}
		size -= 0.05
	}
	return size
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
	p = elevateSurface(p)
	if width > 0 {
		p = p.Width(width)
	}
	return p
}

// menuHeading is the label row of a menu: it shares the row's horizontal
// inset so the heading and the option labels sit on one left edge, and it
// takes a little top/bottom air from the panel rhythm.
func menuHeading(c *ui.Context, text string) ui.Element {
	row := ui.Row(c.Key("menu-heading")).FillWidth().Padding(menuHeadPadY, menuHeadPadX)
	row.Children(func() {
		ui.Text(c, text).FontSize(sizeLabel).FontWeight(600).TextColor(inkSoft)
	})
	return row
}

// menuNoteRow is a quiet non-interactive line inside a menu (an empty state or
// a helper sentence), aligned with the menu heading and rows.
func menuNoteRow(c *ui.Context, text string) ui.Element {
	row := ui.Row(c).FillWidth().Padding(menuRowPadY, menuRowPadX)
	row.Children(func() {
		ui.Text(c, text).FontSize(sizeSmall).TextColor(inkSoft)
	})
	return row
}

// menuSeparator is the one divider of the menu recipe. The panel's gap gives
// it air above and below, and the panel's inset keeps it inside the rows.
func menuSeparator(c *ui.Context) ui.Element {
	return ui.Divider(c).Key("menu-separator").Shrink(0)
}

// menuRowFrame is the one geometry of a menu row: 36 DIP high, one equal
// 8 DIP inset on all four sides, 6 DIP radius, 8 DIP between parts.
func menuRowFrame(row ui.Element) ui.Element {
	return row.MinHeight(menuRowHeight).AlignItems(ui.Center).
		Padding(menuRowPadY, menuRowPadX).Radius(radiusControl).Gap(menuRowGap)
}

// menuScrollWidth is the room inside a menu panel of the given outer width.
func menuScrollWidth(panelWidth float32) float32 {
	return panelWidth - 2*menuPanelInset
}

// menuListHeight is the height a scrolling list of n menu rows needs at the
// shared row pitch, capped at maxHeight.
func menuListHeight(n int, maxHeight float32) float32 {
	if n <= 0 {
		return 0
	}
	h := float32(n)*menuRowHeight + float32(n-1)*menuPanelGap
	if h > maxHeight {
		h = maxHeight
	}
	return h
}

// menuRow is a row of a menu: 36 DIP high with the shared inset and radius, a
// 13px label, and a tonal hover fill that fades in over 110ms. Hovering a menu
// is never route blue — that color is for the primary action and focus (the
// Service Color Rule) — and the chosen row keeps the violet selection tint.
func menuRow(c *ui.Context, key string, chosen bool) ui.Element {
	row := menuRowFrame(ui.ButtonBase(c.Key(key)).Justify(ui.Start))
	base := ui.Color{}
	if chosen {
		base = tintChosen
		if row.Pressed() {
			base = tintChosenPressed
		} else if row.Hovered() {
			base = tintChosenHover
		}
	} else if row.Pressed() {
		base = tintPressed
	} else if row.Hovered() {
		base = tintHover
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
