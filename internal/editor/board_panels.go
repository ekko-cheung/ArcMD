package editor

import (
	"fmt"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/whiteboard"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type extShapeDef struct {
	tool  BoardTool
	icon  *ui.SVG
	label string
}

var extendedShapeDefs = []extShapeDef{
	{ToolCylinder, iconDatabase, "圆柱 · 数据库"},
	{ToolCloud, iconCloud, "云朵 · 云服务"},
	{ToolHexagon, iconHexagon, "六边形 · 服务"},
	{ToolParallelogram, iconParallelogram, "平行四边形"},
	{ToolStadium, iconStadium, "胶囊起止框"},
	{ToolTriangle, iconTriangle, "三角形"},
	{ToolCallout, iconMessageCircle, "气泡批注"},
	{ToolDocument, iconFileDoc, "波浪文档"},
	{ToolStar, iconStar, "五角星"},
	{ToolActor, iconActor, "角色小人"},
}

func isExtendedShapeTool(t BoardTool) bool {
	for _, d := range extendedShapeDefs {
		if d.tool == t {
			return true
		}
	}
	return false
}

func extendedShapeIcon(t BoardTool) *ui.SVG {
	for _, d := range extendedShapeDefs {
		if d.tool == t {
			return d.icon
		}
	}
	return iconShapes
}

func (b *Board) shapesPopover(wb WhiteboardStyle, o BoardOptions) {
	if !b.shapesPopoverOpen || b.ReadOnly {
		return
	}
	t := o.Theme
	ui.Row().Key("board-shapes-pop-wrap").Style(style.Position(style.Absolute), style.Top(54), style.Left(8), style.Right(8), style.Justify(style.Center)).PassThrough(true).Children(func() {
		card := ui.Column().Key("board-shapes-pop").Style(style.Width(308), style.Padding(10), style.Gap(8), style.Radius(12), style.Background(wb.IslandFill), style.BorderWidth(1), style.BorderColor(wb.IslandBorder), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: wb.IslandShadow}))
		card.Children(func() {
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Text(i18n.T("更多手绘图形")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.Text), style.Grow(1))
				closeBtn := ui.ButtonBase().Key("sp-close").Style(style.Width(20), style.Height(20)).Style(style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				})
				closeBtn.OnClick(func() {
					b.shapesPopoverOpen = false
					b.changed()
				})
			})
			for rowIdx := 0; rowIdx < len(extendedShapeDefs); rowIdx += 2 {
				ui.Row().Style(style.Gap(6)).Children(func() {
					for col := 0; col < 2 && rowIdx+col < len(extendedShapeDefs); col++ {
						def := extendedShapeDefs[rowIdx+col]
						active := b.Tool == def.tool
						item := ui.ButtonBase().Key(fmt.Sprintf("ext-shape-%d", def.tool)).
							Style(style.Grow(1), style.Height(32), style.Padding(0, 8, 0, 8), style.Radius(8), style.Gap(7), style.Align(style.Center), style.Cursor(style.CursorPointer))
						fg := t.Text
						if active {
							item.Style(style.Background(wb.ActiveFill))
							fg = wb.ActiveInk
						} else {
							item.Style(style.Background(t.SurfaceHover.Alpha(.45)), style.Hover(style.Background(t.SurfaceHover)))
						}
						item.Children(func() {
							ui.Icon(def.icon).Style(style.FontSize(15), style.TextColor(fg))
							ui.Text(i18n.T(def.label)).Style(style.FontSize(12), style.TextColor(fg), style.SingleLine(true))
						})
						item.OnClick(func() {
							b.Tool = def.tool
							b.shapesPopoverOpen = false
							b.Focus()
							b.changed()
						})
					}
				})
			}
		})
	})
}

func (b *Board) mermaidPopover(wb WhiteboardStyle, o BoardOptions) {
	if !b.mermaidOpen || b.ReadOnly {
		return
	}
	if b.mermaidInput == "" {
		b.mermaidInput = defaultMermaidToBoardSample
	}
	t := o.Theme
	ui.Row().Key("board-mermaid-pop-wrap").Style(style.Position(style.Absolute), style.Top(54), style.Left(8), style.Right(8), style.Justify(style.Center)).PassThrough(true).Children(func() {
		card := ui.Column().Key("board-mermaid-pop").Style(style.Width(364), style.Padding(12), style.Gap(8), style.Radius(12), style.Background(wb.IslandFill), style.BorderWidth(1), style.BorderColor(wb.IslandBorder), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: wb.IslandShadow}))
		card.Children(func() {
			ui.Row().Style(style.Align(style.Center)).Children(func() {
				ui.Icon(iconWorkflow).Style(style.FontSize(14), style.TextColor(wb.ActiveInk))
				ui.Text(i18n.T("Mermaid 生成手绘图形")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.Text), style.Padding(0, 0, 0, 6), style.Grow(1))
				closeBtn := ui.ButtonBase().Key("mmd-close").Style(style.Width(20), style.Height(20)).Style(style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
				closeBtn.Children(func() {
					ui.Icon(iconClose).Style(style.FontSize(12), style.TextColor(t.TextMuted))
				})
				closeBtn.OnClick(func() {
					b.mermaidOpen = false
					b.mermaidErr = ""
					b.changed()
				})
			})
			glassTextArea(&b.mermaidInput).Style(style.Width(340), style.MinHeight(112), style.FontSize(12), style.Font("ui-monospace, monospace"))
			if b.mermaidErr != "" {
				ui.Text(b.mermaidErr).Style(style.FontSize(11), style.TextColor(t.Danger))
			}
			ui.Row().Style(style.Gap(6), style.Justify(style.End)).Children(func() {
				cancel := ui.ButtonBase().Key("mmd-cancel").Style(style.Height(28), style.Padding(0, 10, 0, 10), style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(t.SurfaceHover))
				cancel.Children(func() {
					ui.Text(i18n.T("取消")).Style(style.FontSize(12), style.TextColor(t.Text))
				})
				cancel.OnClick(func() {
					b.mermaidOpen = false
					b.mermaidErr = ""
					b.changed()
				})
				gen := ui.ButtonBase().Key("mmd-generate").Style(style.Height(28), style.Padding(0, 12, 0, 12), style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(t.Accent))
				gen.Children(func() {
					ui.Text(i18n.T("生成到画布")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.AccentText))
				})
				gen.OnClick(func() {
					cx, cy := b.viewportCenterScene()
					elems, err := ConvertMermaidToWhiteboard(b.mermaidInput, cx, cy)
					if err != nil {
						b.mermaidErr = err.Error()
						b.changed()
						return
					}
					if len(elems) == 0 {
						b.mermaidErr = i18n.T("未识别到图形节点")
						b.changed()
						return
					}
					b.History.Record(b.Scene)
					b.Scene.Elements = append(b.Scene.Elements, elems...)
					b.Selected = make(map[string]bool, len(elems))
					for _, el := range elems {
						b.Selected[el.ID] = true
					}
					b.userViewport = true
					b.Tool = ToolSelect
					b.bump(true)
					b.mermaidOpen = false
					b.mermaidErr = ""
					b.Focus()
					if o.OnChange != nil {
						o.OnChange()
					}
				})
			})
		})
	})
}

func (b *Board) libraryDrawer(wb WhiteboardStyle, o BoardOptions) {
	if !b.libraryOpen || b.ReadOnly {
		return
	}
	t := o.Theme
	builtins := whiteboard.BuiltinLibrary()
	var userItems []whiteboard.LibraryItem
	if o.UserLibrary != nil {
		userItems = o.UserLibrary()
	}

	maxScrollH := float32(280)
	if b.lastRect.H > 0 {
		maxScrollH = max(140, b.lastRect.H-210)
	}

	drawer := ui.Column().Key("board-library-drawer").Style(style.Position(style.Absolute), style.Right(14), style.Top(58), style.Width(272), style.Radius(12), style.Background(wb.IslandFill), style.BorderWidth(1), style.BorderColor(wb.IslandBorder), style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: wb.IslandShadow}), style.Overflow(style.Clip))
	drawer.Children(func() {
		// Drawer header
		ui.Row().Style(style.Padding(10, 10, 6, 10), style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Icon(iconLibrary).Style(style.FontSize(14), style.TextColor(wb.ActiveInk))
			ui.Text(i18n.T("组件素材库")).Style(style.FontSize(12), style.FontWeight(600), style.TextColor(t.Text), style.Grow(1))
			if o.ImportLibraryFile != nil {
				imp := ui.ButtonBase().Key("lib-import").Style(style.Height(22), style.Padding(0, 7, 0, 7), style.Radius(5), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(t.SurfaceHover)).Tooltip(i18n.T("导入 .excalidrawlib 素材包"))
				imp.Children(func() {
					ui.Text(i18n.T("导入…")).Style(style.FontSize(11), style.TextColor(t.Text))
				})
				imp.OnClick(func() {
					o.ImportLibraryFile(func(imported []whiteboard.LibraryItem) {
						if len(imported) == 0 || o.SaveUserLibrary == nil {
							return
						}
						var cur []whiteboard.LibraryItem
						if o.UserLibrary != nil {
							cur = o.UserLibrary()
						}
						merged := append(cur, imported...)
						o.SaveUserLibrary(merged)
						b.libraryCat = "我的"
						b.changed()
					})
				})
			}
			closeBtn := ui.ButtonBase().Key("lib-close").Style(style.Width(20), style.Height(20)).Style(style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
			closeBtn.Children(func() {
				ui.Icon(iconClose).Style(style.FontSize(12), style.TextColor(t.TextMuted))
			})
			closeBtn.OnClick(func() {
				b.libraryOpen = false
				b.changed()
			})
		})

		// Save current selection as a reusable library component
		if sel := b.selectedList(); len(sel) > 0 && o.SaveUserLibrary != nil {
			ui.Box().Style(style.Padding(0, 10, 6, 10)).Children(func() {
				saveSel := ui.ButtonBase().Key("lib-save-sel").Style(style.Width(252), style.Height(28), style.Radius(7), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), style.Background(wb.ActiveFill))
				saveSel.Children(func() {
					ui.Text(i18n.T("+ 将选中图形存入素材库")).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(wb.ActiveInk))
				})
				saveSel.OnClick(func() {
					name := ""
					for _, el := range sel {
						if s := strings.TrimSpace(el.Text); s != "" {
							first, _, _ := strings.Cut(s, "\n")
							name = first
							break
						}
					}
					if name == "" {
						name = fmt.Sprintf(i18n.T("自定义组件 %d"), len(userItems)+1)
					}
					clones := make([]*whiteboard.Element, len(sel))
					for i, el := range sel {
						clones[i] = el.Clone()
					}
					item := whiteboard.LibraryItem{
						ID:       whiteboard.NewID(),
						Name:     name,
						Category: "我的",
						Elements: clones,
					}
					next := append([]whiteboard.LibraryItem{item}, userItems...)
					o.SaveUserLibrary(next)
					b.libraryCat = "我的"
					b.changed()
				})
			})
		}

		// Category filter tabs
		ui.Row().Style(style.Padding(0, 10, 8, 10), style.Gap(4), style.Wrap(true)).Children(func() {
			cats := []struct{ key, label string }{
				{"", "全部"},
				{"我的", "我的"},
				{"系统架构", "系统架构"},
				{"界面线框", "界面线框"},
				{"流程与思维", "流程与思维"},
			}
			for _, ct := range cats {
				if ct.key == "我的" && len(userItems) == 0 {
					continue
				}
				b.pillChoice("lib-cat-"+ct.key, i18n.T(ct.label), b.libraryCat == ct.key, wb, t).OnClick(func() {
					b.libraryCat = ct.key
					b.changed()
				})
			}
		})

		ui.Box().Style(style.Height(1), style.Background(wb.IslandBorder))

		var visible []struct {
			item   whiteboard.LibraryItem
			isUser bool
			uIdx   int
		}
		if b.libraryCat == "" || b.libraryCat == "我的" {
			for i, it := range userItems {
				visible = append(visible, struct {
					item   whiteboard.LibraryItem
					isUser bool
					uIdx   int
				}{item: it, isUser: true, uIdx: i})
			}
		}
		for _, it := range builtins {
			if b.libraryCat == "" || b.libraryCat == it.Category {
				visible = append(visible, struct {
					item   whiteboard.LibraryItem
					isUser bool
					uIdx   int
				}{item: it})
			}
		}

		ui.ScrollView().Key("board-lib-scroll").Style(style.MaxHeight(maxScrollH)).Children(func() {
			ui.Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
				if len(visible) == 0 {
					ui.Text(i18n.T("暂无素材组件")).Style(style.FontSize(12), style.TextColor(t.TextMuted))
					return
				}
				for i := 0; i < len(visible); i += 2 {
					ui.Row().Style(style.Gap(8)).Children(func() {
						for col := 0; col < 2 && i+col < len(visible); col++ {
							entry := visible[i+col]
							item := entry.item
							previewScene := &whiteboard.Scene{Elements: item.Elements}
							card := ui.ButtonBase().Key("lib-card-"+item.ID).Style(style.Width(120), style.Height(94), style.Padding(6), style.Radius(8), style.Background(wb.Canvas), style.BorderWidth(1), style.BorderColor(wb.IslandBorder), style.Cursor(style.CursorPointer))
							card.Style(style.Hover(style.BorderWidth(1.25), style.BorderColor(t.Accent.Alpha(0.75))))
							card.Children(func() {
								ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(4)).Children(func() {
									ui.Box().Style(style.Width(108), style.Height(58)).Draw(func(p *ui.Painter, r ui.Rect) {
										PaintSceneFit(p, r, previewScene, wb, t, 4)
									})
									ui.Row().Style(style.Width(style.Percent(100)), style.MinWidth(0), style.Gap(2), style.Align(style.Center)).Children(func() {
										ui.Text(i18n.T(item.Name)).Style(style.FontSize(11), style.TextColor(t.Text), style.SingleLine(true), style.MinWidth(0), style.Grow(1))
										if entry.isUser && o.SaveUserLibrary != nil {
											del := ui.ButtonBase().Key("lib-del-"+item.ID).Style(style.Width(16), style.Height(16)).Style(style.Radius(4), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
											del.Children(func() {
												ui.Icon(iconClose).Style(style.FontSize(10), style.TextColor(t.TextMuted))
											})
											del.OnClick(func() {
												idx := entry.uIdx
												updated := make([]whiteboard.LibraryItem, 0, len(userItems)-1)
												updated = append(updated, userItems[:idx]...)
												updated = append(updated, userItems[idx+1:]...)
												o.SaveUserLibrary(updated)
												b.changed()
												return
											})
										}
									})
								})
							})
							card.OnClick(func() {
								cx, cy := b.viewportCenterScene()
								elems := whiteboard.InstantiateLibraryItem(item, cx, cy)
								if len(elems) > 0 {
									b.History.Record(b.Scene)
									b.Scene.Elements = append(b.Scene.Elements, elems...)
									b.Selected = make(map[string]bool, len(elems))
									for _, el := range elems {
										b.Selected[el.ID] = true
									}
									b.userViewport = true
									b.Tool = ToolSelect
									b.bump(true)
									b.Focus()
									if o.OnChange != nil {
										o.OnChange()
									}
								}
							})
						}
					})
				}
			})
		})
	})
}

func (b *Board) viewportCenterScene() (float32, float32) {
	if b.lastRect.W > 0 && b.lastRect.H > 0 {
		return b.localToScene(b.lastRect.W*0.5, b.lastRect.H*0.5)
	}
	return 360, 240
}

type boardStyleSnapshot struct {
	stroke      string
	fill        string
	fillStyle   whiteboard.FillStyle
	sw          float32
	ss          whiteboard.StrokeStyle
	rough       int
	round       bool
	ff          string
	fontSize    float32
	textAlign   string
	opacity     int
	routing     string
	startHead   whiteboard.Arrowhead
	endHead     whiteboard.Arrowhead
	locked      bool
	isConnector bool
	hasTextBox  bool
}

func (b *Board) activeProps() boardStyleSnapshot {
	sel := b.selectedList()
	routing := b.ArrowRouting
	if routing == "" {
		routing = "sharp"
	}
	if len(sel) > 0 {
		el := sel[0]
		isConn := el.Kind == whiteboard.KindArrow || el.Kind == whiteboard.KindLine
		r := "sharp"
		if el.Elbowed {
			r = "elbow"
		} else if el.Smooth {
			r = "curved"
		}
		op := el.Opacity
		if op <= 0 {
			op = 100
		}
		fs := el.FontSize
		if fs <= 0 {
			fs = 18
		}
		ta := el.TextAlign
		if ta == "" {
			ta = "center"
		}
		return boardStyleSnapshot{
			stroke:      el.StrokeColor,
			fill:        el.FillColor,
			fillStyle:   el.FillStyle,
			sw:          el.StrokeWidth,
			ss:          el.StrokeStyle,
			rough:       el.Roughness,
			round:       el.Roundness,
			ff:          el.FontFamily,
			fontSize:    fs,
			textAlign:   ta,
			opacity:     op,
			routing:     r,
			startHead:   el.StartArrowhead,
			endHead:     el.EndArrowhead,
			locked:      el.Locked,
			isConnector: isConn,
			hasTextBox:  !isConn && el.Kind != whiteboard.KindFreedraw && el.Kind != whiteboard.KindFrame,
		}
	}
	isConn := b.Tool == ToolArrow || b.Tool == ToolLine
	return boardStyleSnapshot{
		stroke:      b.StrokeColor,
		fill:        b.FillColor,
		fillStyle:   b.FillStyle,
		sw:          b.StrokeWidth,
		ss:          b.StrokeStyle,
		rough:       b.Roughness,
		round:       b.Roundness,
		ff:          b.FontFamily,
		fontSize:    b.FontSize,
		textAlign:   b.TextAlign,
		opacity:     b.Opacity,
		routing:     routing,
		startHead:   b.StartArrowhead,
		endHead:     b.EndArrowhead,
		isConnector: isConn,
		hasTextBox:  !isConn && b.Tool != ToolFreedraw && b.Tool != ToolFrame,
	}
}

func (b *Board) setStrokeColor(col string, o BoardOptions) {
	b.StrokeColor = col
	b.applyStyleToSelection(func(el *whiteboard.Element) { el.StrokeColor = col })
	if o.OnChange != nil {
		o.OnChange()
	}
}

func (b *Board) setFillColor(col string, o BoardOptions) {
	b.FillColor = col
	b.applyStyleToSelection(func(el *whiteboard.Element) {
		el.FillColor = col
		if col != "" && el.FillStyle == whiteboard.FillNone {
			el.FillStyle = b.FillStyle
			if el.FillStyle == whiteboard.FillNone {
				el.FillStyle = whiteboard.FillHachure
			}
		}
	})
	if o.OnChange != nil {
		o.OnChange()
	}
}

func (b *Board) floatingStylePanel(wb WhiteboardStyle, o BoardOptions) {
	sel := b.selectedList()
	showStyleControls := len(sel) > 0 || (b.Tool != ToolSelect && b.Tool != ToolHand && b.Tool != ToolEraser && b.Tool != ToolLaser)
	if !showStyleControls && b.editingGroupID == "" {
		return
	}
	t := o.Theme
	props := b.activeProps()
	maxH := float32(420)
	if b.lastRect.H > 0 {
		maxH = max(200, b.lastRect.H-128)
	}

	panel := ui.Column().Key("board-style-panel").Style(style.Position(style.Absolute), style.Left(14), style.Top(62), style.Width(212), style.Radius(12), style.Background(wb.IslandFill), style.BorderWidth(1), style.BorderColor(wb.IslandBorder), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: wb.IslandShadow}), style.Overflow(style.Clip))

	panel.Children(func() {
		ui.ScrollView().Key("board-style-scroll").Style(style.MaxHeight(maxH)).Children(func() {
			ui.Column().Style(style.Padding(11), style.Gap(9)).Children(func() {
				if b.editingGroupID != "" {
					b.pillChoice("grp-exit-iso", i18n.T("退出组内编辑 (Esc)"), true, wb, t).OnClick(func() {
						b.exitGroup(true)
					})
					if !showStyleControls {
						return
					}
				}
				// Stroke color swatches.
				b.styleSection(t, "描边颜色", func() {
					ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
						for _, name := range whiteboard.SemanticColors {
							col := resolveBoardStroke(wb, name, t)
							b.colorSwatchBtn("sc-"+name, col, props.stroke == name, false, wb, t).OnClick(func() {
								b.setStrokeColor(name, o)
							})
						}
					})
				})

				// Fill color swatches & fill style.
				if !props.isConnector {
					b.styleSection(t, "填充颜色", func() {
						ui.Row().Style(style.Gap(4), style.Wrap(true)).Children(func() {
							b.colorSwatchBtn("fc-none", t.Background, props.fill == "", true, wb, t).OnClick(func() {
								b.setFillColor("", o)
							})
							for _, name := range whiteboard.SemanticColors {
								col := resolveBoardFill(wb, name, t)
								b.colorSwatchBtn("fc-"+name, col, props.fill == name, false, wb, t).OnClick(func() {
									b.setFillColor(name, o)
								})
							}
						})
					})

					b.styleSection(t, "填充样式", func() {
						ui.Row().Style(style.Gap(4)).Children(func() {
							for _, opt := range []struct {
								label string
								val   whiteboard.FillStyle
							}{
								{"斜线", whiteboard.FillHachure},
								{"网格", whiteboard.FillCrossHatch},
								{"纯色", whiteboard.FillSolid},
							} {
								b.pillChoice("fs-"+string(opt.val), i18n.T(opt.label), props.fillStyle == opt.val, wb, t).OnClick(func() {
									b.FillStyle = opt.val
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.FillStyle = opt.val })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})
				}

				// Connector routing & arrowheads.
				if props.isConnector {
					b.styleSection(t, "连接线型", func() {
						ui.Row().Style(style.Gap(4)).Children(func() {
							for _, opt := range []struct{ label, val string }{{"直线", "sharp"}, {"曲线", "curved"}, {"折线", "elbow"}} {
								b.pillChoice("rt-"+opt.val, i18n.T(opt.label), props.routing == opt.val, wb, t).OnClick(func() {
									b.ArrowRouting = opt.val
									b.applyStyleToSelection(func(el *whiteboard.Element) {
										if el.Kind != whiteboard.KindArrow && el.Kind != whiteboard.KindLine {
											return
										}
										el.Smooth = opt.val == "curved"
										el.Elbowed = opt.val == "elbow"
										if el.Elbowed {
											whiteboard.RouteElbowArrow(b.Scene, el)
										} else if len(el.Points) > 2 {
											el.Points = [][2]float32{el.Points[0], el.Points[len(el.Points)-1]}
										}
									})
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})

					headOpts := []struct {
						label string
						val   whiteboard.Arrowhead
					}{
						{"无", whiteboard.ArrowNone},
						{"→", whiteboard.ArrowOpen},
						{"▶", whiteboard.ArrowTriangle},
						{"|", whiteboard.ArrowBar},
						{"●", whiteboard.ArrowDot},
					}
					b.styleSection(t, "终点箭头", func() {
						ui.Row().Style(style.Gap(3)).Children(func() {
							for _, opt := range headOpts {
								b.pillChoice("eh-"+string(opt.val), i18n.T(opt.label), props.endHead == opt.val, wb, t).OnClick(func() {
									b.EndArrowhead = opt.val
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.EndArrowhead = opt.val })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})
					b.styleSection(t, "起点箭头", func() {
						ui.Row().Style(style.Gap(3)).Children(func() {
							for _, opt := range headOpts {
								b.pillChoice("sh-"+string(opt.val), i18n.T(opt.label), props.startHead == opt.val, wb, t).OnClick(func() {
									b.StartArrowhead = opt.val
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.StartArrowhead = opt.val })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})
				}

				// Stroke width & style.
				b.styleSection(t, "线条粗细", func() {
					ui.Row().Style(style.Gap(4)).Children(func() {
						for _, opt := range []struct {
							label string
							w     float32
						}{{"细", 1.25}, {"中", 2}, {"粗", 4}} {
							b.pillChoice("sw-"+opt.label, i18n.T(opt.label), absf(props.sw-opt.w) < 0.4, wb, t).OnClick(func() {
								b.StrokeWidth = opt.w
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.StrokeWidth = opt.w })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
						}
					})
				})

				b.styleSection(t, "线条样式", func() {
					ui.Row().Style(style.Gap(4)).Children(func() {
						for _, opt := range []struct {
							label string
							val   whiteboard.StrokeStyle
						}{
							{"实线", whiteboard.StrokeSolid},
							{"虚线", whiteboard.StrokeDashed},
							{"点线", whiteboard.StrokeDotted},
						} {
							b.pillChoice("ss-"+string(opt.val), i18n.T(opt.label), props.ss == opt.val, wb, t).OnClick(func() {
								b.StrokeStyle = opt.val
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.StrokeStyle = opt.val })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
						}
					})
				})

				b.styleSection(t, "手绘风格", func() {
					ui.Row().Style(style.Gap(4)).Children(func() {
						for _, opt := range []struct {
							label string
							val   int
						}{{"规整", 0}, {"手绘", 1}, {"涂鸦", 2}} {
							b.pillChoice(fmt.Sprintf("rg-%d", opt.val), i18n.T(opt.label), props.rough == opt.val, wb, t).OnClick(func() {
								b.Roughness = opt.val
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.Roughness = opt.val })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
						}
					})
				})

				if !props.isConnector {
					b.styleSection(t, "边角", func() {
						ui.Row().Style(style.Gap(4)).Children(func() {
							b.pillChoice("rnd-0", i18n.T("直角"), !props.round, wb, t).OnClick(func() {
								b.Roundness = false
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.Roundness = false })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
							b.pillChoice("rnd-1", i18n.T("圆角"), props.round, wb, t).OnClick(func() {
								b.Roundness = true
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.Roundness = true })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
						})
					})
				}

				if props.hasTextBox || props.isConnector {
					b.styleSection(t, "字体", func() {
						ui.Row().Style(style.Gap(4)).Children(func() {
							for _, opt := range []struct{ label, val string }{{"手写体", "hand"}, {"系统字体", "sans"}, {"等宽体", "mono"}} {
								b.pillChoice("ff-"+opt.val, i18n.T(opt.label), props.ff == opt.val, wb, t).OnClick(func() {
									b.FontFamily = opt.val
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.FontFamily = opt.val })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})

					b.styleSection(t, "字号", func() {
						ui.Row().Style(style.Gap(4)).Children(func() {
							for _, opt := range []struct {
								label string
								sz    float32
							}{{"小", 14}, {"中", 18}, {"大", 24}, {"特大", 32}} {
								b.pillChoice("fz-"+opt.label, i18n.T(opt.label), absf(props.fontSize-opt.sz) < 2, wb, t).OnClick(func() {
									b.FontSize = opt.sz
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.FontSize = opt.sz })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					})
				}

				b.styleSection(t, "透明度", func() {
					ui.Row().Style(style.Gap(4)).Children(func() {
						for _, pct := range []int{25, 50, 75, 100} {
							b.pillChoice(fmt.Sprintf("op-%d", pct), fmt.Sprintf("%d%%", pct), props.opacity == pct, wb, t).OnClick(func() {
								b.Opacity = pct
								b.applyStyleToSelection(func(el *whiteboard.Element) { el.Opacity = pct })
								if o.OnChange != nil {
									o.OnChange()
								}
							})
						}
					})
				})

				if len(sel) > 0 {
					ui.Box().Style(style.Height(1), style.Background(wb.IslandBorder))

					if len(sel) >= 2 {
						b.styleSection(t, "对齐排列", func() {
							ui.Column().Style(style.Gap(4)).Children(func() {
								ui.Row().Style(style.Gap(4)).Children(func() {
									for _, opt := range []struct{ label, mode string }{{"左", "left"}, {"水平中", "center-h"}, {"右", "right"}} {
										b.pillChoice("al-"+opt.mode, i18n.T(opt.label), false, wb, t).OnClick(func() {
											b.History.Record(b.Scene)
											if whiteboard.AlignElements(b.Scene, b.selectedIDs(), opt.mode) {
												b.bump(true)
												if o.OnChange != nil {
													o.OnChange()
												}
											}
										})
									}
								})
								ui.Row().Style(style.Gap(4)).Children(func() {
									for _, opt := range []struct{ label, mode string }{{"顶", "top"}, {"垂直中", "center-v"}, {"底", "bottom"}} {
										b.pillChoice("al-"+opt.mode, i18n.T(opt.label), false, wb, t).OnClick(func() {
											b.History.Record(b.Scene)
											if whiteboard.AlignElements(b.Scene, b.selectedIDs(), opt.mode) {
												b.bump(true)
												if o.OnChange != nil {
													o.OnChange()
												}
											}
										})
									}
								})
								if len(sel) >= 3 {
									ui.Row().Style(style.Gap(4)).Children(func() {
										b.pillChoice("dist-h", i18n.T("水平等距"), false, wb, t).OnClick(func() {
											b.History.Record(b.Scene)
											if whiteboard.DistributeElements(b.Scene, b.selectedIDs(), true) {
												b.bump(true)
												if o.OnChange != nil {
													o.OnChange()
												}
											}
										})
										b.pillChoice("dist-v", i18n.T("垂直等距"), false, wb, t).OnClick(func() {
											b.History.Record(b.Scene)
											if whiteboard.DistributeElements(b.Scene, b.selectedIDs(), false) {
												b.bump(true)
												if o.OnChange != nil {
													o.OnChange()
												}
											}
										})
									})
								}
							})
						})

						if sharedGID := whiteboard.SharedGroupID(sel, b.editingGroupID); sharedGID != "" {
							ui.Row().Style(style.Gap(4)).Children(func() {
								b.pillChoice("grp-enter-iso", i18n.T("进入组内编辑"), false, wb, t).OnClick(func() {
									b.enterGroup(sharedGID, "")
								})
							})
						}
						ui.Row().Style(style.Gap(4)).Children(func() {
							b.pillChoice("grp-make", i18n.T("编组"), false, wb, t).OnClick(func() {
								b.groupSelected(o)
							})
							b.pillChoice("grp-un", i18n.T("取消编组"), false, wb, t).OnClick(func() {
								b.ungroupSelected(o)
							})
						})
					}

					// Document linking.
					if len(sel) == 1 && o.WikiSuggest != nil {
						target, _, hasLink := sel[0].LinkTarget()
						ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
							lbl := i18n.T("关联文档…")
							if hasLink {
								lbl = "↗ " + target
							}
							linkBtn := ui.ButtonBase().Key("link-doc-btn").Style(style.Grow(1), style.Height(26), style.Padding(0, 8, 0, 8), style.Radius(6), style.Gap(5), style.Align(style.Center), style.Cursor(style.CursorPointer), style.Background(t.SurfaceHover))
							linkBtn.Children(func() {
								ui.Icon(iconLink).Style(style.FontSize(12), style.TextColor(wb.ActiveInk))
								ui.Text(lbl).Style(style.FontSize(11), style.TextColor(t.Text), style.SingleLine(true), style.Grow(1))
							})
							linkBtn.OnClick(func() {
								b.linkPopoverOpen = !b.linkPopoverOpen
								b.linkSearchQuery = ""
								b.changed()
							})
							if hasLink {
								clr := ui.ButtonBase().Key("unlink-doc-btn").Style(style.Width(24), style.Height(26)).Style(style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).Tooltip(i18n.T("取消关联"))
								clr.Style(style.Hover(style.Background(t.SurfaceHover)))
								clr.Children(func() {
									ui.Icon(iconClose).Style(style.FontSize(12), style.TextColor(t.TextMuted))
								})
								clr.OnClick(func() {
									b.applyStyleToSelection(func(el *whiteboard.Element) { el.Link = "" })
									if o.OnChange != nil {
										o.OnChange()
									}
								})
							}
						})
					}

					ui.Row().Style(style.Gap(4)).Children(func() {
						b.pillChoice("z-back", i18n.T("置底一层"), false, wb, t).OnClick(func() {
							b.zOrderSelected(false)
							if o.OnChange != nil {
								o.OnChange()
							}
						})
						b.pillChoice("z-fwd", i18n.T("置顶一层"), false, wb, t).OnClick(func() {
							b.zOrderSelected(true)
							if o.OnChange != nil {
								o.OnChange()
							}
						})
					})
					ui.Row().Style(style.Gap(4)).Children(func() {
						lockLbl := "锁定"
						if props.locked {
							lockLbl = "解锁"
						}
						b.pillChoice("act-lock", i18n.T(lockLbl), props.locked, wb, t).OnClick(func() {
							next := !props.locked
							b.applyStyleToSelection(func(el *whiteboard.Element) { el.Locked = next })
							if o.OnChange != nil {
								o.OnChange()
							}
						})
						b.pillChoice("act-dup", i18n.T("创建副本"), false, wb, t).OnClick(func() {
							b.duplicateSelected()
							if o.OnChange != nil {
								o.OnChange()
							}
						})
						del := ui.ButtonBase().Key("act-del").Style(style.Grow(1), style.Height(24), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.Background(t.Danger.Alpha(0.12)), style.Cursor(style.CursorPointer))
						del.Children(func() {
							ui.Text(i18n.T("删除")).Style(style.FontSize(11), style.TextColor(t.Danger), style.NoWrap(true))
						})
						del.OnClick(func() {
							b.deleteSelected()
							if o.OnChange != nil {
								o.OnChange()
							}
						})
					})
				}
			})
		})
	})
}

func (b *Board) groupSelected(o BoardOptions) bool {
	if b.ReadOnly || len(b.Selected) < 2 {
		return false
	}
	b.History.Record(b.Scene)
	if whiteboard.GroupElements(b.Scene, b.selectedIDs()) == "" {
		return false
	}
	b.bump(true)
	if o.OnChange != nil {
		o.OnChange()
	}
	return true
}

func (b *Board) ungroupSelected(o BoardOptions) bool {
	if b.ReadOnly || len(b.Selected) == 0 {
		return false
	}
	b.History.Record(b.Scene)
	if !whiteboard.UngroupElements(b.Scene, b.selectedIDs()) {
		return false
	}
	b.pruneEditingGroup()
	b.bump(true)
	if o.OnChange != nil {
		o.OnChange()
	}
	return true
}
