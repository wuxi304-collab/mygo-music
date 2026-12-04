package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

func TestArtistProfileMatchesNameVariants(t *testing.T) {
	dir := t.TempDir()
	oldPath, _ := mygo.App.Path(mygo.PathUserData)
	mygo.App.SetPath(mygo.PathUserData, dir)
	defer mygo.App.SetPath(mygo.PathUserData, oldPath)
	path := filepath.Join(dir, "artist-profiles.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	profiles := artistProfileFile{Version: 1, Profiles: []artistProfile{{
		Name: "Ａrtist  One", Biography: "saved biography", Country: "CN",
		SourceURL: "https://www.wikidata.org/wiki/Q1",
	}}}
	raw, err := json.Marshal(profiles)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	a := newTestApp()
	for _, name := range []string{"Artist One", " Artist   One ", "ａｒｔｉｓｔ one"} {
		got, ok := a.profileFor(name)
		if !ok || got.Biography != "saved biography" {
			t.Errorf("profileFor(%q) = %+v, %v; want the saved biography", name, got, ok)
		}
	}
}

// Each artist's name opens their page: from Now Playing, which closes, and
// from a song's row, which doesn't play the song as the row's click would.
func TestArtistNameOpensTheirPage(t *testing.T) {
	a := newTestApp()
	duet := music.Track{ID: "1", Name: "广寒宫", Artists: []music.Artist{{ID: "11", Name: "甲"}, {ID: "12", Name: "乙"}}, Duration: 200000}
	a.pl.Cue([]music.Track{duet})
	a.pl.SetLyrics(nil)
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Tracks: []music.Track{{ID: "2", Name: "起风了", Artists: []music.Artist{{ID: "13", Name: "丙"}}, Duration: 200000}},
	}}
	tt := ui.NewTester(a.view, 1200, 800)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// The second of two artists credited.
	if err := tt.Click("乙"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying || a.route != (route{page: pageArtist, src: "fake", id: "12"}) {
		t.Fatalf("after the click: Now Playing open %v, page %+v", a.nowPlaying, a.route)
	}

	tt.Advance(time.Second)
	tt.Frame()
	// Their name, at the start of the line it fills.
	r, ok := tt.Find("丙")
	if !ok {
		t.Fatal("no artist in the row")
	}
	tt.ClickAt(r.X+4, r.Y+r.H/2)
	tt.Frame()
	if a.route != (route{page: pageArtist, src: "fake", id: "13"}) {
		t.Fatalf("a row's artist opened %+v", a.route)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != duet.ID {
		t.Errorf("a click on a row's artist played %+v", cur)
	}

	// Back goes to the artist before.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route.id != "12" {
		t.Errorf("back went to %+v", a.route)
	}
}

// Collaborators are the other artists credited on an artist's songs, once
// each and in order, without the artist themself. A later credit carrying an
// ID upgrades the name-only entry from an earlier one.
func TestArtistCollaborators(t *testing.T) {
	ar := music.Artist{ID: "12", Name: "乙"}
	tracks := []music.Track{
		{Artists: []music.Artist{{ID: "12", Name: "乙"}, {ID: "13", Name: "丙"}}},
		{Artists: []music.Artist{{ID: "12", Name: "乙"}, {ID: "13", Name: "丙"}, {ID: "14", Name: "丁"}}},
		// The same names again, the source giving no IDs this time.
		{Artists: []music.Artist{{Name: "乙"}, {Name: "丙"}}},
	}
	got := artistCollaborators(ar, tracks)
	want := []music.Artist{{ID: "13", Name: "丙"}, {ID: "14", Name: "丁"}}
	if !slices.Equal(got, want) {
		t.Fatalf("collaborators are %+v, want %+v", got, want)
	}
	if got := artistCollaborators(ar, nil); len(got) != 0 {
		t.Fatalf("an artist without songs has collaborators %+v", got)
	}
}

// An artist's Albums tab lists their albums, each opening its page, and is
// still chosen on the way back.
func TestArtistAlbums(t *testing.T) {
	a := newTestApp()
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Tracks: []music.Track{song("1", "老歌")},
		Albums: []music.Album{{ID: "8", Name: "迷跡波"}},
	}}
	a.open(route{page: pageArtist, id: "12"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("迷跡波"); ok {
		t.Fatal("the albums show before their tab is chosen")
	}
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, src: "fake", id: "8"}) {
		t.Fatalf("the album opened %+v", a.route)
	}
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if _, ok := tt.Find("迷跡波"); !ok {
		t.Error("the tab went back to the songs")
	}
}

// An album's breadcrumb returns to the library without using browser history.
func TestAlbumBreadcrumbReturnsToLibrary(t *testing.T) {
	a := newTestApp()
	a.albums["8"] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: "8", Name: "Record"}}}
	a.open(route{page: pageAlbum, id: "8"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Back to Music Library"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageHome, src: "fake"}) {
		t.Fatalf("breadcrumb opened %+v", a.route)
	}
}

// An album cover plays its uncached tracks and queues them without opening the page.
func TestAlbumCardPlaybackAndQueue(t *testing.T) {
	a := newTestApp()
	tracks := []music.Track{song("1", "First"), song("2", "Second"), song("3", "Third")}
	for i := range tracks {
		tracks[i].Source = "fake"
	}
	asked := make(chan string, 4)
	ch := posts(a)
	fake(a).album = func(id string) (*music.AlbumPage, error) {
		asked <- id
		return &music.AlbumPage{Album: music.Album{ID: id, Name: "迷跡波"}, Tracks: tracks}, nil
	}
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Albums: []music.Album{{ID: "8", Name: "迷跡波"}},
	}}
	a.open(route{page: pageArtist, id: "12"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	r, ok := tt.Find("迷跡波")
	if !ok {
		t.Fatal("no album card")
	}
	x, y := r.X+r.W-29, r.Y+r.W-29
	if err := tt.RightClick("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add Album to Queue"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, asked, "the album load"); id != "8" {
		t.Fatalf("loaded album %q", id)
	}
	runPost(t, ch)
	if len(a.pl.Queue()) != 3 {
		t.Fatalf("album queue has %d tracks, want 3", len(a.pl.Queue()))
	}
	tt.Move(x, y)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("Play"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pageArtist || a.pl.Current() == nil || a.pl.Current().ID != "1" || len(a.pl.Queue()) != 3 {
		t.Fatalf("cover play: route=%+v current=%+v queue=%+v", a.route, a.pl.Current(), a.pl.Queue())
	}
}

// Saving an album card updates the owning artist cache and survives a rebuild.
func TestAlbumCardSavePersists(t *testing.T) {
	a := newTestApp()
	a.account = &music.Account{ID: "1"}
	ch := posts(a)
	asked := make(chan bool, 2)
	fake(a).saveAlbum = func(id string, on bool) error { asked <- on; return nil }
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Albums: []music.Album{{ID: "8", Name: "迷跡波"}},
	}}
	a.open(route{page: pageArtist, id: "12"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Save Album"); err != nil {
		t.Fatal(err)
	}
	if !wait(t, asked, "the album save") {
		t.Fatal("album save was not requested")
	}
	runPost(t, ch)
	tt.Frame()
	if !a.artists["12"].page.Albums[0].Saved {
		t.Fatal("the saved album reverted in its owning cache")
	}
	if err := tt.RightClick("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), "Unsave Album") {
		t.Fatalf("rebuilt card still offers %q", tt.Menu())
	}
}

// A failed album-card load reports the failure and leaves the action retryable.
func TestAlbumCardLoadFailureIsReported(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	asked := make(chan string, 2)
	fake(a).album = func(id string) (*music.AlbumPage, error) {
		asked <- id
		return nil, errors.New("offline")
	}
	a.artists["12"] = &artistData{page: &music.ArtistPage{
		Artist: music.Artist{ID: "12", Name: "乙"},
		Albums: []music.Album{{ID: "8", Name: "迷跡波"}},
	}}
	a.open(route{page: pageArtist, id: "12"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Album"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, asked, "the album load"); id != "8" {
		t.Fatalf("loaded album %q", id)
	}
	runPost(t, ch)
	if a.toast == "" {
		t.Fatal("failed album load disappeared without a message")
	}
	if d := a.albums["8"]; d == nil || d.loading || d.err == "" {
		t.Fatalf("failed album is not retryable: %+v", d)
	}
}

// Follow follows an artist at once, and asks the source to; a second click
// waits for the first, and a follow the source refuses goes back.
func TestFollowArtist(t *testing.T) {
	asked := make(chan bool, 4)
	var answer error
	a := newTestApp()
	ch := posts(a)
	fake(a).follow = func(id string, on bool) error { asked <- on; return answer }
	a.account = &music.Account{ID: "1"}
	a.artists["12"] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "乙"}}}
	a.open(route{page: pageArtist, id: "12"})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("Follow"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	artist := &a.artists["12"].page.Artist
	if !artist.Following || !wait(t, asked, "the follow") {
		t.Fatal("not followed")
	}
	if err := tt.Click("Following"); err != nil {
		t.Fatal(err)
	}
	if len(asked) > 0 || !artist.Following {
		t.Error("unfollowed before the follow landed")
	}
	runPost(t, ch)
	tt.Frame()

	answer = errors.New("offline")
	if err := tt.Click("Following"); err != nil {
		t.Fatal(err)
	}
	if artist.Following || wait(t, asked, "the unfollow") {
		t.Fatal("not unfollowed at once")
	}
	runPost(t, ch)
	if !artist.Following {
		t.Error("an unfollow the source refused stayed")
	}
}
