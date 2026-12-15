package mdimport

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestParseFrontMatter covers the front matter keys the import reads, and the
// ones it ignores without failing.
func TestParseFrontMatter(t *testing.T) {
	doc := Parse("note.md", []byte(`---
title: "Design notes"
created: 2024-01-05T10:30:00Z
updated: 2024-02-01
tags:
  - work
  - ideas
author: someone
draft: true
---

Body line.
`))
	if doc.Title != "Design notes" {
		t.Errorf("title = %q", doc.Title)
	}
	if doc.Body != "Body line." {
		t.Errorf("body = %q", doc.Body)
	}
	if want := []string{"work", "ideas"}; !reflect.DeepEqual(doc.Tags, want) {
		t.Errorf("tags = %v, want %v", doc.Tags, want)
	}
	created, _ := time.Parse(time.RFC3339, "2024-01-05T10:30:00Z")
	if doc.Created != created.UnixMilli() {
		t.Errorf("created = %d, want %d", doc.Created, created.UnixMilli())
	}
	updated, _ := time.ParseInLocation("2006-01-02", "2024-02-01", time.Local)
	if doc.Updated != updated.UnixMilli() {
		t.Errorf("updated = %d, want %d", doc.Updated, updated.UnixMilli())
	}
}

// TestParseTagsForms covers the comma-separated and bracketed forms.
func TestParseTagsForms(t *testing.T) {
	cases := map[string][]string{
		"---\ntags: alpha, beta\n---\n\nbody":       {"alpha", "beta"},
		"---\ntags: [alpha, \"beta\"]\n---\n\nbody": {"alpha", "beta"},
		"---\ntags:\n- alpha\n- beta\n---\n\nbody":  {"alpha", "beta"},
		"---\ntags: alpha, alpha\n---\n\nbody":      {"alpha"},
		"---\ntitle: No tags\n---\n\nbody":          nil,
		"---\ntags: \"#alpha, beta\"\n---\n\nbody":  {"alpha", "beta"},
	}
	for input, want := range cases {
		if got := Parse("note.md", []byte(input)).Tags; !reflect.DeepEqual(got, want) {
			t.Errorf("tags for %q = %v, want %v", input, got, want)
		}
	}
}

// TestParseHeadingTitle covers the heading title and its removal from the body.
func TestParseHeadingTitle(t *testing.T) {
	doc := Parse("file-name.md", []byte("# A heading\n\nFirst paragraph.\n"))
	if doc.Title != "A heading" {
		t.Fatalf("title = %q", doc.Title)
	}
	if doc.Body != "First paragraph." {
		t.Fatalf("body = %q", doc.Body)
	}

	// The front matter title wins, and a matching heading is still dropped.
	doc = Parse("file-name.md", []byte("---\ntitle: A heading\n---\n\n# A heading\n\nText\n"))
	if doc.Title != "A heading" || doc.Body != "Text" {
		t.Fatalf("front matter title = %q body = %q", doc.Title, doc.Body)
	}

	// A heading that differs from the front matter title stays in the body.
	doc = Parse("file-name.md", []byte("---\ntitle: Kept\n---\n\n# Other\n\nText\n"))
	if doc.Title != "Kept" || doc.Body != "# Other\n\nText" {
		t.Fatalf("kept heading = %q body = %q", doc.Title, doc.Body)
	}
}

// TestParseFallsBackToFileName covers the file name title and a file that has
// no front matter terminator.
func TestParseFallsBackToFileName(t *testing.T) {
	doc := Parse("plain-name.markdown", []byte("Just text.\n"))
	if doc.Title != "plain-name" || doc.Body != "Just text." {
		t.Fatalf("title = %q body = %q", doc.Title, doc.Body)
	}
	if doc.Created != 0 || doc.Updated != 0 || doc.Tags != nil {
		t.Fatalf("unexpected front matter: %+v", doc)
	}

	doc = Parse("broken.md", []byte("---\ntitle: Not front matter\n\nText\n"))
	if doc.Title != "broken" || doc.Body != "---\ntitle: Not front matter\n\nText" {
		t.Fatalf("unterminated block: title = %q body = %q", doc.Title, doc.Body)
	}
}

// TestScanKeepsTheTreeAndSkipsToolFolders covers the walk: parents before
// children, Markdown files only, and the skipped folders and hidden entries.
func TestScanKeepsTheTreeAndSkipsToolFolders(t *testing.T) {
	root := t.TempDir()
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
	write("root.md", "root")
	write("image.png", "not markdown")
	write("Sub/one.md", "one")
	write("Sub/Two.markdown", "two")
	write("Sub/Deep/three.md", "three")
	write(".hidden/secret.md", "secret")
	write(".obsidian/workspace.md", "workspace")
	write(".git/README.md", "git")
	write(".trash/old.md", "old")
	write("node_modules/pkg/readme.md", "module")

	dirs, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	var rels []string
	files := map[string][]string{}
	for _, d := range dirs {
		rels = append(rels, d.Rel)
		for _, f := range d.Files {
			files[d.Rel] = append(files[d.Rel], filepath.Base(f))
		}
	}
	wantRels := []string{"", "Sub", "Sub/Deep"}
	if !reflect.DeepEqual(rels, wantRels) {
		t.Fatalf("folders = %v, want %v", rels, wantRels)
	}
	if want := []string{"root.md"}; !reflect.DeepEqual(files[""], want) {
		t.Errorf("root files = %v, want %v", files[""], want)
	}
	if want := []string{"Two.markdown", "one.md"}; !reflect.DeepEqual(files["Sub"], want) {
		t.Errorf("Sub files = %v, want %v", files["Sub"], want)
	}
	if want := []string{"three.md"}; !reflect.DeepEqual(files["Sub/Deep"], want) {
		t.Errorf("Deep files = %v, want %v", files["Sub/Deep"], want)
	}
}

// TestParseIndentedCodeIsNotATitle covers a file that starts with an indented
// code block: a `#` line inside it is code, not a heading.
func TestParseIndentedCodeIsNotATitle(t *testing.T) {
	for _, text := range []string{
		"    # not a heading\n    code line\n",
		"\n    # not a heading\n",
		"\t# not a heading\n",
	} {
		doc := Parse("code.md", []byte(text))
		if doc.Title != "code" {
			t.Errorf("%q: title = %q, want the file name", text, doc.Title)
		}
		if !strings.Contains(doc.Body, "# not a heading") {
			t.Errorf("%q: body = %q, the code line was dropped", text, doc.Body)
		}
	}
}

// TestParseLeadingRuleIsNotFrontMatter covers a document that starts with a
// horizontal rule: the text between the rules is body, not front matter.
func TestParseLeadingRuleIsNotFrontMatter(t *testing.T) {
	doc := Parse("rules.md", []byte("---\nFirst part\n---\nSecond part\n"))
	if want := "---\nFirst part\n---\nSecond part"; doc.Body != want {
		t.Fatalf("body = %q, want %q", doc.Body, want)
	}
	if doc.Title != "rules" {
		t.Fatalf("title = %q, want the file name", doc.Title)
	}
}

func TestHorizontalRulesPreserveProseWithColons(t *testing.T) {
	for _, block := range []string{
		"# Meeting notes\n\nCall at 09:30.\nKeep this paragraph.",
		"Reminder: call home",
		"title: Meeting\nKeep this paragraph.",
		"https://example.org",
		"- title: A list item",
	} {
		text := "---\n" + block + "\n---\nConclusion"
		if doc := Parse("report.md", []byte(text)); doc.Title != "report" || doc.Body != text {
			t.Errorf("changed Markdown %q: %+v", text, doc)
		}
	}
}

func TestParseYAMLMapping(t *testing.T) {
	text := "---\nTitle: 'Call: 09:30' # comment\ntags: [Yes, 001]\nextra:\n  title: Nested\n---\nConclusion"
	doc := Parse("report.md", []byte(text))
	if doc.Title != "Call: 09:30" || doc.Body != "Conclusion" || !reflect.DeepEqual(doc.Tags, []string{"Yes", "001"}) {
		t.Fatalf("YAML mapping: %+v", doc)
	}
}
