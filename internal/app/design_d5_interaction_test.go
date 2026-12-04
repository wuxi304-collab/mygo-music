package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/lyrics"
	"musme/internal/music"
)

// A progress click commits the clicked fraction without moving to another song.
func TestD5ProgressClickCommits(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "Current"), {ID: "8", Name: "Next"}})
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	bar, ok := tt.Find("Progress")
	if !ok {
		t.Fatal("progress bar is missing")
	}
	tt.Press(bar.X+bar.W*0.25, bar.Y+bar.H/2)
	tt.Frame()
	tt.Release(bar.X+bar.W*0.25, bar.Y+bar.H/2)
	tt.Frame()
	tt.Frame()
	if got := a.pl.Position(); got < 49*time.Second || got > 51*time.Second {
		t.Fatalf("click committed %v, want about 50s", got)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "7" {
		t.Fatalf("click changed the current song: %+v", cur)
	}
}

// Progress Home, arrow and End use the native slider range and keep the final second protected.
func TestD5ProgressKeyboardBounds(t *testing.T) {
	a := newTestApp()
	tr := song("7", "Current")
	a.pl.Cue([]music.Track{tr})
	a.pl.Seek(100 * time.Second)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	if err := tt.Click("Progress"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	tt.Frame()
	if got := a.pl.Position(); got != 0 {
		t.Fatalf("Home left the progress at %v", got)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Frame()
	if got := a.pl.Position(); got < 1900*time.Millisecond || got > 2100*time.Millisecond {
		t.Fatalf("Right moved the progress to %v, want about 2s", got)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	tt.Frame()
	if got := a.pl.Position(); got < 198*time.Second || got > 199*time.Second {
		t.Fatalf("End left the progress at %v, want 199s", got)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "7" {
		t.Fatalf("End moved to another song: %+v", cur)
	}
}

// A lyric line click seeks to its real timestamp plus the global offset and relocates the active line.
func TestD5LyricClickSeeksAndRelocates(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.settings.LyricOffset = 500
	a.pl.Cue([]music.Track{song("7", "Current")})
	a.pl.SetLyrics(lyrics.Build(
		"[00:04.00]First line\n[00:14.00]Second line\n[00:24.00]Third line",
		"[00:04.00]第一行\n[00:14.00]第二行\n[00:24.00]第三行",
	))
	a.pl.Hold(time.Second)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1280, 800)
	settled(tt)
	if err := tt.Click("Second line"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if got := a.pl.Position(); got != 14500*time.Millisecond {
		t.Fatalf("lyric click seeked to %v, want 14.5s", got)
	}
	if a.lyricAt != 1 {
		t.Fatalf("active lyric row is %d, want the clicked second row", a.lyricAt)
	}
}

// Lab and lyric choices survive the same JSON load/save path used after an app restart.
func TestD5SettingsRoundTrip(t *testing.T) {
	old, _ := mygo.App.Path(mygo.PathUserData)
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	defer mygo.App.SetPath(mygo.PathUserData, old)
	s := defaultSettings()
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	s.path = path
	s.Appearance, s.Language = "dark", i18n.English
	s.Smoke, s.Fog, s.StageSparks = true, true, true
	s.LyricsSize, s.LyricsAlign, s.LyricsTranslationOnly = 38, "center", true
	s.LyricOffset, s.AudioDevice, s.Volume, s.Quality = -250, "output-1", 0.37, "lossless"
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettings()
	if loaded.Appearance != "dark" || loaded.Language != i18n.English || !loaded.Smoke || !loaded.Fog || !loaded.StageSparks {
		t.Fatalf("Lab settings did not survive restart: %+v", loaded)
	}
	if loaded.LyricsSize != 38 || loaded.LyricsAlign != "center" || !loaded.LyricsTranslationOnly || loaded.LyricOffset != -250 {
		t.Fatalf("lyric settings did not survive restart: %+v", loaded)
	}
	if loaded.AudioDevice != "output-1" || loaded.Volume != 0.37 || loaded.Quality != "lossless" {
		t.Fatalf("playback settings changed during Lab persistence: %+v", loaded)
	}
}
