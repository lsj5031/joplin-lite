//go:build uicheck

package main

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/lsj5031/joplin-lite/service"
)

func TestDebugDeterminism(t *testing.T) {
	build := func(name string) []string {
		var st uiState
		for _, s := range uiStates {
			if s.name == name {
				st = s
			}
		}
		app, db := openNativeTestApp(t)
		defer func() { _ = db.Close() }()
		svc := service.New(db)
		tt := ui.NewTesterWith(app.view, 1280, 800, ui.TesterOptions{Now: time.Date(2026, 12, 14, 10, 30, 0, 0, time.Local)})
		st.build(t, app, svc, tt)
		uiStableNotes(app)
		tt.Frame()
		tt.Advance(240 * time.Millisecond)
		tt.Frame()
		var out []string
		for _, n := range uiNodes(t, tt) {
			out = append(out, fmt.Sprintf("%s|%s|%v|%v", n.Key, n.Text, n.Pad, n.W))
		}
		sort.Strings(out)
		return out
	}
	for _, name := range []string{"first-paint", "quick-tour-4"} {
		a, b := build(name), build(name)
		n := 0
		for i := 0; i < len(a) && i < len(b); i++ {
			if a[i] != b[i] {
				if n < 4 {
					t.Logf("%s differs: %q vs %q", name, a[i], b[i])
				}
				n++
			}
		}
		t.Logf("%s: %d nodes, %d differ", name, len(a), n)
	}
}
