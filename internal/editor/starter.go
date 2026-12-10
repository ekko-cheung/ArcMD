package editor

// The starter: while a document is blank, a title and nothing else
// written, a row of the blocks a page often starts with sits below it, as
// Feishu's and Notion's empty pages offer, so that a new page shows what it
// can hold without a menu. Typing anything puts it away.

import (
	"github.com/Ciao1019/ArcMD/internal/document"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// starterKinds are the starter's blocks, by kind, in order.
var starterKinds = []string{"task", "bullet", "table", "callout", "code", "image", "columns", "whiteboard"}

// Blank reports whether nothing is written but the title: the document is
// an optional level 1 heading and at most one empty paragraph.
func (e *Editor) Blank() bool {
	blocks := e.Doc.Blocks
	if e.Doc.HasPageTitle() {
		blocks = blocks[1:]
	}
	switch len(blocks) {
	case 0:
		return true
	case 1:
		b := blocks[0]
		return b.Kind == "paragraph" && b.Text() == "" && len(b.Children) == 0
	}
	return false
}

// starterItems are the starter's blocks the host supports.
func (e *Editor) starterItems() []insertion {
	var out []insertion
	for _, kind := range starterKinds {
		if kind == "image" && e.attach == nil {
			continue
		}
		for _, it := range insertions {
			if it.kind == kind {
				out = append(out, it)
			}
		}
	}
	return out
}

// start begins the body with item: in the empty paragraph below the title,
// made first when there is none, as one step of the history.
func (e *Editor) start(item insertion) {
	e.insertItemAfter(func() {
		blocks := e.Engine.Doc.Blocks
		last := blocks[len(blocks)-1]
		if len(blocks) == 1 && e.Engine.Doc.HasPageTitle() {
			last = document.NewBlock("paragraph", "")
			e.Engine.InsertAt(len(blocks), last)
		}
		e.Engine.FocusBlock(last.ID)
	}, item)
}

// starter draws the starter below the blank document, in the surface's
// coordinates.
func (e *Editor) starter() {
	if !e.Blank() || e.mark != nil || e.slashOpen {
		return
	}

	top := e.contentEnd + 16
	ui.Column().Key("starter").Style(s.Position(s.Absolute), s.Left(e.padding), s.Top(top), s.Width(e.bodyWidth()), s.Gap(12)).Children(func() {
		ui.Text(i18n.T("快速开始")).Style(s.FontSize(13), s.TextColor(e.page.Caption))
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			for _, it := range e.starterItems() {
				chip := ui.ButtonBase().Key("starter:"+it.kind).Style(s.Height(34), s.Padding(0, 12, 0, 12), s.Gap(8), s.Radius(8), s.BorderWidth(1), s.BorderColor(e.page.TableLine), s.Align(s.Center), s.Cursor(s.CursorPointer)).Label(i18n.T("插入") + it.label())
				chip.Style(s.Hover(s.Background(e.page.Hover)))
				chip.Children(func() {
					ui.Icon(it.icon).Style(s.FontSize(16), s.TextColor(e.tint(it.tint)))
					ui.Text(it.label()).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
				})
				chip.OnClick(func() {
					e.start(it)
				})
			}
		})
		hint := i18n.T("或直接开始输入，输入「/」插入更多内容")
		if e.dropFiles != nil {
			hint += i18n.T("，也可以把图片拖到这里")
		}
		ui.Text(hint+"。").Style(s.FontSize(13), s.TextColor(e.page.Placeholder))
	})
}
