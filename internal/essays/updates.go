package essays

import (
	"context"
	"crypto/sha256"

	"github.com/egoist/mygo/style"

	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const releasesURL = "https://github.com/ekko-cheung/essays/releases"

var version = "0.5.11"
var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var windowsUninstaller = regexp.MustCompile(`^unins[0-9]{3}\.exe$`)

//go:embed installers/install-macos.sh
var macInstallScript string

//go:embed installers/install-windows.ps1
var windowsInstallScript string

type releaseAsset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Size   int64
	Digest string
}

type availableUpdate struct {
	tag, destination string
	asset            *releaseAsset
}

func httpsClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 10 {
			return errors.New("unexpected download redirect")
		}
		return nil
	}}
}

func isNewerTag(tag string) bool {
	candidate, installed := stableTag.FindStringSubmatch(tag), stableTag.FindStringSubmatch("v"+version)
	if len(candidate) == 0 || len(installed) == 0 {
		return false
	}
	for i := 1; i <= 3; i++ {
		if len(candidate[i]) != len(installed[i]) {
			return len(candidate[i]) > len(installed[i])
		}
		if candidate[i] != installed[i] {
			return candidate[i] > installed[i]
		}
	}
	return false
}

func checkForUpdate(ctx context.Context) (*availableUpdate, error) {
	const api = "https://api.github.com/repos/ekko-cheung/essays/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Essays/"+version)
	res, err := httpsClient(15 * time.Second).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub release check failed (HTTP %d)", res.StatusCode)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
		Assets     []releaseAsset
	}
	if err := json.NewDecoder(res.Body).Decode(&release); err != nil {
		return nil, err
	}
	if release.Draft || release.Prerelease || !isNewerTag(release.Tag) {
		return nil, nil
	}
	update := &availableUpdate{tag: release.Tag}
	suffix, destination := installedApp()
	if destination != "" {
		name := "Essays-" + strings.TrimPrefix(release.Tag, "v") + "-" + suffix
		for _, asset := range release.Assets {
			digest, ok := strings.CutPrefix(asset.Digest, "sha256:")
			decoded, err := hex.DecodeString(digest)
			if asset.Name == name && asset.URL == releasesURL+"/download/"+release.Tag+"/"+name &&
				asset.Size > 0 && ok && err == nil && len(decoded) == sha256.Size {
				update.asset = &asset
				update.destination = destination
				break
			}
		}
	}
	return update, nil
}

func installedApp() (suffix, destination string) {
	binary, err := os.Executable()
	if err != nil {
		return "", ""
	}
	binary, err = filepath.EvalSymlinks(binary)
	if err != nil {
		return "", ""
	}
	switch {
	case runtime.GOOS == "darwin":
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(binary)))
		if strings.EqualFold(filepath.Ext(bundle), ".app") && binary == filepath.Join(bundle, "Contents", "MacOS", "essays") {
			suffix = "macos-arm64.dmg"
			if runtime.GOARCH == "amd64" {
				suffix = "macos-x64.dmg"
			}
			return suffix, bundle
		}
	case runtime.GOOS == "windows" && runtime.GOARCH == "amd64":
		if !strings.EqualFold(filepath.Base(binary), "essays.exe") {
			return "", ""
		}
		dir := filepath.Dir(binary)
		files, err := os.ReadDir(dir)
		if err != nil {
			return "", ""
		}
		for _, file := range files {
			if windowsUninstaller.MatchString(file.Name()) {
				data := strings.TrimSuffix(file.Name(), ".exe") + ".dat"
				if info, err := os.Stat(filepath.Join(dir, data)); err == nil && info.Mode().IsRegular() {
					return "windows-x64-setup.exe", dir
				}
			}
		}
	}
	return "", ""
}

func (u availableUpdate) stage(ctx context.Context) (*exec.Cmd, string, error) {
	if u.asset == nil {
		return nil, "", errors.New("no compatible installer")
	}
	dir, err := os.MkdirTemp("", "essays-update-")
	if err != nil {
		return nil, "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(dir)
		}
	}()
	installer := filepath.Join(dir, u.asset.Name)
	if err := u.asset.download(ctx, installer); err != nil {
		return nil, "", err
	}
	parent := strconv.Itoa(os.Getpid())
	if runtime.GOOS == "windows" {
		root := os.Getenv("SystemRoot")
		if root == "" {
			return nil, "", errors.New("could not locate Windows PowerShell")
		}
		shell := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-Command", windowsInstallScript)
		cmd.Env = append(os.Environ(), "ESSAYS_UPDATE_PARENT="+parent,
			"ESSAYS_UPDATE_INSTALLER="+installer, "ESSAYS_UPDATE_INSTALLATION="+u.destination)
		keep = true
		return cmd, dir, nil
	}
	if runtime.GOOS != "darwin" {
		return nil, "", errors.New("automatic installation is unavailable")
	}
	staging, err := u.stageMac(ctx, dir, installer)
	if err != nil {
		return nil, "", err
	}
	return exec.Command("/bin/sh", "-c", macInstallScript, "essays-update", parent,
		u.destination, filepath.Join(staging, "Essays.app"), staging), staging, nil
}

func (u availableUpdate) stageMac(ctx context.Context, dir, installer string) (string, error) {
	staging, err := os.MkdirTemp(filepath.Dir(u.destination), ".essays-update-")
	if err != nil {
		return "", err
	}
	success := false
	defer func() {
		if !success {
			_ = os.RemoveAll(staging)
		}
	}()
	mount := filepath.Join(dir, "mount")
	if err := os.Mkdir(mount, 0700); err != nil {
		return "", err
	}
	if err := exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", "-nobrowse", "-readonly", "-mountpoint", mount, installer).Run(); err != nil {
		return "", err
	}
	bundle := filepath.Join(staging, "Essays.app")
	copyErr := exec.CommandContext(ctx, "/usr/bin/ditto", filepath.Join(mount, "Essays.app"), bundle).Run()
	if err := exec.Command("/usr/bin/hdiutil", "detach", mount).Run(); err != nil {
		if err := exec.Command("/usr/bin/hdiutil", "detach", "-force", mount).Run(); err != nil {
			return "", err
		}
	}
	if copyErr != nil {
		return "", copyErr
	}
	if err := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "--deep", "--strict", bundle).Run(); err != nil {
		return "", err
	}
	plist := filepath.Join(bundle, "Contents", "Info.plist")
	for key, want := range map[string]string{"CFBundleIdentifier": "com.essays.app",
		"CFBundleShortVersionString": strings.TrimPrefix(u.tag, "v")} {
		got, err := exec.CommandContext(ctx, "/usr/bin/plutil", "-extract", key, "raw", "-o", "-", plist).Output()
		if err != nil || strings.TrimSpace(string(got)) != want {
			return "", errors.New("the app bundle does not match the update")
		}
	}
	success = true
	return staging, nil
}

func (asset releaseAsset) download(ctx context.Context, destination string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}
	res, err := httpsClient(10 * time.Minute).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed (HTTP %d)", res.StatusCode)
	}
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(res.Body, asset.Size+1))
	if err := errors.Join(copyErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	if size != asset.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), strings.TrimPrefix(asset.Digest, "sha256:")) {
		return errors.New("the installer failed verification")
	}
	return nil
}

func (a *app) startUpdateCheck(manual bool) {
	if a.checkingUpdate {
		return
	}
	a.checkingUpdate = true
	if manual {
		a.updateStatus = "Checking for updates…"
	}
	window := a.window
	go func() {
		update, err := checkForUpdate(a.ctx)
		window.Update(a.afterChange(func() {
			a.checkingUpdate = false
			if err != nil {
				if manual {
					a.updateStatus = err.Error()
				}
				return
			}
			if update != nil && (manual || update.tag != a.settings.DismissedVersion) {
				a.update = update
				a.updateStatus = "Essays " + strings.TrimPrefix(update.tag, "v") + " is available."
			} else if manual {
				a.updateStatus = "Essays is up to date."
			}
		}))
	}()
}

func (a *app) installUpdate() {
	if a.update == nil || a.installingUpdate || !a.save() {
		return
	}
	a.installingUpdate = true
	a.updateStatus = "Preparing update…"
	update, window := *a.update, a.window
	go func() {
		cmd, dir, err := update.stage(a.ctx)
		window.Update(a.afterChange(func() {
			a.installingUpdate = false
			if err != nil {
				a.updateStatus = err.Error()
				return
			}
			if !a.save() {
				_ = os.RemoveAll(dir)
				return
			}
			if err := cmd.Start(); err != nil {
				_ = os.RemoveAll(dir)
				a.updateStatus = err.Error()
				return
			}
			_ = cmd.Process.Release()
			mygo.App.Quit()
		}))
	}()
}

func (a *app) updateControls(c *ui.Context) {
	if a.updateStatus != "" {
		ui.Text(a.updateStatus).Style(style.FontSize(12)).Style(style.MaxLines(4))
	}
	if u := a.update; u != nil {
		if u.asset != nil {
			ui.Button("Install and restart").Disabled(a.installingUpdate).OnClick(a.afterChange(a.installUpdate))
		}
		ui.Button("Open download page").OnClick(a.afterChange(func() {
			mygo.Shell.OpenExternal(releasesURL + "/tag/" + u.tag)
		}))
		ui.Button("Dismiss update").Disabled(a.installingUpdate).OnClick(a.afterChange(func() {
			cfg := a.settings
			cfg.DismissedVersion = u.tag
			if err := writeSettings(a.profile, cfg); err != nil {
				a.updateStatus = err.Error()
				return
			}
			a.settings, a.update, a.updateStatus = cfg, nil, ""
		}))
	}
}
