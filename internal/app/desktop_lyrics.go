package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
	"musme/internal/music"
)

// desktopLyrics shows the line being sung on the desktop, over whatever the
// listener is in: a frameless window that takes no clicks, put where the
// wallpaper leaves the words readable, in the ink and size that screen
// asks for. It shows the line sung, the one after it, and the translation.
type desktopLyrics struct {
	a   *app
	win *mygo.Window

	band  bandRect // where it is, on the screen
	ink   lyricInk // the words' colors over that band
	size  float32  // the line sung's type size, before a long line shrinks it
	shown bool     // the window shows
	key   string   // what the band and ink were chosen from

	lineKey string    // the track and line shown last, for the fade a new line arrives with
	lineAt  time.Time // when that line changed; zero before the first frame

	// region is the part of the window that takes the mouse, where the
	// words are: a drag there moves the window, and the rest of it stays a
	// hole in the desktop. gotMouse says region is set; mouse says the
	// window has stopped letting the mouse through, which it did until the
	// first words were drawn.
	region   mygo.Rectangle
	gotMouse bool
	mouse    bool
	// saveTimer waits for a drag to settle before keeping where it ended.
	saveTimer *time.Timer
}

// newDesktopLyrics makes the window, hidden, where the screen puts it.
func newDesktopLyrics(a *app) *desktopLyrics {
	d := &desktopLyrics{a: a}
	d.place()
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         Tf("%s Desktop Lyrics", mygo.App.Name()),
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		SkipTaskbar:   true,
		X:             d.band.X,
		Y:             d.band.Y,
		Width:         d.band.W,
		Height:        d.band.H,
		Content:       ui.View(d.view),
	})
	// Above other apps, whatever they are, and on every Space of macOS: the
	// words are of the music, not of the window they were started from. The
	// window is made without a taskbar button above, as it is an overlay of
	// the desktop rather than a second window to switch to.
	d.win.SetAlwaysOnTop(true)
	d.win.SetVisibleOnAllWorkspaces(true)
	// Clicks go through to what is under it: the words are read, not used.
	// The words themselves take the mouse once they show, so a drag moves
	// the window (takeMouse).
	d.win.SetIgnoreMouseEvents(true)
	d.win.OnMove(func() { d.moved() })
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	mygo.Screen.OnDisplaysChanged(func() { d.restyle() })
	return d
}

// place finds the band desktop lyrics go in, and reads the wallpaper behind
// it for the words' colors: as the settings ask, or as the screen is. It
// leaves it where it is while nothing of that changed.
func (d *desktopLyrics) place() {
	work := workAreaBand()
	if d.a.settings.DesktopLyricsCustom {
		// The corner may be on another monitor, including one left of the
		// primary whose coordinates are negative: clamp it to the display it
		// was left on, not to the primary's work area.
		if display := mygo.Screen.DisplayNearestPoint(mygo.Point{X: d.a.settings.DesktopLyricsX, Y: d.a.settings.DesktopLyricsY}); display.WorkArea.Width > 0 && display.WorkArea.Height > 0 {
			work = bandRect{X: display.WorkArea.X, Y: display.WorkArea.Y, W: display.WorkArea.Width, H: display.WorkArea.Height}
		}
	}
	size := lyricSize(work.W, d.a.settings.DesktopLyricsSize)
	if n := d.a.settings.DesktopLyricsFontSize; n > 0 {
		size = float32(n)
	}
	avoid, hasAvoid := d.a.lyricsAvoid()
	key := fmt.Sprintf("%d,%d,%d,%d|%s|%v|%s|%s|%s|%d|%v|%d,%d", work.X, work.Y, work.W, work.H,
		avoidKey(avoid, hasAvoid), size, d.a.settings.DesktopLyricsPlace, d.a.settings.DesktopLyricsColor, d.a.settings.DesktopLyricsSize,
		d.a.settings.DesktopLyricsFontSize, d.a.settings.DesktopLyricsCustom, d.a.settings.DesktopLyricsX, d.a.settings.DesktopLyricsY)
	if key == d.key && d.band.W > 0 {
		return
	}
	d.key = key
	w, h := desktopLyricsBox(work, size)
	var band bandRect
	var look bandLook
	if d.a.settings.DesktopLyricsCustom {
		// The listener put it there: keep that corner, within the work area,
		// and read the wallpaper behind it for the ink.
		band = placedBand(work, d.a.settings.DesktopLyricsX, d.a.settings.DesktopLyricsY, w, h)
		look = wallpaperLook(band)
	} else {
		band, look = placeLyrics(work, w, h, avoid, hasAvoid, d.a.settings.DesktopLyricsPlace, wallpaperLook)
	}
	d.band = band
	d.ink = inkOn(look, d.a.settings.DesktopLyricsColor)
	d.size = size
	if d.win != nil {
		d.win.SetBounds(mygo.Rectangle{X: band.X, Y: band.Y, Width: band.W, Height: band.H})
	}
}

// avoidKey sums up the window desktop lyrics keep clear of, for knowing
// whether they need to move at all.
func avoidKey(avoid bandRect, has bool) string {
	if !has {
		return "none"
	}
	return fmt.Sprintf("%d,%d,%d,%d", avoid.X, avoid.Y, avoid.W, avoid.H)
}

// restyle puts the window where the screen now says, at the size and ink the
// settings ask, as they changed.
func (d *desktopLyrics) restyle() {
	d.place()
	if d.win != nil {
		d.win.Invalidate()
	}
}

// sync shows the window while there are words to show it, hides it while
// there are none, and gives it the frame it needs. It runs on the main
// thread, outside the window's own view.
func (d *desktopLyrics) sync() {
	if d.win == nil {
		return
	}
	on := d.a.settings.DesktopLyrics && d.hasTrack()
	switch {
	case on && !d.shown:
		d.place()
		d.win.ShowInactive()
		d.shown = true
	case !on && d.shown:
		d.win.Hide()
		d.shown = false
	}
	if on {
		d.win.Invalidate()
	}
}

// hasWords reports whether the song playing has words to show, and so
// whether the window has anything to say.
// hasTrack reports whether there is a song to show the words of. The window
// shows while one is cued even before its lyrics load, saying which song it
// is, so turning desktop lyrics on gives something to see at once.
func (d *desktopLyrics) hasTrack() bool {
	return d.a.pl.Current() != nil
}

// setDesktopLyrics turns desktop lyrics on or off, for the listener, and keeps
// the choice. The tray's own checkbox shows the change made there; a change
// made in the settings relabels the menu (refreshTray).
func (a *app) setDesktopLyrics(on bool) {
	a.settings.DesktopLyrics = on
	a.settings.save()
	if a.desk != nil {
		if on {
			a.desk.restyle()
		}
		a.desk.sync()
	}
	a.redraw()
}

// workAreaBand is the primary display's work area, without the taskbar, the
// Dock or the menu bar, in screen DIPs.
func workAreaBand() bandRect {
	w := mygo.Screen.PrimaryDisplay().WorkArea
	return bandRect{X: w.X, Y: w.Y, W: w.Width, H: w.Height}
}

// lyricsAvoid is where the main window is, while it shows, as a band desktop
// lyrics keep clear of: they are read beside the app, not on top of it.
func (a *app) lyricsAvoid() (bandRect, bool) {
	if a.win == nil || !a.win.IsVisible() || a.win.IsMinimized() {
		return bandRect{}, false
	}
	b := a.win.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return bandRect{}, false
	}
	const gap = 12
	return bandRect{X: b.X - gap, Y: b.Y - gap, W: b.Width + 2*gap, H: b.Height + 2*gap}, true
}

// desktopLyricsBox is the window's size for words of size: as wide as the
// words may run, and as tall as the line sung, the one after it and a
// translation take.
func desktopLyricsBox(work bandRect, size float32) (w, h int) {
	w = min(int(float64(work.W)*0.72), 1600)
	// A narrow display keeps its margins; asking for at least 480 DIPs would
	// make every placed band wider than the screen.
	w = max(w, min(480, work.W-2*desktopLyricsEdge(work)))
	gap := int(size * 0.20)
	h = int(size*1.30) + int(size*0.56*1.30) + int(size*0.48*1.30) + 2*gap + 28
	return w, h
}

// lyricRow is one line of the window: the words, the language they are in,
// how much of the window's type size they take, how much of its ink, and
// whether it is the line sung, which arrives with the fade.
type lyricRow struct {
	text  string
	lang  string
	scale float32
	alpha float32
	lead  bool
}

// view draws the words: the line being sung, its translation under it, and
// the line after, dimmed, under that. It asks for a frame as the next line
// begins, and none at rest.
func (d *desktopLyrics) view(c *ui.Context) {
	a := d.a
	c.Root().Background(ui.Transparent)
	lines, loaded := a.pl.Lyrics()
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	if !loaded || len(lines) == 0 {
		d.placeholder(c, tr, loaded)
		return
	}
	pos := a.shiftedLyricTime(a.pl.Position())
	cur := lyrics.Index(lines, pos)
	if a.pl.Playing() && cur+1 < len(lines) {
		c.After(lines[cur+1].At - pos + 20*time.Millisecond)
	}
	lang := lyrics.Lang(lines)
	width := float32(d.band.W) - 56

	// A new line arrives with a short fade and lift, so the words change
	// rather than being replaced between two glances. The first frame, and
	// a redraw of the same line, arrive settled; only the fade asks for
	// frames, and none at rest.
	now := c.Now()
	key := fmt.Sprintf("%s|%d", a.currentLyricTrackKey(), cur)
	if key != d.lineKey {
		d.lineKey = key
		if d.lineAt.IsZero() {
			d.lineAt = now.Add(-motionDrawerDuration)
		} else {
			d.lineAt = now
		}
	}
	arrive := clamp01(float32(now.Sub(d.lineAt)) / float32(motionDrawerDuration))
	if arrive < 1 {
		c.AnimationFrame()
	}

	var rows []lyricRow
	// Before the first line is sung, only the one coming shows.
	if cur >= 0 {
		rows = append(rows, lyricRow{trimLyricText(lines[cur].Text), lang, 1, 1, true})
		if t := a.translationOf(lines[cur]); t != "" {
			rows = append(rows, lyricRow{t, "", 0.56, 0.78, true})
		}
	}
	if cur+1 < len(lines) {
		rows = append(rows, lyricRow{trimLyricText(lines[cur+1].Text), lang, 0.56, 0.62, false})
	}
	if len(rows) == 0 {
		return
	}

	// The block is as wide as its widest row, so it hugs the words: the plate
	// behind them is a pill about them, not a bar across the screen.
	pill := float32(0)
	for _, r := range rows {
		if w := d.measure(c, r, width); w > pill {
			pill = w
		}
	}
	pill = min(pill, width) + 2*desktopLyricsPillPad

	place := ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Padding(0, 28, 0, 28)
	place.Children(func() {
		plate := ui.Column(c).Gap(3).Padding(desktopLyricsPillPad/2, desktopLyricsPillPad).Radius(radiusHero).
			Background(d.plateBackground()).AlignItems(ui.Center).Width(pill)
		plate.Children(func() {
			for _, r := range rows {
				d.line(c, r, arrive, width, pill)
			}
		})
		d.takeMouse(c, plate)
	})
}

// desktopLyricsPillPad is how far the plate keeps from the words on each
// side, and above and below them.
// placeholder is what the window says while there are no words to sing: the
// song it is over, and whether its lyrics are still coming or were not found.
// Turning the window on never gives an invisible window with no explanation.
func (d *desktopLyrics) placeholder(c *ui.Context, tr *music.Track, loaded bool) {
	width := float32(d.band.W) - 56
	hint := T("Loading…")
	if loaded {
		hint = T("No lyrics were found")
	}
	place := ui.Column(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Padding(0, 28, 0, 28)
	place.Children(func() {
		plate := ui.Column(c).Gap(3).Padding(desktopLyricsPillPad/2, desktopLyricsPillPad).Radius(radiusHero).
			Background(d.plateBackground()).AlignItems(ui.Center)
		plate.Children(func() {
			d.plainLine(c, tr.Name, d.size*0.72, 750, 1, width)
			d.plainLine(c, tr.ArtistNames(), d.size*0.48, 600, 0.72, width)
			d.plainLine(c, hint, d.size*0.44, 600, 0.5, width)
		})
		d.takeMouse(c, plate)
	})
}

// plainLine draws one quiet line of the placeholder at its size, weight and
// share of the ink, as the sung lines are drawn.
func (d *desktopLyrics) plainLine(c *ui.Context, text string, size float32, weight int, alpha, width float32) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	ink, halo := d.ink.Ink.Alpha(alpha), d.ink.Halo.Alpha(alpha)
	ui.Text(c, text).FontSize(size).FontWeight(weight).Font(d.font()).TextColor(ink).
		SingleLine().MaxWidth(width-2*desktopLyricsPillPad).Ellipsis("…").
		TextShadow(0, size*0.06, size*0.16, halo)
}

// takeMouse makes the plate the window's handle: a drag moves the window, and
// the mouse goes through everywhere else, as the words are read, not used.
// The words take the mouse through an input region, so the rest of the window
// stays a hole in the desktop.
func (d *desktopLyrics) takeMouse(c *ui.Context, plate ui.Element) {
	plate.DragWindow()
	// A double click on the words brings the music back: the overlay is for
	// reading, and the window it belongs to is where it is changed.
	if plate.WindowDoubleClicked() {
		d.a.showMain()
	}
	plate.Cursor(ui.CursorGrab)
	if d.win == nil {
		return
	}
	b := plate.Bounds()
	if b.W <= 0 || b.H <= 0 {
		// The plate has not been laid out yet: ask for the frame that says
		// where it is.
		c.AnimationFrame()
		return
	}
	region := mygo.Rectangle{X: max(int(b.X)-4, 0), Y: max(int(b.Y)-4, 0), Width: int(b.W) + 8, Height: int(b.H) + 8}
	if d.gotMouse && region == d.region {
		return
	}
	d.region, d.gotMouse = region, true
	d.win.SetInputRegion([]mygo.Rectangle{region})
	if !d.mouse {
		d.mouse = true
		d.win.SetIgnoreMouseEvents(false)
	}
	// Bounds come from the frame before: another one settles the region on
	// the words as they are now.
	c.AnimationFrame()
}

// moved keeps where the listener dragged the window, once the drag settles, so
// the words show there again next time.
func (d *desktopLyrics) moved() {
	if d.win == nil || !d.shown {
		return
	}
	b := d.win.Bounds()
	if b.X == d.band.X && b.Y == d.band.Y {
		return
	}
	d.band.X, d.band.Y = b.X, b.Y
	s := &d.a.settings
	s.DesktopLyricsCustom = true
	s.DesktopLyricsX, s.DesktopLyricsY = b.X, b.Y
	if d.saveTimer != nil {
		d.saveTimer.Stop()
	}
	d.saveTimer = time.AfterFunc(350*time.Millisecond, func() {
		d.a.post(func() { d.a.settings.save() })
	})
}

// font is the family the words take.
func (d *desktopLyrics) font() string { return d.a.settings.DesktopLyricsFont }

// plateBackground is the wash behind the words. The wallpaper's own answer is
// used when it gave one; otherwise a scrim guarantees the contrast of the ink,
// because any app, not only the wallpaper, can be behind a transparent window.
func (d *desktopLyrics) plateBackground() ui.Color {
	if d.ink.Plate.A != 0 {
		return d.ink.Plate
	}
	if colorLuminance(d.ink.Ink) > 0.6 {
		return ui.RGBA(18, 18, 20, 0.60)
	}
	return ui.RGBA(255, 255, 255, 0.72)
}

const desktopLyricsPillPad = float32(18)

// measure is the width of a row's words at its type size, shrunk to fit
// width, as line draws them.
func (d *desktopLyrics) measure(c *ui.Context, r lyricRow, width float32) float32 {
	if r.text == "" {
		return 0
	}
	base := d.size * r.scale
	measured, _ := c.MeasureText(0, ui.Span{Text: r.text, Font: d.font(), Size: base, Weight: 750})
	if size := fitLine(base, measured, width); size < base {
		return measured * size / base
	}
	return measured
}

// line draws one row of words, shrunk to fit width if it is longer than that,
// at its share of the ink, inside a plate of pill across where there is one.
// arrive is how far the line sung has come in, from 0 to 1.
func (d *desktopLyrics) line(c *ui.Context, r lyricRow, arrive, width, pill float32) {
	if r.text == "" {
		return
	}
	base := d.size * r.scale
	measured, _ := c.MeasureText(0, ui.Span{Text: r.text, Font: d.font(), Size: base, Weight: 750})
	size := fitLine(base, measured, width)
	ink, halo := d.ink.Ink, d.ink.Halo
	if r.alpha < 1 {
		ink, halo = ink.Alpha(r.alpha), halo.Alpha(r.alpha)
	}
	text := ui.Text(c, r.text).FontSize(size).FontWeight(750).Font(d.font()).Lang(r.lang).TextColor(ink).
		SingleLine().MaxWidth(width - 2*desktopLyricsPillPad).Ellipsis("…")
	if pill > 0 {
		text.MaxWidth(pill - 2*desktopLyricsPillPad)
	}
	text.TextShadow(0, size*0.06, size*0.16, halo)
	if r.lead && arrive < 1 {
		eased := 1 - (1-arrive)*(1-arrive)*(1-arrive)
		text.Opacity(0.4+0.6*eased).Translate(0, 5*(1-eased))
	}
}

// trimLyricText cuts the spacing some lyric files carry at the ends of a
// line, which would show as a gap in a centered line.
func trimLyricText(s string) string { return strings.TrimSpace(s) }

// translationOf is the line's translation, when the listener reads the words
// in the original rather than only in their translation.
func (a *app) translationOf(l lyrics.Line) string {
	if a.settings.LyricsTranslationOnly {
		return ""
	}
	return trimLyricText(l.Translation)
}
