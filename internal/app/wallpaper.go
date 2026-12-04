package app

import (
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"sync"

	"github.com/egoist/mygo"
)

// desktop lyrics read the wallpaper behind them: its mean brightness says
// which ink stands out on it, and how busy its detail is says whether words
// would be lost in it. This file is the reading; desktop_lyrics_place.go is
// what the app makes of it.

// wallpaper is the wallpaper last decoded, with the file it came from and
// when, so a wallpaper changed since is read again.
var wallpaper struct {
	sync.Mutex
	path string
	mod  int64
	size int64
	img  image.Image
}

// wallpaperImage returns the desktop's wallpaper, decoded, or nil when there
// is none the app can read.
func wallpaperImage() image.Image {
	path := wallpaperPath()
	if path == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil
	}
	wallpaper.Lock()
	defer wallpaper.Unlock()
	if wallpaper.img != nil && wallpaper.path == path &&
		wallpaper.mod == st.ModTime().UnixNano() && wallpaper.size == st.Size() {
		return wallpaper.img
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	wallpaper.path, wallpaper.mod = path, st.ModTime().UnixNano()
	wallpaper.size, wallpaper.img = st.Size(), img
	return img
}

// wallpaperLook says how the wallpaper looks in band, as the display of band
// shows it: its mean linear luminance, and how busy its detail is. A screen
// whose wallpaper the app cannot read is not known.
func wallpaperLook(band bandRect) bandLook {
	img := wallpaperImage()
	if img == nil {
		return bandLook{}
	}
	screen := mygo.Screen.PrimaryDisplay()
	if screen.Bounds.Width <= 0 || screen.Bounds.Height <= 0 {
		return bandLook{}
	}
	return measureBand(img, screen.Bounds, band)
}

// measureBand reads band's stretch of img, shown over the display's bounds:
// a grid of samples across and down it, from which it takes the mean
// luminance and how much the luminance swings from sample to sample.
func measureBand(img image.Image, display mygo.Rectangle, band bandRect) bandLook {
	const cols, rows = 48, 6
	ib := img.Bounds()
	sum, samples := 0.0, 0
	var lums [cols * rows]float64
	edges := 0.0
	for j := range rows {
		prev := 0.0
		for i := range cols {
			x := band.X + (i*band.W)/cols
			y := band.Y + (j*band.H)/rows
			ix := ib.Min.X + (x-display.X)*ib.Dx()/display.Width
			iy := ib.Min.Y + (y-display.Y)*ib.Dy()/display.Height
			ix, iy = clampIndex(ix, ib.Min.X, ib.Max.X-1), clampIndex(iy, ib.Min.Y, ib.Max.Y-1)
			r, g, b, _ := img.At(ix, iy).RGBA()
			l := linearLuminance(uint8(r>>8), uint8(g>>8), uint8(b>>8))
			lums[samples] = l
			sum += l
			if i > 0 {
				edges += math.Abs(l - prev)
			}
			prev = l
			samples++
		}
	}
	if samples == 0 {
		return bandLook{}
	}
	mean := sum / float64(samples)
	deviation := 0.0
	for i := range samples {
		deviation += math.Abs(lums[i] - mean)
	}
	deviation /= float64(samples)
	// Detail is the range across the band as much as the steps within it: a
	// gradient is quiet to read on, a photograph of a street is not.
	busy := clampUnit(deviation*3.4 + edges/float64(samples-cols)*2.4)
	return bandLook{Lum: mean, Busy: busy, Known: true}
}

func clampIndex(v, lo, hi int) int {
	return min(hi, max(lo, v))
}

// linearLuminance is the relative luminance of an sRGB color, as WCAG's.
func linearLuminance(r, g, b uint8) float64 {
	linear := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}
