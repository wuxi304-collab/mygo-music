package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Desktop lyrics pick their place, ink and type from what is behind them,
// so that they read on any wallpaper: this file is that arithmetic, with
// nothing of a window in it.

// desktopLyricsPlaces are the places desktop lyrics may go, best first, with
// what a place further from the bottom costs the choice: words are read
// under the music they follow, near the bar the app's player bar is at.
var desktopLyricsPlaces = []struct {
	id   string
	cost float64
}{
	{"bottom", 0},
	{"lower", 0.10},
	{"middle", 0.22},
	{"top", 0.34},
}

// A bandRect is a place on the screen, in DIPs.
type bandRect struct{ X, Y, W, H int }

// overlap reports whether two bands share any of the screen.
func (r bandRect) overlap(o bandRect) bool {
	return r.X < o.X+o.W && o.X < r.X+r.W && r.Y < o.Y+o.H && o.Y < r.Y+r.H
}

// lyricBand returns the band at place within work, w across and h high,
// centered on the work area's width.
func lyricBand(work bandRect, w, h int, place string) bandRect {
	x := work.X + (work.W-w)/2
	y := work.Y + work.H - h - desktopLyricsEdge(work)
	switch place {
	case "top":
		y = work.Y + desktopLyricsEdge(work)
	case "middle":
		y = work.Y + (work.H-h)/2
	case "lower":
		y = work.Y + work.H*3/5 - h/2
	}
	return bandRect{x, y, w, h}
}

// desktopLyricsEdge is how far desktop lyrics keep from the edges of the
// work area: a margin, and a little more on a taller screen.
func desktopLyricsEdge(work bandRect) int { return max(24, work.H/40) }

// A bandLook is what a band's stretch of the wallpaper looks like: its mean
// luminance in linear terms, 0 for black and 1 for white, how busy it is with
// detail, from 0 to 1, and whether it was seen at all. A look not seen is
// what a screen with no wallpaper to read gives.
type bandLook struct {
	Lum   float64
	Busy  float64
	Known bool
}

// bandCost is what lyrics on a band pay for: the place's own cost, the
// detail that makes words hard to pick out of it, and a background that
// leaves neither white nor black words standing out.
func bandCost(look bandLook, place float64) float64 {
	if !look.Known {
		return place + 0.30
	}
	cost := place + 0.75*clampUnit(look.Busy)
	best := math.Max(contrastOn(whiteLum, look.Lum), contrastOn(inkLum, look.Lum))
	return cost + 0.20*clampUnit((4.5-best)/4.5)
}

// contrastOn is the contrast ratio of words of linear luminance ink over a
// background of luminance bg, as WCAG's.
func contrastOn(ink, bg float64) float64 {
	hi, lo := math.Max(ink, bg), math.Min(ink, bg)
	return (hi + 0.05) / (lo + 0.05)
}

const (
	// whiteLum and inkLum are the linear luminances of the two inks' colors.
	whiteLum = 1
	inkLum   = 0.0062 // about #14161a
)

func clampUnit(v float64) float64 { return math.Min(1, math.Max(0, v)) }

// placeLyrics chooses where desktop lyrics go: w across and h high, at the
// place that costs least, that avoid does not already cover, or at the
// bottom when it covers all of them. want names a place the listener chose,
// or "" for the screen's own. look says how a band looks. It answers the
// band and its look.
func placeLyrics(work bandRect, w, h int, avoid bandRect, hasAvoid bool, want string, look func(bandRect) bandLook) (bandRect, bandLook) {
	if want != "" && want != "auto" {
		band := lyricBand(work, w, h, want)
		return band, look(band)
	}
	best, bestCost := bandRect{}, math.Inf(1)
	var bestLook bandLook
	for _, p := range desktopLyricsPlaces {
		band := lyricBand(work, w, h, p.id)
		if hasAvoid && band.overlap(avoid) {
			continue
		}
		got := look(band)
		if c := bandCost(got, p.cost); c < bestCost {
			best, bestLook, bestCost = band, got, c
		}
	}
	if bestCost == math.Inf(1) {
		best = lyricBand(work, w, h, "bottom")
		bestLook = look(best)
	}
	return best, bestLook
}

// lyricInk is the color words take over a band: their ink, the halo cast
// under them that keeps them off its detail, and the plate behind them, for
// a wallpaper that leaves neither ink standing on its own.
type lyricInk struct {
	Ink, Halo, Plate ui.Color
}

// inkOn chooses the words' colors over a band: white on what is dark, near
// black on what is light, whichever stands out more where neither plainly
// does, and a plate behind them only where neither stands out at all. want
// is the listener's choice, "light", "dark", or "" for the screen's own.
func inkOn(look bandLook, want string) lyricInk {
	light := lyricInk{
		Ink:   ui.RGB(255, 255, 255),
		Halo:  ui.RGBA(0, 0, 0, 0.62),
		Plate: ui.RGBA(0, 0, 0, 0.60),
	}
	dark := lyricInk{
		Ink:   ui.RGB(0x14, 0x16, 0x1a),
		Halo:  ui.RGBA(255, 255, 255, 0.72),
		Plate: ui.RGBA(255, 255, 255, 0.72),
	}
	switch want {
	case "light":
		return light
	case "dark":
		return dark
	}
	if !look.Known {
		return light
	}
	lw, dw := contrastOn(whiteLum, look.Lum), contrastOn(inkLum, look.Lum)
	switch {
	case lw >= 4.5 && lw >= dw:
		return lyricInk{Ink: light.Ink, Halo: light.Halo}
	case dw >= 4.5:
		return lyricInk{Ink: dark.Ink, Halo: dark.Halo}
	case lw >= dw:
		return light
	}
	return dark
}

// placedBand is a band at the corner the listener dragged the window to, held
// within the work area: a window put on a screen that is gone, or half past
// an edge, comes back to where it can be read.
func placedBand(work bandRect, x, y, w, h int) bandRect {
	x = min(max(x, work.X), max(work.X, work.X+work.W-w))
	y = min(max(y, work.Y), max(work.Y, work.Y+work.H-h))
	return bandRect{X: x, Y: y, W: w, H: h}
}

// lyricSize is how large desktop words are at first: a share of the work
// area's width, so they read across a room, bounded so they never crowd a
// small screen nor shout on a large one. want is the listener's choice of
// size, "small", "large", or "" for the screen's own.
func lyricSize(workWidth int, want string) float32 {
	scale := 1.0
	switch want {
	case "small":
		scale = 0.82
	case "large":
		scale = 1.2
	}
	size := float64(workWidth) / 62 * scale
	size = math.Round(size*2) / 2 // halves of a DIP, for a steady type
	return float32(math.Min(40, math.Max(22, size)))
}

// fitLine shrinks a type size so a line measured measured wide fits width,
// but not below a floor of it, under which the line is cut off instead: a
// long line is read, not shrunk into the wallpaper.
func fitLine(size, measured, width float32) float32 {
	if size <= 0 || measured <= 0 || width <= 0 || measured <= width {
		return size
	}
	return float32(math.Max(float64(size*width/measured), float64(size)*0.62))
}
