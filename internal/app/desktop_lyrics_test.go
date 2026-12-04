package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
	"musme/internal/music"
)

// Desktop lyrics choose their band from what the wallpaper looks like there:
// the quietest place wins, unless the main window covers it.
func TestPlaceLyricsReadsTheWallpaper(t *testing.T) {
	work := bandRect{X: 0, Y: 0, W: 1920, H: 1040}
	looks := map[string]bandLook{
		"bottom": {Lum: 0.55, Busy: 0.9, Known: true},  // a busy photo
		"lower":  {Lum: 0.02, Busy: 0.05, Known: true}, // a quiet night sky
		"middle": {Lum: 0.03, Busy: 0.30, Known: true}, // a little detail
		"top":    {Lum: 0.90, Busy: 0.10, Known: true}, // a bright, even band
	}
	look := func(b bandRect) bandLook {
		for id := range looks {
			if b == lyricBand(work, b.W, b.H, id) {
				return looks[id]
			}
		}
		return bandLook{}
	}
	band, got := placeLyrics(work, 1200, 120, bandRect{}, false, "", look)
	if got.Lum != looks["lower"].Lum {
		t.Fatalf("chose a band of luminance %v, want the quiet lower band's %v", got.Lum, looks["lower"].Lum)
	}
	if want := lyricBand(work, 1200, 120, "lower"); band != want {
		t.Fatalf("band %+v, want the lower one %+v", band, want)
	}

	// The window over the lower band leaves the middle one.
	if band, _ := placeLyrics(work, 1200, 120, lyricBand(work, 1200, 120, "lower"), true, "", look); band.Y == lyricBand(work, 1200, 120, "lower").Y {
		t.Fatal("kept lyrics over the window it was told to keep clear of")
	}
}

// A wallpaper the app cannot read costs every band the same, and the words go
// where they are usually read.
func TestPlaceLyricsWithoutAWallpaper(t *testing.T) {
	work := bandRect{X: 0, Y: 0, W: 1920, H: 1040}
	band, _ := placeLyrics(work, 1200, 120, bandRect{}, false, "", func(bandRect) bandLook { return bandLook{} })
	if want := lyricBand(work, 1200, 120, "bottom"); band != want {
		t.Fatalf("band %+v, want the bottom %+v", band, want)
	}
}

// A place the listener chose is kept, whatever the wallpaper.
func TestPlaceLyricsKeepsTheChosenPlace(t *testing.T) {
	work := bandRect{X: 0, Y: 0, W: 1920, H: 1040}
	band, _ := placeLyrics(work, 1200, 120, bandRect{}, false, "top", func(bandRect) bandLook { return bandLook{} })
	if want := lyricBand(work, 1200, 120, "top"); band != want {
		t.Fatalf("band %+v, want the chosen top %+v", band, want)
	}
}

// Bands stay inside the work area, clear of the taskbar.
func TestLyricBandStaysInTheWorkArea(t *testing.T) {
	work := bandRect{X: 0, Y: 40, W: 1920, H: 1000}
	bottom := lyricBand(work, 1200, 120, "bottom")
	if bottom.Y+bottom.H > work.Y+work.H {
		t.Fatalf("bottom band %+v runs past the work area %+v", bottom, work)
	}
	if bottom.X < work.X || bottom.X+bottom.W > work.X+work.W {
		t.Fatalf("band %+v is not within the work area %+v", bottom, work)
	}
	top := lyricBand(work, 1200, 120, "top")
	if top.Y <= work.Y {
		t.Fatalf("top band %+v covers the work area's edge", top)
	}
}

// White words on a dark wallpaper, near black on a bright one, and a plate
// behind them only where neither stands out.
func TestInkOnReadsTheBand(t *testing.T) {
	if ink := inkOn(bandLook{Lum: 0.02, Known: true}, ""); ink.Ink.A != 255 || ink.Ink.R != 255 {
		t.Fatalf("dark wallpaper took ink %+v, want white", ink.Ink)
	}
	if ink := inkOn(bandLook{Lum: 0.85, Known: true}, ""); ink.Ink.R > 32 {
		t.Fatalf("bright wallpaper took ink %+v, want near black", ink.Ink)
	}
	// About the luminance of a mid-gray wallpaper, where white and black
	// words both stand on it weakly: a plate behind them then.
	if ink := inkOn(bandLook{Lum: 0.19, Known: true}, ""); ink.Plate.A == 0 {
		t.Fatal("a mid-tone wallpaper left the words with no plate")
	}
	if ink := inkOn(bandLook{Lum: 0.02, Known: true}, ""); ink.Plate.A != 0 {
		t.Fatal("a dark wallpaper put a plate behind the words")
	}
	// The listener's choice wins over the wallpaper.
	if ink := inkOn(bandLook{Lum: 0.85, Known: true}, "light"); ink.Ink.R != 255 {
		t.Fatal("the chosen light words took the wallpaper's ink")
	}
}

// The type size follows the screen, and a long line shrinks to fit, but not
// below the floor under which it is cut off instead.
func TestLyricTypeFits(t *testing.T) {
	if size := lyricSize(1920, ""); size < 30 || size > 32 {
		t.Fatalf("1920 wide took size %v, want about 31", size)
	}
	if size := lyricSize(1024, ""); size != 22 {
		t.Fatalf("a small screen took size %v, want the smallest 22", size)
	}
	if size := lyricSize(3840, ""); size != 40 {
		t.Fatalf("a wide screen took size %v, want the largest 40", size)
	}
	if got := fitLine(30, 1200, 900); got > 30*0.76 || got < 30*0.74 {
		t.Fatalf("a line twice the width took size %v, want about 22.5", got)
	}
	if got := fitLine(30, 1200, 100); got < 30*0.62 {
		t.Fatalf("a very long line took size %v, below the floor", got)
	}
	if got := fitLine(30, 500, 900); got != 30 {
		t.Fatalf("a line that fits took size %v, want 30", got)
	}
}

// A dragged band keeps its corner, and one dropped past an edge comes back
// where it can still be read.
func TestPlacedBandStaysInTheWorkArea(t *testing.T) {
	work := bandRect{X: 0, Y: 0, W: 1000, H: 800}
	if got := placedBand(work, 120, 540, 400, 100); got.X != 120 || got.Y != 540 || got.W != 400 || got.H != 100 {
		t.Fatalf("a band inside took %+v", got)
	}
	if got := placedBand(work, 900, 900, 400, 100); got.X != 600 || got.Y != 700 {
		t.Fatalf("a band past the corner took %d,%d, want 600,700", got.X, got.Y)
	}
	if got := placedBand(work, -50, -20, 400, 100); got.X != 0 || got.Y != 0 {
		t.Fatalf("a band past the origin took %d,%d, want 0,0", got.X, got.Y)
	}
	// A monitor left of the primary has negative coordinates; its own work
	// area is the bound, not the primary's origin.
	left := bandRect{X: -1920, Y: -120, W: 1920, H: 1040}
	if got := placedBand(left, -1900, 40, 400, 100); got.X != -1900 || got.Y != 40 {
		t.Fatalf("a band on the left display took %d,%d, want -1900,40", got.X, got.Y)
	}
	if got := placedBand(left, -100, 2000, 400, 100); got.X != -400 || got.Y != 820 {
		t.Fatalf("a band past the left display's edges took %d,%d, want -400,820", got.X, got.Y)
	}
}

// The lyrics box never asks to be wider than the narrow display it is on.
func TestDesktopLyricsBoxFitsANarrowWorkArea(t *testing.T) {
	for _, width := range []int{320, 640, 1024} {
		work := bandRect{W: width, H: 480}
		w, _ := desktopLyricsBox(work, 30)
		if w > width {
			t.Fatalf("a %d-wide work area got a %d-wide lyrics box", width, w)
		}
	}
}

// Desktop lyrics ask for no frame while the line sung stays the same: they
// are text on a desktop, not an animation.
func TestDesktopLyricsFrameBudget(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	lrc := "[00:00.00]一二三四五六\n[00:10.00]七八九十\n[00:20.00]甲乙丙丁\n"
	a.pl.SetLyrics(lyrics.Build(lrc, ""))
	a.pl.Hold(12 * time.Second)
	d := &desktopLyrics{a: a, band: bandRect{W: 1100, H: 120}, ink: inkOn(bandLook{Lum: 0.03, Known: true}, ""), size: 30}
	tt := ui.NewTester(d.view, 1100, 120)
	tt.Frame()
	tt.Advance(time.Second)
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	if asked > 1 {
		t.Fatalf("desktop lyrics asked for %d frames a second mid-line, want none but the next line's", asked)
	}
}

// With MM_FRAMES set, saves desktop lyrics over a dark wallpaper and over a
// bright one, as the words are inked for each.
func TestDesktopLyricsFrames(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.SetLyrics(lyrics.Build("[00:00.00]海上的风 吹过千年\n[00:06.00]把旧梦轻轻唤醒 把旧梦轻轻唤醒\n[00:12.00]一叶舟 载着月光\n", ""))
	a.pl.Hold(7 * time.Second)
	for _, c := range []struct {
		name string
		look bandLook
	}{
		{"dark", bandLook{Lum: 0.03, Known: true}},
		{"bright", bandLook{Lum: 0.86, Known: true}},
		{"mid", bandLook{Lum: 0.19, Known: true}},
	} {
		d := &desktopLyrics{a: a, band: bandRect{W: 1100, H: 200}, ink: inkOn(c.look, ""), size: 32}
		tt := ui.NewTester(d.view, 1100, 200)
		settled(tt)
		saveFrame(t, dir, "desktop-lyrics-"+c.name+".png", tt.Image())
	}
}

// measureBand reads the luminance of the wallpaper behind a band, so the ink
// chosen for it stands out.
func TestMeasureBandReadsTheWallpaper(t *testing.T) {
	display := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	dark := image.NewRGBA(image.Rect(0, 0, 192, 108))
	for y := range 108 {
		for x := range 192 {
			dark.Set(x, y, color.RGBA{10, 12, 14, 255})
		}
	}
	look := measureBand(dark, display, bandRect{X: 400, Y: 900, W: 1000, H: 120})
	if !look.Known || look.Lum > 0.02 || look.Busy > 0.05 {
		t.Fatalf("a plain dark wallpaper read as %+v", look)
	}
	// A wallpaper of two halves, one white and one black, is busy.
	mixed := image.NewRGBA(image.Rect(0, 0, 192, 108))
	for y := range 108 {
		for x := range 192 {
			c := color.RGBA{0, 0, 0, 255}
			if x >= 96 {
				c = color.RGBA{255, 255, 255, 255}
			}
			mixed.Set(x, y, c)
		}
	}
	busy := measureBand(mixed, display, bandRect{X: 400, Y: 500, W: 1000, H: 120})
	if busy.Busy < 0.5 {
		t.Fatalf("a wallpaper of two halves read as quiet: %+v", busy)
	}
}
