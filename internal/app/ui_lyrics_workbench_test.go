package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/lyrics"
	"musme/internal/music"
)

func workbenchTestApp(t *testing.T, text string) (*app, *lyricWorkbenchState) {
	t.Helper()
	a := newTestApp()
	a.pl.Cue([]music.Track{{ID: "workbench", Source: "fake", Name: "Fixture"}})
	a.pl.SetLyrics(lyrics.Build(text, ""))
	a.pl.SetLyricsInfo(lyrics.Meta{Source: "fixture.lrc", Format: "LRC"})
	a.pl.Hold(3 * time.Second)
	w := &a.lyricWorkbench
	lines, _ := a.pl.Lyrics()
	a.bindWorkbenchSource(w, lines, a.pl.LyricsInfo(), true)
	return a, w
}

// The fixture's timestamps, rather than its text, drive the preview after import.
func TestLyricWorkbenchImportChangesPreviewTimestamps(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:02.00]old line\n")
	dir := t.TempDir()
	path := filepath.Join(dir, "new.qrc")
	if err := os.WriteFile(path, []byte("[12000,2000](12000,1000,0)new (13200,1000,0)line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	real := pickLyricWorkbenchFile
	pickLyricWorkbenchFile = func(*app) (string, error) { return path, nil }
	defer func() { pickLyricWorkbenchFile = real }()
	posted := posts(a)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("Import"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	tt.Frame()
	if w.Pending == nil || len(w.Pending.Lines) != 1 || w.Pending.Lines[0].At != 12*time.Second {
		t.Fatalf("import did not parse the fixture timestamp: pending=%+v error=%q busy=%v gen=%d", w.Pending, w.Error, w.Busy, w.Gen)
	}
	if err := tt.Click("Keep Import as Draft"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := w.effectiveLines()[0].At; got != 12*time.Second {
		t.Fatalf("preview timestamp = %v, want 12s", got)
	}
	if playing, _ := a.pl.Lyrics(); playing[0].At != 2*time.Second {
		t.Fatalf("draft import replaced locked playback at %v", playing[0].At)
	}
	if !w.Locked || !w.Preview {
		t.Fatal("keeping an import as a draft must retain its lock and preview")
	}
}

// Import failures explain what to do next without exposing local paths or parser internals.
func TestLyricWorkbenchImportFailureHidesFileDetails(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:02.00]old line\n")
	path := filepath.Join(t.TempDir(), "private-folder", "broken.lrc")
	real := pickLyricWorkbenchFile
	pickLyricWorkbenchFile = func(*app) (string, error) { return path, nil }
	defer func() { pickLyricWorkbenchFile = real }()
	posted := posts(a)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("Import"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	tt.Frame()
	if w.Error != T("Couldn't import these lyrics. Try another file.") {
		t.Fatalf("import error = %q", w.Error)
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "private-folder") || strings.Contains(text, "broken.lrc") || strings.Contains(text, "cannot find") {
			t.Errorf("raw import failure reached the workbench: %q", text)
		}
	}
}

// Draft save and load keep internal storage paths out of the workbench.
func TestLyricWorkbenchDraftMessagesHideStoragePaths(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:02.00]old line\n")
	posted := posts(a)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("Save Draft"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	tt.Frame()
	path := lyricWorkbenchDraftPath(w.Track)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("draft was not saved: %v", err)
	}
	if w.Message != T("Draft saved for this song.") {
		t.Fatalf("save message = %q", w.Message)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Load Draft"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	tt.Frame()
	if w.Error != T("Couldn't load the saved draft for this song.") {
		t.Fatalf("load error = %q", w.Error)
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, "lyrics-workbench") || strings.Contains(text, "draft-") || strings.Contains(text, path) {
			t.Errorf("draft storage details reached the workbench: %q", text)
		}
	}
}

// The global offset moves only the effective preview, never the source clock.
func TestLyricWorkbenchOffsetPreservesSourceTimes(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:04.00]words\n")
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("+100 ms"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := w.effectiveLines()[0].At; got != 4100*time.Millisecond {
		t.Fatalf("effective timestamp = %v, want 4.1s", got)
	}
	if got := w.SourceLines[0].At; got != 4*time.Second {
		t.Fatalf("offset destroyed source timestamp: %v", got)
	}
	if got := w.calibratedLines()[0].At; got != 4*time.Second {
		t.Fatalf("offset leaked into per-line calibration: %v", got)
	}
	if err := tt.Click("Preview line 1"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Position(); got != 4100*time.Millisecond {
		t.Fatalf("preview seek used %v, want the effective 4.1s timestamp", got)
	}
	if err := tt.Click("Reset Offset"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := w.effectiveLines()[0].At; got != 4*time.Second {
		t.Fatalf("reset left effective timestamp at %v", got)
	}
}

// Calibrating the selected line moves that line and its words, not its neighbours.
func TestLyricWorkbenchCalibratesSelectedLine(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:02.00]first\n[00:08.00]second\n")
	w.Lines[0].Words = []lyrics.Word{{Text: "first", Start: 2 * time.Second, End: 3 * time.Second}}
	w.selectLine(0)
	a.pl.Hold(5 * time.Second)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("Calibrate Line to Playhead"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got := w.effectiveLines()
	if got[0].At != 5*time.Second || got[0].Words[0].Start != 5*time.Second {
		t.Fatalf("selected line was not calibrated: %+v", got[0])
	}
	if got[1].At != 8*time.Second || w.SourceLines[0].At != 2*time.Second {
		t.Fatalf("calibration changed a neighbour or the source: %+v source=%+v", got, w.SourceLines)
	}
	if err := tt.Click("Reset Line Timing"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := w.effectiveLines()[0].At; got != 2*time.Second {
		t.Fatalf("line reset left timestamp at %v", got)
	}
}

// Calibration and Apply use the draft offset for this track without changing the global lyric setting.
func TestLyricWorkbenchCalibrationAndApplyKeepOffsetLocal(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a := newTestApp()
	a.settings.LyricOffset = 300
	a.pl.Cue([]music.Track{{ID: "workbench", Source: "fake", Name: "Fixture"}})
	a.pl.SetLyrics(lyrics.Build("[00:02.00]first\n[00:08.00]second\n", ""))
	a.pl.Hold(4200 * time.Millisecond)
	w := &a.lyricWorkbench
	lines, _ := a.pl.Lyrics()
	a.bindWorkbenchSource(w, lines, lyrics.Meta{Source: "fixture.lrc", Format: "LRC"}, true)
	w.setOffset(500)
	w.Preview = true
	if !w.calibrateLine(a.pl.Position()) {
		t.Fatal("calibration was rejected")
	}
	if got := w.effectiveLines()[0].At; got != 4200*time.Millisecond {
		t.Fatalf("calibrated effective line = %v, want 4.2s", got)
	}
	if got := a.shiftedLyricTime(a.pl.Position()); got != 3700*time.Millisecond {
		t.Fatalf("preview clock = %v, want the calibrated 3.7s line", got)
	}
	w.Locked = false
	if err := a.applyLyricWorkbench(w); err != nil {
		t.Fatal(err)
	}
	playing, _ := a.pl.Lyrics()
	if playing[0].At != 3700*time.Millisecond || a.shiftedLyricTime(a.pl.Position()) != 3700*time.Millisecond {
		t.Fatalf("applied draft lost its local offset: lines=%+v clock=%v", playing, a.shiftedLyricTime(a.pl.Position()))
	}
	if a.settings.LyricOffset != 300 {
		t.Fatalf("Apply changed the global lyric offset to %d", a.settings.LyricOffset)
	}
}

// Export uses the existing LRC codec and imports back to the same effective times.
func TestLyricWorkbenchExportRoundTrip(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:04.00]original\n")
	w.Lines[0].Translation = "translated"
	w.Lines[0].Transliteration = "romanized"
	w.setOffset(250)
	dir := t.TempDir()
	path := filepath.Join(dir, "roundtrip.lrc")
	real := saveLyricWorkbenchFile
	saveLyricWorkbenchFile = func(*app, string) (string, error) { return path, nil }
	defer func() { saveLyricWorkbenchFile = real }()
	posted := posts(a)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	if err := tt.Click("Export"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !w.Busy {
		t.Fatalf("Export did not start: error=%q text=%q", w.Error, tt.Texts())
	}
	runPost(t, posted)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := parseWorkbenchImport(path, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(imported.Lines) != 1 || imported.Lines[0].At != 4250*time.Millisecond || imported.Lines[0].Translation != "translated" {
		t.Fatalf("round trip changed timed original/translation: %+v", imported.Lines)
	}
	romanData, err := os.ReadFile(strings.TrimSuffix(path, ".lrc") + "_transliteration.lrc")
	if err != nil {
		t.Fatal(err)
	}
	roman, err := parseWorkbenchImport("romanized.lrc", romanData)
	if err != nil || len(roman.Lines) != 1 || roman.Lines[0].At != 4250*time.Millisecond || roman.Lines[0].Text != "romanized" {
		t.Fatalf("transliteration export did not round trip: imported=%+v err=%v", roman, err)
	}
	if w.SourceLines[0].At != 4*time.Second {
		t.Fatal("export changed the source timestamp")
	}
}

// A source refresh and ordinary Apply cannot replace locked lyrics; explicit replacement can.
func TestLyricWorkbenchLockedLyricsRequireExplicitReplace(t *testing.T) {
	a, w := workbenchTestApp(t, "[00:02.00]locked\n")
	refreshed := lyrics.Build("[00:09.00]automatic\n", "")
	a.bindWorkbenchSource(w, refreshed, lyrics.Meta{Source: "refresh.lrc", Format: "LRC"}, true)
	if w.SourceLines[0].Text != "locked" || w.Lines[0].Text != "locked" {
		t.Fatal("automatic refresh replaced locked lyrics")
	}
	if err := a.applyLyricWorkbench(w); err == nil {
		t.Fatal("ordinary apply replaced locked lyrics")
	}
	imported := &lyricWorkbenchImport{Lines: lyrics.Build("[00:12.00]replacement\n", ""), Meta: lyrics.Meta{Source: "chosen.lrc", Format: "LRC"}, Path: "chosen.lrc"}
	if err := a.applyImportedLyrics(w, imported); err != nil {
		t.Fatal(err)
	}
	playing, _ := a.pl.Lyrics()
	if w.Locked || playing[0].Text != "replacement" || playing[0].At != 12*time.Second {
		t.Fatalf("explicit replacement did not apply: locked=%v playing=%+v", w.Locked, playing)
	}
	if w.Meta.Source != "chosen.lrc" || w.Provenance["importedPath"] != "chosen.lrc" {
		t.Fatalf("replacement lost provenance: %+v %+v", w.Meta, w.Provenance)
	}
}

// Original, translation, and transliteration edits stay in their own draft fields.
func TestLyricWorkbenchEditsAllThreeLayers(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	a, w := workbenchTestApp(t, "[00:02.00]original\n")
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Grow(1).Basis(0).MinHeight(0).Children(func() {
			a.lyricWorkbenchContents(c, w, true, 640)
		})
	}, 1100, 760)
	tt.Frame()
	for _, test := range []struct{ button, text string }{
		{"Translation", "translation"}, {"Transliteration", "romanization"}, {"Original", "edited"},
	} {
		if err := tt.Click(test.button); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		clickSettingRole(t, tt, ui.RoleTextField, "Lyric text")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(test.text)
		tt.Frame()
	}
	line := w.Lines[0]
	if line.Text != "edited" || line.Translation != "translation" || line.Transliteration != "romanization" {
		t.Fatalf("layer edits did not stay separate: %+v", line)
	}
	if playing, _ := a.pl.Lyrics(); playing[0].Text != "original" {
		t.Fatal("typing replaced locked playback before explicit apply")
	}
	if w.Provenance["originalEdit"] == "" || w.Provenance["translationEdit"] == "" || w.Provenance["transliterationEdit"] == "" {
		t.Fatalf("editing lost layer provenance: %+v", w.Provenance)
	}
}

// Empty, untimed, timed, word-timed, partial, mismatched, and failed inputs stay distinct.
func TestLyricWorkbenchStatusDoesNotInventContent(t *testing.T) {
	defer i18n.SetLanguage(i18n.English)
	tests := []struct {
		name             string
		lines            []lyrics.Line
		meta             lyrics.Meta
		plain            string
		mismatch, loaded bool
		want             string
	}{
		{name: "not checked", want: "Not checked"},
		{name: "instrumental", meta: lyrics.Meta{Instrumental: true}, loaded: true, want: "Instrumental"},
		{name: "plain", plain: "untimed words", loaded: true, want: "Plain lyrics"},
		{name: "synced", lines: []lyrics.Line{{Text: "a"}, {Text: "b"}}, loaded: true, want: "Synced lyrics"},
		{name: "word", lines: []lyrics.Line{{Text: "a", Words: []lyrics.Word{{Text: "a"}}}}, loaded: true, want: "Word-by-word lyrics"},
		{name: "partial", lines: []lyrics.Line{{Text: "a", Words: []lyrics.Word{{Text: "a"}}}, {Text: "b"}}, loaded: true, want: "Partial lyrics"},
		{name: "mismatch", lines: []lyrics.Line{{Text: "a"}}, mismatch: true, loaded: true, want: "Version mismatch"},
		{name: "failure", meta: lyrics.Meta{Reason: "the source could not read them"}, loaded: true, want: "Lyrics lookup failed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			w := lyricWorkbenchState{Lines: test.lines, Meta: test.meta, Plain: test.plain, VersionMismatch: test.mismatch, Loaded: true}
			if got := workbenchStatus(&w, test.loaded); got != test.want {
				t.Fatalf("status = %q, want %q", got, test.want)
			}
		})
	}
}

// Plain text and malformed timed input are not turned into fabricated timestamps.
func TestLyricWorkbenchImportPlainAndFailure(t *testing.T) {
	plain, err := parseWorkbenchImport("plain.txt", []byte("words without a clock"))
	if err != nil || plain.Lines != nil || plain.Plain != "words without a clock" {
		t.Fatalf("plain import = %+v, %v", plain, err)
	}
	if _, err := parseWorkbenchImport("broken.ttml", []byte("<tt><p>")); err == nil {
		t.Fatal("malformed TTML was accepted as plain lyrics")
	}
	if _, err := parseWorkbenchImport("broken.lrc", []byte("[xx:yy]broken\n")); err == nil {
		t.Fatal("malformed timed LRC was accepted as plain lyrics")
	}
}
