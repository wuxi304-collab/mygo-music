package app

import (
	"sort"
	"strings"
	"time"

	"musme/internal/local"
	"musme/internal/lyrics"
	"musme/internal/music"
)

// The search field's drop-down and the Lyrics tab read the local library as
// it is typed: songs, albums and artists come from its in-memory index, and
// lines from a lyrics index built once in the background.

const (
	suggestTrackLimit  = 4
	suggestAlbumLimit  = 2
	suggestArtistLimit = 2
	suggestLyricLimit  = 3

	// A single letter matches too much of the lyrics to be a suggestion.
	lyricSearchMinChars = 2
)

// lyricHit is one line of a song's words, with the song it belongs to and
// when it starts, so choosing it can play from there.
type lyricHit struct {
	track music.Track
	line  string
	text  string        // lowercased line and translation, what is matched
	at    time.Duration // the line's start, to play from there
}

// lyricSearchState is the lyrics index, as it is built and once ready.
type lyricSearchState struct {
	loading bool
	ready   bool
	gen     int
	hits    []lyricHit
}

// localSuggestions is what the local library offers for a query, in groups.
type localSuggestions struct {
	tracks  []music.Track
	albums  []music.Album
	artists []music.Artist
	lyrics  []lyricHit
}

func (s localSuggestions) empty() bool {
	return len(s.tracks)+len(s.albums)+len(s.artists)+len(s.lyrics) == 0
}

// localSuggestionsFor searches the local library while it is typed. It is
// cheap: the catalog is in memory, and the lyrics index is built once.
func (a *app) localSuggestionsFor(q string) localSuggestions {
	var out localSuggestions
	if a.local == nil || a.library == nil || a.library.id != local.ID {
		return out
	}
	if res, err := a.local.Search(q, music.SearchTracks, 0); err == nil && res != nil {
		out.tracks = rankTracks(q, res.Tracks, suggestTrackLimit)
	}
	if res, err := a.local.Search(q, music.SearchAlbums, 0); err == nil && res != nil {
		out.albums = rankAlbums(q, res.Albums, suggestAlbumLimit)
	}
	if res, err := a.local.Search(q, music.SearchArtists, 0); err == nil && res != nil {
		out.artists = rankArtists(q, res.Artists, suggestArtistLimit)
	}
	out.lyrics = a.matchLyrics(q, suggestLyricLimit)
	return out
}

// ensureLyricSearch builds the lyrics index once, off the main thread, so a
// query can look through every line without reading a file in a frame.
func (a *app) ensureLyricSearch() {
	s := &a.lyricSearch
	if s.loading || s.ready || a.local == nil {
		return
	}
	s.loading = true
	s.gen++
	gen := s.gen
	go func() {
		tracks := a.local.AllTracks()
		hits := make([]lyricHit, 0, len(tracks)*24)
		for _, tr := range tracks {
			l, err := a.local.Lyrics(tr.ID)
			if err != nil || l == nil || l.LRC == "" && l.Translation == "" {
				continue
			}
			seen := make(map[string]bool)
			for _, line := range lyrics.Build(l.LRC, l.Translation) {
				text := strings.TrimSpace(line.Text)
				if text == "" || strings.Trim(text, "♪ .·…-—") == "" || seen[text] {
					continue
				}
				seen[text] = true
				hay := strings.ToLower(text)
				if t := strings.TrimSpace(line.Translation); t != "" {
					hay += " " + strings.ToLower(t)
				}
				hits = append(hits, lyricHit{track: tr, line: text, text: hay, at: line.At})
			}
		}
		a.post(func() {
			if a.lyricSearch.gen != gen {
				return
			}
			a.lyricSearch = lyricSearchState{ready: true, gen: gen, hits: hits}
		})
	}()
}

// matchLyrics finds the lines of the lyrics index with every word of q, one
// line per song, best first, up to limit.
func (a *app) matchLyrics(q string, limit int) []lyricHit {
	if limit <= 0 || len([]rune(strings.TrimSpace(q))) < lyricSearchMinChars {
		return nil
	}
	if !a.lyricSearch.ready {
		a.ensureLyricSearch()
		return nil
	}
	words := strings.Fields(strings.ToLower(q))
	if len(words) == 0 {
		return nil
	}
	seen := make(map[string]bool)
	var out []lyricHit
	for _, hit := range a.lyricSearch.hits {
		if seen[hit.track.ID] {
			continue
		}
		ok := true
		for _, w := range words {
			if !strings.Contains(hit.text, w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		seen[hit.track.ID] = true
		out = append(out, hit)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// rankTracks puts the titles that start with q, or whose artist does, before
// the ones that only contain it.
func rankTracks(q string, items []music.Track, n int) []music.Track {
	scored := append([]music.Track(nil), items...)
	sort.SliceStable(scored, func(i, j int) bool {
		return trackScore(q, scored[i]) > trackScore(q, scored[j])
	})
	return scored[:min(n, len(scored))]
}

func trackScore(q string, t music.Track) int {
	return max(textScore(q, t.Name)*2, textScore(q, t.ArtistNames()))
}

func rankAlbums(q string, items []music.Album, n int) []music.Album {
	scored := append([]music.Album(nil), items...)
	sort.SliceStable(scored, func(i, j int) bool {
		return textScore(q, scored[i].Name) > textScore(q, scored[j].Name)
	})
	return scored[:min(n, len(scored))]
}

func rankArtists(q string, items []music.Artist, n int) []music.Artist {
	scored := append([]music.Artist(nil), items...)
	sort.SliceStable(scored, func(i, j int) bool {
		return textScore(q, scored[i].Name) > textScore(q, scored[j].Name)
	})
	return scored[:min(n, len(scored))]
}

// textScore is how well a name matches what was typed: the whole name, a
// prefix, a word starting with it, or anywhere in it.
func textScore(q, s string) int {
	q, s = strings.ToLower(strings.TrimSpace(q)), strings.ToLower(s)
	switch {
	case q == "" || s == "":
		return 0
	case s == q:
		return 6
	case strings.HasPrefix(s, q):
		return 5
	case strings.Contains(s, " "+q):
		return 4
	case strings.Contains(s, q):
		return 3
	default:
		return 0
	}
}

// playSuggestedTrack plays a song chosen from the search, and opens Now
// Playing, on the lyrics when the choice was a line of them. A lyric choice
// starts at that line, using the same lyric-offset convention as a click in
// Now Playing.
func (a *app) playSuggestedTrack(tr music.Track, words bool, at time.Duration) {
	if sameTrack(a.pl.Current(), &tr) {
		if words {
			a.pl.Seek(a.lyricSeekPosition(at))
		}
	} else {
		start := time.Duration(0)
		if words {
			start = a.lyricSeekPosition(at)
		}
		a.pl.PlayQueueAt([]music.Track{tr}, 0, start)
	}
	a.nowPlaying = true
	if words {
		a.npPane = paneLyrics
	} else {
		a.npPane = a.lyricsPaneChosen()
	}
}

// lyricSeekPosition converts a displayed lyric timestamp into the playback
// position that shows it, exactly as a click in Now Playing does.
func (a *app) lyricSeekPosition(at time.Duration) time.Duration {
	return max(0, at+time.Duration(a.settings.LyricOffset)*time.Millisecond)
}
