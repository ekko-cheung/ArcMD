package editor

import "github.com/egoist/mygo/ui"

// Reader state can also be changed by the host's menus and navigation history.
// Mounted views select the fields they need from this notification.
type viewUpdates struct{ revision *ui.Signal[uint64] }

func (r *viewUpdates) observe() uint64 {
	if r.revision == nil {
		r.revision = ui.NewSignal(uint64(0))
	}
	return r.revision.Get()
}

func (r *viewUpdates) changed() {
	if r.revision != nil {
		r.revision.Set(r.revision.Peek() + 1)
	}
}
