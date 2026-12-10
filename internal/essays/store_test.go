package essays

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/egoist/mygo/ui"
)

func TestEditLegacyNote(t *testing.T) {
	dir := t.TempDir()
	legacy, err := sql.Open("sqlite", filepath.Join(dir, "essays.db"))
	if err != nil {
		t.Fatal(err)
	}
	const noteID = "legacy-note"
	const source = "# 改稿\r\n\r\n*  原始列表\r\n"
	schema, err := migrations.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(string(schema) + `
		PRAGMA user_version = 1;
		INSERT INTO notebook(id, name, created_at, updated_at) VALUES ('nb', '旧笔记本', 1, 1);
		INSERT INTO tag(id, name) VALUES ('tag', '草稿');`); err != nil {
		_ = legacy.Close()
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`INSERT INTO note (id, notebook_id, title, body_md, created_at, updated_at)
		VALUES (?, 'nb', '原题', ?, 1, 1);
		INSERT INTO note_tag (note_id, tag_id) VALUES ('legacy-note', 'tag');`, noteID, source); err != nil {
		_ = legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.db.Close()
	a := &app{store: store}
	a.selectNote(noteID)
	if a.editor == nil || !a.save() || a.openNote.body != source {
		t.Fatalf("unmodified note changed: %+v, %v", a.openNote, a.saveError)
	}
	a.editor.ReplaceText(&ui.TextInputRange{Start: 0, End: 0}, "新")
	if !a.save() {
		t.Fatal(a.saveError)
	}
	reopened, err := store.note(noteID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reopened.body, "新改稿") || !strings.Contains(reopened.body, "*  原始列表\r\n") {
		t.Fatalf("unexpected Markdown after edit: %q", reopened.body)
	}
	var dirty, tags, version int
	err = store.db.QueryRow(`SELECT dirty, (SELECT COUNT(*) FROM note_tag WHERE note_id = ?),
		(SELECT user_version FROM pragma_user_version) FROM note WHERE id = ?`,
		noteID, noteID).Scan(&dirty, &tags, &version)
	if err != nil || dirty != 1 || tags != 1 || version != 5 {
		t.Fatalf("legacy profile metadata: dirty=%d tags=%d version=%d, %v", dirty, tags, version, err)
	}
	if _, err := store.updateNote(note{id: noteID, title: "原题", body: source, updatedAt: 1}, "stale", source); err == nil {
		t.Fatal("stale edit overwrote the current note")
	}
	if editor.DetectLineEnding(reopened.body) != editor.LineEndingCRLF {
		t.Fatal("edit changed the note's line endings")
	}
}

func TestExistingProfileLock(t *testing.T) {
	dir := t.TempDir()
	first, err := lockProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := lockProfile(dir); err == nil {
		_ = second.Close()
		_ = first.Close()
		t.Fatal("two instances opened the same profile")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := lockProfile(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = second.Close()
}

func TestSingleEditorAutosaves(t *testing.T) {
	store := openTestProfile(t)
	notebook, err := store.createNotebook("Journal")
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.createNote(notebook)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: store, profile: t.TempDir()}
	a.settings = loadSettings(a.profile)
	a.reload()
	a.selectNote(id)
	a.editor.RequestFocus = true
	window := ui.NewTester(a.view, 1200, 800)
	if _, ok := window.AccessByRole(ui.RoleTextField, i18n.T("文档")); !ok {
		t.Fatal("ArcMD writing surface is missing")
	}
	for _, oldMode := range []string{"Source", "Split", "Preview"} {
		if _, ok := window.Find(oldMode); ok {
			t.Fatalf("found removed editor mode %q", oldMode)
		}
	}
	window.Type("我的笔记")
	window.Advance(time.Second)
	saved, err := store.note(id)
	if err != nil || strings.TrimSpace(saved.body) != "我的笔记" {
		t.Fatalf("native editor autosave: body=%q, %v", saved.body, err)
	}
}

func TestWorkspaceNoteTaskCounts(t *testing.T) {
	store := openTestProfile(t)
	notebook, err := store.createNotebook("Journal")
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.createNote(notebook)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.createNote(notebook); err != nil {
		t.Fatal(err)
	}
	source := "---\nmetadata:\n  - [x] Frontmatter\n---\n\n" + strings.Repeat("Intro ", 40) +
		"\n\n- [x] Done\n- [ ] Pending\n  - [X] Nested\n\n```markdown\n- [ ] Example\n```\n"
	if _, err := store.db.Exec("UPDATE note SET title = ?, body_md = ? WHERE id = ?", "Tasks", source, id); err != nil {
		t.Fatal(err)
	}
	a := &app{store: store, settings: loadSettings(t.TempDir())}
	a.settings.ListWidth = 180
	a.reload()
	a.selectNote(id)
	window := ui.NewTester(a.view, 1100, 720)
	if card, ok := window.AccessByRole(ui.RoleButton, "Tasks"); !ok || card.Description != "2 completed, 1 incomplete" {
		t.Fatalf("missing task counts for the full note body: %q", card.Description)
	}
	if card, ok := window.AccessByRole(ui.RoleButton, "Untitled"); !ok || card.Description != "" {
		t.Fatal("a note without tasks displays task counts")
	}
	for _, leaf := range a.editor.Committed().Leaves() {
		if leaf.Block.Kind == "task" && !leaf.Block.Checked {
			a.editor.Engine.ToggleTask(leaf.Block.ID)
			break
		}
	}
	window.Frame()
	window.Advance(time.Second)
	if card, ok := window.AccessByRole(ui.RoleButton, "Tasks"); !ok || card.Description != "3 completed, 0 incomplete" {
		t.Fatalf("task counts did not update after autosave: %q", card.Description)
	}
	if !window.HasText("3") || !window.HasText("0") {
		t.Fatalf("task counts are not visible in the narrow list: %q", window.Texts())
	}
}

func TestWorkspaceNotebookNavigationAndSizing(t *testing.T) {
	store := openTestProfile(t)
	parent, err := store.createNotebook("Journal")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.insertNotebook("Research", parent, "book-open"); err != nil {
		t.Fatal(err)
	}
	id, err := store.createNote(parent)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: store, profile: t.TempDir()}
	a.settings = loadSettings(a.profile)
	a.reload()
	a.selectNote(id)
	window := ui.NewTester(a.view, 1100, 720)
	for _, name := range []string{"NOTEBOOKS", "STATUS", "TAGS", "Search notes", "New note", "Note title", "Settings"} {
		if _, ok := window.Find(name); !ok {
			t.Errorf("missing workspace control %q", name)
		}
	}
	if err := window.Click("Collapse notebook"); err != nil {
		t.Fatal(err)
	}
	if _, ok := window.Find("Research"); ok {
		t.Error("nested notebook stayed visible after collapse")
	}
	if err := window.Click("Journal"); err != nil {
		t.Fatal(err)
	}
	if a.activeNotebook != parent || a.editor != nil {
		t.Fatalf("notebook selection kept the previous editor open: %q, %p", a.activeNotebook, a.editor)
	}
	window.Drag(ui.Point{X: 218.5, Y: 500}, ui.Point{X: 250, Y: 500})
	window.Advance(time.Second)
	if a.settings.SidebarWidth <= 218 || loadSettings(a.profile).SidebarWidth != a.settings.SidebarWidth {
		t.Fatalf("sidebar resize was not persisted: %v", a.settings.SidebarWidth)
	}
}

func TestWorkspaceRemainsInteractiveAfterEditing(t *testing.T) {
	store := openTestProfile(t)
	nb, err := store.createNotebook("Journal")
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.createNote(nb)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.createNote(nb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE note SET title = CASE id WHEN ? THEN 'First note' ELSE 'Second note' END, body_md = 'A paragraph' WHERE id IN (?, ?)", first, first, second); err != nil {
		t.Fatal(err)
	}
	a := &app{store: store, settings: loadSettings(t.TempDir())}
	a.reload()
	window := ui.NewTester(a.view, 1100, 720)
	if err := window.Click("First note"); err != nil {
		t.Fatal(err)
	}
	if a.openNote.id != first {
		t.Fatalf("first note not opened: %q", a.openNote.id)
	}
	surface, ok := window.Find(i18n.T("文档"))
	if !ok {
		t.Fatal("missing editor")
	}
	revision := a.revision.Peek()
	window.ClickAt(ui.Point{X: surface.X + surface.W/2, Y: surface.Y + 65})
	if a.revision.Peek() != revision {
		t.Fatal("clicking the editor rebuilt the workspace")
	}
	window.Type(" edited")
	if err := window.Click("Second note"); err != nil {
		t.Fatal(err)
	}
	if a.openNote.id != second {
		t.Fatalf("second note not opened: %q", a.openNote.id)
	}
	saved, err := store.note(first)
	if err != nil || !strings.Contains(saved.body, "edited") {
		t.Fatalf("editing before switching was not saved: %q, %v", saved.body, err)
	}
	if err := window.Click("No status"); err != nil {
		t.Fatal(err)
	}
	if !a.filter.noStatus {
		t.Fatal("status filter was not applied")
	}
	if _, ok := window.Find("Clear filters"); !ok {
		t.Fatal("filter change did not refresh the sidebar")
	}
	if err := window.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	for _, read := range window.Untracked() {
		if strings.Contains(read, "/internal/essays/preferences.go:") {
			t.Errorf("settings read a signal outside a binding: %s", read)
		}
	}
}
