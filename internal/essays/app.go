package essays

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settings struct {
	AutoCloseBrackets  bool
	IncludeDescendants bool
	CompactNotes       bool
	NoteSort           string
	Appearance         string
	CloseAction        string
	AutoCheckUpdates   bool
	DismissedVersion   string
	SidebarWidth       float32
	ListWidth          float32
	Sync               syncSettings
	ImageStorage       struct {
		Provider     string
		Options      map[string]map[string]string
		LocalFolders []string
	}
	Markdown struct {
		FontFamily string
		FontSize   float32
	}
}

func loadSettings(dir string) settings {
	var defaults settings
	defaults.AutoCloseBrackets = true
	defaults.IncludeDescendants = true
	defaults.Markdown.FontSize = 18
	defaults.Appearance = "system"
	defaults.CloseAction = "quit"
	defaults.AutoCheckUpdates = true
	defaults.Sync.AutoSync = true
	defaults.Sync.IntervalMinutes = 5
	defaults.ImageStorage.Provider = "local"
	defaults.SidebarWidth, defaults.ListWidth = 218, 320
	data, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		return defaults
	}
	cfg := defaults
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaults
	}
	return cfg
}

type app struct {
	store            *store
	window           *mygo.Window
	tray             *mygo.Tray
	ctx              context.Context
	profile          string
	settings         settings
	settingsDraft    settings
	settingsOpen     *ui.Signal[bool]
	settingsError    error
	settingsSyncTest string
	testingSync      bool
	fontSizeDraft    float64
	syncMinutesDraft float64
	syncing          bool
	syncStatus       string
	nextSync         time.Time
	update           *availableUpdate
	updateStatus     string
	checkingUpdate   bool
	installingUpdate bool
	noStatusCount    int
	sidebarScroll    *ui.ScrollState
	filter           noteFilter
	deleteNoteOpen   *ui.Signal[bool]
	reloadNoteOpen   *ui.Signal[bool]
	labelsOpen       *ui.Signal[bool]
	labelEdit        labelDraft
	notebookOpen     *ui.Signal[bool]
	notebookEdit     notebookDraft
	statuses         []label
	tags             []label
	images           map[string]editor.ImageResource
	pendingImages    map[string]int
	imageFields      map[string]*string
	notebooks        []notebook
	notes            []noteSummary
	scrollNoteID     string
	activeNotebook   string
	search           string
	focusSearch      bool
	focusTitle       bool
	collapsed        map[string]bool
	deleteNoteID     string
	labelScope       string
	tagTarget        string
	layoutSaveAt     time.Time
	lastSidebarWidth float32
	lastListWidth    float32
	helpOpen         *ui.Signal[bool]
	revision         *ui.Signal[uint64]
	notesRevision    *ui.Signal[uint64]
	saveRevision     *ui.Signal[uint64]
	uiBindings       *uiBindings
	openNote         note
	editor           *editor.Editor
	lineEnding       editor.LineEnding
	savedVersion     uint64
	seenVersion      uint64
	title            string
	seenTitle        string
	cancelAutosave   func()
	saveError        error
	viewError        error
}

//go:embed tray.png
var trayIcon []byte

func Run() error {
	dir, err := dataDir()
	if err != nil {
		return err
	}
	mygo.App.SetName("Essays")
	mygo.App.SetPath(mygo.PathUserData, dir)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	profileLock, err := lockProfile(dir)
	if err != nil {
		return err
	}
	defer profileLock.Close()
	store, err := openStore(dir)
	if err != nil {
		return err
	}
	defer store.db.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &app{store: store, profile: dir, ctx: ctx, settings: loadSettings(dir),
		images: make(map[string]editor.ImageResource), focusSearch: true,
		settingsOpen: ui.NewSignal(false), deleteNoteOpen: ui.NewSignal(false), reloadNoteOpen: ui.NewSignal(false),
		labelsOpen: ui.NewSignal(false), notebookOpen: ui.NewSignal(false), helpOpen: ui.NewSignal(false), revision: ui.NewSignal(uint64(0))}
	a.loadSyncStatus()
	a.reload()
	quitting := false
	offBeforeQuit := mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if !a.leaveNote() {
			event.PreventDefault()
			if !event.SessionEnding && a.window != nil {
				a.showWindow()
				a.afterChange(nil)()
			}
			return
		}
		a.saveWorkspaceLayout()
		quitting = true
	})
	defer offBeforeQuit()
	offQuitCanceled := mygo.App.OnQuitCanceled(func() { quitting = false })
	defer offQuitCanceled()
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.window != nil {
			a.showWindow()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.window != nil {
			a.showWindow()
		}
	})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: "Essays", Width: 1100, Height: 720,
			MinWidth: 780, MinHeight: 400, Content: ui.View(a.view),
		})
		a.window = window
		a.configureTray()
		go a.syncClock()
		if a.settings.AutoCheckUpdates && os.Getenv("ESSAYS_DEV_DATA_DIR") == "" {
			a.startUpdateCheck(false)
		}
		window.OnClose(func(event *mygo.CloseEvent) {
			if quitting {
				return
			}
			if !a.leaveNote() {
				event.PreventDefault()
				a.afterChange(nil)()
				return
			}
			a.saveWorkspaceLayout()
			if a.tray != nil {
				event.PreventDefault()
				window.Hide()
				if runtime.GOOS == "darwin" {
					mygo.App.Dock.Hide()
				}
			}
		})
	})
	return mygo.App.Run()
}

func (a *app) showWindow() {
	if runtime.GOOS == "darwin" {
		mygo.App.Dock.Show()
	}
	a.window.Show()
	a.window.Focus()
}

func (a *app) reload() {
	notebooks, err := a.store.notebooks()
	if err != nil {
		a.viewError = err
		return
	}
	a.notebooks = notebooks
	a.statuses, err = a.store.labels("status")
	if err != nil {
		a.viewError = err
		return
	}
	a.tags, err = a.store.labels("tag")
	if err != nil {
		a.viewError = err
		return
	}
	if a.activeNotebook != "" && a.notebookName(a.activeNotebook) == "" {
		a.activeNotebook = ""
	}
	a.filter.statuses = slices.DeleteFunc(a.filter.statuses, func(id string) bool {
		return !slices.ContainsFunc(a.statuses, func(item label) bool { return item.id == id })
	})
	a.filter.tags = slices.DeleteFunc(a.filter.tags, func(id string) bool {
		return !slices.ContainsFunc(a.tags, func(item label) bool { return item.id == id })
	})
	a.reloadNotes()
}

func (a *app) reloadNotes() {
	if err := a.store.db.QueryRow("SELECT COUNT(*) FROM note WHERE deleted_at IS NULL AND status_id IS NULL").Scan(&a.noStatusCount); err != nil {
		a.viewError = err
		return
	}
	notes, err := a.store.notes(a.activeNotebook, a.search, a.settings.IncludeDescendants, a.filter)
	a.viewError = err
	if err == nil {
		slices.SortStableFunc(notes, func(left, right noteSummary) int {
			if left.pinned != right.pinned {
				if left.pinned {
					return -1
				}
				return 1
			}
			switch a.settings.NoteSort {
			case "oldest":
				if left.updatedAt < right.updatedAt {
					return -1
				}
				if left.updatedAt > right.updatedAt {
					return 1
				}
			case "title":
				return strings.Compare(strings.ToLower(left.title), strings.ToLower(right.title))
			}
			return 0
		})
		a.notes = notes
		if a.notesRevision != nil {
			a.notesRevision.Set(a.notesRevision.Peek() + 1)
		}
	}
}

func (a *app) selectNote(id string) {
	if id == a.openNote.id || !a.leaveNote() {
		return
	}
	item, err := a.store.note(id)
	a.viewError = err
	if err != nil {
		return
	}
	a.openNote = item
	a.title, a.seenTitle = item.title, item.title
	a.editor = editor.New(item.body)
	a.editor.Focus()
	a.lineEnding = editor.DetectLineEnding(item.body)
	a.savedVersion, a.seenVersion = a.editor.Version(), a.editor.Version()
}

func (a *app) leaveNote() bool {
	if a.pendingImages[a.openNote.id] > 0 {
		a.viewError = errors.New("wait for the current image upload to finish")
		return false
	}
	return a.save()
}

func (a *app) save() bool {
	if a.cancelAutosave != nil {
		a.cancelAutosave()
		a.cancelAutosave = nil
	}
	if a.editor == nil {
		return true
	}
	version := a.editor.Version()
	body := a.openNote.body
	if version != a.savedVersion {
		body = editor.ExportMarkdownWithLineEnding(a.editor.Committed(), a.lineEnding)
	}
	changed := a.title != a.openNote.title || body != a.openNote.body
	item, err := a.store.updateNote(a.openNote, a.title, body)
	a.saveError = err
	if a.saveRevision != nil {
		defer func() { a.saveRevision.Set(a.saveRevision.Peek() + 1) }()
	}
	if err != nil {
		return false
	}
	a.openNote, a.savedVersion = item, version
	a.seenVersion, a.seenTitle = version, a.title
	if changed {
		a.reloadNotes()
	}
	return true
}

func (a *app) scheduleAutosave(c *ui.Context) bool {
	if a.editor == nil {
		return false
	}
	version := a.editor.Version()
	if version == a.seenVersion && a.title == a.seenTitle {
		return false
	}
	a.seenVersion, a.seenTitle = version, a.title
	wasPending := a.cancelAutosave != nil
	if wasPending {
		a.cancelAutosave()
	}
	a.cancelAutosave = c.After(700*time.Millisecond, func() {
		// An editor change may still be waiting for its frame callback.
		if !a.scheduleAutosave(c) {
			a.save()
		}
	})
	if !wasPending {
		a.saveRevision.Set(a.saveRevision.Peek() + 1)
	}
	return true
}

func (a *app) view() {
	a.ensureUIState()
	c := ui.Current()
	type workspaceState struct {
		revision uint64
		size     ui.Size
		palette  *workspacePalette
	}
	// Child controls observe their own geometry. Rebuilding the workspace in
	// response to those reads would replace the controls during layout.
	ui.DynamicOn(func() workspaceState {
		return workspaceState{revision: a.revision.Get(), size: c.Size().Get(), palette: a.workspacePalette(c)}
	}, func(state workspaceState) {
		a.render(state.palette, state.size.Width)
	})
}

func (a *app) render(p *workspacePalette, width float32) {
	c := ui.Current()
	c.SetTheme(&p.theme)
	shortcuts := ui.Ctrl
	if runtime.GOOS == "darwin" {
		shortcuts = ui.Cmd
	}
	ui.Shortcut(shortcuts, ui.KeyS, func() { a.save() })
	ui.Shortcut(shortcuts, ui.KeyN, a.afterChange(a.addNote))
	ui.Shortcut(shortcuts, ui.KeyF, a.afterChange(func() { a.focusSearch = true }))
	ui.Shortcut(shortcuts, ui.KeyComma, a.afterChange(a.openSettings))
	ui.Shortcut(shortcuts, ui.KeySlash, a.afterChange(func() { a.helpOpen.Set(true) }))
	a.workspace(ui.Current(), p, width)
	a.settingsModal(ui.Current())
	a.labelsModal(ui.Current())
	a.notebookModal(ui.Current())
	a.confirmDeleteNote(ui.Current())
	a.confirmReloadNote(ui.Current())
	ui.AlertDialog(a.helpOpen, "Keyboard shortcuts",
		"Cmd/Ctrl+N  New note\nCmd/Ctrl+F  Find notes\nCmd/Ctrl+S  Save note\nCmd/Ctrl+,  Settings",
		ui.AlertButton{Label: "Done"})
}

func (a *app) addNote() {
	if a.activeNotebook == "" {
		a.viewError = errors.New("select a notebook to create a note in it")
		return
	}
	if !a.leaveNote() {
		return
	}
	id, err := a.store.createNote(a.activeNotebook)
	a.viewError = err
	if err == nil {
		a.search, a.filter = "", noteFilter{}
		a.reloadNotes()
		a.selectNote(id)
		a.focusTitle = true
	}
}

func (a *app) confirmReloadNote(c *ui.Context) {
	ui.AlertDialog(a.reloadNoteOpen, "Reload saved note?", "The editor will discard the unsaved draft.",
		ui.AlertButton{Label: "Cancel"}, ui.AlertButton{Label: "Discard draft", Destructive: true, OnClick: a.afterChange(func() {
			id := a.openNote.id
			a.editor, a.openNote, a.saveError = nil, note{}, nil
			a.selectNote(id)
			a.reload()
		})})
}
