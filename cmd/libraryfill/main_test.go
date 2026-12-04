package main

import "testing"

// A lyric answer is taken only for the same title and the same credited
// artists, so a cover or a namesake never fills another song's words.
func TestChooseLyricsMatchesTheSameSong(t *testing.T) {
	track := indexTrack{Title: "Norwegian Wood", Artist: "The Beatles", Album: "Rubber Soul", Duration: 121_000}
	right := lrclibResult{ID: 1, TrackName: "Norwegian Wood", ArtistName: "The Beatles", AlbumName: "Rubber Soul", Duration: 121.4, SyncedLyrics: "[00:01.00]I once had a girl"}
	cover := lrclibResult{ID: 2, TrackName: "Norwegian Wood", ArtistName: "Somebody Else", AlbumName: "Covers", Duration: 121.0, SyncedLyrics: "[00:01.00]wrong"}
	namesake := lrclibResult{ID: 3, TrackName: "Norwegian Wood (Live)", ArtistName: "The Beatles", AlbumName: "Live", Duration: 121.0, SyncedLyrics: "[00:01.00]wrong"}
	otherVersion := lrclibResult{ID: 4, TrackName: "Norwegian Wood", ArtistName: "The Beatles", AlbumName: "Other", Duration: 160.0, SyncedLyrics: "[00:01.00]wrong"}

	got, why := chooseLyrics(track, []lrclibResult{cover, namesake, otherVersion, right})
	if got == nil || got.ID != 1 {
		t.Fatalf("chose %v (%s), want the same song", got, why)
	}

	if got, _ = chooseLyrics(track, []lrclibResult{cover, namesake, otherVersion}); got != nil {
		t.Fatalf("chose %d for a song it does not match", got.ID)
	}
}

// The same album name makes a different duration the same recording; a
// version with neither the album nor the duration is left out.
func TestChooseLyricsAcceptsTheAlbumVersion(t *testing.T) {
	track := indexTrack{Title: "Blue", Artist: "Joni Mitchell", Album: "Blue", Duration: 180_000}
	albumCopy := lrclibResult{ID: 7, TrackName: "Blue", ArtistName: "Joni Mitchell", AlbumName: "Blue", Duration: 173.0, PlainLyrics: "Blue, songs are like tattoos"}
	got, why := chooseLyrics(track, []lrclibResult{albumCopy})
	if got == nil || got.ID != 7 {
		t.Fatalf("chose %v (%s), want the album copy", got, why)
	}
}

// A timed copy is taken over a plain one when both name the same song.
func TestChooseLyricsPrefersTimedWords(t *testing.T) {
	track := indexTrack{Title: "Blue", Artist: "Joni Mitchell", Album: "Blue", Duration: 180_000}
	plain := lrclibResult{ID: 1, TrackName: "Blue", ArtistName: "Joni Mitchell", AlbumName: "Blue", Duration: 180.2, PlainLyrics: "plain"}
	synced := lrclibResult{ID: 2, TrackName: "Blue", ArtistName: "Joni Mitchell", AlbumName: "Blue", Duration: 180.4, SyncedLyrics: "[00:01.00]synced", PlainLyrics: "synced"}
	got, _ := chooseLyrics(track, []lrclibResult{plain, synced})
	if got == nil || got.ID != 2 {
		t.Fatalf("chose %v, want the timed copy", got)
	}
}

// Artists split the same way whether they are joined by a slash, a comma or
// an ampersand.
func TestArtistSetSeparators(t *testing.T) {
	for _, pair := range [][2]string{
		{"Disney/Shakira", "Disney, Shakira"},
		{"ZxKAI&SLXUGHTER", "ZxKAI & SLXUGHTER"},
		{"A feat. B", "A ft. B"},
	} {
		if !sameArtists(artistSet(pair[0]), artistSet(pair[1])) {
			t.Errorf("%q and %q are not the same artists", pair[0], pair[1])
		}
	}
	if sameArtists(artistSet("Earth, Wind & Fire"), artistSet("Earth")) {
		t.Error("a band and one of its words are the same artist")
	}
}

// Width folds the full-width forms a tag may carry into the ASCII the source
// answers with.
func TestNormTextFoldsWidth(t *testing.T) {
	if normText("ＺＯＯ") != "zoo" {
		t.Fatalf("normText did not fold width: %q", normText("ＺＯＯ"))
	}
}

// A catalogue number in front of the source title is not part of the name;
// the artist, album and duration still have to agree.
func TestChooseLyricsAcceptsNumberedTitle(t *testing.T) {
	track := indexTrack{Title: "三年二班", Artist: "周杰倫", Album: "葉惠美", Duration: 280_386}
	numbered := lrclibResult{ID: 9, TrackName: "04.三年二班", ArtistName: "周杰倫", AlbumName: "葉惠美", Duration: 280.48, SyncedLyrics: "[00:01.00]words"}
	if got, why := chooseLyrics(track, []lrclibResult{numbered}); got == nil || got.ID != 9 {
		t.Fatalf("chose %v (%s), want the numbered copy", got, why)
	}

	other := lrclibResult{ID: 10, TrackName: "04.三年二班", ArtistName: "周杰倫", AlbumName: "演唱會", Duration: 300.0, SyncedLyrics: "[00:01.00]wrong"}
	if got, _ := chooseLyrics(track, []lrclibResult{other}); got != nil {
		t.Fatalf("chose %d for a different duration and album", got.ID)
	}
}

// A Chinese credit may carry a romanization in the source; a duration within
// two seconds says it is the same recording, and a wider one does not.
func TestChooseLyricsCJKAliasNeedsCloseDuration(t *testing.T) {
	track := indexTrack{Title: "星晴", Artist: "周杰倫", Album: "杰倫", Duration: 259_400}
	close := lrclibResult{ID: 21, TrackName: "星晴", ArtistName: "Jay Chou (周杰倫)", AlbumName: "Jay", Duration: 259.29, SyncedLyrics: "[00:01.00]words"}
	if got, why := chooseLyrics(track, []lrclibResult{close}); got == nil || got.ID != 21 {
		t.Fatalf("chose %v (%s), want the close-duration alias", got, why)
	}
	wide := lrclibResult{ID: 22, TrackName: "星晴", ArtistName: "Jay Chou (周杰倫)", AlbumName: "Jay", Duration: 270.0, SyncedLyrics: "[00:01.00]wrong"}
	if got, _ := chooseLyrics(track, []lrclibResult{wide}); got != nil {
		t.Fatalf("chose %d with a duration that does not agree", got.ID)
	}
	if cjkCreditContained("Earth, Wind & Fire", "Earth") {
		t.Error("a Latin credit was treated as a Chinese alias")
	}
}

// A source album tagged Live is not the album track even when the duration
// agrees, because the version word is part of what the source is claiming.
func TestChooseLyricsRejectsVersionMarker(t *testing.T) {
	track := indexTrack{Title: "Fade", Artist: "Alan Walker", Album: "Origins", Duration: 264_048}
	live := lrclibResult{ID: 31, TrackName: "Fade", ArtistName: "Alan Walker", AlbumName: "Origins (Live)", Duration: 264.0, SyncedLyrics: "[00:01.00]wrong"}
	if got, why := chooseLyrics(track, []lrclibResult{live}); got != nil {
		t.Fatalf("chose %d (%s) for a live album", got.ID, why)
	}
}

func TestVersionMarkersIgnorePlainTitleWords(t *testing.T) {
	if got := versionMarkers("Live and Let Die"); len(got) != 0 {
		t.Fatalf("plain title words became markers: %v", got)
	}
	if got := versionMarkers("Song (Live)"); !got["live"] {
		t.Fatalf("bracketed live was not a marker: %v", got)
	}
}
