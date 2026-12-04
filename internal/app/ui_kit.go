package app

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/player"
)

// palette holds the app's colors, for the light and the dark appearance.
type palette struct {
	dark        bool
	bg          ui.Color // the content's background
	surface     ui.Color
	sidebar     ui.Color // under the sidebar where no material shows
	text        ui.Color
	muted       ui.Color
	faint       ui.Color
	hairline    ui.Color
	hover       ui.Color
	press       ui.Color
	accent      ui.Color
	onAccent    ui.Color
	onSelection ui.Color
	selection   ui.Color
	focus       ui.Color
	success     ui.Color
	warning     ui.Color
	danger      ui.Color
	cardShade   ui.Color

	segmentTrack      ui.Color
	segmentCapsule    ui.Color
	segmentDivider    ui.Color
	segmentShadow     ui.Color
	segmentShadowSoft ui.Color
}

// useAccent binds the native widgets to the product's Copper identity.
func useAccent(t *ui.Theme, p palette) {
	black, white := ui.Hex("#000000"), ui.Hex("#ffffff")
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.AccentHover, t.AccentPressed = p.accent.MixOklab(black, 0.1), p.accent.MixOklab(black, 0.2)
	if p.dark {
		t.AccentHover, t.AccentPressed = p.accent.MixOklab(white, 0.15), p.accent.MixOklab(black, 0.15)
	}
	t.Background, t.Surface = p.bg, p.surface
	t.SurfaceHover, t.SurfacePressed = p.hover, p.press
	t.Border, t.Text, t.TextMuted = p.hairline, p.text, p.muted
	t.InactiveAccent, t.Selection, t.Focus = p.accent, p.selection, p.focus
	t.Danger, t.Warning, t.Success = p.danger, p.warning, p.success
	t.Scrollbar, t.ScrollbarWidth = p.faint, 8
	t.Radius, t.Spacing = radiusControl, space1
	t.FocusRingWidth, t.FocusRingOffset = 2, 2
}

func paletteFor(t *ui.Theme) palette {
	if t.Dark {
		return palette{
			dark:              true,
			bg:                ui.Hex("#171819"),
			surface:           ui.Hex("#232426"),
			sidebar:           ui.Hex("#1D1E20"),
			text:              ui.Hex("#F1EFEB"),
			muted:             ui.Hex("#A09D96"),
			faint:             ui.Hex("#7F7D78"),
			hairline:          ui.Hex("#3B3C3E"),
			hover:             ui.Hex("#2E3032"),
			press:             ui.Hex("#393027"),
			accent:            ui.Hex("#D5A072"),
			onAccent:          ui.Hex("#211A15"),
			onSelection:       ui.Hex("#D5A072"),
			selection:         ui.Hex("#393027"),
			focus:             ui.Hex("#E2AD80"),
			success:           ui.Hex("#70C6A3"),
			warning:           ui.Hex("#E8B56A"),
			danger:            ui.Hex("#F18D89"),
			cardShade:         ui.RGBA(0, 0, 0, 0.28),
			segmentTrack:      ui.Hex("#2B2C2E"),
			segmentCapsule:    ui.Hex("#3B3C3E"),
			segmentDivider:    ui.Hex("#505153"),
			segmentShadow:     ui.RGBA(0, 0, 0, 0.2),
			segmentShadowSoft: ui.RGBA(0, 0, 0, 0.06),
		}
	}
	return palette{
		bg:                ui.Hex("#F7F5F2"),
		surface:           ui.Hex("#FCFBF9"),
		sidebar:           ui.Hex("#F0EDE9"),
		text:              ui.Hex("#242321"),
		muted:             ui.Hex("#746F69"),
		faint:             ui.Hex("#8A857E"),
		hairline:          ui.Hex("#DEDAD4"),
		hover:             ui.Hex("#EEEAE5"),
		press:             ui.Hex("#EDE0D4"),
		accent:            ui.Hex("#A05C32"),
		onAccent:          ui.Hex("#FFFFFF"),
		onSelection:       ensureTextContrast(ui.Hex("#A05C32"), 4.5, ui.Hex("#EDE0D4")),
		selection:         ui.Hex("#EDE0D4"),
		focus:             ui.Hex("#9A522D"),
		success:           ui.Hex("#29735C"),
		warning:           ui.Hex("#956012"),
		danger:            ui.Hex("#B63D3D"),
		cardShade:         ui.RGBA(0, 0, 0, 0.1),
		segmentTrack:      ui.Hex("#E7E2DC"),
		segmentCapsule:    ui.Hex("#FCFBF9"),
		segmentDivider:    ui.Hex("#CFC9C2"),
		segmentShadow:     ui.RGBA(0, 0, 0, 0.2),
		segmentShadowSoft: ui.RGBA(0, 0, 0, 0.06),
	}
}

func adaptivePalette(p palette, tint ui.Color) palette {
	if tint.A == 0 {
		return p
	}
	gray := uint8(0.2126*float32(tint.R) + 0.7152*float32(tint.G) + 0.0722*float32(tint.B))
	tint = tint.Mix(ui.RGB(gray, gray, gray), 0.35)
	p.bg = p.bg.Mix(tint, 0.055)
	p.surface = p.surface.Mix(tint, 0.075)
	p.sidebar = p.sidebar.Mix(tint, 0.09)
	p.hover = p.hover.Mix(tint, 0.1)
	p.press = p.press.Mix(tint, 0.12)
	p.selection = p.selection.Mix(tint, 0.12)
	p.onSelection = ensureTextContrast(p.onSelection, 4.5, p.selection)
	p.segmentTrack = p.surface.Mix(p.bg, 0.35)
	p.segmentCapsule = p.surface
	p.segmentDivider = p.hairline.Mix(p.text, 0.08)
	p.text = ensureTextContrast(p.text, 4.5, p.bg, p.surface)
	p.muted = ensureTextContrast(p.muted, 4.5, p.bg, p.surface)
	p.faint = ensureTextContrast(p.faint, 3, p.bg, p.surface)
	// Links keep the copper identity unless the artwork tints the page or a
	// card dark enough to cost them their 4.5:1.
	p.accent = ensureTextContrast(p.accent, 4.5, p.bg, p.surface)
	return p
}

func colorLuminance(c ui.Color) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func contrastRatio(a, b ui.Color) float64 {
	la, lb := colorLuminance(a), colorLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func ensureTextContrast(fg ui.Color, min float64, backgrounds ...ui.Color) ui.Color {
	worst := func(c ui.Color) float64 {
		ratio := math.Inf(1)
		for _, bg := range backgrounds {
			ratio = math.Min(ratio, contrastRatio(c, bg))
		}
		return ratio
	}
	if worst(fg) >= min {
		return fg
	}
	target := ui.RGB(0, 0, 0)
	if worst(ui.RGB(255, 255, 255)) > worst(target) {
		target = ui.RGB(255, 255, 255)
	}
	for i := 1; i <= 20; i++ {
		candidate := fg.Mix(target, float32(i)/20)
		if worst(candidate) >= min {
			return candidate
		}
	}
	return target
}

// applyDesignTheme follows accessibility preferences without adopting the desktop accent.
func applyDesignTheme(c *ui.Context, t *ui.Theme, p palette) {
	prefs := c.Preferences()
	useAccent(t, p)
	if prefs.HighContrast {
		t.Border = t.Border.Mix(t.Text, 0.45)
		t.TextMuted = t.TextMuted.Mix(t.Text, 0.4)
		t.Focus = t.Focus.Alpha(1)
	}
	t.FontSize = typeBody * prefs.TextScale
	if runtime.GOOS == "windows" {
		t.Font = "Segoe UI Variable"
	}
	t.Selection = p.selection
	c.SetTheme(t)
}

var (
	motionHover  = ui.Animation{Duration: motionHoverDuration}
	motionSelect = ui.Animation{Duration: motionSelectDuration}
)

func (a *app) motionSuspended() bool {
	return a.settings.LowPower || a.windowHidden || a.windowMinimized
}

func (a *app) reducedMotion(c *ui.Context) bool {
	return c.Preferences().ReduceMotion || a.motionSuspended()
}

func (a *app) fogEnabled(c *ui.Context) bool {
	return a.settings.Fog && !a.reducedMotion(c) && !a.stageMinimal()
}

func (a *app) smokeEnabled(c *ui.Context) bool {
	return a.settings.Smoke && !a.reducedMotion(c) && !a.stageMinimal()
}

func (a *app) sparksEnabled(c *ui.Context) bool {
	return a.settings.StageSparks && !a.reducedMotion(c)
}

// iconButton is a borderless button showing an icon, which a soft circle
// marks under the pointer and which gives a little as it is pressed.
func iconButton(c *ui.Context, icon *ui.SVG, size float32, color ui.Color, label string) ui.Element {
	b := roundButton(c, size, color, label).Tooltip(label)
	b.Children(func() { ui.Icon(c, icon).Size(size, size) })
	return b
}

// playButton is the icon button that plays and pauses, its icon turning
// from one into the other.
func playButton(c *ui.Context, playing bool, size float32, color ui.Color) ui.Element {
	b := roundButton(c, size, color, T("Play/Pause"))
	b.Children(func() { playPause(c, b, playing, size) })
	return b
}

// playPause draws the icon of b, a button that plays and pauses: as it
// goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func playPause(c *ui.Context, b ui.Element, playing bool, size float32) {
	to := float32(0)
	if playing {
		to = 1
	}
	v := b.AnimateTo("playing", to, ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}})
	ui.Box(c).Size(size, size).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown float32
		}{{iconPlay, 1 - v}, {iconPause, v}} {
			if icon.shown <= 0.01 {
				continue
			}
			s := 0.4 + 0.6*icon.shown
			ui.Icon(c, icon.svg).Absolute().Top(0).Left(0).Size(size, size).Scale(s, s).Opacity(min(icon.shown, 1))
		}
	})
}

// roundButton is the button of iconButton, without its icon.
func roundButton(c *ui.Context, size float32, color ui.Color, label string) ui.Element {
	t := c.Theme()
	target := max(minHitTarget, size+16)
	b := ui.ButtonBase(c).Size(target, target).Center().Radius(radiusPill).Label(label).TextColor(color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = t.SurfaceHover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	return b
}

// pillButton is a rounded button with an icon and a label.
func pillButton(c *ui.Context, icon *ui.SVG, label string, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Height(minHitTarget).PaddingX(18).Gap(space2).Radius(radiusPill).AlignItems(ui.Center).TextColor(fg)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, motionHover))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(typeBody).FontWeight(weightSemibold).SingleLine()
	})
	return b
}

// cover shows an artwork, or a placeholder of the same size while it loads.
func (a *app) cover(c *ui.Context, url string, px int, size, radius float32) ui.Element {
	p := a.pal
	box := ui.Box(c).Size(size, size).Radius(radius).Center()
	bmp := bitmap(a.art.get(sized(url, px), false))
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(p.hover)
	}
	box.Children(func() {
		if in < 1 {
			ui.Image(c, coverBlank).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius).Opacity(1 - in)
		}
		artImage(c, bmp, radius, in)
	})
	return box
}

// bitmap returns the cover of art, nil while it loads.
func bitmap(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.bmp
}

// backdrop returns the blurred cover of art, nil while it loads.
func backdrop(art *artwork) *ui.Bitmap {
	if art == nil {
		return nil
	}
	return art.backdrop
}

// artFade is how an artwork fades in over its placeholder.
var artFade = ui.Animation{Duration: 320 * time.Millisecond}

// artIn returns how far bmp has faded in on el, the element that shows it
// or its placeholder: over a moment once it loads while el shows, and at
// once if it was ready as el first showed.
func artIn(el ui.Element, bmp *ui.Bitmap) float32 {
	if bmp == nil {
		return el.Jump("art", 0)
	}
	return el.AnimateTo("art", 1, artFade)
}

// artImage fills its parent with bmp, its corners rounded by radius, as
// far faded in as in.
func artImage(c *ui.Context, bmp *ui.Bitmap, radius, in float32) {
	if bmp == nil || in <= 0 {
		return
	}
	img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(radius)
	if in < 1 {
		img.Opacity(in)
	}
}

// clock formats a duration as minutes and seconds.
func clock(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// bars draws n bars of an equalizer in r, from the levels of what plays,
// smoothed in st between frames; idle bars rest low.
type barState struct {
	h    [player.Bands]float32
	last time.Time
}

func (st *barState) step(now time.Time, target [player.Bands]float32, live bool) {
	dt := float32(now.Sub(st.last).Seconds())
	if st.last.IsZero() || dt > 0.2 {
		dt = 0.016
	}
	st.last = now
	for i := range st.h {
		tg := target[i]
		if !live {
			tg = 0
		}
		k := float32(18) // rises fast
		if tg < st.h[i] {
			k = 6 // falls slowly
		}
		st.h[i] += (tg - st.h[i]) * min(1, k*dt)
	}
}

// group returns the mean of bands [from, to).
func (st *barState) group(from, to int) float32 {
	var s float32
	for i := from; i < to; i++ {
		s += st.h[i]
	}
	return s / float32(to-from)
}

func drawBars(p *ui.Painter, r ui.Rect, st *barState, n int, color ui.Color, minH float32) {
	gap := r.W / float32(n) * 0.38
	w := (r.W - gap*float32(n-1)) / float32(n)
	per := player.Bands / n
	for i := range n {
		// Shape the response: low bands are loud already.
		v := st.group(i*per, (i+1)*per)
		v = v * v * 1.15
		h := max(minH, min(r.H, r.H*v))
		x := r.X + float32(i)*(w+gap)
		p.Fill(ui.Rect{X: x, Y: r.Y + (r.H-h)/2, W: w, H: h}, color, w/2)
	}
}

// segmented is a segmented control as AppKit draws one: segments of one
// width in a small gray track, divided by hairlines, the one chosen raised
// on a capsule that slides to the next as it changes. It reports whether
// the user chose another.
func segmented(c *ui.Context, p palette, selected *int, labels ...string) bool {
	t := c.Theme()
	const height, inset, radius = 24, 2, 6
	width := float32(0)
	for _, l := range labels {
		w, _ := c.MeasureText(0, ui.Span{Text: l, Size: 13})
		width = max(width, w+26)
	}
	before := *selected
	parts := ui.SegmentedBase(c, selected, len(labels))
	at := parts.Track.AnimateTo("at", float32(*selected), ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.08}})
	n := len(labels)
	dark := t.Dark
	parts.Track.Height(height).Padding(inset).Radius(radius).Background(p.segmentTrack).Draw(func(painter *ui.Painter, r ui.Rect) {
		// Hairlines between segments, but beside the capsule.
		for i := 1; i < n; i++ {
			if d := float32(i) - at; d > -1 && d < 2 {
				continue
			}
			x := r.X + inset + float32(i)*width
			painter.Fill(ui.Rect{X: x - 0.5, Y: r.Y + 6, W: 1, H: r.H - 12}, p.segmentDivider, 0)
		}
		pill := ui.Rect{X: r.X + inset + at*width, Y: r.Y + inset, W: width, H: r.H - 2*inset}
		if !dark {
			painter.Shadow(pill, radius-1, 0, 0.5, 1, 0, p.segmentShadow)
			painter.Shadow(pill, radius-1, 0, 1, 3, 0, p.segmentShadowSoft)
		}
		painter.Fill(pill, p.segmentCapsule, radius-1)
	}).Children(func() {
		for i, l := range labels {
			seg := parts.Segment(i).Width(width).Height(height - 2*inset).Center().Radius(radius - 1)
			if seg.Pressed() && i != *selected {
				seg.Background(p.segmentDivider)
			}
			seg.Children(func() { ui.Text(c, l).FontSize(typeBody).TextColor(t.Text).SingleLine() })
		}
	})
	return *selected != before
}

// paged is how a list loaded a page at a time is coming along.
type paged struct {
	loaded  bool // whether the first page came
	loading bool
	more    bool   // whether there is a page after those loaded
	err     string // why the last page didn't load
}

// pageFoot ends a list loaded a page at a time, asking next for the next
// page once it is within a screen of coming into view: where the last
// failed, it says so, with a button to try again.
func (a *app) pageFoot(c *ui.Context, pg *paged, next func()) {
	foot := ui.Row(c.Key("foot")).Height(56).Gap(12).Center()
	foot.Children(func() {
		switch {
		case pg.loading:
			ui.Text(c, T("Loading…")).FontSize(typeCaption).TextColor(a.pal.muted)
		case pg.err != "":
			ui.Text(c, pg.err).FontSize(typeCaption).TextColor(a.pal.muted)
			if ui.Button(c.Key("retry"), T("Retry")).Clicked() {
				next()
			}
		}
	})
	_, h := c.Size()
	if b := foot.Bounds(); pg.more && !pg.loading && pg.err == "" && b.W > 0 && b.Y < 2*h {
		next()
	}
}
