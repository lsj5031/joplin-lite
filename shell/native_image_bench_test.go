package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
	"github.com/lsj5031/joplin-lite/service"
)

// noisyPNG encodes a w×h picture of pseudo-random pixels. Real screenshots and
// photos compress badly, so the fixture's file size and decode cost match a
// real attachment rather than a flat swatch, which would deflate both.
func noisyPNG(tb testing.TB, w, h int, seed uint32) []byte {
	tb.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, w, h))
	state := seed
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			state = state*1664525 + 1013904223
			picture.SetRGBA(x, y, color.RGBA{uint8(state >> 24), uint8(state >> 16), uint8(state >> 8), 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture); err != nil {
		tb.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

// seedImageNotes writes two notes that each embed n distinct resource images,
// the shape of a note built from screenshots. Returns the two note IDs.
func seedImageNotes(b *testing.B, db *store.DB, svc *service.Service, n int) (string, string) {
	b.Helper()
	ids := make([]string, 0, 2)
	for note := 0; note < 2; note++ {
		var body bytes.Buffer
		for i := 0; i < n; i++ {
			id := append(bytes.Repeat([]byte{'a' + byte(note)}, 16), bytes.Repeat([]byte{'0' + byte(i)}, 16)...)
			data := noisyPNG(b, 1600, 1200, uint32(1+note*100+i))
			resource := &models.Resource{ID: string(id), Mime: "image/png", FileExtension: "png"}
			if err := db.CreateResource(resource); err != nil {
				b.Fatalf("CreateResource: %v", err)
			}
			if err := db.SaveResourceFile(resource.ID, data); err != nil {
				b.Fatalf("SaveResourceFile: %v", err)
			}
			body.WriteString("![shot " + string(rune('A'+i)) + "](:/" + resource.ID + ")\n\n")
		}
		note := &models.Note{Title: "Shots " + string(rune('A'+note)), Body: body.String()}
		if err := svc.CreateNote(note); err != nil {
			b.Fatalf("CreateNote: %v", err)
		}
		ids = append(ids, note.ID)
	}
	return ids[0], ids[1]
}

var debugLoads = os.Getenv("DEBUG_LOADS") != ""

// imageLoadTracker wraps the app's LoadImage and counts what the preview asks
// it to load: how many calls, how many bytes behind them, and the wall time
// spent inside. With the decoded-image cache a call still happens per image
// per note open, but a hit returns without reading or decoding, which the
// inside time shows.
type imageLoadTracker struct {
	mu     sync.Mutex
	loads  int
	bytes  int64
	inside time.Duration
	inner  func(ref string) (ui.ImageSource, error)
	db     *store.DB
}

// fileSize resolves the file behind a preview image reference: a Joplin
// resource reference names a resource, anything else is not a file.
func (t *imageLoadTracker) fileSize(ref string) int64 {
	id, ok := strings.CutPrefix(ref, ":/")
	if !ok || len(id) != 32 {
		return 0
	}
	if info, err := os.Stat(t.db.GetResourceFile(id)); err == nil {
		return info.Size()
	}
	return 0
}

func (t *imageLoadTracker) load(ref string) (ui.ImageSource, error) {
	start := time.Now()
	src, err := t.inner(ref)
	elapsed := time.Since(start)
	size := t.fileSize(ref)
	t.mu.Lock()
	t.loads++
	t.bytes += size
	t.inside += elapsed
	t.mu.Unlock()
	if debugLoads {
		println("load", ref[len(ref)-4:], elapsed.Round(time.Millisecond).String())
	}
	return src, err
}

func (t *imageLoadTracker) snapshot() (loads int, bytes int64, inside time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.loads, t.bytes, t.inside
}

// awaitLoaded pumps frames until the preview has started every load it is
// going to start for the open note. A cached image completes at once; an
// uncached one finishes when its decode returns.
func (t *imageLoadTracker) awaitLoaded(b *testing.B, tt *ui.Tester, app *nativeApp, target int) {
	b.Helper()
	deadline := time.Now().Add(30 * time.Second)
	nextLog := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if loads, _, _ := t.snapshot(); loads >= target {
			return
		}
		if time.Now().After(deadline) {
			loads, _, _ := t.snapshot()
			b.Fatalf("preview made %d of %d image loads within the deadline (chunks=%d ready=%v)",
				loads, target, len(app.previewChunks), app.previewReady)
		}
		if debugLoads && time.Now().After(nextLog) {
			nextLog = time.Now().Add(5 * time.Second)
			loads, _, _ := t.snapshot()
			println("progress loads=", loads, " target=", target)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// BenchmarkNativeImageReopen measures what a user pays to flip between two
// notes that each embed screenshots. Each iteration sits on note B, opens A,
// opens B again, then reopens A — the reopen is the flip a user feels when
// stepping back through history. ms-loadsum shows the decode work the loads
// cost: with the decoded-image cache a reopen's loads are all cache hits.
func BenchmarkNativeImageReopen(b *testing.B) {
	registerFonts()
	db, err := store.Open(filepath.Join(b.TempDir(), "vault"))
	if err != nil {
		b.Fatalf("store.Open: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })
	const imagesPerNote = 8
	svc := service.New(db)
	noteA, noteB := seedImageNotes(b, db, svc, imagesPerNote)

	app := newNativeApp(db)
	// NO_IMAGE_CACHE=1 measures the old behavior with the same binary: a zero
	// budget makes every put reject, so every open re-reads and re-decodes.
	wantHits, wantMisses := int64(imagesPerNote), int64(0)
	if os.Getenv("NO_IMAGE_CACHE") != "" {
		wantHits, wantMisses = 0, imagesPerNote
		app.imageCache.maxBytes = 0
	}

	tracker := &imageLoadTracker{inner: app.md.LoadImage, db: db}
	app.md.LoadImage = tracker.load
	app.showNote(noteB)
	tt := ui.NewTester(app.view, 1280, 800)
	tracker.awaitLoaded(b, tt, app, imagesPerNote)

	// openNote returns the wall time of one note open plus the image loads it
	// caused. showNote early-returns for the already-open note, so a call for
	// the current note reports zeros instead of waiting for loads that will
	// never start.
	openNote := func(id string) (wall time.Duration, loads int, bytes int64, inside time.Duration) {
		if app.note != nil && app.note.ID == id {
			return 0, 0, 0, 0
		}
		startLoads, startBytes, startInside := tracker.snapshot()
		start := time.Now()
		app.showNote(id)
		tracker.awaitLoaded(b, tt, app, startLoads+imagesPerNote)
		wall = time.Since(start)
		endLoads, endBytes, endInside := tracker.snapshot()
		return wall, endLoads - startLoads, endBytes - startBytes, endInside - startInside
	}

	// Warm the cache so every measured open is steady state, not the first
	// decode the process ever does.
	openNote(noteA)
	openNote(noteB)

	totals := make(map[string]float64)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		openNote(noteB) // position away from A so both measured opens are real
		_, before := app.imageCache.stats()
		openWall, openLoads, openBytes, openInside := openNote(noteA)
		_, openMisses := app.imageCache.stats()
		openNote(noteB)
		midHits, midMisses := app.imageCache.stats()
		reopenWall, reopenLoads, reopenBytes, reopenInside := openNote(noteA)
		reopenHits, reopenMisses := app.imageCache.stats()
		hits, misses := reopenHits-midHits, reopenMisses-midMisses
		if hits != wantHits || misses != wantMisses {
			b.Fatalf("warm reopen: got %d hits and %d misses, want %d and %d", hits, misses, wantHits, wantMisses)
		}
		totals["hits-reopen/op"] += float64(hits)
		totals["misses-open/op"] += float64(openMisses - before)
		totals["loads-open/op"] += float64(openLoads)
		totals["MB-behind-open/op"] += float64(openBytes) / 1e6
		totals["ms-open/op"] += openWall.Seconds() * 1e3
		totals["ms-loadsum-open/op"] += openInside.Seconds() * 1e3
		totals["misses-reopen/op"] += float64(reopenMisses - midMisses)
		totals["loads-reopen/op"] += float64(reopenLoads)
		totals["MB-behind-reopen/op"] += float64(reopenBytes) / 1e6
		totals["ms-reopen/op"] += reopenWall.Seconds() * 1e3
		totals["ms-loadsum-reopen/op"] += reopenInside.Seconds() * 1e3
	}
	b.StopTimer()
	for name, total := range totals {
		b.ReportMetric(total/float64(b.N), name)
	}
}
