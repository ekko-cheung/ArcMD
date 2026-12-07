package essays

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type settings struct {
	AutoCloseBrackets  bool
	IncludeDescendants bool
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
	defaults.SidebarWidth, defaults.ListWidth = 218, 260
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
	settingsOpen     bool
	settingsError    error
	fontSizeDraft    float64
	syncMinutesDraft float64
	syncing          bool
	syncStatus       string
	nextSync         time.Time
	update           *availableUpdate
	updateStatus     string
	checkingUpdate   bool
	installingUpdate bool
	filter           noteFilter
	filtersOpen      bool
	detailsOpen      bool
	deleteNoteOpen   bool
	reloadNoteOpen   bool
	details          noteDetails
	labelsOpen       bool
	labelEdit        labelDraft
	notebookOpen     bool
	notebookEdit     notebookDraft
	statuses         []label
	tags             []label
	images           map[string]editor.ImageResource
	pendingImages    map[string]int
	imageFields      map[string]*string
	notebooks        []notebook
	notes            []noteSummary
	activeNotebook   string
	search           string
	focusSearch      bool
	helpOpen         bool
	openNote         note
	editor           *editor.Editor
	lineEnding       editor.LineEnding
	savedVersion     uint64
	seenVersion      uint64
	title            string
	seenTitle        string
	saveAt           time.Time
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
	a := &app{store: store, profile: dir, ctx: ctx, settings: loadSettings(dir), images: make(map[string]editor.ImageResource)}
	a.loadSyncStatus()
	a.reload()
	if len(a.notes) > 0 {
		a.selectNote(a.notes[0].id)
	}
	cancelQuit := mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if !a.leaveNote() {
			event.PreventDefault()
		}
	})
	defer cancelQuit()
	mygo.App.OnActivate(func(visible bool) {
		if !visible && a.window != nil {
			a.window.Show()
			a.window.Focus()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		if a.window != nil {
			a.window.Show()
			a.window.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: "Essays", Width: 1200, Height: 800,
			MinWidth: 780, MinHeight: 500, Content: ui.View(a.view),
		})
		a.window = window
		a.configureTray()
		go a.syncClock()
		if a.settings.AutoCheckUpdates && os.Getenv("ESSAYS_DEV_DATA_DIR") == "" {
			a.startUpdateCheck(false)
		}
		window.OnClose(func(event *mygo.CloseEvent) {
			if !a.leaveNote() {
				event.PreventDefault()
				window.Invalidate()
				return
			}
			if a.tray != nil {
				event.PreventDefault()
				window.Hide()
			}
		})
	})
	return mygo.App.Run()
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
	a.reloadNotes()
}

func (a *app) reloadNotes() {
	notes, err := a.store.notes(a.activeNotebook, a.search, a.settings.IncludeDescendants, a.filter)
	a.viewError = err
	if err == nil {
		a.notes = notes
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
	a.lineEnding = editor.DetectLineEnding(item.body)
	a.savedVersion, a.seenVersion = a.editor.Version(), a.editor.Version()
	a.saveAt = time.Time{}
}

func (a *app) leaveNote() bool {
	if a.pendingImages[a.openNote.id] > 0 {
		a.viewError = errors.New("wait for the current image upload to finish")
		return false
	}
	return a.save()
}

func (a *app) save() bool {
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
	a.saveAt = time.Time{}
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

func (a *app) autosave(c *ui.Context) {
	if a.editor == nil {
		return
	}
	now := c.Now()
	version := a.editor.Version()
	if version != a.seenVersion || a.title != a.seenTitle {
		a.seenVersion, a.seenTitle = version, a.title
		a.saveAt = now.Add(700 * time.Millisecond)
	}
	if !a.saveAt.IsZero() {
		if now.Before(a.saveAt) {
			c.After(a.saveAt.Sub(now))
		} else {
			a.save()
		}
	}
}

func (a *app) view(c *ui.Context) {
	a.applyTheme(c)
	a.autosave(c)
	shortcuts := ui.Ctrl
	if runtime.GOOS == "darwin" {
		shortcuts = ui.Cmd
	}
	c.OnWindowShortcut(shortcuts, ui.KeyS, func() { a.save() })
	c.OnWindowShortcut(shortcuts, ui.KeyN, a.addNote)
	c.OnWindowShortcut(shortcuts, ui.KeyF, func() { a.focusSearch = true })
	c.OnWindowShortcut(shortcuts, ui.KeyComma, a.openSettings)
	c.OnWindowShortcut(shortcuts, ui.KeySlash, func() { a.helpOpen = true })
	width, _ := c.Size()
	sidebar := min(max(a.settings.SidebarWidth, 160), 275)
	list := min(max(a.settings.ListWidth, 205), 310)
	ui.Row(c).Fill().Children(func() {
		a.notebookPane(c.Key("notebooks"), sidebar)
		a.noteListPane(c.Key("notes"), list)
		a.editPane(c.Key("editor"), max(1, width-sidebar-list))
	})
	a.settingsModal(c.Key("settings"))
	a.detailsModal(c.Key("details"))
	a.filtersModal(c.Key("filters"))
	a.labelsModal(c.Key("labels"))
	a.notebookModal(c.Key("edit-notebook"))
	a.confirmDeleteNote(c.Key("delete-note"))
	a.confirmReloadNote(c.Key("reload-note"))
	ui.AlertDialog(c.Key("shortcuts"), &a.helpOpen, "Keyboard shortcuts",
		"Cmd/Ctrl+N  New note\nCmd/Ctrl+F  Find notes\nCmd/Ctrl+S  Save note\nCmd/Ctrl+,  Settings", "Done")
}

func (a *app) notebookPane(c *ui.Context, width float32) {
	ui.Column(c).Width(width).Shrink(0).MinHeight(0).Padding(12).Gap(8).Children(func() {
		ui.Text(c, "Notebooks").FontSize(16).Bold()
		ui.Scroll(c.Key("notebook-list")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				a.notebookButton(c.Key("all"), "", "All notes", 0)
				children := make(map[string][]notebook)
				for _, item := range a.notebooks {
					children[item.parent.String] = append(children[item.parent.String], item)
				}
				var draw func(string, int)
				draw = func(parent string, depth int) {
					for _, item := range children[parent] {
						label := item.name
						if item.icon.Valid && item.icon.String != "" && !strings.HasPrefix(item.icon.String, "lucide:") {
							label = item.icon.String + " " + label
						}
						a.notebookButton(c.Key(item.id), item.id, label, depth)
						draw(item.id, depth+1)
					}
				}
				draw("", 0)
			})
		})
		ui.Button(c.Key("add-notebook"), "New notebook").OnClick(func() {
			a.notebookEdit = notebookDraft{parent: a.activeNotebook}
			a.notebookOpen = true
		})
		if a.activeNotebook != "" {
			ui.Button(c.Key("edit-notebook"), "Edit notebook").OnClick(a.openNotebook)
		}
		ui.Button(c.Key("labels"), "Tags and statuses").OnClick(func() { a.labelsOpen = true })
		ui.Button(c.Key("open-settings"), "Settings").OnClick(a.openSettings)
		a.updateControls(c.Key("updates"))
		if a.settings.Sync.Enabled {
			ui.Button(c.Key("sync"), "Sync now").Disabled(a.syncing).OnClick(a.startSync)
			if a.syncStatus != "" {
				ui.Text(c.Key("sync-status"), a.syncStatus).FontSize(12).MaxLines(4)
			}
		}
	})
}

func (a *app) notebookButton(c *ui.Context, id, label string, depth int) {
	button := ui.Button(c, label)
	if id == a.activeNotebook {
		button.Background(c.Theme().Accent.Alpha(0.18))
	}
	button.MarginLeft(float32(min(depth, 6)) * 10).OnClick(func() {
		a.activeNotebook = id
		a.reloadNotes()
	})
}

func (a *app) noteListPane(c *ui.Context, width float32) {
	ui.Column(c).Width(width).Shrink(0).MinHeight(0).Padding(12).Gap(8).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "Notes").FontSize(16).Bold().Grow(1)
			ui.Button(c.Key("add-note"), "New note").OnClick(a.addNote)
		})
		search := ui.TextInput(c.Key("search"), &a.search).Label("Search notes").Placeholder("Search notes").OnChange(a.reloadNotes)
		if a.focusSearch {
			search.Focus()
			a.focusSearch = false
		}
		ui.Button(c.Key("filter"), "Filters").OnClick(func() { a.filtersOpen = true })
		ui.Scroll(c.Key("note-list")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				for _, item := range a.notes {
					card := ui.ButtonBase(c.Key(item.id)).Radius(6).Padding(7, 9).OnClick(func() {
						a.selectNote(item.id)
					})
					if item.id == a.openNote.id {
						card.Background(c.Theme().Accent.Alpha(0.18))
					}
					card.Children(func() {
						ui.Column(c).MinWidth(0).AlignItems(ui.Start).Gap(2).Children(func() {
							title := item.title
							if strings.TrimSpace(title) == "" {
								title = "Untitled"
							}
							if item.pinned {
								title = "📌 " + title
							}
							ui.Text(c, title).Bold().MaxLines(1)
							if item.snippet != "" {
								ui.Text(c, strings.Join(strings.Fields(item.snippet), " ")).FontSize(12).MaxLines(2)
							}
						})
					})
				}
			})
		})
	})
}

func (a *app) addNote() {
	if !a.leaveNote() {
		return
	}
	notebookID := a.activeNotebook
	if notebookID == "" {
		notebookID = a.openNote.notebook
	}
	if notebookID == "" && len(a.notebooks) > 0 {
		notebookID = a.notebooks[0].id
	}
	if notebookID == "" {
		a.notebookEdit = notebookDraft{}
		a.notebookOpen = true
		return
	}
	id, err := a.store.createNote(notebookID)
	a.viewError = err
	if err == nil {
		a.search, a.filter = "", noteFilter{}
		a.reloadNotes()
		a.selectNote(id)
	}
}

func (a *app) editPane(c *ui.Context, width float32) {
	ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Children(func() {
		for _, err := range []error{a.viewError, a.saveError} {
			if err != nil {
				ui.Text(c, err.Error()).Padding(8)
			}
		}
		if errors.Is(a.saveError, errNoteConflict) {
			services := c.Services()
			ui.Row(c.Key("save-conflict")).Gap(8).Padding(8).Children(func() {
				ui.Button(c.Key("copy-draft"), "Copy draft").OnClick(func() {
					services.WriteClipboard(a.title + "\n\n" + editor.ExportMarkdownWithLineEnding(a.editor.Committed(), a.lineEnding))
				})
				ui.Button(c.Key("reload"), "Reload note").OnClick(func() { a.reloadNoteOpen = true })
			})
		}
		if a.editor == nil {
			ui.Column(c).Fill().Center().Children(func() {
				ui.Text(c, "Select or create a note")
			})
			return
		}
		key := c.Key(a.openNote.id)
		ui.Row(key.Key("titlebar")).AlignItems(ui.Center).Padding(8, 16).Gap(8).Children(func() {
			ui.TextInput(key.Key("title"), &a.title).Grow(1).MinWidth(0).Label("Note title").Placeholder("Title")
			ui.Button(key.Key("save"), "Save").OnClick(func() {
				a.save()
			})
			ui.Button(key.Key("details"), "Details").OnClick(a.openDetails)
			ui.Button(key.Key("delete"), "Delete").OnClick(func() { a.deleteNoteOpen = true })
		})
		editor.View(key.Key("body"), a.editor, editor.Options{
			Width: width, Theme: c.Theme(), FontFamily: a.settings.Markdown.FontFamily,
			FontSize:   min(max(a.settings.Markdown.FontSize, 12), 32),
			NoAutoPair: !a.settings.AutoCloseBrackets,
			LoadImage:  a.image,
			PasteImage: a.pasteImage,
			Attach:     a.attachImages,
			DropFiles:  a.importImagesAt,
		}).Grow(1).MinHeight(0)
	})
}

func (a *app) confirmReloadNote(c *ui.Context) {
	if ui.AlertDialogWith(c, &a.reloadNoteOpen, "Reload saved note?", "The editor will discard the unsaved draft.",
		ui.AlertButton{Label: "Cancel"}, ui.AlertButton{Label: "Discard draft", Destructive: true}) != 1 {
		return
	}
	id := a.openNote.id
	a.editor, a.openNote, a.saveError = nil, note{}, nil
	a.selectNote(id)
	a.reload()
}
