package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
	"github.com/lsj5031/joplin-lite/service"
)

func TestDecodedImageCacheEvictsLeastRecentlyUsed(t *testing.T) {
	cache := newDecodedImageCache()
	// A 1×1 bitmap decodes to 4 bytes, so a 12-byte budget holds three.
	cache.maxBytes = 12
	small := func() ui.ImageSource {
		src, err := ui.DecodeBitmap(noisyPNG(t, 1, 1, 1))
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	put := func(key string) {
		t.Helper()
		cache.put(key, small())
		if _, ok := cache.get(key); !ok {
			t.Fatalf("put %s then get: not found", key)
		}
	}

	put("a")
	put("b")
	put("c")
	// Touch a so b becomes the least recently used.
	if _, ok := cache.get("a"); !ok {
		t.Fatal("a missing")
	}
	put("d")
	for _, key := range []string{"a", "c", "d"} {
		if _, ok := cache.get(key); !ok {
			t.Fatalf("%s was evicted while inside the budget", key)
		}
	}
	if _, ok := cache.get("b"); ok {
		t.Fatal("b survived eviction though it was least recently used")
	}
	if cache.bytes > cache.maxBytes {
		t.Fatalf("cache holds %d bytes over the %d budget", cache.bytes, cache.maxBytes)
	}
}

func TestDecodedImageCacheSkipsOversizedImages(t *testing.T) {
	cache := newDecodedImageCache()
	cache.maxBytes = 4
	src, err := ui.DecodeBitmap(noisyPNG(t, 8, 8, 2)) // 256 decoded bytes
	if err != nil {
		t.Fatal(err)
	}
	cache.put("big", src)
	if _, ok := cache.get("big"); ok {
		t.Fatal("an image larger than the whole budget was cached")
	}
}

func TestNativeImageCacheReusesDecodedImages(t *testing.T) {
	registerFonts()
	db, err := store.Open(filepath.Join(t.TempDir(), "vault"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer db.Close()
	svc := service.New(db)

	// One small image so the test stays fast; the cache behavior is what
	// matters, not the decode cost.
	id := "cccccccccccccccccccccccccccccccc"
	if err := db.CreateResource(&models.Resource{ID: id, Mime: "image/png", FileExtension: "png"}); err != nil {
		t.Fatal(err)
	}
	imageColor := color.RGBA{R: 182, G: 3, B: 94, A: 255}
	_, data, err := decodeImageDataURL(imageDataURL(t, imageColor))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SaveResourceFile(id, data); err != nil {
		t.Fatal(err)
	}
	note := &models.Note{Title: "Picture note", Body: "![shot](:/" + id + ")"}
	if err := svc.CreateNote(note); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	other := &models.Note{Title: "Plain note", Body: "just text"}
	if err := svc.CreateNote(other); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}

	app := newNativeApp(db)
	app.showNote(other.ID)
	tt := ui.NewTester(app.view, 1280, 800)
	tt.Frame()
	app.reloadNotes()
	tt.Frame()

	awaitImage := func(wantHits, wantMisses int64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			tt.Frame()
			hits, misses := app.imageCache.stats()
			// A loading placeholder has the same accessible name. Its pixels
			// differ from the solid color in this PNG.
			if hits == wantHits && misses == wantMisses && countColor(tt.Image(), imageColor) > 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("image did not paint: hits=%d misses=%d, want %d and %d", hits, misses, wantHits, wantMisses)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}

	app.showNote(note.ID)
	awaitImage(0, 1)

	// Flip away and back: the decoded image must be reused, not decoded again.
	app.showNote(other.ID)
	tt.Frame()
	app.showNote(note.ID)
	awaitImage(1, 1)

	// A sync that replaces the image bumps blob_updated_time, which is part
	// of the cache key, so the new picture decodes instead of showing the old.
	resource, err := db.GetResource(id)
	if err != nil || resource == nil {
		t.Fatalf("GetResource: %v", err)
	}
	resource.BlobUpdatedTime = resource.BlobUpdatedTime + 1000
	if err := db.UpsertResource(resource); err != nil {
		t.Fatalf("UpsertResource: %v", err)
	}
	app.showNote(other.ID)
	tt.Frame()
	app.showNote(note.ID)
	awaitImage(1, 2)

	// The blob can arrive after its metadata, or disappear independently.
	if err := db.SaveResourceFile(id, noisyPNG(t, 20, 10, 4)); err != nil {
		t.Fatal(err)
	}
	src, err := app.md.LoadImage(":/" + id)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := ui.ImageSize(src); w != 20 || h != 10 {
		t.Fatalf("after blob replacement got %gx%g, want 20x10", w, h)
	}
	if err := os.Remove(db.GetResourceFile(id)); err != nil {
		t.Fatal(err)
	}
	if _, err := app.md.LoadImage(":/" + id); !os.IsNotExist(err) {
		t.Fatalf("after blob removal got %v, want file missing", err)
	}
}

func TestNativeImageCacheInlineRetention(t *testing.T) {
	app, _ := openNativeTestApp(t)
	load := func(ref string) ui.ImageSource {
		t.Helper()
		src, err := app.md.LoadImage(ref)
		if err != nil {
			t.Fatal(err)
		}
		return src
	}
	ref := imageDataURL(t, color.White)
	if load(ref) != load(ref) {
		t.Fatal("reopening the same inline bitmap decoded it twice")
	}
	for key := range app.imageCache.entries {
		if len(key) >= len(ref) {
			t.Fatal("cache retained the inline image URL as its key")
		}
	}
	svg := svgDataURL(t, color.RGBA{R: 255, A: 255})
	if load(svg) == load(svg) {
		t.Fatal("cache retained a vector image with unknown memory cost")
	}
	if _, err := app.md.LoadImage("data:image/png;base64,?"); err == nil {
		t.Fatal("invalid inline image loaded")
	}
}

func TestDecodedImageCacheReleasesEncodedData(t *testing.T) {
	data := noisyPNG(t, 1, 1, 1)
	input := weak.Make(&data[0])
	src, err := decodeImageData(data, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	cache := newDecodedImageCache()
	for i := range maxDecodedImageEntries + 1 {
		cache.put(fmt.Sprint(i), src)
	}
	if len(cache.entries) != maxDecodedImageEntries {
		t.Fatalf("cache retained %d entries", len(cache.entries))
	}
	runtime.GC()
	if input.Value() != nil {
		t.Fatal("cached bitmap retained the encoded PNG")
	}
	runtime.KeepAlive(cache)
}
