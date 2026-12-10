package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func openCodeLanguagePickerForTest(t *testing.T, e *Editor, tt *ui.Tester) {
	t.Helper()
	bounds, ok := tt.Find("文档")
	if !ok {
		t.Fatal("document surface not found")
	}
	var code decoration
	for _, d := range e.decorations {
		if d.kind == "code" {
			code = d
			break
		}
	}
	if code.id == "" {
		t.Fatal("code decoration not found")
	}
	b := languageButton(code)
	tt.ClickAt(ui.Point{X: bounds.X + b.X + 10, Y: bounds.Y + b.Y + 10})
	tt.Frame()
	if !e.langOpen {
		t.Fatal("language picker did not open")
	}
}

func TestCodeLanguageSearchAndKeyboardNavigation(t *testing.T) {
	t.Run("search by name, alias, and enter selects", func(t *testing.T) {
		e, tt := newTester("```go\nfmt.Println(1)\n```")
		openCodeLanguagePickerForTest(t, e, tt)

		tt.Type("py")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e.Doc.Blocks[0].Language != "python" || e.langOpen {
			t.Fatalf("after 'py' + Enter: lang=%q open=%v", e.Doc.Blocks[0].Language, e.langOpen)
		}

		// Alias search: js -> JavaScript; Down/Up navigates filtered results.
		openCodeLanguagePickerForTest(t, e, tt)
		tt.Type("js")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e.Doc.Blocks[0].Language != "javascript" {
			t.Fatalf("alias 'js' selected %q, want javascript", e.Doc.Blocks[0].Language)
		}

		// Down + Up navigation: query "t" has TypeScript first, then TSX / Terraform / TOML.
		openCodeLanguagePickerForTest(t, e, tt)
		tt.Type("ts")
		tt.Frame()
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e.Doc.Blocks[0].Language != "tsx" {
			t.Fatalf("after 'ts' + Down + Enter: got %q, want tsx", e.Doc.Blocks[0].Language)
		}

		// Alias "yml" -> YAML.
		openCodeLanguagePickerForTest(t, e, tt)
		tt.Type("yml")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e.Doc.Blocks[0].Language != "yaml" {
			t.Fatalf("alias 'yml' selected %q, want yaml", e.Doc.Blocks[0].Language)
		}
	})

	t.Run("custom language fallback, Escape, and click outside", func(t *testing.T) {
		e, tt := newTester("```go\nfmt.Println(1)\n```")
		openCodeLanguagePickerForTest(t, e, tt)
		tt.Type("elixir")
		tt.Frame()
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if e.Doc.Blocks[0].Language != "elixir" || e.langOpen {
			t.Fatalf("custom language = (%q, open=%v)", e.Doc.Blocks[0].Language, e.langOpen)
		}

		// Escape closes without changing language and returns focus to editor.
		openCodeLanguagePickerForTest(t, e, tt)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if e.langOpen {
			t.Fatal("Escape did not close language picker")
		}
		if e.Doc.Blocks[0].Language != "elixir" {
			t.Fatalf("Escape changed language to %q", e.Doc.Blocks[0].Language)
		}

		// Clicking outside closes picker; clicking the pill itself does not immediately re-open.
		openCodeLanguagePickerForTest(t, e, tt)
		bounds, _ := tt.Find("文档")
		var code decoration
		for _, d := range e.decorations {
			if d.kind == "code" {
				code = d
			}
		}
		b := languageButton(code)
		tt.ClickAt(ui.Point{X: bounds.X + b.X + 10, Y: bounds.Y + b.Y + 10})
		tt.Frame()
		if e.langOpen {
			t.Fatal("clicking language pill while open should close picker")
		}
	})
}

func TestCodePasteAutoFormatAndManualAction(t *testing.T) {
	t.Run("paste compressed JSON auto-formats on Cmd+V and stays raw on Cmd+Shift+V", func(t *testing.T) {
		e, tt := newTester("```json\n```")
		focus(e, tt)
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.Text, []byte(`{"b":1,"a":[2,3]}`)),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		want := "{\n  \"b\": 1,\n  \"a\": [\n    2,\n    3\n  ]\n}"
		if got := e.Doc.Blocks[0].Text(); got != want {
			t.Fatalf("json paste = %q, want %q", got, want)
		}

		// Cmd+Shift+V preserves raw clipboard text.
		e.SetSelection(e.Doc.Leaves()[0].Start, e.Doc.Leaves()[0].End)
		tt.Key(ui.Cmd|ui.Shift, ui.KeyV)
		if got := e.Doc.Blocks[0].Text(); got != `{"b":1,"a":[2,3]}` {
			t.Fatalf("Cmd+Shift+V = %q, want raw compact JSON", got)
		}
	})

	t.Run("paste Go, HTML, CSS, SQL, JS, and Python code auto-formats", func(t *testing.T) {
		cases := []struct {
			lang string
			in   string
			want string
		}{
			{"go", "func f(x int)int{return x+1}", "func f(x int) int { return x + 1 }"},
			{"html", "<div><p>hi</p></div>", "<div>\n  <p>hi</p>\n</div>"},
			{"css", "a{color:red;}", "a {\n  color: red;\n}"},
			{"sql", "select id,name from t where id=1", "SELECT\n  id,\n  name\nFROM t\nWHERE id = 1"},
			{"javascript", "function f(){return 1;}", "function f() {\n  return 1;\n}"},
			{"python", "    def f():\n        return 1", "def f():\n    return 1"},
		}
		for _, tc := range cases {
			e, tt := newTester("```" + tc.lang + "\n```")
			focus(e, tt)
			tt.SetClipboardData(transfer.New(transfer.NewItem(
				transfer.Bytes(transfer.Text, []byte(tc.in)),
			)))
			tt.Key(ui.Cmd, ui.KeyV)
			if got := e.Doc.Blocks[0].Text(); got != tc.want {
				t.Fatalf("%s paste = %q, want %q", tc.lang, got, tc.want)
			}
		}
	})

	t.Run("inline identifier paste does not trigger formatting", func(t *testing.T) {
		e, tt := newTester("```go\nfmt.Println()\n```")
		focus(e, tt)
		leaf := e.Doc.Leaves()[0]
		at := leaf.Start + strings.Index(leaf.Block.Text(), ")")
		e.SetSelection(at, at)
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.Text, []byte("foo")),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if got := e.Doc.Blocks[0].Text(); got != "fmt.Println(foo)" {
			t.Fatalf("inline paste = %q, want %q", got, "fmt.Println(foo)")
		}
	})

	t.Run("NoCodeAutoFormat disables automatic paste formatting", func(t *testing.T) {
		e := New("```json\n```")
		tt := ui.NewTester(func() {
			c := ui.Current()
			View(e, Options{Width: 680, Theme: c.Theme(), NoCodeAutoFormat: true})
		}, 720, 480)
		tt.Frame()
		focus(e, tt)
		tt.SetClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.Text, []byte(`{"a":1,"b":2}`)),
		)))
		tt.Key(ui.Cmd, ui.KeyV)
		if got := e.Doc.Blocks[0].Text(); got != `{"a":1,"b":2}` {
			t.Fatalf("with NoCodeAutoFormat=true, got %q", got)
		}
	})

	t.Run("context menu Format Code action formats and supports undo", func(t *testing.T) {
		e, tt := newTester("```json\n{\"b\":1,\"a\":[2,3]}\n```")
		focus(e, tt)
		leaf := e.Doc.Leaves()[0]
		rect, _, ok := e.BoundsForRange(ui.TextInputRange{Start: leaf.Start, End: leaf.Start})
		if !ok {
			t.Fatal("BoundsForRange failed")
		}
		tt.RightClickAt(ui.Point{X: rect.X + 2, Y: rect.Y + 2})
		tt.Frame()
		if err := tt.Click("格式化代码"); err != nil {
			t.Fatalf("click 格式化代码: %v", err)
		}
		tt.Frame()
		want := "{\n  \"b\": 1,\n  \"a\": [\n    2,\n    3\n  ]\n}"
		if got := e.Doc.Blocks[0].Text(); got != want {
			t.Fatalf("manual format = %q, want %q", got, want)
		}
		tt.Key(ui.Cmd, ui.KeyZ)
		tt.Frame()
		if got := e.Doc.Blocks[0].Text(); got != `{"b":1,"a":[2,3]}` {
			t.Fatalf("undo manual format = %q", got)
		}
	})
}
