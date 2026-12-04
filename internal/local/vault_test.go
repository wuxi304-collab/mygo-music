package local

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"musme/internal/music"
)

// Vault keeps an explicit instrumental separate from missing or unknown words.
func TestVaultLyricsInstrumentalIsExplicit(t *testing.T) {
	if got := vaultLyricsState(&music.Lyrics{Instrumental: true}, nil); got != "instrumental" {
		t.Fatalf("explicit instrumental: %q", got)
	}
	if got := vaultLyricsState(&music.Lyrics{}, nil); got != "unknown" {
		t.Fatalf("empty lyrics: %q", got)
	}
	if got := vaultLyricsState(&music.Lyrics{Reason: "no lyrics beside the file or in its tags"}, nil); got != "missing" {
		t.Fatalf("missing lyrics: %q", got)
	}
}

func vaultSource(t *testing.T, entries []entry) *Source {
	t.Helper()
	s := &Source{dir: t.TempDir()}
	s.cat.Store(buildCatalog(entries))
	return s
}

func vaultTrackByID(t *testing.T, snapshot VaultSnapshot, id string) VaultTrack {
	t.Helper()
	for _, track := range snapshot.Tracks {
		if track.Track.ID == id {
			return track
		}
	}
	t.Fatalf("no track %q in snapshot", id)
	return VaultTrack{}
}

func vaultMetricValue(t *testing.T, snapshot VaultSnapshot, key VaultMetricKey, want int64) {
	t.Helper()
	metric, ok := snapshot.Metrics[key]
	if !ok {
		t.Fatalf("missing metric %q", key)
	}
	if metric.Key != key || metric.State != VaultKnown || metric.Value == nil {
		t.Fatalf("metric %q is not known: %+v", key, metric)
	}
	if *metric.Value != want {
		t.Errorf("metric %q = %d, want %d", key, *metric.Value, want)
	}
}

// An empty index reports measured zeroes rather than pretending it was scanned.
func TestVaultEmptyLibrary(t *testing.T) {
	snapshot, err := New(t.TempDir()).VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Total != 0 || len(snapshot.Tracks) != 0 || snapshot.AsOf.IsZero() {
		t.Fatalf("empty snapshot: %+v", snapshot)
	}
	for _, key := range []VaultMetricKey{
		VaultTotal, VaultAvailable, VaultLyrics, VaultCovers,
		VaultMetadata, VaultDuplicates, VaultAudio, VaultReplayGain,
	} {
		vaultMetricValue(t, snapshot, key, 0)
	}
}

// Snapshot fields come from the copied index, except availability and lyrics,
// which are read live without treating album art or zero year/track/disc as facts.
func TestVaultSnapshotUsesIndexAndLiveFiles(t *testing.T) {
	dir := t.TempDir()
	aPath := write(t, filepath.Join(dir, "a.mp3"), nil)
	bPath := write(t, filepath.Join(dir, "b.mp3"), nil)
	write(t, filepath.Join(dir, "a.lrc"), []byte("[00:01.00]timed words"))
	write(t, filepath.Join(dir, "b.lrc"), []byte("plain words"))
	badPath := filepath.Join(dir, "bad\x00.mp3")
	entries := []entry{
		{
			identity: identity{ID: "a", RecordingID: "recording", FileID: "file"},
			Path:     aPath, Size: 111, Title: "A", Artist: "Artist", Album: "Album", AlbumArtist: "Artist",
			Duration: 5000, Cover: filepath.Join(dir, "indexed-cover.jpg"), Gain: -6.5, Peak: 0.9,
		},
		{
			identity: identity{ID: "b", RecordingID: "recording", FileID: "file"},
			Path:     bPath, Size: 222, Title: "B", Album: "Album", AlbumArtist: "Artist",
		},
		{
			identity: identity{ID: "c"}, Path: filepath.Join(dir, "ghost.mp3"), Size: 333,
			Title: "C", Artist: "Artist", Duration: 3000, Ghost: true,
		},
		{
			identity: identity{ID: "d"}, Path: badPath, Size: 444,
			Title: "D", Artist: "Artist", Album: "Album", Duration: 4000,
		},
	}
	s := vaultSource(t, entries)
	before := s.cat.Load()
	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.cat.Load() != before {
		t.Fatal("snapshot replaced the source catalog")
	}
	if snapshot.Total != 4 || len(snapshot.Tracks) != 4 || snapshot.AsOf.IsZero() {
		t.Fatalf("snapshot: %+v", snapshot)
	}

	a := vaultTrackByID(t, snapshot, "a")
	if a.Track.Name != "A" || a.Track.Duration != 5000 || a.Path != aPath || a.Size != 111 {
		t.Errorf("indexed track fields: %+v", a)
	}
	if a.Available != "present" || a.Lyrics != "timed" || !a.Cover || !a.HasReplayGain || a.Gain != -6.5 || a.Peak != 0.9 {
		t.Errorf("live and indexed evidence: %+v", a)
	}
	if !a.DuplicateRecording || !a.DuplicateFile || !slices.Equal(a.Issues, []VaultIssue{VaultDuplicateRecording, VaultDuplicateFile}) {
		t.Errorf("duplicate evidence: %+v", a)
	}

	b := vaultTrackByID(t, snapshot, "b")
	if b.Available != "present" || b.Lyrics != "untimed" || b.Cover || b.HasReplayGain {
		t.Errorf("second track evidence: %+v", b)
	}
	if b.Track.Album.ImageURL == "" || b.Track.Album.ImageURL != a.Track.Album.ImageURL {
		t.Errorf("album cover should be inherited only on the public track: %+v", b.Track.Album)
	}
	wantBIssues := []VaultIssue{
		VaultMissingCover, VaultMissingArtist, VaultMissingDuration,
		VaultDuplicateRecording, VaultDuplicateFile,
	}
	if !slices.Equal(b.Issues, wantBIssues) {
		t.Errorf("issues = %v, want %v", b.Issues, wantBIssues)
	}

	c := vaultTrackByID(t, snapshot, "c")
	if c.Available != "missing" || c.Lyrics != "error" || !c.Track.Unavailable {
		t.Errorf("ghost evidence: %+v", c)
	}
	if !slices.Equal(c.Issues, []VaultIssue{VaultMissingFile, VaultMissingCover, VaultMissingAlbum}) {
		t.Errorf("ghost issues: %v", c.Issues)
	}
	d := vaultTrackByID(t, snapshot, "d")
	if d.Available != "error" || !slices.Equal(d.Issues, []VaultIssue{VaultStatError, VaultMissingCover}) {
		t.Errorf("stat error evidence: %+v", d)
	}

	vaultMetricValue(t, snapshot, VaultTotal, 4)
	vaultMetricValue(t, snapshot, VaultAvailable, 2)
	vaultMetricValue(t, snapshot, VaultLyrics, 2)
	vaultMetricValue(t, snapshot, VaultCovers, 1)
	vaultMetricValue(t, snapshot, VaultMetadata, 2)
	vaultMetricValue(t, snapshot, VaultDuplicates, 2)
	vaultMetricValue(t, snapshot, VaultAudio, 3)
	vaultMetricValue(t, snapshot, VaultReplayGain, 1)
}

// RecordingID and FileID groups are independent suspicions and never merge tracks.
func TestVaultDuplicateGroups(t *testing.T) {
	dir := t.TempDir()
	entries := make([]entry, 5)
	for i := range entries {
		entries[i] = entry{
			identity: identity{ID: fmt.Sprintf("track-%d", i)},
			Path:     filepath.Join(dir, fmt.Sprintf("%d.mp3", i)), Size: 10, Duration: 1000,
			Title: fmt.Sprintf("Track %d", i), Artist: "Artist", Album: "Album", Cover: "indexed cover", Gain: 1,
		}
	}
	entries[0].RecordingID, entries[0].FileID = "r1", "f1"
	entries[1].RecordingID, entries[1].FileID = "r1", "f1"
	entries[2].RecordingID, entries[2].FileID = "r1", "f2"
	entries[3].RecordingID, entries[3].FileID = "r2", "f1"

	snapshot, err := vaultSource(t, entries).VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Total != 5 || len(snapshot.Tracks) != 5 {
		t.Fatalf("duplicates were merged: %+v", snapshot)
	}
	vaultMetricValue(t, snapshot, VaultDuplicates, 4)
	for i, want := range []struct{ recording, file bool }{
		{true, true}, {true, true}, {true, false}, {false, true}, {false, false},
	} {
		track := vaultTrackByID(t, snapshot, fmt.Sprintf("track-%d", i))
		if track.DuplicateRecording != want.recording || track.DuplicateFile != want.file {
			t.Errorf("track %d duplicate flags: %+v", i, track)
		}
	}
}

// A zero duplicate count is unknown when any track lacks complete duplicate identity.
func TestVaultDuplicateZeroRequiresCompleteIdentity(t *testing.T) {
	dir := t.TempDir()
	entries := make([]entry, 3)
	for i := range entries {
		entries[i] = entry{
			identity: identity{ID: fmt.Sprintf("track-%d", i), RecordingID: fmt.Sprintf("recording-%d", i), FileID: fmt.Sprintf("file-%d", i)},
			Path:     write(t, filepath.Join(dir, fmt.Sprintf("%d.mp3", i)), nil),
			Size:     10, Duration: 1000, Title: fmt.Sprintf("Track %d", i), Artist: "Artist", Album: "Album", Cover: "indexed cover",
		}
	}
	entries[2].RecordingID, entries[2].FileID = "", ""
	snapshot, err := vaultSource(t, entries).VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	metric := snapshot.Metrics[VaultDuplicates]
	if metric.State != VaultNotScanned || metric.Value != nil || metric.Detail == "" {
		t.Fatalf("incomplete identity produced a zero-looking duplicate metric: %+v", metric)
	}
}

// An unreadable lyric sidecar is evidence of an error, not a song with no lyrics.
func TestVaultUnreadableLyricsAreNotMissing(t *testing.T) {
	dir := t.TempDir()
	audio := write(t, filepath.Join(dir, "song.mp3"), nil)
	if err := os.Mkdir(filepath.Join(dir, "song.lrc"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := vaultSource(t, []entry{{
		identity: identity{ID: "song", RecordingID: "recording", FileID: "file"},
		Path:     audio, Size: 1, Duration: 1000, Title: "Song", Artist: "Artist", Album: "Album", Cover: "indexed cover",
	}})
	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	track := vaultTrackByID(t, snapshot, "song")
	if track.Lyrics != "error" || slices.Contains(track.Issues, VaultMissingLyrics) {
		t.Fatalf("unreadable lyrics were classified as missing: %+v", track)
	}
	if l, err := s.Lyrics("song"); err != nil || l == nil {
		t.Fatalf("the player's lyrics contract changed: lyrics=%+v err=%v", l, err)
	}
}

// Missing identity, audio and gain evidence stays unknown instead of becoming zero.
func TestVaultUnknownMetrics(t *testing.T) {
	path := write(t, filepath.Join(t.TempDir(), "song.mp3"), nil)
	s := vaultSource(t, []entry{{
		identity: identity{ID: "one"}, Path: path, Title: "One", Artist: "Artist", Album: "Album", Duration: 1000, Cover: "indexed cover",
	}})
	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []VaultMetricKey{VaultDuplicates, VaultAudio, VaultReplayGain} {
		metric, ok := snapshot.Metrics[key]
		if !ok || metric.Key != key || metric.State != VaultNotScanned || metric.Value != nil || metric.Detail == "" {
			t.Errorf("metric %q should be explicitly unscanned: %+v", key, metric)
		}
	}
	vaultMetricValue(t, snapshot, VaultTotal, 1)
	vaultMetricValue(t, snapshot, VaultAvailable, 1)
	vaultMetricValue(t, snapshot, VaultLyrics, 0)
	vaultMetricValue(t, snapshot, VaultCovers, 1)
	vaultMetricValue(t, snapshot, VaultMetadata, 0)
	track := vaultTrackByID(t, snapshot, "one")
	if track.Lyrics != "missing" || !slices.Contains(track.Issues, VaultMissingLyrics) {
		t.Errorf("present file without lyrics: %+v", track)
	}
}

// Cancellation before work and from throttled progress both returns ctx.Err.
func TestVaultSnapshotCancellation(t *testing.T) {
	t.Run("before", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		calls := 0
		_, err := New(t.TempDir()).VaultSnapshot(ctx, func(VaultProgress) { calls++ })
		if !errors.Is(err, context.Canceled) || calls != 0 {
			t.Errorf("canceled snapshot: err=%v, progress calls=%d", err, calls)
		}
	})

	t.Run("during", func(t *testing.T) {
		dir := t.TempDir()
		entries := make([]entry, 26)
		for i := range entries {
			entries[i] = entry{
				identity: identity{ID: fmt.Sprintf("track-%d", i)},
				Path:     write(t, filepath.Join(dir, fmt.Sprintf("%d.mp3", i)), nil),
				Size:     1, Duration: 1, Title: fmt.Sprintf("Track %d", i), Artist: "Artist", Album: "Album", Cover: "indexed cover",
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		sawBatch := false
		_, err := vaultSource(t, entries).VaultSnapshot(ctx, func(p VaultProgress) {
			if p.Stage == "checking" && p.Done == 25 {
				sawBatch = true
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) || !sawBatch {
			t.Errorf("canceled snapshot: err=%v, saw batch=%v", err, sawBatch)
		}
	})
}

type vaultStamp struct {
	size int64
	mode fs.FileMode
	mod  time.Time
	sum  [32]byte
}

func vaultManifest(t *testing.T, root string) map[string]vaultStamp {
	t.Helper()
	out := map[string]vaultStamp{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		stamp := vaultStamp{size: info.Size(), mode: info.Mode(), mod: info.ModTime()}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		stamp.sum = sha256.Sum256(data)
		out[rel] = stamp
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Taking a snapshot leaves every file unchanged and does not expose the
// source's immutable track slices for callers to mutate.
func TestVaultSnapshotDoesNotWrite(t *testing.T) {
	root := t.TempDir()
	data, musicDir := filepath.Join(root, "data"), filepath.Join(root, "music")
	audio := write(t, filepath.Join(musicDir, "song.mp3"), nil)
	write(t, filepath.Join(musicDir, "song.lrc"), []byte("[00:01.00]words"))
	cover := write(t, filepath.Join(data, "covers", "kept.jpg"), []byte("cover"))
	index, err := json.Marshal(indexFile{Version: indexVersion, Tracks: []entry{{
		identity: identity{ID: "track", RecordingID: "recording", FileID: "file"},
		Path:     audio, Size: 1, Duration: 1000, Title: "Song", Artist: "Artist", Album: "Album", Cover: cover,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(data, "index.json"), index)
	write(t, filepath.Join(data, "library.json"), []byte("{}"))
	s := New(data)
	beforeCatalog := s.cat.Load()
	before := vaultManifest(t, root)

	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if after := vaultManifest(t, root); !maps.Equal(before, after) {
		for path, was := range before {
			if got, ok := after[path]; !ok || got != was {
				t.Errorf("manifest changed for %s: before=%+v after=%+v", path, was, got)
			}
		}
		for path, got := range after {
			if _, ok := before[path]; !ok {
				t.Errorf("manifest added %s: %+v", path, got)
			}
		}
		t.Fatal("snapshot changed the directory manifest")
	}
	if s.cat.Load() != beforeCatalog {
		t.Fatal("snapshot replaced the source catalog")
	}
	track := vaultTrackByID(t, snapshot, "track")
	if track.Available != "present" || track.Lyrics != "timed" || !track.Cover {
		t.Errorf("snapshot evidence: %+v", track)
	}

	snapshot.Tracks[0].Track.Name = "Changed"
	snapshot.Tracks[0].Track.Artists[0].Name = "Changed"
	snapshot.Tracks[0].Track.Album.Name = "Changed"
	original := beforeCatalog.byID["track"].public()
	if original.Name != "Song" || original.ArtistNames() != "Artist" || original.Album.Name != "Album" {
		t.Errorf("snapshot track aliases the source: %+v", original)
	}
}
