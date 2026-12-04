package app

import (
	"encoding/binary"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/local"
	"musme/internal/lyrics"
	"musme/internal/music"
)

// framesDir is where MM_FRAMES says to save a look at the views, which a test
// skips without.
func framesDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	return dir
}

// With MM_FRAMES set, saves Home as it greets a listener with no music yet.
func TestHomeEmptyFrame(t *testing.T) {
	dir := framesDir(t)
	a := localApp(t)
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	saveFrame(t, dir, "home-empty.png", tt.Image())
}

// framesTracks are songs with covers, by an invented band.
func framesTracks(a *app) []music.Track {
	covers := []struct{ from, to ui.Color }{
		{ui.RGB(40, 90, 170), ui.RGB(220, 120, 160)},
		{ui.RGB(230, 150, 70), ui.RGB(120, 40, 90)},
		{ui.RGB(30, 130, 110), ui.RGB(210, 220, 140)},
	}
	band := music.Artist{ID: "1", Name: "The Polar Lights"}
	var tracks []music.Track
	for i, name := range []string{"Northern Lights", "Slow Tide", "A Long Way North", "Paper Boats", "The Harbor at Night", "Quiet Hours", "Last Ferry Home", "Snowfield"} {
		url := fmt.Sprintf("cover:%d", i%len(covers))
		giveCover(a, url, coverImage(covers[i%len(covers)].from, covers[i%len(covers)].to))
		tracks = append(tracks, music.Track{
			ID: fmt.Sprint(i + 1), Source: "fake", Name: name, Artists: []music.Artist{band},
			Album:    music.Album{ID: fmt.Sprint(10 + i%len(covers)), Name: "Polar Night", ImageURL: url},
			Duration: int64(180000 + 21000*i),
		})
	}
	return tracks
}

// With MM_FRAMES set, saves a playlist's page.
func TestPlaylistFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	tracks := framesTracks(a)
	a.mine = []music.Playlist{
		{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true},
		{ID: "11", Name: "Focus", ImageURL: "cover:1", Mine: true},
	}
	a.saved = []music.Playlist{{ID: "20", Name: "Staff Picks", ImageURL: "cover:2", Saved: true}}
	a.playlists["10"] = &music.Playlist{ID: "10", Name: "Evening Walks", Owner: "Alex", Description: "For the long way home.", ImageURL: "cover:0", Mine: true, Tracks: tracks}
	a.route = route{page: pagePlaylist, src: "fake", id: "10"}
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)
	saveFrame(t, dir, "playlist.png", tt.Image())
}

// With MM_FRAMES set, saves Now Playing with lyrics following a song.
func TestNowPlayingFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.account = &music.Account{ID: "1", Name: "Alex"}
	tracks := framesTracks(a)
	a.pl.Cue(tracks)
	a.pl.SetLyrics(lyrics.Build(
		"[00:04.00]The sky goes green at the edges\n[00:09.00]And everyone stops to look\n[00:14.00]Nobody says a word\n[00:19.00]Nobody needs to\n[00:24.00]We stand out on the ice\n[00:29.00]Until the light goes home",
		"",
	))
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "now-playing.png", tt.Image())
}

// With MM_FRAMES set, saves Now Playing for a local song with no cover.
func TestNowPlayingNoCoverFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	tracks := framesTracks(a)
	for i := range tracks {
		tracks[i].Album.ImageURL = ""
	}
	a.pl.Cue(tracks)
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "now-playing-no-cover.png", tt.Image())
}

// With MM_FRAMES set, saves Now Playing growing out of the player bar's
// cover, a frame every 50 ms, and shrinking back into it, in a sheet each.
func TestNowPlayingMotionFrames(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(nil)
	a.pl.Hold(10 * time.Second)
	a.npPane = paneQueue
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	settled(tt)
	sheet := func(name string) {
		var shots []image.Image
		for range 12 {
			shots = append(shots, tt.Image())
			tt.Advance(50 * time.Millisecond)
		}
		saveFrame(t, dir, name, contactSheet(shots, 4))
	}
	if err := tt.Click("Open Now Playing"); err != nil {
		t.Fatal(err)
	}
	sheet("np-open.png")
	settled(tt)
	a.nowPlaying = false
	tt.Frame()
	sheet("np-close.png")

	// Pulled down halfway, then let go to fall into the bar.
	a.nowPlaying = true
	settled(tt)
	tt.Press(450, 300)
	tt.Frame()
	for i := 1; i <= 10; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Move(450, 300+float32(i)*24)
		tt.Frame()
	}
	saveFrame(t, dir, "np-pulled.png", tt.Image())
	tt.Release(450, 540)
	tt.Frame()
	sheet("np-let-go.png")
}

// contactSheet lays shots out in rows of cols, each a third of its size.
func contactSheet(shots []image.Image, cols int) image.Image {
	b := shots[0].Bounds()
	cw, ch := b.Dx()/3, b.Dy()/3
	rows := (len(shots) + cols - 1) / cols
	out := image.NewRGBA(image.Rect(0, 0, cw*cols, ch*rows))
	for i, shot := range shots {
		x0, y0 := (i%cols)*cw, (i/cols)*ch
		for y := range ch {
			for x := range cw {
				out.Set(x0+x, y0+y, shot.At(x*3, y*3))
			}
		}
	}
	return out
}

// With MM_FRAMES set, saves the Plugins page as it lists the sources: the local
// files, a plugin that asks for a couple of things, and one just installed.
func TestPluginsFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.libs = nil
	a.local = local.New(t.TempDir())
	addFake(a, a.local)
	plugin := newFakeSource("radio-garden")
	plugin.info.Name = "Example Source"
	plugin.info.Version = "1.2.0"
	plugin.info.Settings = []music.Setting{
		{Key: "apiKey", Label: "API Key", Help: "Keys are free for personal use.", Link: "https://example.com/keys"},
		{Key: "region", Label: "Region"},
	}
	plugin.vals["region"] = "Nordics"
	a.library = addFake(a, plugin)
	a.account = &music.Account{ID: "1", Name: "Alex"}
	a.needsSetup = true
	// GH, from GitHub with no icon of its own, shows its owner's picture.
	wasAvatar := ownerAvatar
	defer func() { ownerAvatar = wasAvatar }()
	ownerAvatar = func(owner string) string { return "avatar:" + owner }
	a.art.art[sized("avatar:o", pluginTileSize*3)] = &artwork{bmp: ui.NewBitmap(coverImage(ui.RGB(20, 20, 30), ui.RGB(90, 200, 170)))}
	gh := addFake(a, githubPlugin(t))
	a.settings.PluginUpdates = map[string]string{gh.id: "v0.2.0"}
	tools := &guardedSource{fakeSource: newFakeSource("tools")}
	tools.info.Name = "Podcast Tools"
	tools.perms.Process = []string{"ffmpeg"}
	tools.perms.Network = []string{"api.example.com"}
	addFake(a, tools)
	a.local.AddFolders(t.TempDir())
	a.installer.marked = gh.id // as it shows just installed
	tt := pluginsView(a, 1100)
	settled(tt)
	saveFrame(t, dir, "plugins.png", tt.Image())
}

// With MM_FRAMES set, saves Now Playing with and without a radio: the
// radio chip used to lift the cover almost against the tabs.
func TestNowPlayingRadioFrames(t *testing.T) {
	dir := framesDir(t)
	for _, size := range [][2]int{{880, 580}, {900, 650}, {1200, 800}, {1400, 900}, {600, 1400}} {
		for _, radio := range []bool{false, true} {
			a := newTestApp()
			a.pl.Cue(framesTracks(a))
			a.pl.Hold(10 * time.Second)
			if radio {
				a.pl.AttachRadio(radioName("fake", &music.Station{ID: "station", Name: "Evening Radio"}), func(func([]music.Track)) {})
			}
			a.nowPlaying, a.npPane = true, paneQueue
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetDark(true)
			settled(tt)
			tt.Move(float32(size[0])/2, 70)
			settled(tt)
			saveFrame(t, dir, fmt.Sprintf("np-radio-%t-%dx%d.png", radio, size[0], size[1]), tt.Image())
		}
	}
}

// With MM_FRAMES set, saves Now Playing in each retro player style, a third
// of the way through a song, playing and paused.
func TestRetroPlayerFrames(t *testing.T) {
	dir := framesDir(t)
	for _, style := range playerStyles[1:] {
		for _, playing := range []bool{true, false} {
			a := newTestApp()
			a.settings.PlayerStyle = style.id
			a.pl.Cue(framesTracks(a))
			a.pl.SetLyrics(nil)
			a.pl.Seek(60 * time.Second)
			name := "retro-" + style.id + "-paused.png"
			if playing {
				a.pl.Hold(60 * time.Second)
				name = "retro-" + style.id + ".png"
			}
			a.nowPlaying, a.npPane = true, paneQueue
			tt := ui.NewTester(a.view, 1180, 780)
			tt.SetDark(true)
			settled(tt)
			saveFrame(t, dir, name, tt.Image())
		}
	}
}

// d2HomeApp is Home over a small library and a song part-way through, the
// state the D2 frames look at.
func d2HomeApp(t *testing.T) *app {
	t.Helper()
	a := newTestApp()
	without(a, "isLiked")
	a.account = &music.Account{ID: "1", Name: "Alex"}
	a.liked = map[string]bool{"1": true}
	a.local = local.New(t.TempDir())
	tracks := framesTracks(a)
	a.library.recent = tracks
	a.library.mine = []music.Playlist{{ID: "10", Name: "Evening Walks", ImageURL: "cover:0", Mine: true}}
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.pl.Seek(75 * time.Second)
	return a
}

// With MM_FRAMES set, saves Listening Home and Signal in light, dark and compact layouts.
func TestD2HomeFrames(t *testing.T) {
	dir := framesDir(t)
	for _, spec := range []struct {
		name          string
		width, height int
		dark, signal  bool
	}{
		{"d2-home-light.png", 1440, 900, false, false},
		{"d2-home-dark.png", 1440, 900, true, false},
		{"d2-home-narrow.png", 900, 700, false, false},
		{"d2-home-narrow-dark.png", 900, 700, true, false},
		{"d2-signal-light.png", 1440, 900, false, true},
		{"d2-signal-dark.png", 1440, 900, true, true},
		{"d2-signal-narrow.png", 900, 700, false, true},
	} {
		a := d2HomeApp(t)
		tt := ui.NewTester(a.view, spec.width, spec.height)
		tt.SetDark(spec.dark)
		settled(tt)
		if spec.signal {
			if err := tt.Click("Show Playback Details"); err != nil {
				t.Fatal(err)
			}
			settled(tt)
		}
		saveFrame(t, dir, spec.name, tt.Image())
	}
}

// d2HomeLibraryApp is d2HomeApp with one song indexed in its local library, so
// the Home strip names it rather than offering to scan.
func d2HomeLibraryApp(t *testing.T) *app {
	t.Helper()
	a := d2HomeApp(t)
	wav := make([]byte, 46)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], 38)
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], 8000)
	binary.LittleEndian.PutUint32(wav[28:], 8000)
	binary.LittleEndian.PutUint16(wav[32:], 1)
	binary.LittleEndian.PutUint16(wav[34:], 8)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], 2)
	wav[44], wav[45] = 128, 128
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "silence.wav"), wav, 0o600); err != nil {
		t.Fatal(err)
	}
	a.local.AddFolders(folder)
	deadline := time.Now().Add(5 * time.Second)
	for (a.local.Scanning() || a.local.TrackCount() == 0) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.local.TrackCount(); got != 1 {
		t.Fatalf("indexed %d songs, want 1", got)
	}
	return a
}

// With MM_FRAMES set, saves the non-empty local library strip in light, dark and compact layouts.
func TestD2HomeLibraryFrames(t *testing.T) {
	dir := framesDir(t)
	for _, spec := range []struct {
		name          string
		width, height int
		dark          bool
	}{
		{"d2-home-library-light.png", 1440, 900, false},
		{"d2-home-library-dark.png", 1440, 900, true},
		{"d2-home-library-narrow.png", 900, 700, false},
	} {
		a := d2HomeLibraryApp(t)
		tt := ui.NewTester(a.view, spec.width, spec.height)
		tt.SetDark(spec.dark)
		settled(tt)
		saveFrame(t, dir, spec.name, tt.Image())
	}
}

// With MM_FRAMES set, saves Home's shortcuts and library row in a wider
// pseudo-locale in light, dark and compact layouts.
func TestD2HomePseudoFrames(t *testing.T) {
	dir := framesDir(t)
	defer i18n.SetLanguage(i18n.English)
	i18n.SetLanguage(i18n.Pseudo)
	for _, spec := range []struct {
		name          string
		width, height int
		dark          bool
	}{
		{"d2-home-pseudo-light.png", 1440, 900, false},
		{"d2-home-pseudo-dark.png", 1440, 900, true},
		{"d2-home-pseudo-narrow.png", 900, 700, false},
	} {
		a := d2HomeLibraryApp(t)
		tt := ui.NewTester(a.view, spec.width, spec.height)
		tt.SetDark(spec.dark)
		settled(tt)
		saveFrame(t, dir, spec.name, tt.Image())
	}
}

// With MM_FRAMES set, saves Home in Chinese in light, dark and compact layouts.
func TestD2HomeChineseFrames(t *testing.T) {
	dir := framesDir(t)
	defer i18n.SetLanguage(i18n.English)
	i18n.SetLanguage(i18n.Chinese)
	for _, spec := range []struct {
		name          string
		width, height int
		dark          bool
	}{
		{"d2-home-zh-light.png", 1440, 900, false},
		{"d2-home-zh-dark.png", 1440, 900, true},
		{"d2-home-zh-narrow.png", 900, 700, false},
		{"d2-home-zh-narrow-dark.png", 900, 700, true},
	} {
		a := d2HomeApp(t)
		tt := ui.NewTester(a.view, spec.width, spec.height)
		tt.SetDark(spec.dark)
		settled(tt)
		saveFrame(t, dir, spec.name, tt.Image())
	}
}
