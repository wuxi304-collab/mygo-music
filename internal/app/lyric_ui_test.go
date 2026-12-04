package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/lyrics"
)

// The global offset moves the clock used for lyrics, not the music's clock.
func TestLyricOffsetShiftsWords(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := &app{settings: settings{LyricOffset: 500}}
	if got := a.shiftedLyricTime(2 * time.Second); got != 1500*time.Millisecond {
		t.Errorf("offset +500 ms: %v", got)
	}
	a.settings.LyricOffset = -300
	if got := a.shiftedLyricTime(2 * time.Second); got != 2300*time.Millisecond {
		t.Errorf("offset -300 ms: %v", got)
	}
	if got := lyricOffsetText(100); !strings.Contains(got, "100") {
		t.Errorf("offset text %q", got)
	}
}

// A source's known short reason is shown in the listener's language, while an
// unknown parser message stays out of the ordinary lyric view.
func TestLyricReasonShown(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	if got := lyricReason("no timed lines"); got == "" {
		t.Errorf("known reason became %q", got)
	}
	if got := lyricReason("something new"); got != "Lyrics are temporarily unavailable" {
		t.Errorf("unknown reason leaked into the ordinary view as %q", got)
	}
}

// Empty lyrics are not called instrumental, and an unfinished lookup stays unknown.
func TestLyricStatusDoesNotInferInstrumental(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	if got := lyricStatus(lyrics.Meta{}, false, false); got != "Not checked" {
		t.Fatalf("unfinished lookup: %q", got)
	}
	if got := lyricStatus(lyrics.Meta{}, true, false); got != "No lyrics found" {
		t.Fatalf("empty lookup: %q", got)
	}
	if got := lyricStatus(lyrics.Meta{Reason: "instrumental"}, true, false); got != "Instrumental" {
		t.Fatalf("explicit instrumental: %q", got)
	}
	if lyricReason("the file could not be read") == lyricReason("the source answered no lyrics") {
		t.Fatal("read failure and missing lyrics have the same explanation")
	}
}

// Lyrics Tools exposes source provenance, parser detail and a reason for disabled Apply.
func TestLyricToolsShowProvenanceAndApplyReason(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(lyrics.Build("[00:01.00]words\n", ""))
	a.pl.SetLyricsInfo(lyrics.Meta{Source: "song.lrc", Format: "LRC", Reason: "the source could not read them", Detail: "service said 403"})
	a.lyricTools = true
	tt := ui.NewTester(func(c *ui.Context) { a.lyricToolsDialog(c) }, 1180, 780)
	settled(tt)
	if _, ok := tt.AccessByRole(ui.RoleRegion, "Lyric Details"); !ok {
		t.Fatal("lyric provenance region is missing")
	}
	for _, text := range []string{"song.lrc", "LRC", "service said 403"} {
		if _, ok := tt.Find(text); !ok {
			t.Fatalf("lyric provenance is missing %q", text)
		}
	}
	if err := tt.Click("Edit Current Line"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.openLyricDraft()
	tt.Frame()
	apply, ok := tt.AccessByRole(ui.RoleButton, "Apply to This Playback")
	if !ok || apply.Description != "Edit a line before applying" {
		t.Fatalf("disabled apply has no visible reason: %+v present=%v", apply, ok)
	}
}

// The lyrics pane's button switches between the original and the translation,
// and the choice is kept for the next song.
func TestLyricToggleSwitchesView(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(lyrics.Build("[00:01.00]words\n", "[00:01.00]translated words\n"))
	a.pl.Hold(10 * time.Second)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1180, 780)
	settled(tt)

	if a.settings.LyricsTranslationOnly {
		t.Fatal("the toggle starts on for this test")
	}
	if err := tt.Click("Original"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.LyricsTranslationOnly {
		t.Error("clicking the original did not switch to the translation")
	}
	if err := tt.Click("Translation"); err != nil {
		t.Fatal(err)
	}
	if a.settings.LyricsTranslationOnly {
		t.Error("clicking the translation did not switch back")
	}
}

// With MM_FRAMES set, saves the lyrics pane with where the words came from,
// their format and the translation toggle, to look at in the native styling.
func TestLyricInfoFrame(t *testing.T) {
	dir := framesDir(t)
	a := newTestApp()
	a.pl.Cue(framesTracks(a))
	a.pl.SetLyrics(lyrics.Build(
		"[00:04.00]The sky goes green at the edges\n[00:09.00]And everyone stops to look\n[00:14.00]Nobody says a word",
		"[00:04.00]天边泛起绿光\n[00:09.00]所有人都停下来看\n[00:14.00]没有人说话",
	))
	a.pl.SetLyricsInfo(lyrics.Meta{Source: "song.lrc", Format: "LRC with translation"})
	a.pl.Hold(9 * time.Second)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Advance(2 * time.Second)
	tt.Frame()
	saveFrame(t, dir, "lyrics-info.png", tt.Image())
}
