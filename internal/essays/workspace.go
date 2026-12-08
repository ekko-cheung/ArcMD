package essays

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/ui"
)

func (a *app) workspace(c *ui.Context, p *workspacePalette) {
	a.persistLayout(c)
	width, _ := c.Size()
	const gap = float32(1)
	sidebar := min(max(a.settings.SidebarWidth, 150), 420, max(150, width-480-2*gap))
	list := min(max(a.settings.ListWidth, 180), 500, max(180, width-sidebar-300-2*gap))
	ui.Column(c).Fill().Children(func() {
		ui.Split(c.Key("sidebar-split"), &a.settings.SidebarWidth, func() {
			a.workspaceSidebar(c.Key("notebooks"), p)
		}, func() {
			ui.Split(c.Key("list-split"), &a.settings.ListWidth, func() {
				a.workspaceList(c.Key("notes"), p)
			}, func() {
				a.workspaceEditor(c.Key("editor"), p, max(300, width-sidebar-list-2*gap))
			}).Fill().SplitGap(gap).SplitReset(260).
				SplitLimits(ui.SplitLimits{FirstMin: 180, FirstMax: 500, SecondMin: 300})
		}).Grow(1).MinHeight(0).SplitGap(gap).SplitReset(218).
			SplitLimits(ui.SplitLimits{FirstMin: 150, FirstMax: 420, SecondMin: 481})
		a.workspaceMessage(c.Key("message"), p)
	})
}

func (a *app) persistLayout(c *ui.Context) {
	sidebar, list := a.settings.SidebarWidth, a.settings.ListWidth
	if a.lastSidebarWidth != 0 && (sidebar != a.lastSidebarWidth || list != a.lastListWidth) {
		a.layoutSaveAt = c.Now().Add(350 * time.Millisecond)
	}
	a.lastSidebarWidth, a.lastListWidth = sidebar, list
	if a.layoutSaveAt.IsZero() {
		return
	}
	if remaining := a.layoutSaveAt.Sub(c.Now()); remaining > 0 {
		c.After(remaining)
		return
	}
	a.saveWorkspaceLayout()
}

func (a *app) saveWorkspaceLayout() {
	if a.layoutSaveAt.IsZero() {
		return
	}
	a.layoutSaveAt = time.Time{}
	if a.profile != "" {
		if err := writeSettings(a.profile, a.settings); err != nil {
			a.viewError = err
		}
	}
}

func (a *app) newNotebookModal(parent string) {
	a.notebookEdit = notebookDraft{parent: parent}
	a.notebookOpen = true
}

func (a *app) workspaceSidebar(c *ui.Context, p *workspacePalette) {
	ui.Column(c).Fill().MinHeight(0).Background(p.sidebar).Children(func() {
		ui.Row(c.Key("notebook-heading")).AlignItems(ui.Center).Padding(10, 12, 2, 16).Children(func() {
			sectionLabel(c, "NOTEBOOKS", p)
			iconButton(c.Key("new-notebook"), "plus", "New notebook", p.secondary, p).
				OnClick(func() { a.newNotebookModal("") })
		})
		ui.Scroll(c.Key("navigation")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).PaddingX(8).Gap(2).Children(func() {
				a.workspaceNotebook(c.Key("all"), notebook{name: "All notes"}, 0, false, p)
				children := make(map[string][]notebook)
				known := make(map[string]bool)
				for _, n := range a.notebooks {
					known[n.id] = true
				}
				for _, n := range a.notebooks {
					parent := n.parent.String
					if !known[parent] {
						parent = ""
					}
					children[parent] = append(children[parent], n)
				}
				var draw func(string, int)
				draw = func(parent string, depth int) {
					for _, n := range children[parent] {
						a.workspaceNotebook(c.Key(n.id), n, depth, len(children[n.id]) > 0, p)
						if !a.collapsed[n.id] {
							draw(n.id, depth+1)
						}
					}
				}
				draw("", 0)
				a.workspaceFilters(c.Key("filters"), p)
			})
		})
		ui.Column(c.Key("sync")).Padding(8).Gap(4).Children(func() {
			label := "Sync now"
			if a.syncing {
				label = "Syncing"
			}
			ui.Button(c.Key("sync-now"), label).Height(33).Radius(6).Border(1, p.theme.Border).
				Background(p.sidebar).TextColor(p.secondary).
				Disabled(!a.settings.Sync.Enabled || a.syncing).Tooltip("Sync notes with Cloudflare D1").OnClick(a.startSync)
			if a.syncStatus != "" {
				ui.Text(c, a.syncStatus).FontSize(11).TextColor(p.theme.TextMuted).TextAlign(ui.Center).MaxLines(3)
			}
		})
		ui.Row(c.Key("footer")).AlignItems(ui.Center).Padding(8).Gap(4).
			BorderColor(p.theme.Border).BorderWidth(1, 0, 0, 0).Children(func() {
			settings := ghost(c.Key("settings"), "Settings", false, p).Height(30).Grow(1).PaddingX(8).Justify(ui.Start)
			settings.OnClick(a.openSettings).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					workspaceIcon(c.Key("settings-icon"), "settings", p.secondary, 14)
					ui.Text(c, "Settings…").TextColor(p.secondary)
				})
			})
			iconButton(c.Key("help"), "circle-question-mark", "Keyboard shortcuts", p.secondary, p).
				OnClick(func() { a.helpOpen = true })
		})
	})
}

func sectionLabel(c *ui.Context, title string, p *workspacePalette) {
	ui.Text(c, title).Grow(1).FontSize(11).LetterSpacing(.7).FontWeight(600).TextColor(p.theme.TextMuted)
}

type notebookDrag string

func (a *app) workspaceNotebook(c *ui.Context, n notebook, depth int, hasChildren bool, p *workspacePalette) {
	selected := n.id == a.activeNotebook
	row := ui.Row(c).Height(33).AlignItems(ui.Center).Gap(4).Padding(0, 4, 0, float32(min(depth, 12))*12).Radius(6)
	if selected {
		row.Background(p.tint)
	} else if row.Hovered() {
		row.Background(p.theme.SurfaceHover)
	}
	if n.id != "" {
		row.Drag(notebookDrag(n.id))
		if dragged, over := ui.DragOver[notebookDrag](row); over && string(dragged) != n.id {
			_, y, _ := row.PointerPosition()
			switch {
			case y < 8:
				row.BorderColor(p.ring).BorderWidth(1, 0, 0, 0)
			case y > 25:
				row.BorderColor(p.ring).BorderWidth(0, 0, 1, 0)
			default:
				row.Background(p.tint)
			}
		}
	}
	if dragged, ok := ui.Drop[notebookDrag](row); ok && string(dragged) != n.id {
		_, y, _ := row.PointerPosition()
		a.dropNotebook(string(dragged), n, y)
	}
	row.Children(func() {
		if hasChildren {
			icon, label := "chevron-down", "Collapse notebook"
			if a.collapsed[n.id] {
				icon, label = "chevron-right", "Expand notebook"
			}
			iconButton(c.Key("collapse"), icon, label, p.theme.TextMuted, p).Width(20).OnClick(func() {
				if a.collapsed == nil {
					a.collapsed = make(map[string]bool)
				}
				a.collapsed[n.id] = !a.collapsed[n.id]
			})
		} else {
			ui.Box(c.Key("indent")).Width(20).Shrink(0)
		}
		icon := resolvedIcon(n.icon.String, "book")
		if n.id == "" {
			icon = "layers"
		}
		marker, color := p.theme.TextMuted, p.secondary
		if selected {
			marker, color = p.ring, p.theme.Text
		}
		button := ui.ButtonBase(c.Key("select")).Label(n.name).Grow(1).MinWidth(0).Height(32).Background(ui.Transparent)
		button.OnClick(func() {
			if a.activeNotebook != n.id && a.leaveNote() {
				a.activeNotebook, a.openNote, a.editor = n.id, note{}, nil
				a.reloadNotes()
			}
		})
		button.Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).PaddingX(4).Children(func() {
				workspaceIcon(c.Key("notebook-icon"), icon, marker, 16)
				ui.Text(c, n.name).MaxLines(1).MinWidth(0).TextColor(color)
			})
		})
		if n.id != "" {
			menu := iconButton(c.Key("menu"), "ellipsis", "Actions for "+n.name, p.theme.TextMuted, p).
				Tooltip("Notebook actions")
			if !row.Hovered() && !row.FocusWithin() {
				menu.Opacity(0)
			}
			menu.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item("New sub-notebook…").Chosen() {
					a.newNotebookModal(n.id)
				}
				if m.Item("Edit…").Chosen() {
					a.notebookEdit = notebookDraft{id: n.id, name: n.name, parent: n.parent.String, icon: n.icon.String}
					a.notebookOpen = true
				}
				m.Submenu("Move", func(move *ui.Menu) { a.notebookMoveMenu(move, n) })
				m.Separator()
				if m.Item("Delete…").Danger().Chosen() {
					a.notebookEdit = notebookDraft{id: n.id, name: n.name, deleteOpen: true}
				}
			})
		}
	})
}

func (a *app) notebookMoveMenu(m *ui.Menu, n notebook) {
	var siblings []notebook
	parents := make(map[string]string, len(a.notebooks))
	for _, item := range a.notebooks {
		parents[item.id] = item.parent.String
		if item.parent == n.parent {
			siblings = append(siblings, item)
		}
	}
	at := slices.IndexFunc(siblings, func(item notebook) bool { return item.id == n.id })
	if at > 0 && m.Item("Move up").Chosen() {
		a.reorderNotebook(n.id, n.parent.String, at-1)
	}
	if at >= 0 && at+1 < len(siblings) && m.Item("Move down").Chosen() {
		a.reorderNotebook(n.id, n.parent.String, at+1)
	}
	if n.parent.Valid && m.Item("Move to top level").Chosen() {
		a.reorderNotebook(n.id, "", len(a.notebooks))
	}
	for _, target := range a.notebooks {
		if target.id == n.parent.String {
			continue
		}
		valid := true
		for id, depth := target.id, 0; id != ""; id, depth = parents[id], depth+1 {
			if id == n.id || depth >= len(parents) {
				valid = false
				break
			}
		}
		if valid && m.Item("Move into "+target.name).Chosen() {
			a.reorderNotebook(n.id, target.id, len(a.notebooks))
		}
	}
}

func (a *app) dropNotebook(id string, target notebook, y float32) {
	parent, index := target.id, len(a.notebooks)
	if target.id != "" && (y < 8 || y > 25) {
		parent, index = target.parent.String, 0
		for _, sibling := range a.notebooks {
			if sibling.parent.String != parent || sibling.id == id {
				continue
			}
			if sibling.id == target.id {
				if y > 25 {
					index++
				}
				break
			}
			index++
		}
	}
	a.reorderNotebook(id, parent, index)
}

func (a *app) reorderNotebook(id, parent string, index int) {
	if err := a.store.moveNotebook(id, parent, index); err != nil {
		a.viewError = err
		return
	}
	delete(a.collapsed, parent)
	a.reload()
}

func resolvedIcon(name, fallback string) string {
	name = strings.TrimPrefix(name, "lucide:")
	if workspaceIcons[name] != nil {
		return name
	}
	return fallback
}

func statusIcon(l label) string {
	fallback := "flag"
	switch l.id {
	case "status-active":
		fallback = "play"
	case "status-on-hold":
		fallback = "pause"
	case "status-complete":
		fallback = "check"
	case "status-dropped":
		fallback = "x"
	}
	return resolvedIcon(l.icon, fallback)
}

func labelColor(l label, p *workspacePalette, tag bool) ui.Color {
	if len(l.color) != 7 || l.color[0] != '#' {
		return p.theme.TextMuted
	}
	if _, err := strconv.ParseUint(l.color[1:], 16, 24); err != nil {
		return p.theme.TextMuted
	}
	color := ui.Hex(l.color)
	minLight, maxLight := .32, .48
	if p.theme.Dark {
		minLight, maxLight = .52, .64
	}
	if tag {
		minLight, maxLight = .22, .34
		if p.theme.Dark {
			minLight, maxLight = .70, .80
		}
	}
	return toneMetadata(color, minLight, maxLight)
}

func (a *app) workspaceFilters(c *ui.Context, p *workspacePalette) {
	draw := func(key, heading, icon string, items []label) {
		section := c.Key(key)
		ui.Column(section).PaddingTop(12).Gap(2).Children(func() {
			ui.Row(section.Key("heading")).PaddingX(8).AlignItems(ui.Center).Children(func() {
				sectionLabel(section, heading, p)
				if key == "status" && a.hasFilters() {
					ghost(section.Key("clear"), "Clear filters", false, p).PaddingX(5).Children(func() {
						ui.Text(section, "Clear").FontSize(11).TextColor(p.ring)
					}).OnClick(func() { a.filter = noteFilter{}; a.reloadNotes() })
				}
				manage := "Manage tags"
				if key == "status" {
					manage = "Manage statuses"
				}
				iconButton(section.Key("manage"), "sliders-vertical", manage, p.theme.TextMuted, p).
					OnClick(func() {
						a.labelEdit, a.tagTarget = labelDraft{}, ""
						a.labelScope, a.labelsOpen = key, true
					})
			})
			for _, item := range items {
				rowIcon, selected := icon, slices.Contains(a.filter.tags, item.id)
				if key == "status" {
					rowIcon, selected = statusIcon(item), slices.Contains(a.filter.statuses, item.id)
				}
				filterRow(section.Key(item.id), item.name, rowIcon, labelColor(item, p, key == "tag"), strconv.Itoa(item.noteCount), selected, p, func() {
					if key == "status" {
						a.filter.statuses = toggleValue(a.filter.statuses, item.id, !selected)
					} else {
						a.filter.tags = toggleValue(a.filter.tags, item.id, !selected)
					}
					a.reloadNotes()
				})
			}
			if key == "status" {
				filterRow(section.Key("none"), "No status", "", p.theme.TextMuted, "", a.filter.noStatus, p,
					func() { a.filter.noStatus = !a.filter.noStatus; a.reloadNotes() })
			} else if len(items) == 0 {
				ui.Text(section, "No tags yet.").PaddingX(8).FontSize(11).TextColor(p.theme.TextMuted)
			}
		})
	}
	draw("status", "STATUS", "", a.statuses)
	draw("tag", "TAGS", "tag", a.tags)
}

func filterRow(c *ui.Context, name, icon string, color ui.Color, count string, selected bool, p *workspacePalette, click func()) {
	ghost(c, name, selected, p).Height(31).PaddingX(8).OnClick(click).Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c.Key("marker")).Width(16).Shrink(0).Center().Children(func() {
				if icon != "" {
					workspaceIcon(c, icon, color, 15)
				}
			})
			ui.Text(c, name).Grow(1).MinWidth(0).MaxLines(1).TextColor(p.secondary)
			if count != "" {
				ui.Text(c, count).FontSize(12).TextColor(p.theme.TextMuted)
			}
		})
	})
}

func (a *app) hasFilters() bool {
	return len(a.filter.statuses) != 0 || a.filter.noStatus || len(a.filter.tags) != 0
}

func (a *app) notebookName(id string) string {
	for _, n := range a.notebooks {
		if n.id == id {
			return n.name
		}
	}
	return ""
}

func (a *app) workspaceList(c *ui.Context, p *workspacePalette) {
	title := a.notebookName(a.activeNotebook)
	if title == "" {
		title = "All notes"
	}
	ui.Column(c).Fill().MinHeight(0).Background(p.list).Focusable().
		OnShortcut(0, ui.KeyUp, func() { a.stepWorkspaceNote(-1) }).
		OnShortcut(0, ui.KeyDown, func() { a.stepWorkspaceNote(1) }).Children(func() {
		ui.Row(c.Key("list-heading")).Padding(10, 12, 8, 16).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).Grow(1).MinWidth(0).MaxLines(1).FontSize(15).FontWeight(600)
			ui.Box(c.Key("count")).Radius(12).Padding(2, 8).Background(p.theme.SurfaceHover).Children(func() {
				ui.Text(c, strconv.Itoa(len(a.notes))).FontSize(11).TextColor(p.theme.TextMuted)
			})
			iconButton(c.Key("new-note"), "file-plus", "New note", p.secondary, p).OnClick(a.addNote)
		})
		ui.Column(c.Key("search-area")).Padding(0, 12, 8, 12).Gap(8).
			BorderColor(p.theme.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Row(c.Key("search-box")).Height(34).Radius(8).Border(1, p.theme.Border).
				AlignItems(ui.Center).PaddingX(8).Gap(4).Background(p.search).Children(func() {
				workspaceIcon(c.Key("search-icon"), "search", p.theme.TextMuted, 14)
				field := ui.TextInputBase(c.Key("search"), &a.search).Label("Search notes").
					Grow(1).MinWidth(0).Height(32).OnChange(a.reloadNotes)
				if a.focusSearch {
					field.Focus()
					a.focusSearch = false
				}
				if a.search != "" {
					iconButton(c.Key("clear-search"), "x", "Clear search", p.theme.TextMuted, p).
						OnClick(func() { a.search = ""; a.reloadNotes() })
				}
			})
			if a.activeNotebook != "" {
				ui.Checkbox(c.Key("include-sub-notebooks"), &a.settings.IncludeDescendants, "Include sub-notebooks").
					FontSize(12).OnChange(func() {
					a.reloadNotes()
					if a.profile != "" {
						a.viewError = writeSettings(a.profile, a.settings)
					}
				})
			}
		})
		if len(a.notes) == 0 {
			message, icon := "No notes yet.", "file-text"
			if a.search != "" || a.hasFilters() {
				message, icon = "No notes match the current search or filters.", "search"
			}
			ui.Column(c.Key("empty-notes")).Padding(40, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				workspaceIcon(c.Key("empty-icon"), icon, p.theme.TextMuted, 28)
				ui.Text(c, message).TextColor(p.theme.TextMuted).TextAlign(ui.Center).FontSize(13)
			})
			return
		}
		notes := a.notes
		ui.List(c.Key("notes-scroll"), &a.noteList, len(notes)).
			ItemKey(func(i int) any { return notes[i].id }).
			Grow(1).MinHeight(0).Rows(func(row ui.ListRow) {
			n := notes[row.Index]
			padding := float32(0)
			if row.Index == 0 {
				padding = 6
			}
			ui.Column(row.Context).Padding(padding, 8, 4, 8).Children(func() {
				a.workspaceNoteCard(row.Context.Key(n.id), n, p)
			})
		})
	})
}

func (a *app) stepWorkspaceNote(direction int) {
	if len(a.notes) == 0 {
		return
	}
	index := slices.IndexFunc(a.notes, func(n noteSummary) bool { return n.id == a.openNote.id })
	next := min(max(index+direction, 0), len(a.notes)-1)
	a.selectNote(a.notes[next].id)
	a.noteList.ScrollIntoView(next)
}

func (a *app) noteStatus(id string) label {
	for _, l := range a.statuses {
		if l.id == id {
			return l
		}
	}
	return label{}
}

func (a *app) workspaceNoteCard(c *ui.Context, n noteSummary, p *workspacePalette) {
	title := strings.TrimSpace(n.title)
	if title == "" {
		title = "Untitled"
	}
	selected := n.id == a.openNote.id
	card := ghost(c, title, selected, p).Padding(12, 14).Radius(8).OnClick(func() { a.selectNote(n.id) })
	taskDescription := ""
	if n.completedTasks+n.incompleteTasks > 0 {
		taskDescription = fmt.Sprintf("%d completed, %d incomplete", n.completedTasks, n.incompleteTasks)
		card.Description(taskDescription)
	}
	card.Children(func() {
		if selected {
			ui.Box(c.Key("selection")).Absolute().Left(0).Top(6).Bottom(6).Width(2).
				Radius(2).Background(p.ring).AccessHidden(true)
		}
		ui.Column(c.Key("content")).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Stretch).Children(func() {
			ui.Row(c.Key("card-title")).Gap(4).AlignItems(ui.Center).Children(func() {
				status := a.noteStatus(n.status)
				if status.id != "" {
					workspaceIcon(c.Key("status"), statusIcon(status), labelColor(status, p, false), 15)
				} else {
					ui.Box(c.Key("no-status")).Width(15).Shrink(0)
				}
				ui.Text(c, title).Grow(1).MinWidth(0).FontSize(14).FontWeight(600).MaxLines(1)
				pinLabel, pinColor := "Pin note", p.theme.TextMuted
				if n.pinned {
					pinLabel, pinColor = "Unpin note", p.ring
				}
				pin := iconButton(c.Key("pin"), "pin", pinLabel, pinColor, p).Size(19, 20).
					OnClick(func() { a.pinWorkspaceNote(n) })
				remove := iconButton(c.Key("delete"), "trash", "Delete note", p.theme.TextMuted, p).Size(19, 20).
					OnClick(func() { a.deleteNoteID, a.deleteNoteOpen = n.id, true })
				if !card.Hovered() && !card.FocusWithin() {
					if !n.pinned {
						pin.Opacity(0)
					}
					remove.Opacity(0)
				}
			})
			snippet := strings.Map(func(r rune) rune {
				if strings.ContainsRune("#>*_`~[]", r) {
					return -1
				}
				return r
			}, n.snippet)
			snippet = strings.Join(strings.Fields(snippet), " ")
			if snippet == "" {
				snippet = "No content"
			}
			ui.Text(c, snippet).FontSize(13).TextColor(p.secondary).MaxLines(2)
			ui.Row(c.Key("card-meta")).Gap(6).AlignItems(ui.Center).ClipX().Children(func() {
				when := time.UnixMilli(n.updatedAt).Local()
				day := "01/02/06"
				if when.Format("2006-01-02") == time.Now().Format("2006-01-02") {
					day = "15:04"
				}
				ui.Text(c, when.Format(day)).FontSize(11).TextColor(p.theme.TextMuted).Shrink(0)
				if taskDescription != "" {
					ui.Row(c.Key("task-counts")).Shrink(0).AlignItems(ui.Center).Gap(6).
						Padding(2, 6).Radius(8).Background(p.theme.SurfaceHover).Tooltip(taskDescription).
						Children(func() {
							workspaceTaskCount(c.Key("completed"), "check", n.completedTasks, p.theme.Success, p.secondary)
							workspaceTaskCount(c.Key("incomplete"), "circle", n.incompleteTasks, p.secondary, p.secondary)
						})
				}
				if n.notebook != a.activeNotebook {
					ui.Text(c, a.notebookName(n.notebook)).FontSize(11).TextColor(p.theme.TextMuted).
						MinWidth(0).MaxLines(1)
				}
			})
			if len(n.tags) > 0 {
				ui.Row(c.Key("card-tags")).Gap(4).ClipX().Children(func() {
					a.workspaceTags(c, n.tags, p)
				})
			}
		})
	})
}

func workspaceTaskCount(c *ui.Context, icon string, count int, iconColor, textColor ui.Color) {
	ui.Row(c).AlignItems(ui.Center).Gap(3).Children(func() {
		workspaceIcon(c.Key("icon"), icon, iconColor, 11)
		ui.Text(c.Key("count"), strconv.Itoa(count)).FontSize(11).FontWeight(600).TextColor(textColor)
	})
}

func (a *app) pinWorkspaceNote(n noteSummary) {
	_, err := a.store.db.Exec("UPDATE note SET pinned = ? WHERE id = ? AND deleted_at IS NULL", !n.pinned, n.id)
	if err != nil {
		a.viewError = err
		return
	}
	if n.id == a.openNote.id {
		a.openNote.pinned = !n.pinned
	}
	a.reloadNotes()
}

func (a *app) workspaceTags(c *ui.Context, tags []string, p *workspacePalette) {
	for _, item := range a.tags {
		if slices.Contains(tags, item.id) {
			color := labelColor(item, p, true)
			ui.Box(c.Key(item.id)).Height(20).MaxWidth(120).PaddingX(6).Radius(10).
				Center().Background(color.Alpha(.15)).Children(func() {
				ui.Text(c, item.name).FontSize(11).TextColor(color).MaxLines(1)
			})
		}
	}
}

func (a *app) workspaceEditor(c *ui.Context, p *workspacePalette, width float32) {
	ui.Column(c).Fill().MinWidth(0).MinHeight(0).Background(p.theme.Background).Children(func() {
		if a.editor == nil {
			a.workspaceEmpty(c.Key("empty"), p)
			return
		}
		key := c.Key(a.openNote.id)
		ui.Column(key.Key("note-heading")).Padding(12, 16, 8, 16).Gap(8).
			BorderColor(p.theme.Border).BorderWidth(0, 0, 1, 0).Children(func() {
			ui.Row(key.Key("note-titlebar")).MinHeight(40).Gap(8).AlignItems(ui.Center).Children(func() {
				title := ui.TextInputBase(key.Key("title"), &a.title).Grow(1).MinWidth(0).Height(40).PaddingX(4).
					Label("Note title").Placeholder("Untitled note").FontSize(24).Bold()
				if a.focusTitle {
					title.Focus()
					a.focusTitle = false
				}
				state, color := "Saved", p.theme.TextMuted
				switch {
				case a.saveError != nil:
					state, color = "Save failed", p.theme.Danger
				case a.pendingImages[a.openNote.id] > 0:
					state = "Saving image…"
				case !a.saveAt.IsZero():
					state = "Editing…"
				}
				ghost(key.Key("save"), "Save now", false, p).Height(30).PaddingX(8).Shrink(0).
					Tooltip("Save now").OnClick(func() { a.save() }).Children(func() {
					ui.Text(key, state).FontSize(12).TextColor(color)
				})
			})
			ui.Row(key.Key("note-metadata")).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				a.workspaceStatusMenu(key.Key("status"), p)
				a.workspaceTags(key.Key("tags"), a.openNote.tags, p)
				a.workspaceTagMenu(key.Key("add-tag"), p)
			})
		})
		editor.View(key.Key("body"), a.editor, editor.Options{
			Width: width, Theme: &p.theme, FontFamily: a.settings.Markdown.FontFamily,
			FontSize: min(max(a.settings.Markdown.FontSize, 12), 32), FullWidth: true,
			CompactMargins: true, PageTopInset: 8,
			NoAutoPair: !a.settings.AutoCloseBrackets,
			LoadImage:  a.image, PasteImage: a.pasteImage, Attach: a.attachImages, DropFiles: a.importImagesAt,
		}).Grow(1).MinHeight(0)
	})
}

func (a *app) workspaceEmpty(c *ui.Context, p *workspacePalette) {
	ui.Column(c).Fill().Center().Padding(16).Gap(12).Children(func() {
		workspaceIcon(c.Key("document"), "file-text", p.theme.Text.Alpha(.30), 32)
		message, button := "Select a note", ""
		action := a.addNote
		switch {
		case len(a.notebooks) == 0:
			message, button = "Create your first notebook", "New notebook…"
			action = func() { a.newNotebookModal("") }
		case a.activeNotebook != "" && len(a.notes) == 0:
			message, button = "Start a note", "New note"
		}
		ui.Text(c, message).TextColor(p.theme.TextMuted).FontSize(14)
		if button != "" {
			ui.PrimaryButton(c.Key("new"), button).OnClick(action)
		}
	})
}

func (a *app) workspaceStatusMenu(c *ui.Context, p *workspacePalette) {
	status := a.noteStatus(a.openNote.status.String)
	name := status.name
	if name == "" {
		name = "No status"
	}
	button := ghost(c, name, false, p).Height(27).PaddingX(8).Background(p.theme.SurfaceHover)
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if status.id != "" {
				workspaceIcon(c.Key("status"), statusIcon(status), labelColor(status, p, false), 15)
			}
			ui.Text(c, name).FontSize(12).MaxLines(1)
			workspaceIcon(c.Key("chevron"), "chevron-down", p.theme.TextMuted, 12)
		})
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("No status").Checked(status.id == "").Chosen() {
			a.setWorkspaceNoteMetadata("", a.openNote.tags)
		}
		for _, item := range a.statuses {
			if m.Item(item.name).Checked(status.id == item.id).Chosen() {
				a.setWorkspaceNoteMetadata(item.id, a.openNote.tags)
			}
		}
	})
}

func (a *app) workspaceTagMenu(c *ui.Context, p *workspacePalette) {
	button := ghost(c, "Add tag…", false, p).Height(27).PaddingX(6)
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			workspaceIcon(c.Key("tag"), "tag", p.theme.TextMuted, 14)
			ui.Text(c, "Add tag…").FontSize(12).TextColor(p.theme.TextMuted)
		})
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, item := range a.tags {
			selected := slices.Contains(a.openNote.tags, item.id)
			if m.Item(item.name).Checked(selected).Chosen() {
				tags := toggleValue(slices.Clone(a.openNote.tags), item.id, !selected)
				a.setWorkspaceNoteMetadata(a.openNote.status.String, tags)
			}
		}
		if len(a.tags) > 0 {
			m.Separator()
		}
		if m.Item("New tag…").Chosen() {
			a.labelScope, a.labelsOpen = "tag", true
			a.tagTarget = a.openNote.id
			a.labelEdit = labelDraft{kind: "tag", label: label{color: "#64748b"}}
		}
	})
}

func (a *app) setWorkspaceNoteMetadata(status string, tags []string) {
	if !a.save() {
		return
	}
	n, err := a.store.updateNoteDetails(a.openNote, status, a.openNote.notebook, a.openNote.pinned, slices.Clone(tags))
	if err != nil {
		a.viewError = err
		return
	}
	a.openNote = n
	a.refreshNoteDetails()
}

func (a *app) workspaceMessage(c *ui.Context, p *workspacePalette) {
	if a.viewError == nil && a.saveError == nil && a.updateStatus == "" {
		return
	}
	ui.Row(c).Padding(4, 12).Gap(8).AlignItems(ui.Center).
		BorderColor(p.theme.Border).BorderWidth(1, 0, 0, 0).Children(func() {
		if err := errors.Join(a.viewError, a.saveError); err != nil {
			ui.Text(c, err.Error()).FontSize(13).TextColor(p.theme.Danger).Grow(1).MinWidth(0).MaxLines(2)
		}
		if errors.Is(a.saveError, errNoteConflict) {
			services := c.Services()
			ui.Button(c.Key("copy-draft"), "Copy draft").OnClick(func() {
				body := editor.ExportMarkdownWithLineEnding(a.editor.Committed(), a.lineEnding)
				services.WriteClipboard(a.title + "\n\n" + body)
			})
			ui.Button(c.Key("reload"), "Reload note").OnClick(func() { a.reloadNoteOpen = true })
		}
		if a.viewError != nil {
			ui.Button(c.Key("dismiss"), "Dismiss").OnClick(func() { a.viewError = nil })
		}
		if a.updateStatus != "" {
			a.updateControls(c.Key("updates"))
		}
	})
}
