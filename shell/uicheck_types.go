//go:build uicheck

package main

// The UI check harness reads the app's own layout tree, runs the rules of
// uicheck-rules.md over it and writes a report. This file holds the data the
// harness and the rules share: one tree per view, size and theme, the theme
// tokens a rule compares against, and one finding per failed check.

// uiShadow is one outer box shadow painted around a node.
type uiShadow struct {
	X, Y, Blur, Spread float32
	Colour             string
	Inset              bool
}

// uiNode is one element of a laid-out frame, as the harness reads it. It
// mirrors ui.DebugNode, which the uicheck build tag adds to MyGO.
// uiSpan is one styled run of a rich text element.
type uiSpan struct {
	Text       string  `json:"Text"`
	Colour     string  `json:"Colour"`
	Background string  `json:"Background"`
	FontSize   float32 `json:"FontSize"`
	FontWeight int     `json:"FontWeight"`
	FontFamily string  `json:"FontFamily"`
}

type uiNode struct {
	ID     uint64 `json:"ID"`
	Parent uint64 `json:"Parent"`
	Depth  int    `json:"Depth"`

	Key   string `json:"Key"`
	Role  string `json:"Role"`
	Label string `json:"Label"`
	Text  string `json:"Text"`

	X float32 `json:"X"`
	Y float32 `json:"Y"`
	W float32 `json:"W"`
	H float32 `json:"H"`

	Pad    [4]float32 `json:"Pad"`
	Border [4]float32 `json:"Border"`
	GapX   float32    `json:"GapX"`
	GapY   float32    `json:"GapY"`

	FontSize   float32 `json:"FontSize"`
	FontWeight int     `json:"FontWeight"`
	FontFamily string  `json:"FontFamily"`
	LineHeight float32 `json:"LineHeight"`
	// TextWidth is the width of the widest laid-out text line, and TextLines
	// how many lines the text laid out to.
	TextWidth float32 `json:"TextWidth"`
	TextLines int     `json:"TextLines"`
	// TextInkTop and TextInkBottom bound the label's cap-height ink, and
	// IconInkTop and IconInkBottom the icon's painted SVG ink, in window DIPs.
	TextInkTop    float32 `json:"TextInkTop,omitempty"`
	TextInkBottom float32 `json:"TextInkBottom,omitempty"`
	IconInkTop    float32 `json:"IconInkTop,omitempty"`
	IconInkBottom float32 `json:"IconInkBottom,omitempty"`
	InkText       string  `json:"InkText,omitempty"`
	// Spans are the styled runs of a rich text element.
	Spans []uiSpan `json:"Spans,omitempty"`
	// Placeholder tells that InkText is an input's placeholder, and Colour
	// its placeholder colour rather than the input's text colour.
	Placeholder bool `json:"Placeholder,omitempty"`

	Colour       string     `json:"Colour"`
	Background   string     `json:"Background"`
	Material     string     `json:"Material,omitempty"`
	BorderColour string     `json:"BorderColour"`
	Radius       float32    `json:"Radius"`
	Shadows      []uiShadow `json:"Shadows,omitempty"`
	Clips        bool       `json:"Clips,omitempty"`

	Clipped   bool   `json:"Clipped"`
	Truncated bool   `json:"Truncated"`
	Invisible bool   `json:"Invisible"`
	Hidden    bool   `json:"Hidden"`
	Ellipsis  string `json:"Ellipsis"`

	Clickable bool   `json:"Clickable"`
	Icon      bool   `json:"Icon"`
	Tooltip   string `json:"Tooltip"`
	TextAlign string `json:"TextAlign"`
	Cursor    string `json:"Cursor"`
	Disabled  bool   `json:"Disabled"`
	Scroll    bool   `json:"Scroll"`
	Modal     bool   `json:"Modal"`

	// FocusVisible is true when the focused element paints a focus ring.
	FocusVisible bool `json:"FocusVisible"`
	// Ring is true when the element painted a focus ring in the last frame,
	// with its colour, width and offset.
	Ring       bool    `json:"Ring,omitempty"`
	RingColour string  `json:"RingColour,omitempty"`
	RingWidth  float32 `json:"RingWidth,omitempty"`
	RingOffset float32 `json:"RingOffset,omitempty"`
	// Scrollbar is true when the element is painting a scroll thumb now,
	// Overflow when its content is larger than its box.
	Scrollbar bool `json:"Scrollbar"`
	Overflow  bool `json:"Overflow"`
	OverflowX bool `json:"OverflowX"`
	OverflowY bool `json:"OverflowY"`
	// Checked is true when the control is chosen: a checked box, a chosen
	// option, a selected tab.
	Checked bool `json:"Checked"`

	Focused bool `json:"Focused"`
	Hovered bool `json:"Hovered"`
	Pressed bool `json:"Pressed"`

	// Overlay marks a dialog or popup drawn over the window's content.
	Overlay bool `json:"Overlay"`

	Siblings int `json:"Siblings"`
}

// uiTree is one frame: a named view at one window size in one theme.
type uiTree struct {
	View   string
	Size   string
	Theme  string
	Width  float32
	Height float32
	// Scale is the text scale the tree was laid out at: 1, 1.25 or 1.5.
	Scale float64
	Nodes []uiNode
}

// uiStateTokens are the shared state colours of one palette, used to keep
// hover clearly weaker than selected and pressed darker than hover.
type uiStateTokens struct {
	Surface, Hover, Pressed                     string
	Chosen, ChosenHover, ChosenPressed          string
	Selection, SelectionHover, SelectionPressed string
	// RowSelected and its states are the ArcMD plain white row fills.
	RowSelected, RowSelectedHover, RowSelectedPressed string
}

// uiRingToken is the shared focus ring of one palette.
type uiRingToken struct {
	Colour string
	Width  float32
	Offset float32
}

// uiErrorTokens are the quiet error ink and its banner surface in one
// palette, plus the window base the footer text sits near.
type uiErrorTokens struct {
	Ink, Surface, Base string
}

// uiElevationToken is one allowed elevation recipe of one palette.
type uiElevationToken struct {
	Level              string
	X, Y, Blur, Spread float32
	Colour             string
}

// uiTokens is what a rule compares a tree against: the app's own tokens.
type uiTokens struct {
	// Sizes are the type sizes the theme allows, in DIPs.
	Sizes []float32
	// Colours are every colour the theme defines, light and dark, as
	// #RRGGBB or #RRGGBBAA.
	Colours []string
	// Light and Dark are the named tokens of each palette, so a key set in
	// one palette and missing in the other can be seen.
	Light map[string]string
	Dark  map[string]string
	// Motion is every transition duration the app uses, in milliseconds.
	Motion []float64
	// Scale is the text scale the trees were laid out at.
	Scale float64
	// States, Rings and Elevations are the shared state, focus and depth
	// tokens of each palette, keyed by "light" and "dark".
	States     map[string]uiStateTokens
	Rings      map[string]uiRingToken
	Elevations map[string][]uiElevationToken
	Errors     map[string]uiErrorTokens
}

// uiFinding is one failed check, in the report's shape:
// id . view . size . theme . node . measured value . threshold.
type uiFinding struct {
	Rule      string
	Severity  string
	View      string
	Size      string
	Theme     string
	Node      string
	Measured  string
	Threshold string
}

// uiRuleResult is what one run of the rules found.
type uiRuleResult struct {
	Findings []uiFinding
	// Unmeasured maps a rule id to the one line that says what is missing.
	Unmeasured map[string]string
}

// uiFocusStep is one stop of a focus walk: what got the keyboard focus and
// whether it painted a ring.
type uiFocusStep struct {
	Name       string
	Role       string
	Ring       bool
	RingColour string
	RingWidth  float32
	RingOffset float32
	Clipped    bool
}

// uiHoverStep is one control hovered and then pressed in a live probe.
// Rest, Hover and Press are "background|ink" for the control in each state.
type uiHoverStep struct {
	Name    string
	Role    string
	Rest    string
	Hover   string
	Press   string
	Hovered bool
	Pressed bool
	// Shift is the largest box move of any node between the rest frame and
	// the hover or press frame, in DIPs.
	Shift float32
}

// uiBarProbe is one scroll container hovered: did a bar appear, and was
// there anything to scroll.
type uiBarProbe struct {
	Name     string
	Shown    bool
	Overflow bool
}

// uiModalProbe is a dialog with a press sent to the window behind it.
type uiModalProbe struct {
	Name            string
	StillOpen       bool
	BehindUnchanged bool
}

// uiAckProbe is one committed action and what changed within 100ms.
type uiAckProbe struct {
	View    string
	Action  string
	Changed bool
}

// uiBusyProbe is a sync in flight: does anything show, and does a control
// that starts work go quiet.
type uiBusyProbe struct {
	Shown    bool
	Disabled bool
	What     string
	// Moved is true when the running sync trigger's pixels change over time:
	// the icon visibly turns instead of freezing on a static busy glyph.
	Moved bool
	// SecondPress is true when a press on the sync trigger while a pass runs
	// starts nothing: the trigger is quiet, whatever it reports about itself.
	SecondPress bool
}

// uiPersistProbe is a setting changed, the vault closed and opened again.
type uiPersistProbe struct {
	Key  string
	Set  string
	Read string
	OK   bool
}

// uiConfirmProbe is a destructive action: did it ask first, and is the item
// still there while it asks.
type uiConfirmProbe struct {
	Action     string
	Asked      bool
	StillThere bool
}

// uiMenuItem is one item of an open menu, hovered: whether it is disabled,
// and whether its pixels changed under the pointer.
type uiMenuItem struct {
	Name     string
	Disabled bool
	Changed  bool
}

// uiMenuProbe is a menu walked: its items, a menu whose anchor went away, and
// the same menu with a dialog opened over it.
type uiMenuProbe struct {
	View              string
	Items             []uiMenuItem
	AnchorGone        bool
	ClosedUnderDialog bool
	BehindUnchanged   bool
	EscapeCloses      bool
}

// uiHitProbe records each pixel across the minimum 20px target on both axes.
type uiHitProbe struct {
	View  string
	Key   string
	W, H  float32
	Hits  [20]bool
	HitsY [20]bool
}

// uiOutsideProbe is a destructive confirm with a press outside it, then an
// Escape: it stays open for the miss and closes for the key.
type uiOutsideProbe struct {
	Name    string
	Stayed  bool
	Escaped bool
}

// uiStackProbe is a second dialog asked for while one is open.
type uiStackProbe struct {
	First      string
	Second     string
	OneAtATime bool
}

// uiProbe is what the live pass saw in one view, one size, one theme: the
// focus walk, the hover and press walk, and the dialog, busy, persist and
// confirm probes.
type uiProbe struct {
	View, Size, Theme string
	Focus             []uiFocusStep
	FocusLost         bool
	Hover             []uiHoverStep
	Bars              []uiBarProbe
	Modal             *uiModalProbe
	Ack               *uiAckProbe
	Busy              *uiBusyProbe
	Persist           *uiPersistProbe
	Confirm           *uiConfirmProbe
	Stack             *uiStackProbe
	Outside           *uiOutsideProbe
	Menu              *uiMenuProbe
	Hit               *uiHitProbe
	Scroll            *uiScrollProbe
	Edge              *uiEdgeProbe
	Search            *uiSearchFocusProbe
}

// uiEdgeProbe is a note view scrolled short, at the top, mid-way and at the
// end in reading and writing modes: whether each edge fade shows, and whether
// that edge can scroll at all.
type uiEdgeProbe struct {
	Cases []uiEdgeCase
}

type uiEdgeCase struct {
	Theme, Mode, Position string
	Top, Bottom           bool
	CanTop, CanBottom     bool
}

// uiSearchFocusProbe is the search field's border at rest and after a click:
// the focused field must show the theme's focus edge, not only a caret.
type uiSearchFocusProbe struct {
	Rest, Focused string
}

// uiScrollProbe is the paged note list driven through one append: the preload
// window, the absence of a button or loading row, the top-row anchor and the
// scroll extent before and after the page arrives.
type uiScrollProbe struct {
	Early    bool
	NoButton bool
	Anchor   bool
	Extent   bool
}

// uiRule is one rule of uicheck-rules.md: its id, its severity and the
// number it fails on, in the file's own words.
type uiRule struct {
	ID       string
	Severity string
	Fails    string
}

// uiRuleWhy is the reason beside a rule that fires on something the design
// chose on purpose. It is printed in the report so the next person does not
// "fix" a decision.
var uiRuleWhy = map[string]string{
	"grid/4px":             "scoped to spacing tokens and borders: padding, gaps, line heights and border widths sit on the 4px grid; box x/y/w/h follow text metrics and auto layout.",
	"contrast/nontext":     "WCAG 1.4.11 covers controls and meaningful graphics: clickable controls, focus rings and icons are measured; separators and card edges on non-interactive surfaces are decoration.",
	"target/padding-bezel": "inline prose links are exempt (WCAG 2.5.8): padding would break the sentence; other controls keep an 8px bezel.",
}

// uiRules is every rule of uicheck-rules.md, in the file's order. The ids and
// severities are the file's; none is renamed or softened.
var uiRules = []uiRule{
	{"grid/4px", "E", "any padding, gap, line height or border off the grid"},
	{"grid/scale", "W", "a gap or padding outside the scale"},
	{"space/pad-scale", "E", "a padding side off the 4px scale"},
	{"space/padding-symmetry", "E", "1px or more difference"},
	{"space/inset-symmetry", "E", "top inset more than 4 DIP from the side inset, or leading text off the side inset"},
	{"space/surface-padding", "E", "a main surface's padding or rhythm recipe drifted from the audited table"},
	{"space/visible-inset", "E", "the true left and right edge gaps of visible content differ by more than 2px, or a reading column is not centered"},
	{"space/gutter-equal", "W", "more than 2px apart"},
	{"space/pane-inner", "E", "any pane differs from the others"},
	{"space/section-rhythm", "W", "two different values in one view"},
	{"space/row-height", "E", "any row differs by 1px or more, ignoring wrapped text"},
	{"space/control-height", "E", "a variant has two heights"},
	{"space/menu-spacing", "E", "a menu panel, heading, row, separator or palette row off the shared menu recipe"},

	{"align/column-edge", "E", "2px or more spread"},
	{"align/dialog-card", "E", "a card off the dialog content column"},
	{"align/card-field", "E", "a field off the card content column"},
	{"align/baseline", "W", "2px or more spread"},
	{"align/center", "E", "more than 1px off centre"},
	{"align/icon-text", "W", "more than 1px off (icon ink vs label cap ink)"},
	{"align/trailing", "E", "1px or more spread"},
	{"align/heading-body", "W", "any difference"},
	{"align/note-list-inset", "E", "search field, header controls, list rows/pills, footer dot or text off the shared inset; shortcut badge outside the field"},
	{"scroll/paged-no-button", "E", "a Load more button or loading row in the paged note list"},
	{"scroll/paged-live", "E", "the next page does not preload about two screens early, a button or loading row appears, the top row moves on append, or the extent shrinks"},
	{"scroll/edge-fade", "E", "a note edge fade shows at an edge that cannot scroll, or is missing when there is hidden content on that side"},
	{"space/rail-choice-inset", "E", "a rail chosen or hovered tint closer than 12 DIP to its edge or icon"},
	{"layout/settings-scroll-gutter", "E", "the settings form column lacks the reserved scrollbar gutter inside the scroll viewport"},
	{"layout/settings-scrollbar-clearance", "E", "the settings scrollbar overlaps form content or the fixed title or footer"},
	{"space/settings-inset", "E", "the settings dialog insets differ or its title, body and footer leave one spine"},
	{"border/settings-flat", "E", "a settings page paints a filled card inside the dialog"},
	{"state/settings-sidebar-flat", "E", "a chosen settings section paints a border or card instead of the flat rail tint"},
	{"layout/settings-fixed-footer", "E", "the settings title or actions scroll with the section page"},
	{"layout/settings-token-row", "E", "Copy and Regenerate do not share one row under the token field"},
	{"layout/settings-rows", "E", "a settings row lacks a one-line description or a right-aligned control"},
	{"border/nested-surface", "E", "a filled settings card inside the bordered dialog paints a second border"},
	{"border/single-boundary", "E", "a segmented control or inset card paints a second boundary or fill"},
	{"form/secret-placeholder", "E", "an empty secret or password field shows no placeholder"},
	{"form/input-inset", "E", "a single-line text field has different left and right padding"},
	{"layout/onboarding-visible", "E", "the welcome card is missing or off-window in a layout that shows it"},
	{"layout/rail-drawer", "E", "the narrow notebook drawer covers the top bar or leaves the window frame"},
	{"border/rail-section", "W", "a drawn 1 px divider between rail sections"},
	{"effect/control-face", "E", "a control paints a border line or lacks the soft face fill and shadow"},
	{"copy/settings-duplicate", "W", "the same helper copy or label repeats in one Settings page"},
	{"copy/settings-quiet", "W", "helper copy or redundant labels return in the Settings footer or General identity"},
	{"copy/tooltip-repeats", "W", "a tooltip repeats visible, untruncated text"},
	{"align/editor-meta-bar", "E", "meta bar off the title start, a pill off the shared recipe, bare text outside a pill, or metadata painted as a control pill"},
	{"align/conflict-status", "E", "the conflict status painted as a control, or off the title spine"},
	{"align/rail-labels", "E", "All notes, Conflicts and tag labels off one icon-column edge"},

	{"type/token-size", "E", "an ad-hoc size"},
	{"type/min-size", "E", "under 11"},
	{"type/line-height", "W", "either untrue"},
	{"type/truncate-not-clip", "E", "text is cut with no ellipsis, or ellipsis with no tooltip/label"},
	{"type/measure", "W", "any line longer"},
	{"type/wrap-height", "E", "text overflows the row"},
	{"type/heading-order", "W", "h1 to h3 with no h2"},

	{"contrast/text", "E", "below threshold"},
	{"contrast/span", "E", "below threshold"},
	{"contrast/placeholder", "E", "below threshold"},
	{"contrast/error-ink", "E", "error ink below 7:1 on its surface or the window base"},
	{"contrast/search-highlight", "E", "matched text below 4.5:1 on its highlight tint"},
	{"contrast/nontext", "E", "below threshold"},
	{"contrast/disabled-exempt", "I", "below 2.5:1"},
	{"color/token-only", "E", "a literal colour outside the theme file"},
	{"color/pure-black-white", "W", "found in a view"},
	{"color/theme-parity", "E", "a missing key"},
	{"color/state-distinct", "W", "two states paint the same pixels"},
	{"elevation/scale", "E", "a shadow outside the two-level theme scale or pure black"},
	{"state/hover-scale", "E", "hover contrast is not weaker than selected, or pressed is not darker than hover"},
	{"state/chosen-flat", "E", "a chosen or highlighted row stacks a second fill, paints a border or casts a shadow"},
	{"effect/surface-glass", "E", "a surface or shadowed panel is not painted with the shared glass, edge or shadow"},

	{"radius/scale", "W", "a radius outside the shared steps"},
	{"border/width", "W", "a border that is not 1 or 4 DIP"},
	{"target/macos-min", "E", "smaller"},
	{"target/tiny-gap", "W", "circles would overlap"},
	{"target/padding-bezel", "I", "less than 8px"},
	{"target/invisible-hit", "W", "hit region equals the drawing"},
	{"target/cursor", "E", "a dead-looking control is clickable"},

	{"layout/min-window", "E", "any of those"},
	{"layout/overlap", "E", "any intersection"},
	{"layout/spill", "E", "one does"},
	{"layout/edge", "W", "a sliver of background shows"},
	{"layout/scrollbar", "W", "it appears with nothing to scroll"},
	{"layout/overflow-cue", "E", "sideways overflow with no visible bar"},
	{"layout/empty-state", "W", "a blank area"},
	{"layout/long-text", "E", "any break"},
	{"layout/text-scale", "W", "it does"},
	{"layout/shadow-clip", "E", "a shadow reaches outside its clipping ancestor or the window"},
	{"layout/conflict-preview", "E", "a side-by-side preview box under 200 DIPs"},
	{"layout/toast-clearance", "E", "a toast covers a control"},

	{"state/interactive-full", "E", "any missing"},
	{"state/focus-visible", "E", "focus paints nothing"},
	{"state/focus-ring", "E", "a focus ring differs from the shared theme ring"},
	{"state/search-focus-edge", "E", "the search field keeps its rest border when focused"},
	{"state/dialog-modal", "E", "any leaks through"},
	{"state/dialog-stack", "W", "one can"},
	{"state/confirm-destructive", "E", "it does not"},
	{"state/confirm-outside", "E", "a miss answers it"},
	{"target/hit-area", "E", "a hit region under 20px in either direction"},
	{"state/busy-fighters", "E", "a control that starts a second sync stays live"},
	{"state/menu-item", "E", "any missing or a dead item that looks live"},
	{"state/menu-anchor", "E", "it stays"},
	{"state/menu-dialog", "E", "it stays or answers the wrong one"},
	{"state/busy", "W", "nothing changes or the running sync icon stays still"},
	{"state/error-place", "W", "footer only"},
	{"state/error-details", "E", "the footer lacks Details, or the dialog lacks the cause or the next action"},
	{"state/confirm-permanence", "E", "the dialog omits that deletion is permanent or that attachments go too"},
	{"state/persist", "E", "it resets"},

	{"motion/no-shift", "W", "layout jumps"},
	{"motion/first-paint", "W", "blank frame"},
	{"motion/duration", "I", "outside"},
	{"feedback/action-ack", "W", "nothing changes"},

	{"copy/sentence-case", "W", "Title Case or ALL CAPS"},
	{"copy/plural", "E", "a placeholder or plural after one"},
	{"copy/verb-consistent", "E", "two verbs for one action"},
	{"copy/no-truncated-button", "E", "a button label is cut"},
	{"copy/jargon", "I", "a developer word appears"},
	{"copy/key-hint", "W", "the other one shows"},
}

// uiSeverityRank sorts the report: E first, then W, then I.
func uiSeverityRank(sev string) int {
	switch sev {
	case "E":
		return 0
	case "W":
		return 1
	}
	return 2
}
