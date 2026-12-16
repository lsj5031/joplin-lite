package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/lsj5031/joplin-lite/internal/models"
	"github.com/lsj5031/joplin-lite/internal/store"
	jsync "github.com/lsj5031/joplin-lite/internal/sync"
	"github.com/lsj5031/joplin-lite/service"
)

const (
	// nativePageSize is how many note rows one request loads. Keyset paging
	// keeps the list's memory flat as the vault grows; Phase 0 loaded 500
	// rows at once to compare shells on the same snapshot.
	nativePageSize = 100
	// nativeLoadMoreScreens is how many screens of the note list before the
	// end of the loaded rows trigger the next page, so the rows are in
	// before the user reaches the bottom. nativeLoadMoreMinRows floors it
	// for a short list pane.
	nativeLoadMoreScreens = 2
	nativeLoadMoreMinRows = 24
	// nativeNotebookLimit is effectively "all notebooks": there are usually
	// far fewer than this.
	nativeNotebookLimit = 500
	// nativeSaveDelay is the autosave debounce. Typing resets the timer; the
	// write happens on the UI thread once the deadline passes.
	nativeSaveDelay = 500 * time.Millisecond
	// nativeSearchDelay is the search debounce. Relevance ranking costs more
	// than the old updated-time order: on a 1,000-note all-matching library a
	// ranked page measured ~5ms, and ~7ms through the trigram CJK index, where
	// the old order took ~0.4ms (store's Benchmarks/ListNoteSummaries*). A
	// keystroke-triggered reload would spend most of a frame per character on
	// a busy vault, so typing coalesces into one query per pause.
	nativeSearchDelay = 120 * time.Millisecond
	// conflictsRail is the notebook selection that shows Joplin's virtual
	// Conflicts notebook. It is not a folder ID.
	conflictsRail = "__conflicts__"
)

// nativeApp is the native workspace: notebooks, a paged note list, and the
// selected note as a Markdown editor or a rendered preview. It is a pure Go
// MyGO UI over service/, with no webview and no HTTP.
type nativeApp struct {
	svc *service.Service
	db  *store.DB

	dark      bool
	savedDark bool

	notebooks     []*models.Folder // flat, parents before children
	notebookTree  []*models.Folder // roots with Children
	notebookDepth map[string]int
	tags          []*models.Tag
	noteTags      []*models.Tag
	selectedTag   string
	notes         []*models.NoteSummary
	hasMore       bool
	cursor        string

	selectedNotebook string // "" is All notes
	selectedNote     int
	selectedID       string
	list             ui.ListState
	// selection is the multi-row choice, keyed by note ID. Selected stays the
	// row the editor follows; this is what bulk actions act on.
	selection         ui.Selection[string]
	bulkMoveOpen      bool
	confirmBulkDelete bool
	// bulkDeleteIDs and bulkDeleteCount are the rows the bulk delete dialog
	// named when it opened. The action deletes exactly these ids, so a reload
	// between the question and the answer cannot make it delete another set.
	bulkDeleteIDs   []string
	bulkDeleteCount int

	query string
	// searchApplied is the query the visible rows were loaded for. It trails
	// query across the typing debounce, so the rows, their highlights and the
	// empty state always describe the same result set.
	searchApplied   string
	searchDue       time.Time
	searchHighlight string
	// searchAllNotes lifts a search out of the chosen notebook or tag. It is
	// off by default: searching where you are is the useful default, and the
	// list header names the scope and toggles it.
	searchAllNotes bool
	sort           string
	sortOpen       bool
	// moveNoteID is the note the move menu was opened for. The menu acts on
	// that note even if the editor moved on underneath it.
	moveNoteID string

	savedSearches []savedSearch
	savedMenuOpen bool
	savedOpen     bool
	savedName     string
	savedErr      string
	savedDelete   string

	editing    bool
	note       *models.Note
	title      string
	body       string
	dirty      bool
	moveNotice string
	// undoMove remembers where the last moved notes came from, for the toast
	// that reverts the move. A move applies at once; this is its undo.
	undoMove []movedNote
	// undoSeq numbers the moves, so a toast only clears or reverts the move
	// it was made for.
	undoSeq int
	// listScroll and railScroll hold how far the two scrolling panes are
	// scrolled, so their bottom fade shows only when there is more below.
	// measured says a pane has had its first layout, which is when its
	// container first reports that overflow.
	listScroll   ui.ScrollState
	railScroll   ui.ScrollState
	listMeasured bool
	// listCheckPending requests one frame after a reload, so the list's
	// overflow is known before a short first page is filled.
	listCheckPending bool
	railMeasured     bool
	// settingsScroll and shortcutsScroll tell the modal scroll panes
	// whether their content continues below the bottom edge.
	settingsScroll    ui.ScrollState
	shortcutsScroll   ui.ScrollState
	settingsMeasured  bool
	shortcutsMeasured bool
	// pendingToasts are handed to the window on the next frame: a move happens
	// in an event handler, where the context is out of reach. It is a queue so
	// a second toast never clobbers one a just-finished action queued.
	pendingToasts []ui.Toast
	saveDue       time.Time
	saveTimer     *time.Timer
	// saveTries counts the attempts since the last successful save. It drives
	// the retry wait (half a second, doubling to eight), so a vault that
	// refuses gets one attempt per period instead of one per frame.
	saveTries int
	// keepAfterReload holds a row the person just chose while a search was
	// still settling, so the reload cannot open a different note.
	keepAfterReload string
	invalidate      func()
	// beep is the system alert sound. A menu action that a dialog refuses
	// plays it, so the choice does not look ignored. nil in headless tests.
	beep        func()
	savedAt     time.Time
	saveErr     string
	focusBody   bool
	focusSearch bool
	// railOutline is the notebook tree on MyGO's Outline; railRowSel is the
	// row it chose, and railOpenSeen marks notebooks already opened.
	railOutline    ui.OutlineState[string]
	railRowSel     int
	railChoiceID   string // the notebook the outline's choice last followed
	railOpenSeen   map[string]bool
	railGeneration uint64
	// find is the find bar of the open note: its query, the match it shows,
	// the match last shown (so a new one is selected once) and the row of the
	// preview it scrolls to.
	findOpen       bool
	findQuery      string
	findMatch      int
	findShown      string
	findTarget     *findHit
	findPreview    bool
	findPreviewRow int
	// findAnchor is the block the preview scrolls to for a match in a note
	// short enough to render as one view, and its version.
	findAnchor       int
	findAnchorOffset int
	findAnchorVer    uint64
	announcedStatus  map[string]string

	// JEX export/import. The work runs off the UI thread and reports through
	// backupBusy / backupNotice / backupErr; the pick* seams let tests avoid
	// native panels.
	backupBusy     string
	backupNotice   string
	backupErr      string
	importPath     string
	importPlan     *service.ImportResult
	confirmImport  bool
	pickExportPath func() (string, error)
	pickImportPath func() (string, error)
	// pickAttachmentSavePath is the test seam for Save as on a file row.
	pickAttachmentSavePath func(name string) (string, error)
	// pickImportFolder is the test seam for the Markdown folder picker.
	pickImportFolder func() (string, error)
	// mdImportOpen and mdImportResult are the folder import's result dialog.
	mdImportOpen   bool
	mdImportResult *service.MarkdownImportResult

	todo          bool
	confirmDelete bool
	deleteNoteID  string
	noteMenuOpen  bool
	moveOpen      bool
	moveFilter    string
	conflictCount int

	// settings is the dialog's draft; the Sync target picker writes its field.
	settingsOpen    bool
	syncDetailsOpen bool
	settings        desktopSettings
	settingsErr     string
	settingsReveal  bool
	settingsCopied  bool
	loadSettings    func() desktopSettings
	applySettings   func(desktopSettings) error

	// The Dropbox card's sign-in state. The flow runs off the UI thread, so
	// it reports back through the channels the dialog drains each frame.
	settingsDropboxConnected bool
	settingsDropboxAccount   string
	settingsDropboxErr       string
	settingsDropboxBusy      bool
	settingsDropboxCancel    context.CancelFunc
	settingsDropboxOpen      chan string
	settingsDropboxDone      chan dropboxDone
	// settingsDropboxName carries the account name a delayed lookup found. It
	// has its own channel so a late answer never looks like a finished sign-in.
	settingsDropboxName chan string
	// A nil draft means unchanged. A draft with no token means Disconnect.
	settingsDropboxDraft *dropboxDone
	// dropbox is the vault's token store and the OAuth flow; tests replace it.
	dropbox dropboxLink
	// openURL opens the sign-in page; tests replace it so a headless run never
	// starts a browser.
	openURL func(c *ui.Context, url string)

	tagMenuOpen             bool
	tagFilter               string
	tagOpen                 bool
	tagRename               bool
	tagAttachNote           bool
	tagTitle                string
	tagErr                  string
	confirmDeleteTag        bool
	resolveConflict         bool
	conflictOriginal        *models.Note
	pickAttachmentPaths     func() ([]string, error)
	pendingInsert           string
	pendingOpen             string
	notebookOpen            bool
	notebookRename          bool
	notebookTitle           string
	notebookParent          string
	notebookCandidateParent string
	notebookErr             string
	confirmDeleteNotebook   bool
	notebookBlocked         bool

	// history is the visited note IDs, ending at histPos. Moving between
	// notes records a step; walking history itself does not.
	history   []string
	histPos   int
	restoring bool

	// noteHistory is the local snapshot dialog: the rows, the version open in
	// it, and the last load error.
	historyOpen  bool
	historyItems []*models.NoteHistory
	historyPick  *models.NoteHistory
	// Copy the note so later edits cannot change the restore baseline.
	historyBase models.Note
	// confirmRestoreDraft asks first when a failed save left a draft in the
	// editor, so a restore never writes over text that was never stored.
	confirmRestoreDraft bool
	draftRestore        *models.NoteHistory
	// draftRestoreWhat names the parts of the draft a restore would replace
	// ("the title", "the body", or both), so the question says which.
	draftRestoreWhat string
	historyErr       string

	// be is the in-process backend; nil in headless tests. Polling stays alive
	// while configured, including between automatic passes.
	be *backend
	// syncOverride stands in for the backend's sync state when a headless
	// render needs the footer's failure states without a network target.
	syncOverride *syncSnapshot
	syncWatch    bool
	syncPoll     *time.Timer
	syncRevision uint64

	// narrow is whether the window is below DESIGN.md's breakpoint, where the
	// rail becomes a slide-over and the list and editor swap as single views.
	// narrowEditor is which of the two shows; railOpen is the slide-over.
	narrow       bool
	narrowEditor bool
	railOpen     bool
	// railFocus is whether the keyboard is in the notebook rail this frame, so
	// the rail and the list agree on which chosen row carries the strong state
	// and which one sits quiet.
	railFocus bool
	railW     float32
	listW     float32
	panes     paneWidths

	// Inline double-click / context-menu rename state for sidebar rows.
	inlineRenameKind  string
	inlineRenameID    string
	inlineRenameTitle string

	// Pagination feedback when loading additional pages in the note list.
	loadedFrom        int
	lastLoadedCount   int
	loadedAt          time.Time
	inlineRenameFocus bool

	// Spotlight-style command & quick-open palette state.
	paletteOpen         bool
	paletteQuery        string
	paletteEntries      []paletteEntry
	paletteResultsQuery string
	paletteIndex        int
	paletteFocus        bool

	// shortcutsOpen is the keyboard reference dialog (F1 or Cmd/Ctrl+/).
	shortcutsOpen bool

	// welcome is the first-run card; welcomeDecided marks that the check ran.
	// welcomeSettings asks the next Settings frame to scroll to Synchronization.
	welcomeDecided  bool
	welcomeOpen     bool
	welcomeSettings bool
	// confirmRemoveSample is the sample notebook's delete confirmation.
	confirmRemoveSample bool
	// sampleRemoval is what that confirmation will delete, worked out when it
	// opens so the message can name the counts.
	sampleRemoval *sampleRemovalPlan
	// removeSampleItem is the File menu item, kept so its enabled state can
	// follow the sample notebook through the session.
	removeSampleItem *mygo.MenuItem
	// syncNowItem is disabled while the sync target is off, and follows a
	// target chosen in Settings.
	syncNowItem *mygo.MenuItem
	// tour is the Quick tour: its dialog and the step it shows.
	tourOpen bool
	tourStep int

	// target is the sync target the status strip's line runs to, set from the
	// settings once they are known.
	target    int
	targetSet bool

	md              *markdown.Options
	imageCache      *decodedImageCache
	mermaid         *mermaidCache // the diagrams this session parsed, by source and appearance
	pdf             pdfRenderer
	loadImagePage   func(string, int) (ui.ImageSource, error)
	pdfPages        map[string]int // image reference → selected zero-based page in this note
	pdfRevision     int
	mdTheme         *markdown.Theme
	mdThemeDark     bool
	mdThemeBodySize float32
	previewDoc      *parser.Document
	attachmentMD    *markdown.Options // owns the nested Markdown image cache for this note
	previewRaw      string
	previewBody     string
	// previewScroll is the short preview's place, so a find can move it.
	previewScroll ui.ScrollState
	// previewListScroll and writingScroll track the long preview's list and
	// the writing surface, so their edge fades follow the visible content.
	previewListScroll   ui.ScrollState
	writingScroll       ui.ScrollState
	previewChunks       []string
	previewChunkStarts  []int
	previewChunkTops    []float32
	previewPreserveBody string
	previewLines        []int                        // raw offset of each preview line, when blocks added lines
	previewRows         map[string]attachmentPreview // file rows this preview shows, by resource id
	previewList         ui.ListState
	previewReady        bool
	wordCountBody       string
	wordCountVal        int
	wordCountReady      bool
	metrics             *uiMetrics

	// titleFocus is the note title field, so closing the find bar can return
	// the focus to it in the reading view.
	titleFocus ui.Handle
}

// targetLabel names the sync target for the status strip: the backend's own
// configuration while one is running (a target change rebuilds the backend),
// else the settings the dialog loaded, else nothing.
func (a *nativeApp) targetLabel() string {
	if a.be != nil && a.be.cfg != nil {
		target := a.be.cfg.SyncTarget
		if a.be.cfg.NoSync {
			target = targetOff
		}
		return targetLabel(target)
	}
	if a.targetSet {
		return targetLabel(a.target)
	}
	return targetLabel(targetOff)
}

func newNativeApp(db *store.DB) *nativeApp {
	bootStart := time.Now()
	dark := loadDarkSetting(db)
	app := &nativeApp{
		svc:          service.New(db),
		db:           db,
		dark:         dark,
		savedDark:    dark,
		selectedNote: -1,
		railRowSel:   -1,
		railW:        railWidth,
		listW:        listWidth,
		metrics:      newUIMetrics(),
	}
	app.openURL = func(c *ui.Context, url string) { c.OpenURL(url) }
	// The token lives beside the profile the backend reads it from.
	app.dropbox = vaultDropbox{dataDir: func() string {
		if app.be != nil && app.be.cfg != nil && !app.officialDropbox() {
			return app.be.cfg.DataDir
		}
		return ""
	}}
	// Screenshot attachments can decode to hundreds of MB; load one at a time.
	var imageMu sync.Mutex
	images := newDecodedImageCache()
	app.imageCache = images
	app.loadImagePage = func(ref string, page int) (ui.ImageSource, error) {
		imageMu.Lock()
		defer imageMu.Unlock()
		start := time.Now()
		var key, mime string
		var data []byte
		var attr slog.Attr
		if id, ok := strings.CutPrefix(ref, ":/"); ok {
			if len(id) != 32 {
				return nil, fmt.Errorf("not a Joplin resource reference")
			}
			if _, err := hex.DecodeString(id); err != nil {
				return nil, err
			}
			resource, err := db.GetResource(id)
			if err != nil {
				return nil, err
			}
			if resource == nil || resource.EncryptionApplied != 0 || resource.EncryptionBlobEncrypted != 0 {
				return nil, fmt.Errorf("resource is missing or encrypted")
			}
			// Sync can deliver metadata and blob bytes in either order.
			path := db.GetResourceFile(id)
			info, err := os.Stat(path)
			if err != nil {
				return nil, err
			}
			mime = resource.Mime
			key = fmt.Sprintf("%s:%d:%d:%d:%t", id, resource.BlobUpdatedTime, info.Size(), info.ModTime().UnixNano(), strings.EqualFold(mime, "image/svg+xml"))
			if page != 0 {
				key += fmt.Sprintf(":page:%d", page)
			}
			if src, ok := images.get(key); ok {
				return src, nil
			}
			// PDF pages share the decoded image cache with other attachments.
			if isPDFResource(resource) {
				file, err := os.Open(path)
				if err != nil {
					return nil, err
				}
				defer file.Close()
				src, pages, err := app.pdf.page(file, info.Size(), page)
				app.metrics.observeAttrs(spanLoadImage, start, attr, slog.Int("bytes", int(info.Size())))
				if err != nil {
					return nil, err
				}
				app.pdf.documents.Store(ref, pdfDocument{title: resource.Title, pages: pages})
				images.put(key, src)
				return src, nil
			}
			data, err = os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			attr = slog.String("resource_id", id)
		} else if strings.HasPrefix(ref, "data:image/") {
			digest := sha256.Sum256([]byte(ref))
			key = string(digest[:])
			if src, ok := images.get(key); ok {
				return src, nil
			}
			var err error
			mime, data, err = decodeImageDataURL(ref)
			if err != nil {
				return nil, err
			}
			attr = slog.String("source", "data")
		} else {
			return nil, fmt.Errorf("not a Joplin resource reference or image data URL")
		}
		src, err := decodeImageData(data, mime)
		app.metrics.observeAttrs(spanLoadImage, start, attr, slog.Int("bytes", len(data)))
		if err == nil {
			images.put(key, src)
		}
		return src, err
	}
	app.md = &markdown.Options{LoadImage: func(ref string) (ui.ImageSource, error) { return app.loadImagePage(ref, 0) }}
	app.reloadNotebooks()
	app.reloadTags()
	app.loadSavedSearches()
	app.reloadNotes()
	app.remember(app.selectedID)
	app.metrics.observeAttrs(spanBoot, bootStart,
		slog.Int("notebooks", len(app.notebooks)),
		slog.Int("tags", len(app.tags)),
		slog.Int("notes", len(app.notes)),
	)
	return app
}

// decodeImageDataURL decodes an inline image. The web clipper keeps images
// whose URLs are gated as data URLs, so the preview reads the embedded bytes
// instead of fetching the page again.
func decodeImageDataURL(ref string) (string, []byte, error) {
	meta, payload, ok := strings.Cut(strings.TrimPrefix(ref, "data:"), ",")
	if !ok {
		return "", nil, fmt.Errorf("invalid image data URL")
	}
	mime, params, _ := strings.Cut(meta, ";")
	if !strings.HasPrefix(mime, "image/") {
		return "", nil, fmt.Errorf("data URL is not an image")
	}
	payload, err := url.PathUnescape(payload)
	if err != nil {
		return "", nil, fmt.Errorf("invalid image data URL: %w", err)
	}
	if strings.Contains(";"+params, ";base64") {
		data, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return "", nil, fmt.Errorf("invalid base64 image data: %w", err)
		}
		return mime, data, nil
	}
	return mime, []byte(payload), nil
}

// decodeImageData decodes a resource or inline image, bounded to the page
// width and to the texture limit of the supported Windows GPUs.
func decodeImageData(data []byte, mime string) (ui.ImageSource, error) {
	if strings.EqualFold(mime, "image/svg+xml") {
		return parseSVGAttachment(data)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// The page is 700 DIPs wide. Keep 2x detail, but fit every supported
	// Windows GPU's 8192px texture limit, including very tall screenshots.
	scale := min(1.0, 1400.0/float64(config.Width), 8192.0/float64(config.Height))
	if scale == 1 {
		// This decoder keeps only pixels, so cached bitmaps release the input bytes.
		return ui.DecodeBitmapScaled(data, 8192)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	preview := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(config.Width)*scale)), max(1, int(float64(config.Height)*scale))))
	draw.ApproxBiLinear.Scale(preview, preview.Bounds(), decoded, decoded.Bounds(), draw.Src, nil)
	return ui.NewBitmap(preview), nil
}

func (a *nativeApp) reloadNotebooks() {
	start := time.Now()
	tree, err := a.svc.NotebookTree()
	if err != nil {
		return
	}
	a.notebookTree = tree
	// New rows: the outline walks the tree again instead of every frame.
	a.railGeneration++
	if a.railGeneration == 0 {
		a.railGeneration = 1
	}
	a.paletteEntries = nil
	a.notebooks = nil
	a.notebookDepth = make(map[string]int)
	var walk func(nodes []*models.Folder, depth int)
	walk = func(nodes []*models.Folder, depth int) {
		for _, f := range nodes {
			a.notebookDepth[f.ID] = depth
			a.notebooks = append(a.notebooks, f)
			walk(f.Children, depth+1)
		}
	}
	walk(tree, 0)
	if a.selectedNotebook != "" && a.selectedNotebook != conflictsRail && a.notebookByID(a.selectedNotebook) == nil {
		a.selectedNotebook = ""
	}
	a.reloadConflictCount()
	a.metrics.observeAttrs(spanReloadNotebooks, start,
		slog.Int("notebooks", len(a.notebooks)),
		slog.Int("conflicts", a.conflictCount),
	)
}

// queueToast adds a toast for the next frame to show. Toasts queue instead of
// replacing each other, so two quick actions keep both undos.
func (a *nativeApp) queueToast(t ui.Toast) {
	a.pendingToasts = append(a.pendingToasts, t)
}

func (a *nativeApp) reloadConflictCount() {
	if page, err := a.svc.ListNoteSummaries(service.NoteFilter{ConflictOnly: true, Page: service.Page{Limit: nativePageSize}}); err == nil {
		a.conflictCount = len(page.Notes)
	}
}

func (a *nativeApp) reloadTags() {
	start := time.Now()
	page, err := a.svc.ListTags(service.Page{Limit: nativeNotebookLimit})
	if err != nil {
		return
	}
	a.tags = page.Tags
	if a.selectedTag != "" && a.tagByID(a.selectedTag) == nil {
		a.selectedTag = ""
	}
	a.metrics.observeAttrs(spanReloadTags, start, slog.Int("tags", len(a.tags)))
}

func (a *nativeApp) tagByID(id string) *models.Tag {
	for _, tag := range a.tags {
		if tag.ID == id {
			return tag
		}
	}
	return nil
}

func (a *nativeApp) openNewTag() {
	a.tagMenuOpen = false
	a.tagRename = false
	a.tagAttachNote = false
	a.tagTitle = ""
	a.tagErr = ""
	a.tagOpen = true
}

func (a *nativeApp) openNewTagForNote() {
	a.openNewTag()
	a.tagAttachNote = a.note != nil
}

func (a *nativeApp) openRenameTag() {
	tag := a.tagByID(a.selectedTag)
	if tag == nil {
		return
	}
	a.tagRename = true
	a.tagAttachNote = false
	a.tagTitle = tag.Title
	a.tagErr = ""
	a.tagOpen = true
}

func (a *nativeApp) submitTag() {
	title := strings.TrimSpace(a.tagTitle)
	if title == "" {
		a.tagErr = "Give the tag a name."
		return
	}
	if a.tagRename {
		tag := a.tagByID(a.selectedTag)
		if tag == nil {
			a.tagErr = "That tag no longer exists."
			return
		}
		updated := *tag
		updated.Title = title
		if err := a.svc.UpdateTag(&updated); err != nil {
			a.tagErr = err.Error()
			return
		}
	} else {
		tag := &models.Tag{Title: title}
		if err := a.svc.CreateTag(tag); err != nil {
			a.tagErr = err.Error()
			return
		}
		if a.tagAttachNote && a.note != nil {
			a.flush()
			if err := a.svc.AddTag(a.note.ID, tag.ID); err != nil {
				a.saveErr = err.Error()
			}
		}
	}
	a.tagOpen = false
	a.tagAttachNote = false
	a.tagErr = ""
	a.reloadTags()
	a.reloadNoteTags()
}

func (a *nativeApp) deleteTag() {
	id := a.selectedTag
	if id == "" {
		return
	}
	if err := a.svc.DeleteTag(id); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.selectedTag = ""
	a.selectedID = ""
	a.reloadTags()
	a.reloadNotes()
	a.reloadNoteTags()
}

// tagDialogs draws the create/rename modal and the delete confirmation.
func (a *nativeApp) tagDialogs(c *ui.Context, t *ui.Theme) {
	a.modal(c, "tag", &a.tagOpen, func() {
		title, action := "New tag", "Create"
		if a.tagRename {
			title, action = "Rename tag", "Save"
		}
		ui.Text(c, title).FontSize(scaledText(c, 17)).Bold()
		input := ui.TextInput(c.Key("tag-name"), &a.tagTitle).
			Placeholder("Tag name").
			Label("Tag name").
			Width(280).
			AutoFocus()
		if input.Changed() {
			a.tagErr = ""
		}
		if input.Submitted() {
			a.submitTag()
		}
		if a.tagErr != "" {
			message := ui.Text(c, a.tagErr).FontSize(scaledText(c, 12)).TextColor(t.Danger).Role(ui.RoleAlert)
			if strings.TrimSpace(a.tagTitle) == "" {
				input.Invalid(true).ErrorMessage(message)
			}
		}
		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").Clicked() {
				a.tagOpen = false
			}
			if dialogPrimary(c, action, actionTheme).Clicked() {
				a.submitTag()
			}
		})
	})
	if a.confirmDialog(c, "delete-tag", dangerTheme, &a.confirmDeleteTag, "Delete tag?",
		"This removes the tag from every note on this device and queues the deletion for sync.",
		"Delete tag") == 1 {
		a.deleteTag()
	}
}

func (a *nativeApp) reloadNoteTags() {
	if a.note == nil {
		a.noteTags = nil
		return
	}
	tags, err := a.svc.NoteTags(a.note.ID)
	if err != nil {
		return
	}
	a.noteTags = tags
}

func (a *nativeApp) hasNoteTag(id string) bool {
	for _, tag := range a.noteTags {
		if tag.ID == id {
			return true
		}
	}
	return false
}

// toggleTag adds or removes a tag on the open note.
func (a *nativeApp) toggleTag(id string) {
	if a.note == nil {
		return
	}
	a.flush()
	var err error
	if a.hasNoteTag(id) {
		err = a.svc.RemoveTag(a.note.ID, id)
	} else {
		err = a.svc.AddTag(a.note.ID, id)
	}
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	a.reloadNoteTags()
	if a.selectedTag != "" {
		a.reloadNotes()
	}
}

func (a *nativeApp) notebookByID(id string) *models.Folder {
	for _, nb := range a.notebooks {
		if nb.ID == id {
			return nb
		}
	}
	return nil
}

func (a *nativeApp) notebookHasChildren(id string) bool {
	for _, nb := range a.notebooks {
		if nb.ParentID == id {
			return true
		}
	}
	return false
}

// scopeFilter limits a request to the rail's current choice: the chosen tag,
// the chosen notebook, or the conflicts view.
func (a *nativeApp) scopeFilter(f *service.NoteFilter) {
	switch {
	case a.selectedNotebook == conflictsRail:
		f.ConflictOnly = true
	case a.selectedTag != "":
		f.TagID = a.selectedTag
	case a.selectedNotebook != "":
		f.FolderID = a.selectedNotebook
	}
}

// searchScopeName names the notebook or tag a scoped search is limited to.
func (a *nativeApp) searchScopeName() (string, bool) {
	switch {
	case a.selectedNotebook == conflictsRail:
		return "Conflicts", true
	case a.selectedTag != "":
		if tag := a.tagByID(a.selectedTag); tag != nil {
			return "# " + tag.Title, true
		}
	case a.selectedNotebook != "":
		if nb := a.notebookByID(a.selectedNotebook); nb != nil {
			return nb.Title, true
		}
	}
	return "", false
}

func (a *nativeApp) noteFilter(cursor string) service.NoteFilter {
	f := service.NoteFilter{
		Page:   service.Page{Limit: nativePageSize},
		Cursor: cursor,
		Query:  a.searchApplied,
		Sort:   a.sort,
	}
	if a.searchApplied == "" || !a.searchAllNotes {
		a.scopeFilter(&f)
	}
	return f
}

// reloadNotes refreshes the loaded pages for the current filter, keeping the
// selected note when it is still in the results.
func (a *nativeApp) reloadNotes() {
	a.searchDue = time.Time{}
	// A rail switch clears selectedID before reloading; old list rows must not
	// stay in the bulk selection in the new view.
	if a.selectedID == "" {
		a.selection.Clear()
	}
	previous := a.searchApplied
	a.searchApplied = a.query
	if a.query == "" {
		a.searchAllNotes = false
	}
	if !a.reloadNoteRows() {
		a.searchApplied = previous
		return
	}
	if previous != a.searchApplied {
		a.searchHighlight = store.SearchHighlightTerms(a.searchApplied)
	}
	idx := a.rowOf(a.selectedID)
	// A row chosen while a search was still typing stays open even when the
	// new result set does not hold it: the click must not be undone.
	keepOpen := a.keepAfterReload != "" && a.keepAfterReload == a.selectedID
	a.keepAfterReload = ""
	if idx < 0 && len(a.notes) > 0 && !keepOpen {
		idx = 0
	}
	a.selectedNote = idx
	if idx == 0 {
		a.list.ScrollTo(0, ui.Start)
	} else if idx > 0 {
		a.list.ScrollIntoView(idx)
	}
	// Keep the open document when the search has no results.
	if idx >= 0 || a.query == "" || a.note == nil {
		a.loadNote()
	}
}

// reloadNoteRows refreshes the loaded pages independently of the open editor.
func (a *nativeApp) reloadNoteRows() bool {
	start := time.Now()
	pages := 1
	page, err := a.svc.ListNoteSummaries(a.noteFilter(""))
	if err != nil {
		a.saveErr = err.Error()
		return false
	}
	// Preserve the loaded window so a palette result on a later page does not
	// disappear on the next sync refresh.
	for page.HasMore && page.NextCursor != "" && len(page.Notes) < len(a.notes) {
		next, err := a.svc.ListNoteSummaries(a.noteFilter(page.NextCursor))
		if err != nil {
			a.saveErr = err.Error()
			return false
		}
		pages++
		page.Notes = append(page.Notes, next.Notes...)
		page.HasMore, page.NextCursor = next.HasMore, next.NextCursor
	}
	a.notes = page.Notes
	a.paletteEntries = nil
	a.hasMore, a.cursor = page.HasMore, page.NextCursor
	a.loadedFrom = 0
	a.lastLoadedCount = 0
	a.listCheckPending = a.hasMore && a.cursor != ""
	if a.selectedNotebook == conflictsRail && a.query == "" {
		a.conflictCount = len(a.notes)
	}
	a.pruneSelection()

	a.metrics.observeAttrs(spanReloadNotes, start,
		slog.Int("rows", len(a.notes)),
		slog.Int("pages", pages),
		slog.Int("query_len", len(a.query)),
	)
	return true
}

// pruneSelection drops chosen keys the current rows no longer show, so the
// bulk bar never counts notes that a filter or reload hid.
func (a *nativeApp) pruneSelection() {
	if a.selection.Len() == 0 {
		return
	}
	visible := make(map[string]bool, len(a.notes))
	for _, n := range a.notes {
		visible[n.ID] = true
	}
	var stale []string
	for id := range a.selection.All() {
		if !visible[id] {
			stale = append(stale, id)
		}
	}
	for _, id := range stale {
		a.selection.Remove(id)
	}
}

// loadMore appends the next keyset page without moving the selection or the
// scroll position, and triggers entrance feedback for the new batch. It
// reports whether the page request succeeded, so a retry loop can stop on an
// error instead of spinning.
func (a *nativeApp) loadMore(now time.Time) bool {
	if !a.hasMore || a.cursor == "" {
		return false
	}
	start := time.Now()
	page, err := a.svc.ListNoteSummaries(a.noteFilter(a.cursor))
	if err != nil {
		a.saveErr = err.Error()
		return false
	}
	firstNew := len(a.notes)
	if len(page.Notes) > 0 {
		a.notes = append(a.notes, page.Notes...)
		a.loadedFrom = firstNew
		a.lastLoadedCount = len(page.Notes)
		a.loadedAt = now
	}
	// An empty page or a missing cursor is the end, even if the server still
	// claims another page: paging must not loop on it.
	if len(page.Notes) == 0 || !page.HasMore || page.NextCursor == "" {
		a.hasMore, a.cursor = false, ""
	} else {
		a.hasMore, a.cursor = true, page.NextCursor
	}
	a.metrics.observeAttrs(spanLoadMore, start,
		slog.Int("loaded", len(page.Notes)),
		slog.Int("total_rows", len(a.notes)),
	)
	return true
}

// loadNote flushes pending edits before switching, then loads the selected
// row. Selecting the note already open is a no-op, so search reloads do not
// reset the editor.
func (a *nativeApp) loadNote() {
	if a.selectedNote < 0 || a.selectedNote >= len(a.notes) {
		if !a.flushBeforeTransition() {
			return
		}
		a.note = nil
		a.selectedID = ""
		a.noteMenuOpen = false
		a.title, a.body = "", ""
		a.dirty = false
		a.todo = false
		a.noteTags = nil
		return
	}
	a.showNote(a.notes[a.selectedNote].ID)
	if !a.restoring && !a.dirty {
		a.remember(a.selectedID)
	}
}

// showNote loads a note by ID and selects its row when it is visible. It
// flushes pending edits first and never records history.
func (a *nativeApp) showNote(id string) {
	if id == "" {
		return
	}
	if !a.noteInRows(id) || a.note != nil && a.note.ID != id {
		// The move menu belongs to the note it was opened for.
		a.moveOpen = false
		a.moveNoteID = ""
	}
	if a.note != nil && a.note.ID == id {
		a.selectedID = id
		a.selectedNote = -1
		for i, row := range a.notes {
			if row.ID == id {
				a.selectedNote = i
				break
			}
		}
		return
	}
	if !a.flushBeforeTransition() {
		return
	}
	start := time.Now()
	note, err := a.svc.GetNote(id)
	if err != nil || note == nil {
		return
	}
	// The list owns its selection while its rows navigate. Any other note
	// change leaves no old row behind in the bulk selection.
	if !a.selection.Has(id) {
		a.selection.Clear()
	}
	// Markdown caches decoded images; release the previous note's cache.
	if len(a.pdfPages) != 0 {
		a.md.LoadImage = func(ref string) (ui.ImageSource, error) { return a.loadImagePage(ref, 0) }
	}
	a.md = &markdown.Options{LoadImage: a.md.LoadImage, OnLink: a.md.OnLink}
	a.pdfPages = nil
	a.pdfRevision = 0
	a.previewRaw = ""
	a.previewBody = ""
	a.previewScroll = ui.ScrollState{}
	a.previewListScroll = ui.ScrollState{}
	a.writingScroll = ui.ScrollState{}
	a.previewChunks = nil
	a.previewChunkStarts = nil
	a.previewChunkTops = nil
	a.previewPreserveBody = ""
	a.previewReady = false
	a.wordCountBody = ""
	a.wordCountReady = false
	a.note = note
	a.selectedID = id
	a.noteMenuOpen = false
	a.title, a.body = note.Title, note.Body
	a.editing = false
	a.focusBody = false
	// A newly opened note shows its own first match.
	a.findShown = ""
	a.findPreview = false
	a.findTarget = nil
	a.dirty = false
	a.saveErr = ""
	a.todo = note.IsTodo != 0
	a.reloadNoteTags()
	a.selectedNote = -1
	for i, row := range a.notes {
		if row.ID == id {
			a.selectedNote = i
			break
		}
	}
	a.metrics.observeAttrs(spanShowNote, start,
		slog.Int("body_bytes", len(a.body)),
		slog.Int("tags", len(a.noteTags)),
	)
}

// remember makes id the current history step, dropping any forward steps.
func (a *nativeApp) remember(id string) {
	if id == "" {
		return
	}
	if a.histPos >= 0 && a.histPos < len(a.history) && a.history[a.histPos] == id {
		return
	}
	if a.histPos+1 < len(a.history) {
		a.history = append(a.history[:a.histPos+1], id)
	} else {
		a.history = append(a.history, id)
	}
	a.histPos = len(a.history) - 1
}

// rowOf returns the row showing id, or -1 when the current page of rows does
// not include it.
func (a *nativeApp) rowOf(id string) int {
	for i := range a.notes {
		if a.notes[i].ID == id {
			return i
		}
	}
	return -1
}

// noteInRows reports whether id is in the current page of the list.
func (a *nativeApp) noteInRows(id string) bool { return a.rowOf(id) >= 0 }

// historyShortcuts walks the note history with the keyboard. MyGO keeps Alt
// and an arrow for a focused editor on macOS, where that is word-by-word
// caret movement in every native text field, so there the reported binding is
// the browser convention Cmd+[ / Cmd+]; Alt+Left/Right still work wherever no
// text input has the keyboard.
func (a *nativeApp) historyShortcuts(c *ui.Context) {
	if runtime.GOOS == "darwin" {
		if c.Shortcut(ui.Cmd, ui.KeyBracketLeft) {
			a.goHistory(-1)
		}
		if c.Shortcut(ui.Cmd, ui.KeyBracketRight) {
			a.goHistory(1)
		}
	}
	if c.Shortcut(ui.Alt, ui.KeyLeft) {
		a.goHistory(-1)
	}
	if c.Shortcut(ui.Alt, ui.KeyRight) {
		a.goHistory(1)
	}
}

// historyHint is the shortcut Back and Forward advertise in their tooltips:
// the key that works from the note editor, which owns Alt and an arrow on
// macOS.
func historyHint(forward bool) string {
	if runtime.GOOS == "darwin" {
		if forward {
			return "Forward (Cmd+])"
		}
		return "Back (Cmd+[)"
	}
	if forward {
		return "Forward (Alt+Right)"
	}
	return "Back (Alt+Left)"
}

// goHistory moves delta steps through the visited notes. When the target is
// hidden by the current filters, it falls back to All notes or Conflicts so
// the note can be shown again with a matching selected row.
func (a *nativeApp) goHistory(delta int) {
	if !a.flushBeforeTransition() {
		return
	}
	for {
		pos := a.histPos + delta
		if pos < 0 || pos >= len(a.history) {
			return
		}
		id := a.history[pos]
		note, err := a.svc.GetNote(id)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		if note == nil {
			// A note that is gone is not a step: drop it and look further in
			// the same direction, so Back never spends itself on nothing.
			a.dropFromHistory(pos)
			continue
		}
		a.histPos = pos
		if !a.noteInRows(id) {
			a.query = ""
			a.selectedNotebook = ""
			if note.IsConflict != 0 {
				a.selectedNotebook = conflictsRail
			}
			a.selectedTag = ""
			a.restoring = true
			a.reloadNotes()
			a.restoring = false
		}
		if a.note == nil || a.note.ID != id {
			a.showNote(id)
		}
		return
	}
}

// dropFromHistory removes one visited step and keeps the cursor on the note it
// was showing.
func (a *nativeApp) dropFromHistory(pos int) {
	a.history = append(a.history[:pos], a.history[pos+1:]...)
	if pos < a.histPos {
		a.histPos--
	}
	if a.histPos >= len(a.history) {
		a.histPos = max(0, len(a.history)-1)
	}
}

// markDirty records an edit and arms the debounce timer. The timer only asks
// for a frame: the write stays on the UI thread, as the store expects.
func (a *nativeApp) markDirty() {
	start := time.Now()
	a.dirty = true
	if a.note != nil {
		for _, row := range a.notes {
			if row.ID == a.note.ID {
				row.Title = a.title
				row.Excerpt = excerpt(a.body)
				break
			}
		}
	}
	a.saveTries = 0
	a.scheduleSave(nativeSaveDelay)
	a.metrics.observeAttrs(spanMarkDirty, start, slog.Int("body_bytes", len(a.body)))
}

func (a *nativeApp) scheduleSave(wait time.Duration) {
	a.saveDue = time.Now().Add(wait)
	if a.invalidate == nil {
		return
	}
	if a.saveTimer == nil {
		a.saveTimer = time.AfterFunc(wait, a.invalidate)
		return
	}
	a.saveTimer.Reset(wait)
}

// tick saves the note when its debounce deadline has passed.
func (a *nativeApp) tick() {
	if a.dirty && !time.Now().Before(a.saveDue) {
		a.flush()
	}
}

// A row or filter may have changed selection before the editor gets to save.
func (a *nativeApp) flushBeforeTransition() bool {
	a.flush()
	if a.dirty && a.note != nil {
		a.selectedID = a.note.ID
		a.selectedNote = a.rowOf(a.note.ID)
	}
	return !a.dirty
}

func (a *nativeApp) onClose(e *mygo.CloseEvent) {
	if !a.flushBeforeTransition() {
		e.PreventDefault()
		if a.invalidate != nil {
			a.invalidate()
		}
	}
}

// flush writes the editor's title and body if they changed. It is safe to
// call when there is nothing to save.
func (a *nativeApp) flush() {
	if !a.dirty || a.note == nil {
		return
	}
	start := time.Now()
	n, err := a.svc.SaveEditorText(a.note, a.title, a.body)
	if err != nil {
		a.saveErr = err.Error()
		// One attempt per period: a frame-by-frame retry writes nothing and
		// hammers a vault that is not ready.
		a.saveTries++
		wait := nativeSaveDelay << min(a.saveTries-1, 4)
		a.scheduleSave(wait)
		return
	}
	a.saveTries = 0
	a.note = n
	a.title, a.body = n.Title, n.Body
	a.todo = n.IsTodo != 0
	a.dirty = false
	a.paletteEntries = nil
	a.savedAt = time.Now()
	a.saveErr = ""
	if a.searchApplied != "" {
		if a.reloadNoteRows() {
			a.selectedNote = a.rowOf(n.ID)
		}
	} else if i := a.rowOf(n.ID); i >= 0 {
		row := a.notes[i]
		row.Title = n.Title
		row.Excerpt = excerpt(n.Body)
		row.UpdatedTime = n.UpdatedTime
	}
	a.metrics.observeAttrs(spanFlushSave, start, slog.Int("body_bytes", len(n.Body)))
	// A saved change is a real local change: queue a sync now instead of
	// leaving the footer on "Synced" until the ten-minute ticker.
	a.requestSync()
}

// newNote creates a note in the selected notebook (or the first one) and
// opens it for editing.
func (a *nativeApp) newNote() {
	if !a.flushBeforeTransition() {
		return
	}
	if a.selectedNotebook == conflictsRail {
		a.selectedNotebook = ""
	}
	parent := a.selectedNotebook
	if parent == "" {
		if len(a.notebooks) == 0 {
			folder := &models.Folder{Title: "Notes"}
			if err := a.svc.CreateNotebook(folder); err != nil {
				a.saveErr = err.Error()
				return
			}
			a.reloadNotebooks()
			parent = folder.ID
		} else {
			parent = a.notebooks[0].ID
		}
	}
	note := &models.Note{ParentID: parent}
	if err := a.svc.CreateNote(note); err != nil {
		a.saveErr = err.Error()
		return
	}
	if a.selectedTag != "" {
		if err := a.svc.AddTag(note.ID, a.selectedTag); err != nil {
			a.saveErr = err.Error()
		}
	}
	a.query = ""
	a.selection.Clear()
	a.selectedID = note.ID
	a.note = nil
	a.dirty = false
	a.reloadNotebooks()
	a.reloadNotes()
	a.editing = true
	a.focusBody = true
	a.remember(note.ID)
}

// moveTo moves the open note to another notebook. When that removes it from
// the current notebook view, the next note in the view is opened.
func (a *nativeApp) moveTo(folderID string) {
	if a.note != nil && a.note.ParentID != folderID {
		a.moveNotes([]string{a.note.ID}, folderID)
	}
}

func (a *nativeApp) openNewNotebook() {
	a.notebookRename = false
	a.notebookParent = a.selectedNotebook
	if a.notebookParent == conflictsRail {
		a.notebookParent = ""
	}
	a.notebookCandidateParent = a.notebookParent
	a.notebookTitle = ""
	a.notebookErr = ""
	a.notebookOpen = true
}

func (a *nativeApp) openRenameNotebook() {
	nb := a.notebookByID(a.selectedNotebook)
	if nb == nil {
		return
	}
	a.notebookRename = true
	a.notebookParent = nb.ParentID
	a.notebookCandidateParent = ""
	a.notebookTitle = nb.Title
	a.notebookErr = ""
	a.notebookOpen = true
}

// submitNotebook creates or renames the notebook whose dialog is open.
func (a *nativeApp) submitNotebook() {
	title := strings.TrimSpace(a.notebookTitle)
	if title == "" {
		a.notebookErr = "Give the notebook a name."
		return
	}
	if a.notebookRename {
		nb := a.notebookByID(a.selectedNotebook)
		if nb == nil {
			a.notebookErr = "That notebook no longer exists."
			return
		}
		updated := *nb
		updated.Title = title
		if err := a.svc.UpdateNotebook(&updated); err != nil {
			a.notebookErr = err.Error()
			return
		}
	} else {
		nb := &models.Folder{Title: title, ParentID: a.notebookParent}
		if err := a.svc.CreateNotebook(nb); err != nil {
			a.notebookErr = err.Error()
			return
		}
		a.selectedNotebook = nb.ID
		a.selectedID = ""
		a.history = nil
		a.histPos = 0
	}
	a.notebookOpen = false
	a.notebookErr = ""
	a.reloadNotebooks()
	if !a.notebookRename {
		a.reloadNotes()
	}
}

// deleteNotebook removes the selected notebook and its notes. Child
// notebooks must be moved or deleted first, so a delete cannot orphan a
// subtree.
func (a *nativeApp) deleteNotebook() {
	id := a.selectedNotebook
	if id == "" {
		return
	}
	if a.notebookHasChildren(id) {
		a.notebookBlocked = true
		return
	}
	nbName, nbCount := "notebook", 0
	if nb := a.notebookByID(id); nb != nil {
		nbName, nbCount = nb.Title, nb.NoteCount
	}
	if a.note != nil && a.note.ParentID != id && !a.flushBeforeTransition() {
		return
	}
	filter := service.NoteFilter{FolderID: id, Page: service.Page{Limit: 100}}
	for {
		page, err := a.svc.ListNoteSummaries(filter)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		for _, note := range page.Notes {
			if err := a.deleteNoteByID(note.ID); err != nil {
				a.saveErr = err.Error()
				return
			}
		}
		if !page.HasMore || page.NextCursor == "" {
			break
		}
		filter.Cursor = page.NextCursor
	}
	if err := a.svc.DeleteNotebook(id); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.selectedNotebook = ""
	a.selectedID = ""
	a.title, a.body = "", ""
	a.note = nil
	a.history = nil
	a.histPos = 0
	a.reloadNotebooks()
	a.reloadNotes()
	msg := fmt.Sprintf("Deleted notebook “%s”", nbName)
	if nbCount > 0 {
		msg += fmt.Sprintf(" and %d %s", nbCount, plural(nbCount, "note"))
	}
	a.queueToast(ui.Toast{
		ID:      "delete-notebook-" + id,
		Title:   msg,
		Type:    "success",
		Timeout: 5 * time.Second,
	})
	a.requestSync()
}

// notebookDialogs draws the create/rename modal and the delete confirmations.
func (a *nativeApp) notebookDialogs(c *ui.Context, t *ui.Theme) {
	if a.confirmDeleteNotebook && a.notebookHasChildren(a.selectedNotebook) {
		a.confirmDeleteNotebook = false
		a.notebookBlocked = true
	}
	if a.notebookOpen {
		a.modal(c, "notebook", &a.notebookOpen, func() {
			title, action := "New notebook", "Create"
			if a.notebookRename {
				title, action = "Rename notebook", "Save"
			}
			ui.Text(c, title).FontSize(scaledText(c, 17)).Bold()
			parentChanged := false
			if !a.notebookRename {
				if nb := a.notebookByID(a.notebookCandidateParent); nb != nil {
					parentIdx := 0
					if a.notebookParent == "" {
						parentIdx = 1
					}
					if segmentedControl(c, "Notebook location", &parentIdx, "Inside “"+nb.Title+"”", "Top level") {
						parentChanged = true
						if parentIdx == 0 {
							a.notebookParent = a.notebookCandidateParent
						} else {
							a.notebookParent = ""
						}
					}
				} else {
					ui.Text(c, "At top level").FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
				}
			}
			input := ui.TextInput(c.Key("notebook-name"), &a.notebookTitle).
				Placeholder("Notebook name").
				Label("Notebook name").
				Width(320).
				AutoFocus()
			if parentChanged {
				input.Focus()
			}
			if input.Changed() {
				a.notebookErr = ""
			}
			if input.Submitted() {
				a.submitNotebook()
			}
			if a.notebookErr != "" {
				message := ui.Text(c, a.notebookErr).FontSize(scaledText(c, 12)).TextColor(t.Danger).Role(ui.RoleAlert)
				if strings.TrimSpace(a.notebookTitle) == "" {
					input.Invalid(true).ErrorMessage(message)
				}
			}
			ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
				if actionButton(c, "Cancel").Clicked() {
					a.notebookOpen = false
				}
				if dialogPrimary(c, action, actionTheme).Clicked() {
					a.submitNotebook()
				}
			})
		})
	}
	if a.notebookBlocked {
		ui.AlertDialog(c, &a.notebookBlocked, "Notebook has child notebooks",
			"Delete its child notebooks first. Their notes will also be deleted; move any notes you want to keep to another notebook before deleting.", "OK")
	}
	if !a.confirmDeleteNotebook {
		return
	}
	name, count := "this notebook", 0
	if nb := a.notebookByID(a.selectedNotebook); nb != nil {
		name, count = "“"+nb.Title+"”", nb.NoteCount
	}
	if a.confirmDialog(c, "delete-notebook", dangerTheme, &a.confirmDeleteNotebook, "Delete "+name+"?",
		fmt.Sprintf("This deletes the notebook and its %d %s on this device, including attachments used only by those notes, and queues the deletions for sync. There is no trash, so this cannot be undone.", count, plural(count, "note")),
		"Delete notebook") == 1 {
		a.deleteNotebook()
	}
}

// setTodo turns the open note into a todo (or back), saving pending edits
// first so the toggle cannot discard them.
func (a *nativeApp) setTodo(on bool) {
	if a.note == nil || !a.flushBeforeTransition() {
		return
	}
	n, err := a.svc.SetTodo(a.note.ID, on)
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	a.applyNoteMetadata(n)
}

// setTodoCompleted checks or unchecks a to-do from the note list or the
// header pill, saving pending edits to the open note first.
func (a *nativeApp) setTodoCompleted(id string, done bool) {
	if id == "" || !a.flushBeforeTransition() {
		return
	}
	n, err := a.svc.SetTodoCompleted(id, done)
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	a.applyNoteMetadata(n)
}

// The committed revision may include pulled text. Keep the clean editor and
// its save baseline together so the next edit cannot revert that text.
func (a *nativeApp) applyNoteMetadata(n *models.Note) {
	if n == nil {
		return
	}
	if a.note != nil && a.note.ID == n.ID {
		a.note = n
		a.title, a.body = n.Title, n.Body
		a.todo = n.IsTodo != 0
	}
	if i := a.rowOf(n.ID); i >= 0 {
		row := a.notes[i]
		row.Title, row.Excerpt = n.Title, excerpt(n.Body)
		row.ParentID, row.UpdatedTime = n.ParentID, n.UpdatedTime
		row.IsTodo, row.TodoCompleted, row.TodoDue = n.IsTodo, n.TodoCompleted, n.TodoDue
	}
}

// openResolveConflict snapshots the original note (if still present) and opens
// the conflict resolution modal.
func (a *nativeApp) openResolveConflict() {
	a.conflictOriginal = nil
	if a.note != nil && a.note.ConflictOriginalID != "" {
		if orig, err := a.svc.GetNote(a.note.ConflictOriginalID); err == nil {
			a.conflictOriginal = orig
		}
	}
	a.resolveConflict = true
}

// conflictDialog shows the conflict copy alongside the original note (when
// present) so the user can compare both versions before choosing one.
func (a *nativeApp) conflictDialog(c *ui.Context, t *ui.Theme) {
	a.modal(c, "conflict", &a.resolveConflict, func() {
		ui.Text(c, "Keep this version?").FontSize(sizeBody).Bold()
		ui.Text(c, "Copies this version to the original, then removes the conflict. If the original is missing, keeps this note as a regular note. Errors leave the conflict intact.").
			MaxWidth(520).TextColor(inkSoft)

		if orig := a.conflictOriginal; orig != nil {
			ui.Row(c).Width(522).Gap(space3).AlignItems(ui.Stretch).Children(func() {
				conflictCard := func(heading string, headingColor ui.Color, titleText, bodyText, key string) {
					card := ui.Column(c).Width(255).Shrink(0).Padding(space2, space3).Gap(space2)
					wellCard(card)
					card.Children(func() {
						ui.Text(c, heading).FontSize(sizeSmall).Bold().TextColor(headingColor)
						name := strings.TrimSpace(titleText)
						if name == "" {
							name = "Untitled"
						}
						ui.Text(c, name).FontSize(sizeUI).Bold().SingleLine()
						preview := bodyText
						if preview == "" {
							preview = "(Empty note)"
						}
						ui.Scroll(c.Key(key)).MaxHeight(240).Children(func() {
							ui.Text(c, preview).Font(fontMono).FontSize(sizeMonoSm).
								FixedLineHeight(gridLineHeight(sizeMonoSm)).TextColor(inkSoft).MaxWidth(225)
						})
					})
				}
				conflictCard("This conflict copy", amberInk, a.title, a.body, "conflict-copy-preview")
				conflictCard("Original note", inkSoft, orig.Title, orig.Body, "conflict-orig-preview")
			})
			ui.Text(c, conflictDiffSummary(a.body, orig.Body)).
				Font(fontMono).FontSize(sizeMonoSm).TextColor(inkSoft)
		} else {
			missing := ui.Column(c).Width(420).Padding(space2, space3).Gap(space1)
			wellCard(missing)
			missing.Children(func() {
				ui.Text(c, "Original note not on this device").FontSize(sizeSmall).Bold().TextColor(amberInk)
				ui.Text(c, "Keeping this version turns the conflict copy into a regular note in place.").
					FontSize(sizeSmall).TextColor(inkSoft).MaxWidth(390)
			})
		}

		ui.Row(c).Gap(space2).Justify(ui.End).Children(func() {
			if actionButton(c, "Cancel").AutoFocus().Clicked() {
				a.resolveConflict = false
			}
			if a.conflictOriginal != nil {
				if actionButton(c, "Keep original").Tooltip("Discard this conflict copy and keep the original note").Clicked() {
					a.resolveConflict = false
					a.keepOriginalVersion()
				}
			}
			if dialogPrimary(c, "Keep this version", actionTheme).Clicked() {
				a.resolveConflict = false
				a.keepConflictVersion()
			}
		})
	})
}

func conflictDiffSummary(conflictBody, origBody string) string {
	cw := len(strings.Fields(conflictBody))
	ow := len(strings.Fields(origBody))
	cl := len(strings.Split(strings.TrimSpace(conflictBody), "\n"))
	if strings.TrimSpace(conflictBody) == "" {
		cl = 0
	}
	ol := len(strings.Split(strings.TrimSpace(origBody), "\n"))
	if strings.TrimSpace(origBody) == "" {
		ol = 0
	}
	return fmt.Sprintf("Conflict: %d %s (%d %s)  ·  Original: %d %s (%d %s)", cw, plural(cw, "word"), cl, plural(cl, "line"), ow, plural(ow, "word"), ol, plural(ol, "line"))
}

// keepOriginalVersion discards the conflict copy and keeps the original note.
func (a *nativeApp) keepOriginalVersion() {
	if a.note == nil || a.note.IsConflict == 0 {
		return
	}
	conflictID := a.note.ID
	origID := a.note.ConflictOriginalID
	if origID == "" {
		return
	}
	original, err := a.svc.GetNote(origID)
	if err != nil {
		a.saveErr = err.Error()
		return
	}
	if original == nil {
		a.saveErr = "The original note is no longer on this device."
		return
	}
	if err := a.svc.DeleteNote(conflictID); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.dirty = false
	a.finishConflictResolution("Kept the original note. The conflict copy was deleted.", origID)
}

// keepConflictVersion copies the conflict's title and body onto the original
// note and deletes the conflict. If the original is gone, the conflict becomes
// a normal note in place, preserving its content, tags and ID.
func (a *nativeApp) keepConflictVersion() {
	if a.note == nil || a.note.IsConflict == 0 {
		return
	}
	a.flush()
	if a.dirty {
		return
	}
	conflict := *a.note
	var original *models.Note
	if conflict.ConflictOriginalID != "" {
		var err error
		original, err = a.svc.GetNote(conflict.ConflictOriginalID)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
	}
	if original == nil {
		conflict.IsConflict = 0
		conflict.ConflictOriginalID = ""
		if err := a.svc.UpdateNote(&conflict); err != nil {
			a.saveErr = err.Error()
			return
		}
	} else {
		original.Title, original.Body = conflict.Title, conflict.Body
		if err := a.svc.UpdateNote(original); err != nil {
			a.saveErr = err.Error()
			return
		}
		if err := a.svc.DeleteNote(conflict.ID); err != nil {
			a.saveErr = err.Error()
			return
		}
	}
	openID := conflict.ID
	if original != nil {
		openID = original.ID
	}
	a.finishConflictResolution("Kept this version. The conflict was resolved and will sync.", openID)
}

// finishConflictResolution clears the closed conflict, refreshes both panes,
// reopens the surviving note when it is in the current list, reports what
// happened, and queues a sync so the deleted copy cannot linger on the target.
func (a *nativeApp) finishConflictResolution(message, openID string) {
	a.saveErr = ""
	a.note = nil
	a.selectedID = ""
	a.title, a.body = "", ""
	a.noteTags = nil
	a.reloadNotebooks()
	a.reloadNotes()
	if openID != "" && a.noteInRows(openID) {
		a.selectedID = openID
		a.selectedNote = a.rowOf(openID)
		a.showNote(openID)
	}
	a.queueToast(ui.Toast{
		ID:      "conflict-resolved-" + openID,
		Title:   message,
		Type:    "success",
		Timeout: 5 * time.Second,
	})
	a.requestSync()
}

// openLink handles a click on a link in the rendered note. A Joplin resource
// reference (:/id) is copied out under its original filename and handed to the
// system, because the vault stores extensions such as .pdf only in metadata;
// web and mail links keep their usual behavior.
func (a *nativeApp) openLink(link string) {
	// Heading anchors: with OnLink set the view leaves #heading links to the
	// app, so scroll the preview to the heading the link names.
	if strings.HasPrefix(link, "#") {
		a.md.Anchor = link
		a.md.AnchorVersion++
		if a.invalidate != nil {
			a.invalidate()
		}
		return
	}
	// Note-to-note links pasted from Joplin and its apps arrive as
	// joplin://x-callback-url/openNote?id=.; open the note they name.
	if id := joplinNoteID(link); id != "" {
		a.openExternalNote(id)
		return
	}
	if id, ok := strings.CutPrefix(link, ":/"); ok {
		if len(id) != 32 {
			return
		}
		if _, err := hex.DecodeString(id); err != nil {
			return
		}
		resource, err := a.db.GetResource(id)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		if resource == nil {
			a.saveErr = "That attachment is no longer in this vault."
			return
		}
		if resource.EncryptionApplied != 0 || resource.EncryptionBlobEncrypted != 0 {
			a.saveErr = "That attachment is encrypted and cannot be opened."
			return
		}
		data, err := os.ReadFile(a.db.GetResourceFile(id))
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		name := filepath.Base(strings.TrimSpace(resource.Title))
		if name == "" || name == "." || name == string(filepath.Separator) {
			name = "attachment"
		}
		if filepath.Ext(name) == "" && resource.FileExtension != "" &&
			!strings.ContainsAny(resource.FileExtension, `/\:`) {
			name += "." + resource.FileExtension
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			cache = os.TempDir()
		}
		dir := filepath.Join(cache, "joplin-lite", "attachments", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			a.saveErr = err.Error()
			return
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			a.saveErr = err.Error()
			return
		}
		slash := filepath.ToSlash(path)
		if !strings.HasPrefix(slash, "/") {
			slash = "/" + slash
		}
		a.pendingOpen = (&url.URL{Scheme: "file", Path: slash}).String()
		return
	}
	switch {
	case strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "https://"), strings.HasPrefix(link, "mailto:"):
		a.pendingOpen = link
	}
}

// attachDroppedFiles attaches Finder files dropped on the note list. When no
// note is open, it creates one first so the drop always has a destination.
func (a *nativeApp) attachDroppedFiles(paths []string) {
	if len(paths) == 0 {
		return
	}
	if a.note == nil {
		a.newNote()
	}
	a.attachFiles(paths)
}

// attachFiles creates Joplin resources for each local file path and appends
// their Markdown references to the open note.
func (a *nativeApp) attachFiles(paths []string) {
	if a.note == nil || len(paths) == 0 {
		return
	}
	refs := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		_, ref, err := a.svc.AttachFile(p)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return
	}
	a.insertAttachmentRefs(refs)
	unit := "file"
	if len(refs) != 1 {
		unit = "files"
	}
	a.queueToast(ui.Toast{
		ID:      "attach-files-" + a.note.ID,
		Title:   fmt.Sprintf("Attached %d %s to “%s”", len(refs), unit, a.titleOfCurrent()),
		Type:    "success",
		Timeout: 4 * time.Second,
	})
}

func (a *nativeApp) queuePasteFiles(paths []string) bool {
	if a.note == nil || len(paths) == 0 {
		return false
	}
	refs := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		_, ref, err := a.svc.AttachFile(p)
		if err != nil {
			a.saveErr = err.Error()
			return true
		}
		refs = append(refs, ref)
	}
	if len(refs) == 0 {
		return false
	}
	a.pendingInsert = strings.Join(refs, "\n")
	return true
}

func (a *nativeApp) queuePasteBytes(filename, mimeType string, data []byte) bool {
	if a.note == nil || len(data) == 0 {
		return false
	}
	_, ref, err := a.svc.AttachBytes(filename, mimeType, data)
	if err != nil {
		a.saveErr = err.Error()
		return true
	}
	a.pendingInsert = ref
	return true
}

func (a *nativeApp) insertAttachmentRefs(refs []string) {
	if a.note == nil || len(refs) == 0 {
		return
	}
	block := strings.Join(refs, "\n")
	switch {
	case strings.TrimSpace(a.body) == "":
		a.body = block
	case strings.HasSuffix(a.body, "\n\n"):
		a.body += block
	case strings.HasSuffix(a.body, "\n"):
		a.body += "\n" + block
	default:
		a.body += "\n\n" + block
	}
	a.markDirty()
	a.flush()
}

// promptAttachFiles opens a file picker (or invokes pickAttachmentPaths in
// headless tests) and attaches the chosen files to the open note.
func (a *nativeApp) promptAttachFiles() {
	if a.note == nil {
		return
	}
	if a.pickAttachmentPaths != nil {
		paths, err := a.pickAttachmentPaths()
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		a.attachFiles(paths)
		return
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "Attach files",
			Multiple: true,
		})
		mygo.RunOnMain(func() {
			if err != nil {
				a.saveErr = err.Error()
			} else if len(paths) > 0 {
				a.attachFiles(paths)
			}
			if a.invalidate != nil {
				a.invalidate()
			}
		})
	}()
}

func (a *nativeApp) openDeleteNote(id string) {
	if a.note == nil || a.note.ID != id {
		return
	}
	a.deleteNoteID = id
	a.confirmDelete = true
}

func (a *nativeApp) deleteCapturedNote() {
	id := a.deleteNoteID
	if id != "" && a.note != nil && a.note.ID == id && a.selectedID == id {
		n, err := a.svc.GetNote(id)
		if err != nil {
			a.saveErr = err.Error()
			return
		}
		if n != nil {
			a.deleteNote()
			return
		}
	}
	a.queueToast(ui.Toast{
		ID:      "delete-note-changed",
		Title:   "The selection changed. Nothing was deleted.",
		Type:    "info",
		Timeout: 5 * time.Second,
	})
}

func (a *nativeApp) deleteNote() {
	if a.note == nil {
		return
	}
	// Write the draft first, so the version history keeps when the note goes
	// holds the text that was on screen, not the save before it.
	id := a.note.ID
	title := a.titleOfCurrent()
	a.flush()
	if err := a.deleteNoteByID(id); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.history = nil
	a.histPos = 0
	a.reloadNotebooks()
	a.reloadNotes()
	a.queueToast(ui.Toast{
		ID:      "delete-note-" + id,
		Title:   "Deleted “" + clip(title, 48) + "”",
		Type:    "success",
		Timeout: 5 * time.Second,
	})
	a.requestSync()
}

// Discard the draft only once its own deletion succeeds, even in a partial batch.
func (a *nativeApp) deleteNoteByID(id string) error {
	var draft *models.Note
	if a.dirty && a.note != nil && a.note.ID == id {
		draft = &models.Note{ID: id, ParentID: a.note.ParentID, Title: a.title, Body: a.body}
	}
	if err := a.svc.DeleteNoteWithDraft(id, draft); err != nil {
		return err
	}
	if a.note == nil || a.note.ID != id {
		return nil
	}
	// The note leaves the visited list too, so Back never lands on it.
	for i, hid := range a.history {
		if hid == id {
			a.dropFromHistory(i)
			break
		}
	}
	a.dirty = false
	a.note = nil
	a.selectedID = ""
	a.noteMenuOpen = false
	a.title, a.body = "", ""
	a.todo = false
	a.noteTags = nil
	return nil
}

// toggleEdit switches between editing and preview, saving first when leaving
// the editor.
func (a *nativeApp) toggleEdit() {
	if a.editing && !a.flushBeforeTransition() {
		return
	}
	a.editing = !a.editing
	if a.editing {
		a.focusBody = true
	}
}

func (a *nativeApp) titleOfCurrent() string {
	if a.title != "" {
		return a.title
	}
	return "Untitled"
}

// syncState reads the backend's sync state; an app without a backend (the
// headless tests, or a build with sync off) reports it disabled.
func (a *nativeApp) syncState() syncSnapshot {
	if a.syncOverride != nil {
		return *a.syncOverride
	}
	if a.be == nil {
		return syncSnapshot{}
	}
	return a.be.SyncState()
}

// syncNotice is what the footer says about sync. Line is the state in a few
// words; Hint explains it or says when the app tries again. Separating the two
// keeps the reason from being squeezed into one truncated error line.
type syncNotice struct {
	Line string
	Hint string
	Err  bool
}

// syncNoticeFor turns a snapshot into the footer's words.
func syncNoticeFor(st syncSnapshot) syncNotice {
	switch {
	case !st.Enabled:
		return syncNotice{Line: "Local only", Hint: "Notes stay on this computer."}
	case st.Running || st.Pending:
		line := "Sync queued…"
		if st.Phase != "" {
			line = st.Phase + "…"
		}
		hint := "Not synced yet"
		if !st.Last.IsZero() {
			hint = "last synced " + st.Last.Format("15:04")
		}
		return syncNotice{Line: line, Hint: hint}
	case st.Err == "":
		if st.Last.IsZero() {
			return syncNotice{Line: "Not synced yet"}
		}
		return syncNotice{Line: "Synced " + st.Last.Format("15:04")}
	}

	var meta []string
	if !st.Last.IsZero() {
		meta = append(meta, "last synced "+st.Last.Format("15:04"))
	}
	if !st.Retry.IsZero() {
		format := "15:04"
		if st.Kind == syncFailureDropbox {
			format = "15:04:05"
		}
		meta = append(meta, "retrying at "+st.Retry.Format(format))
	}
	tail := strings.Join(meta, " · ")
	switch st.Kind {
	case syncFailureLock:
		if tail == "" {
			tail = "Another device is syncing this vault."
		}
		return syncNotice{Line: "Sync paused · another device is syncing", Hint: tail}
	case syncFailureOffline:
		if tail == "" {
			tail = "Changes are kept here until it syncs."
		} else {
			tail = "Changes are kept here · " + tail
		}
		return syncNotice{Line: "Offline · sync paused", Hint: tail}
	case syncFailureTarget:
		return syncNotice{Line: "Sync stopped · target needs a newer Joplin", Hint: clip(st.Err, 80), Err: true}
	case syncFailureDropbox:
		return syncNotice{Line: "Dropbox is busy · sync paused", Hint: tail}
	case syncFailureExpired:
		return syncNotice{Line: "Sync paused · lock expired", Hint: tail}
	case syncFailureAuth:
		return syncNotice{Line: "Dropbox needs reauthorization", Hint: "Reconnect in Joplin if reusing its credentials; otherwise run gojoplin dropbox-auth. Then restart Lite.", Err: true}
	}
	hint := clip(st.Err, 80)
	if tail != "" {
		hint = strings.TrimSpace(hint + " · " + tail)
	}
	return syncNotice{Line: "Sync failed", Hint: hint, Err: true}
}

func (a *nativeApp) scheduleSyncPoll() {
	if a.syncPoll == nil {
		a.syncPoll = time.AfterFunc(time.Second, a.pollSync)
		return
	}
	a.syncPoll.Reset(time.Second)
}

// pollSync only asks for a frame; the UI thread reads the status and decides
// whether to keep polling.
func (a *nativeApp) pollSync() {
	if a.invalidate != nil {
		a.invalidate()
	}
}

// tickSync observes even passes that start and finish between two frames.
func (a *nativeApp) tickSync() {
	if a.be != nil {
		a.be.setNotify(a.pollSync)
	}
	st := a.syncState()
	finished := st.Revision != a.syncRevision
	a.syncRevision = st.Revision
	active := st.Running || st.Pending
	if active {
		a.scheduleSyncPoll()
	} else if a.syncPoll != nil {
		a.syncPoll.Stop()
	}
	if finished || (a.syncWatch && !active) {
		a.refreshAfterSync()
	}
	a.syncWatch = active
	if a.syncNowItem != nil {
		enabled := a.target != targetOff
		if a.be != nil {
			enabled = st.Enabled && !active
		}
		a.syncNowItem.SetEnabled(enabled)
	}
}

// syncBusy reports whether a pass is running or queued: the frame that shows
// it busy is the frame that must not start a second one.
func (a *nativeApp) syncBusy() bool {
	st := a.syncState()
	return st.Running || st.Pending
}

// requestSync queues a pass after a local change when a target is configured.
func (a *nativeApp) requestSync() {
	if a.be == nil || a.syncOverride != nil {
		return
	}
	if !a.syncState().Enabled {
		return
	}
	if a.be.SyncNow() {
		a.syncWatch = true
		a.scheduleSyncPoll()
	}
}

// syncNow flushes local edits, queues a sync, and starts watching for its end.
func (a *nativeApp) syncNow() {
	if a.be == nil || a.syncBusy() {
		return
	}
	a.flush()
	if !a.be.SyncNow() {
		return
	}
	a.syncWatch = true
	a.scheduleSyncPoll()
}

// refreshAfterSync reloads notebooks and rows, and updates the open note only
// when it has no unsaved edits, so a pull cannot overwrite what is being typed.
func (a *nativeApp) refreshAfterSync() {
	defer a.metrics.observe(spanRefreshAfterSync, time.Now())
	// A sync can change resource metadata or bytes without editing the note.
	if a.previewReady && strings.Contains(a.previewRaw, ":/") {
		a.previewPreserveBody = a.previewRaw
		a.previewReady = false
		a.md = &markdown.Options{LoadImage: a.md.LoadImage}
	}
	a.reloadNotebooks()
	a.reloadTags()
	a.reloadNotes()
	a.reloadNoteTags()
	if a.note == nil || a.dirty {
		return
	}
	fresh, err := a.svc.GetNote(a.note.ID)
	if err != nil || fresh == nil {
		return
	}
	// Compare content, not only updated_time: a pull can land in the same
	// millisecond as the read that opened the note.
	if fresh.Title == a.title && fresh.Body == a.body && fresh.IsTodo == a.note.IsTodo {
		a.note = fresh
		return
	}
	a.note = fresh
	a.title, a.body = fresh.Title, fresh.Body
	a.todo = fresh.IsTodo != 0
}

// openSettings loads the effective settings into the dialog's draft.
func (a *nativeApp) openSettings() {
	if a.settingsOpen {
		// One settings stack: a second open would reload the draft and drop
		// every typed field.
		return
	}
	switch {
	case a.loadSettings != nil:
		a.settings = a.loadSettings()
	case a.be != nil:
		a.settings = a.be.Settings()
	default:
		a.settings = desktopSettings{Dark: a.dark}
	}
	a.savedDark = a.dark
	if a.settings.Dark {
		a.dark = true
	} else {
		a.settings.Dark = a.dark
	}
	a.settingsErr = ""
	a.settingsReveal = false
	a.settingsCopied = false
	a.target, a.targetSet = a.settings.Target, true
	a.settingsDropboxConnected, a.settingsDropboxAccount = false, ""
	a.cancelDropbox()
	a.settingsDropboxErr, a.settingsDropboxDraft = "", nil
	if a.dropbox != nil && !dropboxDisconnected(a.db) {
		token, err := a.activeDropboxToken()
		if err != nil {
			a.settingsDropboxErr = err.Error()
		} else if token != nil {
			a.showDropboxAccount(token)
		}
	}
	a.settingsOpen = true
}

// nameDropboxAccount asks Dropbox which account a stored token belongs to, for
// a profile that connected before the dialog kept the name. A failure leaves
// the card connected without a name rather than showing an error.
func (a *nativeApp) nameDropboxAccount(token *jsync.DropboxToken) {
	ctx, cancel := context.WithCancel(context.Background())
	a.settingsDropboxCancel = cancel
	a.settingsDropboxName = make(chan string, 1)
	done, link := a.settingsDropboxName, a.dropbox
	go func() {
		name, err := link.Account(ctx, token)
		if err != nil || name == "" {
			return
		}
		select {
		case done <- name:
			if a.invalidate != nil {
				a.invalidate()
			}
		default:
		}
	}()
}

// storedDropboxAccount is the account name the last sign-in reported, so the
// dialog can name it before it talks to Dropbox again.
func (a *nativeApp) storedDropboxAccount(token *jsync.DropboxToken) string {
	if a.db == nil || token.AccountID == "" {
		return ""
	}
	id, err := a.db.GetSetting(settingDropboxID)
	if err != nil || id != token.AccountID {
		return ""
	}
	name, err := a.db.GetSetting(settingDropboxAccount)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}

// connectDropbox starts the browser sign-in for the draft's app key. The flow
// runs in its own goroutine: the URL arrives on settingsDropboxOpen and the
// dialog opens the browser, then settingsDropboxDone carries the result.
func (a *nativeApp) connectDropbox() {
	if a.settingsDropboxBusy || a.dropbox == nil {
		return
	}
	a.cancelDropbox()
	if a.officialDropbox() {
		token, err := a.activeDropboxToken()
		if err != nil {
			a.settingsDropboxErr = err.Error()
			return
		}
		if token == nil {
			a.settingsDropboxErr = "Reconnect Dropbox in Joplin and restart Lite"
			return
		}
		a.settingsDropboxDraft = &dropboxDone{token: token}
		a.showDropboxAccount(token)
		return
	}
	key := strings.TrimSpace(a.settings.DropboxAppKey)
	if key == "" {
		a.settingsDropboxErr = "enter the Dropbox app key"
		return
	}
	secret := a.settings.DropboxAppSecret
	ctx, cancel := context.WithCancel(context.Background())
	a.settingsDropboxCancel = cancel
	a.settingsDropboxBusy, a.settingsDropboxErr = true, ""
	a.settingsDropboxOpen = make(chan string, 1)
	a.settingsDropboxDone = make(chan dropboxDone, 1)
	link := a.dropbox
	open := a.settingsDropboxOpen
	done := a.settingsDropboxDone
	go func() {
		token, name, err := link.Connect(ctx, key, secret, func(url string) {
			select {
			case open <- url:
				if a.invalidate != nil {
					a.invalidate()
				}
			default:
			}
		})
		select {
		case done <- dropboxDone{token: token, account: name, err: err}:
		default:
		}
		if a.invalidate != nil {
			a.invalidate()
		}
	}()
}

// cancelDropbox stops a sign-in that is still waiting, which closes its
// loopback listener when the dialog is dismissed.
func (a *nativeApp) cancelDropbox() {
	if a.settingsDropboxCancel != nil {
		a.settingsDropboxCancel()
		a.settingsDropboxCancel = nil
	}
	a.settingsDropboxBusy = false
	a.settingsDropboxName, a.settingsDropboxOpen, a.settingsDropboxDone = nil, nil, nil
}

// pollDropbox drains what the sign-in reported: the authorization URL, which
// opens in the platform browser, and then the outcome.
func (a *nativeApp) pollDropbox(c *ui.Context) {
	if a.settingsDropboxOpen != nil {
		select {
		case url := <-a.settingsDropboxOpen:
			if a.openURL != nil {
				a.openURL(c, url)
			} else {
				c.OpenURL(url)
			}
		default:
		}
	}
	if a.settingsDropboxName != nil {
		select {
		case name := <-a.settingsDropboxName:
			// Only a card that is still connected takes the name.
			if a.settingsDropboxConnected && name != "" {
				a.settingsDropboxAccount = name
			}
		default:
		}
	}
	if a.settingsDropboxDone == nil {
		return
	}
	select {
	case result := <-a.settingsDropboxDone:
		a.cancelDropbox()
		if result.err != nil {
			if errors.Is(result.err, context.Canceled) {
				return
			}
			a.settingsDropboxErr = result.err.Error()
			return
		}
		if result.token == nil {
			a.settingsDropboxErr = "Dropbox returned no authorization"
			return
		}
		a.settingsDropboxDraft = &result
		a.settingsDropboxConnected = true
		a.settingsDropboxAccount = result.account
		a.settingsDropboxErr = ""
	default:
	}
}

// dropboxSignIn is the Dropbox card's last row: the browser sign-in, or the
// account it authorized with the way to forget it.
func (a *nativeApp) dropboxSignIn(c *ui.Context, t *ui.Theme) {
	switch {
	case a.settingsDropboxBusy:
		ui.Text(c, "Waiting for Dropbox…").FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
	case a.settingsDropboxConnected:
		settingsFieldRow(c, func() {
			name := a.settingsDropboxAccount
			if name == "" {
				name = "your account"
			}
			status := "Connected as " + name
			ui.Row(c).Grow(1).MinWidth(0).Gap(space1).AlignItems(ui.Center).Children(func() {
				iconOnCap(c, iconCheck, 13, sizeSmall, routeBlue)
				ui.Text(c, status).FontSize(scaledText(c, 12)).TextColor(inkNavy).
					Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(status)
			})
		}, func() {
			if actionButton(c, "Disconnect").Label("Disconnect Dropbox").Clicked() {
				a.disconnectDropbox()
			}
		})
	default:
		settingsFieldRow(c, func() {
			ui.Text(c, "Not connected").Grow(1).MinWidth(0).FontSize(scaledText(c, 12)).
				TextColor(t.TextMuted)
		}, func() {
			if actionButton(c, "Connect").Label("Connect Dropbox").Clicked() {
				a.connectDropbox()
			}
		})
	}
	if a.settingsDropboxErr != "" {
		ui.Text(c, a.settingsDropboxErr).FontSize(scaledText(c, 12)).TextColor(t.Danger)
	}
}

// disconnectDropbox forgets the stored authorization, not the app key.
func (a *nativeApp) disconnectDropbox() {
	if a.dropbox == nil {
		return
	}
	a.cancelDropbox()
	if a.settingsOpen {
		a.settingsDropboxDraft = &dropboxDone{}
		a.settingsDropboxConnected, a.settingsDropboxAccount, a.settingsDropboxErr = false, "", ""
		return
	}
	// The running engine still holds the old authorization and writes a
	// refreshed token back to the vault, so stop it before the token goes.
	if a.be != nil {
		a.be.StopSync()
	}
	if err := a.dropbox.Disconnect(context.Background()); err != nil {
		a.settingsDropboxErr = err.Error()
		return
	}
	// Record the disconnect so the next start stays local, whichever mode the
	// app runs in: in official Keychain mode the token file is not the only
	// copy, because every start reads Joplin's authorization again. When the
	// record cannot be written, say so instead of reporting Disconnect as done.
	if a.db != nil {
		if err := a.db.SetSetting(settingDropboxOff, "1"); err != nil {
			a.settingsDropboxConnected = false
			a.settingsDropboxErr = "Disconnect removed the token, but the app could not record it: " + err.Error()
			return
		}
	}
	a.settingsDropboxConnected, a.settingsDropboxAccount, a.settingsDropboxErr = false, "", ""
	if a.db != nil {
		_ = a.db.SetSetting(settingDropboxAccount, "")
	}
}

// syncTargetPicker is the Sync target control: a field-like button showing the
// target in effect, which opens a list of all seven. A segmented row holds two
// or three choices, not seven, and the old one showed Dropbox and S3 only when
// they were already set, so nobody could choose them. MyGO's select gives the
// keys: the arrows open it and move, Enter or Space chooses, Escape closes, and
// the closed control always reads the choice.
func (a *nativeApp) syncTargetPicker(c *ui.Context) {
	sel := ui.SelectBase(c.Key("settings-target"), &a.settings.Target)
	trigger := sel.Trigger.Height(32).Padding(space2, space3).Gap(space2).Width(settingsCardContent).
		AlignItems(ui.Center).Label("Sync target").Radius(radiusControl).
		Border(1, outlineControl).Transition(motionPress)
	triggerBG := paperRaised
	if trigger.Pressed() {
		triggerBG = tintPressed
	} else if trigger.Hovered() {
		triggerBG = tintHover
	}
	trigger.Background(trigger.AnimateColor("bg", triggerBG, motionHover))
	trigger.Children(func() {
		ui.Text(c, targetChoiceLabel(a.settings.Target)).FontSize(scaledText(c, 13)).TextColor(inkNavy).
			Grow(1).MinWidth(0).SingleLine()
		iconOnCap(c, iconChevronDown, 12, sizeUI, inkSoft)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(menuPanelInset).Gap(menuPanelGap).Width(settingsCardContent).
			Role(ui.RoleMenu).Label("Sync target")
		elevateSurface(panel)
		for _, target := range allSyncTargets() {
			item := menuRowFrame(sel.Item(target)).Label(targetChoiceLabel(target))
			chosen := target == a.settings.Target
			chosenPill(item, chosen || item.Highlighted(), item.Highlighted(), item.Hovered(), item.Pressed())
			item.Children(func() {
				ui.Text(c, targetChoiceLabel(target)).FontSize(scaledText(c, 13)).TextColor(inkNavy).
					Grow(1).MinWidth(0).SingleLine()
				if target == a.settings.Target {
					iconOnCap(c, iconCheck, 13, sizeUI, routeBlue)
				}
			})
		}
	})
}

// submitSettings validates and applies the draft. The backend persists it and
// restarts sync; a rejection stays in the dialog instead of closing it.
func (a *nativeApp) submitSettings() {
	a.cancelDropbox()
	apply := a.applySettings
	if apply == nil && a.be != nil {
		apply = a.be.ApplySettings
	}
	if apply == nil {
		a.settingsErr = "Settings are unavailable in this build."
		return
	}
	if err := a.applyDropboxDraft(apply); err != nil {
		a.settingsErr = err.Error()
		return
	}
	a.dark = a.settings.Dark
	a.savedDark = a.dark
	_ = saveDarkSetting(a.db, a.dark)
	a.settingsDropboxDraft = nil
	a.settingsOpen = false
	a.settingsErr = ""
	a.target, a.targetSet = a.settings.Target, true
	if a.syncNowItem != nil {
		a.syncNowItem.SetEnabled(a.settings.Target != targetOff)
	}
	// Even when the new target is off, one poll refreshes rows after the
	// engine's last pass has stopped.
	a.syncWatch = true
	a.scheduleSyncPoll()
}

// settingsDialog is the native settings form: sync target and its fields, the
// E2EE master password, and the clipper token, organized in grouped cards.
func (a *nativeApp) settingsDialog(c *ui.Context, t *ui.Theme) {
	wasOpen := a.settingsOpen
	a.pollDropbox(c)
	a.modalFrame(c, "settings", &a.settingsOpen, space4, space2, func() {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			iconOnCap(c, iconSettings, 16, sizeBody, routeBlue)
			ui.Text(c, "Settings").FontSize(scaledText(c, 17)).Bold()
		})
		// The body takes the height the panel has left after the title, the
		// error line and the actions: the dialog caps its own height, and this
		// scroll gives up height first, so a short window scrolls its fields
		// rather than squeezing a card's helper line past the card's edge.
		ui.Column(c).Shrink(1).MinHeight(0).Children(func() {
			// The scroll viewport is wider than the card column by a reserved
			// gutter, so the quiet scroll bar stays to the right of the cards
			// instead of painting across their fields.
			ui.Scroll(c.Key("settings-fields")).TrackScroll(&a.settingsScroll).KeepScrollbars(true).
				ScrollbarStyle(settingsScrollStyle()).Width(settingsScrollWidth).Shrink(1).MinHeight(0).Children(func() {
				ui.Column(c.Key("settingsCards")).Width(settingsCardWidth).Gap(space2).Shrink(0).Children(func() {
					// Group 1: Appearance, with each track named above it.
					settingsCard(c, space2, func() {
						ui.Text(c, "Appearance").FontSize(scaledText(c, 12)).Bold().Role(ui.RoleHeading).Level(3)
						appearancePick := 0
						if a.settings.Dark {
							appearancePick = 1
						}
						if segmentedControl(c, "Theme", &appearancePick, "Light", "Dark") {
							a.settings.Dark = appearancePick == 1
							a.dark = a.settings.Dark
						}

					})

					// Group 2: Synchronization on its own, so its target is not read
					// as a third appearance choice.
					syncCard := settingsCard(c, space1, func() {
						// The switch shares the heading's line and sits above every
						// field it reveals, so a password typed below is never covered
						// by the hand that typed it. The row wraps and shrinks the
						// label instead of clipping at the card's right edge.
						ui.Row(c).Width(settingsCardContent).AlignItems(ui.Center).
							Justify(ui.SpaceBetween).Wrap().GapX(space2).GapY(space1).Children(func() {
							ui.Text(c, "Synchronization").FontSize(scaledText(c, 12)).Bold().
								Role(ui.RoleHeading).Level(3).Shrink(0)
							settingsCheckbox(c, &a.settingsReveal, "Show passwords")
						})
						label(c, "Sync target")

						a.syncTargetPicker(c)

						switch a.settings.Target {
						case targetFolder:
							ui.Text(c, "Sync folder").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-folder"), &a.settings.LocalDir).
								Placeholder("Folder Joplin's File system target uses").
								Label("Sync folder path").Width(settingsCardContent)
						case targetServer:
							ui.Text(c, "Server URL").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-url"), &a.settings.ServerURL).
								Placeholder("https://sync.example.com").
								Label("Joplin Server URL").Width(settingsCardContent)
							ui.Text(c, "Email").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-user"), &a.settings.Username).
								Label("Server account email").Width(settingsCardContent)
							ui.Text(c, "Password").FontSize(scaledText(c, 12)).Bold()
							password := ui.TextInput(c.Key("settings-pass"), &a.settings.Password).
								Placeholder("Leave empty to keep the saved password").
								Label("Server account password").Width(settingsCardContent)
							if !a.settingsReveal {
								password.Password()
							}
						case targetWebDAV, targetNextcloud:
							name := targetLabel(a.settings.Target)
							ui.Text(c, "Folder URL").FontSize(scaledText(c, 12)).Bold()
							davURL := ui.TextInput(c.Key("settings-webdav-url"), &a.settings.WebDAVURL).
								Label(name + " folder URL").Width(settingsCardContent)
							if a.settings.Target == targetNextcloud {
								davURL.Placeholder("https://cloud.example.com/remote.php/dav/files/you/Joplin")
							} else {
								davURL.Placeholder("https://dav.example.com/Joplin")
							}
							ui.Text(c, "Username").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-webdav-user"), &a.settings.WebDAVUsername).
								Label(name + " username").Width(settingsCardContent)
							ui.Text(c, "Password").FontSize(scaledText(c, 12)).Bold()
							password := ui.TextInput(c.Key("settings-webdav-pass"), &a.settings.WebDAVPassword).
								Placeholder("Leave empty to keep the saved password").
								Label(name + " password").Width(settingsCardContent)
							if !a.settingsReveal {
								password.Password()
							}
							if a.settings.Target == targetNextcloud {
								ui.Text(c, "An app password from Nextcloud ▸ Settings ▸ Security is the one to use here.").
									FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
							}
						case targetDropbox:
							ui.Text(c, "App key").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-dropbox-key"), &a.settings.DropboxAppKey).
								Label("Dropbox app key").Width(settingsCardContent)
							ui.Text(c, "App secret").FontSize(scaledText(c, 12)).Bold()
							dropboxSecret := ui.TextInput(c.Key("settings-dropbox-secret"), &a.settings.DropboxAppSecret).
								Placeholder("Leave empty to keep the saved secret").
								Label("Dropbox app secret").Width(settingsCardContent)
							if !a.settingsReveal {
								dropboxSecret.Password()
							}
							a.dropboxSignIn(c, t)
						case targetS3:
							ui.Text(c, "Endpoint").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-s3-url"), &a.settings.S3URL).
								Placeholder("https://s3.example.com").
								Label("S3 endpoint").Width(settingsCardContent)
							ui.Text(c, "Region").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-s3-region"), &a.settings.S3Region).
								Placeholder("us-east-1").
								Label("S3 region").Width(settingsCardContent)
							ui.Text(c, "Bucket").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-s3-bucket"), &a.settings.S3Bucket).
								Label("S3 bucket").Width(settingsCardContent)
							ui.Text(c, "Access key").FontSize(scaledText(c, 12)).Bold()
							ui.TextInput(c.Key("settings-s3-key"), &a.settings.S3AccessKey).
								Label("S3 access key").Width(settingsCardContent)
							ui.Text(c, "Secret key").FontSize(scaledText(c, 12)).Bold()
							s3Secret := ui.TextInput(c.Key("settings-s3-secret"), &a.settings.S3SecretKey).
								Placeholder("Leave empty to keep the saved secret").
								Label("S3 secret key").Width(settingsCardContent)
							if !a.settingsReveal {
								s3Secret.Password()
							}
							settingsCheckbox(c, &a.settings.S3ForcePathStyle, "Path-style addressing")
						case targetOff:
							ui.Text(c, "Notes stay on this device; nothing is sent anywhere.").
								FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
						}
					})
					// The welcome card's first way in opens Settings here, not at
					// the top of the form.
					if a.welcomeSettings {
						syncCard.ScrollIntoView()
						a.welcomeSettings = false
					}

					// Encryption only matters once items leave this device; a local-only
					// vault should not be asked for a master password.
					if a.settings.Target != targetOff {
						settingsCard(c, space1, func() {
							ui.Text(c, "Master password (E2EE)").FontSize(scaledText(c, 12)).Bold()
							master := ui.TextInput(c.Key("settings-e2ee"), &a.settings.MasterPassword).
								Placeholder("Leave empty when E2EE is off").
								Label("E2EE master password").Width(settingsCardContent)
							if !a.settingsReveal {
								master.Password()
							}
							ui.Text(c, "Decrypts synced notes on this device. Stored locally in this vault and never sent anywhere.").
								FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
						})
					}

					// Group 3: Web Clipper Token
					settingsCard(c, space1, func() {
						ui.Text(c, "Clipper token").FontSize(scaledText(c, 12)).Bold().Role(ui.RoleHeading).Level(3)
						settingsFieldRow(c, func() {
							// One row, as wide as every other field on the page, with the
							// value grown to fill its inset; Copy and Regenerate wrap under
							// it. The field stays editable at any length: a long token is
							// scrolled in place, never frozen or cut to its two ends.
							size := tokenFontSize(c, t, a.settings.APIToken)
							width := settingsCardContent
							changed := ui.TextInput(c.Key("settings-token"), &a.settings.APIToken).
								Placeholder("Clipper API token").Label("Clipper API token").Font(fontMono).
								FontSize(size).Width(width).Changed()
							if changed {
								a.settingsCopied = false
							}
						}, func() {
							copyToken := actionButton(c, "Copy").Label("Copy clipper token").
								Tooltip("Copy the token to the clipboard")
							copyToken.Disabled(strings.TrimSpace(a.settings.APIToken) == "")
							if copyToken.Clicked() && a.settings.APIToken != "" {
								c.Services().WriteClipboard(a.settings.APIToken)
								a.settingsCopied = true
							}
							if actionButton(c, "Regenerate").Tooltip("Replace the token with a fresh one; saving stops the old token").Clicked() {
								if token, err := randomToken(); err == nil {
									a.settings.APIToken = token
									a.settingsCopied = false
								} else {
									a.settingsErr = err.Error()
								}
							}
						})
						note := "Generated on first run. Copy it into the Joplin Web Clipper."
						if a.settingsCopied {
							note = "Copied to the clipboard."
						}
						ui.Text(c, note).FontSize(scaledText(c, 12)).TextColor(t.TextMuted)
					})
				})
			})
			if !a.settingsMeasured || a.settingsScroll.MaxY > a.settingsScroll.Y+0.5 {
				listEdgeFade(c, "settings-edge", paperRaised)
			}
			a.settingsMeasured = true
		})

		if a.settingsErr != "" {
			ui.Text(c, a.settingsErr).FontSize(scaledText(c, 12)).TextColor(t.Danger)
		}
		busy := a.syncBusy()
		ui.Row(c.Key("settings-actions")).Width(settingsScrollWidth).Padding(0, settingsScrollGutter).
			Gap(space3).Justify(ui.End).Shrink(0).Children(func() {
			if actionButton(c, "Cancel").Label("Cancel settings").MinWidth(72).Clicked() {
				a.cancelDropbox()
				a.dark = a.savedDark
				a.settings.Dark = a.savedDark
				a.settingsOpen = false
			}
			save := dialogPrimary(c, "Save", actionTheme).Label("Save settings").MinWidth(72)
			if busy {
				// Saving replaces the sync engine; that is a fight it cannot
				// win while a pass is running. Typing stays open.
				save = save.Disabled(true).Tooltip("Wait for the sync to finish")
			} else if save.Clicked() {
				a.submitSettings()
			}
		})
	})
	if wasOpen && !a.settingsOpen {
		a.cancelDropbox()
		a.dark = a.savedDark
		a.settings.Dark = a.savedDark
		a.settingsDropboxDraft = nil
	}
}

func (a *nativeApp) statusText() string {
	switch {
	case a.saveErr != "":
		return "Could not save: " + a.saveErr
	case a.dirty:
		return "Saving…"
	case !a.savedAt.IsZero():
		return "Saved " + a.savedAt.Format("15:04:05")
	default:
		return ""
	}
}

// selectedIDs returns the chosen notes in list order. The choice may name
// rows that a reload has since dropped, so only visible rows are returned.
func (a *nativeApp) selectedIDs() []string {
	if a.selection.Len() == 0 {
		return nil
	}
	ids := make([]string, 0, a.selection.Len())
	for _, n := range a.notes {
		if a.selection.Has(n.ID) {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

// moveSelected moves the chosen notes, saving pending edits first. The
// selection clears because those rows leave the current notebook view.
func (a *nativeApp) moveSelected(folderID string) {
	a.moveNotes(a.selectedIDs(), folderID)
}

// moveNotes moves the given notes to a notebook. Drop and the bulk menu share
// it, so a dragged note and a chosen one are handled the same way.
func (a *nativeApp) moveNotes(ids []string, folderID string) {
	if len(ids) == 0 {
		return
	}
	target := a.moveTarget(folderID)
	if target == nil {
		return
	}
	// Check the notebook the user saw, even if a pull moved the note while
	// the picker was open. A drag can also name a row outside the loaded page.
	parents := make(map[string]string, len(a.notes))
	for _, row := range a.notes {
		parents[row.ID] = row.ParentID
	}
	if a.note != nil {
		parents[a.note.ID] = a.note.ParentID
	}
	if !a.flushBeforeTransition() {
		return
	}
	var err error
	var undo []movedNote
	for _, id := range ids {
		parent, known := parents[id]
		var n *models.Note
		if !known {
			n, err = a.svc.GetNote(id)
			if err != nil {
				break
			}
			if n == nil {
				continue
			}
			parent = n.ParentID
		}
		n, err = a.svc.MoveNote(id, parent, folderID)
		if err != nil {
			break
		}
		if n == nil {
			continue
		}
		undo = append(undo, movedNote{id: id, parent: parent, destination: folderID})
		if a.note != nil && a.note.ID == id {
			a.applyNoteMetadata(n)
		}
	}
	moved := len(undo)
	if err != nil {
		a.saveErr = err.Error()
	} else {
		a.bulkMoveOpen = false
		if moved > 0 {
			a.selection.Clear()
		}
	}
	if moved > 0 {
		a.undoMove = undo
		a.reportMoved(moved, target)
		a.reloadNotebooks()
		a.reloadNotes()
	}
}

// movedNote is one note of an undoable move: where it is now and where it was.
type movedNote struct {
	id, parent, destination string
}

// undoMoveNotes returns the notes of the last move to the notebooks they came
// from. Moves apply at once, so the way back is this action rather than a
// question before the move.
func (a *nativeApp) undoMoveNotes() {
	a.undoMoveOf(a.undoMove, a.undoSeq)
}

// undoMoveOf returns the notes of one move to the notebooks they came from.
// seq names the move the caller was made for, so a toast that outlived a newer
// move reverts its own notes and leaves the newer undo standing.
func (a *nativeApp) undoMoveOf(undo []movedNote, seq int) {
	if len(undo) == 0 || !a.flushBeforeTransition() {
		return
	}
	if seq == a.undoSeq {
		a.undoMove = nil
	}
	restored := 0
	for _, m := range undo {
		n, err := a.svc.MoveNote(m.id, m.destination, m.parent)
		if err != nil {
			// A partial undo can already have moved rows out of this list.
			a.saveErr = err.Error()
			a.reloadNotebooks()
			a.reloadNotes()
			return
		}
		if n == nil {
			continue
		}
		restored++
		if a.note != nil && a.note.ID == n.ID {
			a.applyNoteMetadata(n)
		}
	}
	if restored == 0 {
		return
	}
	a.moveNotice = "Move undone"
	a.reloadNotebooks()
	a.reloadNotes()
	delete(a.announcedStatus, "move")
}

// clearUndo drops the undo a toast offered, and only that one: a toast that
// closes after a newer move leaves the newer undo standing.
func (a *nativeApp) clearUndo(seq int) {
	if seq == a.undoSeq {
		a.undoMove = nil
	}
}

// A sync can remove the destination after its picker or rail row was built.
func (a *nativeApp) moveTarget(id string) *models.Folder {
	nb, err := a.svc.GetNotebook(id)
	if err != nil {
		a.saveErr = err.Error()
	} else if nb == nil {
		a.saveErr = "Destination notebook no longer exists"
	}
	return nb
}

func (a *nativeApp) reportMoved(count int, target *models.Folder) {
	unit := "note"
	if count != 1 {
		unit = "notes"
	}
	a.moveNotice = fmt.Sprintf("Moved %d %s to “%s”", count, unit, target.Title)
	// The move says so and offers its undo in the window's own toast, which
	// owns its time, focus and dismissal. The toast captures the move it was
	// made for: a second move within its eight seconds gets its own toast and
	// its own undo, so the first ending or being undone leaves the second
	// alone.
	a.undoSeq++
	seq, undo := a.undoSeq, a.undoMove
	a.queueToast(ui.Toast{
		ID:      fmt.Sprintf("move-%d", seq),
		Title:   a.moveNotice,
		Type:    "success",
		Action:  "Undo",
		Timeout: 8 * time.Second,
		OnAction: func() {
			// The toast outlives the frame that made it; an undo behind a
			// dialog would change the vault unseen.
			if a.modalOpen() {
				return
			}
			a.undoMoveOf(undo, seq)
		},
		OnClose: func() { a.clearUndo(seq) },
	})
	// Two successive single-note moves can produce the same words.
	delete(a.announcedStatus, "move")
}

// openBulkDelete captures the selection the dialog will name, so the number it
// shows and the ids it deletes are the same list.
func (a *nativeApp) openBulkDelete() {
	a.bulkDeleteIDs = a.selectedIDs()
	a.bulkDeleteCount = len(a.bulkDeleteIDs)
	a.confirmBulkDelete = true
}

// deleteCapturedSelection deletes the rows the dialog named. A selection that
// changed since then is refused with a word, so nothing else is deleted.
func (a *nativeApp) deleteCapturedSelection() {
	ids := a.bulkDeleteIDs
	a.bulkDeleteIDs = nil
	if len(ids) == 0 {
		a.reloadNotes()
		return
	}
	if !sameIDs(ids, a.selectedIDs()) {
		a.queueToast(ui.Toast{
			ID:      "bulk-delete-changed",
			Title:   "The selection changed. Nothing was deleted.",
			Type:    "info",
			Timeout: 5 * time.Second,
		})
		return
	}
	a.deleteNotesByIDs(ids)
}

// sameIDs reports whether two lists hold the same ids, in any order.
func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]bool, len(a))
	for _, id := range a {
		seen[id] = true
	}
	for _, id := range b {
		if !seen[id] {
			return false
		}
	}
	return true
}

// deleteSelected deletes every chosen note. Pending edits to a note that is
// going away are written first, so its history keeps the text on screen.
func (a *nativeApp) deleteSelected() {
	a.deleteNotesByIDs(a.selectedIDs())
}

func (a *nativeApp) deleteNotesByIDs(ids []string) {
	if len(ids) == 0 {
		return
	}
	// A batch can hold the open note: write its draft before it goes, so the
	// version history keeps holds the text that was on screen.
	for _, id := range ids {
		if a.note != nil && a.note.ID == id {
			a.flush()
			break
		}
	}
	deleted := 0
	for _, id := range ids {
		if err := a.deleteNoteByID(id); err != nil {
			a.reloadNotebooks()
			a.reloadNotes()
			a.saveErr = err.Error()
			return
		}
		deleted++
	}
	a.selection.Clear()
	a.reloadNotebooks()
	a.reloadNotes()
	if deleted > 0 {
		a.queueToast(ui.Toast{
			ID:      fmt.Sprintf("delete-notes-%d", time.Now().UnixNano()),
			Title:   fmt.Sprintf("Deleted %d %s", deleted, plural(deleted, "note")),
			Type:    "success",
			Timeout: 5 * time.Second,
		})
		a.requestSync()
	}
}

func (a *nativeApp) modeLabel() string {
	if a.editing {
		return "Preview"
	}
	return "Edit"
}

func noteRowTitle(n *models.NoteSummary) string {
	title := noteTitle(n)
	switch {
	case n.IsTodo != 0 && n.TodoCompleted != 0:
		return "☑ " + title
	case n.IsTodo != 0:
		return "☐ " + title
	}
	return title
}

// noteTitle is a summary's title without the to-do glyph, which a list row
// draws as a real checkbox instead.
func noteTitle(n *models.NoteSummary) string {
	if strings.TrimSpace(n.Title) == "" {
		return "Untitled"
	}
	return n.Title
}

// excerpt is a list-row summary: whitespace collapsed and cut short, so a
// long note cannot blow up the row layout.
func excerpt(body string) string {
	return clip(body, 120)
}

// clip collapses whitespace and cuts s to n runes without scanning or
// allocating past the first n collapsed runes of a long note body.
func clip(s string, n int) string {
	if n <= 0 || s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(min(len(s), n*4+4))
	count := 0
	inSpace := true
	pendingSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				pendingSpace = true
				inSpace = true
			}
			continue
		}
		if pendingSpace {
			if count >= n {
				b.WriteString("…")
				return b.String()
			}
			b.WriteByte(' ')
			count++
			pendingSpace = false
		}
		if count >= n {
			b.WriteString("…")
			return b.String()
		}
		b.WriteRune(r)
		count++
		inSpace = false
	}
	return b.String()
}

// countWords counts whitespace-delimited words without allocating a slice.
func countWords(s string) int {
	n := 0
	inWord := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			inWord = false
		} else if !inWord {
			inWord = true
			n++
		}
	}
	return n
}

// bodyWordCount returns the cached word count for a.body, recomputing only
// when the body string changes.
func (a *nativeApp) bodyWordCount() int {
	wcStart := time.Now()
	if !a.wordCountReady || a.wordCountBody != a.body {
		a.wordCountVal = countWords(a.body)
		a.wordCountBody = a.body
		a.wordCountReady = true
	}
	a.metrics.observeAttrs(spanUIWordCount, wcStart,
		slog.Int("body_bytes", len(a.body)),
		slog.Int("words", a.wordCountVal),
	)
	return a.wordCountVal
}

// formatMarkdownPreview preserves single line breaks inside Markdown
// paragraphs (matching Joplin's default note renderer and the raw editor)
// while leaving code blocks, tables, math, headings, and inline spans intact.
func formatMarkdownPreview(src string) string {
	if !strings.Contains(src, "\n") {
		return src
	}
	return formatMarkdownPreviewWithDoc(parser.New(parser.Default), src)
}

func formatMarkdownPreviewWithDoc(d *parser.Document, src string) string {
	if !strings.Contains(src, "\n") {
		return src
	}
	// The preview's source is the note's unless previewSource rewrote it, in
	// which case it was parsed there already.
	if d.Source() != src {
		d.Set(src)
	}
	var breaks []int
	for i := 1; i < d.Len(); i++ {
		if d.Block(i).Kind != parser.Paragraph {
			continue
		}
		for _, inl := range d.Inlines(i) {
			if inl.Kind == parser.SoftBreak && inl.Start >= 0 && inl.Start <= len(src) {
				breaks = append(breaks, inl.Start)
			}
		}
	}
	if len(breaks) == 0 {
		return src
	}
	var b strings.Builder
	b.Grow(len(src) + len(breaks)*2)
	prev := 0
	for _, pos := range breaks {
		if pos < prev || pos > len(src) {
			continue
		}
		b.WriteString(src[prev:pos])
		b.WriteString("  ")
		prev = pos
	}
	b.WriteString(src[prev:])
	return b.String()
}

// Small chunks bound cold shaping work for the visible part of a long note.
// Short documents retain a single Markdown view.
const previewChunkRunes = 1000
const previewVirtualizeRunes = 12000
const previewEstimatedRowHeight = 500

// previewChunk is one Markdown view of a virtualized preview: its source, the
// byte where it starts in the full preview, and the block spacing in ems its
// first block loses by starting a new view.
type previewChunk struct {
	src   string
	start int
	top   float32
}

// previewBlock names a top-level block for the block spacing rule.
type previewBlock struct {
	kind  parser.Kind
	level int
}

// previewChunks virtualizes src for a test, without seam spacing.
func previewChunks(doc *parser.Document, src string, limit int) []string {
	pieces := previewChunksAbove(doc, src, limit, limit, nil)
	if len(pieces) == 0 {
		return nil
	}
	chunks := make([]string, len(pieces))
	for i, piece := range pieces {
		chunks[i] = piece.src
	}
	return chunks
}

// previewChunksAbove virtualizes a body longer than threshold runes into
// pieces of about limit runes. It cuts between top-level blocks, so every
// block keeps its layout, and splits a paragraph longer than threshold at line
// ends that no inline span crosses. Each piece after the first carries the
// block spacing its first block would have had inside one view; th resolves it
// when non-nil.
func previewChunksAbove(doc *parser.Document, src string, limit, threshold int, th *markdown.Theme) []previewChunk {
	if limit <= 0 || utf8.RuneCountInString(src) <= threshold {
		return nil
	}
	if doc.Source() != src {
		doc.Set(src)
	}
	type cut struct {
		at  int
		top float32
	}
	var cuts []cut
	var runes int
	var prev previewBlock
	hasPrev := false
	for i := 1; i < doc.Len(); i = doc.Block(i).Next {
		b := doc.Block(i)
		// The view skips footnote definitions and alert markers; leaving them
		// with an adjacent chunk keeps a seam between blocks that render.
		if b.Kind == parser.FootnoteDefinition || (b.Kind == parser.Paragraph && doc.LineCount(i) == 0) {
			continue
		}
		cur := previewBlock{kind: b.Kind, level: b.Level}
		blockRunes := utf8.RuneCountInString(src[b.Start:b.End])
		if b.Kind == parser.Paragraph && blockRunes > threshold {
			if runes > 0 {
				cuts = append(cuts, cut{at: b.Start, top: blockTop(th, prev, hasPrev, cur)})
			}
			last := b.Start
			for _, pos := range paragraphCuts(doc, src, i, limit) {
				cuts = append(cuts, cut{at: pos})
				last = pos
			}
			runes = utf8.RuneCountInString(src[last:b.End])
			prev, hasPrev = cur, true
			continue
		}
		if hasPrev && runes > 0 && runes+blockRunes > limit {
			cuts = append(cuts, cut{at: b.Start, top: blockTop(th, prev, hasPrev, cur)})
			runes = blockRunes
		} else {
			runes += blockRunes
		}
		prev, hasPrev = cur, true
	}
	if len(cuts) == 0 {
		return nil
	}
	pieces := make([]previewChunk, 0, len(cuts)+1)
	at := 0
	var top float32
	for _, c := range cuts {
		if c.at <= at || c.at >= len(src) {
			continue
		}
		pieces = append(pieces, previewChunk{src: src[at:c.at], start: at, top: top})
		at, top = c.at, c.top
	}
	if at < len(src) {
		pieces = append(pieces, previewChunk{src: src[at:], start: at, top: top})
	}
	if len(pieces) == 0 {
		return nil
	}
	return pieces
}

// blockTop returns the top spacing in ems markdown.View gives cur after prev:
// the block spacing, a heading's Bottom after it, and its Top before it.
func blockTop(th *markdown.Theme, prev previewBlock, hasPrev bool, cur previewBlock) float32 {
	if th == nil || !hasPrev {
		return 0
	}
	top := th.BlockSpacing
	if prev.kind == parser.Heading && prev.level >= 1 && prev.level <= 6 {
		top = th.Headings[prev.level-1].Bottom
	}
	if cur.kind == parser.Heading && cur.level >= 1 && cur.level <= 6 {
		top = max(top, th.Headings[cur.level-1].Top)
	}
	return top
}

// paragraphCuts returns the offsets in src where the block's paragraph can
// start a new Markdown view: the starts of its lines, far enough apart that
// each piece stays under limit runes, and outside every inline span so a link,
// emphasis or code span is never cut.
func paragraphCuts(doc *parser.Document, src string, block, limit int) []int {
	b := doc.Block(block)
	inlines := doc.Inlines(block)
	inSpan := func(pos int) bool {
		for _, inl := range inlines {
			switch inl.Kind {
			case parser.Code, parser.Emphasis, parser.Strong, parser.Strikethrough,
				parser.Link, parser.Image, parser.HTML, parser.Math, parser.FootnoteRef:
				if inl.Start < pos && pos < inl.End {
					return true
				}
			}
		}
		return false
	}
	var cuts []int
	runes := 0
	for pos := b.Start; pos < b.End; {
		nl := strings.IndexByte(src[pos:b.End], '\n')
		if nl < 0 {
			break
		}
		lineEnd := pos + nl
		runes += len([]rune(src[pos : lineEnd+1]))
		next := lineEnd + 1
		if runes >= limit && next < b.End && !inSpan(next) {
			cuts = append(cuts, next)
			runes = 0
		}
		pos = next
	}
	if len(cuts) > 0 {
		return cuts
	}
	// A paragraph written on one line has no line end to split at; wrap it at
	// rune boundaries that no span crosses, as a line break would.
	runes = 0
	for i := b.Start; i < b.End; {
		next := i + 1
		for next < b.End && src[next]&0xC0 == 0x80 {
			next++
		}
		runes++
		if runes >= limit && next < b.End && !inSpan(next) {
			cuts = append(cuts, next)
			runes = 0
		}
		i = next
	}
	return cuts
}

// prepareMarkdownOptions updates and returns the cached markdown.Options for
// the current note body and palette without allocating a new Theme or
// re-formatting unchanged Markdown on every frame.
func (a *nativeApp) prepareMarkdownOptions() string {
	// The settings dialog can change a.dark in the middle of a frame, after
	// workspace.view applied the old palette. Apply it here too, before the
	// Markdown theme is built, or the first dark frame caches light ink.
	applyPalette(a.dark)
	if a.mdThemeBodySize != sizeBody || a.mdThemeDark != a.dark {
		codeColors := editor.DefaultTheme(designTheme())
		// The default comment grey is 4.05:1 on the light code block; the
		// muted ink measures 5.62:1 there and 8.24:1 in the dark.
		codeColors.Tokens[editor.TokenComment].Color = inkSoft
		a.mdTheme = &markdown.Theme{
			Font:           fontSans,
			FontSize:       sizeBody,
			LineHeight:     1.6,
			CodeLineHeight: 1.45,
			BlockSpacing:   0.85,
			ItemSpacing:    0.28,
			Text:           inkNavy,
			Muted:          inkSoft,
			Link:           routeBlueDeep,
			LinkWeight:     600,
			// A link reads by its colour and weight at rest; the underline is
			// the hover state, so the pointer changes something.
			LinkUnderline: false,
			Strong:        inkNavy,
			StrongWeight:  600,
			Rule:          hairline,
			QuoteBar:      routeBlue.Alpha(0.55),
			QuoteText:     inkSoft,
			QuoteBarWidth: 4,
			Headings: [6]markdown.HeadingStyle{
				// Sizes snap to the app's type scale: 24, 20, 17, 15, 13 and
				// 12 DIP at 100%. Size carries the hierarchy; a 700 weight
				// outweighed the paragraphs and, in CJK, looked blocky.
				{Size: 24.0 / 17.0, Weight: 600, Color: inkNavy, Top: 1.35, Bottom: 0.5},
				{Size: 20.0 / 17.0, Weight: 600, Color: inkNavy, Top: 1.25, Bottom: 0.45},
				{Size: 17.0 / 17.0, Weight: 600, Color: inkNavy, Top: 1.1, Bottom: 0.4},
				{Size: sizeMarkdownH4 / sizeBody, Weight: 600, Color: inkNavy, Top: 1.0, Bottom: 0.35},
				{Size: 13.0 / 17.0, Weight: 600, Color: inkNavy, Top: 0.9, Bottom: 0.3},
				{Size: 12.0 / 17.0, Weight: 600, Color: inkSoft, Top: 0.85, Bottom: 0.3},
			},
			CodeFont:            fontMono,
			CodeSize:            sizeUI / sizeBody,
			Code:                inkNavy,
			CodeBackground:      paperSunken.Alpha(0.75),
			CodeBlockBackground: paperSunken.Alpha(0.55),
			CodeBlockBorder:     hairline,
			CodeBlockRadius:     radiusControl,
			CodeCopyRadius:      radiusControl,
			CodeColors:          codeColors,
			TableBorder:         hairline,
			TableHeader:         paperSunken.Alpha(0.65),
			TableStripe:         paperSunken.Alpha(0.28),
			TableRadius:         radiusControl,
			ImageRadius:         radiusControl,
			// 15em at 17px keeps a two-column table inside the 700 DIP
			// measure; the renderer scrolls wider tables sideways.
			TableMaxColumn: 15,
			Checkbox:       routeBlue,
		}
		a.mdThemeDark = a.dark
		a.mdThemeBodySize = sizeBody
		// markdown.View caches by this key. A palette change must make a
		// new view, or the old light-theme text stays dark on the dark card.
		a.pdfRevision++
	}
	if !a.previewReady || a.previewRaw != a.body {
		a.previewRaw = a.body
		if a.previewDoc == nil {
			a.previewDoc = parser.New(parser.Default)
		}
		rows := map[string]attachmentPreview{}
		source, lines := previewSource(a.previewDoc, a.body, func(id string) attachmentPreview {
			p := a.previewAttachment(id)
			if p.kind == attachmentRow {
				rows[id] = p
			}
			return p
		})
		a.previewLines = lines
		a.previewRows = rows
		a.previewBody = formatMarkdownPreviewWithDoc(a.previewDoc, source)
		pieces := previewChunksAbove(a.previewDoc, a.previewBody, previewChunkRunes, previewVirtualizeRunes, a.mdTheme)
		a.previewChunks = nil
		a.previewChunkStarts = a.previewChunkStarts[:0]
		a.previewChunkTops = a.previewChunkTops[:0]
		for _, piece := range pieces {
			a.previewChunks = append(a.previewChunks, piece.src)
			a.previewChunkStarts = append(a.previewChunkStarts, piece.start)
			a.previewChunkTops = append(a.previewChunkTops, piece.top)
		}
		if a.previewPreserveBody == "" || a.previewPreserveBody != a.body {
			a.previewList = ui.ListState{EstimatedRowHeight: previewEstimatedRowHeight}
			a.previewListScroll = ui.ScrollState{}
		}
		a.previewPreserveBody = ""
		a.previewReady = true
	}
	a.md.Theme = a.mdTheme
	a.md.WrapCode = true
	a.md.OnLink = nil
	// A Markdown attachment draws through the same view, inside its block.
	if a.md.Code == nil {
		a.attachmentMD = &markdown.Options{WrapCode: true, LoadImage: a.md.LoadImage, OnLink: a.openLink}
		a.md.Code = map[string]func(*ui.Context, *markdown.CodeBlockView){
			mermaidFence:            a.mermaidView,
			"Mermaid":               a.mermaidView, // the fence as some notes spell it
			attachmentMarkdownFence: a.attachmentMarkdown,
			attachmentRowFence:      a.attachmentRowView,
			attachmentPDFFence:      a.pdfBlockView,
		}
	}
	a.attachmentMD.Theme = a.md.Theme
	// Taking the links means heading anchors and joplin:// links reach
	// openLink too, which scrolls anchors and opens the named note.
	// A rewritten <img> or PDF figure is a link too, which opens its file.
	if strings.Contains(a.previewBody, "](:/") || strings.Contains(a.body, "joplin://") {
		a.md.OnLink = a.openLink
	}
	return a.previewBody
}

// renameSelectedRail starts inline rename for the chosen notebook or tag, the
// keyboard counterpart of a row's double click.
func (a *nativeApp) renameSelectedRail() {
	if a.inlineRenameKind != "" {
		return
	}
	switch {
	case a.selectedTag != "":
		if tag := a.tagByID(a.selectedTag); tag != nil {
			a.startInlineRename("tag", tag.ID, tag.Title)
		}
	case a.selectedNotebook != "" && a.selectedNotebook != conflictsRail:
		if nb := a.notebookByID(a.selectedNotebook); nb != nil {
			a.startInlineRename("notebook", nb.ID, nb.Title)
		}
	}
}

// startInlineRename enters inline editing for a notebook or tag in the sidebar.
// A rename already armed is written first, so its name is never lost and the
// field never follows a different row.
func (a *nativeApp) startInlineRename(kind, id, title string) {
	if a.inlineRenameKind != "" {
		a.commitInlineRename()
	}
	a.inlineRenameKind = kind
	a.inlineRenameID = id
	a.inlineRenameTitle = title
	a.inlineRenameFocus = true
}

func (a *nativeApp) cancelInlineRename() {
	a.inlineRenameKind = ""
	a.inlineRenameID = ""
	a.inlineRenameTitle = ""
	a.inlineRenameFocus = false
}

func (a *nativeApp) commitInlineRename() {
	kind, id := a.inlineRenameKind, a.inlineRenameID
	title := strings.TrimSpace(a.inlineRenameTitle)
	a.cancelInlineRename()
	if title == "" || id == "" {
		return
	}
	switch kind {
	case "notebook":
		nb := a.notebookByID(id)
		if nb == nil || nb.Title == title {
			return
		}
		updated := *nb
		updated.Title = title
		if err := a.svc.UpdateNotebook(&updated); err != nil {
			a.saveErr = err.Error()
			return
		}
		a.reloadNotebooks()
	case "tag":
		tag := a.tagByID(id)
		if tag == nil || tag.Title == title {
			return
		}
		updated := *tag
		updated.Title = title
		if err := a.svc.UpdateTag(&updated); err != nil {
			a.saveErr = err.Error()
			return
		}
		a.reloadTags()
		a.reloadNoteTags()
	}
}

// openPalette opens the Spotlight-style command and note switcher palette.
func (a *nativeApp) openPalette() {
	// Another modal already owns the screen; the palette must not stack over it.
	if a.modalOpen() && !a.paletteOpen {
		return
	}
	a.paletteQuery = ""
	a.paletteEntries = nil
	a.paletteIndex = 0
	a.paletteFocus = true
	a.paletteOpen = true
}

func (a *nativeApp) openPaletteNote(n *models.NoteSummary) {
	a.paletteOpen = false
	a.openNoteRow(n.ID, n.ParentID, n.IsConflict)
}

// openExternalNote shows the note a joplin://x-callback-url/openNote link
// names, which may sit in a notebook the list is not showing. It reports
// false, leaving a status message, when the note cannot be opened.
func (a *nativeApp) openExternalNote(id string) bool {
	note, err := a.svc.GetNote(id)
	if err != nil {
		a.saveErr = err.Error()
		return false
	}
	if note == nil {
		a.saveErr = "That note is not in this vault yet."
		return false
	}
	a.paletteOpen = false
	return a.openNoteRow(note.ID, note.ParentID, note.IsConflict)
}

// openNoteRow selects the notebook (or the Conflicts rail) of a note and its
// row, paging the list until the row is loaded. A draft that could not be
// saved keeps the editor where it is.
func (a *nativeApp) openNoteRow(id, parentID string, isConflict int) bool {
	a.flush()
	if a.dirty {
		return false
	}
	notebook := a.selectedNotebook
	if isConflict != 0 {
		notebook = conflictsRail
	} else if notebook != "" {
		notebook = parentID
	}
	a.selectedNotebook, a.selectedTag, a.query = notebook, "", ""
	a.selectedID = id
	a.restoring = true
	a.reloadNotes()
	a.restoring = false
	for a.rowOf(id) < 0 && a.hasMore && a.cursor != "" {
		page, err := a.svc.ListNoteSummaries(a.noteFilter(a.cursor))
		if err != nil {
			a.saveErr = err.Error()
			return false
		}
		a.notes = append(a.notes, page.Notes...)
		a.hasMore, a.cursor = page.HasMore, page.NextCursor
	}
	a.showNote(id)
	a.list.ScrollIntoView(a.selectedNote)
	a.remember(id)
	if a.narrow {
		a.narrowEditor = true
	}
	return a.note != nil && a.note.ID == id
}

// Native callbacks do not pass through the toolkit's modal shortcut guard, and
// the menu bar still works while a dialog is open. Every modal in this app is
// listed here: a menu action that changes the vault must not run behind one.
func (a *nativeApp) modalOpen() bool {
	return a.confirmDelete || a.confirmBulkDelete || a.confirmDeleteNotebook ||
		a.confirmDeleteTag || a.notebookBlocked || a.notebookOpen || a.tagOpen ||
		a.settingsOpen || a.syncDetailsOpen || a.savedOpen || a.savedDelete != "" ||
		a.resolveConflict || a.paletteOpen || a.shortcutsOpen || a.confirmImport ||
		a.confirmRemoveSample || a.historyOpen || a.tourOpen || a.mdImportOpen ||
		a.confirmRestoreDraft
}

// anyMenuOpen reports a popover that holds the pointer or the keys. Menus are
// not modal, so modalOpen does not know them, and a rename must close for them
// too.
func (a *nativeApp) anyMenuOpen() bool {
	return a.sortOpen || a.savedMenuOpen || a.tagMenuOpen || a.noteMenuOpen ||
		a.moveOpen || a.bulkMoveOpen
}

// closeMenus closes every popover. A dialog or the palette takes the screen,
// and a menu left open over its scrim looks live but cannot be used.
func (a *nativeApp) closeMenus() {
	a.sortOpen, a.savedMenuOpen, a.tagMenuOpen = false, false, false
	a.noteMenuOpen, a.moveOpen, a.bulkMoveOpen = false, false, false
}

func (a *nativeApp) menuAction(fn func()) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) {
		if a.modalOpen() {
			if a.beep != nil {
				a.beep()
			}
			return
		}
		fn()
		if a.invalidate != nil {
			a.invalidate()
		}
	}
}

// menuActionAlways runs an action that changes no vault state, so it stays
// usable while a dialog or the palette is open. The theme toggle is one: a
// person can change the appearance without dismissing what they are reading.
func (a *nativeApp) menuActionAlways(fn func()) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) {
		fn()
		if a.invalidate != nil {
			a.invalidate()
		}
	}
}

func (a *nativeApp) toggleDark() {
	dark := !a.dark
	if err := saveDarkSetting(a.db, dark); err != nil {
		a.saveErr = err.Error()
		return
	}
	a.dark, a.savedDark = dark, dark
	// The settings draft owns the dialog's Appearance control and is what
	// Save writes back. Keep it on the theme the shortcut just applied, so
	// the control does not show the old choice and Save does not undo it.
	if a.settingsOpen {
		a.settings.Dark = dark
	}
}

// appMenu builds the native OS menu bar for Joplin Lite.
func (a *nativeApp) appMenu() *mygo.Menu {
	do := a.menuAction

	var items []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		items = append(items, &mygo.MenuItem{
			Label: "Joplin Lite",
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				mygo.Separator(),
				{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: do(a.openSettings)},
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		})
	}

	removeSample := &mygo.MenuItem{Label: "Remove Sample Notebook…", Click: do(a.openRemoveSample)}
	if !a.sampleRemovalAvailable() {
		removeSample.Disabled = true
	}
	a.removeSampleItem = removeSample
	syncNow := &mygo.MenuItem{Label: "Sync Now", Accelerator: "CmdOrCtrl+R", Click: do(a.syncNow)}
	if a.target == targetOff {
		syncNow.Disabled = true
	}
	a.syncNowItem = syncNow
	fileItems := []*mygo.MenuItem{
		{Label: "New Note", Accelerator: "CmdOrCtrl+N", Click: do(a.newNote)},
		{Label: "New Notebook…", Accelerator: "CmdOrCtrl+Shift+N", Click: do(a.openNewNotebook)},
		{Label: "New Tag…", Accelerator: "CmdOrCtrl+Shift+T", Click: do(a.openNewTag)},
		mygo.Separator(),
		{Label: "Save Note", Accelerator: "CmdOrCtrl+S", Click: do(a.flush)},
		{Label: "Attach Files…", Click: do(a.promptAttachFiles)},
		mygo.Separator(),
		{Label: "Export All Notes (JEX)…", Accelerator: "CmdOrCtrl+Shift+E", Click: do(a.exportAll)},
		{Label: "Import JEX Archive…", Click: do(a.chooseImportArchive)},
		{Label: "Import Markdown Folder…", Click: do(a.importMarkdownFolder)},
		removeSample,
		mygo.Separator(),
		syncNow,
		mygo.Separator(),
	}
	if runtime.GOOS != "darwin" {
		fileItems = append(fileItems,
			&mygo.MenuItem{Label: "Settings…", Accelerator: "CmdOrCtrl+,", Click: do(a.openSettings)},
			mygo.Separator(),
		)
	}
	fileItems = append(fileItems, &mygo.MenuItem{Role: mygo.RoleClose})

	items = append(items,
		&mygo.MenuItem{Label: "File", Submenu: fileItems},
		&mygo.MenuItem{
			Label: "Edit",
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleUndo},
				{Role: mygo.RoleRedo},
				mygo.Separator(),
				{Role: mygo.RoleCut},
				{Role: mygo.RoleCopy},
				{Role: mygo.RolePaste},
				{Role: mygo.RoleSelectAll},
				mygo.Separator(),
				{Label: "Find in Note…", Accelerator: "CmdOrCtrl+F", Click: do(a.startFind)},
				{Label: "Command Palette…", Accelerator: "CmdOrCtrl+P", Click: do(a.openPalette)},
			},
		},
		&mygo.MenuItem{
			Label: "View",
			Submenu: []*mygo.MenuItem{
				{Label: "Toggle Edit / Preview", Accelerator: "CmdOrCtrl+E", Click: do(a.toggleEdit)},
				{Label: "Toggle Notebooks Sidebar", Accelerator: "CmdOrCtrl+\\", Click: do(func() {
					a.railOpen = !a.railOpen
				})},
				mygo.Separator(),
				{Label: "Back", Accelerator: "CmdOrCtrl+[", Click: do(func() { a.goHistory(-1) })},
				{Label: "Forward", Accelerator: "CmdOrCtrl+]", Click: do(func() { a.goHistory(1) })},
				mygo.Separator(),
				{Label: "Toggle Dark Appearance", Accelerator: "CmdOrCtrl+Shift+D", Click: a.menuActionAlways(a.toggleDark)},
				mygo.Separator(),
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		&mygo.MenuItem{Role: mygo.RoleWindowMenu},
		&mygo.MenuItem{
			Label: "Help",
			Submenu: []*mygo.MenuItem{
				{Label: "Quick Tour", Click: do(a.openTour)},
				{Label: "Keyboard Shortcuts", Accelerator: "CmdOrCtrl+/", Click: do(a.openShortcuts)},
			},
		},
	)
	return mygo.NewMenu(items)
}

// dockMenu builds the macOS Dock icon menu.
func (a *nativeApp) dockMenu() *mygo.Menu {
	syncNow := &mygo.MenuItem{Label: "Sync Now", Click: a.menuAction(a.syncNow)}
	if a.target == targetOff {
		syncNow.Disabled = true
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "New Note", Click: a.menuAction(a.newNote)},
		syncNow,
	})
}

// openNativeWindow opens the native workspace. It returns the window so the
// caller keeps the same lifecycle handling as the webview shell, and the
// workspace so an incoming joplin:// link can select a note in it.
func openNativeWindow(be *backend) (*mygo.Window, *nativeApp) {
	app := newNativeApp(be.db)
	app.be = be
	if be != nil {
		be.setMetrics(app.metrics)
	}
	app.loadSettings = be.Settings
	app.applySettings = be.ApplySettings
	app.target, app.targetSet = be.Settings().Target, true
	app.beep = mygo.Shell.Beep
	mygo.App.SetMenu(app.appMenu())
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.SetMenu(app.dockMenu())
	}
	view := app.view
	if windowsChrome || runtime.GOOS == "darwin" {
		appearance := mygo.ThemeLight
		if app.dark {
			appearance = mygo.ThemeDark
		}
		mygo.Theme.SetSource(appearance)
		lastDark := app.dark
		view = func(c *ui.Context) {
			if app.dark != lastDark {
				lastDark = app.dark
				appearance := mygo.ThemeLight
				if app.dark {
					appearance = mygo.ThemeDark
				}
				// Applying appearance invalidates native content. Queue it
				// outside the frame rather than re-entering its renderer.
				go mygo.Theme.SetSource(appearance)
			}
			app.view(c)
		}
	}
	opts := mygo.WindowOptions{
		Title:     "Joplin Lite",
		Width:     1280,
		Height:    800,
		MinWidth:  900,
		MinHeight: 600,
		StateKey:  "native-main",
		Content:   ui.View(view),
	}
	if runtime.GOOS == "darwin" {
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
		opts.TitleBarHeight = 44
		opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 16}
		opts.Vibrancy = mygo.VibrancySidebar
	} else if windowsChrome {
		configureWindowsChrome(&opts)
	}
	win := mygo.NewWindow(opts)
	win.OnClose(app.onClose)
	win.OnClosed(func() {
		if app.be != nil {
			app.be.setNotify(nil)
		}
		app.flush()
		if app.saveTimer != nil {
			app.saveTimer.Stop()
		}
		if app.syncPoll != nil {
			app.syncPoll.Stop()
		}
		app.metrics.logSummary("window closed")
	})
	if *smoke {
		// Native content has no page to evaluate, so the smoke check captures
		// the rendered window instead and quits.
		go func() {
			time.Sleep(*smokeIn)
			if png, err := win.CapturePage(); err == nil {
				_ = os.WriteFile("tmp/native-smoke.png", png, 0o644)
			}
			mygo.App.Quit()
		}()
	}
	return win, app
}
