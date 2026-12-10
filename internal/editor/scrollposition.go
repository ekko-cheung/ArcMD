package editor

import (
	"github.com/Ciao1019/ArcMD/internal/uistate"
	"github.com/egoist/mygo/ui"
)

type scrollPosition = uistate.ScrollPosition

// The native scroll state publishes after presentation. While the writing
// surface draws, use the offset its scroll container has already applied to
// its geometry. This also anchors any rows shaped during that draw to the
// viewport that requested them.
type documentScroll struct {
	scrollPosition
	drawingIn ui.Element
	paintY    float32
}

func (s *documentScroll) Y() float32 {
	if s.drawingIn.Valid() {
		return s.paintY
	}
	return s.scrollPosition.Y()
}
