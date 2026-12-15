package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lsj5031/joplin-lite/internal/models"
)

// attachmentKind is how the preview draws a resource the note references.
type attachmentKind int

const (
	attachmentLink     attachmentKind = iota // a link that opens in the default app
	attachmentPDF                            // a rendered page, as pdf.go lays it out
	attachmentImage                          // an inline image that opens its file when clicked
	attachmentText                           // a capped monospace block
	attachmentMarkdown                       // the note's Markdown view, in place
	attachmentRow                            // a file row: icon, name, size, Open and Save as
)

// attachmentPreview is what previewSource substitutes for a resource reference.
type attachmentPreview struct {
	kind    attachmentKind
	content string // a text or Markdown block's body
	lang    string // a text block's fence info string
	note    string // how much of a capped file the block shows
	title   string // file name shown in a row or a preview's link
	size    int64  // a file row's size in bytes
	icon    *ui.SVG
}

const (
	// A log or a data dump is worth a glance, not an unbounded layout: the
	// block stops here and says so instead of truncating in silence.
	attachmentTextMaxBytes = 256 << 10
	attachmentTextMaxLines = 2000
	// attachmentMarkdownFence marks the block the nested Markdown view draws.
	attachmentMarkdownFence = "joplin-md"
	// attachmentRowFence marks the block a file row draws; its body is the
	// reference, so the row knows which resource Open and Save as act on.
	attachmentRowFence = "joplin-att"
	// attachmentPDFFence marks the block a PDF attachment draws: its page,
	// with the page controls directly under it.
	attachmentPDFFence = "joplin-pdf"
)

// attachmentMarkdownExtensions render through the note's own Markdown view.
var attachmentMarkdownExtensions = map[string]bool{
	"md": true, "markdown": true, "mdown": true, "mkd": true,
}

// attachmentTextExtensions are the text-like types shown as a monospace block.
// A file needs one of these extensions, or none, and then bytes that read as
// text: the extension says what the file is, the bytes say whether it is text.
var attachmentTextExtensions = map[string]bool{
	"txt": true, "text": true, "log": true, "csv": true, "tsv": true,
	"json": true, "jsonl": true, "ndjson": true, "xml": true,
	"yaml": true, "yml": true, "toml": true, "ini": true, "cfg": true,
	"conf": true, "properties": true, "gitignore": true,
	"go": true, "py": true, "js": true, "mjs": true, "cjs": true, "ts": true,
	"tsx": true, "jsx": true, "css": true, "scss": true, "sql": true,
	"java": true, "kt": true, "swift": true, "c": true, "h": true, "cc": true,
	"cpp": true, "hpp": true, "rs": true, "rb": true, "php": true, "lua": true,
	"tex": true, "bib": true, "rst": true, "adoc": true, "diff": true, "patch": true,
}

// attachmentNeverPreviewed keeps the types this app deliberately leaves to the
// default application out of the preview, whatever their bytes look like:
// documents that need a browser or a mail renderer, font binaries, and
// launchable files. They keep the plain link that opens them.
var attachmentNeverPreviewed = map[string]bool{
	"html": true, "htm": true, "xhtml": true,
	"eml": true, "msg": true,
	"ttf": true, "otf": true, "woff": true, "woff2": true,
	"exe": true, "msi": true, "pkg": true, "dmg": true, "app": true,
	"command": true, "bat": true, "cmd": true, "ps1": true,
	"sh": true, "bash": true, "zsh": true, "fish": true,
	"jar": true, "lnk": true,
}

// previewAttachment classifies resource id. The bytes decide whether a
// resource is text, so a mislabelled .txt falls back to the link instead of
// showing garbage. The extension selects candidates and their renderer.
func (a *nativeApp) previewAttachment(id string) attachmentPreview {
	if a.db == nil {
		return attachmentPreview{}
	}
	r, err := a.db.GetResource(id)
	if err != nil || r == nil || r.EncryptionApplied != 0 || r.EncryptionBlobEncrypted != 0 {
		return attachmentPreview{}
	}
	if isPDFResource(r) {
		return attachmentPreview{kind: attachmentPDF, title: attachmentTitle(r)}
	}
	// Raster and vector images stay inline; the preview wraps a standalone
	// image in a link to its resource so clicking it opens the original.
	if strings.HasPrefix(strings.ToLower(r.Mime), "image/") {
		return attachmentPreview{kind: attachmentImage, title: attachmentTitle(r)}
	}
	ext := attachmentExtension(r)
	if attachmentNeverPreviewed[ext] {
		return attachmentPreview{}
	}
	if !attachmentTextCandidate(ext) {
		return attachmentRowFor(r, ext)
	}
	data, moreBytes, ok := readAttachmentWindow(a.db.GetResourceFile(id), attachmentTextMaxBytes)
	if moreBytes {
		data = trimPartialRune(data)
	}
	if !ok || !looksLikeText(data) {
		return attachmentPreview{}
	}
	body, note := attachmentTextBody(data, moreBytes)
	if body == "" {
		return attachmentPreview{}
	}
	preview := attachmentPreview{kind: attachmentText, content: body, note: note, title: attachmentTitle(r)}
	if attachmentMarkdownExtensions[ext] {
		preview.kind = attachmentMarkdown
	}
	if preview.kind == attachmentText {
		preview.lang = ext
		if editor.LanguageNamed(ext) == nil {
			// Plain text has no syntax name of its own; give the block's
			// header a label so it does not sit empty beside Copy.
			preview.lang = "text"
		}
	}
	return preview
}

// attachmentTextCandidate reports whether an extension may hold text: a
// text-like or Markdown type, or none at all, as a Makefile or LICENSE has.
func attachmentTextCandidate(ext string) bool {
	return ext == "" || attachmentMarkdownExtensions[ext] || attachmentTextExtensions[ext]
}

// attachmentRowFor is the uniform row for a file the app does not preview:
// audio, video, Office, archives and the like, with the icon of its family.
func attachmentRowFor(r *models.Resource, ext string) attachmentPreview {
	return attachmentPreview{kind: attachmentRow, title: attachmentTitle(r), size: r.Size, icon: attachmentIcon(ext)}
}

func attachmentTitle(r *models.Resource) string {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = strings.TrimSpace(r.Filename)
	}
	if title == "" {
		title = "attachment"
	}
	return title
}

// attachmentIcon picks the remixicon of an extension's family, with one
// generic file glyph for everything it does not name.
func attachmentIcon(ext string) *ui.SVG {
	switch {
	case attachmentAudioExtensions[ext]:
		return iconMusic
	case attachmentVideoExtensions[ext]:
		return iconFilm
	case attachmentArchiveExtensions[ext]:
		return iconArchive
	case attachmentWordExtensions[ext]:
		return iconDocWord
	case attachmentSheetExtensions[ext]:
		return iconDocSheet
	case attachmentSlideExtensions[ext]:
		return iconDocSlides
	case attachmentBookExtensions[ext]:
		return iconBook
	}
	return iconFile
}

var (
	attachmentAudioExtensions   = map[string]bool{"mp3": true, "m4a": true, "aac": true, "wav": true, "flac": true, "ogg": true, "opus": true, "aiff": true, "caf": true}
	attachmentVideoExtensions   = map[string]bool{"mp4": true, "mov": true, "m4v": true, "mkv": true, "avi": true, "webm": true, "wmv": true, "mpg": true, "mpeg": true, "3gp": true}
	attachmentArchiveExtensions = map[string]bool{"zip": true, "7z": true, "rar": true, "tar": true, "gz": true, "tgz": true, "bz2": true, "xz": true}
	attachmentWordExtensions    = map[string]bool{"doc": true, "docx": true, "odt": true, "rtf": true, "pages": true}
	attachmentSheetExtensions   = map[string]bool{"xls": true, "xlsx": true, "ods": true, "numbers": true}
	attachmentSlideExtensions   = map[string]bool{"ppt": true, "pptx": true, "odp": true, "key": true}
	attachmentBookExtensions    = map[string]bool{"epub": true, "mobi": true, "azw3": true}
)

// attachmentExtension is the resource's file extension, lowercased and without
// its dot. Resources synced from other clients carry only one of the two
// fields, so both are read.
func attachmentExtension(r *models.Resource) string {
	ext := strings.ToLower(strings.TrimPrefix(r.FileExtension, "."))
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(r.Filename), "."))
	}
	if ext == "" {
		ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(r.Title), "."))
	}
	return ext
}

// readAttachmentWindow returns at most max bytes of the file and whether more
// bytes follow, so a huge log is never read whole to be cut.
func readAttachmentWindow(path string, max int) (data []byte, more bool, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, false
	}
	defer f.Close()
	data, err = io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, false, false
	}
	if len(data) > max {
		return data[:max], true, true
	}
	return data, false, true
}

// trimPartialRune drops a read window's final bytes when they end inside a
// UTF-8 sequence, which cutting at a byte limit can do.
func trimPartialRune(data []byte) []byte {
	for i := len(data) - 1; i >= 0 && len(data)-i < utf8.UTFMax; i-- {
		if utf8.RuneStart(data[i]) {
			if !utf8.FullRune(data[i:]) {
				return data[:i]
			}
			break
		}
	}
	return data
}

// looksLikeText reports bytes a reader can see as lines: valid UTF-8, without
// NULs or more than a trace of control characters.
func looksLikeText(data []byte) bool {
	if len(data) == 0 || !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	control := 0
	for _, r := range string(data) {
		switch r {
		case '\t', '\n', '\r', '\f', '\v':
		case 0x7f:
			control++
		default:
			if r < 0x20 {
				control++
			}
		}
	}
	return control*200 <= len(data) // under 0.5%: a stray form feed, not a binary
}

// attachmentTextBody normalises a text block and caps it, reporting what the
// block omits so the view can say it.
func attachmentTextBody(data []byte, moreBytes bool) (body, note string) {
	body = strings.ReplaceAll(string(data), "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.TrimPrefix(body, "\ufeff")
	lines := strings.Count(body, "\n")
	if !strings.HasSuffix(body, "\n") {
		lines++
	}
	if lines > attachmentTextMaxLines {
		if cut := nthNewline(body, attachmentTextMaxLines); cut >= 0 {
			body = body[:cut+1]
		}
		return body, fmt.Sprintf("Showing the first %d lines", attachmentTextMaxLines)
	}
	if moreBytes {
		return body, fmt.Sprintf("Showing the first %d KB", attachmentTextMaxBytes/1024)
	}
	return body, ""
}

// nthNewline returns the offset of the n-th (1-based) newline in s, or -1.
func nthNewline(s string, n int) int {
	for i := 0; i < len(s); i++ {
		if s[i] != '\n' {
			continue
		}
		n--
		if n == 0 {
			return i
		}
	}
	return -1
}

// attachmentBlock builds the Markdown that shows an attachment in place: a
// fenced block, fenced longer than any run of backticks it holds, and a link
// to the original file that also says when the preview was capped.
func attachmentBlock(ref string, a attachmentPreview) string {
	if a.kind == attachmentRow {
		return attachmentRowBlock(ref)
	}
	if a.kind == attachmentPDF {
		return "\n```" + attachmentPDFFence + "\n" + ref + "\n```\n"
	}
	info := a.lang
	if a.kind == attachmentMarkdown {
		info = attachmentMarkdownFence
	}
	fence := strings.Repeat("`", max(3, backtickRun(a.content)+1))
	var b strings.Builder
	b.WriteString("\n") // a block needs a paragraph of its own
	b.WriteString(fence)
	b.WriteString(info)
	b.WriteString("\n")
	b.WriteString(a.content)
	if !strings.HasSuffix(a.content, "\n") {
		b.WriteString("\n")
	}
	b.WriteString(fence)
	b.WriteString("\n\n[")
	if a.note != "" {
		b.WriteString(a.note + " — ")
	}
	b.WriteString(markdownText(a.title))
	b.WriteString("](" + ref + ")\n")
	return b.String()
}

// backtickRun is the longest run of backticks in s.
func backtickRun(s string) int {
	longest, run := 0, 0
	for i := 0; i < len(s); i++ {
		if s[i] != '`' {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// attachmentRowView draws a file row in place of its reference: the family
// icon, the name, the size, and the two actions. Open is the link's own
// action, and Save as writes a copy where the user chooses.
func (a *nativeApp) attachmentRowView(c *ui.Context, b *markdown.CodeBlockView) {
	ref := strings.TrimSpace(b.Code())
	id, ok := previewResourceID(ref)
	if !ok {
		return
	}
	row := a.previewRows[id]
	if row.kind != attachmentRow {
		return
	}
	rowEl := ui.Row(c.Key(attachmentRowKey{b.Index})).FillWidth().Gap(space3).AlignItems(ui.Center).Padding(space2, space3)
	wellCard(rowEl)
	rowEl.Children(func() {
		ui.Icon(c, row.icon).Size(20, 20).TextColor(inkSoft).Shrink(0)
		ui.Column(c).Grow(1).Gap(0).Children(func() {
			ui.Text(c, row.title).FontSize(sizeBody).TextColor(inkNavy).SingleLine().Ellipsis("…").Tooltip(row.title)
			ui.Text(c, formatAttachmentSize(row.size)).FontSize(sizeSmall).TextColor(inkSoft)
		})
		actionButton(c, "Open").Label("Open " + row.title).OnClick(func() { a.openLink(ref) })
		actionButton(c, "Save as").Label("Save a copy of " + row.title).OnClick(func() { a.saveAttachmentAs(id) })
	})
}

// attachmentRowKey identifies one file row across frames.
type attachmentRowKey struct {
	index int
}

// formatAttachmentSize is a file's size in the units a reader expects.
func formatAttachmentSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

// saveAttachmentAs copies a resource out of the vault to a path the user
// picks, under the name it carries. Nothing is launched, so this stays
// separate from Open.
func (a *nativeApp) saveAttachmentAs(id string) {
	resource, err := a.db.GetResource(id)
	if err != nil || resource == nil {
		a.saveErr = "That attachment is no longer in this vault."
		return
	}
	if resource.EncryptionApplied != 0 || resource.EncryptionBlobEncrypted != 0 {
		a.saveErr = "That attachment is encrypted and cannot be saved."
		return
	}
	name := filepath.Base(attachmentTitle(resource))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "attachment"
	}
	go func() {
		path, err := a.chooseAttachmentPath(name)
		if err == nil && path != "" {
			err = copyAttachmentFile(a.db.GetResourceFile(id), path)
		}
		mygo.RunOnMain(func() {
			if err != nil {
				a.saveErr = err.Error()
			}
			a.invalidateNow()
		})
	}()
}

func copyAttachmentFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(dst), ".attachment-*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(out.Name(), dst)
}

// chooseAttachmentPath asks for the destination of a saved copy, or uses the
// test seam when set. An empty path means the user cancelled.
func (a *nativeApp) chooseAttachmentPath(name string) (string, error) {
	if a.pickAttachmentSavePath != nil {
		return a.pickAttachmentSavePath(name)
	}
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Title:       "Save attachment",
		DefaultPath: name,
		ButtonLabel: "Save",
	})
}

// attachmentRowBlock is the fenced block a file row draws: its body is the
// reference the note wrote, which the row reads back to act on.
func attachmentRowBlock(ref string) string {
	return "\n```" + attachmentRowFence + "\n" + ref + "\n```\n"
}
