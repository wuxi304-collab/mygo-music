// Command tray renders the supplied brand mark and app icon for the menu bar.
package main

import (
	"bytes"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	drawx "golang.org/x/image/draw"
)

func main() {
	out := flag.String("o", "internal/app/tray/tray-template.png", "where to write the monochrome icon")
	colorOut := flag.String("color", "internal/app/tray/tray.png", "where to write the color icon")
	dir := flag.String("preview", "", "an optional directory for enlarged previews")
	flag.Parse()

	brand, err := os.ReadFile("internal/app/assets/brand-mark.svg")
	if err != nil {
		log.Fatal(err)
	}
	brand = bytes.ReplaceAll(brand, []byte("#A05C32"), []byte("currentColor"))
	mono := ui.MustParseSVG(brand).Image(36, 36, color.Black)
	save(*out, mono)

	data, err := os.ReadFile("internal/app/assets/app-icon.png")
	if err != nil {
		log.Fatal(err)
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Fatal(err)
	}
	colored := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	drawx.CatmullRom.Scale(colored, colored.Bounds(), src, src.Bounds(), draw.Src, nil)
	save(*colorOut, colored)

	if *dir != "" {
		if err := os.MkdirAll(*dir, 0o755); err != nil {
			log.Fatal(err)
		}
		light := image.NewNRGBA(image.Rect(0, 0, 400, 180))
		dark := image.NewNRGBA(image.Rect(200, 0, 400, 180))
		draw.Draw(light, light.Bounds(), image.NewUniform(color.NRGBA{242, 240, 235, 255}), image.Point{}, draw.Src)
		draw.Draw(dark, dark.Bounds(), image.NewUniform(color.NRGBA{36, 35, 33, 255}), image.Point{}, draw.Src)
		drawx.NearestNeighbor.Scale(light, image.Rect(70, 62, 170, 142), mono, mono.Bounds(), draw.Over, nil)
		white := ui.MustParseSVG(brand).Image(36, 36, color.White)
		drawx.NearestNeighbor.Scale(dark, image.Rect(270, 62, 370, 142), white, white.Bounds(), draw.Over, nil)
		draw.Draw(light, dark.Bounds(), dark, dark.Bounds().Min, draw.Src)
		save(filepath.Join(*dir, "tray-preview.png"), light)
	}
}

func save(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
}
