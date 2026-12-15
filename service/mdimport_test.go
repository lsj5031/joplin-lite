package service

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// writeTree creates the files of a test folder.
func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
}

// TestImportMarkdownFolder covers the shape of a folder import: the folder and
// its subfolders become notebooks, the heading and front matter are read, and
// tags are applied.
func TestImportMarkdownFolder(t *testing.T) {
	db, svc := newTestStore(t)
	root := filepath.Join(t.TempDir(), "Vault")
	writeTree(t, root, map[string]string{
		"One.md":              "# One\n\nFirst body.\n",
		"Two.markdown":        "Plain text only.\n",
		"image.png":           "not markdown",
		"Sub/Three.md":        "---\ntitle: Three\ntags: alpha, beta\ncreated: 2023-05-06T07:08:09Z\n---\n\nThird body.\n",
		"Sub/Deep/Four.md":    "Fourth body.\n",
		".hidden/Secret.md":   "# Secret\n",
		".obsidian/Places.md": "# Places\n",
		"node_modules/X.md":   "# Module\n",
	})

	steps := 0
	res, err := svc.ImportMarkdownFolder(root, func(done, total int, name string) {
		steps++
		if done > total {
			t.Errorf("progress %d of %d", done, total)
		}
	})
	if err != nil {
		t.Fatalf("ImportMarkdownFolder: %v", err)
	}
	if res.Notes != 4 || res.Folders != 3 || res.Skipped != 0 {
		t.Fatalf("result = %+v, want 4 notes, 3 folders, 0 skipped", res)
	}
	if res.Summary() != "Imported 4 notes into 3 notebooks, skipped 0." {
		t.Fatalf("summary = %q", res.Summary())
	}
	if steps != 4 {
		t.Fatalf("progress steps = %d, want 4", steps)
	}

	roots, _, err := db.ListFolders("title", "ASC", 100, 0)
	if err != nil {
		t.Fatalf("ListFolders: %v", err)
	}
	byTitle := map[string]*models.Folder{}
	for _, f := range roots {
		byTitle[f.Title] = f
	}
	vault, sub, deep := byTitle["Vault"], byTitle["Sub"], byTitle["Deep"]
	if vault == nil || sub == nil || deep == nil {
		t.Fatalf("folders = %v", byTitle)
	}
	if vault.ParentID != "" || sub.ParentID != vault.ID || deep.ParentID != sub.ID {
		t.Fatalf("tree = vault:%q sub:%q deep:%q", vault.ParentID, sub.ParentID, deep.ParentID)
	}
	if byTitle[".hidden"] != nil || byTitle[".obsidian"] != nil || byTitle["node_modules"] != nil {
		t.Fatalf("skipped folder was imported: %v", byTitle)
	}

	// The heading became the title and left the body; the file name titled the
	// note with no heading.
	one, err := noteByTitle(svc, vault.ID, "One")
	if err != nil || one == nil {
		t.Fatalf("One: %v (err=%v)", one, err)
	}
	if one.Body != "First body." {
		t.Errorf("One body = %q", one.Body)
	}
	two, err := noteByTitle(svc, vault.ID, "Two")
	if err != nil || two == nil {
		t.Fatalf("Two: %v (err=%v)", two, err)
	}

	// Front matter title, date and tags.
	three, err := noteByTitle(svc, sub.ID, "Three")
	if err != nil || three == nil {
		t.Fatalf("Three: %v (err=%v)", three, err)
	}
	if three.Body != "Third body." {
		t.Errorf("Three body = %q", three.Body)
	}
	created, err := time.Parse(time.RFC3339, "2023-05-06T07:08:09Z")
	if err != nil {
		t.Fatal(err)
	}
	if three.CreatedTime != created.UnixMilli() || three.UpdatedTime != created.UnixMilli() {
		t.Errorf("Three times = %d / %d, want %d", three.CreatedTime, three.UpdatedTime, created.UnixMilli())
	}
	tags, err := svc.NoteTags(three.ID)
	if err != nil {
		t.Fatalf("NoteTags: %v", err)
	}
	if len(tags) != 2 || tags[0].Title != "alpha" || tags[1].Title != "beta" {
		t.Errorf("tags = %+v", tags)
	}

	// A note with no front matter takes the file's modification time.
	info, err := os.Stat(filepath.Join(root, "Two.markdown"))
	if err != nil {
		t.Fatal(err)
	}
	if two.CreatedTime != info.ModTime().UnixMilli() {
		t.Errorf("Two created = %d, want mtime %d", two.CreatedTime, info.ModTime().UnixMilli())
	}

	four, err := noteByTitle(svc, deep.ID, "Four")
	if err != nil || four == nil {
		t.Fatalf("Deep/Four: %v (err=%v)", four, err)
	}
}

// TestImportMarkdownFolderTwiceSkipsDuplicates covers a second run: the same
// folder lands in the same notebooks and every note is skipped.
func TestImportMarkdownFolderTwiceSkipsDuplicates(t *testing.T) {
	db, svc := newTestStore(t)
	root := filepath.Join(t.TempDir(), "Vault")
	writeTree(t, root, map[string]string{
		"One.md":             "# One\n\nbody\n",
		"Sub/Two.md":         "# Two\n\nbody\n",
		"Sub/Three.markdown": "Three\n",
	})

	first, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("first import: %v", err)
	}
	if first.Notes != 3 || first.Folders != 2 || first.Skipped != 0 {
		t.Fatalf("first = %+v", first)
	}

	second, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("second import: %v", err)
	}
	if second.Notes != 0 || second.Folders != 2 || second.Skipped != 3 {
		t.Fatalf("second = %+v, want 0 notes, 2 folders, 3 skipped", second)
	}
	if second.Summary() != "Imported 0 notes into 2 notebooks, skipped 3." {
		t.Fatalf("summary = %q", second.Summary())
	}
	if len(second.SkippedNames) != 3 {
		t.Fatalf("skipped names = %v", second.SkippedNames)
	}

	var folders int
	if err := db.QueryRow(`SELECT COUNT(*) FROM folders WHERE title IN ('Vault', 'Sub')`).Scan(&folders); err != nil {
		t.Fatalf("count folders: %v", err)
	}
	if folders != 2 {
		t.Fatalf("folders = %d, want 2 (the second import must reuse them)", folders)
	}
	var notes int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes`).Scan(&notes); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	if notes != 3 {
		t.Fatalf("notes = %d, want 3", notes)
	}
}

// TestImportMarkdownFolderRejectsAFile covers the guard on the chosen path.
func TestImportMarkdownFolderRejectsAFile(t *testing.T) {
	_, svc := newTestStore(t)
	path := filepath.Join(t.TempDir(), "note.md")
	if err := os.WriteFile(path, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ImportMarkdownFolder(path, nil); err == nil {
		t.Fatal("importing a file as a folder reported no error")
	}
}

// noteByTitle finds one note by title in a notebook.
func noteByTitle(svc *Service, folderID, title string) (*models.Note, error) {
	page, err := svc.ListNotes(NoteFilter{FolderID: folderID, Page: Page{Limit: 100}})
	if err != nil {
		return nil, err
	}
	for _, n := range page.Notes {
		if n.Title == title {
			return n, nil
		}
	}
	return nil, nil
}

// TestImportMarkdownFolderMatchesNormalisedTitles covers a reimport whose file
// name is the same title in another Unicode normal form: it must match the note
// the first import made, not create a second one.
func TestImportMarkdownFolderMatchesNormalisedTitles(t *testing.T) {
	_, svc := newTestStore(t)
	root := filepath.Join(t.TempDir(), "Vault")
	folder := &models.Folder{Title: "Vault"}
	if err := svc.CreateNotebook(folder); err != nil {
		t.Fatalf("CreateNotebook: %v", err)
	}
	// The composed form, as the first import stored it.
	if err := svc.CreateNote(&models.Note{ParentID: folder.ID, Title: "Caf\u00e9"}); err != nil {
		t.Fatalf("CreateNote: %v", err)
	}
	// The same name in the decomposed form, as a file.
	writeTree(t, root, map[string]string{"Cafe\u0301.md": "Body.\n"})

	res, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("ImportMarkdownFolder: %v", err)
	}
	if res.Notes != 0 || res.Skipped != 1 {
		t.Fatalf("result = %+v, want the existing note matched and the file skipped", res)
	}
	page, err := svc.ListNotes(NoteFilter{FolderID: folder.ID, Page: Page{Limit: 10}})
	if err != nil {
		t.Fatalf("ListNotes: %v", err)
	}
	if len(page.Notes) != 1 {
		t.Fatalf("notes = %d, want the one note", len(page.Notes))
	}
}

func TestImportMarkdownFolderUnicodeNotebook(t *testing.T) {
	_, svc := newTestStore(t)
	for i, name := range []string{"CAFÉ", "cafe\u0301"} {
		root := filepath.Join(t.TempDir(), name)
		writeTree(t, root, map[string]string{"Sub/Note.md": "Body"})
		res, err := svc.ImportMarkdownFolder(root, nil)
		if err != nil || res.Notes != 1-i || res.Skipped != i {
			t.Fatalf("import %q: %+v, %v", name, res, err)
		}
	}
}

// Simulate case-sensitive siblings even on a case-insensitive filesystem.
func TestImportMarkdownFolderCaseSiblings(t *testing.T) {
	db, svc := newTestStore(t)
	var original [2]string
	for pass := range 2 {
		var batch store.ImportBatch
		byParent := map[string]map[string]string{}
		var ids [2]string
		for i, title := range []string{"Work", "work"} {
			id, err := svc.notebookForImport(title, "", time.Now().UnixMilli(), &batch, byParent)
			if err != nil {
				t.Fatal(err)
			}
			ids[i] = id
		}
		if pass == 0 {
			if ids[0] == ids[1] {
				t.Fatal("siblings share a notebook")
			}
			original = ids
			if err := db.ImportBatch(batch); err != nil {
				t.Fatal(err)
			}
		} else if ids != original || len(batch.Folders) != 0 {
			t.Fatalf("reimport IDs %v, want %v without new notebooks", ids, original)
		}
	}
}

func TestImportMarkdownFolderCopiesRelativeLinkedFiles(t *testing.T) {
	db, svc := newTestStore(t)
	root := filepath.Join(t.TempDir(), "R6 Folder")
	write := func(rel string, data []byte) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	png := []byte("\x89PNG\r\n\x1a\nfake-png-r6")
	pdf := []byte("%PDF-1.4 fake-r6")
	write("assets/photo (1).png", png)
	write("assets/éàü 画像.png", png)
	write("files/Doc.pdf", pdf)
	write("Top Level.md", []byte("# Top Level\n\n![A gradient](assets/photo%20(1).png)\n\n![Odd](assets/éàü%20画像.png)\n\n[pdf](files/Doc.pdf)\n"))
	write("Sub/Deep Note.md", []byte("# Deep Note\n\n![Again](../assets/photo%20(1).png)\n"))
	write("assets/only-image.png", png)

	res, err := svc.ImportMarkdownFolder(root, nil)
	if err != nil {
		t.Fatalf("ImportMarkdownFolder: %v", err)
	}
	if res.Notes != 2 || res.Folders != 2 || res.Resources != 3 {
		t.Fatalf("result = %+v, want 2 notes, 2 notebooks (no assets notebook), 3 attachments", res)
	}
	if res.Summary() != "Imported 2 notes and 3 attachments into 2 notebooks, skipped 0." {
		t.Fatalf("summary = %q", res.Summary())
	}
	roots, _, err := db.ListFolders("title", "ASC", 100, 0)
	if err != nil {
		t.Fatalf("ListFolders: %v", err)
	}
	byTitle := map[string]*models.Folder{}
	for _, f := range roots {
		byTitle[f.Title] = f
	}
	if byTitle["assets"] != nil {
		t.Fatalf("asset-only folder became a notebook: %+v", byTitle)
	}
	top, sub := byTitle["R6 Folder"], byTitle["Sub"]
	if top == nil || sub == nil || sub.ParentID != top.ID {
		t.Fatalf("notebook tree = %v", byTitle)
	}
	note, err := noteByTitle(svc, top.ID, "Top Level")
	if err != nil || note == nil {
		t.Fatalf("Top Level note: %v err=%v", note, err)
	}
	if strings.Contains(note.Body, "assets/") || strings.Contains(note.Body, "files/") {
		t.Fatalf("relative links were not rewritten: %q", note.Body)
	}
	ids := regexp.MustCompile(`:/[0-9a-f]{32}`).FindAllString(note.Body, -1)
	if len(ids) != 3 {
		t.Fatalf("Top Level body has %d resource links, want 3: %q", len(ids), note.Body)
	}
	resources, err := db.GetResourcesByNote(note.ID)
	if err != nil || len(resources) != 3 {
		t.Fatalf("GetResourcesByNote = %d, err=%v", len(resources), err)
	}
	hasPng, hasPDF := false, false
	for _, r := range resources {
		data, err := os.ReadFile(db.GetResourceFile(r.ID))
		if err != nil {
			t.Fatalf("read resource %s: %v", r.ID, err)
		}
		if r.Title == "Doc.pdf" && string(data) == string(pdf) {
			hasPDF = true
		}
		if strings.HasSuffix(r.Title, ".png") && string(data) == string(png) {
			hasPng = true
		}
	}
	if !hasPng || !hasPDF {
		t.Fatalf("attachments missing or bytes changed: png=%v pdf=%v resources=%+v", hasPng, hasPDF, resources)
	}
	deep, err := noteByTitle(svc, sub.ID, "Deep Note")
	if err != nil || deep == nil {
		t.Fatalf("Deep Note note: %v err=%v", deep, err)
	}
	if strings.Contains(deep.Body, "..") || !strings.Contains(deep.Body, "](:/") {
		t.Fatalf("nested relative link was not rewritten: %q", deep.Body)
	}
}
