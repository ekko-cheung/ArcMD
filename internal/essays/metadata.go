package essays

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
)

type label struct {
	id, name, color, icon string
}

type labelDraft struct {
	label
	kind  string
	error error
}

type noteDetails struct {
	status, notebook string
	tags             []string
	pinned           bool
	error            error
}

type notebookDraft struct {
	id, name, parent, icon string
	error                  error
	deleteOpen             bool
}

func (s *store) labels(kind string) ([]label, error) {
	query := "SELECT id, name, color, '' FROM tag ORDER BY lower(name)"
	if kind == "status" {
		query = "SELECT id, name, color, COALESCE(icon, '') FROM status ORDER BY sort_order, lower(name)"
	}
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []label
	for rows.Next() {
		var item label
		if err := rows.Scan(&item.id, &item.name, &item.color, &item.icon); err != nil {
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

func (a *app) openDetails() {
	a.details = noteDetails{status: a.openNote.status.String, notebook: a.openNote.notebook,
		tags: slices.Clone(a.openNote.tags), pinned: a.openNote.pinned}
	a.detailsOpen = true
}

func optionButton(c *ui.Context, name string, selected bool, fn func()) {
	choice := ui.Button(c, name).OnClick(fn)
	if selected {
		choice.Background(c.Theme().Accent.Alpha(0.18))
	}
}

func (a *app) detailsModal(c *ui.Context) {
	ui.Modal(c, &a.detailsOpen, func() {
		d := &a.details
		ui.Column(c).Width(420).Padding(18).Gap(10).Children(func() {
			ui.Text(c, "Note details").FontSize(19).Bold()
			ui.Checkbox(c.Key("pinned"), &d.pinned, "Pinned")
			ui.Scroll(c.Key("fields")).MaxHeight(380).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "Notebook").Bold()
					for _, item := range a.notebooks {
						optionButton(c.Key("notebook:"+item.id), item.name, d.notebook == item.id, func() { d.notebook = item.id })
					}
					ui.Text(c, "Status").Bold()
					optionButton(c.Key("no-status"), "No status", d.status == "", func() { d.status = "" })
					for _, item := range a.statuses {
						optionButton(c.Key("status:"+item.id), item.name, d.status == item.id, func() { d.status = item.id })
					}
					if len(a.tags) > 0 {
						ui.Text(c, "Tags").Bold()
					}
					for _, item := range a.tags {
						selected := slices.Contains(d.tags, item.id)
						ui.Checkbox(c.Key("tag:"+item.id), &selected, item.name).
							OnChange(func() { d.tags = toggleValue(d.tags, item.id, selected) })
					}
				})
			})
			if d.error != nil {
				ui.Text(c, d.error.Error())
			}
			ui.PrimaryButton(c.Key("save"), "Save details").OnClick(func() {
				if !a.save() {
					d.error = a.saveError
					return
				}
				item, err := a.store.updateNoteDetails(a.openNote, d.status, d.notebook, d.pinned, d.tags)
				d.error = err
				if err == nil {
					a.openNote = item
					a.detailsOpen = false
					a.reloadNotes()
				}
			})
		})
	})
}

func (a *app) filtersModal(c *ui.Context) {
	ui.Modal(c, &a.filtersOpen, func() {
		ui.Column(c).Width(380).Padding(18).Gap(10).Children(func() {
			ui.Text(c, "Filter notes").FontSize(19).Bold()
			ui.Scroll(c.Key("fields")).MaxHeight(360).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					ui.Text(c, "Any selected status").Bold()
					ui.Checkbox(c.Key("no-status"), &a.filter.noStatus, "No status").OnChange(a.reloadNotes)
					for _, item := range a.statuses {
						selected := slices.Contains(a.filter.statuses, item.id)
						ui.Checkbox(c.Key("status:"+item.id), &selected, item.name).OnChange(func() {
							a.filter.statuses = toggleValue(a.filter.statuses, item.id, selected)
							a.reloadNotes()
						})
					}
					if len(a.tags) > 0 {
						ui.Text(c, "All selected tags").Bold()
					}
					for _, item := range a.tags {
						selected := slices.Contains(a.filter.tags, item.id)
						ui.Checkbox(c.Key("tag:"+item.id), &selected, item.name).OnChange(func() {
							a.filter.tags = toggleValue(a.filter.tags, item.id, selected)
							a.reloadNotes()
						})
					}
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Button(c.Key("reset"), "Clear filters").OnClick(func() { a.filter = noteFilter{}; a.reloadNotes() })
				ui.PrimaryButton(c.Key("done"), "Done").OnClick(func() { a.filtersOpen = false })
			})
		})
	})
}

func (a *app) labelsModal(c *ui.Context) {
	ui.Modal(c, &a.labelsOpen, func() {
		d := &a.labelEdit
		ui.Column(c).Width(420).Padding(18).Gap(10).Children(func() {
			ui.Text(c, "Tags and statuses").FontSize(19).Bold()
			ui.Scroll(c.Key("labels")).MaxHeight(210).Children(func() {
				for _, kind := range []string{"tag", "status"} {
					items := a.tags
					if kind == "status" {
						items = a.statuses
					}
					ui.Button(c.Key("new:"+kind), "New "+kind).OnClick(func() {
						*d = labelDraft{kind: kind, label: label{color: "#888888"}}
					})
					for _, item := range items {
						optionButton(c.Key(item.id), item.name, item.id == d.id, func() { *d = labelDraft{kind: kind, label: item} })
					}
				}
			})
			if d.kind != "" {
				ui.TextInput(c.Key("name"), &d.name).Placeholder("Name")
				ui.TextInput(c.Key("color"), &d.color).Placeholder("#rrggbb")
				if d.kind == "status" {
					ui.TextInput(c.Key("icon"), &d.icon).Placeholder("Icon")
				}
				if d.error != nil {
					ui.Text(c, d.error.Error())
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.PrimaryButton(c.Key("save"), "Save "+d.kind).OnClick(func() {
						if !a.save() {
							d.error = a.saveError
							return
						}
						d.error = a.store.saveLabel(*d)
						if d.error == nil {
							*d = labelDraft{}
							a.refreshNoteDetails()
						}
					})
					if d.id != "" {
						ui.Button(c.Key("delete"), "Delete "+d.kind).OnClick(func() {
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
						})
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

func (a *app) openNotebook() {
	for _, item := range a.notebooks {
		if item.id == a.activeNotebook {
			a.notebookEdit = notebookDraft{id: item.id, name: item.name, parent: item.parent.String, icon: item.icon.String}
			a.notebookOpen = true
			break
		}
	}
}

func (a *app) notebookModal(c *ui.Context) {
	d := &a.notebookEdit
	ui.Modal(c, &a.notebookOpen, func() {
		ui.Column(c).Width(400).Padding(18).Gap(9).Children(func() {
			title := "New notebook"
			if d.id != "" {
				title = "Edit notebook"
			}
			ui.Text(c, title).FontSize(19).Bold()
			ui.TextInput(c.Key("name"), &d.name).Placeholder("Name").OnSubmit(a.applyNotebook)
			ui.TextInput(c.Key("icon"), &d.icon).Placeholder("Icon")
			ui.Text(c, "Parent").Bold()
			ui.Scroll(c.Key("parents")).MaxHeight(190).Children(func() {
				optionButton(c.Key("root"), "Top level", d.parent == "", func() { d.parent = "" })
				for _, item := range a.notebooks {
					if item.id != d.id {
						optionButton(c.Key(item.id), item.name, d.parent == item.id, func() { d.parent = item.id })
					}
				}
			})
			if d.error != nil {
				ui.Text(c, d.error.Error())
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.PrimaryButton(c.Key("save"), "Save notebook").OnClick(a.applyNotebook)
				if d.id != "" {
					ui.Button(c.Key("delete"), "Delete notebook").OnClick(func() { d.deleteOpen = true })
				}
			})
		})
	})
	if ui.AlertDialog(c.Key("confirm"), &d.deleteOpen, "Delete notebook?",
		"The notebook, nested notebooks, and their notes will be deleted.", "Cancel", "Delete") == 1 && a.save() {
		d.error = a.store.deleteNotebook(d.id)
		if d.error == nil {
			a.notebookOpen = false
			a.activeNotebook = ""
			a.reload()
			a.reopenAfterDeletion()
		}
	}
}

func (a *app) applyNotebook() {
	d := &a.notebookEdit
	if d.id == "" {
		d.id, d.error = a.store.insertNotebook(d.name, d.parent, d.icon)
		if d.error != nil {
			d.id = ""
		}
	} else {
		d.error = a.store.updateNotebook(*d)
	}
	if d.error == nil {
		a.activeNotebook = d.id
		a.notebookOpen = false
		a.reload()
	}
}

func (a *app) confirmDeleteNote(c *ui.Context) {
	if ui.AlertDialog(c, &a.deleteNoteOpen, "Delete note?", "This note will be deleted.", "Cancel", "Delete") != 1 {
		return
	}
	if a.save() {
		a.viewError = a.store.deleteNote(a.openNote.id)
		if a.viewError == nil {
			a.reloadNotes()
			a.reopenAfterDeletion()
		}
	}
}

func (a *app) reopenAfterDeletion() {
	if a.editor == nil {
		return
	}
	if _, err := a.store.note(a.openNote.id); err != nil {
		a.editor, a.openNote = nil, note{}
		if len(a.notes) > 0 {
			a.selectNote(a.notes[0].id)
		}
	}
}
