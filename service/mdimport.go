package service

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lsj5031/joplin-lite/internal/mdimport"
	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
)

// MarkdownImportResult reports what a folder import did.
type MarkdownImportResult struct {
	Notes        int
	Folders      int
	Resources    int
	Skipped      int
	Tags         int
	SkippedNames []string
}

// Summary is the one-line result the UI shows.
func (r *MarkdownImportResult) Summary() string {
	if r.Resources > 0 {
		return fmt.Sprintf("Imported %d %s and %d %s into %d %s, skipped %d.",
			r.Notes, countWord(r.Notes, "note"), r.Resources, countWord(r.Resources, "attachment"),
			r.Folders, countWord(r.Folders, "notebook"), r.Skipped)
	}
	return fmt.Sprintf("Imported %d %s into %d %s, skipped %d.",
		r.Notes, countWord(r.Notes, "note"), r.Folders, countWord(r.Folders, "notebook"), r.Skipped)
}

func countWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// ImportMarkdownFolder reads a folder of Markdown files into notebooks: the
// folder itself becomes a notebook and every subfolder a child notebook, as
// deep as the folders go. A note whose title already exists in its notebook is
// skipped, so importing the same folder twice adds nothing. Every note is a
// normal note, written as one batch that sync picks up like any other edit.
// progress, when set, is called once per Markdown file.
func (s *Service) ImportMarkdownFolder(root string, progress func(done, total int, name string)) (*MarkdownImportResult, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("open folder: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", root)
	}
	dirs, err := mdimport.Scan(root)
	if err != nil {
		return nil, fmt.Errorf("read folder: %w", err)
	}
	total := 0
	for _, d := range dirs {
		total += len(d.Files)
	}

	res := &MarkdownImportResult{}
	now := time.Now().UnixMilli()
	batch := store.ImportBatch{}
	folderIDs := make(map[string]string, len(dirs))
	// Each sibling claims one normalized name, including on a repeat import.
	byParent := map[string]map[string]string{}
	rootTitle := importFolderTitle(root)
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("open folder: %w", err)
	}
	resourceFiles := map[string]string{}

	// Notebooks first, parents before children, so a child knows its parent.
	// A folder that holds only images or attachments does not become an empty
	// notebook; its files are imported through the notes that link to them.
	for _, d := range dirs {
		if len(d.Files) == 0 {
			continue
		}
		parent := ""
		if d.Rel != "" {
			for p := parentRel(d.Rel); ; p = parentRel(p) {
				if id, ok := folderIDs[p]; ok {
					parent = id
					break
				}
				if p == "" {
					break
				}
			}
		}
		title := rootTitle
		if d.Rel != "" {
			title = filepath.Base(d.Path)
		}
		id, err := s.notebookForImport(title, parent, now, &batch, byParent)
		if err != nil {
			return nil, err
		}
		folderIDs[d.Rel] = id
	}
	res.Folders = len(folderIDs)

	// Notes, with the tags each one asks for.
	type pendingTags struct {
		note string
		tags []string
	}
	var pending []pendingTags
	done := 0
	for _, d := range dirs {
		folderID := folderIDs[d.Rel]
		if len(d.Files) == 0 {
			continue
		}
		seen, err := s.db.ImportNoteTitleKeys(folderID)
		if err != nil {
			return nil, err
		}
		for _, path := range d.Files {
			done++
			if progress != nil {
				progress(done, total, filepath.Base(path))
			}
			name := filepath.Base(path)
			data, err := os.ReadFile(path)
			if err != nil {
				res.skip(name)
				continue
			}
			doc := mdimport.Parse(name, data)
			doc.Body = s.rewriteImportedLinks(doc.Body, path, rootAbs, resourceFiles)
			key := store.TitleKey(doc.Title)
			if seen[key] {
				res.skip(name)
				continue
			}
			seen[key] = true

			created, updated := doc.Created, doc.Updated
			if created == 0 {
				if info, err := os.Stat(path); err == nil {
					created = info.ModTime().UnixMilli()
				}
			}
			if created == 0 {
				created = now
			}
			if updated == 0 {
				updated = created
			}
			note := &models.Note{
				ID:              models.NewID(),
				ParentID:        folderID,
				Title:           doc.Title,
				Body:            doc.Body,
				CreatedTime:     created,
				UpdatedTime:     updated,
				UserCreatedTime: created,
				UserUpdatedTime: updated,
				MarkupLanguage:  1,
			}
			batch.Notes = append(batch.Notes, note)
			if len(doc.Tags) > 0 {
				pending = append(pending, pendingTags{note: note.ID, tags: doc.Tags})
			}
		}
	}

	// Tags: reuse a tag with the same name, as the JEX import does.
	tagIDs := map[string]string{}
	for _, p := range pending {
		for _, name := range p.tags {
			key := strings.ToLower(name)
			tagID, ok := tagIDs[key]
			if !ok {
				existing, err := s.db.GetTagByTitle(name)
				if err != nil {
					return nil, err
				}
				if existing != nil {
					tagID = existing.ID
				} else {
					tagID = models.NewID()
					batch.Tags = append(batch.Tags, &models.Tag{
						ID:              tagID,
						Title:           name,
						CreatedTime:     now,
						UpdatedTime:     now,
						UserCreatedTime: now,
						UserUpdatedTime: now,
					})
				}
				tagIDs[key] = tagID
			}
			batch.NoteTags = append(batch.NoteTags, &models.NoteTag{
				ID:              models.NewID(),
				NoteID:          p.note,
				TagID:           tagID,
				CreatedTime:     now,
				UpdatedTime:     now,
				UserCreatedTime: now,
				UserUpdatedTime: now,
			})
		}
	}

	res.Notes = len(batch.Notes)
	res.Resources = len(resourceFiles)
	res.Tags = len(batch.Tags)
	if len(batch.Folders) == 0 && len(batch.Notes) == 0 {
		return res, nil
	}
	if err := s.db.ImportBatch(batch); err != nil {
		return nil, err
	}
	return res, nil
}

// notebookForImport returns the notebook for one imported folder: an existing
// notebook with the same name under the same parent when there is one, else a
// new folder added to the batch. The returned ID and the batch's folders are
// both valid when ImportBatch runs.
func (s *Service) notebookForImport(title, parent string, now int64, batch *store.ImportBatch, byParent map[string]map[string]string) (string, error) {
	if title == "" {
		title = "Notes"
	}
	siblings := byParent[parent]
	if siblings == nil {
		var err error
		siblings, err = s.db.ImportFolderIDs(parent)
		if err != nil {
			return "", err
		}
		byParent[parent] = siblings
	}
	name := title
	for i := 1; ; i++ {
		key := store.TitleKey(name)
		id, exists := siblings[key]
		if !exists || id != "" {
			// An empty ID reserves this name for the rest of the batch.
			siblings[key] = ""
			if exists {
				return id, nil
			}
			break
		}
		name = fmt.Sprintf("%s (%d)", title, i)
	}
	id := models.NewID()
	batch.Folders = append(batch.Folders, &models.Folder{
		ID:              id,
		Title:           name,
		ParentID:        parent,
		CreatedTime:     now,
		UpdatedTime:     now,
		UserCreatedTime: now,
		UserUpdatedTime: now,
	})
	return id, nil
}

// rewriteImportedLinks copies local files linked from a note into the vault
// and rewrites those links to Joplin resource references. Links inside fenced
// code blocks, absolute paths, URLs and links that escape the imported folder
// are left unchanged. The same file linked from several notes is imported once.
func (s *Service) rewriteImportedLinks(body, notePath, rootAbs string, seen map[string]string) string {
	if !strings.Contains(body, "](") {
		return body
	}
	lines := strings.Split(body, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		lines[i] = rewriteMarkdownDestinations(line, func(target string) (string, bool) {
			return s.importLinkedFile(target, notePath, rootAbs, seen)
		})
	}
	return strings.Join(lines, "\n")
}

// rewriteMarkdownDestinations walks Markdown links and images on one line and
// replaces only their destination text. It follows balanced parentheses so a
// name such as "photo (1).png" is kept whole, and accepts angle-bracket
// destinations for paths that contain spaces.
func rewriteMarkdownDestinations(line string, fn func(string) (string, bool)) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		j := strings.Index(line[i:], "](")
		if j < 0 {
			b.WriteString(line[i:])
			break
		}
		j += i
		if strings.LastIndexByte(line[:j], '[') < 0 {
			b.WriteString(line[i : j+2])
			i = j + 2
			continue
		}
		start := j + 2
		if start < len(line) && line[start] == '<' {
			if k := strings.IndexByte(line[start+1:], '>'); k >= 0 {
				end := start + 1 + k
				if rep, ok := fn(strings.TrimSpace(line[start+1 : end])); ok {
					b.WriteString(line[i : start+1])
					b.WriteString(rep)
					b.WriteByte('>')
					i = end + 1
					continue
				}
			}
			b.WriteString(line[i : j+2])
			i = j + 2
			continue
		}
		depth, end := 1, -1
		for k := start; k < len(line); k++ {
			switch line[k] {
			case '\\':
				k++
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					end = k
				}
			}
			if end >= 0 {
				break
			}
		}
		if end < 0 {
			b.WriteString(line[i : j+2])
			i = j + 2
			continue
		}
		raw := strings.TrimSpace(line[start:end])
		if rep, ok := fn(raw); ok {
			b.WriteString(line[i:start])
			b.WriteString(rep)
			b.WriteByte(')')
		} else {
			b.WriteString(line[i : end+1])
		}
		i = end + 1
	}
	return b.String()
}

// importLinkedFile resolves one relative link against the note's folder,
// imports the file as a resource when it exists inside the import root, and
// returns the Joplin reference that replaces it.
func (s *Service) importLinkedFile(target, notePath, rootAbs string, seen map[string]string) (string, bool) {
	if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") ||
		strings.HasPrefix(target, "#") || strings.HasPrefix(target, ":/") ||
		strings.HasPrefix(target, "/") || strings.ContainsAny(target, " \t") {
		return "", false
	}
	decoded := target
	if u, err := url.PathUnescape(target); err == nil {
		decoded = u
	}
	if cut := strings.IndexAny(decoded, "?#"); cut >= 0 {
		decoded = decoded[:cut]
	}
	if decoded == "" {
		return "", false
	}
	abs, err := filepath.Abs(filepath.Join(filepath.Dir(notePath), filepath.FromSlash(decoded)))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(rootAbs, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	if ref, ok := seen[abs]; ok {
		return ref, true
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", false
	}
	res, _, err := s.AttachBytes(filepath.Base(abs), "", data)
	if err != nil {
		return "", false
	}
	ref := ":/" + res.ID
	seen[abs] = ref
	return ref, true
}

// skip counts one file the import left out.
func (r *MarkdownImportResult) skip(name string) {
	r.Skipped++
	r.SkippedNames = append(r.SkippedNames, name)
}

// importFolderTitle names the notebook for the imported folder itself.
func importFolderTitle(root string) string {
	title := filepath.Base(filepath.Clean(root))
	if title == "" || title == "." || title == string(filepath.Separator) {
		return "Notes"
	}
	return title
}

// parentRel is the relative path of a folder's parent ("" for a top folder).
func parentRel(rel string) string {
	i := strings.LastIndex(rel, "/")
	if i < 0 {
		return ""
	}
	return rel[:i]
}
