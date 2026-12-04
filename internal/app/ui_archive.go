package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/music"
)

// archiveIdentity is the exact source-owned identity of an archive. A name or
// an ID from another source is never enough to join artist or album data.
type archiveIdentity struct {
	source string
	id     string
}

func currentArchiveIdentity(tr *music.Track) archiveIdentity {
	if tr == nil || tr.Source == "" {
		return archiveIdentity{}
	}
	return archiveIdentity{source: tr.Source, id: tr.Album.ID}
}

func currentArtistIdentity(tr *music.Track) (archiveIdentity, music.Artist, bool) {
	if tr == nil || tr.Source == "" {
		return archiveIdentity{}, music.Artist{}, false
	}
	for _, artist := range tr.Artists {
		if artist.ID != "" {
			return archiveIdentity{source: tr.Source, id: artist.ID}, artist, true
		}
	}
	return archiveIdentity{}, music.Artist{}, false
}

func (a *app) indexedAlbum(tr *music.Track) (*library, *music.AlbumPage, bool) {
	id := currentArchiveIdentity(tr)
	if id.source == "" || id.id == "" {
		return nil, nil, false
	}
	lib := a.libOf(id.source)
	if lib == nil {
		return nil, nil, false
	}
	d := lib.albums[id.id]
	if d == nil || d.album == nil || d.album.Album.ID != id.id {
		return lib, nil, false
	}
	return lib, d.album, true
}

func (a *app) indexedArtist(tr *music.Track) (*library, *music.ArtistPage, music.Artist, bool) {
	id, artist, ok := currentArtistIdentity(tr)
	if !ok {
		return nil, nil, music.Artist{}, false
	}
	lib := a.libOf(id.source)
	if lib == nil {
		return nil, nil, music.Artist{}, false
	}
	d := lib.artists[id.id]
	if d == nil || d.page == nil || d.page.Artist.ID != id.id {
		return lib, nil, music.Artist{}, false
	}
	return lib, d.page, artist, true
}

// indexedTracks copies source answers and binds every row to the archive's
// exact source for playback. Source methods may omit Source; a stale answer
// must not redirect an archive row to another provider. Playback still goes
// through that source, including remote sources, and is never called local.
func indexedTracks(source string, tracks []music.Track) []music.Track {
	out := append([]music.Track(nil), tracks...)
	for i := range out {
		out[i].Source = source
	}
	return out
}

// portraitInterval is how long a verified artist photo shows before the next
// one fades in over it, and portraitFade how long that takes. The rotation is
// a slideshow of real photos, never a generated one.
const (
	portraitInterval = 12 * time.Second
	portraitFade     = 800 * time.Millisecond
)

// portraitFrame picks the photo showing, the one it replaced and how far the
// fade has gone, advancing every portraitInterval. The state is keyed by the
// artist, so a track by someone else starts at their first photo, and a fast
// skip cannot leave another artist's photo on screen. Reduced motion cuts from
// one to the next instead of crossfading.
func (a *app) portraitFrame(c *ui.Context, tr *music.Track, portraits []VerifiedArtistPortrait) (cur, prev VerifiedArtistPortrait, fade float32) {
	now := c.Now()
	key := ""
	if id, _, ok := currentArtistIdentity(tr); ok {
		key = id.source + "\x00" + id.id
	}
	if key != a.portraitKey {
		a.portraitKey, a.portraitIdx, a.portraitAt, a.portraitFade = key, 0, now, now
	}
	if len(portraits) == 0 {
		a.portraitIdx = 0
		return
	}
	if a.portraitIdx >= len(portraits) {
		a.portraitIdx = 0
	}
	if len(portraits) > 1 {
		if wait := portraitInterval - now.Sub(a.portraitAt); wait <= 0 {
			a.portraitIdx = (a.portraitIdx + 1) % len(portraits)
			a.portraitAt, a.portraitFade = now, now
			c.AnimationFrame()
		} else {
			c.After(wait)
		}
	}
	cur = portraits[a.portraitIdx]
	if n := len(portraits); n > 1 {
		prev = portraits[(a.portraitIdx+n-1)%n]
	}
	fade = 1
	if !a.reducedMotion(c) {
		fade = clamp01(float32(now.Sub(a.portraitFade).Seconds() / portraitFade.Seconds()))
		if fade < 1 {
			c.AnimationFrame()
		}
	}
	return cur, prev, fade
}

// portraitLayer fills its parent with a photo at opacity, drifting slowly in
// or out of the frame over the interval.
func (a *app) portraitLayer(c *ui.Context, url string, opacity, scale float32) {
	ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(opacity).Scale(scale, scale).Children(func() {
		a.cinemaCoverFill(c, url, 900, 130)
	})
}

// artistPortrait is the artist archive view. Its portrait slot is deliberately
// empty without a verified provider; the artist's source-supplied ImageURL is
// not used as evidence of a portrait.
func (a *app) artistPortrait(c *ui.Context, tr *music.Track) {
	lib, page, credited, indexed := a.indexedArtist(tr)
	portraits := a.portraitsForTrack(tr)
	cur, prev, fade := a.portraitFrame(c, tr, portraits)
	hasPortrait := cur.URL != ""
	ui.Column(c.Key("artist-portrait")).HeightPercent(100).Grow(1).Basis(0).MinHeight(0).Justify(ui.Center).Children(func() {
		ui.Row(c).Shrink(0).Gap(40).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(300).Shrink(0).AlignSelf(ui.Center).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Box(c.Key("portrait")).Size(260, 260).Radius(130).Background(ui.Hex("#292A2C")).
					Border(1, ui.Hex("#454648")).ClipInset(0, 0, 0, 0, 130).Center().Children(func() {
					switch {
					case !hasPortrait:
						ui.Icon(c, iconUser).Size(54, 54).TextColor(white.Alpha(0.22))
					default:
						if prev.URL != "" && fade < 1 {
							a.portraitLayer(c, prev.URL, 1, 1)
						}
						scale := float32(1)
						if !a.reducedMotion(c) {
							scale += 0.05 * clamp01(float32(c.Now().Sub(a.portraitAt).Seconds()/portraitInterval.Seconds()))
						}
						a.portraitLayer(c, cur.URL, fade, scale)
					}
				})
				if hasPortrait && cur.Credit != "" {
					ui.Text(c, Tf("Photo credit: %s", cur.Credit)).FontSize(10.5).TextColor(white.Alpha(0.45)).TextAlign(ui.Center).MaxLines(2)
				}
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).MaxWidth(900).AlignSelf(ui.Stretch).Gap(12).Children(func() {
				ui.Text(c, T("Artist")).FontSize(12).FontWeight(700).TextColor(cinemaCopper).LetterSpacing(0.7)
				name := credited.Name
				if indexed {
					name = page.Artist.Name
				}
				if name == "" {
					name = tr.ArtistNames()
				}
				if name == "" {
					name = T("Artist")
				}
				ui.Text(c, name).FontSize(34).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.15)
				if !hasPortrait {
					ui.Column(c).Gap(3).Margin(0, 0, 8, 0).Children(func() {
						ui.Text(c, T("No artist information yet")).FontSize(14).FontWeight(650).TextColor(white.Alpha(0.72))
						ui.Text(c, T("Photos from trusted sources will appear here.")).FontSize(12).TextColor(white.Alpha(0.45)).MaxLines(2).LineHeight(1.4)
					})
				}
				if !indexed || page == nil {
					a.archiveMissing(c, T("Artist information hasn't loaded yet"), lib != nil && lib.can("artist"), func() {
						if lib != nil {
							a.loadArtist(lib, credited.ID)
						}
					})
					a.artistGallery(c, tr.Source, credited.ID, true)
					return
				}
				a.artistArchive(c, lib, page)
			})
		})
	})
}

func verifiedPortraitForTrack(tr *music.Track) (VerifiedArtistPortrait, bool) {
	id, _, ok := currentArtistIdentity(tr)
	if !ok {
		return VerifiedArtistPortrait{}, false
	}
	return verifiedPortrait(id.source, id.id)
}

// cinemaCoverFill fills its parent from a verified portrait URL through the
// same asynchronous artwork cache as covers.
func (a *app) cinemaCoverFill(c *ui.Context, url string, px int, radius float32) {
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	bmp := bitmap(a.art.get(sized(url, px), false))
	in := artIn(box, bmp)
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// artistArchive shows the songs and albums returned by the exact source's
// ArtistPage. Nothing is fetched or invented while the archive is built.
func (a *app) artistArchive(c *ui.Context, lib *library, page *music.ArtistPage) {
	albums := append([]music.Album(nil), page.Albums...)
	tracks := indexedTracks(lib.id, page.Tracks)
	view := ui.Column(c.Key("artist-archive")).Grow(1).Basis(0).MinHeight(0).Gap(10).
		Role(ui.RoleRegion).Label(T("Artist Archive"))
	tab := *ui.Local(view, "tab", func() *int {
		v := artistAlbums
		if len(albums) == 0 && len(tracks) > 0 {
			v = artistSongs
		}
		return &v
	})
	view.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Songs and Albums")).FontSize(18).FontWeight(750).Grow(1)
			if len(tracks) > 0 || len(albums) > 0 || a.artistGalleryCount(lib.id, page.Artist.ID) > 0 {
				segmented(c, a.pal, tab, T("Songs"), T("Albums"), T("Images"))
			}
		})
		if *tab == artistImages {
			a.artistGallery(c, lib.id, page.Artist.ID, true)
			return
		}
		if len(tracks) == 0 && len(albums) == 0 {
			cinemaEmpty(c, T("No albums"))
			return
		}
		if *tab == artistSongs {
			if len(tracks) == 0 {
				cinemaEmpty(c, T("No songs in this archive"))
				return
			}
			a.archiveTracks(c, "artist-tracks", tracks)
			return
		}
		if len(albums) == 0 {
			cinemaEmpty(c, T("No albums"))
			return
		}
		ui.GridView(c, nil, len(albums), 142, 174, func(i int) {
			album := albums[i]
			card := ui.ButtonBase(c.Key(albumIdentity{source: lib.id, id: album.ID})).Column().Height(174).Padding(8).Gap(7).Radius(10).
				AlignItems(ui.Stretch).FocusRing(false).Label(album.Name).ContextMenu(a.albumMenu(lib, &album))
			if card.Hovered() {
				card.Background(white.Alpha(0.07))
			}
			card.Children(func() {
				a.cinemaCover(c, album.ImageURL, 400, 128, 9)
				ui.Text(c, album.Name).FontSize(12).FontWeight(650).SingleLine()
				if year := albumYear(album.Released); year != "" {
					ui.Text(c, year).FontSize(10.5).TextColor(white.Alpha(0.45)).SingleLine()
				}
			})
			if card.Clicked() && lib.can("album") && album.ID != "" {
				a.openPage(route{page: pageAlbum, src: lib.id, id: album.ID})
			}
		}).Grow(1).MinHeight(0).Gap(12)
	})
}

// albumArchive is the album archive view: real album metadata on the left and
// the exact indexed AlbumPage tracks on the right. A track row plays through
// its source, whether that source streams locally or controls a remote player.
func (a *app) albumArchive(c *ui.Context, tr *music.Track) {
	lib, page, indexed := a.indexedAlbum(tr)
	album := tr.Album
	if indexed {
		album = page.Album
		if album.ImageURL == "" {
			album.ImageURL = tr.Album.ImageURL
		}
	}
	tracks := indexedTracks(albumSource(tr, lib, indexed), pageTracks(page, indexed))
	archive := ui.Column(c.Key("album-archive")).HeightPercent(100).Grow(1).Basis(0).MinHeight(0).Justify(ui.Center).
		Role(ui.RoleRegion).Label(T("Album Archive"))
	archive.Children(func() {
		ui.Row(c).Shrink(0).Gap(36).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(280).Shrink(0).AlignSelf(ui.Center).Gap(12).Children(func() {
				ui.Box(c.Key("album-cover")).Size(260, 260).Radius(14).Shadow(0, 24, 56, -14, ui.RGBA(0, 0, 0, 0.5)).Children(func() {
					a.cinemaCoverFill(c, album.ImageURL, 600, 14)
				})
				ui.Text(c, T("Album")).FontSize(11.5).FontWeight(700).TextColor(cinemaCopper).LetterSpacing(0.6)
				ui.Text(c, album.Name).FontSize(25).FontWeight(800).LetterSpacing(-0.4).MaxLines(2).LineHeight(1.15)
				if names := artistNames(album.Artists); names != "" {
					ui.Text(c, names).FontSize(13).TextColor(white.Alpha(0.58)).SingleLine()
				}
				var meta []string
				if year := albumYear(album.Released); year != "" {
					meta = append(meta, year)
				}
				if indexed {
					meta = append(meta, Tf("%d songs", len(tracks)))
				}
				if len(meta) > 0 {
					ui.Text(c, strings.Join(meta, " · ")).FontSize(11.5).TextColor(white.Alpha(0.42))
				}
				if !indexed {
					a.archiveMissing(c, T("Album information hasn't loaded yet"), lib != nil && lib.can("album"), func() {
						if lib != nil {
							a.loadAlbum(lib, album.ID)
						}
					})
				}
			})
			if !indexed {
				return
			}
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).MinHeight(0).AlignSelf(ui.Stretch).Gap(10).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, T("Songs")).FontSize(18).FontWeight(750).Grow(1)
					if pillButton(c.Key("open-album"), iconAlbum, T("Open Album"), white.Alpha(0.08), white.Alpha(0.8)).Clicked() {
						a.openPage(route{page: pageAlbum, src: lib.id, id: album.ID})
					}
				})
				if len(tracks) == 0 {
					cinemaEmpty(c, T("No songs in this album"))
					return
				}
				a.archiveTracks(c, "album-tracks", tracks)
			})
		})
	})
}

// archiveTracks is the source-backed song list shared by both Cinema archives.
// Keys include source and ID, so equal IDs from different sources never share
// element state. An unavailable song keeps its queue/source menu but cannot play.
func (a *app) archiveTracks(c *ui.Context, key string, tracks []music.Track) {
	ui.List(c.Key(key), nil, len(tracks)).ItemKey(func(i int) any {
		return queueTrackKey(&tracks[i])
	}).Rows(func(r ui.ListRow) {
		i := r.Index
		rc := r.Context
		track := &tracks[i]
		row := ui.ButtonBase(rc.Key(queueTrackKey(track))).Height(58).Padding(8, 10).Gap(12).Radius(9).
			AlignItems(ui.Center).FocusRing(false).Label(track.Name).ContextMenu(a.songItems(track, ""))
		if row.Hovered() {
			row.Background(white.Alpha(0.07))
		}
		if sameTrack(a.pl.Current(), track) {
			row.Background(cinemaCopper.Alpha(0.14))
		}
		if track.Unavailable {
			row.Opacity(0.45).Description(T("Unavailable"))
		}
		row.Children(func() {
			ui.Text(rc, i18n.Songs(i+1)).FontSize(11).FontFeatures("tnum").TextColor(white.Alpha(0.35)).Width(24)
			ui.Column(rc).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(rc, track.Name).FontSize(13.5).FontWeight(650).SingleLine()
				if names := track.ArtistNames(); names != "" {
					ui.Text(rc, names).FontSize(11.5).TextColor(white.Alpha(0.5)).SingleLine()
				}
			})
			ui.Text(rc, clock(track.Length())).FontSize(11.5).FontFeatures("tnum").TextColor(white.Alpha(0.4))
			if track.Unavailable {
				ui.Text(rc, T("Unavailable")).FontSize(10.5).TextColor(white.Alpha(0.6))
			}
		})
		if row.Clicked() && !track.Unavailable {
			a.pl.PlayTrack(tracks, i)
		}
	}).Grow(1).MinHeight(0).Gap(2)
}

func albumSource(tr *music.Track, lib *library, indexed bool) string {
	if indexed && lib != nil {
		return lib.id
	}
	return tr.Source
}

func pageTracks(page *music.AlbumPage, indexed bool) []music.Track {
	if !indexed || page == nil {
		return nil
	}
	return page.Tracks
}

func albumYear(released string) string {
	if len(released) < 4 {
		return ""
	}
	return released[:4]
}

func (a *app) archiveMissing(c *ui.Context, message string, canLoad bool, load func()) {
	ui.Column(c).Gap(8).Margin(8, 0).Children(func() {
		ui.Text(c, message).FontSize(13).TextColor(white.Alpha(0.58)).MaxLines(2).LineHeight(1.4)
		if canLoad {
			if pillButton(c.Key("load-archive"), iconPlus, T("Load Music Info"), white.Alpha(0.08), white.Alpha(0.8)).Label(T("Load Music Info")).Clicked() {
				load()
			}
		}
	})
}
