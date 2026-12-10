package dbview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/i18n"
	"github.com/Ciao1019/ArcMD/internal/uimenu"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func colorRulesPopover(
	anchor ui.Element,
	st *State,
	view database.ViewConfig,
	db *database.Database,
	opts Options,
	pal Palette,
) {
	styledPopover("pop-colors", anchor, st.ColorRulesOpen, pal, func() {
		saveColors := func(next []database.ColorRule) {
			vc := view.Clone()
			vc.Colors = next
			saveViewAndNotify(st, vc, opts)
		}

		ui.Column().Key("colors-box").Style(s.Width(392), s.Gap(8), s.Padding(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(i18n.T("条件着色规则")).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(pal.Text))
				if len(view.Colors) > 0 {
					ui.Button(i18n.T("清空")).Key("clr-clear").Style(s.Height(24), s.Padding(0, 8)).OnClick(func() {
						saveColors(nil)
					})
				}
			})

			if len(view.Colors) == 0 {
				ui.Text(i18n.T("按条件自动高亮行或卡片背景颜色。")).Style(s.FontSize(12), s.TextColor(pal.TextMuted), s.Padding(4, 2))
			} else {
				ui.ScrollView().Key("colors-scroll").Style(s.MaxHeight(280)).Children(func() {
					ui.Column().Style(s.Gap(6)).Children(func() {
						for i, rule := range view.Colors {
							idx := i
							cur := rule
							var r database.FilterRule
							if len(cur.Filter.Rules) > 0 {
								r = cur.Filter.Rules[0]
							} else if len(db.Properties) > 0 {
								r = database.FilterRule{
									ID:         "r_" + database.NewID()[:4],
									PropertyID: db.Properties[0].ID,
									Op:         defaultFilterOpFor(db.Properties[0].Type),
								}
							}
							prop := db.Properties[0]
							if p, pIdx := db.PropertyByID(r.PropertyID); pIdx >= 0 {
								prop = *p
							}

							ui.Column().Key("cr:"+cur.ID).Style(s.Padding(6, 8), s.Radius(7), s.Background(pal.Surface), s.BorderWidth(1), s.BorderColor(pal.Border), s.Gap(6)).Children(func() {
								ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
									// Color swatch dropdown.
									cBtn := ui.ButtonBase().Key("col").Style(s.Height(26), s.Padding(0, 8), s.Radius(5), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Border), s.Gap(5), s.Align(s.Center), s.Cursor(s.CursorPointer)).Role(ui.RoleMenuButton).Label(i18n.T("高亮颜色") + ": " + colorLabel(cur.Color))
									cBtn.Children(func() {
										ui.Box().Style(s.Width(9), s.Height(9)).Style(s.Radius(4.5), s.Background(StatusDotColor(pal.Dark, cur.Color)), s.NoShrink(true))
										ui.Text(colorLabel(cur.Color)).Style(s.FontSize(11.5), s.TextColor(pal.Text), s.SingleLine(true))
									})
									cBtn.PopoverMenuButton(func(m *ui.Menu) {
										for _, cn := range database.OptionColors {
											if cn == "default" {
												continue
											}
											cand := cn
											m.Item(colorLabel(cand)).Checked(cur.Color == cand).OnClick(func() {
												next := slices.Clone(view.Colors)
												next[idx] = cur.Clone()
												next[idx].Color = cand
												saveColors(next)
											})
										}
									}, dbGlassMenuBtnOptions())

									// Property picker.
									pBtn := ui.Button(prop.Name).Key("prop").Style(s.Height(26), s.Padding(0, 8))
									pBtn.PopoverMenuButton(func(m *ui.Menu) {
										for _, p := range db.Properties {
											cand := p
											m.Item(cand.Name).Checked(cand.ID == prop.ID).OnClick(func() {
												next := slices.Clone(view.Colors)
												nr := next[idx].Clone()
												nr.Filter.Conjunction = "and"
												nr.Filter.Rules = []database.FilterRule{{
													ID:         r.ID,
													PropertyID: cand.ID,
													Op:         defaultFilterOpFor(cand.Type),
												}}
												next[idx] = nr
												saveColors(next)
											})
										}
									}, dbGlassMenuBtnOptions())

									// Operator picker.
									ops := filterOpsForType(prop.Type)
									if prop.Type == database.PropFormula || prop.Type == database.PropRollup {
										ops = []database.FilterOp{
											database.OpEquals, database.OpNotEquals,
											database.OpContains, database.OpNotContains,
											database.OpGT, database.OpGTE, database.OpLT, database.OpLTE,
											database.OpIsEmpty, database.OpIsNotEmpty,
										}
									}
									opBtn := ui.Button(filterOpLabel(r.Op)).Key("op").Style(s.Height(26), s.Padding(0, 8))
									opBtn.PopoverMenuButton(func(m *ui.Menu) {
										for _, cand := range ops {
											co := cand
											m.Item(filterOpLabel(co)).Checked(r.Op == co).OnClick(func() {
												next := slices.Clone(view.Colors)
												nr := next[idx].Clone()
												nr.Filter.Conjunction = "and"
												nr.Filter.Rules = []database.FilterRule{{
													ID:         r.ID,
													PropertyID: prop.ID,
													Op:         co,
													Value:      r.Value.Clone(),
												}}
												next[idx] = nr
												saveColors(next)
											})
										}
									}, dbGlassMenuBtnOptions())

									ui.Spacer()

									if idx > 0 {
										up := ui.Box().Key("up").Style(s.Width(22), s.Height(22)).Style(s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
											Role(ui.RoleButton).Label(i18n.T("上移"))
										up.Style(s.Hover(s.Background(pal.RowHover)))
										up.Children(func() {
											ui.Icon(iconArrowUp).Style(s.FontSize(11), s.TextColor(pal.TextMuted))
										})
										up.OnClick(func() {
											next := slices.Clone(view.Colors)
											next[idx-1], next[idx] = next[idx], next[idx-1]
											saveColors(next)
										})
									}

									del := ui.Box().Key("del").Style(s.Width(22), s.Height(22)).Style(s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
										Role(ui.RoleButton).Label(i18n.T("移除"))
									del.Style(s.Hover(s.Background(pal.RowHover)))
									del.Children(func() {
										ui.Icon(iconX).Style(s.FontSize(12), s.TextColor(pal.TextMuted))
									})
									del.OnClick(func() {
										next := slices.Delete(slices.Clone(view.Colors), idx, idx+1)
										saveColors(next)
									})
								})

								// Condition value input when op takes an argument.
								if r.Op != database.OpIsEmpty && r.Op != database.OpIsNotEmpty &&
									r.Op != database.OpChecked && r.Op != database.OpUnchecked {
									slot := formDraftPtr(st.ColorRuleDrafts, cur.ID)
									if *slot == "" && !r.Value.IsEmpty() {
										*slot = r.Value.PlainString()
									}
									in := uimenu.TextInput(slot)
									in.
										Placeholder(i18n.T("条件匹配值…")).Label(fmt.Sprintf("%s: %s", i18n.T("条件匹配值"), cur.ID)).
										Style(s.Height(28), s.Padding(2, 8), s.Radius(6), s.Background(pal.Paper), s.BorderWidth(1), s.BorderColor(pal.Border), s.TextColor(pal.Text))
									saveDraft := func() {
										raw := strings.TrimSpace(*slot)
										val := database.TextValue(raw)
										if n, perr := strconv.ParseFloat(raw, 64); perr == nil && raw != "" &&
											(prop.Type == database.PropNumber || prop.Type == database.PropFormula || prop.Type == database.PropRollup) {
											val = database.NumberValue(n)
										}
										next := slices.Clone(view.Colors)
										nr := next[idx].Clone()
										nr.Filter.Conjunction = "and"
										nr.Filter.Rules = []database.FilterRule{{
											ID:         r.ID,
											PropertyID: prop.ID,
											Op:         r.Op,
											Value:      val,
										}}
										next[idx] = nr
										saveColors(next)
									}
									in.OnChange(saveDraft)
									in.OnSubmit(saveDraft)
								}

							})
						}
					})
				})
			}

			if !opts.ReadOnly && len(db.Properties) > 0 {
				ui.Button("+ "+i18n.T("添加着色规则")).Key("cr-add").Style(s.Height(28), s.Padding(0, 10)).OnClick(func() {
					p := db.Properties[0]
					defVal := database.EmptyValue()
					for _, cand := range db.Properties {
						if cand.Type == database.PropStatus || cand.Type == database.PropSelect {
							p = cand
							if len(cand.Options) > 0 {
								defVal = database.TextValue(cand.Options[0].Name)
							}
							break
						}
					}
					nextCol := database.OptionColors[1+(len(view.Colors)%(len(database.OptionColors)-1))]
					next := append(slices.Clone(view.Colors), database.ColorRule{
						ID:    "cr_" + database.NewID()[:6],
						Color: nextCol,
						Filter: database.FilterGroup{
							Conjunction: "and",
							Rules: []database.FilterRule{{
								ID:         "r_" + database.NewID()[:6],
								PropertyID: p.ID,
								Op:         defaultFilterOpFor(p.Type),
								Value:      defVal,
							}},
						},
					})
					saveColors(next)
				})
			}
		})
	})
}
