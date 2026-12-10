package essays

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

type label struct {
	id, name, color, icon string
	noteCount             int
}

type labelDraft struct {
	label
	kind  string
	error error
}

type notebookDraft struct {
	id, name, parent, icon string
	error                  error
	deleteOpen             *ui.Signal[bool]
}

func (s *store) labels(kind string) ([]label, error) {
	query := `SELECT t.id, t.name, t.color, '', (SELECT COUNT(*) FROM note_tag nt JOIN note n ON n.id = nt.note_id
		WHERE nt.tag_id = t.id AND n.deleted_at IS NULL) FROM tag t ORDER BY lower(t.name)`
	if kind == "status" {
		query = `SELECT s.id, s.name, s.color, COALESCE(s.icon, ''), (SELECT COUNT(*) FROM note n
			WHERE n.status_id = s.id AND n.deleted_at IS NULL) FROM status s ORDER BY s.sort_order, lower(s.name)`
	}
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []label
	for rows.Next() {
		var item label
		if err := rows.Scan(&item.id, &item.name, &item.color, &item.icon, &item.noteCount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *store) saveLabel(d labelDraft) error {
	d.name = strings.TrimSpace(d.name)
	if d.name == "" {
		return errors.New("enter a name")
	}
	if len(d.color) != 7 || d.color[0] != '#' || strings.ContainsFunc(d.color[1:], func(c rune) bool {
		return !strings.ContainsRune("0123456789abcdefABCDEF", c)
	}) {
		return errors.New("enter a color in #rrggbb format")
	}
	table := "tag"
	if d.kind == "status" {
		table = "status"
	}
	var taken bool
	if err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM "+table+" WHERE lower(name) = lower(?) AND id != ?)",
		d.name, d.id).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return errors.New("that name already exists")
	}
	if d.id != "" {
		if d.kind == "status" {
			_, err := s.db.Exec("UPDATE status SET name = ?, color = ?, icon = NULLIF(?, '') WHERE id = ?", d.name, d.color, d.icon, d.id)
			return err
		}
		_, err := s.db.Exec("UPDATE tag SET name = ?, color = ? WHERE id = ?", d.name, d.color, d.id)
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if d.kind == "status" {
		_, err = s.db.Exec(`INSERT INTO status(id, name, color, icon, sort_order)
			SELECT ?, ?, ?, NULLIF(?, ''), COALESCE(MAX(sort_order) + 1, 0) FROM status`, id.String(), d.name, d.color, d.icon)
	} else {
		_, err = s.db.Exec("INSERT INTO tag(id, name, color) VALUES(?, ?, ?)", id.String(), d.name, d.color)
	}
	return err
}

func (s *store) deleteLabel(d labelDraft) error {
	if d.kind == "status" {
		_, err := s.db.Exec("DELETE FROM status WHERE id = ?", d.id)
		return err
	}
	_, err := s.db.Exec("DELETE FROM tag WHERE id = ?", d.id)
	return err
}

func (s *store) updateNotebook(d notebookDraft) error {
	d.name = strings.TrimSpace(d.name)
	if d.name == "" {
		return errors.New("enter a notebook name")
	}
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if d.parent != "" {
		var allowed bool
		if err := tx.QueryRow(`WITH RECURSIVE subtree(id) AS (SELECT ? UNION SELECT n.id
			FROM notebook n JOIN subtree p ON n.parent_id = p.id)
			SELECT EXISTS(SELECT 1 FROM notebook WHERE id = ? AND deleted_at IS NULL AND id NOT IN subtree)`,
			d.id, d.parent).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return errors.New("select a parent outside this notebook")
		}
	}
	_, err = tx.Exec(`UPDATE notebook SET name = ?, icon = NULLIF(?, ''), updated_at = ?,
		sort_order = CASE WHEN parent_id IS NULLIF(?, '') THEN sort_order ELSE
			(SELECT COALESCE(MAX(n.sort_order) + 1, 0) FROM notebook AS n WHERE n.parent_id IS NULLIF(?, '') AND n.deleted_at IS NULL)
		END, parent_id = NULLIF(?, '') WHERE id = ? AND deleted_at IS NULL`,
		d.name, d.icon, time.Now().UnixMilli(), d.parent, d.parent, d.parent, d.id)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) deleteNotebook(id string) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	const subtree = `WITH RECURSIVE subtree(id) AS (SELECT ? UNION SELECT n.id
		FROM notebook n JOIN subtree p ON n.parent_id = p.id) `
	if _, err := tx.Exec(subtree+"UPDATE note SET deleted_at = ? WHERE deleted_at IS NULL AND notebook_id IN subtree", id, now); err != nil {
		return err
	}
	if _, err := tx.Exec(subtree+"UPDATE notebook SET deleted_at = ? WHERE deleted_at IS NULL AND id IN subtree", id, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *store) moveNotebook(id, parent string, index int) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if parent != "" {
		var allowed bool
		if err := tx.QueryRow(`WITH RECURSIVE subtree(id) AS (SELECT ? UNION SELECT n.id
			FROM notebook n JOIN subtree p ON n.parent_id = p.id)
			SELECT EXISTS(SELECT 1 FROM notebook WHERE id = ? AND deleted_at IS NULL AND id NOT IN subtree)`,
			id, parent).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return errors.New("select a parent outside this notebook")
		}
	}
	rows, err := tx.Query(`SELECT id FROM notebook WHERE parent_id IS NULLIF(?, '')
		AND deleted_at IS NULL AND id != ? ORDER BY sort_order, created_at`, parent, id)
	if err != nil {
		return err
	}
	var siblings []string
	for rows.Next() {
		var sibling string
		if err := rows.Scan(&sibling); err != nil {
			_ = rows.Close()
			return err
		}
		siblings = append(siblings, sibling)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	updated, err := tx.Exec("UPDATE notebook SET parent_id = NULLIF(?, ''), updated_at = ? WHERE id = ? AND deleted_at IS NULL",
		parent, time.Now().UnixMilli(), id)
	if err != nil {
		return err
	}
	if count, err := updated.RowsAffected(); err != nil || count != 1 {
		if err != nil {
			return err
		}
		return errors.New("the notebook no longer exists")
	}
	siblings = slices.Insert(siblings, min(max(index, 0), len(siblings)), id)
	for i, sibling := range siblings {
		if _, err := tx.Exec("UPDATE notebook SET sort_order = ? WHERE id = ? AND sort_order != ?", i, sibling, i); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func toggleValue(values []string, id string, selected bool) []string {
	index := slices.Index(values, id)
	if selected && index < 0 {
		return append(values, id)
	}
	if !selected && index >= 0 {
		return slices.Delete(values, index, index+1)
	}
	return values
}

func optionButton(c *ui.Context, name string, selected bool, fn func()) {
	choice := ui.Button(name).OnClick(fn)
	if selected {
		choice.Style(style.Background(ui.Untrack(c.Theme).Accent.Alpha(0.18)))
	}
}

func (a *app) labelsModal(c *ui.Context) {
	ui.Dialog(a.labelsOpen, func(_ ui.Element) {
		d := &a.labelEdit
		ui.Column().Style(style.Width(420)).Style(style.Padding(18)).Style(style.Gap(10)).Children(func() {
			title := "Manage tags"
			if a.labelScope == "status" {
				title = "Manage statuses"
			}
			ui.Text(title).Style(style.FontSize(19), style.FontWeight(style.Bold))
			ui.ScrollView().Style(style.MaxHeight(210)).Children(func() {
				for _, kind := range []string{a.labelScope} {
					items := a.tags
					if kind == "status" {
						items = a.statuses
					}
					ui.Button("New " + kind).OnClick(a.afterChange(func() {
						*d = labelDraft{kind: kind, label: label{color: "#888888"}}
					}))
					for _, item := range items {
						optionButton(ui.Current(), item.name, item.id == d.id, a.afterChange(func() { *d = labelDraft{kind: kind, label: item} }))
					}
				}
			})
			if d.kind != "" {
				a.textField("label-name", &d.name).Placeholder("Name")
				a.textField("label-color", &d.color).Placeholder("#rrggbb")
				if d.kind == "status" {
					workspaceIconPicker(ui.Current(), &d.icon, "flag", ui.Untrack(func() *workspacePalette { return a.workspacePalette(c) }))
				}
				if d.error != nil {
					ui.Text(d.error.Error())
				}
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.PrimaryButton("Save " + d.kind).OnClick(a.afterChange(func() {
						if !a.save() {
							d.error = a.saveError
							return
						}
						d.error = a.store.saveLabel(*d)
						if d.error == nil {
							name := strings.TrimSpace(d.name)
							*d = labelDraft{}
							a.refreshNoteDetails()
							if a.tagTarget != "" && a.tagTarget == a.openNote.id {
								for _, item := range a.tags {
									if item.name == name {
										tags := toggleValue(slices.Clone(a.openNote.tags), item.id, true)
										a.setWorkspaceNoteMetadata(a.openNote.status.String, tags)
										break
									}
								}
								a.tagTarget = ""
								a.labelsOpen.Set(false)
							}
						}
					}))
					if d.id != "" {
						ui.Button("Delete " + d.kind).OnClick(a.afterChange(func() {
							if !a.save() {
								d.error = a.saveError
								return
							}
							d.error = a.store.deleteLabel(*d)
							if d.error == nil {
								a.filter.tags = toggleValue(a.filter.tags, d.id, false)
								a.filter.statuses = toggleValue(a.filter.statuses, d.id, false)
								*d = labelDraft{}
								a.refreshNoteDetails()
							}
						}))
					}
				})
			}
		})
	})
}

func (a *app) refreshNoteDetails() {
	a.reload()
	if a.editor != nil {
		item, err := a.store.note(a.openNote.id)
		if err == nil && item.title == a.openNote.title && item.body == a.openNote.body {
			a.openNote = item
		}
	}
}

func (a *app) notebookModal(c *ui.Context) {
	d := &a.notebookEdit
	ui.Dialog(a.notebookOpen, func(_ ui.Element) {
		ui.Column().Style(style.Width(400)).Style(style.Padding(18)).Style(style.Gap(9)).Children(func() {
			title := "New notebook"
			if d.id != "" {
				title = "Edit notebook"
			} else if d.parent != "" {
				title = "New sub-notebook"
			}
			ui.Text(title).Style(style.FontSize(19), style.FontWeight(style.Bold))
			settingsField(ui.Current(), "Name", func() {
				a.textField("notebook-name", &d.name).OnSubmit(a.afterChange(a.applyNotebook)).Label("Name").Style(style.Grow(1)).Style(style.MinWidth(0))
			})
			settingsField(ui.Current(), "Icon", func() {
				workspaceIconPicker(ui.Current(), &d.icon, "book", ui.Untrack(func() *workspacePalette { return a.workspacePalette(c) }))
			})
			if d.error != nil {
				ui.Text(d.error.Error())
			}
			ui.Row().Style(style.Gap(8)).Style(style.Justify(style.End)).Children(func() {
				ui.Button("Cancel").OnClick(a.afterChange(func() { a.notebookOpen.Set(false) }))
				ui.PrimaryButton("Save").OnClick(a.afterChange(a.applyNotebook))
			})
		})
	})
	if d.deleteOpen == nil {
		d.deleteOpen = ui.NewSignal(false)
	}
	ui.AlertDialog(d.deleteOpen, "Delete notebook?", "The notebook, nested notebooks, and their notes will be deleted.",
		ui.AlertButton{Label: "Cancel"}, ui.AlertButton{Label: "Delete", Destructive: true, OnClick: a.afterChange(func() {
			if !a.leaveNote() {
				return
			}
			d.error = a.store.deleteNotebook(d.id)
			if d.error == nil {
				a.notebookOpen.Set(false)
				a.activeNotebook = ""
				a.reload()
				a.reopenAfterDeletion()
			}
		})})
}

func (a *app) applyNotebook() {
	d := &a.notebookEdit
	creating := d.id == ""
	if creating {
		d.id, d.error = a.store.insertNotebook(d.name, d.parent, d.icon)
		if d.error != nil {
			d.id = ""
		}
	} else {
		d.error = a.store.updateNotebook(*d)
	}
	if d.error == nil {
		if creating && a.leaveNote() {
			delete(a.collapsed, d.parent)
			a.activeNotebook, a.openNote, a.editor = d.id, note{}, nil
		}
		a.notebookOpen.Set(false)
		a.reload()
	}
}

func (a *app) confirmDeleteNote(c *ui.Context) {
	ui.AlertDialog(a.deleteNoteOpen, "Delete note?", "This note will be deleted.",
		ui.AlertButton{Label: "Cancel"}, ui.AlertButton{Label: "Delete", Destructive: true, OnClick: a.afterChange(func() {
			if a.save() {
				a.viewError = a.store.deleteNote(a.deleteNoteID)
				if a.viewError == nil {
					a.reloadNotes()
					a.reopenAfterDeletion()
				}
			}
		})})
}

func (a *app) reopenAfterDeletion() {
	if a.editor == nil {
		return
	}
	if _, err := a.store.note(a.openNote.id); err != nil {
		a.editor, a.openNote = nil, note{}
	}
}
