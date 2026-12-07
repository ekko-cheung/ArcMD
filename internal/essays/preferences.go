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

func (a *app) applyTheme(c *ui.Context) {
	appearance := a.settings.Appearance
	if appearance == "system" || appearance == "" {
		return
	}
	if appearance == "dark" {
		c.SetTheme(ui.DarkTheme())
	} else {
		c.SetTheme(ui.LightTheme())
	}
}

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
		ui.Column(c).Width(430).Padding(20).Gap(10).Children(func() {
			ui.Text(c, "Settings").FontSize(19).Bold()
			_, height := c.Size()
			ui.Scroll(c.Key("fields")).MaxHeight(max(160, height-170)).Children(func() {
				ui.Column(c).Gap(10).PaddingRight(8).Children(func() {
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Appearance").Grow(1)
						ui.Select(c.Key("appearance"), &draft.Appearance, []string{"system", "light", "dark"})
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "On window close").Grow(1)
						ui.Select(c.Key("close"), &draft.CloseAction, []string{"quit", "minimize"})
					})
					ui.Checkbox(c.Key("pair"), &draft.AutoCloseBrackets, "Auto-close brackets")
					ui.Checkbox(c.Key("descendants"), &draft.IncludeDescendants, "Include nested notebooks")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Markdown font size").Grow(1)
						ui.NumberInput(c.Key("size"), &a.fontSizeDraft, 12, 32, 1)
					})
					ui.TextInput(c.Key("font"), &draft.Markdown.FontFamily).Placeholder("System font or font family")
					ui.Text(c, "Cloudflare D1").Bold()
					ui.Checkbox(c.Key("enabled"), &draft.Sync.Enabled, "Enable sync")
					ui.TextInput(c.Key("account"), &draft.Sync.AccountID).Placeholder("Account ID")
					ui.TextInput(c.Key("database"), &draft.Sync.DatabaseID).Placeholder("Database ID")
					ui.TextInput(c.Key("token"), &draft.Sync.APIToken).Placeholder("API token").Password()
					ui.Checkbox(c.Key("auto"), &draft.Sync.AutoSync, "Sync automatically")
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Sync interval in minutes").Grow(1)
						ui.NumberInput(c.Key("interval"), &a.syncMinutesDraft, 1, 1440, 1)
					})
					ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Image storage").Grow(1).Bold()
						ui.Select(c.Key("storage"), &draft.ImageStorage.Provider, []string{"local", "r2", "oss"})
					})
					for _, field := range imageOptionKeys[draft.ImageStorage.Provider] {
						key := draft.ImageStorage.Provider + ":" + field.key
						input := ui.TextInput(c.Key(key), a.imageFields[key]).Placeholder(field.label)
						if field.key == "secretAccessKey" {
							input.Password()
						}
					}
					ui.Checkbox(c.Key("auto-updates"), &draft.AutoCheckUpdates, "Check for updates at startup")
					ui.Button(c.Key("check-updates"), "Check for updates").Disabled(a.checkingUpdate).OnClick(func() {
						a.settingsOpen = false
						a.startUpdateCheck(true)
					})
				})
			})
			if a.settingsError != nil {
				ui.Text(c, a.settingsError.Error()).MaxLines(2)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Button(c.Key("cancel"), "Cancel").OnClick(func() { a.settingsOpen = false })
				ui.PrimaryButton(c.Key("save"), "Save settings").OnClick(a.applySettings)
			})
		})
	})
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
