package app

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
	"musme/internal/music"
	"musme/internal/player"
)

// Choosing a Cinema mode from the Stage menu selects it and persists the
// choice; choosing Flow goes back to the classic lyric renderer.
func TestStageStyleMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.StageStyle = cinemaQueueID
	if err := a.settings.save(); err != nil {
		t.Fatal(err)
	}
	a.pl.Seek(2 * time.Second)
	tt.Move(600, 400)       // the pointer in the window shows the bar the menu is in
	tt.Advance(time.Second) // Now Playing slides into place
	for _, mode := range cinemaModes {
		if err := tt.Click("Stage Style"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(T(mode.label)); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if a.settings.StageStyle != mode.id {
			t.Errorf("chose %s: style %q, want %q", mode.label, a.settings.StageStyle, mode.id)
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
		if saved.StageStyle != mode.id {
			t.Errorf("persisted %q after choosing %s", saved.StageStyle, mode.label)
		}
	}
}

// Sparks in the stage's menu turns the sparks on, and again off, whatever
// the style.
func TestStageSparksMenu(t *testing.T) {
	a, tt, _ := playingApp()
	a.nowPlaying, a.npPane = true, paneStage
	a.settings.StageStyle = "tilt"
	tt.Move(600, 400)       // the pointer in the window shows the bar the menu is in
	tt.Advance(time.Second) // Now Playing slides into place
	for _, want := range []bool{true, false} {
		if err := tt.Click("Stage Style"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Sparks"); err != nil {
			t.Fatalf("%v; the menu shows %q", err, tt.Menu())
		}
		tt.Frame()
		if a.settings.StageSparks != want || a.settings.StageStyle != "tilt" {
			t.Errorf("sparks %v in %q, want %v in tilt", a.settings.StageSparks, a.settings.StageStyle, want)
		}
	}
}

// Timed lines a source answers, each word with its time, reach the stage: the
// words being sung there, the line's translation and the line next under them.
func TestTimedLyricsReachTheStage(t *testing.T) {
	a := newTestApp()
	ch := posts(a)
	a.pl = player.New(a.post)
	a.pl.Source = a.sourceByID
	fake(a).lyrics = func(string) (*music.Lyrics, error) {
		return &music.Lyrics{Lines: []music.LyricLine{
			{Start: 1000, End: 3000, Translation: "你好世界", Words: []music.LyricWord{{Start: 1000, End: 2000, Text: "hello "}, {Start: 2000, End: 3000, Text: "world"}}},
			{Start: 4000, End: 6000, Text: "the next line"},
		}}, nil
	}
	tr := song("7", "宝船")
	tr.Source = "fake"
	a.pl.PlayQueue([]music.Track{tr}, 0)
	until(t, ch, func() bool { _, loaded := a.pl.Lyrics(); return loaded })
	if lines, _ := a.pl.Lyrics(); len(lines) != 2 || lines[0].Text != "hello world" {
		t.Fatalf("lines %+v", lines)
	}

	a.pl.Hold(2500 * time.Millisecond)
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	for _, want := range []string{"hello ", "world", "你好世界", "the next line"} {
		if !tt.HasText(want) {
			t.Errorf("no %q on the stage: %q", want, tt.Texts())
		}
	}
}

// Lines without source word timings stay visible as whole lines in every style.
func TestUntimedLinesReachTheStage(t *testing.T) {
	a, tt, _ := playingApp()
	lines := []lyrics.Line{{At: 0, End: 5 * time.Second, Text: "whole line"}, {At: 10 * time.Second, End: 15 * time.Second, Text: "next line"}}
	a.pl.SetLyrics(lines)
	a.pl.Hold(1500 * time.Millisecond)
	a.nowPlaying, a.npPane = true, paneStage
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, style := range []string{"", "partita", "tilt"} {
		a.settings.StageStyle = style
		settled(tt)
		visible := tt.HasText("whole line")
		if style == "tilt" {
			visible = strings.Contains(strings.Join(tt.Texts(), ""), "wholeline")
		}
		if !visible {
			t.Errorf("style %q hid the untimed line: %q", style, tt.Texts())
		}
		if got, _ := a.pl.Lyrics(); len(got[0].Words) != 0 {
			t.Errorf("style %q mutated source timings: %+v", style, got[0].Words)
		}
	}
}

// A long line without source word timings shrinks to stay inside every stage style.
func TestLongUntimedLineFitsTheStage(t *testing.T) {
	line := lyrics.Line{At: 0, End: 8 * time.Second, Text: "And everyone stops to look at what the changing sky has quietly revealed"}
	for _, width := range []int{880, 1280, 1440, 1920} {
		a := newTestApp()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(black).Children(func() {
				a.stageLine(c, &line, 4500*time.Millisecond, min(64, max(36, float32(width)*0.045)), float32(width), 600, 1, white)
			})
		}, width, 600)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for _, style := range []string{"", "partita", "tilt"} {
			a.settings.StageStyle = style
			tt.Frame()
			left, right := float32(width), float32(0)
			texts := 0
			for _, info := range tt.AccessAll() {
				if info.Role != ui.RoleText || info.Name == "" || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
					continue
				}
				texts++
				left = min(left, info.Bounds.X)
				right = max(right, info.Bounds.X+info.Bounds.W)
			}
			if texts == 0 {
				t.Fatalf("%d/%s: long line is missing: %q", width, style, tt.Texts())
			}
			if left < -0.5 || right > float32(width)+0.5 {
				t.Errorf("%d/%s: long line extends outside the stage: [%g, %g]", width, style, left, right)
			}
		}
	}
}

// Tilt omits its spark overlay under Energy Saver while normal playback still draws it.
func TestTiltSparksRespectEnergySaver(t *testing.T) {
	line := lyrics.Line{At: 0, End: time.Second, Text: "spark", Words: []lyrics.Word{{Text: "spark", Start: 0, End: time.Second}}}
	render := func(lowPower, sparks bool) *image.RGBA {
		a := newTestApp()
		a.settings.LowPower, a.settings.StageSparks, a.settings.StageStyle = lowPower, sparks, "tilt"
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Fill().Background(black).Children(func() {
				a.stageLine(c, &line, 250*time.Millisecond, 72, 800, 500, 1, ui.RGB(255, 90, 30))
			})
		}, 800, 500)
		tt.Frame()
		return tt.Image()
	}
	different := func(a, b *image.RGBA) int {
		n := 0
		for i := range a.Pix {
			if a.Pix[i] != b.Pix[i] {
				n++
			}
		}
		return n
	}
	if n := different(render(false, true), render(false, false)); n == 0 {
		t.Fatal("normal Tilt playback did not draw its spark overlay")
	}
	if n := different(render(true, true), render(true, false)); n != 0 {
		t.Fatalf("Energy Saver changed %d Tilt pixels when only sparks differed", n)
	}
}

func words(texts ...string) []lyrics.Word {
	out := make([]lyrics.Word, len(texts))
	for i, s := range texts {
		out[i] = lyrics.Word{Text: s, Start: time.Duration(i) * time.Second, End: time.Duration(i+1) * time.Second}
	}
	return out
}

// A line breaks at its spaces and punctuation, punctuation staying with
// the word before it and a contraction whole, and a long run of
// characters in pieces.
func TestStageUnits(t *testing.T) {
	for _, c := range []struct {
		words []lyrics.Word
		want  [][2]int
	}{
		{words("从", "不 ", "主", "动 ", "示", "弱"), [][2]int{{0, 2}, {2, 4}, {4, 6}}},
		{words("Hello", ", ", "It", "’", "s ", "me"), [][2]int{{0, 2}, {2, 5}, {5, 6}}},
		{words("I ", "never ", "show"), [][2]int{{0, 1}, {1, 2}, {2, 3}}},
		{words("曾", "经", "的", "那", "些", "发", "生", "过"), [][2]int{{0, 4}, {4, 8}}},
	} {
		got := stageUnits(c.words)
		if len(got) != len(c.want) {
			t.Errorf("%v: units %v, want %v", c.words, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%v: units %v, want %v", c.words, got, c.want)
				break
			}
		}
	}
}

// Tilt splits a line into parts that follow one another, none empty, and
// rather after punctuation than nearest the middle.
func TestTiltSplitsAtPunctuation(t *testing.T) {
	ws := words("夜", "空", "中", "最", "亮", "的", "星，", "能", "否", "听", "清")
	units := stageUnits(ws)
	for n := 1; n <= min(4, len(units)); n++ {
		parts := splitParts(ws, units, n)
		if len(parts) != n || parts[0].from != 0 || parts[n-1].to != len(ws) {
			t.Fatalf("%d parts: %+v", n, parts)
		}
		for i := 1; i < n; i++ {
			if parts[i].from != parts[i-1].to || parts[i].from >= parts[i].to {
				t.Fatalf("%d parts: %+v", n, parts)
			}
		}
	}
	if parts := splitParts(ws, units, 2); parts[0].to != 7 {
		t.Errorf("split at %d, not after 星，", parts[0].to)
	}
}
