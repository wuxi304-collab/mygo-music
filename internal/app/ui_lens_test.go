package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

// Ctrl+K opens the native Lens, moves focus to its search field, and closes it again.
func TestLensShortcutAndFocus(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if !a.lens.open || !tt.Focused("Lens Search") {
		t.Fatalf("Lens open=%v focused=%v", a.lens.open, tt.Focused("Lens Search"))
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.lens.open {
		t.Fatal("Ctrl+K left Lens open")
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.lens.open {
		t.Fatal("Escape left Lens open")
	}
}

// Typing filters real commands, and Enter runs the selected queue action.
func TestLensKeyboardExecutesRealCommand(t *testing.T) {
	a := newTestApp()
	tr := song("current", "Current")
	tr.Source = "fake"
	a.pl.Cue([]music.Track{tr})
	tt := ui.NewTester(a.view, 760, 800)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("queue")
	tt.Frame()
	r, ok := tt.Find("Open Queue")
	if !ok {
		t.Fatalf("queue command missing: %q", tt.Texts())
	}
	if r.X < 0 || r.X+r.W > 760 {
		t.Fatalf("compact queue command is outside the window: %+v", r)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.lens.open || !a.queueOpen || a.nowPlaying {
		t.Fatalf("lens=%v queue=%v nowPlaying=%v", a.lens.open, a.queueOpen, a.nowPlaying)
	}
}

// Lens plays a track returned by the active source's real Search method.
func TestLensSearchPlaysSourceResult(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	asked := make(chan music.SearchKind, 8)
	fake(a).search = func(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
		asked <- kind
		if query != "needle" {
			t.Errorf("searched %q", query)
		}
		res := &music.SearchResult{}
		if kind == music.SearchTracks {
			res.Tracks = []music.Track{song("found", "Needle Song")}
		}
		if kind == music.SearchAlbums {
			res.Albums = []music.Album{{ID: "album", Name: "Needle Album"}}
		}
		return res, nil
	}
	a.openLens()
	a.lens.query, a.lens.gen = "needle", 1
	a.runLensSearch(a.lens.gen, a.library, "needle")
	runPost(t, ch)
	for _, kind := range []music.SearchKind{music.SearchTracks, music.SearchAlbums, music.SearchArtists, music.SearchPlaylists} {
		if got := wait(t, asked, "search kind"); got != kind {
			t.Fatalf("searched %v, want %v", got, kind)
		}
	}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	if err := tt.Click("Needle Song"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "found" || cur.Source != "fake" {
		t.Fatalf("playing %+v", cur)
	}
}

// Search replies from an old query, a closed panel, or a previous source never replace current results.
func TestLensRejectsStaleSearchResults(t *testing.T) {
	for _, why := range []string{"query", "closed", "source"} {
		t.Run(why, func(t *testing.T) {
			a := newTestApp()
			ch := posts(a)
			fake(a).search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
				return &music.SearchResult{Tracks: []music.Track{song("old", "Old Result")}}, nil
			}
			a.openLens()
			a.lens.query, a.lens.gen = "old", 1
			gen := a.lens.gen
			lib := a.library
			switch why {
			case "query":
				a.lens.query, a.lens.gen = "new", 2
			case "closed":
				a.closeLens()
			case "source":
				other := addFake(a, newFakeSource("other"))
				a.library = other
			}
			a.runLensSearch(gen, lib, "old")
			runPost(t, ch)
			for _, item := range a.lens.items {
				if item.key == "track:old" {
					t.Fatal("stale search result was kept")
				}
			}
		})
	}
}

// A failed source search is shown as a failure without inventing result rows.
func TestLensSearchFailureIsVisible(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	fake(a).search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return nil, errors.New("offline")
	}
	a.openLens()
	a.lens.query, a.lens.gen = "needle", 1
	a.runLensSearch(a.lens.gen, a.library, "needle")
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	if !a.lens.failed {
		t.Fatal("the failed search was not recorded")
	}
	for _, item := range a.lens.items {
		if item.track != nil {
			t.Fatalf("failed search invented a playable track: %+v", item)
		}
	}
	if alert, ok := tt.AccessByRole(ui.RoleAlert, ""); !ok || alert.Name == "" || alert.Bounds.H <= 0 {
		t.Fatalf("search failure has no visible accessible alert: %+v, present=%v", alert, ok)
	}
}

// Unavailable search results cannot be played, and Unicode matches stay on rune boundaries.
func TestLensDisabledResultAndUnicodeMatch(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	tr := song("gone", "Kelvin")
	tr.Unavailable = true
	fake(a).search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{Tracks: []music.Track{tr}}, nil
	}
	a.openLens()
	a.lens.query, a.lens.gen = "k", 1
	a.runLensSearch(a.lens.gen, a.library, "k")
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	result, ok := tt.AccessByRole(ui.RoleButton, "Kelvin")
	if !ok || result.Description == "" {
		t.Fatalf("unavailable result has no accessible reason: %+v present=%v", result, ok)
	}
	if err := tt.Click("Kelvin"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Current() != nil {
		t.Fatal("an unavailable result played")
	}
	runes, at := lensMatchRange("AKelvin", "k")
	if at != 1 || string(runes[at:at+1]) != "K" || string(runes) != "AKelvin" {
		t.Fatalf("match at %d in %q", at, string(runes))
	}
}

// Rebuilding the panel does not restart the debounce or schedule a second source search.
func TestLensRebuildKeepsSinglePendingSearch(t *testing.T) {
	a := newTestApp()
	a.openLens()
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	tt.Type("queue")
	tt.Frame()
	if a.lens.timer == nil || !a.lens.loading {
		t.Fatal("typing did not schedule a source search")
	}
	defer func() {
		if a.lens.timer != nil {
			a.lens.timer.Stop()
		}
	}()
	gen, timer := a.lens.gen, a.lens.timer
	for range 3 {
		tt.Frame()
	}
	if a.lens.gen != gen || a.lens.timer != timer {
		t.Fatal("a rebuild restarted the pending search")
	}
}

// Reopening Lens starts with a blank query instead of showing stale text beside fresh commands.
func TestLensReopenClearsQuery(t *testing.T) {
	a := newTestApp()
	a.openLens()
	a.lens.query, a.lens.searched = "old", "old"
	a.closeLens()
	a.openLens()
	if a.lens.query != "" || a.lens.searched != "" {
		t.Fatalf("reopened query=%q searched=%q", a.lens.query, a.lens.searched)
	}
}

// Escape and backdrop dismissal cancel a pending search instead of only hiding Lens.
func TestLensDismissalCancelsPendingSearch(t *testing.T) {
	for _, dismissal := range []string{"escape", "backdrop"} {
		t.Run(dismissal, func(t *testing.T) {
			a := newTestApp()
			a.openLens()
			tt := ui.NewTester(a.view, 1100, 760)
			tt.Frame()
			tt.Type("queue")
			tt.Frame()
			if a.lens.timer == nil || !a.lens.loading {
				t.Fatal("typing did not schedule a source search")
			}
			gen := a.lens.gen
			if dismissal == "escape" {
				tt.Key(0, ui.KeyEscape)
			} else {
				tt.ClickAt(20, 400)
			}
			tt.Frame()
			if a.lens.open || a.lens.timer != nil || a.lens.loading || a.lens.gen <= gen {
				t.Fatalf("dismissal left search state behind: %+v", a.lens)
			}
		})
	}
}

// A Lens track uses the same real queue actions as every other song menu.
func TestLensResultAddsToQueue(t *testing.T) {
	a := newTestApp()
	current := song("current", "Current")
	current.Source = "fake"
	a.pl.Cue([]music.Track{current})
	ch := posts(a)
	fake(a).search = func(string, music.SearchKind, int) (*music.SearchResult, error) {
		return &music.SearchResult{Tracks: []music.Track{song("found", "Needle Song")}}, nil
	}
	a.openLens()
	a.lens.query, a.lens.gen = "needle", 1
	a.runLensSearch(a.lens.gen, a.library, "needle")
	runPost(t, ch)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	if err := tt.RightClick("Needle Song"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	tt.Frame()
	if err := tt.RightClick("Needle Song"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; menu %q", err, tt.Menu())
	}
	q := a.pl.Queue()
	if len(q) != 2 || q[1].ID != "found" || q[1].Source != "fake" {
		t.Fatalf("queue after Lens actions: %+v", q)
	}
}
