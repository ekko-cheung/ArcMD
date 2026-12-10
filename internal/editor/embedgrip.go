package editor

import (
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The handles have their own keyed lifetime. Updating a block's layout during
// a drag can rebuild its controls while the handle still owns pointer capture.
type embedGrip struct {
	key, label           string
	box                  ui.Rect
	accent               s.Color
	minHeight, maxHeight float32
	heights              *map[string]float32
	block                string
	commit               func(float32)
}

func (e *Editor) mountEmbedGrips(grips *ui.Signal[[]embedGrip]) {
	keys := func() []string {
		items := grips.Get()
		keys := make([]string, len(items))
		for i, item := range items {
			keys[i] = item.key
		}
		return keys
	}
	ui.For(keys, func(key string) string { return key }, func(key string) {
		var g embedGrip
		el := ui.Box().Key(key)
		ui.Effect(func() {
			for _, item := range grips.Get() {
				if item.key == key {
					g = item
					el.Style(s.Position(s.Absolute), s.Left(g.box.X+g.box.W/2-36), s.Top(g.box.Y+g.box.H-5),
						s.Width(72), s.Height(10), s.Radius(5), s.Cursor(s.CursorResizeNS),
						s.Background(e.page.CodeBorder), s.Hover(s.Background(g.accent)), s.Pressed(s.Background(g.accent)))
					el.Tooltip(i18n.T(g.label))
					break
				}
			}
		})
		var startY, startHeight, height float32
		var held bool
		el.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 && ev.Kind != ui.PointerCancel {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				held, startY, startHeight, height = true, ev.Window.Y, g.box.H, g.box.H
			case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
				if !held {
					return
				}
				next := max(g.minHeight, min(g.maxHeight, startHeight+ev.Window.Y-startY))
				if ev.Kind == ui.PointerCancel {
					next = startHeight
				}
				if next != height {
					height = next
					if *g.heights == nil {
						*g.heights = make(map[string]float32)
					}
					(*g.heights)[g.block] = height
					e.ready = false
					e.invalidate()
				}
				if ev.Kind != ui.PointerMove {
					held = false
					if ev.Kind == ui.PointerRelease && g.commit != nil && height != startHeight {
						g.commit(height)
						e.invalidate()
					}
				}
			}
		})
	})
}

// hoverSignal is for controls whose hover also changes a sibling's visibility
// or a child's ink. Purely local styling uses the native hover attribute.
func hoverSignal(el ui.Element) *ui.Signal[bool] {
	in := ui.NewSignal(false)
	el.OnHover(in.Set)
	return in
}

// dragBy reports incremental window-space movement so a moving element does
// not change the distance between successive pointer samples.
func dragBy(el ui.Element, move func(float32, float32), finish func(bool)) {
	var last ui.Point
	var held bool
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 && ev.Kind != ui.PointerCancel {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			last, held = ev.Window, true
		case ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
			if !held {
				return
			}
			if ev.Kind != ui.PointerCancel && last != ev.Window {
				dx, dy := ev.Window.X-last.X, ev.Window.Y-last.Y
				last = ev.Window
				move(dx, dy)
			}
			if ev.Kind != ui.PointerMove {
				held = false
				if finish != nil {
					finish(ev.Kind == ui.PointerCancel)
				}
			}
		}
	})
}
