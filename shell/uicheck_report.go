//go:build uicheck

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

// uiDiffs records the pixel differences against the accepted baseline, one
// line per image that changed.
var uiDiffs []string

func writePNG(path string, img *image.RGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// uiDiff compares one image with the accepted baseline. --update accepts the
// image as the baseline; the first run of a state accepts it too, so a new
// state does not report every pixel as a change.
func uiDiff(dir, size, theme, state string, img *image.RGBA, update bool) error {
	rel := filepath.Join(size, theme, state+".png")
	base := filepath.Join(dir, "baseline", rel)
	if update {
		return writePNG(base, img)
	}
	f, err := os.Open(base)
	if os.IsNotExist(err) {
		return writePNG(base, img)
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	old, err := png.Decode(f)
	if err != nil {
		return err
	}
	b := img.Bounds()
	if old.Bounds() != b {
		uiDiffs = append(uiDiffs, fmt.Sprintf("%s: size changed from %v to %v", rel, old.Bounds(), b))
		return nil
	}
	diff := image.NewRGBA(b)
	changed := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i := img.PixOffset(x, y)
			o := old.At(x, y)
			or, og, ob, oa := o.RGBA()
			if img.Pix[i] != uint8(or>>8) || img.Pix[i+1] != uint8(og>>8) ||
				img.Pix[i+2] != uint8(ob>>8) || img.Pix[i+3] != uint8(oa>>8) {
				changed++
				diff.Set(x, y, color.RGBA{R: 220, G: 40, B: 40, A: 255})
				continue
			}
			diff.Set(x, y, color.RGBA{R: 245, G: 245, B: 245, A: 255})
		}
	}
	if changed == 0 {
		return nil
	}
	uiDiffs = append(uiDiffs, fmt.Sprintf("%s: %d pixels changed", rel, changed))
	return writePNG(filepath.Join(dir, "diff", rel), diff)
}

// writeSheets composes one contact sheet per size: every state at that size,
// light and dark side by side, scaled down for an eye.
func writeSheets(dir string, stateNames []string, sizes []struct {
	name string
	w, h int
}, themes []string) error {
	const cellW = 320
	const gap = 8
	for _, size := range sizes {
		type cell struct {
			img *image.RGBA
		}
		rows := make([][]*image.RGBA, 0, len(stateNames))
		cellH := 0
		for _, name := range stateNames {
			var row []*image.RGBA
			for _, theme := range themes {
				f, err := os.Open(filepath.Join(dir, size.name, theme, name+".png"))
				if err != nil {
					return err
				}
				src, err := png.Decode(f)
				_ = f.Close()
				if err != nil {
					return err
				}
				h := int(float64(src.Bounds().Dy()) * cellW / float64(src.Bounds().Dx()))
				dst := image.NewRGBA(image.Rect(0, 0, cellW, h))
				draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
				row = append(row, dst)
				if h > cellH {
					cellH = h
				}
			}
			rows = append(rows, row)
		}
		width := len(themes)*cellW + (len(themes)+1)*gap
		height := len(rows)*cellH + (len(rows)+1)*gap
		sheet := image.NewRGBA(image.Rect(0, 0, width, height))
		for i := range sheet.Pix {
			sheet.Pix[i] = 255
		}
		for r, row := range rows {
			for c, img := range row {
				x := gap + c*(cellW+gap)
				y := gap + r*(cellH+gap)
				draw.Draw(sheet, image.Rect(x, y, x+cellW, y+img.Bounds().Dy()), img, image.Point{}, draw.Over)
			}
		}
		if err := writePNG(filepath.Join(dir, "sheet-"+size.name+".png"), sheet); err != nil {
			return err
		}
	}
	return nil
}

// writeUIReport writes report.md and summary.txt: every failure as
// id . view . size . theme . node . measured value . threshold, sorted by
// severity, with a count per rule and the rules that could not be measured.
func writeUIReport(dir string, trees []uiTree, tokens uiTokens, probes []uiProbe, result uiRuleResult, fast bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	counts := map[string]int{}
	perRule := map[string]int{}
	for _, f := range result.Findings {
		counts[f.Severity]++
		perRule[f.Rule]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# UI check report\n\n")
	fmt.Fprintf(&b, "Generated %s by `bash shell/uicheck.sh`%s.\n\n",
		time.Now().Format("2006-01-02 15:04"), map[bool]string{true: " --fast", false: ""}[fast])
	fmt.Fprintf(&b, "%d trees: %d states x 3 sizes x 2 themes.\n\n", len(trees), len(trees)/6)
	fmt.Fprintf(&b, "**E %d · W %d · I %d · unmeasured %d**\n\n",
		counts["E"], counts["W"], counts["I"], len(result.Unmeasured))

	fmt.Fprintf(&b, "## Count per rule\n\n")
	fmt.Fprintf(&b, "| rule | sev | fails | status | why |\n|---|---|---|---|---|\n")
	for _, r := range uiRules {
		status := "measured"
		if reason, ok := result.Unmeasured[r.ID]; ok {
			status = "unmeasured: " + reason
		}
		fmt.Fprintf(&b, "| `%s` | %s | %d | %s | %s |\n", r.ID, r.Severity, perRule[r.ID], status, uiRuleWhy[r.ID])
	}
	fmt.Fprintf(&b, "\n")

	fmt.Fprintf(&b, "## Failures\n\n")
	fmt.Fprintf(&b, "`id . view . size . theme . node . measured value . threshold`\n\n")
	findings := append([]uiFinding(nil), result.Findings...)
	sort.SliceStable(findings, func(i, j int) bool {
		a, c := findings[i], findings[j]
		if a.Severity != c.Severity {
			return uiSeverityRank(a.Severity) < uiSeverityRank(c.Severity)
		}
		if a.Rule != c.Rule {
			return a.Rule < c.Rule
		}
		if a.View != c.View {
			return a.View < c.View
		}
		if a.Size != c.Size {
			return a.Size < c.Size
		}
		if a.Theme != c.Theme {
			return a.Theme < c.Theme
		}
		return a.Node < c.Node
	})
	for _, f := range findings {
		fmt.Fprintf(&b, "- `%s` . %s . %s . %s . %s . %s . %s\n",
			f.Rule, f.View, f.Size, f.Theme, f.Node, f.Measured, f.Threshold)
	}
	if len(findings) == 0 {
		fmt.Fprintf(&b, "- none\n")
	}
	fmt.Fprintf(&b, "\n")

	writeUILiveSection(&b, probes)

	fmt.Fprintf(&b, "## Unmeasured\n\n")
	if len(result.Unmeasured) == 0 {
		fmt.Fprintf(&b, "- none\n")
	} else {
		ids := make([]string, 0, len(result.Unmeasured))
		for id := range result.Unmeasured {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			fmt.Fprintf(&b, "- `%s` — %s\n", id, result.Unmeasured[id])
		}
	}
	fmt.Fprintf(&b, "\n")

	if !fast {
		fmt.Fprintf(&b, "## Pixel differences against the baseline\n\n")
		if len(uiDiffs) == 0 {
			fmt.Fprintf(&b, "- none\n")
		} else {
			for _, d := range uiDiffs {
				fmt.Fprintf(&b, "- %s\n", d)
			}
		}
		fmt.Fprintf(&b, "\nImages: `tmp/uicheck/<size>/<theme>/<state>.png`, contact sheets: `tmp/uicheck/sheet-<size>.png`, diffs: `tmp/uicheck/diff/`.\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte(b.String()), 0o644); err != nil {
		return err
	}
	summary := fmt.Sprintf("E=%d W=%d I=%d unmeasured=%d trees=%d\n",
		counts["E"], counts["W"], counts["I"], len(result.Unmeasured), len(trees))
	return os.WriteFile(filepath.Join(dir, "summary.txt"), []byte(summary), 0o644)
}

// writeUILiveSection lists what the live pass drove, so a rule that found
// nothing can be told from a rule that probed nothing.
func writeUILiveSection(b *strings.Builder, probes []uiProbe) {
	fmt.Fprintf(b, "## Live pass\n\n")
	if len(probes) == 0 {
		fmt.Fprintf(b, "- not run (--fast)\n\n")
		return
	}
	stops, controls, hovered, pressed, bars, barShown, dialogs, open, ack, ackChanged := 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	busy, persist, stack, confirm := 0, 0, 0, 0
	for _, p := range probes {
		stops += len(p.Focus)
		for _, h := range p.Hover {
			controls++
			if h.Hovered {
				hovered++
			}
			if h.Pressed {
				pressed++
			}
		}
		for _, br := range p.Bars {
			bars++
			if br.Shown {
				barShown++
			}
		}
		if p.Modal != nil {
			dialogs++
			if p.Modal.StillOpen {
				open++
			}
		}
		if p.Ack != nil {
			ack++
			if p.Ack.Changed {
				ackChanged++
			}
		}
		if p.Busy != nil {
			busy++
		}
		if p.Persist != nil {
			persist++
		}
		if p.Stack != nil {
			stack++
		}
		if p.Confirm != nil {
			confirm++
		}
	}
	fmt.Fprintf(b, "- %d probes: every state x 2 themes at 1280x800, plus the sync, restart and stack probes\n", len(probes))
	fmt.Fprintf(b, "- focus walk: %d Tab stops recorded\n", stops)
	fmt.Fprintf(b, "- hover and press walk: %d controls, %d showed hover, %d showed press\n", controls, hovered, pressed)
	fmt.Fprintf(b, "- scroll areas hovered: %d, a bar appeared on %d\n", bars, barShown)
	fmt.Fprintf(b, "- dialogs probed with a press behind: %d, still open after: %d\n", dialogs, open)
	fmt.Fprintf(b, "- action acks: %d actions, %d changed within 100ms\n", ack, ackChanged)
	fmt.Fprintf(b, "- slow backend probes: %d, restart probes: %d, dialog-stack probes: %d, confirm probes: %d\n\n", busy, persist, stack, confirm)
}
