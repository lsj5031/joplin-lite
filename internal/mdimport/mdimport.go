// Package mdimport reads a folder of Markdown files for the importer. It keeps
// only what an import needs — a leading heading, YAML front matter (title,
// created, updated, tags), and the folder tree — with no Markdown library.
package mdimport

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v2"
)

// Doc is one parsed Markdown file.
type Doc struct {
	Title string
	Body  string
	Tags  []string
	// Created and Updated are unix milliseconds, 0 when the front matter has
	// no date; the caller falls back to the file's modification time.
	Created int64
	Updated int64
}

// Markdown reports whether a file name is a Markdown file this import reads.
func Markdown(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// Skip reports whether a folder entry is left out: hidden entries, and the
// folders tools keep their own data in.
func Skip(name string, isDir bool) bool {
	if name == "" {
		return true
	}
	if strings.HasPrefix(name, ".") {
		return true
	}
	if !isDir {
		return false
	}
	switch name {
	case "node_modules", "node-modules", "__pycache__":
		return true
	}
	return false
}

// Dir is one folder of the tree: the Markdown files directly inside it, and
// where it sits under the imported folder ("a/b", or "" for the root).
type Dir struct {
	Path  string
	Rel   string
	Files []string
}

// Scan lists the folder tree under root, parents before children, with the
// Markdown files directly inside each folder. Hidden entries and the folders
// in Skip are left out; other file types are not listed.
func Scan(root string) ([]Dir, error) {
	var dirs []Dir
	var walk func(path, rel string) error
	walk = func(path, rel string) error {
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}
		dir := Dir{Path: path, Rel: rel}
		var subdirs []string
		for _, e := range entries {
			name := e.Name()
			isDir := e.IsDir()
			if Skip(name, isDir) {
				continue
			}
			if isDir {
				subdirs = append(subdirs, name)
				continue
			}
			if e.Type().IsRegular() && Markdown(name) {
				dir.Files = append(dir.Files, filepath.Join(path, name))
			}
		}
		sort.Strings(dir.Files)
		sort.Strings(subdirs)
		dirs = append(dirs, dir)
		for _, name := range subdirs {
			childRel := name
			if rel != "" {
				childRel = rel + "/" + name
			}
			if err := walk(filepath.Join(path, name), childRel); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return nil, err
	}
	return dirs, nil
}

// Parse reads one Markdown file. The title is the front matter's title, else
// the first heading when the file starts with one, else the file name; a
// heading that becomes the title is dropped from the body, as Joplin stores
// the title outside the body.
func Parse(name string, data []byte) Doc {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimPrefix(text, "\ufeff")

	fields, body := splitFrontMatter(text)
	doc := Doc{
		Title:   strings.TrimSpace(first(fields["title"])),
		Tags:    tagList(fields["tags"]),
		Created: parseStamp(first(fields["created"])),
		Updated: parseStamp(first(fields["updated"])),
	}

	if heading, rest, ok := leadingHeading(body); ok {
		switch {
		case doc.Title == "":
			doc.Title, body = heading, rest
		case strings.EqualFold(heading, doc.Title):
			// The title is already known; do not print it twice.
			body = rest
		}
	}

	// Blank lines around the title and the front matter are not body text.
	doc.Body = strings.Trim(body, "\n")
	if doc.Title == "" {
		doc.Title = strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	}
	if doc.Title == "" {
		doc.Title = "Untitled"
	}
	return doc
}

// splitFrontMatter separates a leading `---` block from the body. A block with
// no closing `---` is not front matter, so the file is read as it stands.
func splitFrontMatter(text string) (map[string][]string, string) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, text
	}
	lines := strings.Split(text[len("---\n"):], "\n")
	for i, line := range lines {
		if t := strings.TrimSpace(line); t == "---" || t == "..." {
			fields := frontMatterFields(lines[:i])
			if len(fields) == 0 {
				// A horizontal rule, not front matter: the text between the
				// rules is body, and dropping it would lose a paragraph.
				return nil, text
			}
			return fields, strings.Join(lines[i+1:], "\n")
		}
	}
	return nil, text
}

// Decode scalars as strings so YAML names like Yes and 001 retain their spelling.
type fieldValues []string

func (v *fieldValues) UnmarshalYAML(decode func(any) error) error {
	var scalar string
	if err := decode(&scalar); err == nil {
		*v = fieldValues{scalar}
		return nil
	}
	var list []string
	if err := decode(&list); err == nil {
		*v = list
	}
	// Nested metadata on unrelated keys is common and can be ignored.
	return nil
}

// Require a complete YAML mapping with at least one supported field. Even
// ordinary prose like "Reminder: call home" can be a valid YAML mapping.
func frontMatterFields(lines []string) map[string][]string {
	var raw map[string]fieldValues
	if err := yaml.UnmarshalStrict([]byte(strings.Join(lines, "\n")), &raw); err != nil {
		return nil
	}
	fields := make(map[string][]string)
	for key, values := range raw {
		key = strings.ToLower(key)
		switch key {
		case "title", "created", "updated", "tags":
			if len(values) > 0 {
				fields[key] = values
			}
		}
	}
	return fields
}

// first returns the first value of a field, or "".
func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// clean strips the quotes and padding a front matter value may carry.
func clean(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 {
		if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
	}
	return strings.TrimSpace(value)
}

// tagList reads tags given as a list, a bracketed list, or a comma-separated
// string.
func tagList(values []string) []string {
	var tags []string
	seen := map[string]bool{}
	for _, value := range values {
		value = clean(value)
		value = strings.TrimPrefix(value, "[")
		value = strings.TrimSuffix(value, "]")
		for _, part := range strings.Split(value, ",") {
			tag := clean(part)
			tag = strings.TrimPrefix(tag, "#")
			tag = strings.TrimSpace(tag)
			if tag == "" || seen[strings.ToLower(tag)] {
				continue
			}
			seen[strings.ToLower(tag)] = true
			tags = append(tags, tag)
		}
	}
	return tags
}

// parseStamp reads an ISO date or date-time from a front matter value.
func parseStamp(value string) int64 {
	value = clean(value)
	if value == "" {
		return 0
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02",
	} {
		if t, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// leadingHeading reads a `# Title` first line and returns the body without it.
func leadingHeading(body string) (string, string, bool) {
	trimmed := strings.TrimLeft(body, "\n")
	line, rest, _ := strings.Cut(trimmed, "\n")
	// Four spaces or a tab start an indented code block, where a `#` is text.
	if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
		return "", body, false
	}
	line = strings.TrimSpace(line)
	if len(line) < 3 || line[0] != '#' || (line[1] != ' ' && line[1] != '\t') {
		return "", body, false
	}
	title := strings.TrimSpace(line[2:])
	if title == "" {
		return "", body, false
	}
	return title, strings.TrimLeft(rest, "\n"), true
}
