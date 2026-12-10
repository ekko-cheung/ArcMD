// Package uitest drives ArcMD's in-window controls in headless UI tests.
package uitest

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func menuItem(item ui.AccessInfo) bool {
	return item.Role == ui.RoleMenuItem || item.Role == ui.RoleMenuItemCheckBox || item.Role == ui.RoleMenuItemRadio
}

func Menu(tt *ui.Tester) []string {
	if labels := tt.Menu(); labels != nil {
		return labels
	}
	var labels []string
	for _, item := range tt.AccessAll() {
		if menuItem(item) {
			labels = append(labels, item.Name)
		}
	}
	return labels
}

func ChooseMenuItem(tt *ui.Tester, path ...string) error {
	if tt.SystemMenu() != nil {
		return tt.ChooseMenuItem(path...)
	}
	for _, label := range path {
		found := false
		var panel ui.Rect
		for _, item := range tt.AccessAll() {
			if item.Role == ui.RoleMenu {
				panel = item.Bounds
			}
			if menuItem(item) && item.Name == label {
				if item.Disabled {
					return fmt.Errorf("menu item %q is disabled", label)
				}
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("menu item %q missing from %q", label, Menu(tt))
		}
		if err := tt.Click(label); err != nil {
			// A long context menu can open against the window edge. Scroll
			// inside its panel until the item's center is reachable.
			row, ok := tt.Find(label)
			if !ok || panel.H <= 0 {
				return err
			}
			center := panel.Center()
			tt.Scroll(center, 0, row.Center().Y-center.Y)
			tt.Frame()
			if err := tt.Click(label); err != nil {
				return err
			}
		}
	}
	return nil
}

func CloseMenu(tt *ui.Tester) {
	if tt.SystemMenu() != nil {
		tt.CloseMenu()
		return
	}
	if len(Menu(tt)) > 0 {
		tt.Key(0, ui.KeyEscape)
	}
}
