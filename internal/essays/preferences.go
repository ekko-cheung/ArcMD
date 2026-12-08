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
	show := func() {
		a.window.Show()
		a.window.Focus()
	}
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
	tray.OnClick(show)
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
	a.settingsOpen = true
}

func (a *app) settingsModal(c *ui.Context) {
	ui.Modal(c, &a.settingsOpen, func() {
		draft := &a.settingsDraft
		ui.Column(c).Width(535).Padding(20).Gap(12).Children(func() {
			ui.Text(c, "Settings").FontSize(19).Bold()
			_, height := c.Size()
			ui.Scroll(c.Key("fields")).MaxHeight(max(180, height-200)).Children(func() {
				ui.Column(c).Gap(12).PaddingRight(8).Children(func() {
					ui.Column(c.Key("appearance")).Gap(8).Children(func() {
						ui.Text(c, "Appearance").FontWeight(600)
						ui.Row(c).Gap(4).Children(func() {
							for _, mode := range []struct{ title, key string }{{"System", "system"}, {"Light", "light"}, {"Dark", "dark"}} {
								button := ui.Button(c.Key(mode.key), mode.title).Height(30).Border(1, c.Theme().Border)
								if draft.Appearance == mode.key {
									button.Background(c.Theme().SurfacePressed)
								}
								button.OnClick(func() { draft.Appearance = mode.key })
							}
						})
					})
					settingsSection(c.Key("markdown"), "Markdown", func() {
						settingsField(c.Key("font"), "Font", func() {
							ui.TextInput(c.Key("font-input"), &draft.Markdown.FontFamily).Grow(1).MinWidth(0).Placeholder("Default")
						})
						settingsField(c.Key("size"), "Font size (px)", func() {
							ui.NumberInput(c.Key("size-input"), &a.fontSizeDraft, 12, 32, 1).Width(96)
						})
					})
					settingsSection(c.Key("general"), "General", func() {
						ui.Checkbox(c.Key("pair"), &draft.AutoCloseBrackets, "Complete brackets and code fences")
						closeToTray := draft.CloseAction == "minimize"
						ui.Checkbox(c.Key("close"), &closeToTray, "Keep running in the tray when the window closes").OnChange(func() {
							draft.CloseAction = "quit"
							if closeToTray {
								draft.CloseAction = "minimize"
							}
						})
					})
					settingsSection(c.Key("storage"), "Image storage", func() {
						settingsField(c.Key("provider"), "Provider", func() {
							ui.Select(c.Key("provider-input"), &draft.ImageStorage.Provider, []string{"local", "r2", "oss"})
						})
						for _, field := range imageOptionKeys[draft.ImageStorage.Provider] {
							key := draft.ImageStorage.Provider + ":" + field.key
							settingsField(c.Key(key), field.label, func() {
								input := ui.TextInput(c.Key(key+"-input"), a.imageFields[key]).Grow(1).MinWidth(0)
								if field.key == "secretAccessKey" {
									input.Password()
								}
							})
						}
					})
					settingsSection(c.Key("d1"), "Cloudflare D1 sync", func() {
						ui.Checkbox(c.Key("enabled"), &draft.Sync.Enabled, "Enable sync")
						settingsField(c.Key("account"), "Account ID", func() {
							ui.TextInput(c.Key("account-input"), &draft.Sync.AccountID).Grow(1).MinWidth(0)
						})
						settingsField(c.Key("database"), "Database ID", func() {
							ui.TextInput(c.Key("database-input"), &draft.Sync.DatabaseID).Grow(1).MinWidth(0)
						})
						settingsField(c.Key("token"), "API token", func() {
							ui.TextInput(c.Key("token-input"), &draft.Sync.APIToken).Grow(1).MinWidth(0).Password()
						})
						settingsField(c.Key("interval"), "Interval in minutes", func() {
							ui.NumberInput(c.Key("interval-input"), &a.syncMinutesDraft, 1, 1440, 1).Width(96)
						})
						ui.Checkbox(c.Key("auto"), &draft.Sync.AutoSync, "Sync automatically")
						status := a.syncStatus
						if status == "" {
							status = "Never synced"
						}
						ui.Text(c, status).FontSize(12).TextColor(c.Theme().TextMuted)
						ui.Row(c.Key("sync-actions")).Gap(8).Children(func() {
							ui.Button(c.Key("test"), "Test connection").Disabled(a.testingSync).OnClick(a.testSettingsSync)
							ui.Button(c.Key("save-and-sync"), "Save and sync").Disabled(!draft.Sync.Enabled || a.syncing).OnClick(func() {
								a.applySettings()
								if !a.settingsOpen {
									a.startSync()
								}
							})
						})
						if a.settingsSyncTest != "" {
							ui.Text(c, a.settingsSyncTest).FontSize(12).TextColor(c.Theme().TextMuted)
						}
					})
					settingsSection(c.Key("update"), "Updates", func() {
						ui.Text(c, "Essays "+version).FontSize(12).TextColor(c.Theme().TextMuted)
						ui.Checkbox(c.Key("auto-updates"), &draft.AutoCheckUpdates, "Check for updates at startup")
						ui.Button(c.Key("check-updates"), "Check for updates").Disabled(a.checkingUpdate).OnClick(func() {
							a.startUpdateCheck(true)
						})
						if a.updateStatus != "" {
							a.updateControls(c.Key("update-result"))
						}
					})
				})
			})
			if a.settingsError != nil {
				ui.Text(c, a.settingsError.Error()).TextColor(c.Theme().Danger).MaxLines(2)
			}
			ui.Row(c.Key("actions")).Gap(8).Justify(ui.End).PaddingTop(12).
				BorderColor(c.Theme().Border).BorderWidth(1, 0, 0, 0).Children(func() {
				ui.Button(c.Key("cancel"), "Cancel").OnClick(func() { a.settingsOpen = false })
				ui.PrimaryButton(c.Key("save"), "Save").OnClick(a.applySettings)
			})
		})
	})
}

func settingsSection(c *ui.Context, title string, body func()) {
	ui.Column(c).Gap(8).PaddingTop(12).BorderColor(c.Theme().Border).BorderWidth(1, 0, 0, 0).Children(func() {
		ui.Text(c, title).FontWeight(600)
		body()
	})
}

func settingsField(c *ui.Context, title string, field func()) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Width(145).Shrink(0).MaxLines(2)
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
		window.Update(func() {
			a.testingSync = false
			a.settingsSyncTest = "Connected to Cloudflare D1."
			if err != nil {
				a.settingsSyncTest = err.Error()
			}
		})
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
	a.settingsOpen = false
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
					a.startSync()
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
		window.Update(func() {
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
		})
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
