//go:build windows

package app

import (
	"os"
	"path/filepath"
	"strings"
)

// wallpaperPath is where Windows keeps the wallpaper it shows: the image it
// transcoded from the one the listener set, which follows a slideshow too,
// or a copy it cached from a picture of the desktop.
func wallpaperPath() string {
	themes := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Themes")
	if !filepath.IsAbs(themes) {
		return "" // no profile directory to look in
	}
	t := filepath.Join(themes, "TranscodedWallpaper")
	if st, err := os.Stat(t); err == nil && !st.IsDir() && st.Size() > 0 {
		return t
	}
	// A wallpaper Windows has not transcoded yet, as after its first change.
	cached, _ := filepath.Glob(filepath.Join(themes, "CachedFiles", "*"))
	best, bestSize := "", int64(0)
	for _, c := range cached {
		switch strings.ToLower(filepath.Ext(c)) {
		case ".jpg", ".jpeg", ".png", ".bmp", ".webp":
		default:
			continue
		}
		if st, err := os.Stat(c); err == nil && st.Size() > bestSize {
			best, bestSize = c, st.Size()
		}
	}
	return best
}
