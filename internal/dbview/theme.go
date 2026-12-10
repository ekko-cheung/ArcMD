// Package dbview draws ArcMD's native Notion-style database views using MyGo's
// immediate-mode UI toolkit. It communicates with the application host solely
// through Options callbacks and never imports internal/app or internal/editor.
package dbview

import (
	"strings"

	"github.com/Ciao1019/ArcMD/internal/database"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Palette holds colors derived from the active paper/chrome ui.Theme so every
// table cell, pill, popover, and border adapts automatically to light and dark mode.
type Palette struct {
	Dark          bool
	Paper         s.Color
	Surface       s.Color
	HeaderBg      s.Color
	RowHover      s.Color
	RowSelected   s.Color
	RowAlt        s.Color
	Border        s.Color
	BorderStrong  s.Color
	Text          s.Color
	TextMuted     s.Color
	Accent        s.Color
	AccentText    s.Color
	AccentSoft    s.Color
	Danger        s.Color
	OnSolid       s.Color
	PopoverBg     s.Color
	PopoverBorder s.Color
	PopoverShadow s.Color
	ShadowEdge    s.Color
}

func paletteOf(t *ui.Theme) Palette {
	if t == nil {
		return Palette{
			Paper:      s.RGB(255, 255, 255),
			Surface:    s.RGB(247, 247, 248),
			HeaderBg:   s.RGB(249, 249, 250),
			Text:       s.RGB(30, 31, 35),
			TextMuted:  s.RGB(115, 118, 128),
			Accent:     s.RGB(59, 130, 246),
			AccentText: s.RGB(255, 255, 255),
			Danger:     s.RGB(220, 38, 38),
			OnSolid:    s.RGB(255, 255, 255),
		}
	}
	accent := t.Accent
	if accent.A == 0 {
		accent = s.RGB(59, 130, 246)
	}
	accentText := t.AccentText
	if accentText.A == 0 {
		accentText = s.RGB(255, 255, 255)
	}
	danger := t.Danger
	if danger.A == 0 {
		danger = StatusDotColor(t.Dark, "red")
	}
	onSolid := s.RGB(255, 255, 255)
	if t.Dark {
		paper := t.Background
		if paper.A == 0 {
			paper = s.Hex("#1F2023")
		}
		return Palette{
			Dark:          true,
			Paper:         paper,
			Surface:       paper.Mix(s.RGB(255, 255, 255), 0.045),
			HeaderBg:      paper.Mix(s.RGB(255, 255, 255), 0.032),
			RowHover:      paper.Mix(s.RGB(255, 255, 255), 0.055),
			RowSelected:   paper.Mix(accent, 0.15),
			RowAlt:        s.RGBA(255, 255, 255, 0.018),
			Border:        s.RGBA(255, 255, 255, 0.085),
			BorderStrong:  s.RGBA(255, 255, 255, 0.16),
			Text:          t.Text,
			TextMuted:     t.TextMuted,
			Accent:        accent,
			AccentText:    accentText,
			AccentSoft:    accent.Alpha(0.16),
			Danger:        danger,
			OnSolid:       onSolid,
			PopoverBg:     paper.Mix(s.RGB(255, 255, 255), 0.032),
			PopoverBorder: s.RGBA(255, 255, 255, 0.12),
			PopoverShadow: s.RGBA(0, 0, 0, 0.52),
			ShadowEdge:    s.RGBA(0, 0, 0, 0.28),
		}
	}
	paper := t.Background
	if paper.A == 0 {
		paper = s.RGB(255, 255, 255)
	}
	return Palette{
		Dark:          false,
		Paper:         paper,
		Surface:       s.RGBA(15, 23, 42, 0.038),
		HeaderBg:      paper.Mix(s.RGB(15, 23, 42), 0.024),
		RowHover:      paper.Mix(s.RGB(15, 23, 42), 0.032),
		RowSelected:   paper.Mix(accent, 0.085),
		RowAlt:        s.RGBA(15, 23, 42, 0.014),
		Border:        s.RGBA(15, 23, 42, 0.075),
		BorderStrong:  s.RGBA(15, 23, 42, 0.15),
		Text:          t.Text,
		TextMuted:     t.TextMuted,
		Accent:        accent,
		AccentText:    accentText,
		AccentSoft:    accent.Alpha(0.11),
		Danger:        danger,
		OnSolid:       onSolid,
		PopoverBg:     s.RGB(255, 255, 255),
		PopoverBorder: s.RGBA(15, 23, 42, 0.10),
		PopoverShadow: s.RGBA(15, 23, 42, 0.14),
		ShadowEdge:    s.RGBA(15, 23, 42, 0.075),
	}
}

type colorPair struct {
	lightBg, lightFg s.Color
	darkBg, darkFg   s.Color
	dotLight         s.Color
	dotDark          s.Color
}

var optionColorMap = map[string]colorPair{
	"default": {
		lightBg: s.RGBA(120, 124, 134, 0.14), lightFg: s.Hex("#474A52"),
		darkBg: s.RGBA(255, 255, 255, 0.10), darkFg: s.Hex("#D4D6DC"),
		dotLight: s.Hex("#8B909A"), dotDark: s.Hex("#9EA3AE"),
	},
	"gray": {
		lightBg: s.RGBA(120, 124, 134, 0.16), lightFg: s.Hex("#4B5563"),
		darkBg: s.RGBA(148, 163, 184, 0.18), darkFg: s.Hex("#CBD5E1"),
		dotLight: s.Hex("#6B7280"), dotDark: s.Hex("#94A3B8"),
	},
	"brown": {
		lightBg: s.RGBA(146, 102, 74, 0.16), lightFg: s.Hex("#6B442E"),
		darkBg: s.RGBA(180, 128, 96, 0.22), darkFg: s.Hex("#E4C1AA"),
		dotLight: s.Hex("#9A6547"), dotDark: s.Hex("#C58D6B"),
	},
	"orange": {
		lightBg: s.RGBA(234, 120, 34, 0.15), lightFg: s.Hex("#9A4709"),
		darkBg: s.RGBA(251, 146, 60, 0.22), darkFg: s.Hex("#FDBA74"),
		dotLight: s.Hex("#EA580C"), dotDark: s.Hex("#FB923C"),
	},
	"yellow": {
		lightBg: s.RGBA(234, 179, 8, 0.18), lightFg: s.Hex("#854D0E"),
		darkBg: s.RGBA(250, 204, 21, 0.20), darkFg: s.Hex("#FDE047"),
		dotLight: s.Hex("#CA8A04"), dotDark: s.Hex("#FACC15"),
	},
	"green": {
		lightBg: s.RGBA(34, 154, 92, 0.14), lightFg: s.Hex("#17643B"),
		darkBg: s.RGBA(52, 211, 153, 0.20), darkFg: s.Hex("#6EE7B7"),
		dotLight: s.Hex("#16A34A"), dotDark: s.Hex("#34D399"),
	},
	"blue": {
		lightBg: s.RGBA(59, 130, 246, 0.14), lightFg: s.Hex("#1D4ED8"),
		darkBg: s.RGBA(96, 165, 250, 0.22), darkFg: s.Hex("#93C5FD"),
		dotLight: s.Hex("#2563EB"), dotDark: s.Hex("#60A5FA"),
	},
	"purple": {
		lightBg: s.RGBA(139, 92, 246, 0.14), lightFg: s.Hex("#5B21B6"),
		darkBg: s.RGBA(167, 139, 250, 0.22), darkFg: s.Hex("#C4B5FD"),
		dotLight: s.Hex("#7C3AED"), dotDark: s.Hex("#A78BFA"),
	},
	"pink": {
		lightBg: s.RGBA(236, 72, 153, 0.14), lightFg: s.Hex("#9D174D"),
		darkBg: s.RGBA(244, 114, 182, 0.22), darkFg: s.Hex("#F9A8D4"),
		dotLight: s.Hex("#DB2777"), dotDark: s.Hex("#F472B6"),
	},
	"red": {
		lightBg: s.RGBA(239, 68, 68, 0.14), lightFg: s.Hex("#B91C1C"),
		darkBg: s.RGBA(248, 113, 113, 0.22), darkFg: s.Hex("#FCA5A5"),
		dotLight: s.Hex("#DC2626"), dotDark: s.Hex("#F87171"),
	},
}

// TagColors returns the pill background and foreground colors for a Notion option color name.
func TagColors(dark bool, name string) (bg, fg s.Color) {
	p, ok := optionColorMap[name]
	if !ok {
		p = optionColorMap["default"]
	}
	if dark {
		return p.darkBg, p.darkFg
	}
	return p.lightBg, p.lightFg
}

// StatusDotColor returns a crisp dot indicator color for PropStatus pills.
func StatusDotColor(dark bool, name string) s.Color {
	p, ok := optionColorMap[name]
	if !ok {
		p = optionColorMap["default"]
	}
	if dark {
		return p.dotDark
	}
	return p.dotLight
}

// RowTintColor returns a subtle conditional background tint and matching accent
// color for a Notion color token.
func RowTintColor(dark bool, name string) (bg, accent s.Color) {
	accent = StatusDotColor(dark, name)
	if dark {
		return accent.Alpha(0.16), accent
	}
	return accent.Alpha(0.10), accent
}

func tintedRowBackground(pal Palette, res *database.QueryResult, recID string) (bg, accent s.Color, ok bool) {
	if res == nil || len(res.RowColors) == 0 || recID == "" {
		return s.Color{}, s.Color{}, false
	}
	colName := strings.TrimSpace(res.RowColors[recID])
	if colName == "" || colName == "default" {
		return s.Color{}, s.Color{}, false
	}
	accent = StatusDotColor(pal.Dark, colName)
	ratio := float32(0.09)
	if pal.Dark {
		ratio = 0.15
	}
	// Keep row/card fill opaque so floating frozen table columns never bleed through.
	return pal.Paper.Mix(accent, ratio), accent, true
}

type beTableColors struct {
	cardBg              s.Color
	headerBg            s.Color
	footerBg            s.Color
	border              s.Color
	rowBorder           s.Color
	rowHover            s.Color
	rowSelected         s.Color
	primary             s.Color
	primaryFg           s.Color
	primaryHover        s.Color
	checkboxBorder      s.Color
	checkboxBorderHover s.Color
	grip                s.Color
	chevronMuted        s.Color
	resizeHover         s.Color
	metaInk             s.Color
}

func beTablePalette(pal Palette) beTableColors {
	primary := pal.Accent
	if primary.A == 0 {
		primary = s.RGB(59, 130, 246)
	}
	primaryFg := pal.AccentText
	if primaryFg.A == 0 {
		primaryFg = s.RGB(255, 255, 255)
	}
	onSolid := pal.OnSolid
	if onSolid.A == 0 {
		onSolid = s.RGB(255, 255, 255)
	}
	if pal.Dark {
		card := pal.Paper.Mix(s.RGB(255, 255, 255), 0.018)
		return beTableColors{
			cardBg:              card,
			headerBg:            pal.Paper.Mix(s.RGB(255, 255, 255), 0.042),
			footerBg:            pal.Paper.Mix(s.RGB(255, 255, 255), 0.030),
			border:              pal.Border,
			rowBorder:           pal.Border.Alpha(0.05),
			rowHover:            card.Mix(s.RGB(255, 255, 255), 0.042),
			rowSelected:         card.Mix(primary, 0.14),
			primary:             primary,
			primaryFg:           primaryFg,
			primaryHover:        primary.Mix(onSolid, 0.14),
			checkboxBorder:      s.RGBA(161, 161, 170, 0.36),
			checkboxBorderHover: s.Hex("#A1A1AA"),
			grip:                s.RGBA(161, 161, 170, 0.45),
			chevronMuted:        s.RGBA(161, 161, 170, 0.42),
			resizeHover:         primary.Alpha(0.42),
			metaInk:             pal.TextMuted,
		}
	}
	card := pal.Paper
	return beTableColors{
		cardBg:              card,
		headerBg:            card.Mix(s.RGB(15, 23, 42), 0.026),
		footerBg:            card.Mix(s.RGB(15, 23, 42), 0.018),
		border:              pal.Border,
		rowBorder:           pal.Border.Alpha(0.05),
		rowHover:            card.Mix(s.RGB(15, 23, 42), 0.028),
		rowSelected:         card.Mix(primary, 0.08),
		primary:             primary,
		primaryFg:           primaryFg,
		primaryHover:        primary.Mix(onSolid, 0.14),
		checkboxBorder:      s.RGBA(100, 116, 139, 0.36),
		checkboxBorderHover: s.Hex("#64748B"),
		grip:                s.RGBA(100, 116, 139, 0.48),
		chevronMuted:        s.RGBA(100, 116, 139, 0.42),
		resizeHover:         primary.Alpha(0.38),
		metaInk:             pal.TextMuted,
	}
}

type bePillPair struct {
	lightBg, lightFg s.Color
	darkBg, darkFg   s.Color
}

var bePillColorMap = map[string]bePillPair{
	"default": {
		lightBg: s.RGBA(113, 113, 122, 0.11), lightFg: s.Hex("#3F3F46"),
		darkBg: s.RGBA(161, 161, 170, 0.14), darkFg: s.Hex("#D4D4D8"),
	},
	"gray": {
		lightBg: s.RGBA(113, 113, 122, 0.12), lightFg: s.Hex("#52525B"),
		darkBg: s.RGBA(161, 161, 170, 0.16), darkFg: s.Hex("#D4D4D8"),
	},
	"brown": {
		lightBg: s.RGBA(180, 83, 9, 0.11), lightFg: s.Hex("#92400E"),
		darkBg: s.RGBA(217, 119, 6, 0.18), darkFg: s.Hex("#FCD34D"),
	},
	"orange": {
		lightBg: s.RGBA(245, 158, 11, 0.14), lightFg: s.Hex("#B45309"),
		darkBg: s.RGBA(245, 158, 11, 0.14), darkFg: s.Hex("#FBBF24"),
	},
	"yellow": {
		lightBg: s.RGBA(234, 179, 8, 0.15), lightFg: s.Hex("#A16207"),
		darkBg: s.RGBA(250, 204, 21, 0.15), darkFg: s.Hex("#FDE047"),
	},
	"green": {
		lightBg: s.RGBA(16, 185, 129, 0.12), lightFg: s.Hex("#059669"),
		darkBg: s.RGBA(16, 185, 129, 0.14), darkFg: s.Hex("#34D399"),
	},
	"blue": {
		lightBg: s.RGBA(59, 130, 246, 0.12), lightFg: s.Hex("#2563EB"),
		darkBg: s.RGBA(59, 130, 246, 0.16), darkFg: s.Hex("#60A5FA"),
	},
	"purple": {
		lightBg: s.RGBA(139, 92, 246, 0.12), lightFg: s.Hex("#7C3AED"),
		darkBg: s.RGBA(139, 92, 246, 0.18), darkFg: s.Hex("#C4B5FD"),
	},
	"pink": {
		lightBg: s.RGBA(236, 72, 153, 0.12), lightFg: s.Hex("#DB2777"),
		darkBg: s.RGBA(236, 72, 153, 0.16), darkFg: s.Hex("#F472B6"),
	},
	"red": {
		lightBg: s.RGBA(244, 63, 94, 0.12), lightFg: s.Hex("#E11D48"),
		darkBg: s.RGBA(244, 63, 94, 0.14), darkFg: s.Hex("#FB7185"),
	},
}

func bePillColors(dark bool, colorName string) (bg, fg s.Color) {
	key := strings.ToLower(strings.TrimSpace(colorName))
	if key == "" {
		key = "default"
	}
	pair, ok := bePillColorMap[key]
	if !ok {
		pair = bePillColorMap["default"]
	}
	if dark {
		return pair.darkBg, pair.darkFg
	}
	return pair.lightBg, pair.lightFg
}

type dfEventColor struct {
	bg           s.Color
	selectedBg   s.Color
	line         s.Color
	text         s.Color
	selectedText s.Color
}

var dayflowEventPaletteMap = map[string]struct {
	light dfEventColor
	dark  dfEventColor
}{
	"blue": {
		light: dfEventColor{
			bg: s.Hex("#EFF6FF"), selectedBg: s.Hex("#3B82F6"),
			line: s.Hex("#3B82F6"), text: s.Hex("#1E3A8A"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(30, 64, 175, 0.42), selectedBg: s.Hex("#2563EB"),
			line: s.Hex("#60A5FA"), text: s.Hex("#DBEAFE"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"green": {
		light: dfEventColor{
			bg: s.Hex("#F0FDF4"), selectedBg: s.Hex("#10B981"),
			line: s.Hex("#10B981"), text: s.Hex("#064E3B"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(4, 120, 87, 0.42), selectedBg: s.Hex("#059669"),
			line: s.Hex("#34D399"), text: s.Hex("#D1FAE5"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"purple": {
		light: dfEventColor{
			bg: s.Hex("#FAF5FF"), selectedBg: s.Hex("#8B5CF6"),
			line: s.Hex("#8B5CF6"), text: s.Hex("#5B21B6"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(109, 40, 217, 0.42), selectedBg: s.Hex("#7C3AED"),
			line: s.Hex("#A78BFA"), text: s.Hex("#EDE9FE"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"yellow": {
		light: dfEventColor{
			bg: s.Hex("#FEFCE8"), selectedBg: s.Hex("#F59E0B"),
			line: s.Hex("#F59E0B"), text: s.Hex("#78350F"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(180, 83, 9, 0.42), selectedBg: s.Hex("#D97706"),
			line: s.Hex("#FBBF24"), text: s.Hex("#FEF3C7"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"red": {
		light: dfEventColor{
			bg: s.Hex("#FEF2F2"), selectedBg: s.Hex("#EF4444"),
			line: s.Hex("#EF4444"), text: s.Hex("#7F1D1D"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(185, 28, 28, 0.42), selectedBg: s.Hex("#DC2626"),
			line: s.Hex("#F87171"), text: s.Hex("#FEE2E2"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"orange": {
		light: dfEventColor{
			bg: s.Hex("#FFF7ED"), selectedBg: s.Hex("#F97316"),
			line: s.Hex("#F97316"), text: s.Hex("#7C2D12"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(194, 65, 12, 0.42), selectedBg: s.Hex("#EA580C"),
			line: s.Hex("#FB923C"), text: s.Hex("#FED7AA"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"pink": {
		light: dfEventColor{
			bg: s.Hex("#FDF2F8"), selectedBg: s.Hex("#EC4899"),
			line: s.Hex("#EC4899"), text: s.Hex("#831843"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(190, 24, 93, 0.42), selectedBg: s.Hex("#DB2777"),
			line: s.Hex("#F472B6"), text: s.Hex("#FCE7F3"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"brown": {
		light: dfEventColor{
			bg: s.Hex("#FBF6F1"), selectedBg: s.Hex("#B45309"),
			line: s.Hex("#B45309"), text: s.Hex("#713F12"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(146, 64, 14, 0.42), selectedBg: s.Hex("#B45309"),
			line: s.Hex("#D97706"), text: s.Hex("#FDE68A"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"gray": {
		light: dfEventColor{
			bg: s.Hex("#F3F4F6"), selectedBg: s.Hex("#64748B"),
			line: s.Hex("#64748B"), text: s.Hex("#334155"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(71, 85, 105, 0.42), selectedBg: s.Hex("#475569"),
			line: s.Hex("#94A3B8"), text: s.Hex("#E2E8F0"), selectedText: s.RGB(255, 255, 255),
		},
	},
	"default": {
		light: dfEventColor{
			bg: s.Hex("#F0FDFA"), selectedBg: s.Hex("#14B8A6"),
			line: s.Hex("#14B8A6"), text: s.Hex("#134E4A"), selectedText: s.RGB(255, 255, 255),
		},
		dark: dfEventColor{
			bg: s.RGBA(15, 118, 110, 0.42), selectedBg: s.Hex("#0D9488"),
			line: s.Hex("#2DD4BF"), text: s.Hex("#CCFBF1"), selectedText: s.RGB(255, 255, 255),
		},
	},
}

func dayflowEventColors(dark bool, colorName string) dfEventColor {
	key := strings.ToLower(strings.TrimSpace(colorName))
	if key == "" {
		key = "blue"
	}
	pair, ok := dayflowEventPaletteMap[key]
	if !ok {
		pair = dayflowEventPaletteMap["blue"]
	}
	if dark {
		return pair.dark
	}
	return pair.light
}

type dfCalChrome struct {
	todayBg         s.Color
	todayFg         s.Color
	weekendBg       s.Color
	nowLine         s.Color
	nowBadgeBg      s.Color
	nowBadgeFg      s.Color
	gridLine        s.Color
	subGridLine     s.Color
	segTrackBg      s.Color
	segActiveBg     s.Color
	headerBtnBg     s.Color
	headerBtnBorder s.Color
	cellOutBg       s.Color
	cellSelectedBg  s.Color
	sidebarBg       s.Color
	catProp         *database.Property
}

func dfCalendarPalette(pal Palette) dfCalChrome {
	nowCol := pal.Danger
	if nowCol.A == 0 {
		nowCol = StatusDotColor(pal.Dark, "red")
	}
	onSolid := pal.OnSolid
	if onSolid.A == 0 {
		onSolid = s.RGB(255, 255, 255)
	}
	todayBg := pal.Text
	if pal.Dark {
		if todayBg.A == 0 {
			todayBg = s.Hex("#E3E4E7")
		}
		return dfCalChrome{
			todayBg:         todayBg,
			todayFg:         pal.Paper,
			weekendBg:       pal.Paper.Mix(s.RGB(255, 255, 255), 0.024),
			nowLine:         nowCol,
			nowBadgeBg:      nowCol,
			nowBadgeFg:      onSolid,
			gridLine:        pal.Border,
			subGridLine:     pal.Border.Alpha(0.045),
			segTrackBg:      pal.Surface,
			segActiveBg:     pal.Paper.Mix(s.RGB(255, 255, 255), 0.12),
			headerBtnBg:     pal.Surface,
			headerBtnBorder: pal.BorderStrong,
			cellOutBg:       pal.Paper.Mix(s.RGB(0, 0, 0), 0.16),
			cellSelectedBg:  pal.RowSelected,
			sidebarBg:       pal.HeaderBg,
		}
	}
	if todayBg.A == 0 {
		todayBg = s.Hex("#18181B")
	}
	return dfCalChrome{
		todayBg:         todayBg,
		todayFg:         pal.Paper,
		weekendBg:       pal.Accent.Alpha(0.032),
		nowLine:         nowCol,
		nowBadgeBg:      nowCol,
		nowBadgeFg:      onSolid,
		gridLine:        pal.Border,
		subGridLine:     pal.Border.Alpha(0.035),
		segTrackBg:      pal.Surface,
		segActiveBg:     pal.Paper,
		headerBtnBg:     pal.Paper,
		headerBtnBorder: pal.BorderStrong,
		cellOutBg:       pal.Paper.Mix(s.RGB(15, 23, 42), 0.022),
		cellSelectedBg:  pal.RowSelected,
		sidebarBg:       pal.HeaderBg,
	}
}

var boardAvatarPalette = []s.Color{
	s.Hex("#3B82F6"),
	s.Hex("#8B5CF6"),
	s.Hex("#10B981"),
	s.Hex("#F59E0B"),
	s.Hex("#EC4899"),
	s.Hex("#0EA5E9"),
	s.Hex("#EA580C"),
	s.Hex("#14B8A6"),
}

func personAvatarColor(name string) s.Color {
	h := 0
	for _, r := range name {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return boardAvatarPalette[h%len(boardAvatarPalette)]
}

func solidAvatarTextColor() s.Color {
	return s.RGB(255, 255, 255)
}

func priorityLevelAndColor(pal Palette, valText string, opt database.SelectOption) (bars int, color s.Color) {
	low := strings.ToLower(strings.TrimSpace(valText))
	switch {
	case strings.Contains(low, "p0") || strings.Contains(low, "紧急") || strings.Contains(low, "high") || strings.Contains(low, "高"):
		return 3, StatusDotColor(pal.Dark, "red")
	case strings.Contains(low, "p1") || strings.Contains(low, "medium") || strings.Contains(low, "中"):
		return 2, StatusDotColor(pal.Dark, "yellow")
	case strings.Contains(low, "p2") || strings.Contains(low, "p3") || strings.Contains(low, "low") || strings.Contains(low, "低"):
		return 1, StatusDotColor(pal.Dark, "green")
	default:
		if opt.Color == "" || opt.Color == "default" {
			if pal.TextMuted.A != 0 {
				return 2, pal.TextMuted
			}
			return 2, StatusDotColor(pal.Dark, "gray")
		}
		return 2, StatusDotColor(pal.Dark, opt.Color)
	}
}
