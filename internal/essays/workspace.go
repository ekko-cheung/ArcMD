package essays

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ciao1019/ArcMD/internal/editor"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) workspace(c *ui.Context, p *workspacePalette, width float32) {
	a.persistLayout(c)
	a.bindings()
	sidebarSignal := a.splitSignal("sidebar-width", &a.settings.SidebarWidth)
	listSignal := a.splitSignal("list-width", &a.settings.ListWidth)
	ui.Watch(sidebarSignal.Get, func(value, _ float32) {
		if value != a.settings.SidebarWidth {
			a.settings.SidebarWidth = value
			a.afterChange(nil)()
		}
	})
	ui.Watch(listSignal.Get, func(value, _ float32) {
		if value != a.settings.ListWidth {
			a.settings.ListWidth = value
			a.afterChange(nil)()
		}
	})
	if s := a.uiBindings.width["sidebar-width"]; s != nil {
		a.settings.SidebarWidth = s.Peek()
	}
	if s := a.uiBindings.width["list-width"]; s != nil {
		a.settings.ListWidth = s.Peek()
	}
	const gap = float32(4)
	sidebar := min(max(a.settings.SidebarWidth, 150), 420, max(150, width-480-2*gap))
	list := min(max(a.settings.ListWidth, 180), 500, max(180, width-sidebar-300-2*gap))
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Split(sidebarSignal, func() {
			a.workspaceSidebar(ui.Current(), p)
		}, func() {
			ui.Split(listSignal, func() {
				a.workspaceList(ui.Current(), p)
			}, func() {
				a.workspaceEditor(ui.Current(), p, max(300, width-sidebar-list-2*gap))
			}).Gap(gap).Reset(320).Limits(ui.SplitLimits{FirstMin: 180, FirstMax: 500, SecondMin: 300}).
				Style(style.Width(style.Fill), style.Height(style.Fill))
		}).Gap(gap).Reset(218).Limits(ui.SplitLimits{FirstMin: 150, FirstMax: 420, SecondMin: 481}).
			Style(style.Grow(1), style.MinHeight(0))
		ui.DynamicOn(a.saveRevision.Get, func(uint64) { a.workspaceMessage(ui.Current(), p) })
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
		c.After(remaining, func() { a.saveWorkspaceLayout() })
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
			a.afterChange(nil)()
		}
	}
}

func (a *app) newNotebookModal(parent string) {
	a.notebookEdit = notebookDraft{parent: parent}
	a.notebookOpen.Set(true)
}

func (a *app) workspaceSidebar(c *ui.Context, p *workspacePalette) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.MinHeight(0)).Style(style.Background(p.sidebar)).Children(func() {
		ui.Row().Style(style.Align(style.Center)).Style(style.Padding(10, 12, 2, 16)).Children(func() {
			sectionLabel(c, "NOTEBOOKS", p)
			iconButton(ui.Current(), "plus", "New notebook", p.secondary, p).
				OnClick(a.afterChange(func() { a.newNotebookModal("") }))
		})
		if a.sidebarScroll == nil {
			a.sidebarScroll = ui.NewScrollState()
		}
		ui.Box().Style(style.Grow(1), style.MinHeight(0), style.Position(style.Relative)).Children(func() {
			ui.ScrollView().TrackScroll(a.sidebarScroll).Style(style.Height(style.Fill), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.PaddingX(8)).Style(style.Gap(2)).Children(func() {
					a.workspaceNotebook(ui.Current(), notebook{name: "All notes"}, 0, false, p)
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
							a.workspaceNotebook(ui.Current(), n, depth, len(children[n.id]) > 0, p)
							if !a.collapsed[n.id] {
								draw(n.id, depth+1)
							}
						}
					}
					draw("", 0)
					a.workspaceFilters(ui.Current(), p)
				})
			})
			if a.sidebarScroll.Y() < a.sidebarScroll.MaxY() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0), style.Height(12), ui.GradientFill(ui.LinearGradient{From: p.sidebar.Alpha(0), To: p.sidebar, Angle: 180})).IgnoreInput(true).AccessHidden(true)
			}
		})
		ui.Row().Style(style.Padding(4, 8)).Style(style.Gap(6)).Style(style.Align(style.Center)).Children(func() {
			label := "Sync now"
			if a.syncing {
				label = "Syncing…"
			}
			iconButton(ui.Current(), "refresh-cw", label, p.secondary, p).Disabled(!a.settings.Sync.Enabled || a.syncing).OnClick(a.afterChange(a.startSync))
			status := a.syncStatus
			if status == "" {
				status = label
				if !a.settings.Sync.Enabled {
					status = "Sync disabled"
				}
			}
			ui.Text(status).Style(style.Grow(1), style.MinWidth(0), style.MaxLines(2), style.FontSize(11), style.TextColor(p.theme.TextMuted))
		})
		ui.Row().Style(style.Align(style.Center)).Style(style.Padding(8)).Style(style.Gap(4)).Style(style.BorderColor(p.theme.Border)).Style(style.BorderWidth(1, 0, 0, 0)).Children(func() {
			settings := ghost(ui.Current(), "Settings", false, p).Style(style.Height(30)).Style(style.Grow(1)).Style(style.PaddingX(8)).Style(style.Justify(style.Start))
			settings.OnClick(a.afterChange(a.openSettings)).Children(func() {
				ui.Row().Style(style.Align(style.Center)).Style(style.Gap(8)).Children(func() {
					workspaceIcon(ui.Current(), "settings", p.secondary, 14)
					ui.Text("Settings…").Style(style.TextColor(p.secondary))
				})
			})
			iconButton(ui.Current(), "circle-question-mark", "Keyboard shortcuts", p.secondary, p).
				OnClick(a.afterChange(func() { a.helpOpen.Set(true) }))
		})
	})
}

func sectionLabel(c *ui.Context, title string, p *workspacePalette) {
	ui.Text(title).Style(style.Grow(1)).Style(style.FontSize(11)).Style(style.LetterSpacing(.7)).Style(style.FontWeight(600)).Style(style.TextColor(p.theme.TextMuted))
}

type notebookDrag string

func (a *app) workspaceNotebook(c *ui.Context, n notebook, depth int, hasChildren bool, p *workspacePalette) {
	selected := n.id == a.activeNotebook
	row := ui.Row().Group().Style(style.Height(33), style.Align(style.Center), style.Gap(4), style.Padding(0, 4, 0, float32(min(depth, 12))*12), style.Radius(6))
	if selected {
		row.Style(style.Background(p.tint))
	} else {
		row.Style(style.Hover(style.Background(p.theme.SurfaceHover)))
	}
	if n.id != "" {
		row.Drag(notebookDrag(n.id))
		row.OnDrop(func(dragged notebookDrag, at ui.Point) {
			if string(dragged) == n.id {
				return
			}
			_, y, ok := row.WindowToLocal(at.X, at.Y)
			if ok {
				a.dropNotebook(string(dragged), n, y)
			}
		})
	}
	row.Children(func() {
		if depth > 0 {
			ui.Box().Style(style.Position(style.Absolute), style.Left(float32(min(depth, 12))*12-6), style.Top(0), style.Bottom(0), style.Width(1), style.Background(p.theme.Border)).AccessHidden(true)
		}
		if hasChildren {
			icon, label := "chevron-down", "Collapse notebook"
			if a.collapsed[n.id] {
				icon, label = "chevron-right", "Expand notebook"
			}
			iconButton(ui.Current(), icon, label, p.theme.TextMuted, p).Style(style.Size(24, 24)).OnClick(a.afterChange(func() {
				if a.collapsed == nil {
					a.collapsed = make(map[string]bool)
				}
				a.collapsed[n.id] = !a.collapsed[n.id]
			}))
		} else {
			ui.Box().Style(style.Width(24)).Style(style.Shrink(0))
		}
		selectNotebook := func() {
			if a.activeNotebook != n.id && a.leaveNote() {
				a.activeNotebook, a.openNote, a.editor = n.id, note{}, nil
				a.reloadNotes()
			}
		}
		icon := resolvedIcon(n.icon.String, "book")
		if n.id == "" {
			icon = "layers"
		}
		marker, color := p.theme.TextMuted, p.secondary
		if selected {
			marker, color = p.ring, p.theme.Text
		}
		ui.ButtonBase().Label(n.name).Style(style.Grow(1), style.MinWidth(0), style.Height(32), style.Background(style.Transparent)).
			OnClick(a.afterChange(selectNotebook)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Gap(8), style.PaddingX(4)).Children(func() {
				workspaceIcon(ui.Current(), icon, marker, 16)
				ui.Text(n.name).Style(style.MaxLines(1), style.MinWidth(0), style.TextColor(color))
			})
		})
		if n.id != "" {
			menu := iconButton(ui.Current(), "ellipsis", "Actions for "+n.name, p.theme.TextMuted, p).
				Tooltip("Notebook actions").Style(style.Opacity(0), style.GroupHover(style.Opacity(1)), style.GroupFocusWithin(style.Opacity(1)))
			menu.PopoverMenuButton(func(m *ui.Menu) {
				m.Item("New sub-notebook…").OnClick(a.afterChange(func() { a.newNotebookModal(n.id) }))
				m.Item("Edit…").OnClick(a.afterChange(func() {
					a.notebookEdit = notebookDraft{id: n.id, name: n.name, parent: n.parent.String, icon: n.icon.String}
					a.notebookOpen.Set(true)
				}))
				m.Submenu("Move", func(move *ui.Menu) { a.notebookMoveMenu(move, n) })
				m.Separator()
				m.Item("Delete…").Danger().OnClick(a.afterChange(func() {
					a.notebookEdit = notebookDraft{id: n.id, name: n.name, deleteOpen: ui.NewSignal(true)}
				}))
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
	if at > 0 {
		m.Item("Move up").OnClick(a.afterChange(func() { a.reorderNotebook(n.id, n.parent.String, at-1) }))
	}
	if at >= 0 && at+1 < len(siblings) {
		m.Item("Move down").OnClick(a.afterChange(func() { a.reorderNotebook(n.id, n.parent.String, at+1) }))
	}
	if n.parent.Valid {
		m.Item("Move to top level").OnClick(a.afterChange(func() { a.reorderNotebook(n.id, "", len(a.notebooks)) }))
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
		if valid {
			m.Item("Move into " + target.name).OnClick(a.afterChange(func() { a.reorderNotebook(n.id, target.id, len(a.notebooks)) }))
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

func labelColor(l label, p *workspacePalette, tag bool) style.Color {
	if len(l.color) != 7 || l.color[0] != '#' {
		return p.theme.TextMuted
	}
	if _, err := strconv.ParseUint(l.color[1:], 16, 24); err != nil {
		return p.theme.TextMuted
	}
	color := style.Hex(l.color)
	minLight, maxLight := .32, .48
	if p.theme.Dark {
		minLight, maxLight = .52, .64
	}
	if tag {
		minLight, maxLight = .18, .30
		if p.theme.Dark {
			minLight, maxLight = .76, .86
		}
	}
	return toneMetadata(color, minLight, maxLight)
}

func (a *app) workspaceFilters(c *ui.Context, p *workspacePalette) {
	draw := func(key, heading, icon string, items []label) {
		section := ui.Current()
		ui.Column().Style(style.PaddingTop(12)).Style(style.Gap(2)).Children(func() {
			ui.Row().Style(style.PaddingX(8)).Style(style.Align(style.Center)).Children(func() {
				sectionLabel(section, heading, p)
				if key == "status" && a.hasFilters() {
					ghost(ui.Current(), "Clear filters", false, p).Style(style.PaddingX(5)).Children(func() {
						ui.Text("Clear").Style(style.FontSize(11)).Style(style.TextColor(p.ring))
					}).OnClick(a.afterChange(func() { a.filter = noteFilter{}; a.reloadNotes() }))
				}
				manage := "Manage tags"
				if key == "status" {
					manage = "Manage statuses"
				}
				iconButton(ui.Current(), "sliders-vertical", manage, p.theme.TextMuted, p).
					OnClick(a.afterChange(func() {
						a.labelEdit, a.tagTarget = labelDraft{}, ""
						a.labelScope = key
						a.labelsOpen.Set(true)
					}))
			})
			for _, item := range items {
				rowIcon, selected := icon, slices.Contains(a.filter.tags, item.id)
				if key == "status" {
					rowIcon, selected = statusIcon(item), slices.Contains(a.filter.statuses, item.id)
				}
				filterRow(ui.Current(), item.name, rowIcon, labelColor(item, p, key == "tag"), strconv.Itoa(item.noteCount), selected, p, a.afterChange(func() {
					if key == "status" {
						a.filter.statuses = toggleValue(a.filter.statuses, item.id, !selected)
					} else {
						a.filter.tags = toggleValue(a.filter.tags, item.id, !selected)
					}
					a.reloadNotes()
				}))
			}
			if key == "status" {
				filterRow(ui.Current(), "No status", "circle", p.theme.TextMuted, strconv.Itoa(a.noStatusCount), a.filter.noStatus, p,
					a.afterChange(func() { a.filter.noStatus = !a.filter.noStatus; a.reloadNotes() }))
			} else if len(items) == 0 {
				ui.Text("No tags yet.").Style(style.PaddingX(8)).Style(style.FontSize(11)).Style(style.TextColor(p.theme.TextMuted))
			}
		})
	}
	draw("status", "STATUS", "", a.statuses)
	draw("tag", "TAGS", "tag", a.tags)
}

func filterRow(c *ui.Context, name, icon string, color style.Color, count string, selected bool, p *workspacePalette, click func()) {
	ghost(c, name, selected, p).Style(style.Height(31)).Style(style.PaddingX(8)).OnClick(click).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.Align(style.Center)).Style(style.Gap(8)).Children(func() {
			ui.Box().Style(style.Width(16)).Style(style.Shrink(0)).Style(style.Align(style.Center)).Children(func() {
				if icon != "" {
					workspaceIcon(c, icon, color, 15)
				}
			})
			ui.Text(name).Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.MaxLines(1)).Style(style.TextColor(p.secondary))
			if count != "" {
				ui.Text(count).Style(style.FontSize(12)).Style(style.TextColor(p.theme.TextMuted))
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
	readNotes := func() []noteSummary {
		a.notesRevision.Get()
		return a.notes
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.MinHeight(0)).Style(style.Background(p.list)).Focusable().
		OnShortcut(0, ui.KeyUp, a.afterChange(func() { a.stepWorkspaceNote(-1) })).
		OnShortcut(0, ui.KeyDown, a.afterChange(func() { a.stepWorkspaceNote(1) })).Children(func() {
		ui.Row().Style(style.Padding(10, 12, 8, 16)).Style(style.Gap(6)).Style(style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.MaxLines(1)).Style(style.FontSize(15)).Style(style.FontWeight(600))
			ui.Box().Style(style.Radius(12)).Style(style.Padding(2, 8)).Style(style.Background(p.theme.SurfaceHover)).Children(func() {
				ui.Text(func() string { return strconv.Itoa(len(readNotes())) }).Style(style.FontSize(11)).Style(style.TextColor(p.theme.TextMuted))
			})
			iconButton(ui.Current(), "file-plus", "New note", p.ring, p).Style(style.Size(30, 30), style.Background(p.tint)).OnClick(a.afterChange(a.addNote))
		})
		ui.Column().Style(style.Padding(0, 12, 8, 12)).Style(style.Gap(8)).Style(style.BorderColor(p.theme.Border)).Style(style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.Height(34)).Style(style.Radius(8)).Style(style.BorderWidth(1), style.BorderColor(p.theme.Border)).
				Style(style.Align(style.Center), style.PaddingX(8), style.Gap(4), style.Background(p.search)).Children(func() {
				workspaceIcon(ui.Current(), "search", p.theme.TextMuted, 14)
				field := a.textFieldBase("search", &a.search).Label("Search notes").Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Height(32)).OnChange(a.afterChange(func() {
					a.search = a.uiBindings.text["search"].Peek()
					a.reloadNotes()
				}))
				if a.focusSearch {
					field.Focus()
					a.focusSearch = false
				}
				if a.search == "" {
					ui.Text("⌘/Ctrl F").Style(style.FontSize(10), style.TextColor(p.theme.TextMuted), style.Shrink(0))
				}
				if a.search != "" {
					iconButton(ui.Current(), "x", "Clear search", p.theme.TextMuted, p).
						OnClick(a.afterChange(func() { a.search = ""; a.reloadNotes() }))
				}
			})
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				filter := ghost(ui.Current(), "Filters", a.hasFilters(), p).Style(style.Height(25), style.PaddingX(6))
				filter.Children(func() { ui.Text("Filters").Style(style.FontSize(11), style.TextColor(p.secondary)) })
				filter.PopoverMenuButton(func(m *ui.Menu) {
					m.Submenu("Status", func(sub *ui.Menu) {
						sub.Item("No status").Checked(a.filter.noStatus).OnClick(a.afterChange(func() { a.filter.noStatus = !a.filter.noStatus; a.reloadNotes() }))
						for _, item := range a.statuses {
							item := item
							selected := slices.Contains(a.filter.statuses, item.id)
							sub.Item(item.name).Checked(selected).OnClick(a.afterChange(func() { a.filter.statuses = toggleValue(a.filter.statuses, item.id, !selected); a.reloadNotes() }))
						}
					})
					m.Submenu("Tags", func(sub *ui.Menu) {
						for _, item := range a.tags {
							item := item
							selected := slices.Contains(a.filter.tags, item.id)
							sub.Item(item.name).Checked(selected).OnClick(a.afterChange(func() { a.filter.tags = toggleValue(a.filter.tags, item.id, !selected); a.reloadNotes() }))
						}
					})
					m.Item("Clear filters").OnClick(a.afterChange(func() { a.filter = noteFilter{}; a.reloadNotes() }))
				})
				options := ghost(ui.Current(), "List options", false, p).Style(style.Height(25), style.PaddingX(6))
				options.Children(func() { ui.Text("Sort & view").Style(style.FontSize(11), style.TextColor(p.secondary)) })
				options.PopoverMenuButton(func(m *ui.Menu) {
					for _, opt := range []struct{ name, value string }{{"Recently updated", ""}, {"Oldest updated", "oldest"}, {"Title", "title"}} {
						opt := opt
						m.Item(opt.name).Checked(a.settings.NoteSort == opt.value).OnClick(a.afterChange(func() { a.settings.NoteSort = opt.value; a.saveListOptions(); a.reloadNotes() }))
					}
					m.Separator()
					m.Item("Compact cards").Checked(a.settings.CompactNotes).OnClick(a.afterChange(func() { a.settings.CompactNotes = !a.settings.CompactNotes; a.saveListOptions() }))
				})
			})
			if a.activeNotebook != "" {
				a.checkboxField("include-sub-notebooks", &a.settings.IncludeDescendants, "Include sub-notebooks").Style(style.FontSize(12)).OnChange(a.afterChange(func() {
					a.settings.IncludeDescendants = a.uiBindings.boolean["include-sub-notebooks"].Peek()
					a.reloadNotes()
					if a.profile != "" {
						a.viewError = writeSettings(a.profile, a.settings)
					}
				}))
			}
		})
		ui.DynamicOn(func() bool { return len(readNotes()) == 0 }, func(empty bool) {
			if empty {
				message, icon := "No notes yet.", "file-text"
				if a.search != "" || a.hasFilters() {
					message, icon = "No notes match the current search or filters.", "search"
				}
				ui.Column().Style(style.Padding(40, 16)).Style(style.Gap(12)).Style(style.Align(style.Center)).Children(func() {
					workspaceIcon(ui.Current(), icon, p.theme.TextMuted, 28)
					ui.Text(message).Style(style.TextColor(p.theme.TextMuted)).Style(style.TextAlign(style.Center)).Style(style.FontSize(13))
				})
				return
			}
			bottom := float32(4)
			if a.settings.CompactNotes {
				bottom = 1
			}
			list := ui.List(readNotes, func(n noteSummary) string { return n.id }, func(n noteSummary, row ui.ListRow) {
				ui.Column().Style(style.Padding(0, 8, bottom, 8), style.PaddingTop(func() float32 {
					if row.Index() == 0 {
						return 6
					}
					return 0
				})).Children(func() {
					a.workspaceNoteCard(ui.Current(), n, p)
				})
			})
			list.Style(style.Grow(1)).Style(style.MinHeight(0))
			if a.scrollNoteID != "" {
				index := slices.IndexFunc(a.notes, func(n noteSummary) bool { return n.id == a.scrollNoteID })
				if index >= 0 {
					list.ScrollTo(index, style.Center)
				}
				a.scrollNoteID = ""
			}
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
	a.scrollNoteID = a.notes[next].id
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
	vertical := float32(10)
	if a.settings.CompactNotes {
		vertical = 5
	}
	card := ghost(c, title, selected, p).Style(style.Padding(vertical, 12), style.Radius(8)).OnClick(a.afterChange(func() { a.selectNote(n.id) }))
	total := n.completedTasks + n.incompleteTasks
	if total > 0 {
		card.Description(fmt.Sprintf("%d completed, %d incomplete", n.completedTasks, n.incompleteTasks))
	}
	card.Children(func() {
		if selected {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(6), style.Bottom(6), style.Width(3), style.Radius(2), style.Background(p.ring)).AccessHidden(true)
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4), style.Align(style.Stretch)).Children(func() {
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				status := a.noteStatus(n.status)
				if status.id != "" {
					workspaceIcon(ui.Current(), statusIcon(status), labelColor(status, p, false), 15)
				}
				ui.Text(title).Style(style.Grow(1), style.MinWidth(0), style.FontSize(14), style.FontWeight(600), style.MaxLines(1))
				if n.pinned {
					workspaceIcon(ui.Current(), "pin", p.ring, 12)
				}
				menu := iconButton(ui.Current(), "ellipsis", "Actions for note "+title, p.theme.TextMuted, p).Style(style.Size(23, 23))
				menu.PopoverMenuButton(func(m *ui.Menu) {
					label := "Pin note"
					if n.pinned {
						label = "Unpin note"
					}
					m.Item(label).OnClick(a.afterChange(func() { a.pinWorkspaceNote(n) }))
					m.Item("Delete note…").Danger().OnClick(a.afterChange(func() { a.deleteNoteID = n.id; a.deleteNoteOpen.Set(true) }))
				})
			})
			ui.Text(n.snippet).Style(style.FontSize(13), style.TextColor(p.secondary), style.MaxLines(1))
			ui.Row().Style(style.Height(22), style.Gap(6), style.Align(style.Center), style.Overflow(style.Clip)).Children(func() {
				ui.Text(noteDate(time.UnixMilli(n.updatedAt), time.Now())).Style(style.FontSize(11), style.TextColor(p.theme.TextMuted), style.Shrink(0))
				if total > 0 {
					metadataSeparator(p)
					ui.Text(fmt.Sprintf("%d/%d", n.completedTasks, total)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.theme.Success), style.Shrink(0)).Tooltip(fmt.Sprintf("%d completed, %d incomplete", n.completedTasks, n.incompleteTasks))
				}
				path := a.notebookPath(n.notebook)
				if path != "" {
					metadataSeparator(p)
					ui.Text(path).Style(style.FontSize(11), style.TextColor(p.theme.TextMuted), style.MinWidth(0), style.MaxLines(1)).Tooltip(path)
				}
				if slices.ContainsFunc(a.tags, func(item label) bool { return slices.Contains(n.tags, item.id) }) {
					metadataSeparator(p)
				}
				a.workspaceTags(c, n.tags, p)
			})
		})
	})
}

func metadataSeparator(p *workspacePalette) {
	ui.Text("·").Style(style.FontSize(11), style.TextColor(p.theme.TextMuted), style.Shrink(0)).AccessHidden(true)
}

func notePreview(source string) string {
	for _, leaf := range editor.ImportMarkdown(source).Leaves() {
		text := strings.Join(strings.Fields(leaf.Block.VisibleText()), " ")
		if text == "" {
			continue
		}
		if leaf.Block.Kind == "task" {
			if leaf.Block.Checked {
				return "☑ " + text
			}
			return "☐ " + text
		}
		return text
	}
	return "No content"
}

func noteDate(when, now time.Time) string {
	when = when.In(now.Location())
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := time.Date(when.Year(), when.Month(), when.Day(), 0, 0, 0, 0, now.Location())
	if day.Equal(today) {
		return "Today"
	}
	if day.Equal(today.AddDate(0, 0, -1)) {
		return "Yesterday"
	}
	if when.Year() == now.Year() {
		return when.Format("Jan 2")
	}
	return when.Format("Jan 2, 2006")
}

func (a *app) notebookPath(id string) string {
	var parts []string
	seen := make(map[string]bool)
	for id != "" && !seen[id] {
		seen[id] = true
		found := false
		for _, n := range a.notebooks {
			if n.id == id {
				parts = append(parts, n.name)
				id = n.parent.String
				found = true
				break
			}
		}
		if !found {
			break
		}
	}
	slices.Reverse(parts)
	return strings.Join(parts, " / ")
}

func (a *app) saveListOptions() {
	if a.profile != "" {
		a.viewError = writeSettings(a.profile, a.settings)
	}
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
			ui.Box().Style(style.Height(20)).Style(style.MaxWidth(120)).Style(style.PaddingX(6)).Style(style.Radius(10)).Style(style.Align(style.Center), style.Justify(style.Center)).Style(style.Background(color.Alpha(.15))).Children(func() {
				ui.Text(item.name).Style(style.FontSize(11)).Style(style.TextColor(color)).Style(style.MaxLines(1), style.TextAlign(style.Center))
			})
		}
	}
}

func (a *app) workspaceEditor(c *ui.Context, p *workspacePalette, width float32) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.MinWidth(0)).Style(style.MinHeight(0)).Style(style.Background(p.theme.Background)).Children(func() {
		if a.editor == nil {
			a.workspaceEmpty(ui.Current(), p)
			return
		}
		// Read the committed version after the editor has finished the input event.
		checkSave := ui.OnFrame(func(ui.Frame) bool {
			a.scheduleAutosave(c)
			return false
		})
		ui.Column().Style(style.Padding(12, 16, 8, 16)).Style(style.Gap(8)).Style(style.BorderColor(p.theme.Border)).Style(style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Row().Style(style.MinHeight(40)).Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
				value := a.textSignal("note-title", &a.title)
				title := ui.TextInputBase(value).OnChange(func() {
					a.title = value.Peek()
					a.scheduleAutosave(c)
				}).Placeholder("Untitled note").OnSubmit(func() { a.save() }).Label("Note title").
					Style(style.Grow(1), style.MinWidth(0), style.Height(40), style.PaddingX(4), style.FontSize(24), style.FontWeight(style.Bold))
				if a.focusTitle {
					title.Focus()
					a.focusTitle = false
				}
				ghost(ui.Current(), "Save now", false, p).Style(style.Height(30)).Style(style.PaddingX(8)).Style(style.Shrink(0)).
					Tooltip("Save now").OnClick(func() { a.save() }).Children(func() {
					ui.DynamicOn(a.saveRevision.Get, func(uint64) {
						state, color := "Saved", p.theme.TextMuted
						switch {
						case a.saveError != nil:
							state, color = "Save failed", p.theme.Danger
						case a.pendingImages[a.openNote.id] > 0:
							state = "Saving image…"
						case a.cancelAutosave != nil:
							state = "Editing…"
						}
						ui.Text(state).Style(style.FontSize(12)).Style(style.TextColor(color))
					})
				})
			})
			ui.Row().Style(style.Gap(8)).Style(style.Align(style.Center)).Style(style.Wrap(true)).Children(func() {
				a.workspaceStatusMenu(ui.Current(), p)
				a.workspaceTags(ui.Current(), a.openNote.tags, p)
				a.workspaceTagMenu(ui.Current(), p)
			})
		})
		editor.View(a.editor, editor.Options{
			Width: width, Theme: &p.theme, FontFamily: a.settings.Markdown.FontFamily,
			FontSize: min(max(a.settings.Markdown.FontSize, 12), 32), FullWidth: true,
			CompactMargins: true, PageTopInset: 8,
			NoAutoPair:       !a.settings.AutoCloseBrackets,
			OnDocumentChange: checkSave.Start,
			LoadImage:        a.image, PasteImage: a.pasteImage, Attach: a.attachImages, DropFiles: a.importImagesAt,
		}).Style(style.Grow(1)).Style(style.MinHeight(0))
	})
}

func (a *app) workspaceEmpty(c *ui.Context, p *workspacePalette) {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Style(style.Align(style.Center), style.Justify(style.Center)).Style(style.Padding(16)).Style(style.Gap(12)).Children(func() {
		workspaceIcon(ui.Current(), "file-text", p.theme.Text.Alpha(.30), 32)
		message, button := "Select a note", "New note"
		action := a.addNote
		switch {
		case len(a.notebooks) == 0:
			message, button = "Create your first notebook", "New notebook…"
			action = func() { a.newNotebookModal("") }
		case a.activeNotebook != "" && len(a.notes) == 0:
			message, button = "Start a note", "New note"
		}
		ui.Text(message).Style(style.TextColor(p.theme.TextMuted)).Style(style.FontSize(14))
		if button != "" {
			ui.PrimaryButton(button).OnClick(a.afterChange(action))
		}
		ui.Text("Cmd/Ctrl+N  New note · Cmd/Ctrl+F  Find notes").Style(style.FontSize(11), style.TextColor(p.theme.TextMuted), style.TextAlign(style.Center))
	})
}

func (a *app) workspaceStatusMenu(c *ui.Context, p *workspacePalette) {
	status := a.noteStatus(a.openNote.status.String)
	name := status.name
	if name == "" {
		name = "No status"
	}
	button := ghost(c, name, false, p).Style(style.Height(27)).Style(style.PaddingX(8)).Style(style.Background(p.theme.SurfaceHover))
	button.Children(func() {
		ui.Row().Style(style.Align(style.Center)).Style(style.Gap(8)).Children(func() {
			if status.id != "" {
				workspaceIcon(ui.Current(), statusIcon(status), labelColor(status, p, false), 15)
			}
			ui.Text(name).Style(style.FontSize(12)).Style(style.MaxLines(1))
			workspaceIcon(ui.Current(), "chevron-down", p.theme.TextMuted, 12)
		})
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		m.Item("No status").Checked(status.id == "").OnClick(a.afterChange(func() { a.setWorkspaceNoteMetadata("", a.openNote.tags) }))
		for _, item := range a.statuses {
			item := item
			m.Item(item.name).Checked(status.id == item.id).OnClick(a.afterChange(func() { a.setWorkspaceNoteMetadata(item.id, a.openNote.tags) }))
		}
	})
}

func (a *app) workspaceTagMenu(c *ui.Context, p *workspacePalette) {
	button := ghost(c, "Add tag…", false, p).Style(style.Height(27)).Style(style.PaddingX(6))
	button.Children(func() {
		ui.Row().Style(style.Align(style.Center)).Style(style.Gap(6)).Children(func() {
			workspaceIcon(ui.Current(), "tag", p.theme.TextMuted, 14)
			ui.Text("Add tag…").Style(style.FontSize(12)).Style(style.TextColor(p.theme.TextMuted))
		})
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, item := range a.tags {
			selected := slices.Contains(a.openNote.tags, item.id)
			item := item
			m.Item(item.name).Checked(selected).OnClick(a.afterChange(func() {
				tags := toggleValue(slices.Clone(a.openNote.tags), item.id, !selected)
				a.setWorkspaceNoteMetadata(a.openNote.status.String, tags)
			}))
		}
		if len(a.tags) > 0 {
			m.Separator()
		}
		m.Item("New tag…").OnClick(a.afterChange(func() {
			a.labelScope = "tag"
			a.labelsOpen.Set(true)
			a.tagTarget = a.openNote.id
			a.labelEdit = labelDraft{kind: "tag", label: label{color: "#64748b"}}
		}))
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
	ui.Row().Style(style.Padding(4, 12)).Style(style.Gap(8)).Style(style.Align(style.Center)).Style(style.BorderColor(p.theme.Border)).Style(style.BorderWidth(1, 0, 0, 0)).Children(func() {
		if err := errors.Join(a.viewError, a.saveError); err != nil {
			ui.Text(err.Error()).Style(style.FontSize(13)).Style(style.TextColor(p.theme.Danger)).Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.MaxLines(2))
		}
		if errors.Is(a.saveError, errNoteConflict) {
			ui.Button("Copy draft").OnClick(a.afterChange(func() {
				body := editor.ExportMarkdownWithLineEnding(a.editor.Committed(), a.lineEnding)
				ui.Current().WriteClipboard(a.title + "\n\n" + body)
			}))
			ui.Button("Reload note").OnClick(a.afterChange(func() { a.reloadNoteOpen.Set(true) }))
		}
		if a.viewError != nil {
			ui.Button("Dismiss").OnClick(a.afterChange(func() { a.viewError = nil }))
		}
		if a.updateStatus != "" {
			a.updateControls(ui.Current())
		}
	})
}
