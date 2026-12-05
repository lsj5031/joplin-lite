package main

import (
	"image"
	"image/draw"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// pdfRenderer lays out the first page of a PDF attachment for the preview.
// The WebAssembly PDFium runtime starts with the first page, on the preview's
// own loading goroutine, so a note without PDFs never pays for it.
type pdfRenderer struct {
	once sync.Once
	pool pdfium.Pool
	err  error
	mu   sync.Mutex // one page at a time: the pool holds one worker
}

// The page renders at twice the reading measure, like a screenshot, and fits the
// texture limit of the supported GPUs.
const (
	pdfPageWidth  = 1400
	pdfPageHeight = 8192
)

// page renders page 1 of the PDF that f holds. PDFium paints no page
// background, so the page goes on white and its text reads in the dark
// appearance too.
func (r *pdfRenderer) page(f *os.File, size int64) (*ui.Bitmap, error) {
	r.once.Do(func() {
		// Keep the initialized worker: every page reuses the same module.
		r.pool, r.err = webassembly.Init(webassembly.Config{MaxIdle: 1, MaxTotal: 1, ReuseWorkers: true})
	})
	if r.err != nil {
		return nil, r.err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	inst, err := r.pool.GetInstance(time.Minute)
	if err != nil {
		return nil, err
	}
	defer inst.Close()
	doc, err := inst.OpenDocument(&requests.OpenDocument{FileReader: f, FileReaderSize: size})
	if err != nil {
		return nil, err
	}
	defer inst.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})
	rendered, err := inst.RenderPageInPixels(&requests.RenderPageInPixels{
		Page:        requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: 0}},
		Width:       pdfPageWidth,
		Height:      pdfPageHeight,
		RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_LCD_TEXT,
	})
	if err != nil {
		return nil, err
	}
	defer rendered.Cleanup()
	bounds := rendered.Result.RenderedImage.Bounds()
	page := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(page, page.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(page, page.Bounds(), rendered.Result.RenderedImage, bounds.Min, draw.Over)
	return ui.NewBitmap(page), nil
}

// isPDFResource reports whether a resource is a PDF, which the vault records by
// MIME type and often only by file extension.
func isPDFResource(r *models.Resource) bool {
	return strings.EqualFold(r.Mime, "application/pdf") || strings.EqualFold(r.FileExtension, "pdf")
}
