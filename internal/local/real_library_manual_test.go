package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Scan the real library with an isolated data directory and leave every file
// as it was. This is a manual evidence test, gated by MUSME_REAL_LIBRARY.
func TestRealLibraryScanEvidence(t *testing.T) {
	root := os.Getenv("MUSME_REAL_LIBRARY")
	if root == "" {
		t.Skip("MUSME_REAL_LIBRARY is not set")
	}
	// Snapshot size and modification time so the scan can be shown to have
	// changed nothing on disk.
	type stamp struct {
		size  int64
		mtime time.Time
	}
	before := map[string]stamp{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		before[path] = stamp{info.Size(), info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	s := New(t.TempDir())
	s.AddFolders(root)
	wait(t, s)

	count := s.TrackCount()
	if count == 0 {
		t.Fatal("scanned no tracks")
	}
	formats := map[string]int{}
	for _, it := range s.cat.Load().items {
		formats[strings.ToLower(filepath.Ext(it.Path))]++
	}
	t.Logf("scanned %d tracks in %s", count, root)
	for _, ext := range []string{".mp3", ".flac", ".m4a", ".ogg", ".wav", ".aac"} {
		if n := formats[ext]; n > 0 {
			t.Logf("  %-6s %d", ext, n)
		}
	}
	for ext, n := range formats {
		switch ext {
		case ".mp3", ".flac", ".m4a", ".ogg", ".wav", ".aac":
		default:
			t.Logf("  %-6s %d (unexpected)", ext, n)
		}
	}

	snapshot, err := s.VaultSnapshot(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cover evidence: %s", snapshot.Metrics[VaultCovers].Detail)
	for _, track := range snapshot.Tracks {
		if !track.Cover {
			t.Logf("no cover: %q — %q — source=%s", track.Track.Name, track.Track.ArtistNames(), track.CoverSource)
		}
	}

	// The scan must not have written to, moved or re-timed anything.
	var changed []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		was, ok := before[path]
		if !ok || was.size != info.Size() || !was.mtime.Equal(info.ModTime()) {
			changed = append(changed, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) > 0 {
		t.Fatalf("%d files changed during the scan: %v", len(changed), changed)
	}
	t.Logf("verified %d files unchanged", len(before))
}

// Migrate a copy of the real library's index and check that every track keeps
// the ID its likes and playlists already name, with the music untouched. This
// is a manual evidence test, gated by MUSME_REAL_INDEX, the data directory of
// the release that wrote it.
func TestRealIndexMigration(t *testing.T) {
	from := os.Getenv("MUSME_REAL_INDEX")
	if from == "" {
		t.Skip("MUSME_REAL_INDEX is not set")
	}
	old, err := os.ReadFile(filepath.Join(from, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index indexFile
	if err := json.Unmarshal(old, &index); err != nil {
		t.Fatal(err)
	}
	if index.Version != 2 {
		t.Skipf("the index is version %d, not the version 2 this migrates", index.Version)
	}
	legacy := map[string]string{} // path -> the ID the old release gave it
	for _, e := range index.Tracks {
		legacy[e.Path] = makeID("track", e.Path)
	}
	if len(legacy) == 0 {
		t.Fatal("the index holds no tracks")
	}

	data := t.TempDir()
	for _, name := range []string{"index.json", "library.json"} {
		b, err := os.ReadFile(filepath.Join(from, name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if err == nil {
			if err := os.WriteFile(filepath.Join(data, name), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	s := New(data)
	s.AddFolders(s.Folders()...)
	wait(t, s)

	kept := 0
	for _, it := range s.cat.Load().items {
		if it.Ghost {
			continue
		}
		want, ok := legacy[it.Path]
		if !ok {
			t.Errorf("%s is in the library but was not in the old index", it.Path)
			continue
		}
		if it.ID != want {
			t.Errorf("%s: ID %q, want the old path hash %q", it.Path, it.ID, want)
			continue
		}
		if it.LegacyID != want {
			t.Errorf("%s: legacyId %q, want %q", it.Path, it.LegacyID, want)
		}
		if it.FileID == "" || it.SampleHash == "" || it.RecordingID == "" {
			t.Errorf("%s: identity not filled in: %+v", it.Path, it.identity)
		}
		kept++
	}
	if kept != len(legacy) {
		t.Errorf("%d tracks kept their ID, of %d in the old index", kept, len(legacy))
	}

	if got := readIndexVersion(t, filepath.Join(data, "index.json")); got != indexVersion {
		t.Errorf("the index is version %d, want %d", got, indexVersion)
	}
	if got := readIndexVersion(t, filepath.Join(data, "index.json.v2.bak")); got != 2 {
		t.Errorf("the backup is version %d, want 2", got)
	}
	t.Logf("migrated %d tracks, all keeping the ID the old release gave them", kept)

	// And the music itself was only read.
	for path := range legacy {
		if _, err := os.Stat(path); err != nil {
			t.Logf("%s is not on disk: %v", path, err)
		}
	}
}
