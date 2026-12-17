package essays

import "github.com/egoist/mygo/ui"

type uiBindings struct {
	text    map[string]*ui.Signal[string]
	boolean map[string]*ui.Signal[bool]
	number  map[string]*ui.Signal[float64]
	width   map[string]*ui.Signal[float32]
}

func (a *app) ensureUIState() {
	if a.settingsOpen == nil {
		a.settingsOpen = ui.NewSignal(false)
	}
	if a.deleteNoteOpen == nil {
		a.deleteNoteOpen = ui.NewSignal(false)
	}
	if a.reloadNoteOpen == nil {
		a.reloadNoteOpen = ui.NewSignal(false)
	}
	if a.labelsOpen == nil {
		a.labelsOpen = ui.NewSignal(false)
	}
	if a.notebookOpen == nil {
		a.notebookOpen = ui.NewSignal(false)
	}
	if a.helpOpen == nil {
		a.helpOpen = ui.NewSignal(false)
	}
	if a.revision == nil {
		a.revision = ui.NewSignal(uint64(0))
	}
	if a.notesRevision == nil {
		a.notesRevision = ui.NewSignal(uint64(0))
	}
	if a.saveRevision == nil {
		a.saveRevision = ui.NewSignal(uint64(0))
	}
}

func (a *app) bindings() *uiBindings {
	if a.uiBindings == nil {
		a.uiBindings = &uiBindings{
			text:    make(map[string]*ui.Signal[string]),
			boolean: make(map[string]*ui.Signal[bool]),
			number:  make(map[string]*ui.Signal[float64]),
			width:   make(map[string]*ui.Signal[float32]),
		}
	}
	return a.uiBindings
}

func (a *app) textSignal(key string, value *string) *ui.Signal[string] {
	b := a.bindings()
	s := b.text[key]
	if s == nil {
		s = ui.NewSignal(*value).OwnedWrite()
		b.text[key] = s
	} else if s.Peek() != *value {
		s.Set(*value)
	}
	return s
}

func (a *app) boolSignal(key string, value *bool) *ui.Signal[bool] {
	b := a.bindings()
	s := b.boolean[key]
	if s == nil {
		s = ui.NewSignal(*value).OwnedWrite()
		b.boolean[key] = s
	} else if s.Peek() != *value {
		s.Set(*value)
	}
	return s
}

func (a *app) numberSignal(key string, value *float64) *ui.Signal[float64] {
	b := a.bindings()
	s := b.number[key]
	if s == nil {
		s = ui.NewSignal(*value).OwnedWrite()
		b.number[key] = s
	} else if s.Peek() != *value {
		s.Set(*value)
	}
	return s
}

func (a *app) widthSignal(key string, value *float32) *ui.Signal[float32] {
	b := a.bindings()
	s := b.width[key]
	if s == nil {
		s = ui.NewSignal(*value).OwnedWrite()
		b.width[key] = s
	} else if s.Peek() != *value {
		s.Set(*value)
	}
	return s
}

func (a *app) textField(key string, value *string) *ui.TextInputElement {
	s := a.textSignal(key, value)
	return ui.TextInput(s).OnChange(a.afterChange(func() { *value = s.Peek() }))
}

func (a *app) textFieldBase(key string, value *string) *ui.TextInputElement {
	s := a.textSignal(key, value)
	return ui.TextInputBase(s).OnChange(a.afterChange(func() { *value = s.Peek() }))
}

func (a *app) checkboxField(key string, value *bool, label string) ui.Element {
	s := a.boolSignal(key, value)
	return ui.Checkbox(s, label).OnChange(a.afterChange(func() { *value = s.Peek() }))
}

func (a *app) numberField(key string, value *float64, lo, hi, step float64) ui.Element {
	s := a.numberSignal(key, value)
	return ui.NumberInput(s, lo, hi, step).OnChange(a.afterChange(func() { *value = s.Peek() }))
}

func (a *app) selectField(key string, value *string, options []string) ui.Element {
	s := a.textSignal(key, value)
	return ui.Select(s, options).OnChange(a.afterChange(func() { *value = s.Peek() }))
}

func (a *app) splitSignal(key string, value *float32) *ui.Signal[float32] {
	return a.widthSignal(key, value)
}

func (a *app) afterChange(fn func()) func() {
	return func() {
		if fn != nil {
			fn()
		}
		if a.revision != nil {
			a.revision.Set(a.revision.Peek() + 1)
		}
	}
}
