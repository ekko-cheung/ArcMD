package dbview

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// High-FPS motion tokens tuned to match ArcMD's editor and sidebar physics:
// crisp critically/lightly-damped springs and smooth deceleration curves.
var (
	dbEaseOut       = ui.CubicBezier(0.16, 1, 0.3, 1)
	dbSpringSnappy  = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.06}}
	dbSpringList    = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.0}}
	dbSpringCard    = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.05}}
	dbSpringPress   = ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 32, Mass: 0.55}}
	dbPopoverMotion = style.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: dbEaseOut}, ExitDuration: 100 * time.Millisecond, ExitEase: ui.EaseIn, Colors: true, Opacity: true, Pose: true, Flip: true}), style.Enter(style.Y(-6), style.Scale(0.97), style.Opacity(0)), style.Exit(style.Y(-4), style.Scale(0.98), style.Opacity(0)))
)

const (
	dbDragLiftDur   = 130 * time.Millisecond
	dbDragSettleDur = 220 * time.Millisecond
	dbCreatePulse   = 620 * time.Millisecond
)

// Matched-geometry keys for MyGo's native Match / Fly spring transitions.
type viewTabPillMatch struct{}
type calModePillMatch struct{}
type chartKindPillMatch struct{}

type dbDragKind uint8

const (
	dragKindNone dbDragKind = iota
	dragKindCard
	dragKindRow
	dragKindCol
	dragKindGroup
	dragKindEvent
)

type dbDragPreview struct {
	active        bool
	seenThisFrame bool
	kind          dbDragKind
	id            string
	title         string
	subtitle      string
	accent        style.Color
	hasAccent     bool
	cardW, cardH  float32
	grabX, grabY  float32
	x, y          float32
	prevX         float32
	tilt          float32
	started       time.Time
	lastAt        time.Time
}

type dbDragSettle struct {
	active       bool
	hasTarget    bool
	kind         dbDragKind
	id           string
	title        string
	subtitle     string
	accent       style.Color
	hasAccent    bool
	fromX, fromY float32
	fromW, fromH float32
	toRect       ui.Rect
	started      time.Time
}

type dragTargetKey struct {
	kind dbDragKind
	id   string
}

// dbMotionState holds transient 120fps motion state for one database workspace:
// lifted floating drag previews, drop settle glides, and creation pulses.
type dbMotionState struct {
	loop            *ui.FrameLoop
	pointer         ui.Point
	now             time.Time
	reduceMotion    bool
	suppressOverlay bool
	drag            dbDragPreview
	settle          dbDragSettle
	targets         map[dragTargetKey]ui.Element
	created         map[string]time.Time
}

// TrackCreated records a newly created record ID so views animate its entry
// and display a soft accent shimmer pulse.
func (m *dbMotionState) TrackCreated(recID string) {
	if m == nil || recID == "" || m.reduceMotion {
		return
	}
	c := ui.Current()
	now := c.Now()
	if m.created == nil {
		m.created = make(map[string]time.Time, 8)
	}
	m.created[recID] = now
	c.After(dbCreatePulse, func() {
		if m.created[recID] == now {
			delete(m.created, recID)
		}
	})
}

// IsRecentlyCreated reports whether recID was just created within the entry
// window (safe to trigger one-shot Enter animations inside virtualized lists).
func (m *dbMotionState) IsRecentlyCreated(recID string, now time.Time) bool {
	if m == nil || m.reduceMotion || recID == "" || len(m.created) == 0 {
		return false
	}
	at, ok := m.created[recID]
	if !ok {
		return false
	}
	if now.IsZero() {
		now = m.now
	}
	return now.Sub(at) < dbCreatePulse
}

// pulseAlpha returns a smooth 1->0 highlight intensity for a freshly created
// record and requests animation frames until settled.
func (m *dbMotionState) drawPulse(el ui.Element, recID string, radius float32, accent style.Color) {
	at, ok := m.created[recID]
	if !ok {
		return
	}
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		elapsed := p.Now().Sub(at)
		if p.Preferences().ReduceMotion || elapsed >= dbCreatePulse {
			if m.created[recID] == at {
				delete(m.created, recID)
			}
			return
		}
		pulse := 1 - dbEaseOut(clampF32(float32(elapsed)/float32(dbCreatePulse), 0, 1))
		paintCreationPulse(p, r, radius, pulse, accent)
		p.RepaintNext()
	})
}

func (m *dbMotionState) animate() {
	if m.loop != nil {
		m.loop.Start()
	}
}

func (m *dbMotionState) beginFrame() {
	c := ui.Current()
	if m == nil {
		return
	}
	m.suppressOverlay = false
	m.now = c.Now()
	m.reduceMotion = c.Preferences().ReduceMotion

	if m.reduceMotion {
		m.settle = dbDragSettle{}
		if len(m.created) > 0 {
			clear(m.created)
		}
		return
	}
	if m.settle.active {
		if m.now.Sub(m.settle.started) >= dbDragSettleDur {
			m.settle = dbDragSettle{}
		}
	}
}

// trackDrag monitors a draggable element and keeps the lifted floating preview
// synchronized with the live pointer at 120fps. Returns true while el is being dragged.
func (m *dbMotionState) trackDrag(
	el ui.Element,
	kind dbDragKind,
	id, title, subtitle string,
	accent style.Color,
	hasAccent bool,
) bool {
	c := ui.Current()
	if m == nil {
		return false
	}
	update := func() {
		now := c.Now()
		px, py := m.pointer.X, m.pointer.Y
		g := &m.drag
		if !g.active || g.id != id || g.kind != kind {
			rb := el.Bounds()
			if rb.W <= 0 {
				rb.W = 240
			}
			if rb.H <= 0 {
				rb.H = 44
			}
			gx := clampF32(px-rb.X, 12, max(12, rb.W-12))
			gy := clampF32(py-rb.Y, 8, max(8, rb.H-8))
			*g = dbDragPreview{
				active:        true,
				seenThisFrame: true,
				kind:          kind,
				id:            id,
				title:         strings.TrimSpace(title),
				subtitle:      strings.TrimSpace(subtitle),
				accent:        accent,
				hasAccent:     hasAccent,
				cardW:         rb.W,
				cardH:         rb.H,
				grabX:         gx,
				grabY:         gy,
				x:             px - gx,
				y:             py - gy,
				prevX:         px,
				tilt:          0,
				started:       now,
				lastAt:        now,
			}
			m.settle = dbDragSettle{}
		} else {
			dt := float32(now.Sub(g.lastAt).Seconds())
			if m.reduceMotion {
				g.tilt = 0
			} else if dt > 0.001 && dt < 0.2 {
				vx := (px - g.prevX) / dt
				targetTilt := clampF32(vx*0.0032, -2.6, 2.6)
				alpha := 1 - float32(math.Exp(-float64(dt)/0.055))
				g.tilt += (targetTilt - g.tilt) * alpha
			} else {
				g.tilt *= 0.85
			}
			g.prevX = px
			g.lastAt = now
			g.x = px - g.grabX
			g.y = py - g.grabY
			g.seenThisFrame = true
			if t := strings.TrimSpace(title); t != "" {
				g.title = t
			}
		}
		m.animate()
	}
	el.OnPointer(func(ev ui.PointerEvent) {
		m.pointer = ev.Window
		if ev.Kind == ui.PointerMove && m.isDragging(kind, id) {
			update()
		}
	})
	el.OnDragging(func(active bool) {
		if active {
			update()
			return
		}
		if m.isDragging(kind, id) {
			m.drag.seenThisFrame = false
			m.animate()
		}
	})
	if m.targets == nil {
		m.targets = make(map[dragTargetKey]ui.Element, 16)
	}
	m.targets[dragTargetKey{kind, id}] = el
	if m.isSettling(kind, id) && el.Valid() {
		m.settle.toRect = el.Bounds()
		m.settle.hasTarget = m.settle.toRect.W > 0 && m.settle.toRect.H > 0
	}
	return m.isDragging(kind, id)
}

func (m *dbMotionState) isSettling(kind dbDragKind, id string) bool {
	return m != nil && m.settle.active && m.settle.kind == kind && m.settle.id == id
}

func (m *dbMotionState) isDragging(kind dbDragKind, id string) bool {
	return m != nil && m.drag.active && m.drag.kind == kind && m.drag.id == id
}

func (m *dbMotionState) finishFrame(pal Palette) {
	c := ui.Current()
	if m == nil {
		return
	}
	now := c.Now()

	// Release transition: drag ended this frame -> start smooth settle glide
	// (skipped immediately when ReduceMotion is enabled).
	if m.drag.active && !m.drag.seenThisFrame {
		if m.reduceMotion || c.Preferences().ReduceMotion {
			m.drag = dbDragPreview{}
			m.settle = dbDragSettle{}
			return
		}
		g := m.drag
		m.settle = dbDragSettle{
			active:    true,
			kind:      g.kind,
			id:        g.id,
			title:     g.title,
			subtitle:  g.subtitle,
			accent:    g.accent,
			hasAccent: g.hasAccent,
			fromX:     g.x,
			fromY:     g.y,
			fromW:     g.cardW,
			fromH:     g.cardH,
			started:   now,
		}
		m.drag = dbDragPreview{}
		m.animate()
		return
	}

	if m.settle.active {
		if !m.settle.hasTarget {
			if el, ok := m.targets[dragTargetKey{m.settle.kind, m.settle.id}]; ok && el.Valid() {
				r := el.LayoutBounds()
				if r.W <= 0 || r.H <= 0 {
					r = el.Bounds()
				}
				if r.W > 0 && r.H > 0 {
					m.settle.toRect = r
					m.settle.hasTarget = true
				}
			}
		}
	}
	if m.suppressOverlay {
		return
	}

	switch {
	case m.drag.active:
		g := &m.drag
		lift := float32(1)
		tilt := g.tilt
		if m.reduceMotion || c.Preferences().ReduceMotion {
			lift, tilt = 0, 0
		} else {
			elapsed := now.Sub(g.started)
			if elapsed < dbDragLiftDur {
				lift = dbEaseOut(clampF32(float32(elapsed)/float32(dbDragLiftDur), 0, 1))
				m.animate()
			}
			if math.Abs(float64(tilt)) > 0.05 {
				m.animate()
			}
		}
		ui.Overlay(func() {
			renderFloatingDragOverlay(g.kind, g.x, g.y, g.cardW, g.cardH, lift, tilt, g.title, g.subtitle, g.accent, g.hasAccent, pal)
		})

	case m.settle.active:
		s := &m.settle
		elapsed := now.Sub(s.started)
		if !s.hasTarget {
			// Wait one frame for the landed element to report its new bounds.
			if elapsed > 80*time.Millisecond {
				m.settle = dbDragSettle{}
				return
			}
			m.animate()
			ui.Overlay(func() {
				renderFloatingDragOverlay(s.kind, s.fromX, s.fromY, s.fromW, s.fromH, 0.85, 0, s.title, s.subtitle, s.accent, s.hasAccent, pal)
			})
			return
		}
		if elapsed >= dbDragSettleDur {
			m.settle = dbDragSettle{}
			return
		}
		m.animate()
		k := dbEaseOut(clampF32(float32(elapsed)/float32(dbDragSettleDur), 0, 1))
		x := s.fromX + (s.toRect.X-s.fromX)*k
		y := s.fromY + (s.toRect.Y-s.fromY)*k
		w := s.fromW + (s.toRect.W-s.fromW)*k
		h := s.fromH + (s.toRect.H-s.fromH)*k
		lift := 1 - k
		ui.Overlay(func() {
			renderFloatingDragOverlay(s.kind, x, y, w, h, lift, 0, s.title, s.subtitle, s.accent, s.hasAccent, pal)
		})
	}
}

func renderFloatingDragOverlay(
	kind dbDragKind,
	x, y, w, h, lift, tilt float32,
	title, subtitle string,
	accent style.Color,
	hasAccent bool,
	pal Palette,
) {
	if title == "" {
		title = "…"
	}
	fill := pal.PopoverBg.Alpha(0.96)
	rim := pal.BorderStrong
	if hasAccent {
		rim = accent.Alpha(0.45)
	}
	shadowCol := pal.PopoverShadow

	switch kind {
	case dragKindCol, dragKindGroup:
		pillW := clampF32(w, 104, 240)
		pillH := float32(36)
		box := ui.Row().Key("db-drag-pill").Style(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Padding(0, 12), style.Radius(9), style.Gap(7), style.Align(style.Center), style.Background(fill), style.BorderWidth(1), style.BorderColor(rim), style.Shadow(style.BoxShadow{X: 0, Y: 4 + 10*lift, Blur: 12 + 16*lift, Spread: -2, Color: shadowCol})).Style(style.Width(pillW), style.Height(pillH)).
			IgnoreInput(true).
			Style(style.Scale(1+0.025*lift), style.Rotate(tilt*0.5*lift))

		box.Children(func() {
			if hasAccent {
				ui.Box().Style(style.Width(7), style.Height(7)).Style(style.Radius(3.5), style.Background(accent), style.NoShrink(true))
			} else {
				ui.Icon(iconGrip).Style(style.FontSize(12), style.TextColor(pal.TextMuted))
			}
			ui.Text(title).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(pal.Text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if subtitle != "" {
				ui.Text(subtitle).Style(style.FontSize(11), style.TextColor(pal.TextMuted), style.NoWrap(true))
			}
		})

	case dragKindRow, dragKindEvent:
		pillW := clampF32(w, 160, 340)
		pillH := clampF32(h, 34, 44)
		box := ui.Row().Key("db-drag-row").Style(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Padding(0, 12), style.Radius(10), style.Gap(8), style.Align(style.Center), style.Background(fill), style.BorderWidth(1), style.BorderColor(rim), style.Shadow(style.BoxShadow{X: 0, Y: 6 + 12*lift, Blur: 16 + 18*lift, Spread: -3, Color: shadowCol})).Style(style.Width(pillW), style.Height(pillH)).
			IgnoreInput(true).
			Style(style.Scale(1+0.015*lift), style.Rotate(tilt*0.35*lift))

		box.Children(func() {
			if hasAccent {
				ui.Box().Style(style.Width(3), style.Height(18)).Style(style.Radius(1.5), style.Background(accent), style.NoShrink(true))
			} else {
				ui.Icon(iconFileDoc).Style(style.FontSize(13), style.TextColor(pal.Accent))
			}
			ui.Text(title).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(pal.Text), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if subtitle != "" {
				ui.Box().Style(style.Padding(2, 7), style.Radius(999), style.Background(pal.Surface), style.NoShrink(true)).Children(func() {
					ui.Text(subtitle).Style(style.FontSize(11), style.TextColor(pal.TextMuted), style.NoWrap(true))
				})
			}
		})

	default: // dragKindCard (Board / Gallery elevated floating card)
		cardW := clampF32(w, 180, 320)
		cardH := clampF32(h, 64, 150)
		box := ui.Column().Key("db-drag-card").Style(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(cardW), style.MinHeight(cardH), style.Padding(11, 13), style.Radius(12), style.Gap(7), style.Background(fill), style.BorderWidth(1), style.BorderColor(rim), style.Shadow(style.BoxShadow{X: 0, Y: 8 + 14*lift, Blur: 22 + 22*lift, Spread: -4, Color: shadowCol})).IgnoreInput(true).
			Style(style.Origin(0.5, 0.5)).
			Style(style.Scale(1+0.03*lift), style.Rotate(tilt*lift+0.9*lift))

		box.Children(func() {
			ui.Row().Style(style.Gap(7), style.Align(style.Center)).Children(func() {
				if hasAccent {
					ui.Box().Style(style.Width(7), style.Height(7)).Style(style.Radius(3.5), style.Background(accent), style.NoShrink(true))
				} else {
					ui.Icon(iconFileDoc).Style(style.FontSize(13), style.TextColor(pal.Accent))
				}
				ui.Text(title).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(pal.Text), style.Grow(1), style.MinWidth(0))
			})
			if subtitle != "" {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Padding(2, 8), style.Radius(999), style.Background(pal.AccentSoft)).Children(func() {
						ui.Text(subtitle).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(pal.Accent), style.NoWrap(true))
					})
				})
			}
		})
	}
}

// applyPressSpring adds tactile spring press feedback (subtle scale-down on press)
// matching ArcMD's native controls.
func applyPressSpring(el ui.Element, disabled bool) {
	if !disabled {
		el.Style(style.Origin(.5, .5), style.Pressed(style.Scale(.96)),
			ui.Animate(&ui.Transition{Animation: dbSpringPress, Pose: true}))
	}
}

// applyCardHoverLift applies subtle physical elevation and press feedback to
// interactive cards (Board, Gallery, Feed).
func applyCardHoverLift(el ui.Element, dragging bool) {
	el.Style(style.Origin(.5, .5), ui.Animate(&ui.Transition{Animation: dbSpringSnappy, Pose: true}))
	if dragging {
		el.Style(style.Scale(.98))
		return
	}
	el.Style(style.Hover(style.Y(-1.5)), style.Pressed(style.Pose(style.Transform{Scale: .985, Y: .5})))
}

// applyPopoverMotion styles a popover container with crisp Arc/macOS glass
// geometry and spring-eased enter/exit motion.
func applyPopoverMotion(panel ui.Element, pal Palette) ui.Element {
	return panel.Style(style.Radius(12)).Style(style.Background(pal.PopoverBg)).Style(style.BorderWidth(1), style.BorderColor(pal.PopoverBorder)).
		Style(style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -4, Color: pal.PopoverShadow})).Style(dbPopoverMotion)
}

// styledPopover renders an anchored popover panel with consistent Arc/Zen
// glass styling and spring enter/exit motion.
func styledPopover(key string, anchor ui.Element, visible *ui.Signal[bool], pal Palette, fn func()) {
	ui.PopoverBase(anchor, visible, func(panel ui.Element) {
		applyPopoverMotion(panel, pal).Key(key).Style(style.Margin(4, 0, 0, 0), style.Padding(4)).Children(fn)
	})
}

// paintDropRail draws a refined 2px insertion rail with a 6px glowing end-cap dot
// (Linear / Notion / ArcMD style) along the top or left edge of r.
func paintDropRail(p *ui.Painter, r ui.Rect, accent style.Color, vertical bool) {
	if vertical {
		x := r.X + 1
		p.Fill(ui.Rect{X: x - 1, Y: r.Y + 6, W: 2, H: max(0, r.H-12)}, accent, 1)
		p.Fill(ui.Rect{X: x - 3, Y: r.Y + 3, W: 6, H: 6}, accent, 3)
		return
	}
	y := r.Y
	p.Fill(ui.Rect{X: r.X + 8, Y: y - 1, W: max(0, r.W-12), H: 2}, accent, 1)
	p.Fill(ui.Rect{X: r.X + 3, Y: y - 3, W: 6, H: 6}, accent, 3)
}

// paintDashedGhost draws a calm dashed drop-placeholder border inside r while
// an element is lifted for dragging.
func paintDashedGhost(p *ui.Painter, r ui.Rect, radius float32, accent style.Color) {
	p.Fill(r, accent.Alpha(0.05), radius)
	p.StrokeDashed(rectInset(r, 0.75), accent.Alpha(0.42), radius, 1.2)
}

// paintCreationPulse overlays a fading accent highlight wash on a newly created
// row or card.
func paintCreationPulse(p *ui.Painter, r ui.Rect, radius float32, alpha float32, accent style.Color) {
	if alpha <= 0.01 {
		return
	}
	p.Fill(r, accent.Alpha(0.16*alpha), radius)
	p.Border(rectInset(r, 0.5), accent.Alpha(0.38*alpha), 1, radius)
}

// renderAnimatedChevron draws a chevron icon that smoothly rotates between
// expanded (0 deg) and collapsed (-90 deg).
func renderAnimatedChevron(key string, collapsed bool, size float32, color style.Color) {
	wrap := ui.Box().Key(key).Style(style.Width(size+2), style.Height(size+2)).Style(style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
	rot := float32(0)
	if collapsed {
		rot = -90
	}
	wrap.Style(style.Origin(0.5, 0.5)).Style(style.Pose(style.Transform{Rotate: rot}), ui.Animate(&ui.Transition{Animation: ui.Animation{
		Duration: 180 * time.Millisecond,
		Ease:     dbEaseOut,
	}, Pose: true}))
	wrap.Children(func() {
		ui.Icon(iconChevronDown).Style(style.FontSize(size), style.TextColor(color))
	})
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// formatRecordDragSubtitle builds a concise secondary tag for floating drag cards.
func formatRecordDragSubtitle(count int) string {
	if count <= 0 {
		return ""
	}
	return fmt.Sprintf("%d", count)
}

// hoverState shares a container's hover with the controls painted inside it.
func hoverState(el ui.Element) *ui.Signal[bool] {
	over := ui.NewSignal(false)
	el.OnHover(over.Set)
	return over
}

func fadeOn(on func() bool, idle, active float32) *ui.Animated {
	return ui.AnimateTo(func() float32 {
		if on() {
			return active
		}
		return idle
	}, ui.Animation{Duration: 120 * time.Millisecond, Ease: dbEaseOut, NonMotion: true})
}

// onPointerDrag reports incremental window-space motion for one primary press.
// Coordinates stay consistent when a resize moves the element under the cursor.
func onPointerDrag(el ui.Element, update func(ui.PointerEventKind, float32, float32)) {
	var last ui.Point
	var active bool
	el.OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress && e.Button == 0 {
			active = true
			last = e.Window
		}
		if !active || e.Button != 0 && e.Kind != ui.PointerCancel {
			return
		}
		switch e.Kind {
		case ui.PointerPress, ui.PointerMove, ui.PointerRelease, ui.PointerCancel:
			update(e.Kind, e.Window.X-last.X, e.Window.Y-last.Y)
			last = e.Window
			if e.Kind == ui.PointerRelease || e.Kind == ui.PointerCancel {
				active = false
			}
		}
	})
}
