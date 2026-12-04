// Package local is the built-in source of music files on disk: the folders the
// listener chose, scanned for .mp3, .flac, .ogg, .wav, .m4a and .aac. What it
// lists is held in memory and swapped whole as a scan goes on, so asking never
// waits for one. What it keeps is in its data directory: library.json is the
// listener's own (folders, likes, playlists, what was played), index.json only
// saves reading the tags of files again, and covers/ holds the pictures found
// inside files.
package local

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"musme/internal/i18n"
	"musme/internal/lyrics"
	"musme/internal/music"
)

// ID is the source's ID, on every track it answers.
const ID = "local"

const (
	pageSize = 200
	// keepRecent is how many plays are kept, showRecent how many Recent answers:
	// more are kept for those that went away with their folder to make room.
	keepRecent = 200
	showRecent = 100
	// homeRows is the most Home shows of what has a page of its own.
	homeRows = 12
)

// can is what Can says yes to, by the name of the plugin function.
var can = map[string]bool{
	"search": true, "playlists": true, "playlist": true, "album": true, "artist": true,
	"liked": true, "recent": true, "isLiked": true, "like": true,
	"createPlaylist": true, "renamePlaylist": true, "deletePlaylist": true,
	"addToPlaylist": true, "removeFromPlaylist": true, "movePlaylistTrack": true,
	"lyrics": true, "stream": true, "home": true, "browse": true,
}

// Source is a music.Source of the files in the listener's folders. It's safe
// to use from any goroutine.
type Source struct {
	dir string

	// cat is what's listed now: never changed, only replaced. Reading it takes
	// no lock.
	cat atomic.Pointer[catalog]

	// mu is only held for moments: nothing under it touches the disk.
	mu         sync.RWMutex
	lib        library
	onChange   func()
	scanning   bool
	scanGen    int64 // the scan under way; an older one publishes nothing
	cancelScan func()
	scanDone   chan struct{} // closes when the latest scan has stopped
	indexDirty bool          // an old index needs its first-indexed times saved
	newTracks  []string      // tracks first indexed by the latest completed scan
	saves      int64         // counts changes to lib, for writing the latest
	watch      folderWatchState

	// saveMu keeps writes of library.json in order, without holding up mu.
	saveMu sync.Mutex
	saved  int64 // which change library.json holds
}

// New returns the source keeping its data in dataDir, listing what the last
// scan found. It doesn't scan: see Rescan.
func New(dataDir string) *Source {
	s := &Source{dir: dataDir}
	if b, err := os.ReadFile(s.libraryPath()); err == nil {
		if err := json.Unmarshal(b, &s.lib); err != nil {
			log.Printf("local: reading library: %v", err)
		}
	}
	s.cat.Store(buildCatalog(s.loadIndex()))
	return s
}

// OnChange sets what's called, on any goroutine, after what the source lists
// changed: a scan's batch and its end, folders, playlists, likes and plays.
// Set it once, before the first Rescan.
func (s *Source) OnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Source) notify() {
	s.mu.RLock()
	fn := s.onChange
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// Folders returns the folders scanned.
func (s *Source) Folders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.lib.Folders)
}

// AddFolders keeps the folders and starts a scan.
func (s *Source) AddFolders(paths ...string) {
	s.changeFolders(func(folders []string) []string {
		for _, p := range paths {
			if p == "" {
				continue
			}
			if abs := cleanPath(p); !slices.Contains(folders, abs) {
				folders = append(folders, abs)
			}
		}
		return folders
	})
}

// RemoveFolder lets a folder go and starts a scan, which takes its tracks away.
func (s *Source) RemoveFolder(path string) {
	abs := cleanPath(path)
	s.changeFolders(func(folders []string) []string {
		return slices.DeleteFunc(folders, func(f string) bool { return f == abs })
	})
}

func (s *Source) changeFolders(fn func([]string) []string) {
	err := s.change(func() error {
		s.lib.Folders = fn(s.lib.Folders)
		return nil
	}, false)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
	s.Rescan()
	s.notify()
}

func cleanPath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

// Scanning reports whether a scan is under way.
func (s *Source) Scanning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanning
}

// TrackCount is how many tracks are listed now.
func (s *Source) TrackCount() int { return len(s.cat.Load().items) }

// TakeNewTracks returns the tracks first indexed since the previous call.
func (s *Source) TakeNewTracks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := s.newTracks
	s.newTracks = nil
	return ids
}

func (s *Source) Info() music.Info {
	return music.Info{
		ID:       ID,
		Name:     i18n.T("Local Files"),
		Playback: music.PlaybackStream,
		Navigation: []music.NavItem{
			{Builtin: "home"},
			{Title: i18n.T("Songs"), Page: "songs", Icon: "note"},
			{Title: i18n.T("Albums"), Page: "albums", Icon: "album"},
			{Title: i18n.T("Artists"), Page: "artists", Icon: "artist"},
			{Builtin: "liked"},
		},
	}
}

func (s *Source) Can(what string) bool { return can[what] }

func (s *Source) Setting(key string) string          { return "" }
func (s *Source) SetSetting(key, value string) error { return nil }

func (s *Source) SignIn() (*music.Account, error)  { return nil, music.ErrUnsupported }
func (s *Source) SignOut() error                   { return music.ErrUnsupported }
func (s *Source) Account() (*music.Account, error) { return nil, nil }

// tokens are what a query's words must each match, in lower case.
func tokens(query string) []string { return strings.Fields(strings.ToLower(query)) }

// compact strips the spaces and punctuation from a query, so "mylove" still
// finds "My Love", as typing a space can be swallowed by the player's Space.
func compact(query string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(query) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func matches(text string, words []string, compactQuery string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return compactQuery != "" && strings.Contains(compact(text), compactQuery)
		}
	}
	return true
}

// pageOf cuts a page out of all, and says whether more follows it.
func pageOf[T any](all []T, offset int) ([]T, bool) {
	offset = min(max(offset, 0), len(all))
	end := min(offset+pageSize, len(all))
	return all[offset:end], end < len(all)
}

// AllTracks returns every track in the catalog, in catalog order, for
// looking across the whole library rather than a page of it.
func (s *Source) AllTracks() []music.Track {
	return publicTracks(s.cat.Load().items)
}

func (s *Source) Search(query string, kind music.SearchKind, offset int) (*music.SearchResult, error) {
	words := tokens(query)
	compactQuery := compact(query)
	cat := s.cat.Load()
	res := &music.SearchResult{}
	switch kind {
	case music.SearchTracks:
		var found []*item
		for _, it := range cat.items {
			if matches(it.search, words, compactQuery) {
				found = append(found, it)
			}
		}
		page, more := pageOf(found, offset)
		res.Tracks, res.More = publicTracks(page), more
	case music.SearchAlbums:
		var found []*album
		for _, al := range cat.albums {
			if matches(strings.ToLower(al.Name), words, compactQuery) {
				found = append(found, al)
			}
		}
		page, more := pageOf(found, offset)
		res.Albums, res.More = publicAlbums(page), more
	case music.SearchArtists:
		var found []music.Artist
		for _, a := range cat.artists {
			if matches(strings.ToLower(a.Name), words, compactQuery) {
				found = append(found, a.Artist)
			}
		}
		res.Artists, res.More = pageOf(found, offset)
	case music.SearchPlaylists:
		var found []music.Playlist
		lists, _ := s.Playlists()
		for _, p := range lists {
			if matches(strings.ToLower(p.Name), words, compactQuery) {
				found = append(found, p)
			}
		}
		res.Playlists, res.More = pageOf(found, offset)
	}
	return res, nil
}

func (s *Source) Suggest(query string) ([]string, error) { return nil, music.ErrUnsupported }

// publicPlaylist is a playlist as it's answered, of the tracks still on disk.
func publicPlaylist(p *playlist, cat *catalog) music.Playlist {
	out := music.Playlist{ID: p.ID, Name: p.Name, Mine: true}
	for _, id := range p.Tracks {
		it, ok := cat.byID[id]
		if !ok {
			continue
		}
		out.TrackCount++
		if out.ImageURL == "" {
			out.ImageURL = it.imageURL
		}
	}
	return out
}

func (s *Source) Playlists() ([]music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lists := make([]music.Playlist, len(s.lib.Playlists))
	for i := range s.lib.Playlists {
		lists[i] = publicPlaylist(&s.lib.Playlists[i], cat)
	}
	return lists, nil
}

func (s *Source) Playlist(id string) (*music.Playlist, error) {
	cat := s.cat.Load()
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.lib.playlist(id)
	if p == nil {
		return nil, noPlaylist(id)
	}
	out := publicPlaylist(p, cat)
	out.Tracks = cat.resolve(p.Tracks)
	return &out, nil
}

func (s *Source) Album(id string) (*music.AlbumPage, error) {
	al, ok := s.cat.Load().albumByID[id]
	if !ok {
		return nil, fmt.Errorf("no album %q", id)
	}
	return &music.AlbumPage{Album: al.public(), Tracks: publicTracks(al.items)}, nil
}

func (s *Source) Artist(id string) (*music.ArtistPage, error) {
	a, ok := s.cat.Load().artistByID[id]
	if !ok {
		return nil, fmt.Errorf("no artist %q", id)
	}
	return &music.ArtistPage{Artist: a.Artist, Tracks: publicTracks(a.items), Albums: publicAlbums(a.albums)}, nil
}

func (s *Source) Liked(offset int) (*music.Page, error) {
	s.mu.RLock()
	likes := slices.Clone(s.lib.Likes)
	s.mu.RUnlock()
	tracks, more := pageOf(s.cat.Load().resolve(likes), offset)
	return &music.Page{Tracks: tracks, More: more}, nil
}

func (s *Source) IsLiked(ids []string) (map[string]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	likes := make(map[string]bool, len(s.lib.Likes))
	for _, id := range s.lib.Likes {
		likes[id] = true
	}
	res := make(map[string]bool, len(ids))
	for _, id := range ids {
		res[id] = likes[id]
	}
	return res, nil
}

func (s *Source) Like(id string, on bool) error {
	return s.change(func() error {
		at := slices.Index(s.lib.Likes, id)
		switch {
		case on && at < 0:
			s.lib.Likes = slices.Insert(s.lib.Likes, 0, id)
		case !on && at >= 0:
			s.lib.Likes = slices.Delete(s.lib.Likes, at, at+1)
		}
		return nil
	}, true)
}

// LikeEpisode: files on disk are no podcasts.
func (s *Source) LikeEpisode(string, bool) error { return music.ErrUnsupported }

// Recent answers the tracks played last. One whose file is away keeps its
// place, marked unavailable, so that history does not lose a song because a
// folder is unplugged for a while.
func (s *Source) Recent() ([]music.Track, error) {
	s.mu.RLock()
	ids := slices.Clone(s.lib.Recent)
	s.mu.RUnlock()
	tracks := s.cat.Load().resolve(ids)
	return tracks[:min(len(tracks), showRecent)], nil
}

// Played puts the track first in Recent.
func (s *Source) Played(track music.Track) {
	if track.ID == "" {
		return
	}
	err := s.change(func() error {
		recent := slices.DeleteFunc(s.lib.Recent, func(id string) bool { return id == track.ID })
		recent = slices.Insert(recent, 0, track.ID)
		s.lib.Recent = recent[:min(len(recent), keepRecent)]
		return nil
	}, true)
	if err != nil {
		log.Printf("local: saving library: %v", err)
	}
}

func (s *Source) Home() (*music.Browse, error) {
	cat := s.cat.Load()
	playlists, _ := s.Playlists()
	if len(cat.items) == 0 && len(playlists) == 0 {
		return &music.Browse{}, nil
	}
	recent, _ := s.Recent()
	recent = recent[:min(len(recent), homeRows)]

	var sections []music.Section
	// A mix and a spotlight are built from what was actually played, not from
	// an invented taste profile: the artists in Recent, most recent first.
	if len(recent) > 0 {
		if mix := recentArtistMix(cat, recent); len(mix) > 0 {
			sections = append(sections, music.Section{Title: i18n.T("Daily Mix"), Subtitle: i18n.T("Built from the artists you played recently"), Tracks: mix})
		}
		if name, albums, tracks := recentArtistSpotlight(cat, recent); name != "" && (len(albums) > 0 || len(tracks) > 0) {
			sections = append(sections, music.Section{Title: i18n.T("Artist Spotlight"), Subtitle: name, Albums: albums, Tracks: tracks})
		}
	}
	if len(cat.items) > 0 {
		added := slices.DeleteFunc(slices.Clone(cat.items), func(it *item) bool { return it.Added == 0 })
		slices.SortFunc(added, func(a, b *item) int {
			return cmp.Or(cmp.Compare(b.Added, a.Added), cmp.Compare(a.Path, b.Path))
		})
		added = added[:min(len(added), homeRows)]
		if len(added) > 0 {
			sections = append(sections, music.Section{Title: i18n.T("Recently Added"), Subtitle: i18n.T("First indexed in your local library"), Tracks: publicTracks(added), MorePage: "songs"})
		}
	}
	if hifi := losslessTracks(cat.items); len(hifi) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Hi-Fi Collection"), Subtitle: i18n.T("Lossless FLAC and WAV files in your library"), Tracks: hifi})
	}
	if len(recent) > 0 {
		if back := rediscoverTracks(cat.items, recent); len(back) > 0 {
			sections = append(sections, music.Section{Title: i18n.T("Rediscover"), Subtitle: i18n.T("In your library, not in your recent plays"), Tracks: back})
		}
		sections = append(sections, music.Section{Title: i18n.T("Recently Played"), Tracks: recent})
	}
	if len(cat.albums) > 0 {
		albums := slices.Clone(cat.albums)
		slices.SortFunc(albums, func(a, b *album) int {
			return cmp.Or(cmp.Compare(b.Released, a.Released), cmp.Compare(a.ID, b.ID))
		})
		albums = albums[:min(len(albums), homeRows)]
		sections = append(sections, music.Section{Title: i18n.T("Featured Albums"), Subtitle: i18n.T("Latest releases in your library"), Albums: publicAlbums(albums), MorePage: "albums"})
	}
	if len(playlists) > 0 {
		sections = append(sections, music.Section{Title: i18n.T("Playlists"), Playlists: playlists})
	}
	return &music.Browse{Sections: sections}, nil
}

// recentArtistMix takes up to three artists from Recent, most recent first,
// and up to eight of their tracks each, every track once. It is a rule over
// listening history, not a recommendation model, and says so on Home.
func recentArtistMix(cat *catalog, recent []music.Track) []music.Track {
	seenArtist := map[string]bool{}
	seenTrack := map[string]bool{}
	var out []music.Track
	for _, tr := range recent {
		if len(tr.Artists) == 0 {
			continue
		}
		name := tr.Artists[0].Name
		if name == "" || seenArtist[name] {
			continue
		}
		seenArtist[name] = true
		n := 0
		for _, it := range cat.items {
			if it.Ghost || seenTrack[it.ID] || (it.Artist != name && it.AlbumArtist != name) {
				continue
			}
			seenTrack[it.ID] = true
			out = append(out, it.public())
			if n++; n == 8 {
				break
			}
		}
		if len(seenArtist) == 3 {
			break
		}
	}
	return out
}

// recentArtistSpotlight answers the artist of the latest play, with their
// albums when the tags group any, and else their tracks.
func recentArtistSpotlight(cat *catalog, recent []music.Track) (string, []music.Album, []music.Track) {
	if len(recent) == 0 || len(recent[0].Artists) == 0 {
		return "", nil, nil
	}
	name := recent[0].Artists[0].Name
	if name == "" {
		return "", nil, nil
	}
	var albums []*album
	for _, al := range cat.albums {
		if slices.ContainsFunc(al.Artists, func(ar music.Artist) bool { return ar.Name == name }) {
			albums = append(albums, al)
		}
	}
	if len(albums) > 0 {
		albums = albums[:min(len(albums), homeRows)]
		return name, publicAlbums(albums), nil
	}
	var tracks []*item
	for _, it := range cat.items {
		if !it.Ghost && (it.Artist == name || it.AlbumArtist == name) {
			tracks = append(tracks, it)
		}
	}
	tracks = tracks[:min(len(tracks), homeRows)]
	return name, nil, publicTracks(tracks)
}

// losslessTracks lists FLAC and WAV, containers that hold lossless audio. The
// scan records the container; a name alone is never taken as proof.
func losslessTracks(items []*item) []music.Track {
	var out []*item
	for _, it := range items {
		if it.Ghost {
			continue
		}
		switch it.Format {
		case "flac", "wav":
			out = append(out, it)
		}
	}
	out = out[:min(len(out), homeRows)]
	return publicTracks(out)
}

// rediscoverTracks lists what is in the library but not in Recent, oldest
// first by first-index time. Without a play history there is nothing to
// rediscover, so Home leaves it out rather than calling the whole library old.
func rediscoverTracks(items []*item, recent []music.Track) []music.Track {
	played := make(map[string]bool, len(recent))
	for _, tr := range recent {
		played[tr.ID] = true
	}
	var out []*item
	for _, it := range items {
		if !it.Ghost && !played[it.ID] {
			out = append(out, it)
		}
	}
	slices.SortFunc(out, func(a, b *item) int {
		// An index that predates Added cannot order a track; put those last
		// instead of pretending they are oldest.
		if (a.Added == 0) != (b.Added == 0) {
			if a.Added == 0 {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.Added, b.Added), cmp.Compare(a.Path, b.Path))
	})
	out = out[:min(len(out), homeRows)]
	return publicTracks(out)
}

func (s *Source) Browse(page string) (*music.Browse, error) {
	cat := s.cat.Load()
	switch page {
	case "songs":
		return &music.Browse{
			Title:    i18n.T("Songs"),
			Subtitle: i18n.Songs(len(cat.items)),
			Sections: []music.Section{{Tracks: publicTracks(cat.items)}},
		}, nil
	case "albums":
		return &music.Browse{
			Title:    i18n.T("Albums"),
			Sections: []music.Section{{Albums: publicAlbums(cat.albums)}},
		}, nil
	case "artists":
		artists := make([]music.Artist, len(cat.artists))
		for i, a := range cat.artists {
			artists[i] = a.Artist
		}
		return &music.Browse{
			Title:    i18n.T("Artists"),
			Sections: []music.Section{{Artists: artists}},
		}, nil
	}
	return nil, fmt.Errorf("no page %q", page)
}

func (s *Source) CreatePlaylist(name string) (*music.Playlist, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	id := hex.EncodeToString(b[:])
	err := s.change(func() error {
		s.lib.Playlists = append(s.lib.Playlists, playlist{ID: id, Name: name})
		return nil
	}, true)
	if err != nil {
		return nil, err
	}
	return &music.Playlist{ID: id, Name: name, Mine: true}, nil
}

func (s *Source) RenamePlaylist(id, name string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Name = name
		return nil
	})
}

func (s *Source) DeletePlaylist(id string) error {
	return s.change(func() error {
		at := slices.IndexFunc(s.lib.Playlists, func(p playlist) bool { return p.ID == id })
		if at < 0 {
			return noPlaylist(id)
		}
		s.lib.Playlists = slices.Delete(s.lib.Playlists, at, at+1)
		return nil
	}, true)
}

func (s *Source) AddToPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		for _, t := range trackIDs {
			if !slices.Contains(p.Tracks, t) {
				p.Tracks = append(p.Tracks, t)
			}
		}
		return nil
	})
}

func (s *Source) RemoveFromPlaylist(id string, trackIDs []string) error {
	return s.changePlaylist(id, func(p *playlist) error {
		p.Tracks = slices.DeleteFunc(p.Tracks, func(t string) bool { return slices.Contains(trackIDs, t) })
		return nil
	})
}

// MovePlaylistTrack moves a track within the order stored, which may hold more
// than Playlist answers, while some are away.
// MovePlaylistTrack moves a track of those Playlist lists, which leaves out any
// not on disk now: they keep their places among the others.
func (s *Source) MovePlaylistTrack(id string, from, to int) error {
	cat := s.cat.Load()
	return s.changePlaylist(id, func(p *playlist) error {
		var listed []int
		for i, t := range p.Tracks {
			if _, ok := cat.byID[t]; ok {
				listed = append(listed, i)
			}
		}
		n := len(listed)
		if from < 0 || from >= n || to < 0 || to >= n {
			return fmt.Errorf("no track at %d or %d of %d", from, to, n)
		}
		from, to = listed[from], listed[to]
		t := p.Tracks[from]
		p.Tracks = slices.Insert(slices.Delete(p.Tracks, from, from+1), to, t)
		return nil
	})
}

func (s *Source) SavePlaylist(id string, on bool) error { return music.ErrUnsupported }
func (s *Source) FollowArtist(id string, on bool) error { return music.ErrUnsupported }
func (s *Source) SaveAlbum(id string, on bool) error    { return music.ErrUnsupported }
func (s *Source) SavedAlbums(offset int) (*music.AlbumList, error) {
	return nil, music.ErrUnsupported
}

func (s *Source) Shows() ([]music.Show, error) { return nil, music.ErrUnsupported }
func (s *Source) Show(id string, offset int) (*music.ShowPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) SubscribeShow(id string, on bool) error { return music.ErrUnsupported }

func (s *Source) Stations() ([]music.Station, error)           { return nil, music.ErrUnsupported }
func (s *Source) StationNext(id string) ([]music.Track, error) { return nil, music.ErrUnsupported }

func (s *Source) Comments(trackID string, offset int) (*music.CommentPage, error) {
	return nil, music.ErrUnsupported
}
func (s *Source) LikeComment(trackID, commentID string, on bool) error {
	return music.ErrUnsupported
}
func (s *Source) PostComment(trackID, text string) (*music.Comment, error) {
	return nil, music.ErrUnsupported
}

// lrcTime is how a line of LRC starts, which tells it from plain words.
var lrcTime = regexp.MustCompile(`\[\d+:\d{2}`)

// Lyrics answers a timed sidecar beside the file, then plain sidecar text,
// then what's in the tags if it's timed. QRC, enhanced LRC and TTML keep their
// own word timings instead of being flattened into an ordinary LRC string.
func (s *Source) Lyrics(id string) (*music.Lyrics, error) {
	return s.readLyrics(id, false)
}

func (s *Source) readLyrics(id string, reportReadErrors bool) (*music.Lyrics, error) {
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	base := strings.TrimSuffix(it.Path, filepath.Ext(it.Path))
	var plain *music.Lyrics
	seen := map[string]bool{}
	for _, ext := range []string{".lrc", ".LRC", ".qrc", ".QRC", ".ttml", ".TTML"} {
		b, err := os.ReadFile(base + ext)
		if err != nil {
			if reportReadErrors && !os.IsNotExist(err) {
				return nil, err
			}
			continue
		}
		name := filepath.Base(base) + ext
		// On a case-insensitive disk, song.lrc and song.LRC are one file;
		// reading it under both spellings would log the same reason twice.
		if seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		text := strings.TrimPrefix(string(b), "\xef\xbb\xbf")
		timed, meta, ok := lyrics.ParseTimedInfo(text)
		if ok {
			timed.Source = name
			return timed, nil
		}
		if strings.EqualFold(ext, ".ttml") {
			if parsed, why, yes := lyrics.ParseTTMLInfo(text); yes {
				parsed.Source = name
				return parsed, nil
			} else {
				meta = why
			}
		} else {
			// A sidecar that is not timed is still read as plain LRC, but
			// say why the timed parser passed it by.
			meta.Reason += "; reading it as plain LRC"
		}
		if meta.Reason != "" {
			log.Printf("local: %s: %s", name, meta.Reason)
		}
		if plain == nil {
			plain = &music.Lyrics{LRC: text, Source: name}
		}
	}
	if plain != nil {
		return plain, nil
	}
	f, err := os.Open(it.Path)
	if err != nil {
		if reportReadErrors {
			return nil, err
		}
		return &music.Lyrics{Reason: "the file could not be read"}, nil
	}
	defer f.Close()
	var size int64
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	if t := readTags(f, fileType(f, it.Path), size); lrcTime.MatchString(t.lyrics) {
		if timed, _, ok := lyrics.ParseTimedInfo(t.lyrics); ok {
			timed.Source = "Embedded tag"
			return timed, nil
		}
		return &music.Lyrics{LRC: t.lyrics, Source: "Embedded tag"}, nil
	}
	return &music.Lyrics{Reason: "no lyrics beside the file or in its tags"}, nil
}

// Stream answers the file itself. The quality asked for doesn't come into it.
func (s *Source) Stream(id, quality string) (*music.Stream, error) {
	it, ok := s.cat.Load().byID[id]
	if !ok {
		return nil, music.ErrUnavailable
	}
	f, err := os.Open(it.Path)
	if err != nil {
		return nil, music.ErrUnavailable
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, music.ErrUnavailable
	}
	st := &music.Stream{
		URL:     music.FileURL(it.Path),
		Type:    fileType(f, it.Path),
		Quality: "high",
		Size:    info.Size(),
		Gain:    it.Gain,
		Peak:    it.Peak,
	}
	switch st.Type {
	case "flac", "wav":
		st.Quality = "lossless"
	case "m4a":
		if t, ok := m4aTrack(f, info.Size()); ok && lossless(t) {
			st.Quality = "lossless"
		}
	}
	return st, nil
}

func (s *Source) RemotePlay(ids []string, start int, position int64) error {
	return music.ErrUnsupported
}
func (s *Source) RemotePause() error                       { return music.ErrUnsupported }
func (s *Source) RemoteResume() error                      { return music.ErrUnsupported }
func (s *Source) RemoteSeek(position int64) error          { return music.ErrUnsupported }
func (s *Source) RemoteVolume(percent int) error           { return music.ErrUnsupported }
func (s *Source) RemoteState() (*music.RemoteState, error) { return nil, music.ErrUnsupported }
func (s *Source) RemoteDevices() ([]music.Device, error)   { return nil, music.ErrUnsupported }
func (s *Source) RemoteUse(deviceID string) error          { return music.ErrUnsupported }

// library is what library.json keeps: the IDs of tracks that may be away for
// now, and back when their folder is.
type library struct {
	Folders   []string   `json:"folders,omitempty"`
	Likes     []string   `json:"likes,omitempty"` // newest first
	Playlists []playlist `json:"playlists,omitempty"`
	Recent    []string   `json:"recent,omitempty"` // last played first
}

type playlist struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Tracks []string `json:"tracks,omitempty"`
}

func (l *library) playlist(id string) *playlist {
	for i := range l.Playlists {
		if l.Playlists[i].ID == id {
			return &l.Playlists[i]
		}
	}
	return nil
}

func noPlaylist(id string) error { return fmt.Errorf("no playlist %q", id) }

func (s *Source) libraryPath() string { return filepath.Join(s.dir, "library.json") }

func (s *Source) changePlaylist(id string, fn func(*playlist) error) error {
	return s.change(func() error {
		p := s.lib.playlist(id)
		if p == nil {
			return noPlaylist(id)
		}
		return fn(p)
	}, true)
}

// change makes a change to the library and writes it out, then says so if
// told to. The write happens outside mu: what only reads isn't held up by the
// disk. Of changes made at once, the last one's write holds them all.
func (s *Source) change(fn func() error, notify bool) error {
	s.mu.Lock()
	if err := fn(); err != nil {
		s.mu.Unlock()
		return err
	}
	b, err := json.MarshalIndent(&s.lib, "", "  ")
	s.saves++
	seq := s.saves
	s.mu.Unlock()
	if err == nil {
		s.saveMu.Lock()
		if seq > s.saved {
			if err = writeAtomic(s.libraryPath(), b); err == nil {
				s.saved = seq
			}
		}
		s.saveMu.Unlock()
	}
	if notify {
		s.notify()
	}
	return err
}

// writeAtomic writes a file whole or not at all: to another name beside it,
// then over it.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone already, once renamed
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

var (
	_ music.Source   = (*Source)(nil)
	_ music.Recorder = (*Source)(nil)
)
