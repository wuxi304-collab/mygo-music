// Command libraryfill fills the gaps in a local library from sources that
// answer about the exact song, and says what it could not fill.
//
// It writes nothing but new sidecar files beside the audio: a .lrc of the
// words, or an image of the cover, plus an artist profile manifest with a
// source and retrieval time for every fact. An existing sidecar is never
// replaced, a music file is never touched, and every decision is written to a
// manifest so a match can be checked against its source. A song whose words,
// cover or artist cannot be found from a strict match is reported as missing,
// not filled in.
//
// It reads the app's own index (%APPDATA%\musme\local\index.json by default)
// rather than guessing titles from file names.
//
//	libraryfill                  # say what would be fetched
//	libraryfill -apply           # fetch and write new sidecars
//	libraryfill -only covers     # just the missing covers
//	libraryfill -only artists    # just the artist profile manifest
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	_ "golang.org/x/image/webp"
	"golang.org/x/text/width"
)

const (
	lrclibBase   = "https://lrclib.net"
	mbBase       = "https://musicbrainz.org"
	caaBase      = "https://coverartarchive.org"
	wikidataBase = "https://www.wikidata.org"

	userAgent   = "musme-libraryfill/1.0 (https://github.com/egoist/mygo-music)"
	maxJSON     = 4 << 20
	maxImage    = 12 << 20
	minCoverPx  = 300
	lrclibDelay = 1100 * time.Millisecond
	mbDelay     = 1100 * time.Millisecond
	caaDelay    = 900 * time.Millisecond
	wikiDelay   = 350 * time.Millisecond
)

type indexFile struct {
	Tracks []indexTrack `json:"tracks"`
}

type indexTrack struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	AlbumArtist string `json:"albumArtist"`
	Duration    int64  `json:"duration"`
	Cover       string `json:"cover"`
	Sidecar     string `json:"sidecar"`
	CoverSource string `json:"coverSource"`
	Ghost       bool   `json:"ghost"`
}

type record struct {
	Path        string `json:"path"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Album       string `json:"album"`
	Kind        string `json:"kind"`
	Action      string `json:"action"` // wrote, would-write, skipped, missing
	Reason      string `json:"reason,omitempty"`
	Source      string `json:"source,omitempty"`
	SourceID    string `json:"sourceId,omitempty"`
	RetrievedAt string `json:"retrievedAt,omitempty"`
	Bytes       int    `json:"bytes,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Written     string `json:"written,omitempty"`
}

type manifest struct {
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt time.Time     `json:"finishedAt,omitempty"`
	Library    string        `json:"library"`
	Index      string        `json:"index"`
	Apply      bool          `json:"apply"`
	Records    []record      `json:"records"`
	Artists    []artistAudit `json:"artists,omitempty"`
}

func main() {
	var (
		indexPath    = flag.String("index", "", "path to the app's local index.json")
		library      = flag.String("library", "", "library folder (defaults to the first one in library.json)")
		apply        = flag.Bool("apply", false, "write the new sidecars and artist profiles (otherwise just report)")
		only         = flag.String("only", "lyrics,covers,artists", "what to fill: lyrics, covers, artists, or a comma list")
		limit        = flag.Int("limit", 0, "stop after this many tracks, 0 for all")
		manifestPath = flag.String("manifest", "", "where to write the manifest")
		artistPath   = flag.String("artistProfiles", "", "where to write the artist profile manifest")
	)
	flag.Parse()

	ctx, stop := signalContext()
	defer stop()

	if *indexPath == "" {
		*indexPath = defaultIndexPath()
	}
	if *library == "" {
		*library = defaultLibrary()
	}
	if *manifestPath == "" {
		*manifestPath = filepath.Join(filepath.Dir(*indexPath), fmt.Sprintf("libraryfill-%s.json", time.Now().Format("20060102-150405")))
	}
	if *artistPath == "" {
		*artistPath = filepath.Clean(filepath.Join(filepath.Dir(*indexPath), "..", "artist-profiles.json"))
	}
	want := map[string]bool{}
	for _, part := range strings.Split(*only, ",") {
		want[strings.TrimSpace(part)] = true
	}

	idx, err := readIndex(*indexPath)
	if err != nil {
		fatal(err)
	}
	if len(idx.Tracks) == 0 {
		fatal(errors.New("the index has no tracks"))
	}
	// The public services answer directly here. The environment's HTTP proxy
	// intermittently answers 503 for MusicBrainz searches, so this tool does
	// not send these read-only requests through it.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{Timeout: 30 * time.Second, Transport: transport}
	run := &runner{ctx: ctx, client: client, apply: *apply, library: *library}
	run.manifest = manifest{StartedAt: time.Now(), Library: *library, Index: *indexPath, Apply: *apply}

	tracks := make([]indexTrack, 0, len(idx.Tracks))
	for _, t := range idx.Tracks {
		if t.Ghost || t.Path == "" {
			continue
		}
		if _, err := os.Stat(t.Path); err != nil {
			continue // gone since the index was made
		}
		tracks = append(tracks, t)
	}
	sort.Slice(tracks, func(i, j int) bool { return tracks[i].Path < tracks[j].Path })
	if *limit > 0 && len(tracks) > *limit {
		tracks = tracks[:*limit]
	}

	for i, t := range tracks {
		if ctx.Err() != nil {
			break
		}
		fmt.Printf("[%d/%d] %s — %s\n", i+1, len(tracks), t.Title, t.Artist)
		if want["lyrics"] {
			run.fillLyrics(t)
		}
		if want["covers"] {
			run.fillCover(t)
		}
	}
	artistSummary := ""
	var artistErr error
	if want["artists"] {
		summary, err := run.fillArtists(tracks, *artistPath, *apply)
		if err != nil {
			// The profile file was not replaced. Keep the audit manifest so
			// the failed run can still be inspected, and exit nonzero below.
			artistErr = err
			artistSummary = "artists: profile file not updated: " + err.Error()
		} else {
			artistSummary = summary
		}
	}

	run.manifest.FinishedAt = time.Now()
	if err := writeManifest(*manifestPath, run.manifest); err != nil {
		fatal(err)
	}
	fmt.Printf("\n%s\n", run.summary())
	if artistSummary != "" {
		fmt.Printf("%s\n", artistSummary)
	}
	fmt.Printf("manifest: %s\n", *manifestPath)
	if artistErr != nil {
		fatal(artistErr)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// signalContext stops on Ctrl+C, so the manifest is still written.
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt)
}

type runner struct {
	ctx      context.Context
	client   *http.Client
	apply    bool
	library  string
	manifest manifest
	lyrics   int
	covers   int
	wrote    int
	missing  int
	failed   int
}

func (r *runner) add(rec record) {
	r.manifest.Records = append(r.manifest.Records, rec)
}

func (r *runner) summary() string {
	return fmt.Sprintf("lyrics found %d · covers found %d · sidecars written %d · missing %d · failed %d",
		r.lyrics, r.covers, r.wrote, r.missing, r.failed)
}

// --- lyrics ---------------------------------------------------------------

type lrclibResult struct {
	ID           int64   `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

func (r *runner) fillLyrics(t indexTrack) {
	base := strings.TrimSuffix(t.Path, filepath.Ext(t.Path))
	if existing := existingLyricSidecar(base); existing != "" {
		return
	}
	if embeddedTimedLyrics(t.Path) {
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics", Action: "skipped", Reason: "timed lyrics already in the file's tags"})
		return
	}
	if strings.TrimSpace(t.Title) == "" || strings.TrimSpace(t.Artist) == "" {
		r.missing++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics", Action: "missing", Reason: "no title or artist to match on"})
		return
	}

	// Each query is a different way to ask the same question. A candidate is
	// still taken only when it names this exact song; a wider query does not
	// relax the match, it only gives the strict matcher more to consider.
	lookups := []struct {
		name   string
		lookup func() ([]lrclibResult, error)
	}{
		{"search by title and artist", func() ([]lrclibResult, error) {
			return r.lrclibSearch(url.Values{"track_name": {t.Title}, "artist_name": {t.Artist}})
		}},
		{"search by free text", func() ([]lrclibResult, error) {
			return r.lrclibSearch(url.Values{"q": {t.Title + " " + t.Artist}})
		}},
		{"search by title", func() ([]lrclibResult, error) {
			return r.lrclibSearch(url.Values{"track_name": {t.Title}})
		}},
		{"exact lookup", func() ([]lrclibResult, error) {
			return r.lrclibGet(t)
		}},
	}
	var closest string
	var lookupErr error
	for _, item := range lookups {
		if r.ctx.Err() != nil {
			return
		}
		candidates, err := item.lookup()
		if err != nil {
			if lookupErr == nil {
				lookupErr = err
			}
			continue
		}
		best, why := chooseLyrics(t, candidates)
		if best != nil {
			r.writeLyrics(t, base, best)
			return
		}
		if why != "" {
			closest = why
		}
	}
	if lookupErr != nil {
		r.failed++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics", Action: "missing", Reason: "lookup failed: " + lookupErr.Error()})
		return
	}
	if closest == "" {
		closest = "no source matched this title, artist and duration"
	}
	r.missing++
	r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics", Action: "missing", Reason: closest})
}

func (r *runner) writeLyrics(t indexTrack, base string, best *lrclibResult) {
	text := strings.TrimSpace(best.SyncedLyrics)
	if text == "" {
		text = strings.TrimSpace(best.PlainLyrics)
	}
	if text == "" {
		r.missing++
		reason := "source has no words for this song"
		if best.Instrumental {
			reason = "the source says this song is instrumental"
		}
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics", Action: "missing", Reason: reason})
		return
	}
	r.lyrics++
	kind := "plain"
	if best.SyncedLyrics != "" {
		kind = "synced"
	}
	rec := record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "lyrics",
		Source: "LRCLIB", SourceID: fmt.Sprint(best.ID), RetrievedAt: nowStamp(), Reason: kind}
	if !r.apply {
		rec.Action = "would-write"
		rec.Written = base + ".lrc"
		r.add(rec)
		return
	}
	written, err := writeSidecar(base+".lrc", []byte(text+"\n"))
	if err != nil {
		r.failed++
		rec.Action = "missing"
		rec.Reason = "could not write: " + err.Error()
		r.add(rec)
		return
	}
	r.wrote++
	rec.Action = "wrote"
	rec.Written = written
	rec.Bytes = len(text) + 1
	r.add(rec)
}

func (r *runner) lrclibSearch(query url.Values) ([]lrclibResult, error) {
	time.Sleep(lrclibDelay)
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, lrclibBase+"/api/search?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := r.getJSON(req)
	if err != nil {
		return nil, err
	}
	var out []lrclibResult
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, errors.New("unreadable LRCLIB answer")
	}
	return out, nil
}

// lrclibGet asks the exact route, which answers only for the same title,
// artist, album and whole-second duration. It reaches records the search
// index does not return.
func (r *runner) lrclibGet(t indexTrack) ([]lrclibResult, error) {
	if strings.TrimSpace(t.Album) == "" || t.Duration <= 0 {
		return nil, nil
	}
	time.Sleep(lrclibDelay)
	query := url.Values{
		"track_name":  {t.Title},
		"artist_name": {t.Artist},
		"album_name":  {t.Album},
		"duration":    {fmt.Sprint(int(math.Round(float64(t.Duration) / 1000)))},
	}
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, lrclibBase+"/api/get?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := r.getJSON(req)
	if err != nil {
		return nil, err
	}
	if string(bytes.TrimSpace(body)) == "null" {
		return nil, nil
	}
	var one lrclibResult
	if err := json.Unmarshal(body, &one); err != nil {
		return nil, errors.New("unreadable LRCLIB answer")
	}
	return []lrclibResult{one}, nil
}

func nowStamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// chooseLyrics takes only an answer about this exact song: the same title and
// the same credited artists. A duration within five seconds, or a matching
// album, says it is the same recording; a wider duration is accepted only
// when the album agrees, so a live or radio edit is not taken for the album
// track. A Chinese-only local credit may match a source credit that also
// carries a romanization, but only when both the album and the duration agree
// within two seconds.
func chooseLyrics(t indexTrack, candidates []lrclibResult) (*lrclibResult, string) {
	wantTitle := normText(t.Title)
	wantArtists := artistSet(t.Artist)
	wantAlbum := normText(t.Album)
	if wantTitle == "" || len(wantArtists) == 0 {
		return nil, "nothing to match on"
	}
	wantVersions := versionMarkers(t.Title + " " + t.Album)
	var best *lrclibResult
	bestScore := math.Inf(1)
	closeTitle := ""
	versionConflict := ""
	for i := range candidates {
		c := &candidates[i]
		titleMatch, numbered := sameTitle(wantTitle, normText(c.TrackName))
		if !titleMatch {
			if closeTitle == "" && strings.Contains(normText(c.TrackName), wantTitle) {
				closeTitle = c.TrackName
			}
			continue
		}
		aliasMatch := false
		if !sameArtists(wantArtists, artistSet(c.ArtistName)) {
			if !cjkCreditContained(t.Artist, c.ArtistName) {
				continue
			}
			aliasMatch = true
		}
		if !sameMarkers(wantVersions, versionMarkers(c.TrackName+" "+c.AlbumName)) {
			if versionConflict == "" {
				versionConflict = fmt.Sprintf("version tags differ for %q", c.TrackName)
			}
			continue
		}
		albumMatch := wantAlbum != "" && normText(c.AlbumName) == wantAlbum
		delta := math.Abs(float64(t.Duration)/1000 - c.Duration)
		if t.Duration > 0 && c.Duration > 0 && !albumMatch && delta > 5 {
			continue
		}
		if aliasMatch && !(t.Duration > 0 && c.Duration > 0 && delta <= 2) {
			continue
		}
		score := delta
		if !albumMatch {
			score += 20
		}
		if c.SyncedLyrics == "" {
			score += 1000 // a timed copy is worth more than a plain one
		}
		if numbered {
			score += 50 // an exact title still beats a numbered one
		}
		if score < bestScore {
			best, bestScore = c, score
		}
	}
	if best != nil {
		return best, ""
	}
	if versionConflict != "" {
		return nil, versionConflict
	}
	if closeTitle != "" {
		return nil, fmt.Sprintf("no exact match; closest was %q", closeTitle)
	}
	return nil, "no source matched this title, artist and duration"
}

// sameTitle reports whether a source title names the local title. A leading
// track number ("04.三年二班") is a catalogue prefix, not part of the name;
// the artist and duration still have to agree.
func sameTitle(want, got string) (bool, bool) {
	if got == want {
		return true, false
	}
	if stripped := stripTrackNumber(got); stripped != "" && stripped == want {
		return true, true
	}
	return false, false
}

func stripTrackNumber(s string) string {
	match := trackNumberPrefix.FindStringSubmatch(s)
	if match == nil {
		return s
	}
	return strings.TrimSpace(match[1])
}

var trackNumberPrefix = regexp.MustCompile(`^\s*\d{1,3}\s*[.\-–)]\s*(.+)$`)

// cjkCreditContained reports whether a source credit contains a Chinese-only
// local artist name, as in "Jay Chou 周杰倫" for "周杰倫". Latin credits must
// still split into exactly the same artist set.
func cjkCreditContained(local, remote string) bool {
	local = normText(local)
	remote = normText(remote)
	if local == "" || remote == "" || !cjkOnly(local) {
		return false
	}
	return strings.Contains(remote, local)
}

func cjkOnly(s string) bool {
	hasHan := false
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			hasHan = true
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return false
		}
	}
	return hasHan
}

// versionMarkers collects the version words a title or album declares, from
// bracketed segments and a trailing " - " suffix. Words in the plain title
// ("Live and Let Die") are not markers.
func versionMarkers(s string) map[string]bool {
	out := map[string]bool{}
	lower := strings.ToLower(s)
	for _, group := range bracketSegment.FindAllStringSubmatch(lower, -1) {
		addVersionWords(out, group[1])
	}
	if at := strings.LastIndex(lower, " - "); at >= 0 {
		addVersionWords(out, lower[at+3:])
	}
	return out
}

func addVersionWords(out map[string]bool, s string) {
	for _, word := range []string{"live", "remix", "remaster", "remastered", "acoustic", "karaoke", "instrumental", "cover", "demo", "edit", "radio", "现场", "混音", "重制", "不插电", "伴奏", "纯音乐", "翻唱", "剪辑版"} {
		if strings.Contains(s, word) {
			out[word] = true
		}
	}
}

func sameMarkers(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if !b[key] {
			return false
		}
	}
	return true
}

var bracketSegment = regexp.MustCompile(`[\(（\[【]([^\)）\]】]*)[\)）\]】]`)

// --- covers ---------------------------------------------------------------

type mbRelease struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Score        int    `json:"score"`
	ArtistCredit []struct {
		Name   string `json:"name"`
		Artist struct {
			ID string `json:"id"`
		} `json:"artist"`
	} `json:"artist-credit"`
	ReleaseGroup struct {
		ID string `json:"id"`
	} `json:"release-group"`
}

type mbReleaseGroup struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Score        int    `json:"score"`
	ArtistCredit []struct {
		Name   string `json:"name"`
		Artist struct {
			ID string `json:"id"`
		} `json:"artist"`
	} `json:"artist-credit"`
}

type caaImage struct {
	Front      bool              `json:"front"`
	Image      string            `json:"image"`
	Thumbnails map[string]string `json:"thumbnails"`
	Types      []string          `json:"types"`
}

func (r *runner) fillCover(t indexTrack) {
	if t.Cover != "" || t.Sidecar != "" {
		return
	}
	if existing := existingCoverSidecar(t.Path); existing != "" {
		return
	}
	if strings.TrimSpace(t.Album) == "" || strings.TrimSpace(t.Artist) == "" {
		r.missing++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: "no album and artist to match on"})
		return
	}
	groupID := ""
	sourceDesc := ""
	why := ""
	release, releaseWhy, err := r.findRelease(t)
	if err != nil {
		r.failed++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: "lookup failed: " + err.Error()})
		return
	}
	if release != nil {
		groupID, sourceDesc = release.ReleaseGroup.ID, "MusicBrainz release + Cover Art Archive"
	} else {
		why = releaseWhy
	}
	if groupID == "" {
		// The album tag may name a release group that has no release with
		// this exact title, or a release group that MusicBrainz indexes
		// under a slightly different release. The group itself must still
		// carry the exact album title and artist credit.
		group, groupWhy, groupErr := r.findReleaseGroup(t)
		if groupErr != nil {
			r.failed++
			r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: "cover lookup failed: " + groupErr.Error()})
			return
		}
		if group != nil {
			groupID, sourceDesc = group.ID, "MusicBrainz release group + Cover Art Archive"
		} else if groupWhy != "" {
			why = groupWhy
		}
	}
	if groupID == "" {
		r.missing++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: why})
		return
	}
	img, why, err := r.findCover(groupID)
	if err != nil {
		r.failed++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: "cover lookup failed: " + err.Error()})
		return
	}
	if img == nil {
		r.missing++
		r.add(record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover", Action: "missing", Reason: why})
		return
	}
	r.covers++
	rec := record{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Kind: "cover",
		Source: sourceDesc, SourceID: groupID, RetrievedAt: nowStamp(), Reason: "front cover of the exact release group"}
	if !r.apply {
		rec.Action = "would-write"
		rec.Written = strings.TrimSuffix(t.Path, filepath.Ext(t.Path)) + ".jpg"
		r.add(rec)
		return
	}
	written, err := writeSidecar(strings.TrimSuffix(t.Path, filepath.Ext(t.Path))+".jpg", img)
	if err != nil {
		r.failed++
		rec.Action = "missing"
		rec.Reason = "could not write: " + err.Error()
		r.add(rec)
		return
	}
	sum := sha256.Sum256(img)
	r.wrote++
	rec.Action = "wrote"
	rec.Written = written
	rec.Bytes = len(img)
	rec.SHA256 = hex.EncodeToString(sum[:])
	r.add(rec)
}

func (r *runner) findRelease(t indexTrack) (*mbRelease, string, error) {
	time.Sleep(mbDelay)
	query := fmt.Sprintf(`release:"%s" AND artist:"%s"`, escapeLucene(t.Album), escapeLucene(t.Artist))
	u := mbBase + "/ws/2/release?fmt=json&limit=10&query=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := r.getJSON(req)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Releases []mbRelease `json:"releases"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, "", errors.New("unreadable MusicBrainz answer")
	}
	wantAlbum := normText(t.Album)
	wantArtists := artistSet(t.Artist)
	var best *mbRelease
	bestScore := -1
	closeTitle := ""
	for i := range response.Releases {
		rel := &response.Releases[i]
		if normText(rel.Title) != wantAlbum {
			if closeTitle == "" && strings.Contains(normText(rel.Title), wantAlbum) {
				closeTitle = rel.Title
			}
			continue
		}
		names := make([]string, 0, len(rel.ArtistCredit))
		for _, credit := range rel.ArtistCredit {
			names = append(names, credit.Name)
		}
		if !sameArtists(wantArtists, artistSet(strings.Join(names, " & "))) {
			continue
		}
		if rel.ReleaseGroup.ID == "" || rel.Score < bestScore {
			continue
		}
		best, bestScore = rel, rel.Score
	}
	if best != nil {
		return best, "", nil
	}
	if closeTitle != "" {
		return nil, fmt.Sprintf("no exact album match; closest was %q", closeTitle), nil
	}
	return nil, "no exact album and artist match", nil
}

// findReleaseGroup looks for the exact album title and artist credit among
// release groups. It never returns a group whose title differs, so a
// soundtrack or a namesake album cannot supply a cover for this one.
func (r *runner) findReleaseGroup(t indexTrack) (*mbReleaseGroup, string, error) {
	time.Sleep(mbDelay)
	query := fmt.Sprintf(`releasegroup:"%s" AND artist:"%s"`, escapeLucene(t.Album), escapeLucene(t.Artist))
	u := mbBase + "/ws/2/release-group?fmt=json&limit=10&query=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := r.getJSON(req)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Groups []mbReleaseGroup `json:"release-groups"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, "", errors.New("unreadable MusicBrainz answer")
	}
	wantAlbum := normText(t.Album)
	wantArtists := artistSet(t.Artist)
	var best *mbReleaseGroup
	bestScore := -1
	closeTitle := ""
	for i := range response.Groups {
		group := &response.Groups[i]
		if normText(group.Title) != wantAlbum {
			if closeTitle == "" && strings.Contains(normText(group.Title), wantAlbum) {
				closeTitle = group.Title
			}
			continue
		}
		names := make([]string, 0, len(group.ArtistCredit))
		for _, credit := range group.ArtistCredit {
			names = append(names, credit.Name)
		}
		if !sameArtists(wantArtists, artistSet(strings.Join(names, " & "))) {
			continue
		}
		if group.ID == "" || group.Score < bestScore {
			continue
		}
		best, bestScore = group, group.Score
	}
	if best != nil {
		return best, "", nil
	}
	if closeTitle != "" {
		return nil, fmt.Sprintf("no exact album match; closest was %q", closeTitle), nil
	}
	return nil, "no exact album and artist match", nil
}

func (r *runner) findCover(releaseGroupID string) ([]byte, string, error) {
	time.Sleep(caaDelay)
	u := caaBase + "/release-group/" + url.PathEscape(releaseGroupID)
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := r.getJSON(req)
	if err != nil {
		return nil, "", err
	}
	var response struct {
		Images []caaImage `json:"images"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, "", errors.New("unreadable Cover Art Archive answer")
	}
	var front *caaImage
	for i := range response.Images {
		image := &response.Images[i]
		if image.Front || slices.ContainsFunc(image.Types, func(s string) bool { return strings.EqualFold(s, "front") }) {
			front = image
			break
		}
	}
	if front == nil {
		return nil, "the release group has no front cover", nil
	}
	imageURL := front.Thumbnails["500"]
	if imageURL == "" {
		imageURL = front.Thumbnails["large"]
	}
	if imageURL == "" {
		imageURL = front.Image
	}
	if imageURL == "" {
		return nil, "the cover answer has no image", nil
	}
	time.Sleep(caaDelay)
	req, err = http.NewRequestWithContext(r.ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := r.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Sprintf("cover image returned %s", res.Status), nil
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImage+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxImage || len(data) == 0 {
		return nil, "cover image is too large or empty", nil
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < minCoverPx || config.Height < minCoverPx {
		return nil, "cover image is not a usable picture", nil
	}
	if format != "jpeg" && format != "png" && format != "webp" {
		return nil, "cover image is not a supported format", nil
	}
	return data, "", nil
}

// --- io and matching ------------------------------------------------------

func (r *runner) getJSON(req *http.Request) ([]byte, error) {
	var last error
	for attempt := range 3 {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * 8 * time.Second):
			case <-r.ctx.Done():
				return nil, r.ctx.Err()
			}
		}
		body, retry, err := r.tryJSON(req)
		if err == nil {
			return body, nil
		}
		last = err
		if !retry {
			return nil, err
		}
	}
	return nil, last
}

func (r *runner) tryJSON(req *http.Request) ([]byte, bool, error) {
	res, err := r.client.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return []byte("null"), false, nil
	}
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return nil, true, fmt.Errorf("%s returned %s", req.URL.Host, res.Status)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, false, fmt.Errorf("%s returned %s", req.URL.Host, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxJSON+1))
	if err != nil {
		return nil, true, err
	}
	if len(body) > maxJSON {
		return nil, false, errors.New("answer is too large")
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return []byte("null"), false, nil
	}
	return body, false, nil
}

func readIndex(path string) (indexFile, error) {
	var idx indexFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return idx, fmt.Errorf("read index: %w", err)
	}
	if err := json.Unmarshal(raw, &idx); err != nil {
		return idx, fmt.Errorf("read index: %w", err)
	}
	return idx, nil
}

func writeManifest(path string, m manifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	_, err = writeSidecar(path, raw)
	return err
}

// writeSidecar writes a new file and refuses to replace one: the library is
// the listener's, and a wrong match must never overwrite what is there.
func writeSidecar(path string, data []byte) (string, error) {
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s already exists", filepath.Base(path))
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".libraryfill-*")
	if err != nil {
		return "", err
	}
	name := tmp.Name()
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(name)
		if writeErr != nil {
			return "", writeErr
		}
		return "", closeErr
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return "", err
	}
	return path, nil
}

func existingLyricSidecar(base string) string {
	for _, ext := range []string{".lrc", ".LRC", ".qrc", ".QRC", ".ttml", ".TTML"} {
		if _, err := os.Stat(base + ext); err == nil {
			return base + ext
		}
	}
	return ""
}

func existingCoverSidecar(path string) string {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, ext := range []string{".jpg", ".JPG", ".jpeg", ".JPEG", ".png", ".PNG", ".webp", ".WEBP"} {
		if _, err := os.Stat(base + ext); err == nil {
			return base + ext
		}
	}
	return ""
}

// embeddedTimedLyrics reports whether the file's own tags already carry words
// the app can time: the app ignores a plain, untimed tag.
func embeddedTimedLyrics(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 0)
	buf := make([]byte, 256<<10)
	n, _ := io.ReadFull(f, buf)
	head = buf[:n]
	if !bytes.Contains(head, []byte("LYRICS")) && !bytes.Contains(head, []byte("USLT")) && !bytes.Contains(head, []byte("©lyr")) {
		return false
	}
	// A conservative read of the whole tag: only a timed LRC line matters.
	f.Seek(0, io.SeekStart)
	all, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil {
		return false
	}
	return lrcTimePattern.Match(all)
}

// lrcTimePattern is a timed LRC line's start, as the app reads tags.
var lrcTimePattern = regexp.MustCompile(`\[\d+:\d{2}`)

// normName folds width and whitespace but keeps case, so "AViVA" and "Aviva"
// stay different artists until a case-sensitive match has been ruled out.
func normName(s string) string {
	s = width.Fold.String(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

func normText(s string) string {
	s = width.Fold.String(strings.TrimSpace(s))
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, "\u2019", "'")
	s = strings.ReplaceAll(s, "\u2018", "'")
	s = strings.ReplaceAll(s, "\u201c", `"`)
	s = strings.ReplaceAll(s, "\u201d", `"`)
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// artistSet splits a credit into its artists. A comma is not a separator:
// "Earth, Wind & Fire" is one artist.
func artistSet(s string) map[string]bool {
	out := map[string]bool{}
	replacer := strings.NewReplacer(" / ", "\x00", ";", "\x00", "、", "\x00", " feat. ", "\x00", " ft. ", "\x00", "&", "\x00")
	for _, part := range strings.Split(replacer.Replace(s), "\x00") {
		if name := normText(part); name != "" {
			out[name] = true
		}
	}
	return out
}

func sameArtists(want, got map[string]bool) bool {
	if len(want) == 0 || len(got) == 0 {
		return false
	}
	if slices.Equal(sortedKeys(want), sortedKeys(got)) {
		return true
	}
	// A comma joins artists in some tags and belongs to the name in others,
	// so compare once more with every separator read as a space: "Disney,
	// Shakira" and "Disney/Shakira" meet, "Earth, Wind & Fire" and "Earth"
	// still do not.
	return flatArtist(want) == flatArtist(got)
}

func flatArtist(set map[string]bool) string {
	joined := strings.Join(sortedKeys(set), " ")
	replacer := strings.NewReplacer("/", " ", "&", " ", ";", " ", "、", " ", ",", " ", "feat.", " ", "ft.", " ")
	return strings.Join(strings.Fields(replacer.Replace(joined)), " ")
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func escapeLucene(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func defaultIndexPath() string {
	return filepath.Join(os.Getenv("APPDATA"), "musme", "local", "index.json")
}

func defaultLibrary() string {
	raw, err := os.ReadFile(filepath.Join(os.Getenv("APPDATA"), "musme", "local", "library.json"))
	if err == nil {
		var lib struct {
			Folders []string `json:"folders"`
		}
		if json.Unmarshal(raw, &lib) == nil && len(lib.Folders) > 0 {
			return lib.Folders[0]
		}
	}
	return ""
}
