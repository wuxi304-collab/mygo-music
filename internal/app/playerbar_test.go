package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

// The player bar keeps every required control at its 40-DIP hit target at the
// narrowest window, with the progress bar clear of the controls beside it.
// The window got squeezed before: the quality chip took text width even when
// nothing was measured, and the middle column crowded the right group.
func TestPlayerBarControlsStayHitSized(t *testing.T) {
	a := newTestApp()
	// The Search page, so the labels found are the bar's own: Home has a
	// Lyrics card that shares the button's label.
	a.route = route{page: pageSearch, src: "fake"}
	tr := music.Track{ID: "7", Name: "那些你很冒险的梦 (Live)", Artists: []music.Artist{{Name: "林俊杰"}}, Duration: 199000}
	a.pl.Cue([]music.Track{tr})
	a.pl.Seek(25_000_000_000)
	tt := ui.NewTester(a.view, 880, 600)
	tt.Frame()

	for _, label := range []string{
		"Open Now Playing", "Shuffle", "Previous", "Play/Pause", "Next", "Repeat",
		"Show Playback Details", "Lyrics", "Queue", "Volume",
	} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%s missing from the bar", label)
		}
		if r.W < minHitTarget-0.5 || r.H < minHitTarget-0.5 {
			t.Errorf("%s is %.1fx%.1f, under the %d-DIP target", label, r.W, r.H, minHitTarget)
		}
		if r.Y < 600-playerBarHeight-0.5 || r.Y+r.H > 600.5 {
			t.Errorf("%s runs outside the bar: y %.1f..%.1f", label, r.Y, r.Y+r.H)
		}
	}

	progress, ok := tt.Find("Progress")
	if !ok {
		t.Fatal("no progress bar")
	}
	for _, label := range []string{"Show Playback Details", "Lyrics", "Queue", "Volume"} {
		r, _ := tt.Find(label)
		if progress.X+progress.W > r.X+0.5 {
			t.Errorf("progress bar ends at %.1f, under %s at %.1f", progress.X+progress.W, label, r.X)
		}
	}

	// With nothing measured it is only the Signal icon, not an "Unknown" chip.
	if badge, ok := tt.Find("Show Playback Details"); !ok || badge.W > 50 {
		t.Errorf("quality badge is %.1f wide with no measurement", badge.W)
	}
}
