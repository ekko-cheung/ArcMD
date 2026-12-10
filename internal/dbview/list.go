package dbview

import (
	"slices"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type listRowDrag struct {
	recordID     string
	fromGroupKey string
}

func listView(
	st *State,
	view database.ViewConfig,
	db *database.Database,
	res *database.QueryResult,
	opts Options,
	pal Palette,
) {
	items := buildTableItems(view, res)
	props := visibleNonTitleProps(db, &view)

	ui.Column().Key("list-area").Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(8, 22, 14, 22)).Children(func() {
		st.ListScroll = ui.List(items, func(it tableItem) string { return it.key }, func(it tableItem, row ui.ListRow) {
			switch it.kind {
			case itemGroupHeader:
				renderListGroupHeader(st, &view, db, res, it.group, opts, pal)
			case itemAddRow:
				renderListAddRow(st, db, it.groupProp, it.groupValue, opts, pal)
			case itemRecord:
				gKey := ""
				var gVal database.Value
				if it.group != nil {
					gKey = it.group.Key
					gVal = it.group.Value
				}
				renderListRecordRow(st, &view, db, res, it.record, props, gKey, gVal, opts, pal)
			}
		}).Style(s.Grow(1), s.MinHeight(0)).MoveAnimation(dbSpringList)
		st.ListScroll.Key("list-rows").TrackScroll(st.ListScrollPosition)
	})
}

func renderListGroupHeader(
	st *State,
	view *database.ViewConfig,
	db *database.Database,
	res *database.QueryResult,
	g *database.RecordGroup,
	opts Options,
	pal Palette,
) {
	if g == nil {
		return
	}
	hdr := ui.Row().Key("lgh:"+g.Key).Style(s.Height(36), s.Padding(4, 8, 2, 8), s.Radius(8), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).Role(ui.RoleButton).Label(g.Label)

	hdr.Style(s.Hover(s.Background(pal.RowHover)))
	if !opts.ReadOnly && view.Group != nil && view.Group.PropertyID != "" {
		hdr.OnDrop(func(d listRowDrag, _ ui.Point) {
			if d.fromGroupKey != g.Key {
				if gp, idx := db.PropertyByID(view.Group.PropertyID); idx >= 0 {
					if rec := st.Store.Record(d.recordID); rec != nil {
						if val, vok := resolveGroupDropValue(*gp, *view.Group, rec, d.fromGroupKey, g.Key, g.Value, opts.Now); vok {
							st.setCellAndNotify(d.recordID, gp.ID, val, opts)
						}
					}
				}
			}
		})
		dropOver := ui.NewSignal(false)
		hdr.OnDragOver(func(d listRowDrag, over bool) { dropOver.Set(over && d.fromGroupKey != g.Key) })
		hdr.Style(s.When(dropOver, s.Background(pal.AccentSoft)))
	}
	hdr.Children(func() {
		renderAnimatedChevron("lgh-chev:"+g.Key, g.Collapsed, 13, pal.TextMuted)
		if g.Color != "" && g.Color != "default" {
			isStatus := false
			if view.Group != nil {
				if gp, idx := db.PropertyByID(view.Group.PropertyID); idx >= 0 && gp.Type == database.PropStatus {
					isStatus = true
				}
			}
			renderTagPill(g.Label, g.Color, isStatus, pal)
		} else {
			ui.Text(g.Label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(pal.Text), s.SingleLine(true))
		}
		ui.Textf("%d", g.Count).Style(s.FontSize(12), s.TextColor(pal.TextMuted), s.SingleLine(true))
	})
	hdr.OnClick(func() {
		if view.Group != nil {
			vc := view.Clone()
			vc.Group.Collapsed = toggleStringInSlice(slices.Clone(vc.Group.Collapsed), g.Key)
			saveViewAndNotify(st, vc, opts)
		}
	})
	_ = res
}

func renderListAddRow(
	st *State,
	db *database.Database,
	groupProp string,
	groupVal database.Value,
	opts Options,
	pal Palette,
) {
	if opts.ReadOnly {
		return
	}
	row := ui.Row().Key("ladd:"+groupProp+":"+groupVal.PlainString()).Style(s.Height(36), s.Padding(0, 10), s.Radius(8), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).Role(ui.RoleButton).Label(i18n.T("新建页面"))

	addHovered := hoverState(row)
	row.Style(s.When(addHovered, s.Background(pal.RowHover)))
	applyPressSpring(row, false)
	ink := func() s.Color {
		if addHovered.Get() {
			return pal.Accent
		}
		return pal.TextMuted
	}
	row.Children(func() {
		ui.Icon(iconPlus).Style(s.FontSize(13), s.TextColor(ink))
		ui.Text(i18n.T("新建页面")).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(ink), s.SingleLine(true))
	})
	row.OnClick(func() {
		var initial map[string]database.Value
		if groupProp != "" && !groupVal.IsEmpty() {
			initial = map[string]database.Value{groupProp: groupVal}
			if gp, idx := db.PropertyByID(groupProp); idx >= 0 {
				if view := st.ActiveView(); view != nil && view.Group != nil {
					if v, ok := resolveGroupDropValue(*gp, *view.Group, nil, "", groupVal.PlainString(), groupVal, opts.Now); ok {
						initial[groupProp] = v
					}
				}
			}
		}
		createRecordWithInitial(st, db, initial, opts)
	})
}

func renderListRecordRow(
	st *State,
	view *database.ViewConfig,
	db *database.Database,
	res *database.QueryResult,
	rec *database.Record,
	props []database.Property,
	groupKey string,
	groupVal database.Value,
	opts Options,
	pal Palette,
) {
	c := ui.Current()
	if rec == nil {
		return
	}
	row := ui.Row().Key("lrec:"+groupKey+":"+rec.ID).Style(s.Height(40), s.Padding(0, 10), s.Radius(9), s.Gap(10), s.Align(s.Center), s.BorderColor(pal.Border.Alpha(0.5)), s.Cursor(s.CursorPointer), s.BorderWidth(0, 0, 1, 0)).Focusable().Role(ui.RoleListItem).Label(rec.Title)

	rowDragging := st.Motion.isDragging(dragKindRow, rec.ID)
	rowSettling := st.Motion.isSettling(dragKindRow, rec.ID)
	if rowDragging {
		row.Style(ui.LiveOpacity(0.28))
	} else if rowSettling {
		row.Style(ui.LiveOpacity(0.18))
		st.Motion.trackDrag(row, dragKindRow, rec.ID, rec.Title, groupKey, pal.Accent, false)
	}

	tintBg, tintAccent, tinted := tintedRowBackground(pal, res, rec.ID)
	if tinted {
		row.Style(s.Background(tintBg))
		row.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 3, H: r.H}, tintAccent, 0)
		})
	}
	st.Motion.drawPulse(row, rec.ID, 9, pal.Accent)
	if st.Motion.IsRecentlyCreated(rec.ID, c.Now()) {
		row.Style(s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: dbEaseOut}, Colors: !tinted, Opacity: true, Pose: true}), s.Enter(s.Y(-6), s.Opacity(0))))
	} else if !tinted {
		row.Style(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
	}

	hovered := hoverState(row)
	if !rowDragging {
		hoverBg := pal.RowHover
		if tinted {
			hoverBg = tintBg.Mix(pal.Text, .03)
		}
		row.Style(s.When(hovered, s.Background(hoverBg)))
	}

	if !opts.ReadOnly {
		row.OnDrop(func(d listRowDrag, _ ui.Point) {
			if d.recordID != rec.ID {
				if d.fromGroupKey != groupKey && view.Group != nil && view.Group.PropertyID != "" {
					if gp, idx := db.PropertyByID(view.Group.PropertyID); idx >= 0 {
						if draggedRec := st.Store.Record(d.recordID); draggedRec != nil {
							if val, vok := resolveGroupDropValue(*gp, *view.Group, draggedRec, d.fromGroupKey, groupKey, groupVal, opts.Now); vok {
								st.setCellAndNotify(d.recordID, gp.ID, val, opts)
							}
						}
					}
				} else if len(view.Sorts) == 0 {
					reorderRecordRow(st, view, res, d.recordID, rec.ID, opts)
				}
			}
		})
		dropOver := ui.NewSignal(false)
		row.OnDragOver(func(d listRowDrag, over bool) { dropOver.Set(over && d.recordID != rec.ID); row.Repaint() })
		row.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if !dropOver.Peek() {
				return
			}
			paintDropRail(p, r, pal.Accent, false)
		})
	}

	attachRecordContextMenu(row, st, rec, opts)

	childClicked := new(bool)
	row.Children(func() {
		if !opts.ReadOnly && len(view.Sorts) == 0 {
			grip := ui.Box().Key("lgrip").Style(s.Width(14), s.Height(22)).Style(s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorGrab))
			grip.Drag(listRowDrag{recordID: rec.ID, fromGroupKey: groupKey})
			st.Motion.trackDrag(grip, dragKindRow, rec.ID, rec.Title, groupKey, pal.Accent, false)
			grip.Style(ui.LiveOpacity(fadeOn(func() bool { return hovered.Get() || rowDragging }, 0, 1))).Children(func() { ui.Icon(iconGrip).Style(s.FontSize(12), s.TextColor(pal.TextMuted)) })
		}

		ui.Row().Key("lleft").Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			renderCardTitleRow(st, db, rec, true, false, opts, pal, childClicked)
		})

		renderCardProperties(st, rec, props, true, opts, pal, childClicked)
	})

	row.OnClick(func() {
		if *childClicked {
			*childClicked = false
			return
		}
		if opts.OnOpenRecord != nil {
			opts.OnOpenRecord(rec, resolveCardOpenMode(*view))
		}
	})
}
