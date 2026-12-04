package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
	"musme/internal/player"
)

// A container suffix never promotes a source's undeclared quality to lossless.
func TestSignalQualityUsesOnlySourceDeclaration(t *testing.T) {
	for _, typ := range []string{"flac", "wav"} {
		st := &music.Stream{URL: "track." + typ, Type: typ}
		if got := qualityLabel(st); got != T("Unknown") {
			t.Errorf("%s quality = %q, want Unknown", typ, got)
		}
		st.Quality = "lossless"
		if got := qualityLabel(st); got != T("Lossless") {
			t.Errorf("declared %s quality = %q, want Lossless", typ, got)
		}
	}
	if got := qualityLabel(nil); got != T("Unknown") {
		t.Errorf("missing stream quality = %q, want Unknown", got)
	}
}

// Before decoding, Playback Details distinguishes unavailable measurements from zero.
func TestSignalUnknownBeforeDecoding(t *testing.T) {
	m := player.Metrics{
		DeviceName:   "Speakers",
		DeviceFormat: player.AudioFormat{Rate: 48000, Channels: 2, Bits: 16},
	}
	rows := signalFields(m, &music.Stream{Type: "flac"}, "fake", false)
	for _, name := range []string{"Decoded PCM", "Negotiated format", "Device", "Output error"} {
		if got := signalValue(rows, name); got != T("Unknown") {
			t.Errorf("%s = %q, want Unknown", name, got)
		}
	}
	if got := signalValue(rows, "Source container"); got != "FLAC" {
		t.Errorf("format = %q, want FLAC", got)
	}
	if got := signalValue(rows, "Declared bitrate"); got != T("Unknown") {
		t.Errorf("bitrate = %q, want Unknown", got)
	}
}

// Playback Details keeps customer facts and turns output failures into a simple issue.
func TestSignalMeasuredPlayback(t *testing.T) {
	m := player.Metrics{
		Track: "Northern Lights", Playing: true, DecodedFrames: 48000,
		SampleRate: 48000, Channels: 2,
		DeviceName: "Speakers", DevicePinned: true,
		DeviceFormat: player.AudioFormat{Rate: 44100, Channels: 2, Bits: 16},
	}
	st := &music.Stream{Type: "flac", Quality: "lossless", BitRate: 1411}
	rows := signalFields(m, st, "fake", false)
	want := map[string]string{
		"Status":            T("Playing"),
		"Track":             "Northern Lights",
		"Source":            "fake",
		"Source container":  "FLAC",
		"Declared quality":  T("Lossless"),
		"Declared bitrate":  "1411 kb/s",
		"Decoded PCM":       Tf("%d channels", 2),
		"Negotiated format": "44.1 kHz",
		"Device":            "Speakers",
		"Output error":      T("None"),
	}
	for name, value := range want {
		if got := signalValue(rows, name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	for _, row := range rows {
		switch row.title() {
		case "Source container", "Decoded PCM", "DSP / PEQ", "Resampling", "Output API", "Negotiated format", "Device selection", "Exclusive mode", "Decoded frames", "Underruns", "Measured peak", "Output error":
			t.Errorf("technical field %q is visible", row.title())
		}
	}
	raw := "runtime error: negotiated integer-float conversion failed"
	m.DeviceErr = raw
	issue := findSignalField(signalFields(m, st, "fake", false), T("Output error"))
	if issue.title() != "Issue" || issue.value != T("Playback needs attention") || !issue.warn || strings.Contains(issue.value, raw) {
		t.Fatalf("raw output failure reached Playback Details: %+v", issue)
	}
	m.DeviceErr, m.Underruns = "", 1
	issue = findSignalField(signalFields(m, st, "fake", false), T("Output error"))
	if issue.value != T("Playback was interrupted") || !issue.warn {
		t.Fatalf("playback interruption is not explained: %+v", issue)
	}
}

// A remote source's transport metrics are not presented as local output facts.
func TestSignalRemoteDoesNotClaimLocalOutput(t *testing.T) {
	m := player.Metrics{Track: "Remote Song", Playing: true, DecodedFrames: 48000, SampleRate: 48000, Channels: 2}
	rows := signalFields(m, &music.Stream{Type: "flac"}, "remote", true)
	for _, name := range []string{"Decoded PCM", "Negotiated format", "Device", "Output error"} {
		if got := signalValue(rows, name); got != T("Unknown") {
			t.Errorf("remote %s = %q, want Unknown", name, got)
		}
	}
	if got := signalValue(rows, "Source"); got != "remote" {
		t.Errorf("remote source = %q", got)
	}
}

// The player's declared-quality badge stays reachable at minimum width in both themes.
func TestQualityBadgeFitsNarrowWindows(t *testing.T) {
	for _, appearance := range []string{"light", "dark"} {
		a := newTestApp()
		a.settings.Appearance = appearance
		a.pl.Cue([]music.Track{song("7", "Narrow Player")})
		tt := ui.NewTester(a.view, 880, 700)
		tt.Frame()
		d5Geometry(t, tt, 880, 700, "Show Playback Details")
		if err := tt.Click("Show Playback Details"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !a.signalOpen {
			t.Fatal("quality badge did not open Signal")
		}
	}
}

// Home Signal, player Signal and volume open one at a time without changing the volume.
func TestSignalPopoversAreExclusive(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("7", "宝船")})
	a.pl.SetLyrics(nil)
	a.volume = 0.63
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	badge, ok := tt.AccessByRole(ui.RoleButton, "Show Playback Details")
	if !ok || badge.Description != T("Unknown") {
		t.Fatalf("player quality badge=%+v, present=%v", badge, ok)
	}
	if err := tt.Click("Playback Details"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.homeSignalOpen || a.signalOpen || a.volumeOpen {
		t.Fatalf("home=%v player=%v volume=%v", a.homeSignalOpen, a.signalOpen, a.volumeOpen)
	}
	for _, label := range []string{"Status", "Track", "Format"} {
		r, ok := tt.Find(label)
		if !ok || r.H <= 0 || r.Y+r.H > 800.5 {
			t.Errorf("Signal field %q is not visible: %v, present=%v", label, r, ok)
		}
	}
	if err := tt.Click("Show Playback Details"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.homeSignalOpen || !a.signalOpen || a.volumeOpen {
		t.Fatalf("home=%v player=%v volume=%v", a.homeSignalOpen, a.signalOpen, a.volumeOpen)
	}
	if err := tt.Click("Volume"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.homeSignalOpen || a.signalOpen || !a.volumeOpen || a.volume != 0.63 {
		t.Fatalf("home=%v player=%v volume=%v level=%v", a.homeSignalOpen, a.signalOpen, a.volumeOpen, a.volume)
	}
	if err := tt.Click("Show Playback Details"); err != nil {
		t.Fatal(err)
	}
	settled(tt)
	if a.homeSignalOpen || !a.signalOpen || a.volumeOpen || a.volume != 0.63 {
		t.Fatalf("home=%v player=%v volume=%v level=%v", a.homeSignalOpen, a.signalOpen, a.volumeOpen, a.volume)
	}
	if err := tt.Click("Output Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.signalOpen || a.homeSignalOpen || a.settingsPage != "playback" {
		t.Fatalf("output route: home=%v player=%v settings=%q", a.homeSignalOpen, a.signalOpen, a.settingsPage)
	}
	if err := tt.Click("Show Playback Details"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.signalOpen {
		t.Fatal("player Signal did not close")
	}
}

func signalValue(rows []signalField, name string) string {
	for _, row := range rows {
		if row.name == name {
			return row.value
		}
	}
	return "<missing>"
}
