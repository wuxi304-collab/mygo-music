package local

import (
	"log"
	"slices"
	"time"
)

// Migrating a library from path IDs to tracks with IDs of their own.
//
// Version 2 kept no identity: a track's ID was a hash of its path, computed
// every time the catalog was built. Version 3 keeps the ID in the index, which
// is what lets a track survive a rename or a move.
//
// The migration is chosen so that nothing that names a track has to be
// rewritten. A version 2 ID is a hash of the path, so writing that hash into
// the entry as the track's own ID leaves every like, playlist entry, play
// history row and saved session pointing at the same track it pointed at
// before. From then on the ID is kept and the path is not part of it.
//
// Nothing is destructive: the old index is copied to index.json.v2.bak before
// the first version 3 scan writes over it, and every migrated entry keeps its
// old ID in LegacyID, so a downgrade can map back.
//
// What the migration cannot do without reading the files is say what their
// bytes are, so FileID and SampleHash are left empty. The scan reads every file
// again anyway, since what's kept of one changed with the version, and fills
// them in as it goes.

// migrateFromV2 gives version 2 entries the identity they were missing.
func migrateFromV2(tracks []entry) []entry {
	out := make([]entry, 0, len(tracks))
	for _, e := range tracks {
		// The ID the entry had all along, made explicit.
		e.ID = makeID("track", e.Path)
		e.LegacyID = e.ID
		// What the tags say it is, which is all that is needed for this and
		// costs no reading.
		e.RecordingID = recordingID(&e)
		out = append(out, e)
	}
	return out
}

// pruneGhosts drops the oldest ghosts past maxGhosts, so that a library that
// keeps losing files does not grow without end. The newest are kept, since a
// folder unplugged a moment ago is likelier to come back than one gone a year.
func pruneGhosts(ghosts []entry) []entry {
	if len(ghosts) <= maxGhosts {
		return ghosts
	}
	slices.SortFunc(ghosts, func(a, b entry) int { return int(b.Gone - a.Gone) })
	return ghosts[:maxGhosts]
}

// claim hands out track IDs while a scan reads files: the ID a file had at
// this path before, or the one a track whose file is gone had if these are its
// bytes, or else a new one.
type claim struct {
	gone map[string]*entry // by FileID, each adoptable once
	// adopted counts the files that were followed to a new place, for the
	// report a scan gives.
	adopted int
	// created counts the files seen for the first time, which is not the
	// same as the files read: a migration reads every file again and
	// keeps the IDs it found.
	created int
}

func newClaim(gone map[string]*entry) *claim { return &claim{gone: gone} }

// make gives e an ID of its own, for a track nothing known of before.
func (c *claim) make(e *entry) {
	e.ID = newTrackID()
	e.UUID = newUUID()
	if c != nil {
		c.created++
	}
}

// adopt gives e the ID of a track whose file is gone, when these are its bytes
// and the same recording, and reports whether it did.
//
// Identical bytes are what makes this safe: a file's tags are part of its
// bytes, so a match means the same file, not merely a file that looks like it.
// The recording is compared as well, so that the rule this must never break —
// two different recordings are never merged — is written where it is relied
// on, not only implied.
//
// Files that are still where they were are never adoptable: two copies of one
// file in a library are two tracks, and the listener may keep both.
func (c *claim) adopt(e *entry) bool {
	if c == nil || e.FileID == "" || e.RecordingID == "" {
		return false
	}
	was := c.gone[e.FileID]
	if was == nil || was.RecordingID != e.RecordingID {
		return false
	}
	delete(c.gone, e.FileID)
	carryIdentity(e, was)
	c.adopted++
	return true
}

// ghostFileIDs returns the tracks whose files are not in the folders any more,
// by the bytes they had, for a file that turns up elsewhere to be recognised
// as one of them moved.
func ghostFileIDs(prev *catalog, present map[string]bool) map[string]*entry {
	gone := map[string]*entry{}
	for _, it := range prev.items {
		if it.Ghost || present[it.Path] || it.FileID == "" || it.RecordingID == "" {
			continue
		}
		e := it.entry
		gone[it.FileID] = &e
	}
	return gone
}

// newGhosts makes ghosts of the tracks whose files are gone, keeping the ones
// already ghosts, and drops the oldest past maxGhosts.
func newGhosts(prev *catalog, present map[string]bool, now time.Time) []entry {
	var ghosts []entry
	for _, it := range prev.items {
		if present[it.Path] {
			continue // it is there, so it is not a ghost
		}
		e := it.entry
		if !e.Ghost {
			e.Ghost = true
			e.Gone = now.UnixNano()
		}
		ghosts = append(ghosts, e)
	}
	return pruneGhosts(ghosts)
}

// report is what a scan did about identity, for the log and for the tests.
type report struct {
	// Adopted are the tracks followed to a new path, by the bytes they had.
	Adopted int
	// New are the tracks seen for the first time.
	New int
	// Ghosts are the tracks whose files are gone, now or already.
	Ghosts int
}

// identityReport writes what a scan did to the log, once, so that a library
// whose tracks were followed to new places says so.
func identityReport(r report) {
	if r.Adopted == 0 && r.New == 0 && r.Ghosts == 0 {
		return
	}
	log.Printf("local: %d tracks, %d followed to a new path, %d new, %d away",
		r.Adopted+r.New, r.Adopted, r.New, r.Ghosts)
}
