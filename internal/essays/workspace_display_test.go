package essays

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestNotePreview(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"", "No content"},
		{"---\ntitle: hidden\n---\n\n- [x] **Done**\n- [ ] Later", "☑ Done"},
		{"\n\n- [ ] [Open](https://example.com)", "☐ Open"},
		{"# Hello *world*\n\nSecond line", "Hello world"},
	} {
		if got := notePreview(tc.source); got != tc.want {
			t.Errorf("notePreview(%q) = %q, want %q", tc.source, got, tc.want)
		}
	}
}

func TestNoteDate(t *testing.T) {
	now := time.Date(2026, time.January, 1, 10, 0, 0, 0, time.FixedZone("local", 7*3600))
	for _, tc := range []struct {
		date time.Time
		want string
	}{
		{now, "Today"}, {now.AddDate(0, 0, -1), "Yesterday"},
		{now.AddDate(0, 0, -2), "Dec 30, 2025"},
		{now.AddDate(0, 1, 0), "Feb 1"},
	} {
		if got := noteDate(tc.date, now); got != tc.want {
			t.Errorf("noteDate(%v) = %q, want %q", tc.date, got, tc.want)
		}
	}
}

func TestListOptionsPersist(t *testing.T) {
	dir := t.TempDir()
	cfg := loadSettings(dir)
	cfg.CompactNotes, cfg.NoteSort = true, "oldest"
	if err := writeSettings(dir, cfg); err != nil {
		t.Fatal(err)
	}
	got := loadSettings(dir)
	if !got.CompactNotes || got.NoteSort != "oldest" {
		t.Fatalf("settings not persisted: %+v", got)
	}
}

func TestNoteMenuAndListOptions(t *testing.T) {
	store := openTestProfile(t)
	notebook, err := store.createNotebook("Parent")
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.createNote(notebook)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.createNote(notebook)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.Exec("UPDATE note SET title = CASE id WHEN ? THEN 'Zulu' ELSE 'Alpha' END WHERE id IN (?, ?)", first, first, second); err != nil {
		t.Fatal(err)
	}
	a := &app{store: store, profile: t.TempDir()}
	a.settings = loadSettings(a.profile)
	a.reload()
	window := ui.NewTester(a.view, 1100, 720)
	if err := window.Click("Actions for note Zulu"); err != nil {
		t.Fatal(err)
	}
	if err := window.Click("Pin note"); err != nil {
		t.Fatal(err)
	}
	if len(a.notes) != 2 || a.notes[0].id != first || !a.notes[0].pinned {
		t.Fatalf("pin did not reorder notes: %+v", a.notes)
	}
	if err := window.Click("List options"); err != nil {
		t.Fatal(err)
	}
	if err := window.Click("Title"); err != nil {
		t.Fatal(err)
	}
	if a.settings.NoteSort != "title" || a.notes[0].id != first {
		t.Fatal("title sort did not preserve pinned priority")
	}
	if err := window.Click("List options"); err != nil {
		t.Fatal(err)
	}
	if err := window.Click("Compact cards"); err != nil {
		t.Fatal(err)
	}
	if !loadSettings(a.profile).CompactNotes {
		t.Fatal("compact mode not saved")
	}
}

func TestAutosavePreservesComposition(t *testing.T) {
	for _, tc := range []struct {
		name  string
		title bool
	}{
		{name: "body"},
		{name: "title", title: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := openTestProfile(t)
			notebook, err := store.createNotebook("Composition")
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
			window := ui.NewTester(a.view, 1100, 720)
			if tc.title {
				if err := window.Click("Note title"); err != nil {
					t.Fatal(err)
				}
			}

			before := window.TextInputState()
			window.Type("abc")
			window.Compose("nihao", 5)
			if !before.Active || before.Client == nil || a.cancelAutosave == nil {
				t.Fatal("expected a focused input and a pending save")
			}
			window.Advance(800 * time.Millisecond)
			after := window.TextInputState()
			if !after.Active || after.Client != before.Client {
				t.Fatal("typing or autosaving replaced the focused input client")
			}
			saved, err := store.note(id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.title {
				if saved.title != "abc" || saved.body != "" {
					t.Fatalf("first save wrote title %q and body %q", saved.title, saved.body)
				}
				if _, ok := window.Find("abc"); !ok {
					t.Fatal("autosaved title is missing from the note list")
				}
			} else if saved.body != "abc\n" || !a.editor.Composing() {
				t.Fatalf("first save wrote body %q, composing=%v", saved.body, a.editor.Composing())
			}

			window.Type("你好")
			window.Advance(800 * time.Millisecond)
			saved, err = store.note(id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.title {
				if saved.title != "abc你好" {
					t.Fatalf("second save wrote title %q", saved.title)
				}
			} else if saved.body != "abc你好\n" {
				t.Fatalf("second save wrote body %q", saved.body)
			}
		})
	}
}

func TestNoteCardsHaveEqualHeightWithTags(t *testing.T) {
	a := &app{tags: []label{{id: "tag", name: "Example", color: "#556677"}}}
	now := time.Now().UnixMilli()
	window := ui.NewTester(func() {
		ui.Column().Style(style.Width(320)).Children(func() {
			a.workspaceNoteCard(ui.Current(), noteSummary{id: "one", title: "Tagged", snippet: "Preview", updatedAt: now, tags: []string{"tag"}}, &lightWorkspace)
			a.workspaceNoteCard(ui.Current(), noteSummary{id: "two", title: "Untagged", snippet: "Preview", updatedAt: now}, &lightWorkspace)
		})
	}, 400, 400)
	tagged, ok := window.Find("Tagged")
	if !ok {
		t.Fatal("tagged card missing")
	}
	untagged, ok := window.Find("Untagged")
	if !ok {
		t.Fatal("untagged card missing")
	}
	if tagged.H != untagged.H {
		t.Fatalf("card heights differ: tagged %v, untagged %v", tagged.H, untagged.H)
	}
}
