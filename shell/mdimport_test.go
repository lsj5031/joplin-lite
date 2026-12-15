package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lsj5031/joplin-lite/service"
)

// TestMarkdownImportDialogReportsTheCounts covers the result dialog: the
// counts, what was read, the skipped file names, and Close.
func TestMarkdownImportDialogReportsTheCounts(t *testing.T) {
	app, db := openNativeTestApp(t)
	root := filepath.Join(t.TempDir(), "Vault")
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("One.md", "# One\n\nbody\n")
	write("Sub/Two.md", "---\ntitle: Two\n---\n\nbody\n")

	svc := service.New(db)
	res, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("ImportMarkdownFolder: %v", err)
	}
	if res.Skipped != 0 {
		t.Fatalf("first import skipped %d", res.Skipped)
	}
	// A second run lands in the same notebooks and skips both notes.
	again, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("second ImportMarkdownFolder: %v", err)
	}
	app.mdImportResult = again
	app.mdImportOpen = true

	tt := ui.NewTester(app.view, 1280, 800)
	tt.SetTitleBar(ui.TitleBar{Height: 44, Left: 76})
	tt.Frame()
	if !tt.HasText("Import finished") || !tt.HasText("Imported 0 notes into 2 notebooks, skipped 2.") {
		t.Fatalf("result dialog does not report the counts; texts = %v", tt.Texts())
	}
	if !tt.HasText("Markdown files were read. Linked images and files found in the folder were copied into the vault; links to files that were not found were left as they are.") {
		t.Fatalf("result dialog does not say what was read; texts = %v", tt.Texts())
	}
	if !tt.HasText("Skipped: One.md, Two.md") {
		t.Fatalf("result dialog does not list the skipped files; texts = %v", tt.Texts())
	}

	if err := tt.Click("Close"); err != nil {
		t.Fatalf("click Close: %v", err)
	}
	tt.Frame()
	if app.mdImportOpen {
		t.Fatal("Close left the result dialog open")
	}
}
