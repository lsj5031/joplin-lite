package service

import (
	"fmt"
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
	Skipped      int
	Tags         int
	SkippedNames []string
}

// Summary is the one-line result the UI shows.
func (r *MarkdownImportResult) Summary() string {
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
	title := importFolderTitle(root)

	// Notebooks first, parents before children, so a child knows its parent.
	for i, d := range dirs {
		parent := ""
		if i > 0 {
			parent = folderIDs[parentRel(d.Rel)]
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
