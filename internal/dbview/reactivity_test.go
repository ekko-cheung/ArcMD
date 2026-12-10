package dbview_test

import (
	"testing"
	"time"

	"github.com/Ciao1019/ArcMD/internal/database"
	"github.com/Ciao1019/ArcMD/internal/dbview"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestCardInnerCheckboxClickDoesNotOpenRecord(t *testing.T) {
	st := buildTestStore(t)
	db := st.Database()
	boardView := dbview.NewViewConfig(database.ViewBoard, "看板", db)
	// Make checkbox property visible on cards.
	for i := range boardView.Properties {
		if boardView.Properties[i].PropertyID == "prop_done" {
			boardView.Properties[i].Visible = true
		}
	}
	if err := st.AddView(boardView, true); err != nil {
		t.Fatal(err)
	}

	_, tt, _, _, opened := makeTesterWithOptions(t, st, nil)

	designBefore := st.RecordByPath("产品路线图/design.md").Props["prop_done"].Bool
	cb, ok := tt.AccessByRole(ui.RoleCheckBox, "完成: 界面设计")
	if !ok {
		t.Fatalf("missing inner checkbox '完成: 界面设计', access=%v", tt.AccessAll())
	}
	tt.ClickAt(ui.Point{X: cb.Bounds.X + cb.Bounds.W/2, Y: cb.Bounds.Y + cb.Bounds.H/2})
	tt.Frame()

	designAfter := st.RecordByPath("产品路线图/design.md").Props["prop_done"].Bool
	if designAfter == designBefore {
		t.Fatalf("expected inner checkbox click to toggle prop_done (still %v)", designAfter)
	}
	if len(*opened) != 0 {
		t.Fatalf("clicking inner checkbox should not trigger OnOpenRecord, got %v", *opened)
	}
}

func TestTableColumnResizePreviewsThenCommits(t *testing.T) {
	st := buildTestStore(t)
	state := dbview.NewState(st)
	changeCount := 0
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)

	opts := dbview.Options{
		Now: now,
		OnChanged: func([]string) {
			changeCount++
		},
	}

	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(ui.LightTheme())
		ui.Column().Key("host").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			dbview.View(state, opts)
		})
	}, 1160, 740)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	view := state.ActiveView()
	if view == nil {
		t.Fatal("missing active table view")
	}
	var statusInitW float32 = 128
	for _, vp := range view.Properties {
		if vp.PropertyID == "prop_status" && vp.Width > 0 {
			statusInitW = vp.Width
		}
	}

	colOpt, ok := tt.AccessNamed("列选项: 状态")
	if !ok {
		t.Fatalf("missing 列选项: 状态, access=%v", tt.AccessAll())
	}
	center0 := colOpt.Bounds.X + colOpt.Bounds.W/2
	gripX := center0 + statusInitW/2 - 2
	gripY := colOpt.Bounds.Y + 14

	tt.Press(ui.Point{X: gripX, Y: gripY}, 0)
	tt.MoveTo(ui.Point{X: gripX + 40, Y: gripY})
	tt.Frame()

	if changeCount != 0 {
		t.Fatalf("expected no Store mutation during resize PointerMove, changeCount=%d", changeCount)
	}
	colOptMoved, ok := tt.AccessNamed("列选项: 状态")
	if !ok {
		t.Fatal("missing 列选项: 状态 during resize preview")
	}
	centerMoved := colOptMoved.Bounds.X + colOptMoved.Bounds.W/2
	if centerMoved <= center0+15 {
		t.Fatalf("expected live column resize preview shift (~+20px), center0=%.1f centerMoved=%.1f", center0, centerMoved)
	}

	tt.Release(ui.Point{X: gripX + 40, Y: gripY})
	tt.Frame()

	if changeCount == 0 {
		t.Fatal("expected Store commit on resize PointerRelease")
	}
	var committedW float32
	for _, vp := range state.ActiveView().Properties {
		if vp.PropertyID == "prop_status" {
			committedW = vp.Width
		}
	}
	if committedW < statusInitW+36 || committedW > statusInitW+44 {
		t.Fatalf("expected committed prop_status width ~%.1f, got %.1f", statusInitW+40, committedW)
	}
}

func TestTableHorizontalScrollTranslatesFrozenHeaderWithoutRebuild(t *testing.T) {
	st := buildTestStore(t)
	db := st.Database()
	// Ensure total columns exceed viewport width (~1160px) so TableScrollX can scroll 120px.
	v := db.Views[0].Clone()
	for i := range v.Properties {
		v.Properties[i].Visible = true
		v.Properties[i].Width = 240
	}
	if err := st.UpdateView(v); err != nil {
		t.Fatal(err)
	}

	changeCalls := 0
	state := dbview.NewState(st)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetTheme(ui.LightTheme())
		ui.Column().Key("host").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			dbview.View(state, dbview.Options{
				Now:       time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC),
				OnChanged: func([]string) { changeCalls++ },
			})
		})
	}, 1000, 700)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	frozenBefore, ok := tt.AccessByRole(ui.RoleCheckBox, "全选")
	if !ok {
		t.Fatalf("missing frozen select-all checkbox, access=%v", tt.AccessAll())
	}
	rightBefore, ok := tt.AccessNamed("列选项: 负责人")
	if !ok {
		t.Fatalf("missing right column handle, access=%v", tt.AccessAll())
	}

	revBefore := st.Revision()
	state.TableScrollX.ScrollTo(120, 0)
	tt.Frame()

	if st.Revision() != revBefore || changeCalls != 0 {
		t.Fatalf("scroll should not mutate store (rev %d->%d, changes=%d)", revBefore, st.Revision(), changeCalls)
	}

	frozenAfter, ok := tt.AccessByRole(ui.RoleCheckBox, "全选")
	if !ok {
		t.Fatal("missing frozen select-all checkbox after scroll")
	}
	rightAfter, ok := tt.AccessNamed("列选项: 负责人")
	if !ok {
		t.Fatal("missing right column handle after scroll")
	}
	if dx := frozenAfter.Bounds.X - frozenBefore.Bounds.X; dx < -2 || dx > 2 {
		t.Fatalf("expected frozen column pinned on screen, before=%.1f after=%.1f", frozenBefore.Bounds.X, frozenAfter.Bounds.X)
	}
	if shift := rightBefore.Bounds.X - rightAfter.Bounds.X; shift < 110 || shift > 130 {
		t.Fatalf("expected right column shifted left by ~120px, before=%.1f after=%.1f", rightBefore.Bounds.X, rightAfter.Bounds.X)
	}
}

func TestDBViewReactsToDarkThemeToggle(t *testing.T) {
	st := buildTestStore(t)
	state := dbview.NewState(st)
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.SetThemes(ui.LightTheme(), ui.DarkTheme())
		ui.Column().Key("host").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			dbview.View(state, dbview.Options{
				Now: time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC),
			})
		})
	}, 960, 620)
	tt.SetLocale("zh-Hans")
	tt.Frame()

	lightShot := tt.Image()
	tt.SetDark(true)
	tt.Frame()
	darkShot := tt.Image()

	// Sample a clean paper pixel near bottom-right empty area; dark paper (#1F2023)
	// must have much lower RGB luminance than light paper (#FFFFFF).
	lp := lightShot.RGBAAt(900, 560)
	dp := darkShot.RGBAAt(900, 560)
	lightLum := int(lp.R) + int(lp.G) + int(lp.B)
	darkLum := int(dp.R) + int(dp.G) + int(dp.B)
	if !(lightLum > 600 && darkLum < 180) {
		t.Fatalf("expected dark theme switch to darken dbview paper (lightRGBA=%+v darkRGBA=%+v)", lp, dp)
	}

	tt.SetDark(false)
	tt.Frame()
	restoredShot := tt.Image()
	rp := restoredShot.RGBAAt(900, 560)
	if int(rp.R)+int(rp.G)+int(rp.B) <= 600 {
		t.Fatalf("expected light theme restore to brighten paper (restoredRGBA=%+v)", rp)
	}
}
