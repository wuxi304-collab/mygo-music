package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/local"
	"musme/internal/music"
	"musme/internal/player"
)

const pagePad = pagePaddingWide

// columns returns how many cards of at least min DIPs fit across the page.
func (a *app) columns(c *ui.Context, min float32) int {
	w, _ := c.Size()
	inner := w - navWidth(c) - 2*pagePad
	return max(2, int((inner+20)/(min+20)))
}

func (a *app) heading(c *ui.Context, title, sub string) {
	ui.Column(c).Gap(space1).Margin(0, 0, space5, 0).Children(func() {
		if sub != "" {
			ui.Text(c, sub).FontSize(typeCaption).FontWeight(weightSemibold).TextColor(a.pal.muted).LetterSpacing(0.4)
		}
		ui.Text(c, title).FontSize(typePageTitle).FontWeight(weightBold).LetterSpacing(-0.6)
	})
}

// section is one titled shelf on a page: a copper tick names it, and a
// hairline carries the eye across to the rest of the row, so a long page has
// one rhythm rather than a stack of bare headings.
func (a *app) section(c *ui.Context, title string) ui.Element {
	row := ui.Row(c).Gap(space2).AlignItems(ui.Center).
		Margin(space8, 0, space4, 0)
	row.Children(func() {
		ui.Box(c).Size(3, 16).Radius(2).Shrink(0).Background(a.pal.accent.Alpha(0.8))
		ui.Text(c, title).FontSize(typeSection).FontWeight(weightBold).LetterSpacing(-0.3).Shrink(0)
		ui.Box(c).Grow(1).Height(1).Background(a.pal.hairline).Margin(space3, 0, 0, 0)
	})
	return row
}

// homePage is what the source makes up itself, if it does; else what it played
// lately and its playlists; else, with nothing yet, a way to get started.
func (a *app) homePage(c *ui.Context) {
	lib := a.library
	if lib.id == local.ID && lib.home != nil && len(lib.home.Sections) > 0 {
		a.localHome(c)
		return
	}
	if lib.home != nil && len(lib.home.Sections) > 0 {
		a.browseRows(c, lib.home, "", a.listeningHomeHeader)
		return
	}
	loading := lib.homeLoading || !lib.started || lib.accountUnknown()
	nothing := len(lib.recent) == 0 && len(lib.mine) == 0 && len(lib.saved) == 0 && a.pl.Current() == nil || lib.can("home") && loading
	if nothing && !loading {
		if lib.homeErr != "" {
			a.centered(c, lib.homeErr, func() { a.loadHome(lib) })
			return
		}
		a.emptyHome(c)
		return
	}
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+48, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		ui.Column(c).PaddingX(12).Gap(20).MaxWidth(contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			a.listeningHomeHeader(c)
			if nothing {
				a.homeSkeleton(c, a.pageShimmer(c), lib.can("home"))
				return
			}
			if len(lib.recent) > 0 {
				a.homeTrackShelf(c, T("Recently Played"), "recent-shelf", lib.recent)
			}
			lists := append(append([]music.Playlist(nil), lib.mine...), lib.saved...)
			if len(lists) > 0 {
				a.homePlaylistShelf(c, T("Playlists"), "playlist-shelf", lists)
			}
		})
	})
}

func (a *app) listeningHomeHeader(c *ui.Context) {
	p := a.pal
	ui.Column(c).Gap(16).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			ui.Text(c, greeting()).FontSize(26).FontWeight(700).LetterSpacing(-0.6).Grow(1).MinWidth(0)
			if line := a.homeLibraryLine(); line != "" {
				ui.Text(c, line).FontSize(12).TextColor(p.muted).Margin(0, 0, 3, 0).SingleLine()
			}
		})
		w, _ := c.Size()
		if w-navWidth(c) < 760 {
			ui.Column(c).Gap(12).Children(func() {
				a.continueListening(c)
				a.homeShortcuts(c)
			})
		} else {
			ui.Row(c).Gap(16).AlignItems(ui.Stretch).Children(func() {
				a.continueListening(c)
				a.homeShortcuts(c)
			})
		}
		a.localLibraryStrip(c)
	})
}

// greeting is the one line over Home, by the listener's clock. It replaces the
// three stacked welcomes that repeated each other.
func greeting() string {
	switch h := time.Now().Hour(); {
	case h < 12:
		return T("Good morning")
	case h < 18:
		return T("Good afternoon")
	default:
		return T("Good evening")
	}
}

// homeLibraryLine says what Home is over, from the index rather than a slogan.
func (a *app) homeLibraryLine() string {
	if a.library == nil {
		return ""
	}
	if a.library.id == local.ID && a.local != nil {
		if len(a.local.Folders()) == 0 {
			return T("Local Library")
		}
		return T("Local Library") + " · " + i18n.Songs(a.local.TrackCount())
	}
	return a.library.name()
}

func (a *app) continueListening(c *ui.Context) {
	tr := a.displayTrack(a.pl.Current())
	p := a.pal
	card := ui.Box(c.Key("continue")).Grow(1).Basis(0).MinWidth(0).MinHeight(208).Radius(radiusHero).
		Background(p.surface).Border(1, p.hairline).Label(T("Continue Listening"))
	if tr != nil {
		card.ContextMenu(a.songItems(tr, ""))
	}
	card.Children(func() {
		wave := headerLight
		if p.dark {
			wave = headerDark
		}
		ui.Image(c, wave).Absolute().Top(0).Left(0).Right(0).Height(96).Fit(ui.Cover).Opacity(0.45)
		ui.Row(c).Padding(18).Gap(18).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(140, 140).Shrink(0).Radius(16).Background(p.hover).Direction(ui.LeftToRight).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(132, 132).Radius(66).Background(ui.Hex("#292725")).Shadow(0, 10, 24, -8, p.cardShade).Direction(ui.LeftToRight).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
					label := ui.Box(c).Size(120, 120).Radius(60).Border(1, ui.Hex("#514C47")).Direction(ui.LeftToRight).Justify(ui.Center).AlignItems(ui.Center)
					label.Children(func() {
						if tr != nil {
							a.cover(c, tr.Album.ImageURL, 400, 100, 10)
						} else {
							ui.Image(c, coverBlank).Size(100, 100).Radius(10)
						}
						ui.Box(c).Absolute().Top(54).Left(54).Size(12, 12).Radius(6).Background(p.accent).Border(2, p.surface)
					})
				})
			})
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(7).Children(func() {
				ui.Text(c, T("Continue Listening")).FontSize(typeMicro).FontWeight(weightBold).TextColor(p.accent).LetterSpacing(0.5)
				if tr == nil {
					ui.Text(c, T("Choose something to play")).FontSize(typeSection).FontWeight(weightBold).MaxLines(2)
					ui.Text(c, T("Your current track and listening progress will appear here.")).FontSize(typeCaption).TextColor(p.muted).MaxLines(2).LineHeight(1.4)
					return
				}
				ui.Text(c, tr.Name).FontSize(typeSection).FontWeight(weightBold).SingleLine()
				ui.Text(c, tr.ArtistNames()).FontSize(typeCaption).TextColor(p.muted).SingleLine()
				progress := float32(0)
				if d := a.pl.Duration(); d > 0 {
					progress = float32(max(0, min(1, a.pl.Position()/d)))
				}
				ui.Row(c).Gap(10).AlignItems(ui.Center).Margin(4, 0, 8, 0).Children(func() {
					ui.Box(c).Grow(1).Height(4).Radius(2).Background(p.press).Children(func() {
						ui.Box(c).WidthPercent(progress * 100).Height(4).Radius(2).Background(p.accent)
					})
					ui.Text(c, clock(a.pl.Position())).FontSize(typeMicro).FontFeatures("tnum").TextColor(p.muted)
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					label, icon := T("Resume"), iconPlay
					if a.pl.Playing() {
						label, icon = T("Pause"), iconPause
					} else if a.pl.Position() == 0 {
						label = T("Play")
					}
					if pillButton(c.Key("resume"), icon, label, p.accent, p.onAccent).Clicked() {
						a.pl.TogglePlay()
					}
					a.songMenu(c.Key("continue-more"), tr, 18, p.muted)
				})
			})
		})
	})
}

func (a *app) homeShortcuts(c *ui.Context) {
	p := a.pal
	// The shortcuts take the width their labels need, so no locale or window
	// has to be measured for them; stacked under the card they centre.
	row := ui.Row(c).Shrink(0).Gap(10).Justify(ui.Center)
	row.Children(func() {
		signal := ui.ButtonBase(c.Key("signal")).Height(minHitTarget).PaddingX(12).Gap(space2).Radius(radiusControl).Border(1, p.hairline).
			Background(p.surface).Label(T("Playback Details")).AlignItems(ui.Center).Justify(ui.Center)
		if signal.Hovered() {
			signal.Background(p.hover)
		}
		signal.Children(func() {
			ui.Icon(c, iconSignal).Size(16, 16).TextColor(p.accent)
			ui.Text(c, T("Playback Details")).FontSize(typeCaption).FontWeight(weightSemibold).SingleLine()
		})
		if signal.Clicked() {
			a.signalOpen, a.volumeOpen = false, false
			a.homeSignalOpen = !a.homeSignalOpen
		}
		a.signalPopover(c, signal, &a.homeSignalOpen)
		lyrics := ui.ButtonBase(c.Key("lyrics")).Height(minHitTarget).PaddingX(12).Gap(space2).Radius(radiusControl).Border(1, p.hairline).
			Background(p.surface).Label(T("Lyrics")).AlignItems(ui.Center).Justify(ui.Center)
		if lyrics.Hovered() {
			lyrics.Background(p.hover)
		}
		lyrics.Children(func() {
			ui.Icon(c, iconLyrics).Size(16, 16).TextColor(p.accent)
			ui.Text(c, T("Lyrics")).FontSize(typeCaption).FontWeight(weightSemibold).SingleLine()
		})
		if lyrics.Clicked() && a.pl.Current() != nil {
			a.nowPlaying, a.npPane = true, a.lyricsPaneChosen()
		}
	})
}

func (a *app) localLibraryStrip(c *ui.Context) {
	if a.local == nil {
		return
	}
	p := a.pal
	label, detail := T("Not scanned"), T("No music folders yet")
	if len(a.local.Folders()) > 0 {
		detail = i18n.Songs(a.local.TrackCount())
		label = T("Your Music")
	}
	if a.local.Scanning() {
		label = T("Scanning…")
		detail = Tf("%d songs found so far", a.local.TrackCount())
	}
	ui.Column(c.Key("local-library-insights")).Gap(10).Children(func() {
		bar := ui.Row(c.Key("local-library-header")).MinHeight(64).Padding(12, 16).Gap(18).Radius(14).
			Background(p.surface).Border(1, p.hairline).AlignItems(ui.Center)
		bar.Children(func() {
			b := ui.ButtonBase(c.Key("local-library")).Grow(1).Basis(0).MinWidth(0).Gap(12).Radius(10).
				AlignItems(ui.Center).Label(T("Open Local Library"))
			b.Children(func() {
				ui.Box(c).Size(36, 36).Radius(10).Background(p.hover).Center().Children(func() {
					ui.Icon(c, iconDatabase).Size(19, 19).TextColor(p.accent)
				})
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, label).FontSize(14).FontWeight(700).SingleLine()
					ui.Text(c, detail).FontSize(11.5).TextColor(p.muted).SingleLine()
				})
			})
			if b.Clicked() {
				if len(a.local.Folders()) > 0 {
					a.openVaultMetric(local.VaultTotal)
				} else {
					a.addMusicFolder()
				}
			}
			disclosureLabel := T("View details")
			if a.homeInsightOpen {
				disclosureLabel = T("Hide details")
			}
			more := ui.ButtonBase(c.Key("library-insight-toggle")).MinHeight(minHitTarget).Padding(8, 10).Radius(radiusControl).Label(disclosureLabel)
			more.Children(func() { ui.Text(c, disclosureLabel).FontSize(11.5).FontWeight(600).TextColor(p.accent) })
			if more.Clicked() {
				a.homeInsightOpen = !a.homeInsightOpen
			}
		})
		if a.homeInsightOpen {
			a.homeInsightDetails(c)
		}
	})
}

func (a *app) homeInsightDetails(c *ui.Context) {
	p := a.pal
	panel := ui.Column(c.Key("library-insight-details")).Role(ui.RoleRegion).Label(T("Library Details")).
		Padding(14, 16).Gap(10).Radius(14).Background(p.surface).Border(1, p.hairline)
	panel.Children(func() {
		snapshot := a.vault.snapshot
		if snapshot == nil {
			ui.Text(c, T("Library details appear after the library is checked.")).FontSize(12).TextColor(p.muted)
			if ui.Button(c.Key("open-library-audit"), T("Open Music Library")).Clicked() {
				a.open(route{page: pageVault})
			}
			return
		}
		if w, _ := c.Size(); w-navWidth(c) >= 700 {
			a.homeInsightMetrics(c)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Text(c, Tf("Checked %s", snapshot.AsOf.Format("2006-01-02 15:04"))).FontSize(11).TextColor(p.muted).Grow(1)
		})
		for _, metric := range []struct {
			key   local.VaultMetricKey
			title string
		}{
			{local.VaultTotal, T("Total Tracks")},
			{local.VaultLyrics, T("Missing Lyrics")},
			{local.VaultCovers, T("Missing Covers")},
			{local.VaultDuplicates, T("Suspected Duplicates")},
		} {
			value := snapshot.Metrics[metric.key]
			ui.Row(c.Key(metric.key)).Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Text(c, metric.title).FontSize(11.5).FontWeight(650).Width(130).Shrink(0)
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(2).Children(func() {
					if value.State == local.VaultKnown && value.Value != nil {
						ui.Text(c, fmt.Sprintf("%d", *value.Value)).FontSize(11.5).FontWeight(700).TextColor(p.accent)
					} else {
						ui.Text(c, T("Not scanned")).FontSize(11.5).FontWeight(650).TextColor(p.muted)
					}
					if value.Detail != "" {
						ui.Text(c, value.Detail).FontSize(10.5).TextColor(p.muted).MaxLines(2).LineHeight(1.35)
					}
				})
			})
		}
	})
}

func (a *app) homeInsightMetrics(c *ui.Context) {
	metrics := []struct {
		key   local.VaultMetricKey
		title string
	}{
		{local.VaultTotal, T("Total Tracks")},
		{local.VaultLyrics, T("Missing Lyrics")},
		{local.VaultCovers, T("Missing Covers")},
		{local.VaultDuplicates, T("Suspected Duplicates")},
	}
	ui.Row(c.Key("library-insight")).Gap(18).Shrink(0).Children(func() {
		for _, metric := range metrics {
			value, present := local.VaultMetric{}, false
			if a.vault.snapshot != nil {
				value, present = a.vault.snapshot.Metrics[metric.key]
			}
			clickable := metric.key == local.VaultTotal || present && value.State == local.VaultKnown && value.Value != nil
			b := ui.ButtonBase(c.Key(metric.key)).Gap(4).Radius(8).AlignItems(ui.Start).
				Label(Tf("%s: open matching tracks", metric.title)).Disabled(!clickable)
			if !clickable {
				b.Description(T("Not scanned"))
			}
			b.Children(func() {
				if metric.key == local.VaultTotal && !present {
					ui.Text(c, fmt.Sprintf("%d", a.local.TrackCount())).FontSize(18).FontWeight(700).TextColor(a.pal.text)
				} else if clickable {
					ui.Text(c, fmt.Sprintf("%d", *value.Value)).FontSize(18).FontWeight(700).TextColor(a.pal.accent)
				} else {
					ui.Text(c, T("Not scanned")).FontSize(11).FontWeight(650).TextColor(a.pal.faint).SingleLine()
				}
				ui.Text(c, metric.title).FontSize(9.5).TextColor(a.pal.muted).SingleLine()
			})
			if b.Clicked() && clickable {
				a.openVaultMetric(metric.key)
			}
		}
	})
}

func (a *app) localHome(c *ui.Context) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+48, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		ui.Column(c).PaddingX(12).Gap(22).MaxWidth(contentWidth(c)).AlignSelf(ui.Center).Children(func() {
			a.listeningHomeHeader(c)
			for i, sec := range a.library.home.Sections {
				a.homeSection(c, sec, i)
			}
		})
	})
}

// homeSection draws a section as the shelf its content calls for, so a source
// that adds another kind of row needs no new Home code. Sections come in the
// source's order: Daily Mix and the spotlight first once there is history.
func (a *app) homeSection(c *ui.Context, sec music.Section, i int) {
	key := fmt.Sprintf("shelf-%d", i)
	switch {
	case len(sec.Tracks) > 0:
		a.homeTrackShelf(c, sec.Title, key, sec.Tracks)
	case len(sec.Albums) > 0:
		a.homeAlbumShelf(c, sec.Title, sec.Subtitle, key, sec.Albums)
	case len(sec.Playlists) > 0:
		a.homePlaylistShelf(c, sec.Title, key, sec.Playlists)
	}
}

// homeAlbumShelf browses an album section sideways rather than as a fixed grid,
// so a large library is not cut off at the first row.
func (a *app) homeAlbumShelf(c *ui.Context, title, subtitle, key string, albums []music.Album) {
	if len(albums) == 0 {
		return
	}
	ui.Column(c).Gap(12).Children(func() {
		a.shelfHeading(c, title, subtitle)
		ui.ScrollHorizontal(c.Key(key)).Height(224).PaddingX(12).Gap(16).Children(func() {
			for i := range albums {
				ui.Box(c.Key(albumIdentity{a.library.id, albums[i].ID})).Width(156).Shrink(0).Children(func() {
					a.albumCard(c, &albums[i])
				})
			}
		})
	})
}

// shelfHeading is a shelf title with the one line that explains where it came
// from, such as the artist of a spotlight.
func (a *app) shelfHeading(c *ui.Context, title, subtitle string) {
	ui.Column(c).Gap(2).Children(func() {
		a.section(c, title).Margin(0, 0, 0, 0)
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(11.5).TextColor(a.pal.muted).SingleLine()
		}
	})
}

func (a *app) homeTrackShelf(c *ui.Context, title, key string, tracks []music.Track) {
	ui.Column(c).Gap(12).Children(func() {
		a.section(c, title).Margin(0, 0, 0, 0)
		ui.ScrollHorizontal(c.Key(key)).Height(236).PaddingX(12).Gap(16).Children(func() {
			for i := range tracks {
				tr := a.displayTrack(&tracks[i])
				play := func() { a.pl.PlayTrack(tracks, i) }
				tile := ui.Box(c.Key(tr.ID)).Width(156).Shrink(0)
				tile.Children(func() {
					if a.coverCardWithOptions(c, tr.Name, tr.Album.ImageURL, iconNote, tr.ArtistNames(), play, tr, a.songItems(tr, "")) {
						play()
					}
				})
			}
		})
	})
}

func (a *app) homePlaylistShelf(c *ui.Context, title, key string, lists []music.Playlist) {
	ui.Column(c).Gap(12).Children(func() {
		a.section(c, title).Margin(0, 0, 0, 0)
		ui.ScrollHorizontal(c.Key(key)).Height(236).PaddingX(12).Gap(16).Children(func() {
			for i := range lists {
				ui.Box(c.Key(lists[i].ID)).Width(156).Shrink(0).Children(func() { a.playlistCard(c, &lists[i]) })
			}
		})
	})
}

// pickFolders asks the listener for folders with a native dialog, on a
// goroutine, for it blocks; tests replace it.
var pickFolders = func(a *app, got func([]string)) {
	go func() {
		paths, err := mygoOpenFolders(a)
		if err == nil && len(paths) > 0 {
			a.post(func() { got(paths) })
		}
	}()
}

// addMusicFolder asks for folders of music and starts looking through them.
func (a *app) addMusicFolder() {
	pickFolders(a, func(paths []string) {
		if a.local != nil {
			a.local.AddFolders(paths...)
		}
	})
}

// emptyHome invites the listener to do what gets the source going.
func (a *app) emptyHome(c *ui.Context) {
	p := a.pal
	lib := a.library
	top, bottom := a.insets(c)
	ui.Column(c.Key("empty-home")).Grow(1).Padding(top, 40, bottom, 40).Center().Gap(10).Children(func() {
		ui.Box(c).Size(72, 72).Radius(20).Center().Background(p.hover).Margin(0, 0, 8, 0).Children(func() {
			icon := iconNote
			if lib.id == local.ID {
				icon = iconFolder
			}
			ui.Icon(c, icon).Size(32, 32).TextColor(p.muted)
		})
		switch {
		case lib.id == local.ID && a.local != nil && a.local.Scanning():
			ui.Text(c, T("Looking for music…")).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			ui.Text(c, T("Songs will show here as they're found.")).FontSize(13.5).TextColor(p.muted).TextAlign(ui.Center)
		case lib.id == local.ID:
			title, sub := T("Add a music folder"), T("Choose where your music lives, and it will all be here: MP3, FLAC, Ogg, WAV and M4A files, with their tags, covers and lyrics.")
			if a.local != nil && len(a.local.Folders()) > 0 {
				title, sub = T("No music found"), T("There are no music files in the folders you chose. Try another.")
			}
			ui.Text(c, title).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			ui.Text(c, sub).FontSize(13.5).TextColor(p.muted).TextAlign(ui.Center).MaxWidth(420).LineHeight(1.45)
			if pillButton(c.Key("add-folder"), iconPlus, T("Add a Music Folder"), p.accent, p.onAccent).Margin(10, 0, 0, 0).Clicked() {
				a.addMusicFolder()
			}
		case lib.signedOut():
			ui.Text(c, Tf("Sign in to %s", lib.name())).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			if pillButton(c.Key("sign-in"), iconUser, T("Sign In"), p.accent, p.onAccent).Margin(10, 0, 0, 0).Clicked() {
				a.promptSignIn(lib)
			}
		default:
			ui.Text(c, T("Nothing here yet")).FontSize(22).FontWeight(700).LetterSpacing(-0.3)
			if a.can("search") {
				ui.Text(c, T("Search for something to play.")).FontSize(13.5).TextColor(p.muted)
			}
		}
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it.
func (a *app) playlistCard(c *ui.Context, pl *music.Playlist) {
	lib := a.library
	id := pl.ID
	if a.coverCard(c, pl.Name, pl.ImageURL, playlistLine(pl), func() { a.loadPlaylist(lib, id, true) }) {
		a.open(route{page: pagePlaylist, id: id})
	}
}

// playlistLine is what a playlist's card says under its name: how many songs
// it has and who made it, as strangers' playlists are told apart by their
// makers.
func playlistLine(pl *music.Playlist) string {
	var meta []string
	if pl.TrackCount > 0 {
		meta = append(meta, i18n.Songs(pl.TrackCount))
	}
	if pl.Owner != "" {
		meta = append(meta, pl.Owner)
	}
	return strings.Join(meta, " · ")
}

// coverCard is a playlist's card, or a show's or a station's: its cover over
// its name and a line under that. The button on the cover, if there's something
// for it to call, calls play; it reports whether the rest was clicked.
func (a *app) coverCard(c *ui.Context, name, cover, sub string, play func()) bool {
	return a.coverCardWith(c, name, cover, iconNote, sub, play)
}

// coverCardWith is a card whose missing artwork uses the supplied placeholder.
func (a *app) coverCardWith(c *ui.Context, name, cover string, _ *ui.SVG, sub string, play func()) bool {
	return a.coverCardWithOptions(c, name, cover, nil, sub, play, nil, nil)
}

type coverCardContent struct {
	name           string
	cover          string
	subtitle       string
	subtitleAlways bool
	gap            float32
	play           func()
	menu           func(*ui.Menu)
	titleTrailing  func()
	artworkOverlay func()
}

func (a *app) coverCardShell(c *ui.Context, content coverCardContent) bool {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(content.gap).AlignItems(ui.Stretch).Justify(ui.Start).FocusRing(false).Label(content.name)
	if content.menu != nil {
		card.ContextMenu(content.menu)
	}
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(radiusCover)
		lift := ui.Pose{}
		if hovered {
			lift = ui.Pose{Y: -3}
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.AnimatePose(lift, motionSelect)
		art.Children(func() {
			a.coverFill(c, content.cover, 400, radiusCover)
			if content.play != nil {
				a.coverPlayButton(c, hovered, content.play)
			}
			if content.artworkOverlay != nil {
				content.artworkOverlay()
			}
		})
		title := func() {
			ui.Text(c, content.name).FontSize(typeBody).FontWeight(weightMedium).MaxLines(2).LineHeight(1.35)
		}
		if content.titleTrailing == nil {
			title()
		} else {
			ui.Row(c).Gap(4).AlignItems(ui.Start).Children(func() {
				ui.Text(c, content.name).FontSize(typeBody).FontWeight(weightMedium).MaxLines(2).LineHeight(1.35).Grow(1).MinWidth(0)
				content.titleTrailing()
			})
		}
		if content.subtitleAlways || content.subtitle != "" {
			ui.Text(c, content.subtitle).FontSize(typeCaption).TextColor(p.muted).SingleLine().Margin(-4, 0, 0, 0)
		}
	})
	return card.Clicked()
}

// coverCardWithOptions adds a track's favorite and context actions without
// giving album and playlist cards controls they cannot use.
func (a *app) coverCardWithOptions(c *ui.Context, name, cover string, _ *ui.SVG, sub string, play func(), tr *music.Track, menu func(*ui.Menu)) bool {
	var artworkOverlay func()
	if tr != nil && a.trackLib(tr).canLike(tr) {
		artworkOverlay = func() {
			ui.Box(c.Key("like")).Absolute().Top(6).Left(6).Size(40, 40).Radius(999).Center().
				Background(a.pal.surface.Alpha(0.9)).Children(func() {
				a.likeButton(c, tr, 16, a.pal.muted)
			})
		}
	}
	return a.coverCardShell(c, coverCardContent{
		name: name, cover: cover, subtitle: sub, gap: 10,
		play: play, menu: menu, artworkOverlay: artworkOverlay,
	})
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(c *ui.Context, url string, px int, radius float32) {
	bmp := bitmap(a.art.get(sized(url, px), false))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(radius)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
		ui.Image(c, coverBlank).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			Fit(ui.Cover).Radius(radius).Opacity(1 - in)
	}
	box.Children(func() { artImage(c, bmp, radius, in) })
}

// coverPlayButton plays a playlist or a show from its card, without
// opening it.
func (a *app) coverPlayButton(c *ui.Context, shown bool, play func()) {
	b := ui.ButtonBase(c.Key("play")).Absolute().Bottom(10).Right(10).Size(38, 38).Radius(999).Center().
		Background(a.pal.accent).TextColor(a.pal.onAccent).Label(T("Play")).FocusRing(false).
		Shadow(0, 4, 12, 0, ui.RGBA(0, 0, 0, 0.3))
	pose := ui.Pose{Fade: 1, Scale: 0.8, Y: 6}
	if shown || b.Hovered() {
		pose = ui.Pose{Scale: 1}
		if b.Hovered() {
			pose.Scale = 1.05
		}
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconPlay).Size(15, 15).Margin(0, 0, 0, 2) })
	if b.Clicked() {
		play()
	}
}

func (a *app) playlistPage(c *ui.Context) {
	id := a.route.id
	pl := a.playlists[id]
	if pl == nil {
		if !a.loadingPl[id] {
			a.centered(c, a.plErr[id], func() { a.loadPlaylist(a.library, id, false) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.trackRows(c, pl.Tracks, true, func(c *ui.Context) { a.playlistHeader(c, pl) })
}

func (a *app) playlistHeader(c *ui.Context, pl *music.Playlist) {
	p := a.pal
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, pl.ImageURL, 600, 14)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(c, T("Playlist")).FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, pl.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			var meta []string
			if pl.Owner != "" {
				meta = append(meta, pl.Owner)
			}
			meta = append(meta, i18n.Songs(len(pl.Tracks)))
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			if d := strings.TrimSpace(pl.Description); d != "" {
				ui.Text(c, strings.ReplaceAll(d, "\n", " ")).FontSize(12.5).TextColor(p.muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				a.playButtons(c, pl.Tracks)
				if a.savable(pl) {
					icon, label := iconPlus, TC("Save", "library")
					if a.isSaved(pl) {
						icon, label = iconCheck, T("Saved")
					}
					if pillButton(c.Key("save"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.toggleSaved(*pl)
					}
				}
				if mine := a.editable(pl.ID); mine != nil && (a.can("renamePlaylist") || a.can("deletePlaylist")) {
					more := iconButton(c.Key("more"), iconMore, 18, p.muted, T("More"))
					more.Menu(func(m *ui.Menu) { a.playlistMenu(m, mine) })
				}
			})
		})
	})
}

// playButtons are the buttons of a page that play what it lists, in order or
// shuffled.
func (a *app) playButtons(c *ui.Context, tracks []music.Track) {
	p := a.pal
	if pillButton(c.Key("play"), iconPlay, T("Play"), p.accent, p.onAccent).Clicked() {
		if a.pl.Shuffle() {
			a.pl.ToggleShuffle()
		}
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
	}
	if pillButton(c.Key("shuffle"), iconShuffle, T("Shuffle"), p.hover.Over(p.bg), p.text).Clicked() {
		a.pl.PlayShuffled(tracks)
	}
}

// likedPage lists the songs the listener likes, loaded a page at a time.
func (a *app) likedPage(c *ui.Context) {
	lib := a.library
	header := func(c *ui.Context) {
		p := a.pal
		ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
			ui.Box(c).Size(212, 212).Radius(14).Center().Shadow(0, 18, 40, -10, p.cardShade).TextColor(white).
				LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.72, 0.17, 10), To: ui.Oklch(0.58, 0.22, 350)}).
				Children(func() { ui.Icon(c, iconHeartFill).Size(84, 84) })
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, T("Playlist")).FontSize(12).FontWeight(600).TextColor(p.accent)
				ui.Text(c, a.builtinTitle("liked")).FontSize(30).FontWeight(800).LetterSpacing(-0.6)
				if lib.likedPaged.loaded {
					ui.Text(c, i18n.Songs(len(lib.likedList))).FontSize(13).TextColor(p.muted)
				}
				if len(lib.likedList) > 0 {
					ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() { a.playButtons(c, lib.likedList) })
				}
			})
		})
	}
	if !lib.likedPaged.loaded {
		if lib.likedPaged.err != "" {
			a.centered(c, lib.likedPaged.err, func() { a.loadLikedPage(lib) })
			return
		}
		a.trackSkeleton(c, a.pageShimmer(c), true, header)
		return
	}
	a.trackRows(c, lib.likedList, true, header, func(c *ui.Context) {
		a.pageFoot(c, &lib.likedPaged, func() { a.loadLikedPage(lib) })
		if len(lib.likedList) == 0 {
			a.empty(c, T("Songs you like will show here"))
		}
	})
}

// loadLikedPage loads the next page of the songs the listener likes.
func (a *app) loadLikedPage(lib *library) {
	if lib.likedPaged.loading {
		return
	}
	lib.likedPaged.loading, lib.likedPaged.err = true, ""
	offset := len(lib.likedList)
	if offset == 0 {
		lib.likedAt = time.Now()
	}
	go func() {
		page, err := answered(lib.src.Liked(offset))
		a.post(func() {
			lib.likedPaged.loading = false
			if err != nil {
				lib.likedPaged.err = a.problem(lib, err, T("Couldn't load your liked songs"))
				return
			}
			lib.likedList = append(lib.likedList, page.Tracks...)
			lib.likedPaged.loaded, lib.likedPaged.more = true, page.More && len(page.Tracks) > 0
			if lib.liked == nil {
				lib.liked = map[string]bool{}
			}
			for i := range page.Tracks {
				lib.liked[page.Tracks[i].ID] = true
			}
		})
	}()
}

// freshenLiked asks for the first page of the liked songs anew, a while after
// it was: it takes the place of what's listed, which shows until it comes.
// Songs listed before and not now are asked about again as their hearts show.
func (a *app) freshenLiked(lib *library) {
	if lib.likedFresh || lib.likedPaged.loading || time.Since(lib.likedAt) <= listsFresh {
		return
	}
	lib.likedFresh, lib.likedAt = true, time.Now()
	was := lib.likedList
	who := lib.listener()
	go func() {
		page, err := answered(lib.src.Liked(0))
		a.post(func() {
			lib.likedFresh = false
			// Liked or not in the app meanwhile, or more of it loaded, or
			// forgotten: what's there is newer than what was asked for.
			if err != nil || !sameList(lib.likedList, was) || lib.likedPaged.loading || lib.listener() != who {
				return
			}
			lib.likedList = page.Tracks
			lib.likedPaged.more = page.More && len(page.Tracks) > 0
			if lib.liked == nil {
				lib.liked = map[string]bool{}
			}
			now := make(map[string]bool, len(page.Tracks))
			for i := range page.Tracks {
				now[page.Tracks[i].ID] = true
				lib.liked[page.Tracks[i].ID] = true
			}
			for i := range was {
				if !now[was[i].ID] {
					delete(lib.liked, was[i].ID)
				}
			}
		})
	}()
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(c *ui.Context, tracks []music.Track, covers bool, header func(c *ui.Context), footer ...func(c *ui.Context)) {
	// A song's menu can take it out of the playlist it is listed in.
	var pid string
	if a.route.page == pagePlaylist {
		pid = a.route.id
	}
	top, bottom := a.insets(c)
	// Rows out of view are not built, their marks with them: a list
	// scrolled away from its start or end has content under the bars.
	a.underTop, a.underBottom = true, true
	rows := len(tracks) + 1 + len(footer)
	ui.List(c.Key(a.route), &a.trackList, rows, func(i int) {
		if i == 0 {
			ui.Column(c).Children(func() {
				a.startMark(c)
				header(c)
			})
			return
		}
		if i == rows-1 {
			defer a.endMark(c)
		}
		if i > len(tracks) {
			footer[i-len(tracks)-1](c)
			return
		}
		a.trackRow(c, tracks, i-1, covers, pid)
	}).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0)
}

// sameTrack reports whether two tracks are one: IDs are their source's.
func sameTrack(x, y *music.Track) bool {
	return x != nil && y != nil && x.ID == y.ID && x.Source == y.Source
}

// trackRow is a row of the list tracks, its track i, which plays the list from
// there as it's clicked.
func (a *app) trackRow(c *ui.Context, tracks []music.Track, i int, covers bool, pid string) {
	p := a.pal
	tr := a.displayTrack(&tracks[i])
	w, _ := c.Size()
	// An album's page has no column of the album its songs are on.
	wide := w-navWidth(c) > 820 && a.route.page != pageAlbum
	playing := sameTrack(a.pl.Current(), tr)
	row := ui.ButtonBase(c.Key(tr.ID)).Height(trackRowH).PaddingX(12).Gap(14).Radius(radiusControl).AlignItems(ui.Center).FocusRing(false).Label(tr.Name).
		ContextMenu(a.songItems(tr, pid))
	hovered := row.Hovered()
	bg := ui.Transparent
	switch {
	case playing:
		bg = p.accent.Alpha(0.09)
	case hovered:
		bg = p.hover
	}
	row.Background(row.AnimateColor("bg", bg, motionHover))
	if tr.Unavailable {
		row.Opacity(0.42).Description(T("Unavailable"))
	}
	a.wantLike(tr)
	row.Children(func() {
		// A quiet copper edge marks the song playing without tinting the whole
		// row, so a long list still reads as a list.
		if playing {
			ui.Box(c).Absolute().Left(2).Top(17).Size(3, 18).Radius(2).Background(p.accent)
		}
		ui.Box(c).Width(26).Center().Children(func() {
			switch {
			case playing:
				a.nowPlayingBars(c)
			case hovered && !tr.Unavailable:
				ui.Icon(c, iconPlay).Size(13, 13).TextColor(p.text)
			default:
				ui.Textf(c, "%d", i+1).FontSize(typeCaption).FontFeatures("tnum").TextColor(p.faint)
			}
		})
		if covers {
			a.cover(c, tr.Album.ImageURL, 96, 38, 6)
		}
		ui.Column(c).Grow(3).Basis(0).MinWidth(0).Gap(3).Children(func() {
			name := p.text
			if playing {
				name = p.accent
			}
			ui.Text(c, tr.Name).FontSize(typeBody).FontWeight(weightMedium).TextColor(name).SingleLine()
			if tr.Unavailable {
				ui.Text(c, T("Unavailable")).FontSize(typeCaption).TextColor(p.muted).SingleLine()
			} else {
				a.artistLinks(c, tr, p.muted, p.text).FontSize(typeCaption).SingleLine().Shrink(1).MinWidth(0)
			}
		})
		if wide {
			album := ui.RichText(c).Grow(2).Basis(0).MinWidth(0).FontSize(typeCaption).TextColor(p.muted).SingleLine()
			album.Children(func() {
				if tr.Album.ID == "" || !a.trackLib(tr).can("album") {
					ui.Text(c, tr.Album.Name)
				} else {
					a.link(c.Key("album"), tr.Album.Name, p.muted, p.text, route{page: pageAlbum, src: tr.Source, id: tr.Album.ID})
				}
			})
		}
		// A liked song's heart shows; the others' as the pointer is on them.
		ui.Box(c).Size(32, 32).Center().Children(func() {
			if a.isLiked(tr) || hovered {
				a.likeButton(c.Key("like"), tr, 15, p.muted)
			}
		})
		ui.Text(c, clock(tr.Length())).FontSize(typeCaption).FontFeatures("tnum").TextColor(p.faint).Width(46).TextAlign(ui.End)
	})
	if row.Clicked() && !tr.Unavailable {
		a.pl.PlayTrack(tracks, i)
	}
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars(c *ui.Context) {
	color := a.pal.accent
	ui.Box(c).Size(16, 14).Draw(func(p *ui.Painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, color, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	})
}

// sized names a cover by the size it shows at: the cache keeps it no bigger.
func sized(url string, px int) string {
	if url == "" {
		return ""
	}
	return fmt.Sprintf("%s#%d", url, px)
}
