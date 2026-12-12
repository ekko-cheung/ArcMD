package essays

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) configureTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.settings.CloseAction != "minimize" {
		return
	}
	show := a.showWindow
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID: "essays", Icon: trayIcon, ToolTip: "Essays",
		Menu: mygo.NewMenu([]*mygo.MenuItem{
			{Label: "Open Essays", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
			{Label: "Quit Essays", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
		}),
	})
	if err != nil {
		a.viewError = err
		return
	}
	a.tray = tray
	tray.OnClick(a.afterChange(show))
}

func (a *app) openSettings() {
	a.settingsDraft = a.settings
	a.settingsError = nil
	a.settingsSyncTest = ""
	a.fontSizeDraft = float64(a.settings.Markdown.FontSize)
	a.syncMinutesDraft = float64(a.settings.Sync.IntervalMinutes)
	a.imageFields = make(map[string]*string)
	for provider, fields := range imageOptionKeys {
		for _, field := range fields {
			value := a.settings.ImageStorage.Options[provider][field.key]
			a.imageFields[provider+":"+field.key] = &value
		}
	}
	a.settingsOpen.Set(true)
}

func (a *app) settingsModal(c *ui.Context) {
	ui.Dialog(a.settingsOpen, func(_ ui.Element) {
		draft := &a.settingsDraft
		theme := ui.Untrack(c.Theme)
		ui.Column().Style(style.Width(535)).Style(style.Padding(20)).Style(style.Gap(12)).Children(func() {
			ui.Text("Settings").Style(style.FontSize(19), style.FontWeight(style.Bold))
			height := c.Size().Peek().Height
			ui.ScrollView().Style(style.MaxHeight(max(180, height-200))).Children(func() {
				ui.Column().Style(style.Gap(12)).Style(style.PaddingRight(8)).Children(func() {
					ui.Column().Style(style.Gap(8)).Children(func() {
						ui.Text("Appearance").Style(style.FontWeight(600))
						ui.Row().Style(style.Gap(4)).Children(func() {
							for _, mode := range []struct{ title, key string }{{"System", "system"}, {"Light", "light"}, {"Dark", "dark"}} {
								button := ui.Button(mode.title).Style(style.Height(30)).Style(style.BorderWidth(1), style.BorderColor(theme.Border))
								if draft.Appearance == mode.key {
									button.Style(style.Background(theme.SurfacePressed))
								}
								button.OnClick(a.afterChange(func() { draft.Appearance = mode.key }))
							}
						})
					})
					settingsSection(ui.Current(), "Markdown", func() {
						settingsField(ui.Current(), "Font", func() {
							a.textField("pref-markdown-font", &draft.Markdown.FontFamily).Placeholder("Default").Style(style.Grow(1)).Style(style.MinWidth(0))
						})
						settingsField(ui.Current(), "Font size (px)", func() {
							a.numberField("pref-font-size", &a.fontSizeDraft, 12, 32, 1).Style(style.Width(96))
						})
					})
					settingsSection(ui.Current(), "General", func() {
						a.checkboxField("pref-auto-close-brackets", &draft.AutoCloseBrackets, "Complete brackets and code fences")
						closeToTray := draft.CloseAction == "minimize"
						a.checkboxField("pref-close-to-tray", &closeToTray, "Keep running in the tray when the window closes").OnChange(a.afterChange(func() {
							draft.CloseAction = "quit"
							closeToTray = a.uiBindings.boolean["pref-close-to-tray"].Peek()
							if closeToTray {
								draft.CloseAction = "minimize"
							}
						}))
					})
					settingsSection(ui.Current(), "Image storage", func() {
						settingsField(ui.Current(), "Provider", func() {
							a.selectField("pref-image-provider", &draft.ImageStorage.Provider, []string{"local", "r2", "oss"})
						})
						for _, field := range imageOptionKeys[draft.ImageStorage.Provider] {
							key := draft.ImageStorage.Provider + ":" + field.key
							settingsField(ui.Current(), field.label, func() {
								input := a.textField("pref-image-option:"+key, a.imageFields[key])
								if field.key == "secretAccessKey" {
									input.Password(true)
								}
								input.Style(style.Grow(1), style.MinWidth(0))
							})
						}
					})
					settingsSection(ui.Current(), "Cloudflare D1 sync", func() {
						a.checkboxField("pref-sync-enabled", &draft.Sync.Enabled, "Enable sync")
						settingsField(ui.Current(), "Account ID", func() {
							a.textField("pref-sync-account", &draft.Sync.AccountID).Style(style.Grow(1)).Style(style.MinWidth(0))
						})
						settingsField(ui.Current(), "Database ID", func() {
							a.textField("pref-sync-database", &draft.Sync.DatabaseID).Style(style.Grow(1)).Style(style.MinWidth(0))
						})
						settingsField(ui.Current(), "API token", func() {
							a.textField("pref-sync-token", &draft.Sync.APIToken).Password(true).Style(style.Grow(1)).Style(style.MinWidth(0))
						})
						settingsField(ui.Current(), "Interval in minutes", func() {
							a.numberField("pref-sync-interval", &a.syncMinutesDraft, 1, 1440, 1).Style(style.Width(96))
						})
						a.checkboxField("pref-sync-auto", &draft.Sync.AutoSync, "Sync automatically")
						status := a.syncStatus
						if status == "" {
							status = "Never synced"
						}
						ui.Text(status).Style(style.FontSize(12)).Style(style.TextColor(theme.TextMuted))
						ui.Row().Style(style.Gap(8)).Children(func() {
							ui.Button("Test connection").Disabled(a.testingSync).OnClick(a.afterChange(a.testSettingsSync))
							ui.Button("Save and sync").Disabled(!draft.Sync.Enabled || a.syncing).OnClick(a.afterChange(func() {
								a.applySettings()
								if !a.settingsOpen.Peek() {
									a.startSync()
								}
							}))
						})
						if a.settingsSyncTest != "" {
							ui.Text(a.settingsSyncTest).Style(style.FontSize(12)).Style(style.TextColor(theme.TextMuted))
						}
					})
					settingsSection(ui.Current(), "Updates", func() {
						ui.Text("Essays " + version).Style(style.FontSize(12)).Style(style.TextColor(theme.TextMuted))
						a.checkboxField("pref-auto-updates", &draft.AutoCheckUpdates, "Check for updates at startup")
						ui.Button("Check for updates").Disabled(a.checkingUpdate).OnClick(a.afterChange(func() {
							a.startUpdateCheck(true)
						}))
						if a.updateStatus != "" {
							a.updateControls(ui.Current())
						}
					})
				})
			})
			if a.settingsError != nil {
				ui.Text(a.settingsError.Error()).Style(style.TextColor(theme.Danger)).Style(style.MaxLines(2))
			}
			ui.Row().Style(style.Gap(8)).Style(style.Justify(style.End)).Style(style.PaddingTop(12)).Style(style.BorderColor(theme.Border)).Style(style.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Button("Cancel").OnClick(a.afterChange(func() { a.settingsOpen.Set(false) }))
				ui.PrimaryButton("Save").OnClick(a.afterChange(a.applySettings))
			})
		})
	})
}

func settingsSection(c *ui.Context, title string, body func()) {
	ui.Column().Style(style.Gap(8)).Style(style.PaddingTop(12)).Style(style.BorderColor(ui.Untrack(c.Theme).Border)).Style(style.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Text(title).Style(style.FontWeight(600))
		body()
	})
}

func settingsField(c *ui.Context, title string, field func()) {
	ui.Row().Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
		ui.Text(title).Style(style.Width(145)).Style(style.Shrink(0)).Style(style.MaxLines(2))
		field()
	})
}

func (a *app) testSettingsSync() {
	if a.testingSync || a.window == nil {
		return
	}
	cfg := a.settingsDraft.Sync
	cfg.AccountID = strings.TrimSpace(cfg.AccountID)
	cfg.DatabaseID = strings.TrimSpace(cfg.DatabaseID)
	cfg.APIToken = strings.TrimSpace(cfg.APIToken)
	client, err := newD1Client(cfg)
	if err != nil {
		a.settingsSyncTest = err.Error()
		return
	}
	a.testingSync = true
	a.settingsSyncTest = "Testing connection…"
	window := a.window
	go func() {
		err := client.ensureSchema(a.ctx)
		window.Update(a.afterChange(func() {
			a.testingSync = false
			a.settingsSyncTest = "Connected to Cloudflare D1."
			if err != nil {
				a.settingsSyncTest = err.Error()
			}
		}))
	}()
}

var imageOptionKeys = map[string][]struct{ key, label string }{
	"local": {{"folder", "Local image folder (optional)"}},
	"r2": {{"accountId", "Account ID"}, {"bucket", "Bucket"}, {"accessKeyId", "Access Key ID"},
		{"secretAccessKey", "Secret Access Key"}, {"publicUrl", "Public image base URL"}},
	"oss": {{"region", "OSS region"}, {"bucket", "Bucket"}, {"accessKeyId", "Access Key ID"},
		{"secretAccessKey", "Secret Access Key"}, {"publicUrl", "Public image base URL"}},
}

func (a *app) applySettings() {
	cfg := a.settingsDraft
	cfg.SidebarWidth, cfg.ListWidth = a.settings.SidebarWidth, a.settings.ListWidth
	cfg.CompactNotes, cfg.NoteSort = a.settings.CompactNotes, a.settings.NoteSort
	cfg.Sync.AccountID = strings.TrimSpace(cfg.Sync.AccountID)
	cfg.Sync.DatabaseID = strings.TrimSpace(cfg.Sync.DatabaseID)
	cfg.Sync.APIToken = strings.TrimSpace(cfg.Sync.APIToken)
	cfg.Sync.IntervalMinutes = int(a.syncMinutesDraft)
	cfg.Markdown.FontSize = float32(a.fontSizeDraft)
	cfg.ImageStorage.Options = maps.Clone(cfg.ImageStorage.Options)
	if cfg.ImageStorage.Options == nil {
		cfg.ImageStorage.Options = make(map[string]map[string]string)
	}
	provider := cfg.ImageStorage.Provider
	options := make(map[string]string)
	for _, field := range imageOptionKeys[provider] {
		options[field.key] = strings.TrimSpace(*a.imageFields[provider+":"+field.key])
	}
	if provider != "local" {
		if _, err := configuredBucket(provider, options); err != nil {
			a.settingsError = err
			return
		}
	} else if folder := options["folder"]; folder != "" {
		if !filepath.IsAbs(folder) {
			a.settingsError = errors.New("enter an absolute image folder")
			return
		}
		options["folder"] = filepath.Clean(folder)
	}
	previousFolder := cfg.ImageStorage.Options["local"]["folder"]
	cfg.ImageStorage.Options[provider] = options
	cfg.ImageStorage.LocalFolders = slices.Clone(cfg.ImageStorage.LocalFolders)
	if previousFolder != "" && !slices.Contains(cfg.ImageStorage.LocalFolders, previousFolder) {
		cfg.ImageStorage.LocalFolders = append(cfg.ImageStorage.LocalFolders, previousFolder)
	}
	if err := writeSettings(a.profile, cfg); err != nil {
		a.settingsError = err
		return
	}
	a.settingsOpen.Set(false)
	a.settings = cfg
	a.nextSync = time.Now().Add(a.syncInterval())
	a.configureTray()
	a.reloadNotes()
}

func writeSettings(dir string, cfg settings) error {
	path := filepath.Join(dir, "settings.json")
	object := make(map[string]json.RawMessage)
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &object); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if object == nil {
		object = make(map[string]json.RawMessage)
	}
	var fontFamily any
	if cfg.Markdown.FontFamily != "" {
		fontFamily = cfg.Markdown.FontFamily
	}
	localFolders := cfg.ImageStorage.LocalFolders
	if localFolders == nil {
		localFolders = []string{}
	}
	imageOptions := cfg.ImageStorage.Options
	if imageOptions == nil {
		imageOptions = map[string]map[string]string{}
	}
	updated := map[string]any{
		"autoCloseBrackets": cfg.AutoCloseBrackets, "includeDescendants": cfg.IncludeDescendants,
		"appearance": cfg.Appearance, "closeAction": cfg.CloseAction,
		"sidebarWidth": cfg.SidebarWidth, "listWidth": cfg.ListWidth,
		"compactNotes": cfg.CompactNotes, "noteSort": cfg.NoteSort,
		"autoCheckUpdates": cfg.AutoCheckUpdates, "dismissedVersion": cfg.DismissedVersion,
		"markdown": map[string]any{"fontFamily": fontFamily, "fontSize": cfg.Markdown.FontSize},
		"imageStorage": map[string]any{"provider": cfg.ImageStorage.Provider, "options": imageOptions,
			"localFolders": localFolders},
	}
	var previousSync map[string]json.RawMessage
	if raw := object["sync"]; raw != nil {
		if err := json.Unmarshal(raw, &previousSync); err != nil {
			return err
		}
	}
	if previousSync == nil {
		previousSync = make(map[string]json.RawMessage)
	}
	for key, value := range map[string]any{
		"enabled": cfg.Sync.Enabled, "accountId": cfg.Sync.AccountID, "databaseId": cfg.Sync.DatabaseID,
		"apiToken": cfg.Sync.APIToken, "autoSync": cfg.Sync.AutoSync, "intervalMinutes": cfg.Sync.IntervalMinutes,
	} {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		previousSync[key] = raw
	}
	updated["sync"] = previousSync
	for key, value := range updated {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		object[key] = raw
	}
	data, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func (a *app) syncInterval() time.Duration {
	return time.Duration(min(24*60, max(1, a.settings.Sync.IntervalMinutes))) * time.Minute
}

func (a *app) syncClock() {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-ticker.C:
			mygo.RunOnMain(func() {
				if a.settings.Sync.Enabled && a.settings.Sync.AutoSync && !now.Before(a.nextSync) {
					a.afterChange(a.startSync)()
				}
			})
		}
	}
}

func (a *app) startSync() {
	if a.syncing || !a.settings.Sync.Enabled || !a.save() {
		return
	}
	a.syncing = true
	a.syncStatus = "Syncing…"
	a.nextSync = time.Now().Add(a.syncInterval())
	settings, window := a.settings.Sync, a.window
	go func() {
		err := a.store.sync(a.ctx, settings)
		window.Update(a.afterChange(func() {
			a.syncing = false
			if err != nil {
				a.syncStatus = err.Error()
				return
			}
			a.syncStatus = "Synced at " + time.Now().Format(time.Kitchen)
			a.reload()
			if a.editor != nil && a.editor.Version() == a.savedVersion &&
				!a.editor.Composing() && a.openNote.title == a.title {
				id := a.openNote.id
				note, err := a.store.note(id)
				switch {
				case errors.Is(err, sql.ErrNoRows):
					a.reopenAfterDeletion()
				case err == nil && (note.body != a.openNote.body || note.title != a.openNote.title):
					a.openNote.id = ""
					a.selectNote(id)
				case err == nil:
					a.openNote = note
				}
			}
		}))
	}()
}

func (a *app) loadSyncStatus() {
	value, err := syncState(a.ctx, a.store.db, "last_sync_at")
	if err != nil {
		return
	}
	if at, err := strconv.ParseInt(value, 10, 64); err == nil {
		a.syncStatus = "Last synced " + time.UnixMilli(at).Format(time.DateTime)
	}
}
