package local

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The six things track identity has to survive, each in a temporary directory:
// a rename, a move, a change of tags, two recordings of one name, a file that
// goes away for a while, and a migration that has to be undoable.
//
// None of them touches the real library: every path here is under t.TempDir().

// A like stays with its track when the file is renamed, which used to lose it:
// the ID was a hash of the path.
func TestLikeSurvivesRename(t *testing.T) {
	dir := t.TempDir()
	from := write(t, filepath.Join(dir, "before.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))
	s := scanned(t, dir)
	song := songNamed(t, s, "Song")
	if err := s.Like(song.ID, true); err != nil {
		t.Fatal(err)
	}

	to := filepath.Join(dir, "after.mp3")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)

	after := songNamed(t, s, "Song")
	if after.ID != song.ID {
		t.Errorf("renamed, and the ID went from %q to %q", song.ID, after.ID)
	}
	if on, _ := s.IsLiked([]string{song.ID}); !on[song.ID] {
		t.Error("the like did not survive the rename")
	}
	liked, _ := s.Liked(0)
	if len(liked.Tracks) != 1 || liked.Tracks[0].ID != song.ID {
		t.Errorf("liked: %q", names(liked.Tracks))
	}
}

// A playlist keeps its track when the file is moved to another folder, which
// is the same failure by another name.
func TestPlaylistSurvivesMove(t *testing.T) {
	one, two := t.TempDir(), t.TempDir()
	from := write(t, filepath.Join(one, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))
	s := New(t.TempDir())
	s.AddFolders(one, two)
	wait(t, s)
	song := songNamed(t, s, "Song")
	list, err := s.CreatePlaylist("P")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddToPlaylist(list.ID, []string{song.ID}); err != nil {
		t.Fatal(err)
	}

	to := filepath.Join(two, "song.mp3")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)

	p, err := s.Playlist(list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(p.Tracks); !slices.Equal(got, []string{song.ID}) {
		t.Errorf("playlist: %q, want %q", got, song.ID)
	}
	if p.TrackCount != 1 {
		t.Errorf("count %d", p.TrackCount)
	}
	// And it is found where it is now, not where it was.
	if moved := songNamed(t, s, "Song"); moved.ID != song.ID {
		t.Errorf("moved, and the ID went from %q to %q", song.ID, moved.ID)
	}
}

// Rewriting a file's tags leaves the track the same track: the ID is the
// track's, not the bytes'.
func TestIDSurvivesMetadataChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.mp3")
	write(t, path, mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}, [2]string{"TALB", "First"}))
	s := scanned(t, dir)
	before := songNamed(t, s, "Song")
	if err := s.Like(before.ID, true); err != nil {
		t.Fatal(err)
	}

	// Same song, same artist, another album: a retag, not another recording.
	write(t, path, mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}, [2]string{"TALB", "Second"}))
	rescan(t, s)

	after := songNamed(t, s, "Song")
	if after.ID != before.ID {
		t.Errorf("retagged, and the ID went from %q to %q", before.ID, after.ID)
	}
	if after.Album.Name != "Second" {
		t.Errorf("album %q, want the new tag", after.Album.Name)
	}
	if on, _ := s.IsLiked([]string{before.ID}); !on[before.ID] {
		t.Error("the like did not survive the retag")
	}
}

// Replacing embedded art and embedded lyrics leaves the logical track, its
// like, its playlist place and its history alone, while the words themselves
// are read from the new file.
func TestIDAndAssociationsSurviveEmbeddedCoverAndLyricChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.mp3")
	write(t, path, mp3With(t,
		[2]string{"TIT2", "Song"},
		[2]string{"TPE1", "Art"},
		[2]string{"USLT", "[00:01.00]old words"},
		[2]string{"APIC", "cover-one"},
	))
	s := scanned(t, dir)
	before := songNamed(t, s, "Song")
	if err := s.Like(before.ID, true); err != nil {
		t.Fatal(err)
	}
	s.Played(before)
	list, err := s.CreatePlaylist("P")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddToPlaylist(list.ID, []string{before.ID}); err != nil {
		t.Fatal(err)
	}

	write(t, path, mp3With(t,
		[2]string{"TIT2", "Song"},
		[2]string{"TPE1", "Art"},
		[2]string{"USLT", "[00:01.00]new words"},
		[2]string{"APIC", "cover-two"},
	))
	rescan(t, s)

	after := songNamed(t, s, "Song")
	if after.ID != before.ID {
		t.Errorf("cover and lyric change: ID went from %q to %q", before.ID, after.ID)
	}
	if on, _ := s.IsLiked([]string{before.ID}); !on[before.ID] {
		t.Error("the like did not survive the embedded art and lyric change")
	}
	p, err := s.Playlist(list.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(p.Tracks); !slices.Equal(got, []string{before.ID}) {
		t.Errorf("playlist: %q", got)
	}
	recent, _ := s.Recent()
	if len(recent) == 0 || recent[0].ID != before.ID {
		t.Errorf("history: %+v", recent)
	}
	lyrics, err := s.Lyrics(after.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(lyrics.LRC, "new words") || strings.Contains(lyrics.LRC, "old words") {
		t.Errorf("lyrics after rewrite: %q", lyrics.LRC)
	}
}

// Two files with the same artist and title are two tracks, however alike they
// look, and one going away never makes the other inherit it.
func TestSameNameDifferentRecordingsStayApart(t *testing.T) {
	dir := t.TempDir()
	// Different lengths, so these are two recordings rather than one file
	// copied: same tags, different audio.
	first := write(t, filepath.Join(dir, "one.mp3"), mp3With(t, [2]string{"TIT2", "Same"}, [2]string{"TPE1", "Art"}))
	write(t, filepath.Join(dir, "two.mp3"), mp3With(t, [2]string{"TIT2", "Same"}, [2]string{"TPE1", "Art"}, [2]string{"TALB", "Other"}))
	s := scanned(t, dir)

	all := songs(t, s)
	if len(all) != 2 {
		t.Fatalf("%d tracks", len(all))
	}
	if all[0].ID == all[1].ID {
		t.Fatal("two files, one ID")
	}
	keep := all[1]
	if err := s.Like(keep.ID, true); err != nil {
		t.Fatal(err)
	}

	// One goes: the other must not take its identity, however alike they are.
	if err := os.Remove(first); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)

	left := songs(t, s)
	if len(left) != 1 {
		t.Fatalf("%d tracks listed", len(left))
	}
	if left[0].ID != keep.ID {
		t.Errorf("the track left is %q, want the one that stayed, %q", left[0].ID, keep.ID)
	}
	// The one that went is away, and still its own track.
	if on, _ := s.IsLiked([]string{keep.ID}); !on[keep.ID] {
		t.Error("the like went with the wrong file")
	}
}

// A file that is away for a while keeps its history and its place, and takes
// them back when it returns.
func TestOfflineTrackKeepsHistory(t *testing.T) {
	dir := t.TempDir()
	path := write(t, filepath.Join(dir, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))
	s := scanned(t, dir)
	song := songNamed(t, s, "Song")
	s.Played(song)
	list, err := s.CreatePlaylist("P")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddToPlaylist(list.ID, []string{song.ID}); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)

	// Not listed, since there is nothing to play.
	if got := s.TrackCount(); got != 0 {
		t.Errorf("%d tracks listed", got)
	}
	// But named everywhere it was named.
	recent, _ := s.Recent()
	if len(recent) != 1 || recent[0].ID != song.ID || !recent[0].Unavailable {
		t.Errorf("recent: %+v", recent)
	}
	p, _ := s.Playlist(list.ID)
	if got := ids(p.Tracks); !slices.Equal(got, []string{song.ID}) {
		t.Errorf("playlist: %q", got)
	}

	// And back with the file.
	write(t, path, mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))
	rescan(t, s)
	if got := songNamed(t, s, "Song"); got.ID != song.ID {
		t.Errorf("back, and the ID is %q, was %q", got.ID, song.ID)
	}
	if recent, _ := s.Recent(); len(recent) != 1 || recent[0].Unavailable {
		t.Errorf("recent: %+v", recent)
	}
}

// A version 2 index is migrated rather than thrown away: the likes and
// playlists that hang on its path hashes keep working, and the old index is
// kept so that going back is possible.
func TestMigrationFromPathIDs(t *testing.T) {
	dir := t.TempDir()
	path := write(t, filepath.Join(dir, "song.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))
	data := t.TempDir()

	// A version 2 index, as the last release left it: no identity at all.
	legacy := makeID("track", path)
	old := indexFile{Version: 2, Tracks: []entry{{
		Path: path, Size: int64(len(mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Art"}))),
		Title: "Song", Artist: "Art",
	}}}
	old.Tracks[0].Mod = 1
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "index.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	// The like and the playlist of the old release, naming the path hash.
	lib := library{Likes: []string{legacy}, Playlists: []playlist{{ID: "p1", Name: "P", Tracks: []string{legacy}}}}
	lb, err := json.Marshal(lib)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "library.json"), lb, 0o600); err != nil {
		t.Fatal(err)
	}

	s := New(data)
	// The index as it was is still there before anything is written: a
	// migration that is interrupted loses nothing.
	if got := readIndexVersion(t, filepath.Join(data, "index.json")); got != 2 {
		t.Errorf("index version %d before the first scan, want it untouched at 2", got)
	}

	s.AddFolders(dir)
	wait(t, s)

	song := songNamed(t, s, "Song")
	if song.ID != legacy {
		t.Errorf("ID %q, want the old path hash %q", song.ID, legacy)
	}
	if on, _ := s.IsLiked([]string{legacy}); !on[legacy] {
		t.Error("the old like no longer names a track")
	}
	p, err := s.Playlist("p1")
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(p.Tracks); !slices.Equal(got, []string{legacy}) {
		t.Errorf("the old playlist: %q", got)
	}

	// The copy of the old index is kept for going back.
	if got := readIndexVersion(t, filepath.Join(data, "index.json.v2.bak")); got != 2 {
		t.Errorf("backup version %d, want 2", got)
	}
	// And the new index says what the old ID was, so a downgrade can map back.
	if got := readLegacyID(t, data, legacy); got != legacy {
		t.Errorf("legacyId %q, want %q", got, legacy)
	}

	// Going back: the old index put back, and opened again, gives the same
	// IDs as before. Nothing is lost either way.
	restore(t, filepath.Join(data, "index.json.v2.bak"), filepath.Join(data, "index.json"))
	back := New(data)
	back.AddFolders(dir)
	wait(t, back)
	if got := songNamed(t, back, "Song"); got.ID != legacy {
		t.Errorf("after going back the ID is %q, want %q", got.ID, legacy)
	}
}

// Canonical UUIDs are RFC 4122 identities separate from the existing TrackID.
func TestCanonicalUUIDFormatAndUniqueness(t *testing.T) {
	first, second := newUUID(), newUUID()
	if len(first) != 36 || first[14] != '4' || first[19] != '8' && first[19] != '9' && first[19] != 'a' && first[19] != 'b' {
		t.Fatalf("invalid UUID %q", first)
	}
	if first == second {
		t.Fatal("two calls made the same UUID")
	}
	if len(newTrackID()) != 32 {
		t.Fatal("TrackID shape changed")
	}
}

// A canonical UUID follows a logical track through a rename without replacing its TrackID.
func TestCanonicalUUIDSurvivesRename(t *testing.T) {
	dir := t.TempDir()
	path := write(t, filepath.Join(dir, "before.mp3"), mp3With(t, [2]string{"TIT2", "Song"}, [2]string{"TPE1", "Artist"}))
	s := scanned(t, dir)
	before := songNamed(t, s, "Song")
	if before.UUID == "" {
		t.Fatal("track has no canonical UUID")
	}
	if err := os.Rename(path, filepath.Join(dir, "after.mp3")); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)
	after := songNamed(t, s, "Song")
	if after.UUID != before.UUID || after.ID != before.ID {
		t.Fatalf("before id=%q uuid=%q; after id=%q uuid=%q", before.ID, before.UUID, after.ID, after.UUID)
	}
}

// A version 4 index gains stable UUIDs without inventing first-index times.
func TestMigrationFromV4AddsCanonicalUUID(t *testing.T) {
	data, folder := t.TempDir(), t.TempDir()
	old := indexFile{Version: 4, Tracks: []entry{{identity: identity{ID: "stable"}, Path: filepath.Join(folder, "gone.mp3"), Title: "Gone"}}}
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "index.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(data)
	first := s.cat.Load().byID["stable"]
	if first.UUID == "" || first.Added != 0 {
		t.Fatalf("entry=%+v", first.entry)
	}
	if got := readIndexVersion(t, path); got != 4 {
		t.Fatalf("index changed before a completed scan: %d", got)
	}
	s.AddFolders(folder)
	wait(t, s)
	again := New(data)
	if got := again.cat.Load().byID["stable"].UUID; got != first.UUID {
		t.Fatalf("UUID changed across completed migration: %q != %q", got, first.UUID)
	}
}

// A version 3 index keeps unknown first-index times unknown and saves the new version only after a completed scan.
func TestMigrationFromV3KeepsIndexTimesUnknown(t *testing.T) {
	data, folder := t.TempDir(), t.TempDir()
	old := indexFile{Version: 3, Tracks: []entry{{
		identity: identity{ID: "stable"}, Path: filepath.Join(folder, "gone.mp3"), Title: "Gone",
	}}}
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "index.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(data)
	if got := s.cat.Load().byID["stable"].Added; got != 0 {
		t.Fatal("version 3 invented a first-index time")
	}
	if got := readIndexVersion(t, filepath.Join(data, "index.json")); got != 3 {
		t.Fatalf("index version %d before a scan, want the old file untouched", got)
	}
	s.AddFolders(folder)
	wait(t, s)
	if got := readIndexVersion(t, filepath.Join(data, "index.json")); got != indexVersion {
		t.Fatalf("index version %d after a scan, want %d", got, indexVersion)
	}
	var saved indexFile
	raw, err := os.ReadFile(filepath.Join(data, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Tracks) != 1 || saved.Tracks[0].Added != 0 {
		t.Fatalf("unknown first-index time was not preserved: %+v", saved.Tracks)
	}
	if s.indexDirty {
		t.Fatal("a successful migration save stayed dirty")
	}
}

// A failed migration write stays dirty so a later completed scan retries it.
func TestMigrationRetriesIndexSaveAfterFailure(t *testing.T) {
	data, folder := t.TempDir(), t.TempDir()
	old := indexFile{Version: 3, Tracks: []entry{{identity: identity{ID: "stable"}, Path: filepath.Join(folder, "gone.mp3"), Title: "Gone"}}}
	b, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(data, "index.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	s := New(data)
	backup := path + ".saved"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	s.AddFolders(folder)
	wait(t, s)
	if !s.indexDirty {
		t.Fatal("a failed migration write was marked complete")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	rescan(t, s)
	if s.indexDirty {
		t.Fatal("the successful retry stayed dirty")
	}
	if got := readIndexVersion(t, path); got != indexVersion {
		t.Fatalf("index version %d after retry, want %d", got, indexVersion)
	}
}

// readIndexVersion reads the version an index file says it is.
func readIndexVersion(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var f indexFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return f.Version
}

// readLegacyID finds the entry with this ID in the index, and returns the old
// ID it keeps.
func readLegacyID(t *testing.T, data, id string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(data, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f indexFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.Tracks {
		if e.ID == id {
			return e.LegacyID
		}
	}
	return ""
}

// restore copies one file over another.
func restore(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
