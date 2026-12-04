//go:build !windows

package app

// wallpaperPath is where a desktop keeps the wallpaper it shows. macOS keeps
// it in a store of its own, Linux in each desktop's settings, neither a file
// this app reads: desktop lyrics take the default ink there, white, with its
// halo, which reads on most wallpapers.
func wallpaperPath() string { return "" }
