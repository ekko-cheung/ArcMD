package essays

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

const maxImageBytes = 32 << 20

var imageClient = &http.Client{Timeout: 15 * time.Second}

func isManagedImage(name string) bool {
	id, ext, ok := strings.Cut(name, ".")
	if !ok || len(id) != 36 {
		return false
	}
	if _, err := uuid.Parse(id); err != nil {
		return false
	}
	switch ext {
	case "png", "jpg", "webp", "gif", "svg", "bmp", "tiff", "ico", "pnm":
		return true
	default:
		return false
	}
}

func (a *app) managedImagePath(src string) string {
	if name, ok := strings.CutPrefix(src, "pic/"); ok && isManagedImage(name) {
		return filepath.Join(a.profile, "pic", name)
	}
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "file" || u.Host != "" {
		return ""
	}
	path := u.Path
	if runtime.GOOS == "windows" && len(path) > 2 && path[0] == '/' && path[2] == ':' {
		path = path[1:]
	}
	path = filepath.FromSlash(path)
	dir, name := filepath.Split(path)
	if !isManagedImage(name) {
		return ""
	}
	folders := append([]string{a.settings.ImageStorage.Options["local"]["folder"]}, a.settings.ImageStorage.LocalFolders...)
	for _, folder := range folders {
		if filepath.IsAbs(folder) && filepath.Clean(folder) == filepath.Clean(dir) {
			return path
		}
	}
	return ""
}

func (a *app) image(src string) editor.ImageResource {
	if cached, ok := a.images[src]; ok {
		return cached
	}
	path := a.managedImagePath(src)
	if a.window == nil {
		return readImage(src, path)
	}
	loading := editor.ImageResource{Loading: true, Local: path != ""}
	a.images[src] = loading
	window := a.window
	go func() {
		resource := readImage(src, path)
		window.Update(func() {
			a.images[src] = resource
			if a.editor != nil {
				a.editor.InvalidateImage(src)
			}
		})
	}()
	return loading
}

func readImage(src, localPath string) editor.ImageResource {
	local := localPath != ""
	var data []byte
	var err error
	switch {
	case local:
		info, statErr := os.Lstat(localPath)
		if errors.Is(statErr, os.ErrNotExist) {
			return editor.ImageResource{Problem: editor.ImageMissing, Local: true}
		}
		if statErr != nil || !info.Mode().IsRegular() || info.Size() > maxImageBytes {
			return editor.ImageResource{Problem: editor.ImageUnreadable, Local: true}
		}
		data, err = os.ReadFile(localPath)
	case strings.HasPrefix(src, "data:image/"):
		header, payload, ok := strings.Cut(src, ",")
		if !ok || len(payload) > 2*maxImageBytes {
			return editor.ImageResource{Problem: editor.ImageUnsupported}
		}
		if strings.HasSuffix(header, ";base64") {
			data, err = base64.StdEncoding.DecodeString(payload)
		} else {
			var decoded string
			decoded, err = url.PathUnescape(payload)
			data = []byte(decoded)
		}
	case strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "http://"):
		resp, getErr := imageClient.Get(src)
		if getErr != nil {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return editor.ImageResource{Problem: editor.ImageRemote}
		}
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	default:
		return editor.ImageResource{Problem: editor.ImageUnsupported}
	}
	if err != nil || len(data) > maxImageBytes {
		return editor.ImageResource{Problem: editor.ImageUnreadable, Local: local}
	}
	if bitmap, err := ui.DecodeBitmap(data); err == nil {
		width, height := bitmap.Size()
		return editor.ImageResource{Bitmap: bitmap, Width: width, Height: height, Local: local}
	}
	if svg, err := ui.ParseSVG(data); err == nil {
		return editor.SVGImageResource(svg, local)
	}
	return editor.ImageResource{Problem: editor.ImageUnsupported, Local: local}
}

func (a *app) pasteImage(data []byte) {
	ext, contentType := ".png", "image/png"
	if bytes.HasPrefix(data, []byte("GIF8")) {
		ext, contentType = ".gif", "image/gif"
	}
	a.insertImage(data, ext, contentType, "Pasted image", -1)
}

func (a *app) attachImages() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.window, Title: "Insert images", Multiple: true,
		Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg"}}},
	})
	if err != nil {
		a.viewError = err
		return
	}
	a.importImagesAt(paths, -1)
}

func (a *app) importImagesAt(paths []string, at int) {
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			a.viewError = err
			return
		}
		data, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
		_ = file.Close()
		if err != nil {
			a.viewError = err
			return
		}
		contentType := http.DetectContentType(data)
		extensions := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}
		ext := extensions[contentType]
		if ext == "" && strings.EqualFold(filepath.Ext(path), ".svg") {
			if _, err := ui.ParseSVG(data); err == nil {
				ext, contentType = ".svg", "image/svg+xml"
			}
		}
		if ext == "" {
			a.viewError = fmt.Errorf("%s is not a supported image", filepath.Base(path))
			return
		}
		a.insertImage(data, ext, contentType, filepath.Base(path), at)
		if at >= 0 {
			at++
		}
	}
}

func (a *app) insertImage(data []byte, ext, contentType, alt string, at int) {
	provider := a.settings.ImageStorage.Provider
	if provider == "" || provider == "local" {
		src, err := a.saveLocalImage(data, ext)
		a.viewError = err
		if err == nil {
			insertImageBlock(a.editor, src, alt, at)
		}
		return
	}
	bucket, err := configuredBucket(provider, a.settings.ImageStorage.Options[provider])
	a.viewError = err
	if err != nil {
		return
	}
	if a.pendingImages == nil {
		a.pendingImages = make(map[string]int)
	}
	id, window := a.openNote.id, a.window
	a.pendingImages[id]++
	go func() {
		src, err := bucket.upload(a.ctx, data, ext, contentType)
		window.Update(a.afterChange(func() {
			a.pendingImages[id]--
			if err != nil {
				a.viewError = err
				return
			}
			if a.openNote.id == id && a.editor != nil {
				insertImageBlock(a.editor, src, alt, -1)
			}
		}))
	}()
}

func insertImageBlock(ed *editor.Editor, src, alt string, at int) {
	block := document.NewBlock("image", alt)
	block.URL = src
	if at < 0 {
		ed.Engine.Insert(block)
	} else {
		ed.Engine.InsertAt(at, block)
	}
	ed.FocusInsertedImage(block.ID)
}

func (a *app) saveLocalImage(data []byte, ext string) (string, error) {
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", errors.New("image is empty or too large")
	}
	folder := a.settings.ImageStorage.Options["local"]["folder"]
	isDefault := folder == ""
	if isDefault {
		folder = filepath.Join(a.profile, "pic")
	}
	if !filepath.IsAbs(folder) || filepath.Clean(folder) != folder {
		return "", errors.New("image folder must be an absolute, normalized path")
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	name := id.String() + ext
	path := filepath.Join(folder, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	if isDefault {
		return "pic/" + name, nil
	}
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path}
	return u.String(), nil
}
