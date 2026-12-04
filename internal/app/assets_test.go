package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var suppliedAssetHashes = map[string]string{
	"app-icon.ico":          "47eeb7292b4cbf8e1707aed8ce5265accff1d04e8badfdc4f466b3e8f6fe132f",
	"app-icon.png":          "d58192bbce4c9a9f90c999f109ad4b389cc19232b36c4a8c5ab14839507e2178",
	"app-icon.svg":          "7a303ba74b852c0b421d4f2de58e928826fe26a12428ca315b50e2a208748966",
	"brand-mark.svg":        "c7d4719aa1dfe19895e192a69e74aa9718ebb9f7cc77b2b04f70e8c4b36a5e89",
	"cover-placeholder.svg": "762114ba8cb9204552a267bc1608f380512b984d9148a899866bc1966ce196f4",
	"header-wave-dark.svg":  "825c51a4f80ea4e0e5b5c8ddb1c43a07ee240ea07f6c332c76f05fc3c631968c",
	"header-wave-light.svg": "593e6b4c88162b722ebc70eb61c95b0a43e8494ddddca90865ac1a5edeeb8d53",
	"icon-cover.svg":        "b79ac4ab3b7ab9354d0fde713e57e9774133dcd07ee3e06cb10d785600844067",
	"icon-device.svg":       "3a64e925b8b6dfdbea0be8926c1f931c478bb2c4aa0b2e9e8728edb07ccf2f58",
	"icon-flow.svg":         "2070aa9fdfe1f63b38d5f73d53369a38557a04ec9e49947f37edd1d698605ecd",
	"icon-lab.svg":          "07c61b2c6886bb0dfa665db60aa7ed0152c400efc2c52de794bad3e2fd0c54b2",
	"icon-lens.svg":         "df0a5613e9475e4ccf95787a1fb97c2c415836d5e5a71e7a3ddb321337ac79a5",
	"icon-lyrics.svg":       "3469433e595b36a8bef6c508803ed4ec5d2bfd96a5b383eff0e623cdbb338303",
	"icon-pulse.svg":        "b4400750af655fd5d59988c377973ce2e6bb70721e4157f63b4202a636115aea",
	"icon-quality.svg":      "ea6d39b5113547767154f5a57c8fd7ccae758bce0eafac605be4645b1b9a5a6d",
	"icon-queue.svg":        "c767577db28d9e27765516940defb2af9849f4cdb16592d11c97ee493796b31d",
	"icon-shield.svg":       "7d3f2404c9506141dbeb4d2392860de3807b0349a4386dd8dc57e68c14487ac2",
	"icon-signal.svg":       "619d4871b6551851f87f208c1283930be9ee9892b3acae8555b85c1924fcfa3e",
	"icon-vault.svg":        "c884ceeabcc11cdb5ac52edeecccf04e2c310565392a125b02ce3574140a7a96",
	"wordmark.png":          "789fb7d6d3a17f8eed1ddbc0d83a58de3d1f0438a7fece5b881b829c662a3570",
	"wordmark.svg":          "c8f626cc052f9217520f50736950194240c50dac0d59f4e042b6364c7c95cb2d",
}

// Supplied branding stays byte-identical, renders visible shapes and supplies the Windows build icons.
func TestSuppliedDesignAssets(t *testing.T) {
	for name, want := range suppliedAssetHashes {
		t.Run(name, func(t *testing.T) {
			data, err := designAssets.ReadFile("assets/" + name)
			if name == "app-icon.ico" {
				data, err = os.ReadFile(filepath.Join("assets", name))
			}
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(data)
			if got := hex.EncodeToString(sum[:]); got != want {
				t.Fatalf("SHA-256 %s, want supplied original %s", got, want)
			}
			if !strings.HasSuffix(name, ".svg") {
				return
			}
			svg := designSVG(name)
			w, h := svg.Size()
			if w <= 0 || h <= 0 {
				t.Fatalf("invalid SVG size %gx%g", w, h)
			}
			for _, current := range []color.Color{nil, color.NRGBA{R: 160, G: 92, B: 50, A: 255}} {
				img := svg.Image(64, 64, current)
				visible := false
				for y := range img.Bounds().Dy() {
					for x := range img.Bounds().Dx() {
						if img.RGBAAt(x, y).A > 0 {
							visible = true
							break
						}
					}
				}
				if !visible {
					t.Fatal("SVG renders no visible pixels")
				}
			}
		})
	}
	for _, name := range []string{"wordmark.png", "app-icon.png"} {
		data, err := designAssets.ReadFile("assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			t.Fatalf("invalid PNG %s: %+v, %v", name, cfg, err)
		}
		w, h := designBitmap(name).Size()
		if w != cfg.Width || h != cfg.Height {
			t.Fatalf("decoded %s at %dx%d, want %dx%d", name, w, h, cfg.Width, cfg.Height)
		}
	}
	icon, err := designAssets.ReadFile("assets/app-icon.png")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"icon.png", "icon-dev.png"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "resources", name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, icon) {
			t.Fatalf("resources/%s differs from the supplied app icon", name)
		}
	}
	original, err := designAssets.ReadFile("assets/app-icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AppIcon.icon", "AppIcon-dev.icon"} {
		dir := filepath.Join("..", "..", "icon", name)
		data, err := os.ReadFile(filepath.Join(dir, "Assets", "app-icon.svg"))
		if err != nil || !bytes.Equal(data, original) {
			t.Fatalf("icon/%s does not contain the supplied app icon: %v", name, err)
		}
		document, err := os.ReadFile(filepath.Join(dir, "icon.json"))
		if err != nil || !bytes.Contains(document, []byte(`"image-name": "app-icon.svg"`)) {
			t.Fatalf("icon/%s does not reference the supplied app icon: %v", name, err)
		}
	}
	for _, name := range []string{"tray-template.png", "tray.png"} {
		data, err := os.ReadFile(filepath.Join("tray", name))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
			t.Fatalf("invalid tray icon %s", name)
		}
		visible := false
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				if _, _, _, a := img.At(x, y).RGBA(); a > 0 {
					visible = true
					break
				}
			}
		}
		if !visible {
			t.Fatalf("tray icon %s is fully transparent", name)
		}
	}
}
