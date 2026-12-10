package essays

import (
	"embed"
	"io/fs"
	"math"
	"path"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed icons/*.svg
var workspaceIconFiles embed.FS

var workspaceIcons = loadWorkspaceIcons()

func loadWorkspaceIcons() map[string]*ui.SVG {
	result := make(map[string]*ui.SVG)
	files, err := fs.Glob(workspaceIconFiles, "icons/*.svg")
	if err != nil {
		panic(err)
	}
	for _, name := range files {
		data, err := workspaceIconFiles.ReadFile(name)
		if err != nil {
			panic(err)
		}
		result[strings.TrimSuffix(path.Base(name), ".svg")] = ui.MustParseSVG(data)
	}
	return result
}

type workspacePalette struct {
	theme                                        ui.Theme
	sidebar, list, search, secondary, ring, tint style.Color
}

var lightWorkspace = newWorkspacePalette(false)
var darkWorkspace = newWorkspacePalette(true)

func newWorkspacePalette(dark bool) workspacePalette {
	t := *ui.LightTheme()
	t.Background, t.Text = style.Hex("#ffffff"), style.Hex("#1d2129")
	t.TextMuted, t.Border = style.Hex("#626b7b"), style.Hex("#e6e8ed")
	t.Accent, t.AccentText, t.Danger = style.Hex("#405ed8"), style.Hex("#ffffff"), style.Hex("#c8323c")
	t.SurfaceHover = style.Hex("#0f172a").Alpha(.05)
	p := workspacePalette{sidebar: style.Hex("#f2f3f7"), list: style.Hex("#fafbfc"), search: t.Background,
		secondary: style.Hex("#4e5663"), ring: style.Hex("#4f6df5")}
	p.tint = p.ring.Alpha(.12)
	if dark {
		t = *ui.DarkTheme()
		t.Background, t.Text = style.Hex("#1f2329"), style.Hex("#ffffff").Alpha(.92)
		t.TextMuted, t.Border = style.Hex("#ffffff").Alpha(.38), style.Hex("#ffffff").Alpha(.06)
		t.Accent, t.AccentText, t.Danger = style.Hex("#5b8def"), style.Hex("#10131c"), style.Hex("#ff6369")
		t.SurfaceHover = style.Hex("#ffffff").Alpha(.04)
		p.sidebar, p.list, p.search = style.Hex("#14161a"), style.Hex("#1a1d22"), style.Hex("#15181c")
		p.secondary, p.ring = style.Hex("#ffffff").Alpha(.60), style.Hex("#5b8def")
		p.tint = p.ring.Alpha(.14)
	}
	t.Radius, t.FontSize = 6, 13
	t.Surface = t.Background
	t.SurfacePressed, t.Selection, t.Focus = p.tint, p.ring.Alpha(.30), p.ring
	t.Scrollbar = t.TextMuted.Alpha(.40)
	t.AccentHover, t.AccentPressed, t.InactiveAccent = t.Accent, t.Accent, t.Accent
	p.theme = t
	return p
}

func (a *app) workspacePalette(c *ui.Context) *workspacePalette {
	switch a.settings.Appearance {
	case "dark":
		return &darkWorkspace
	case "light":
		return &lightWorkspace
	default:
		if c.Theme().Dark {
			return &darkWorkspace
		}
		return &lightWorkspace
	}
}

func workspaceIcon(c *ui.Context, name string, color style.Color, size float32) {
	ui.Icon(workspaceIcons[name]).Style(style.Size(style.Px(size), style.Px(size)), style.Shrink(0), style.TextColor(color)).AccessHidden(true)
}

func ghost(c *ui.Context, label string, selected bool, p *workspacePalette) ui.Element {
	button := ui.ButtonBase().Label(label).Style(style.Radius(6))
	switch {
	case selected:
		button.Style(style.Background(p.tint))
	default:
		button.Style(style.Background(style.Transparent), style.Hover(style.Background(p.theme.SurfaceHover)))
	}
	return button
}

func iconButton(c *ui.Context, name, label string, color style.Color, p *workspacePalette) ui.Element {
	button := ghost(c, label, false, p).Style(style.Size(24, 24)).Style(style.Shrink(0)).Style(style.Align(style.Center), style.Justify(style.Center)).Tooltip(label)
	button.Children(func() {
		workspaceIcon(ui.Current(), name, color, 15)
	})
	return button
}

var workspaceIconChoices = []struct{ name, title string }{
	{"", "Default"}, {"archive", "Archive"}, {"book-open", "Book"},
	{"bookmark", "Bookmark"}, {"briefcase", "Briefcase"}, {"check", "Check"},
	{"clock", "Clock"}, {"code", "Code"}, {"file-text", "Document"},
	{"flag", "Flag"}, {"folder", "Folder"}, {"heart", "Heart"}, {"house", "Home"},
	{"lightbulb", "Lightbulb"}, {"pause", "Pause"}, {"play", "Play"}, {"rocket", "Rocket"},
	{"graduation-cap", "School"}, {"star", "Star"}, {"target", "Target"}, {"x", "X"}, {"zap", "Zap"},
}

func workspaceIconPicker(c *ui.Context, value *string, fallback string, p *workspacePalette) {
	title := "Default"
	current := strings.TrimPrefix(*value, "lucide:")
	for _, icon := range workspaceIconChoices {
		if current == icon.name {
			title = icon.title
			break
		}
	}
	button := ghost(c, "Icon: "+title, false, p).Style(style.Height(30)).Style(style.PaddingX(8)).Style(style.BorderWidth(1), style.BorderColor(p.theme.Border))
	button.Children(func() {
		ui.Row().Style(style.Align(style.Center)).Style(style.Gap(8)).Children(func() {
			workspaceIcon(ui.Current(), resolvedIcon(current, fallback), p.secondary, 15)
			ui.Text(title)
			workspaceIcon(ui.Current(), "chevron-down", p.theme.TextMuted, 12)
		})
	})
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, icon := range workspaceIconChoices {
			icon := icon
			m.Item(icon.title).Checked(current == icon.name).OnClick(func() { *value = icon.name })
		}
	})
}

// Match the Rust theme's HSL limits while preserving each label's hue.
func toneMetadata(color style.Color, minLight, maxLight float64) style.Color {
	r, g, b := float64(color.R)/255, float64(color.G)/255, float64(color.B)/255
	lo, hi := min(r, g, b), max(r, g, b)
	delta := hi - lo
	light := (hi + lo) / 2
	hue, saturation := 0.0, 0.0
	if delta != 0 {
		saturation = min(.42, delta/(1-math.Abs(2*light-1)))
		switch hi {
		case r:
			hue = (g - b) / delta
		case g:
			hue = (b-r)/delta + 2
		default:
			hue = (r-g)/delta + 4
		}
	}
	light = min(max(light, minLight), maxLight)
	chroma := (1 - math.Abs(2*light-1)) * saturation
	channel := func(offset float64) uint8 {
		k := math.Mod(offset+2*hue+12, 12)
		return uint8(math.Round(255 * (light - chroma/2*max(-1, min(k-3, 9-k, 1)))))
	}
	return style.RGB(channel(0), channel(8), channel(4))
}
