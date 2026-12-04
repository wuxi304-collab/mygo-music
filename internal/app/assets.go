package app

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/png"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/*.svg assets/*.png
var designAssets embed.FS

func designSVG(name string) *ui.SVG {
	data, err := designAssets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}

func designBitmap(name string) *ui.Bitmap {
	data, err := designAssets.ReadFile("assets/" + name)
	if err != nil {
		panic(err)
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		panic(err)
	}
	return bitmap
}

func darkWordmark() *ui.Bitmap {
	data, err := designAssets.ReadFile("assets/wordmark.png")
	if err != nil {
		panic(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	out := image.NewNRGBA(img.Bounds())
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.R < 100 && c.G < 100 && c.B < 100 {
				c.R, c.G, c.B = 241, 239, 235
			}
			out.SetNRGBA(x, y, c)
		}
	}
	return ui.NewBitmap(out)
}

var (
	brandMark    = designSVG("brand-mark.svg")
	wordmark     = designBitmap("wordmark.png")
	wordmarkDark = darkWordmark()
	appIconPNG   = designBitmap("app-icon.png")
	coverBlank   = designSVG("cover-placeholder.svg")
	headerLight  = designSVG("header-wave-light.svg")
	headerDark   = designSVG("header-wave-dark.svg")

	iconSignal  = designSVG("icon-signal.svg")
	iconLab     = designSVG("icon-lab.svg")
	iconLens    = designSVG("icon-lens.svg")
	iconPulse   = designSVG("icon-pulse.svg")
	iconFlow    = designSVG("icon-flow.svg")
	iconQuality = designSVG("icon-quality.svg")
	iconCover   = designSVG("icon-cover.svg")
	iconDevice  = designSVG("icon-device.svg")
	iconShield  = designSVG("icon-shield.svg")
)
