package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

// The product theme keeps Copper when desktop preferences change text and contrast.
func TestDesignThemePreferences(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		var observed *ui.Theme
		view := func(c *ui.Context) {
			if dark {
				c.SetTheme(ui.DarkTheme())
			}
			a.view(c)
			tm := *c.Theme()
			observed = &tm
		}
		tt := ui.NewTesterWith(view, 1200, 800, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: true, TextScale: 1.5}})
		if dark {
			tt.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 1.5, Accent: ui.Hex("#0000ff")})
		}
		tt.Frame()
		want := ui.Hex("#A05C32")
		if dark {
			want = ui.Hex("#D5A072")
		}
		if a.pal.accent != want {
			t.Errorf("dark=%v: accent %v, want %v", dark, a.pal.accent, want)
		}
		tm := observed
		if tm.FontSize != 21 {
			t.Errorf("dark=%v: font size %v, want 21", dark, tm.FontSize)
		}
		if tm.Focus.A != 255 || tm.Border == paletteFor(tm).hairline {
			t.Errorf("dark=%v: high contrast did not strengthen focus and border", dark)
		}
	}
}

func TestSelectedTextContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := paletteFor(&ui.Theme{Dark: dark})
		if ratio := contrastRatio(p.onSelection, p.selection); ratio < 4.5 {
			t.Errorf("dark=%v: selected text contrast %.2f", dark, ratio)
		}
	}
}

func TestAlbumAdaptivePaletteKeepsActionAccentAndTextContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		base := paletteFor(&ui.Theme{Dark: dark})
		for _, tint := range []ui.Color{ui.Hex("#F2C94C"), ui.Hex("#2D9CDB"), ui.Hex("#EB5757"), ui.Hex("#27AE60")} {
			got := adaptivePalette(base, tint)
			// The accent keeps its colour unless the tinted page would make its
			// link text unreadable, which the contrast check below covers.
			if got.accent != base.accent && contrastRatio(base.accent, got.bg) >= 4.5 && contrastRatio(base.accent, got.surface) >= 4.5 {
				t.Fatalf("dark=%v tint=%v: adaptive palette changed an action accent that still read", dark, tint)
			}
			if got.bg == base.bg && got.surface == base.surface && got.sidebar == base.sidebar {
				t.Fatalf("dark=%v tint=%v: adaptive palette did not use the artwork", dark, tint)
			}
			for _, bg := range []ui.Color{got.bg, got.surface} {
				if ratio := contrastRatio(got.text, bg); ratio < 4.5 {
					t.Errorf("dark=%v tint=%v: text contrast %.2f", dark, tint, ratio)
				}
				if ratio := contrastRatio(got.muted, bg); ratio < 4.5 {
					t.Errorf("dark=%v tint=%v: muted contrast %.2f", dark, tint, ratio)
				}
				if ratio := contrastRatio(got.faint, bg); ratio < 3 {
					t.Errorf("dark=%v tint=%v: faint contrast %.2f", dark, tint, ratio)
				}
				if ratio := contrastRatio(got.onSelection, got.selection); ratio < 4.5 {
					t.Errorf("dark=%v tint=%v: selected text contrast %.2f", dark, tint, ratio)
				}
			}
		}
	}
}

// Home's muted captions and accent links stay readable on the page and on
// cards, through both appearances and over artwork-tinted surfaces.
func TestHomeCaptionsAndLinksKeepContrast(t *testing.T) {
	tints := []struct {
		name string
		c    ui.Color
	}{
		{"yellow", ui.Hex("#F2C94C")},
		{"blue", ui.Hex("#2D9CDB")},
		{"red", ui.Hex("#EB5757")},
		{"green", ui.Hex("#27AE60")},
		{"paper", ui.Hex("#F7F5F2")},
		{"ink", ui.Hex("#101010")},
	}
	for _, dark := range []bool{false, true} {
		base := paletteFor(&ui.Theme{Dark: dark})
		palettes := []struct {
			name string
			p    palette
		}{{"plain", base}}
		for _, tint := range tints {
			palettes = append(palettes, struct {
				name string
				p    palette
			}{tint.name, adaptivePalette(base, tint.c)})
		}
		for _, pp := range palettes {
			for _, bg := range []struct {
				name string
				c    ui.Color
			}{{"page", pp.p.bg}, {"card", pp.p.surface}} {
				if ratio := contrastRatio(pp.p.muted, bg.c); ratio < 4.5 {
					t.Errorf("dark=%v %s on the %s: muted caption contrast %.2f, want 4.5", dark, pp.name, bg.name, ratio)
				}
				if ratio := contrastRatio(pp.p.accent, bg.c); ratio < 4.5 {
					t.Errorf("dark=%v %s on the %s: accent link contrast %.2f, want 4.5", dark, pp.name, bg.name, ratio)
				}
				// Deepening a link to read on artwork must not cost the filled
				// button that shares the accent its own label.
				if ratio := contrastRatio(pp.p.onAccent, pp.p.accent); ratio < 4.5 {
					t.Errorf("dark=%v %s: accent label contrast %.2f, want 4.5", dark, pp.name, ratio)
				}
			}
		}
	}
}

func TestAlbumAdaptivePaletteUsesTheCurrentCover(t *testing.T) {
	a := newTestApp()
	a.settings.Appearance = "album"
	tr := song("1", "Song")
	tr.Album.ImageURL = "cover"
	a.pl.PlayQueue([]music.Track{tr}, 0)
	a.art.art[sized("cover", 400)] = &artwork{tint: ui.RGB(40, 90, 170)}
	theme := &ui.Theme{}
	base := paletteFor(theme)
	got := a.themePalette(theme)
	if got.bg == base.bg || got.surface == base.surface {
		t.Fatal("album appearance did not derive its surfaces from the current cover")
	}
	// The cover may deepen the copper just enough to keep its links readable
	// on the tinted page and cards.
	for _, bg := range []ui.Color{got.bg, got.surface} {
		if ratio := contrastRatio(got.accent, bg); ratio < 4.5 {
			t.Errorf("album appearance left the action accent at %.2f:1", ratio)
		}
	}
}

// Changing tracks applies the new cover palette immediately and leaves no repaint loop.
func TestAlbumAdaptivePaletteSettlesAfterTrackChange(t *testing.T) {
	a := newTestApp()
	a.settings.Appearance = "album"
	first, second := song("1", "One"), song("2", "Two")
	first.Album.ImageURL, second.Album.ImageURL = "first", "second"
	a.art.art[sized("first", 400)] = &artwork{tint: ui.RGB(40, 90, 170)}
	a.art.art[sized("second", 400)] = &artwork{tint: ui.RGB(170, 60, 40)}
	a.pl.Cue([]music.Track{first, second})
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	before := a.pal.bg
	if before == paletteFor(&ui.Theme{}).bg {
		t.Fatal("album appearance did not use the first cover")
	}
	a.pl.Next()
	tt.Frame()
	after := a.pal.bg
	if after == before || after == paletteFor(&ui.Theme{}).bg {
		t.Fatal("album appearance did not switch to the second cover")
	}
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.FramePending() {
		t.Error("the changed cover palette still asks for frames")
	}
}

// The sidebar paints an opaque product surface even when the window advertises a material.
func TestSidebarOpaque(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	got := tt.Image().RGBAAt(4, 300)
	want := a.pal.sidebar
	if got.R != want.R || got.G != want.G || got.B != want.B || got.A != 255 {
		t.Fatalf("sidebar pixel %v, want opaque %v", got, want)
	}
}

// Below the narrow breakpoint navigation remains clickable and playback controls keep native hit targets.
func TestCompactNavigationAndPlayerTargets(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 900, 700)
	tt.Frame()
	plugins, ok := tt.Find("Plugins")
	if !ok || plugins.X+plugins.W > compactSidebarWidth {
		t.Fatalf("compact plugins bounds %v, present=%v", plugins, ok)
	}
	if err := tt.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pagePlugins {
		t.Fatalf("clicked compact Plugins but route is %v", a.route.page)
	}
	for _, label := range []string{"Play/Pause", "Progress", "Lyrics", "Queue", "Volume", "Show Playback Details"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("required player control %q is missing", label)
			continue
		}
		if r.W < 40-0.5 || r.H < 40-0.5 {
			t.Errorf("%s target is %v, smaller than 40 DIPs", label, r)
		}
		if r.X+r.W > 900+0.5 || r.Y+r.H > 700+0.5 {
			t.Errorf("%s is outside the narrow window: %v", label, r)
		}
	}
}
