package app

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/local"
	"musme/internal/music"
)

// Cinema is the Stage's ordered set of native views. The first three keep the
// lyric renderers and style IDs they already had; the others use the player's
// real cover, indexed archive or queue. Wall remains a separate Now Playing
// pane, rather than another name for Queue Wall.
type cinemaMode struct {
	id, label string
	lookahead time.Duration
	kind      cinemaModeKind
}

type cinemaModeKind uint8

const (
	cinemaLyrics cinemaModeKind = iota
	cinemaCover
	cinemaPortrait
	cinemaAlbum
	cinemaQueue
	cinemaMinimal
)

const (
	cinemaFlowID     = ""
	cinemaStepsID    = "partita"
	cinemaTiltID     = "tilt"
	cinemaCoverID    = "cover"
	cinemaPortraitID = "artist-portrait"
	cinemaAlbumID    = "album-archive"
	cinemaQueueID    = "queue-wall"
	cinemaMinimalID  = "minimal"
)

// cinemaModes is the one registry for selection, persistence, scheduling and
// rendering. Labels are catalog keys; translate them where they are shown.
var cinemaModes = []cinemaMode{
	{id: cinemaFlowID, label: N("Flow"), lookahead: 80 * time.Millisecond, kind: cinemaLyrics},
	{id: cinemaStepsID, label: N("Steps"), lookahead: 80 * time.Millisecond, kind: cinemaLyrics},
	{id: cinemaTiltID, label: N("Tilt"), lookahead: 250 * time.Millisecond, kind: cinemaLyrics},
	{id: cinemaCoverID, label: N("Cover Focus"), kind: cinemaCover},
	{id: cinemaPortraitID, label: N("Artist Portrait"), kind: cinemaPortrait},
	{id: cinemaAlbumID, label: N("Album Archive"), kind: cinemaAlbum},
	{id: cinemaQueueID, label: N("Queue Wall"), kind: cinemaQueue},
	{id: cinemaMinimalID, label: N("Minimal"), kind: cinemaMinimal},
}

// stageMinimal reports whether Now Playing shows in its display mode, which
// keeps the song and a quiet progress line and stops decorative motion.
func (a *app) stageMinimal() bool {
	return a.nowPlaying && selectedCinemaMode(a.settings.StageStyle).kind == cinemaMinimal
}

// stageStyles is kept for the Stage's existing callers. It is an alias of the
// registry, not a second list that can drift from Cinema's order.
var stageStyles = cinemaModes

// Now Playing always sits on graphite, independent of the main window's light
// or dark palette. Copper remains the selection and playback accent.
var cinemaCopper = ui.Hex("#D5A072")

func selectedCinemaMode(id string) cinemaMode {
	for _, mode := range cinemaModes {
		if mode.id == id {
			return mode
		}
	}
	return cinemaModes[0]
}

// Cinema setting writes are serialized off the UI thread. A newer snapshot
// supersedes an older one, so rapid mode changes cannot persist out of order.
var cinemaSettingsSaves struct {
	sync.Mutex // guards only in-memory revisions; never held during file I/O
	writeMu    sync.Mutex
	latest     map[string]uint64
	wg         sync.WaitGroup
}

func saveCinemaSettings(s settings) {
	if s.path == "" {
		return
	}
	// A settings value has collection fields. Detach them before a worker
	// marshals the snapshot so later UI changes cannot race with the write.
	s.DisabledPlugins = slices.Clone(s.DisabledPlugins)
	s.PluginUpdates = maps.Clone(s.PluginUpdates)
	s.SearchHistory = slices.Clone(s.SearchHistory)
	cinemaSettingsSaves.Lock()
	if cinemaSettingsSaves.latest == nil {
		cinemaSettingsSaves.latest = make(map[string]uint64)
	}
	cinemaSettingsSaves.latest[s.path]++
	revision := cinemaSettingsSaves.latest[s.path]
	cinemaSettingsSaves.wg.Add(1)
	cinemaSettingsSaves.Unlock()
	go func() {
		defer cinemaSettingsSaves.wg.Done()
		cinemaSettingsSaves.writeMu.Lock()
		defer cinemaSettingsSaves.writeMu.Unlock()
		cinemaSettingsSaves.Lock()
		current := cinemaSettingsSaves.latest[s.path] == revision
		cinemaSettingsSaves.Unlock()
		if current {
			_ = s.save()
		}
	}()
}

func (a *app) chooseCinemaMode(id string) {
	if selectedCinemaMode(id).id != id {
		return
	}
	if a.settings.StageStyle == id {
		return
	}
	a.settings.StageStyle = id
	saveCinemaSettings(a.settings)
}

// stagePane reuses the original Stage unchanged for Flow, Steps and Tilt. The
// other Cinema modes keep the same Stage selector and playback bar, but fill
// the view with their own real content.
func (a *app) stagePane(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32, pointerIn bool) {
	if selectedCinemaMode(a.settings.StageStyle).kind == cinemaLyrics {
		a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() {
			a.paneTabs(c)
			a.stageStyleButton(c)
			a.lyricToolsButton(c)
			a.desktopLyricsToggle(c, white)
			a.lyricWorkbenchButton(c)
		})
		a.stage(c, tr, accent)
		a.stageBar(c, tr, art, accent)
		return
	}
	mode := selectedCinemaMode(a.settings.StageStyle)
	root := ui.Column(c.Key("cinema-" + mode.id)).Absolute().Top(0).Left(0).Right(0).Bottom(0)
	root.Children(func() {
		pad := float32(npCoverTop)
		if mode.kind == cinemaMinimal {
			pad = 24
		}
		body := ui.Column(c.Key("body")).Grow(1).Basis(0).MinHeight(0).Padding(pad, 48, 0, 48)
		a.npRise(body, 1)
		body.Children(func() {
			switch mode.kind {
			case cinemaCover:
				a.coverFocus(c, tr, art, accent, w, h)
			case cinemaPortrait:
				a.artistPortrait(c, tr)
			case cinemaAlbum:
				a.albumArchive(c, tr)
			case cinemaQueue:
				a.queueWall(c, accent)
			case cinemaMinimal:
				a.minimalStage(c, tr, art, accent, w, h)
			}
		})
		if mode.kind != cinemaMinimal {
			a.stageBar(c, tr, art, accent)
		}
	})
	// The tabs stay in the same place as every other Now Playing pane. Art and
	// archive content below them never takes the pointer or playback priority.
	a.npRise(reveal(npTabsRow(c, w), pointerIn), 0).Children(func() {
		a.paneTabs(c)
		a.stageStyleButton(c)
	})
}

// minimalStage is the display mode: the song, its cover and a quiet progress
// line, with no transport to press. Space and Escape still work, and the tabs
// and stage selector come back under the pointer.
func (a *app) minimalStage(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32) {
	pl := a.pl
	a.tickTimes(c)
	size := min(240, max(150, min(w, h)*0.28))
	ui.Column(c.Key("minimal-stage")).HeightPercent(100).Grow(1).Basis(0).Center().Gap(16).Children(func() {
		cover := ui.Box(c).Size(size, size).Shrink(0).Radius(12).Shadow(0, 24, 56, -18, ui.RGBA(0, 0, 0, 0.55))
		bmp := bitmap(art)
		in := artIn(cover, bmp)
		if in < 1 {
			cover.Background(ui.Hex("#292A2C"))
		}
		cover.Children(func() { artImage(c, bmp, 12, in) })
		ui.Column(c).MaxWidth(min(w*0.7, 420)).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, tr.Name).FontSize(17).FontWeight(600).SingleLine().TextAlign(ui.Center)
			a.artistLinks(c, tr, white.Alpha(0.5), white.Alpha(0.8)).FontSize(12.5).SingleLine().TextAlign(ui.Center)
		})
	})
	frac := float32(0)
	if dur := pl.Duration(); dur > 0 {
		frac = clamp01(float32(pl.Position().Seconds() / dur.Seconds()))
	}
	ui.Row(c.Key("minimal-progress")).Absolute().Left(w * 0.2).Right(w * 0.2).Bottom(28).Height(2).PassThrough().Children(func() {
		ui.Box(c).Height(2).WidthPercent(frac * 100).Radius(1).Background(accent.Alpha(0.9))
		ui.Box(c).Height(2).Grow(1).Radius(1).Background(white.Alpha(0.14))
	})
}

func (a *app) coverFocus(c *ui.Context, tr *music.Track, art *artwork, accent ui.Color, w, h float32) {
	pl := a.pl
	ui.Row(c.Key("cover-focus")).HeightPercent(100).Grow(1).Basis(0).MinHeight(0).Gap(48).AlignItems(ui.Center).Children(func() {
		size := min(460, w-284, h-220)
		size = max(180, size)
		cover := ui.Box(c.Key("cover")).Size(size, size).Shrink(0).Radius(16).Shadow(0, 28, 64, -16, ui.RGBA(0, 0, 0, 0.55))
		in := artIn(cover, bitmap(art))
		if in < 1 {
			cover.Background(ui.Hex("#292A2C"))
		}
		cover.Children(func() { artImage(c, bitmap(art), 16, in) })
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).MaxWidth(520).Gap(12).Children(func() {
			ui.Text(c, T("Cover Focus")).FontSize(12).FontWeight(700).TextColor(accent).LetterSpacing(0.7)
			ui.Text(c, tr.Name).FontSize(38).FontWeight(800).LetterSpacing(-0.8).MaxLines(3).LineHeight(1.12)
			a.artistLinks(c, tr, white.Alpha(0.62), white, true).FontSize(16).SingleLine()
			levels := ui.Box(c.Key("levels")).Height(42).Margin(18, 0, 8, 0)
			st := *ui.Local(levels, "levels", func() *barState { return new(barState) })
			still := a.reducedMotion(c)
			levels.Draw(func(p *ui.Painter, r ui.Rect) {
				a.drawCinemaLevels(p, r, st, accent, 28, still)
			})
			ui.Text(c, clock(pl.Position())+" / "+clock(pl.Duration())).FontSize(12).FontFeatures("tnum").TextColor(white.Alpha(0.45))
		})
	})
}

// cinemaLevels draws the player's measured PCM bands. Decorative movement stops
// with Low Power, reduced motion, a hidden window or paused/non-live output.
func (a *app) drawCinemaLevels(p *ui.Painter, r ui.Rect, st *barState, color ui.Color, n int, still bool) {
	lv, live := a.pl.Levels()
	moving := live && !still
	st.step(p.Now(), lv, moving)
	drawBars(p, r, st, n, color, 2)
	if moving && a.pl.Playing() {
		p.After(time.Second / 30)
	}
}

// VerifiedArtistPortrait is one image whose provider has verified both its
// source/artist identity and its subject. Credit is shown when supplied.
// Artist.ImageURL is deliberately not part of this contract: it may be an
// album cover and cannot prove that a picture depicts the artist.
type VerifiedArtistPortrait struct {
	Source   string
	ArtistID string
	URL      string
	Credit   string
}

// VerifiedArtistPortraitPool is an injectable, already-verified image pool.
// Portraits is called on the UI thread and must only read memory. Providers
// that discover or download images must do that in their own worker and publish
// a verified snapshot here; the view never performs image discovery or I/O.
type VerifiedArtistPortraitPool interface {
	Portraits(source, artistID string) []VerifiedArtistPortrait
}

type portraitProviderHolder struct {
	pool VerifiedArtistPortraitPool
}

var portraitProvider atomic.Pointer[portraitProviderHolder]

// SetVerifiedPortraitProvider supplies the application's verified portrait
// pool, or nil to keep Artist Portrait unavailable. It is configured before the
// window is shown; snapshots may subsequently be published atomically by the
// provider implementation.
func SetVerifiedPortraitProvider(pool VerifiedArtistPortraitPool) {
	if pool == nil {
		portraitProvider.Store(nil)
		return
	}
	portraitProvider.Store(&portraitProviderHolder{pool: pool})
}

// verifiedPortraits returns every distinct portrait the provider holds for
// the exact artist, in the provider's order.
func verifiedPortraits(source, artistID string) []VerifiedArtistPortrait {
	if source == "" || artistID == "" {
		return nil
	}
	p := portraitProvider.Load()
	if p == nil || p.pool == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []VerifiedArtistPortrait
	for _, portrait := range p.pool.Portraits(source, artistID) {
		if portrait.Source != source || portrait.ArtistID != artistID || portrait.URL == "" || seen[portrait.URL] {
			continue
		}
		seen[portrait.URL] = true
		out = append(out, portrait)
	}
	return out
}

// portraitsForTrack is every verified photo of the track's artist, from the
// cached gallery first and the provider after, with duplicates dropped: the
// pool that the rotation shows, in order.
func (a *app) portraitsForTrack(tr *music.Track) []VerifiedArtistPortrait {
	id, _, ok := currentArtistIdentity(tr)
	if !ok {
		return nil
	}
	var out []VerifiedArtistPortrait
	seen := make(map[string]bool)
	add := func(p VerifiedArtistPortrait) {
		if p.URL == "" || p.Source != id.source || p.ArtistID != id.id || seen[p.URL] {
			return
		}
		seen[p.URL] = true
		out = append(out, p)
	}
	if tr.Source == local.ID {
		if media, ok := a.enrichmentMediaForTrack(tr); ok {
			add(media.portrait)
		}
	}
	if a.enrichment.gallery != nil {
		for _, image := range a.enrichment.gallery.List(id.source, id.id) {
			add(VerifiedArtistPortrait{Source: image.Source, ArtistID: image.ArtistID, URL: galleryURL(image), Credit: image.Creator})
		}
	}
	for _, p := range verifiedPortraits(id.source, id.id) {
		add(p)
	}
	return out
}

func verifiedPortrait(source, artistID string) (VerifiedArtistPortrait, bool) {
	portraits := verifiedPortraits(source, artistID)
	if len(portraits) == 0 {
		return VerifiedArtistPortrait{}, false
	}
	return portraits[0], true
}

// queueWall shows the real play order, not a generated gallery. Its tiles use
// the same source-aware queue actions as Up Next and the existing Wall.
func (a *app) queueWall(c *ui.Context, accent ui.Color) {
	order, at := a.pl.PlayOrder()
	queue := a.pl.Queue()
	rows := make([]queueWallRow, 0, len(order))
	for position, index := range order {
		if index < 0 || index >= len(queue) {
			continue
		}
		rows = append(rows, queueWallRow{track: queue[index], index: index, playing: position == at})
	}
	ui.Column(c.Key("queue-wall")).Grow(1).Basis(0).MinHeight(0).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, T("Queue Wall")).FontSize(24).FontWeight(800).LetterSpacing(-0.4)
				ui.Text(c, Tf("%d songs", len(rows))).FontSize(12).TextColor(white.Alpha(0.5))
			})
			ui.Text(c, T("Playback uses the track’s source.")).FontSize(11.5).TextColor(white.Alpha(0.45))
		})
		if len(rows) == 0 {
			ui.Column(c).Grow(1).Center().Gap(6).Children(func() {
				ui.Text(c, T("The queue is empty.")).FontSize(18).FontWeight(700).TextColor(white.Alpha(0.7))
			})
			return
		}
		ui.GridView(c, nil, len(rows), 156, 188, func(i int) {
			row := &rows[i]
			track := a.displayTrack(&row.track)
			tile := ui.ButtonBase(c.Key(queueTrackKey(track))).Column().Height(188).Padding(10).Gap(8).Radius(12).
				AlignItems(ui.Center).FocusRing(false).Label(track.Name).ContextMenu(a.queuedSongItems(track, row.index, i))
			bg := white.Alpha(0.035)
			if row.playing {
				bg = accent.Alpha(0.16)
				tile.Border(1, accent.Alpha(0.75))
			} else if tile.Hovered() {
				bg = white.Alpha(0.09)
			}
			tile.Background(bg)
			if track.Unavailable {
				tile.Opacity(0.45).Description(T("Unavailable"))
			}
			tile.Children(func() {
				a.cinemaCover(c, track.Album.ImageURL, 240, 128, 10)
				ui.Column(c).WidthPercent(100).Gap(2).Children(func() {
					ui.Text(c, track.Name).FontSize(12.5).FontWeight(700).SingleLine()
					if names := track.ArtistNames(); names != "" {
						ui.Text(c, names).FontSize(11).TextColor(white.Alpha(0.55)).SingleLine()
					}
					if track.Unavailable {
						ui.Text(c, T("Unavailable")).FontSize(10.5).TextColor(white.Alpha(0.65)).SingleLine()
					}
				})
			})
			if tile.Clicked() && !track.Unavailable && !row.playing {
				a.pl.Jump(row.index)
			}
		}).Grow(1).MinHeight(0).Gap(14).Padding(2, 2, 12, 2)
	})
}

type queueWallRow struct {
	track   music.Track
	index   int
	playing bool
}

func cinemaEmpty(c *ui.Context, message string) {
	ui.Text(c, message).FontSize(13).TextColor(white.Alpha(0.45)).Padding(40, 0).AlignSelf(ui.Center)
}

// cinemaCover uses the existing asynchronous art cache and bitmap helpers. The
// get call only schedules work; fetching and decoding stay off the UI thread.
func (a *app) cinemaCover(c *ui.Context, url string, px int, size, radius float32) {
	box := ui.Box(c).Size(size, size).Shrink(0).Radius(radius).Background(ui.Hex("#292A2C"))
	bmp := bitmap(a.art.get(sized(url, px), false))
	in := artIn(box, bmp)
	box.Children(func() { artImage(c, bmp, radius, in) })
}
