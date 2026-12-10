package textlayout

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestEditorOffsets(t *testing.T) {
	l := ShapeText("😀e\u0301中\nB", style.FontSize(18), 0)
	lines := l.Lines()
	if len(lines) != 2 || lines[0].Start != 0 || lines[0].End != 5 || lines[1].Start != 6 || lines[1].End != 7 {
		t.Fatalf("UTF-16 lines: %+v", lines)
	}
	for _, pair := range [][2]int{{0, 2}, {2, 4}, {4, 5}, {5, 6}, {6, 7}} {
		a, b := pair[0], pair[1]
		if l.NextBoundary(a) != b || l.PreviousBoundary(b) != a {
			t.Fatalf("grapheme across %d..%d", a, b)
		}
	}
	if l.Caret(1) != l.Caret(0) || l.Caret(3) != l.Caret(2) {
		t.Fatal("caret split a surrogate pair or combining sequence")
	}
	if got := l.PreviousBoundary(1); got != 0 {
		t.Fatalf("PreviousBoundary(1) from inside surrogate pair = %d; want 0", got)
	}
	if got := l.PreviousBoundary(3); got != 2 {
		t.Fatalf("PreviousBoundary(3) from inside combining sequence = %d; want 2", got)
	}
	rects := l.SelectionRects(ui.TextInputRange{Start: 4, End: 2})
	if len(rects) != 1 || rects[0].W <= 0 || rects[0].H <= 0 {
		t.Fatalf("reversed selection: %+v", rects)
	}
	caret := l.Caret(4)
	if got := l.IndexAt(ui.Point{X: caret.X, Y: caret.Y + caret.H/2}); got != 4 {
		t.Fatalf("hit-test got %d, want 4", got)
	}
}

func TestInlineObjectAfterEmoji(t *testing.T) {
	l := ShapeRichText([]ui.Span{{Text: "😀"}, {Text: "\uFFFC", ObjectWidth: 24, ObjectHeight: 14, ObjectDescent: 3, Style: style.BaselineShift(2)}}, style.FontSize(16), 0)
	objects := l.Objects()
	if len(objects) != 1 {
		t.Fatalf("objects: %+v", objects)
	}
	o := objects[0]
	if o.Index != 2 || o.Rect.W != 24 || o.Rect.H != 17 || o.Rect.Y != l.Lines()[0].Baseline-16 {
		t.Fatalf("inline object: %+v", o)
	}
}
