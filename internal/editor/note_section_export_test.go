package editor

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/pdf"
	"github.com/Ciao1019/ArcMD/internal/pdfdoc"
	"github.com/egoist/mygo/ui"
)

func noteSectionPrintText(items []PrintText) string {
	var text strings.Builder
	for _, item := range items {
		text.WriteString(item.Text)
	}
	return text.String()
}

func TestNoteSectionPaginationKeepsChildLines(t *testing.T) {
	ed := New("![[Source#Details]]")
	options := Options{Width: 680, Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown(strings.Repeat("A long embedded paragraph with enough words to wrap across multiple lines. ", 150)), Key: ref, Revision: 1}, nil
	}}
	tops := ed.Paginate(options, 250)
	if len(tops) < 3 {
		t.Fatal("test section did not span pages")
	}
	parentRow := ed.rows[0]
	child := parentRow.noteSection.editor
	valid := map[float32]bool{}
	for _, childRow := range child.rows {
		for _, line := range childRow.layout.Lines()[1:] {
			valid[parentRow.rect.Y+36+childRow.y+line.Rect.Y] = true
		}
	}
	for _, top := range tops[1:] {
		if !valid[top] {
			t.Fatalf("page break cuts an embedded line at %v", top)
		}
	}
}

func TestNoteSectionPageTextNestedGeometry(t *testing.T) {
	ed := New("before\n\n![[Source#Details]]\n\nafter")
	options := Options{Width: 680, Theme: ui.LightTheme()}
	options.LoadNoteSection = func(ref string) (NoteSection, error) {
		if ref == "Source#Details" {
			return NoteSection{Document: ImportMarkdown("## Details\n\nactual section\n\n![[Nested#Child]]"), Key: ref, Revision: 1, Options: options}, nil
		}
		return NoteSection{Document: ImportMarkdown("### Child\n\nnested section"), Key: ref, Revision: 1}, nil
	}
	ed.Paginate(options, 800)
	items := ed.PageText(0, ed.contentEnd)
	text := noteSectionPrintText(items)
	for _, want := range []string{"before", "actual section", "nested section", "after"} {
		if !strings.Contains(text, want) {
			t.Errorf("printed text %q does not include %q", text, want)
		}
	}
	if strings.Contains(text, "Source#Details") {
		t.Fatalf("reference placeholder leaked into page text: %q", text)
	}
	embed := ed.rows[1]
	child := embed.noteSection.editor
	local := child.PageText(0, child.contentEnd)
	if len(local) == 0 {
		t.Fatal("section has no selectable text")
	}
	want := local[0].Bounds
	want.X += embed.rect.X
	want.Y += embed.rect.Y + 36
	found := false
	for _, item := range items {
		if item.Text == local[0].Text && item.Bounds == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing translated cluster %q at %+v", local[0].Text, want)
	}
	cut := want.Y
	for _, item := range ed.PageText(cut, cut+1) {
		if item.Bounds.Y < cut || item.Bounds.Y >= cut+1 {
			t.Fatalf("cluster outside requested page: %+v", item)
		}
	}
	if text != noteSectionPrintText(ed.PageText(0, cut))+noteSectionPrintText(ed.PageText(cut, ed.contentEnd)) {
		t.Fatal("page slicing duplicated or dropped embedded text")
	}
}

func TestNoteSectionVectorPDFUsesSourceOptions(t *testing.T) {
	ed := New("before\n\n![[Source#Details]]\n\nafter")
	imageCalls := 0
	rawCalls := 0
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 24, 16)))
	options := Options{Width: 680, Theme: ui.LightTheme(), LoadImage: func(string) ImageResource {
		t.Fatal("parent image loader used for section image")
		return ImageResource{}
	}}
	options.LoadNoteSection = func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown("## Details\n\nactual section\n\n![source image](asset.png)\n\n![[Nested#Child]]"), Key: ref, Revision: 1, Options: Options{
			LoadImage: func(src string) ImageResource {
				imageCalls++
				return ImageResource{Bitmap: bitmap, Width: 24, Height: 16}
			},
			LoadRawImage: func(src string) image.Image {
				rawCalls++
				return image.NewRGBA(image.Rect(0, 0, 24, 16))
			},
			LoadNoteSection: func(ref string) (NoteSection, error) {
				return NoteSection{Document: ImportMarkdown("### Child\n\n[deep content](https://example.com/deep)\n\n$y^2$"), Key: ref, Revision: 1}, nil
			},
		}}, nil
	}
	tops := ed.Paginate(options, 800)
	var buffer bytes.Buffer
	writer := pdf.NewWriter(&buffer, "Sections")
	page := writer.NewVectorPage(680, 872)
	ed.ExportVectorPage(page, options, 0, 800, 0, len(tops), tops, 680, 872, 36)
	if err := writer.FinishVectorPage(page); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if imageCalls == 0 || rawCalls == 0 {
		t.Errorf("source image callbacks not used: layout=%d vector=%d", imageCalls, rawCalls)
	}
	if !bytes.Contains(buffer.Bytes(), []byte("/Subtype /Image")) {
		t.Error("PDF does not include the section's image")
	}
	if !bytes.Contains(buffer.Bytes(), []byte("https://example.com/deep")) {
		t.Error("PDF does not include the nested section's link")
	}
	sectionRow := ed.rows[1]
	child := sectionRow.noteSection.editor
	nestedRow := child.rows[len(child.rows)-1]
	nested := nestedRow.noteSection.editor
	linkRow := nested.rows[1]
	linkBox := linkRow.layout.SelectionRects(ui.TextInputRange{Start: 0, End: document.Len("deep content")})[0]
	linkBox.X += sectionRow.rect.X + nestedRow.rect.X + linkRow.x
	linkBox.Y += sectionRow.rect.Y + 36 + nestedRow.rect.Y + 36 + linkRow.y
	wantRect := fmt.Sprintf("/Rect [%.2f %.2f %.2f %.2f]", linkBox.X, 872-(linkBox.Y+36+linkBox.H), linkBox.X+linkBox.W, 872-(linkBox.Y+36))
	if !bytes.Contains(buffer.Bytes(), []byte(wantRect)) {
		t.Errorf("nested link not translated to parent PDF coordinates: want %s", wantRect)
	}
	path := filepath.Join(t.TempDir(), "sections.pdf")
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	parsed, err := pdfdoc.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer parsed.Close()
	text := parsed.PageText(0)
	for _, want := range []string{"actual section", "deep content", "after"} {
		if !strings.Contains(text, want) {
			t.Errorf("vector PDF text %q missing %q", text, want)
		}
	}
	if dir := os.Getenv("ARCMD_SNAPSHOT"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		bitmap, err := parsed.RenderPage(0, 680, 0)
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.Create(filepath.Join(dir, "note-section-vector-pdf.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, bitmap); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNoteSectionMindMapRefreshesWithoutParentEdit(t *testing.T) {
	ed := New("# Root\n\n![[Source#Details]]")
	projection := &MindMap{}
	revision := uint64(1)
	missing := false
	options := Options{LoadNoteSection: func(ref string) (NoteSection, error) {
		if missing {
			return NoteSection{}, errors.New("source removed")
		}
		text := "initial section"
		if revision > 1 {
			text = strings.Repeat("updated section\n\n", 30)
		}
		return NoteSection{Document: ImportMarkdown(text), Revision: revision, Key: ref}, nil
	}}
	tester := ui.NewTester(func() {
		context := ui.Current()
		options.Theme = context.Theme()
		projection.View(ed, options, 520, nil, false, func(bool) {}, "", nil)
	}, 520, 640)
	tester.Frame()
	body := projection.bodies[ed.Doc.Blocks[1].ID]
	if body == nil || body.editor == nil || len(body.editor.noteSections) == 0 {
		t.Fatal("mind map did not load section content")
	}
	oldHeight := body.rawH
	body.layer = ui.NewCanvas(8, 8)
	parentRevision := ed.Revision()
	revision++
	ed.RefreshResources()
	tester.Frame()
	if body.rawH <= oldHeight || body.h > mapMaxVisualHeight || body.fitScale >= 1 {
		t.Fatalf("section refresh not measured/bounded: height=%v old=%v fit=%v", body.rawH, oldHeight, body.fitScale)
	}
	if ed.Revision() != parentRevision {
		t.Fatal("source refresh mutated the parent document")
	}
	if body.layer != nil {
		t.Fatal("source refresh retained stale composited layer")
	}
	missing = true
	ed.RefreshResources()
	tester.Frame()
	if noteSectionForTest(body.editor, "Source#Details").err != "source removed" {
		t.Fatal("mind map retained deleted section")
	}
	missing = false
	ed.RefreshResources()
	tester.Frame()
	if noteSectionForTest(body.editor, "Source#Details").editor == nil {
		t.Fatal("mind map did not recover restored section")
	}
}

func TestNoteSectionMindMapRefreshesNestedSource(t *testing.T) {
	parent := &mapBody{source: document.NewBlock("image", ""), limit: 300}
	parent.source.URL = "Source#Details"
	revision := uint64(1)
	options := Options{Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		return NoteSection{Document: ImportMarkdown("![[Nested#Child]]"), Key: ref, Revision: 1, Options: Options{
			LoadNoteSection: func(ref string) (NoteSection, error) {
				return NoteSection{Document: ImportMarkdown("nested"), Key: ref, Revision: revision}, nil
			},
		}}, nil
	}}
	parent.measure(options)
	if parent.needsMeasure(options) {
		t.Fatal("unchanged section should reuse measured body")
	}
	revision++
	if !parent.needsMeasure(options) {
		t.Fatal("nested source change did not invalidate mind map body")
	}
}

func TestNoteSectionPageTextAcrossPagesAndMissingSource(t *testing.T) {
	ed := New("![[Source#Details]]")
	var source strings.Builder
	for index := range 36 {
		fmt.Fprintf(&source, "paragraph %02d\n\n", index)
	}
	missing := false
	options := Options{Width: 680, Theme: ui.LightTheme(), LoadNoteSection: func(ref string) (NoteSection, error) {
		if missing {
			return NoteSection{}, errors.New("source missing")
		}
		return NoteSection{Document: ImportMarkdown(source.String()), Key: ref, Revision: 1}, nil
	}}
	tops := ed.Paginate(options, 240)
	if len(tops) < 3 {
		t.Fatalf("tall section did not paginate: %v", tops)
	}
	var text strings.Builder
	for index, top := range tops {
		bottom := top + 240
		if index+1 < len(tops) {
			bottom = tops[index+1]
		}
		text.WriteString(noteSectionPrintText(ed.PageText(top, bottom)))
	}
	for index := range 36 {
		phrase := fmt.Sprintf("paragraph %02d", index)
		if strings.Count(text.String(), phrase) != 1 {
			t.Fatalf("paginated section lost or duplicated %q: %q", phrase, text.String())
		}
	}
	missing = true
	ed.Paginate(options, 240)
	if got := ed.PageText(0, ed.contentEnd); len(got) != 0 {
		t.Fatalf("missing section retained selectable content: %+v", got)
	}
	var buffer bytes.Buffer
	writer := pdf.NewWriter(&buffer, "Missing section")
	page := writer.NewVectorPage(680, 312)
	ed.ExportVectorPage(page, options, 0, 240, 0, 1, []float32{0}, 680, 312, 36)
	if err := writer.FinishVectorPage(page); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNoteSectionMindMapSnapshot(t *testing.T) {
	dir := os.Getenv("ARCMD_SNAPSHOT")
	if dir == "" {
		t.Skip("set ARCMD_SNAPSHOT to render embedded section mind maps")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		ed := New("# Project\n\n![[Design#Architecture]]")
		projection := &MindMap{}
		tester := ui.NewTester(func() {
			context := ui.Current()
			projection.View(ed, Options{Theme: context.Theme(), LoadNoteSection: func(ref string) (NoteSection, error) {
				return NoteSection{Document: ImportMarkdown("## Architecture\n\nActual section content with **rich formatting**.\n\n- Read-only preview\n- Source revision refresh\n\n$E=mc^2$"), Key: ref, Revision: 1}, nil
			}}, 900, nil, false, func(bool) {}, "", nil)
		}, 900, 600)
		tester.SetDark(dark)
		for range 3 {
			tester.Frame()
		}
		name := "note-section-mindmap.png"
		if dark {
			name = "note-section-mindmap-dark.png"
		}
		file, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tester.Image())
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}
