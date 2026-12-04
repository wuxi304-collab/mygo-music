package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

// Cinema keeps the seven requested modes in order, with the original Flow,
// Steps and Tilt IDs and Tilt's early lyric lookahead.
func TestCinemaRegistry(t *testing.T) {
	want := []struct {
		id    string
		label string
		kind  cinemaModeKind
	}{
		{"", "Flow", cinemaLyrics},
		{"partita", "Steps", cinemaLyrics},
		{"tilt", "Tilt", cinemaLyrics},
		{"cover", "Cover Focus", cinemaCover},
		{"artist-portrait", "Artist Portrait", cinemaPortrait},
		{"album-archive", "Album Archive", cinemaAlbum},
		{"queue-wall", "Queue Wall", cinemaQueue},
		{"minimal", "Minimal", cinemaMinimal},
	}
	if len(cinemaModes) != len(want) {
		t.Fatalf("Cinema has %d modes, want %d", len(cinemaModes), len(want))
	}
	for i, mode := range cinemaModes {
		if mode.id != want[i].id || mode.label != want[i].label || mode.kind != want[i].kind {
			t.Errorf("mode %d is %+v, want %+v", i, mode, want[i])
		}
	}
	if &stageStyles[0] != &cinemaModes[0] {
		t.Fatal("Stage has a second mode registry that can drift from Cinema")
	}
	if got := selectedCinemaMode(cinemaTiltID).lookahead; got != tiltLead {
		t.Errorf("Tilt lookahead is %v, want %v", got, tiltLead)
	}
	if tiltLead != 250*time.Millisecond {
		t.Errorf("Tilt lookahead is %v, want 250ms", tiltLead)
	}
	if got := selectedCinemaMode("not-a-mode"); got.id != cinemaFlowID {
		t.Errorf("unknown mode selected %q, want Flow", got.id)
	}
}

// Rapid mode changes persist the newest snapshot rather than allowing an older
// asynchronous settings write to finish last.
func TestCinemaModeWritesLatestSnapshot(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	for _, mode := range cinemaModes {
		a.chooseCinemaMode(mode.id)
	}
	cinemaSettingsSaves.wg.Wait()
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved settings
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.StageStyle != cinemaMinimalID {
		t.Errorf("rapid mode changes persisted %q, want %q", saved.StageStyle, cinemaMinimalID)
	}
}

type cinemaPortraitPool map[[2]string][]VerifiedArtistPortrait

func (p cinemaPortraitPool) Portraits(source, artistID string) []VerifiedArtistPortrait {
	return p[[2]string{source, artistID}]
}

// A portrait requires an explicitly verified source/artist match; a local
// artist image and portraits belonging to another identity are not evidence.
func TestVerifiedPortraitIdentity(t *testing.T) {
	SetVerifiedPortraitProvider(nil)
	defer SetVerifiedPortraitProvider(nil)
	tr := &music.Track{Source: "fake", Artists: []music.Artist{{ID: "artist", Name: "Artist", ImageURL: "https://unverified.invalid/album.jpg"}}}
	if _, ok := verifiedPortraitForTrack(tr); ok {
		t.Fatal("Artist.ImageURL was treated as a verified portrait")
	}
	SetVerifiedPortraitProvider(cinemaPortraitPool{
		{"other", "artist"}: {{Source: "other", ArtistID: "artist", URL: "https://verified.invalid/other.jpg"}},
		{"fake", "other"}:   {{Source: "fake", ArtistID: "other", URL: "https://verified.invalid/wrong-artist.jpg"}},
	})
	if _, ok := verifiedPortraitForTrack(tr); ok {
		t.Fatal("a portrait from another source or artist was accepted")
	}
	verified := VerifiedArtistPortrait{Source: "fake", ArtistID: "artist", URL: "https://verified.invalid/artist.jpg", Credit: "Verified Archive"}
	SetVerifiedPortraitProvider(cinemaPortraitPool{
		{"fake", "artist"}: {
			{Source: "fake", ArtistID: "other", URL: "https://verified.invalid/wrong.jpg"},
			verified,
			verified,
		},
	})
	got, ok := verifiedPortraitForTrack(tr)
	if !ok || got != verified {
		t.Fatalf("verified portrait is %+v, %v; want %+v, true", got, ok, verified)
	}
}

// Artist Portrait shows the verified image's credit and never requests the
// source's unverified Artist.ImageURL as a portrait.
func TestArtistPortraitUsesVerifiedProvider(t *testing.T) {
	SetVerifiedPortraitProvider(nil)
	defer SetVerifiedPortraitProvider(nil)
	a := newTestApp()
	verifiedURL := "https://verified.invalid/artist.jpg"
	unverifiedURL := "https://unverified.invalid/album-artist.jpg"
	tr := song("track", "Song", "Artist")
	tr.Source = "fake"
	tr.Artists[0].ID, tr.Artists[0].ImageURL = "artist", unverifiedURL
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = cinemaPortraitID
	SetVerifiedPortraitProvider(cinemaPortraitPool{
		{"fake", "artist"}: {{Source: "fake", ArtistID: "artist", URL: verifiedURL, Credit: "Verified Archive"}},
	})
	// Keep the view's artwork request in memory; this test is about identity,
	// not networking or decoding.
	a.art.art[sized(verifiedURL, 900)] = &artwork{}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	if !tt.HasText("Photo credit: Verified Archive") {
		t.Fatalf("the verified portrait credit is not shown: %q", tt.Texts())
	}
	if _, requested := a.art.art[sized(unverifiedURL, 900)]; requested {
		t.Fatal("Artist Portrait requested unverified Artist.ImageURL")
	}
}

// Artist Portrait rotates through every verified photo of the artist, and a
// fast change to another artist starts at their first photo rather than
// leaving the previous artist's picture up.
func TestArtistPortraitRotatesVerifiedPhotos(t *testing.T) {
	SetVerifiedPortraitProvider(nil)
	defer SetVerifiedPortraitProvider(nil)
	a := newTestApp()
	tr := song("track", "Song", "Artist")
	tr.Source = "fake"
	tr.Artists[0].ID = "artist"
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = cinemaPortraitID
	SetVerifiedPortraitProvider(cinemaPortraitPool{
		{"fake", "artist"}: {
			{Source: "fake", ArtistID: "artist", URL: "https://verified.invalid/one.jpg", Credit: "First"},
			{Source: "fake", ArtistID: "artist", URL: "https://verified.invalid/two.jpg", Credit: "Second"},
		},
		{"fake", "other"}: {
			{Source: "fake", ArtistID: "other", URL: "https://verified.invalid/other.jpg", Credit: "Other"},
		},
	})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	if !tt.HasText("Photo credit: First") {
		t.Fatalf("the first verified photo is not showing: %q", tt.Texts())
	}
	tt.Advance(portraitInterval + time.Second)
	tt.Frame()
	if !tt.HasText("Photo credit: Second") {
		t.Fatalf("the portrait did not rotate: %q", tt.Texts())
	}

	other := song("other-track", "Other Song", "Other")
	other.Source = "fake"
	other.Artists[0].ID = "other"
	a.pl.Cue([]music.Track{other})
	settled(tt)
	if !tt.HasText("Photo credit: Other") {
		t.Fatalf("another artist kept the previous portrait: %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "Second") || strings.Contains(text, "First") {
			t.Fatalf("the previous artist's credit survived the change: %q", text)
		}
	}
}

// Minimal is a display mode: it hides the stage's transport but Space still
// plays and pauses, and Escape still leaves Now Playing.
func TestMinimalStageKeepsPlaybackKeys(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "Minimal Song", "Artist")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = cinemaMinimalID
	tt := ui.NewTester(a.view, 1000, 700)
	settled(tt)
	if got := len(tt.Texts()); got == 0 {
		t.Fatal("Minimal drew nothing")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !a.pl.Playing() {
		t.Fatal("Space did not play in Minimal")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("Escape did not leave Minimal")
	}
}

// With MM_FRAMES set, saves Artist Portrait rotating and the Minimal mode.
func TestCinemaPortraitAndMinimalFrames(t *testing.T) {
	dir := os.Getenv("MM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	SetVerifiedPortraitProvider(nil)
	defer SetVerifiedPortraitProvider(nil)
	a := newTestApp()
	tr := song("track", "那些你很冒险的梦", "林俊杰")
	tr.Source = "fake"
	tr.Artists[0].ID = "artist"
	tr.Album.ImageURL = "cover"
	colors := []ui.Color{ui.RGB(40, 70, 90), ui.RGB(120, 60, 40), ui.RGB(60, 90, 50)}
	giveCover(a, "cover", coverImage(ui.RGB(20, 30, 50), ui.RGB(90, 140, 170)))
	var portraits []VerifiedArtistPortrait
	for i, c := range colors {
		url := "https://verified.invalid/" + string(rune('a'+i)) + ".jpg"
		a.art.art[sized(url, 900)] = &artwork{bmp: ui.NewBitmap(coverImage(c, ui.RGB(20, 20, 20)))}
		portraits = append(portraits, VerifiedArtistPortrait{Source: "fake", ArtistID: "artist", URL: url, Credit: "Verified Photographer"})
	}
	SetVerifiedPortraitProvider(cinemaPortraitPool{{"fake", "artist"}: portraits})
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = cinemaPortraitID
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	saveFrame(t, dir, "p5-portrait-1.png", tt.Image())
	tt.Advance(portraitInterval + time.Second)
	tt.Frame()
	saveFrame(t, dir, "p5-portrait-2.png", tt.Image())
	a.settings.StageStyle = cinemaMinimalID
	a.settings.Smoke, a.settings.Fog = true, true
	settled(tt)
	saveFrame(t, dir, "p5-minimal.png", tt.Image())

	// The artist page's header, wide and narrow, with its one tab row.
	a.nowPlaying = false
	a.artists["artist"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "artist", Name: "林俊杰"},
		Tracks: []music.Track{song("one", "那些你很冒险的梦", "林俊杰"), song("two", "江南", "林俊杰", "阿信")},
		Albums: []music.Album{{ID: "album", Name: "因你而在"}},
	}}
	a.route = route{page: pageArtist, src: "fake", id: "artist"}
	for _, width := range []int{1200, 760} {
		tt := ui.NewTester(a.view, width, 800)
		settled(tt)
		saveFrame(t, dir, fmt.Sprintf("p5-artist-%d.png", width), tt.Image())
	}
}

// Queue Wall plays the real queue entry clicked and leaves an unavailable
// entry unable to replace the current song.
func TestQueueWallPlaysAndRejectsUnavailable(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{
		song("first", "First Song"),
		song("second", "Second Song"),
		song("unavailable", "Unavailable Song"),
	}
	for i := range tracks {
		tracks[i].Source = "fake"
	}
	tracks[2].Unavailable = true
	a.pl.Cue(tracks)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = cinemaQueueID
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	if err := tt.Click("Second Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current(); got == nil || got.ID != "second" || got.Source != "fake" {
		t.Fatalf("Queue Wall clicked track is %+v, want fake/second", got)
	}
	if err := tt.Click("Unavailable Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current(); got == nil || got.ID != "second" {
		t.Fatalf("an unavailable queue entry replaced the current track: %+v", got)
	}
	if got := len(a.pl.Queue()); got != len(tracks) {
		t.Errorf("Queue Wall changed the queue length to %d, want %d", got, len(tracks))
	}
}
