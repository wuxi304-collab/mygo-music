package local

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
)

// Track identity.
//
// A track's ID used to be a hash of its path, so renaming or moving a file
// lost its likes, its place in playlists and its play history. Now a track has
// an ID of its own, made once and kept, and the path is only where its bytes
// happen to be today.
//
// Several things can be meant by "the same track", and they are kept apart
// rather than collapsed into one ID:
//
//	TrackID         the logical track: what likes, playlists and history name.
//	                Made once and never changed.
//	UUID            the canonical RFC 4122 identity used by enrichment. It is
//	                separate from TrackID and follows the same logical track.
//	RecordingID     which recording it is, from what the tags say. Advisory:
//	                it groups, it never merges. Two rips of one song share it
//	                and are still two tracks.
//	FileID          the bytes: their size and a sample of their content.
//	                Equal FileIDs mean one file, which is what may be followed
//	                across a rename or a move.
//	SampleHash      the sample FileID is made from, kept so a closer look can
//	                be taken later without reading the file again.
//	ContentHash     the whole file, once it has been hashed. Reserved: not
//	                computed, because reading every byte of a library to index
//	                it is a cost the sample already avoids.
//	PCMHash         the decoded audio. Reserved.
//	Fingerprint     an acoustic fingerprint. Reserved.
//	RecordingVersion  which version of a recording the file holds, so a file
//	                replaced by a different one at the same path can be seen
//	                and undone, rather than silently inheriting its likes.

const (
	// sampleChunk is how much of a file FileID is made from, at its start,
	// its middle and its end.
	sampleChunk = 64 << 10
	// maxGhosts is how many tracks whose files are away are kept, so that a
	// folder that is unplugged for a while still has its likes and
	// playlists, and a library that keeps losing files does not grow
	// without end.
	maxGhosts = 2000
)

// newTrackID makes an ID for a track that has not been seen before: random,
// so that nothing about where it is can change it, and long enough that two
// tracks never share one.
func newTrackID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// A machine with no randomness cannot be trusted to keep identity
		// apart; the caller has already got the path to fall back on.
		panic(fmt.Sprintf("local: no randomness for a track ID: %v", err))
	}
	return hex.EncodeToString(b[:])
}

func newUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("local: no randomness for a canonical UUID: %v", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// sampleHash reads a file's start, middle and end, and hashes them with where
// they came from, so that a file of the same size with different audio
// somewhere in the middle does not look the same.
func sampleHash(f io.ReaderAt, size int64) string {
	if size <= 0 {
		return ""
	}
	h := sha256.New()
	var off [8]byte
	chunk := int64(sampleChunk)
	for _, at := range []int64{0, max(size/2-chunk/2, 0), max(size-chunk, 0)} {
		n := min(chunk, size-at)
		if n <= 0 {
			continue
		}
		binary.BigEndian.PutUint64(off[:], uint64(at))
		h.Write(off[:])
		buf := make([]byte, n)
		if _, err := f.ReadAt(buf, at); err != nil && err != io.EOF {
			return ""
		}
		h.Write(buf)
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// fileID names the bytes of a file: what it is, not where it is. It is what
// lets a renamed or moved file be followed.
//
// The modification time is left out on purpose. Touching a file changes it
// without changing what the file is, and a library that loses its identity to
// a backup tool's timestamp is worse than one that reads a sample again.
func fileID(size int64, sample string) string {
	if sample == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("file\x00%d\x00%s", size, sample)))
	return hex.EncodeToString(sum[:8])
}

// recordingID names which recording a file holds, from what its tags say. It
// is advisory: it says two files are probably the same performance, and never
// that they are the same track. Nothing merges on it.
//
// Duration is in it to whole seconds, because two rips of one recording differ
// by a fraction, and two different recordings of one song usually differ by
// more. Case and spacing are folded, since taggers disagree about both; nothing
// else is, because "Live" and "Live at Leeds" are not the same recording and
// stripping punctuation would sooner or later make them look it.
func recordingID(e *entry) string {
	key := strings.Join([]string{
		fold(e.Artist),
		fold(e.Title),
		fold(e.Album),
		fmt.Sprint(e.Disc),
		fmt.Sprint(e.Track),
		fmt.Sprint(e.Duration / 1000),
	}, "\x00")
	if strings.Trim(key, "\x00 0123456789") == "" {
		return "" // nothing to go on: no recording identity to claim
	}
	sum := sha256.Sum256([]byte("recording\x00" + key))
	return hex.EncodeToString(sum[:8])
}

// fold lowercases and collapses the spaces of a tag, for two spellings of one
// name to compare equal.
func fold(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// identity is the part of an entry that says which track it is, kept across
// scans and across a file being read again.
type identity struct {
	ID          string `json:"id,omitempty"`
	UUID        string `json:"uuid,omitempty"`
	RecordingID string `json:"recordingId,omitempty"`
	FileID      string `json:"fileId,omitempty"`
	SampleHash  string `json:"sampleHash,omitempty"`
	ContentHash string `json:"contentHash,omitempty"`
	PCMHash     string `json:"pcmHash,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Version     int    `json:"recordingVersion,omitempty"`
	LegacyID    string `json:"legacyId,omitempty"`
}

// carryIdentity keeps what says which track a file is, when the file has been
// read again: the ID, the recording it was, and how many versions of it there
// have been. What the bytes are is worked out afresh, since the file may have
// changed.
func carryIdentity(e *entry, was *entry) {
	e.ID = was.ID
	e.UUID = was.UUID
	e.RecordingID = was.RecordingID
	e.Version = was.Version
	e.LegacyID = was.LegacyID
	if e.Added == 0 {
		e.Added = was.Added
	}
	// A file whose tags now say it is a different recording is recorded as
	// another version of the same track, not merged into it silently.
	if now := recordingID(e); now != "" && was.RecordingID != "" && now != was.RecordingID {
		e.Version = was.Version + 1
		e.RecordingID = now
	}
}

// sampleOfFile reads the sample a file's FileID is made from.
func sampleOfFile(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return sampleHash(f, size)
}
