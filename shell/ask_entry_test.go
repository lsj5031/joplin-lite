package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The palette is a keyboard path to Ask like every other primary action.
func TestCommandPaletteOffersAsk(t *testing.T) {
	app, _ := openNativeTestApp(t)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Key(ui.Cmd, ui.KeyP)
	tt.Frame()
	if !app.paletteOpen {
		t.Fatal("palette did not open")
	}
	tt.Type("Ask Across")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.ask.open {
		t.Fatalf("palette did not open Ask: %v", tt.Texts())
	}
}

// A narrow window shows Ask alone, so the sync state keeps its own line below.
func TestNarrowAskKeepsSyncVisible(t *testing.T) {
	app, _ := openNativeTestApp(t)
	app.ask.open = true
	tt := ui.NewTester(app.view, 900, 600)
	tt.Frame()
	if !app.narrow {
		t.Fatal("fixture is not narrow")
	}
	if !tt.HasText("Local only") {
		t.Fatalf("sync state is hidden under Ask: %v", tt.Texts())
	}
}
