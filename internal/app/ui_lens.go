package app

import (
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
)

const lensDelay = 220 * time.Millisecond

type lensItem struct {
	key, title, subtitle, category, image string
	track                                 *music.Track
	action                                func()
	disabled                              bool
}

type lensState struct {
	open            bool
	query, searched string
	input           ui.Handle
	items           []lensItem
	selected        int
	list            ui.ListState
	loading, failed bool
	gen             uint64
	timer           *time.Timer
}

func (a *app) openLens() {
	if a.lens.open {
		a.closeLens()
		return
	}
	a.closeLens()
	a.lens.open = true
	a.lens.query, a.lens.searched = "", ""
	a.lens.items = a.lensCommands("")
	a.lens.selected = 0
	a.lens.list.ScrollTo(0, ui.Start)
}

func (a *app) closeLens() {
	a.lens.gen++
	if a.lens.timer != nil {
		a.lens.timer.Stop()
	}
	a.lens.open, a.lens.timer = false, nil
	a.lens.loading, a.lens.failed = false, false
}

func (a *app) beginLensSearch(query string) {
	l := &a.lens
	l.gen++
	if l.timer != nil {
		l.timer.Stop()
	}
	l.query, l.searched = query, ""
	l.items = a.lensCommands(query)
	l.selected = 0
	l.loading, l.failed = false, false
	if query == "" {
		return
	}
	lib := a.library
	if !lib.can("search") {
		return
	}
	l.loading = true
	gen := l.gen
	l.timer = time.AfterFunc(lensDelay, func() { a.runLensSearch(gen, lib, query) })
}

func (a *app) runLensSearch(gen uint64, lib *library, query string) {
	var found []lensItem
	var failure error
	for _, kind := range []music.SearchKind{music.SearchTracks, music.SearchAlbums, music.SearchArtists, music.SearchPlaylists} {
		res, err := lib.src.Search(query, kind, 0)
		if err != nil {
			if !errors.Is(err, music.ErrUnsupported) {
				failure = err
			}
			continue
		}
		if res == nil {
			continue
		}
		switch kind {
		case music.SearchTracks:
			for _, tr := range res.Tracks[:min(len(res.Tracks), 6)] {
				tr.Source = lib.id
				track := tr
				found = append(found, lensItem{
					key: "track:" + track.ID, title: track.Name, subtitle: track.ArtistNames(),
					category: T("Song"), image: track.Album.ImageURL, track: &track, disabled: track.Unavailable,
					action: func() { a.pl.PlayTrack([]music.Track{track}, 0) },
				})
			}
		case music.SearchAlbums:
			for _, album := range res.Albums[:min(len(res.Albums), 6)] {
				id := album.ID
				subtitle := ""
				if len(album.Artists) > 0 {
					subtitle = album.Artists[0].Name
				}
				found = append(found, lensItem{
					key: "album:" + id, title: album.Name, subtitle: subtitle,
					category: T("Album"), image: album.ImageURL,
					action: func() { a.open(route{page: pageAlbum, src: lib.id, id: id}) },
				})
			}
		case music.SearchArtists:
			for _, artist := range res.Artists[:min(len(res.Artists), 6)] {
				id := artist.ID
				found = append(found, lensItem{
					key: "artist:" + id, title: artist.Name, category: T("Artist"), image: artist.ImageURL,
					action: func() { a.open(route{page: pageArtist, src: lib.id, id: id}) },
				})
			}
		case music.SearchPlaylists:
			for _, playlist := range res.Playlists[:min(len(res.Playlists), 6)] {
				id := playlist.ID
				found = append(found, lensItem{
					key: "playlist:" + id, title: playlist.Name, subtitle: playlist.Owner,
					category: T("Playlist"), image: playlist.ImageURL,
					action: func() { a.open(route{page: pagePlaylist, src: lib.id, id: id}) },
				})
			}
		}
	}
	seen := make(map[string]bool, len(found))
	unique := found[:0]
	for _, item := range found {
		if !seen[item.key] {
			seen[item.key] = true
			unique = append(unique, item)
		}
	}
	found = unique
	a.post(func() {
		l := &a.lens
		if !l.open || l.gen != gen || l.query != query || a.library != lib {
			return
		}
		l.timer, l.loading, l.searched = nil, false, query
		l.failed = failure != nil
		l.items = append(a.lensCommands(query), found...)
		l.selected = min(l.selected, max(0, len(l.items)-1))
	})
}

func (a *app) lensCommands(query string) []lensItem {
	matches := func(title, category string) bool {
		return query == "" || lensMatch(title, query) || lensMatch(category, query)
	}
	var items []lensItem
	add := func(key, title, subtitle, category string, action func()) {
		if matches(title, category) {
			items = append(items, lensItem{key: key, title: title, subtitle: subtitle, category: category, action: action})
		}
	}
	if query != "" {
		q := query
		add("search", Tf("Search for “%s”", q), T("Search all supported result types"), T("Search"), func() {
			a.searchFor(route{page: pageSearch, src: a.id, query: q, kind: music.SearchTracks})
		})
	}
	add("vault", T("Open Music Library"), T("Browse your songs, lyrics and covers"), T("Navigation"), func() {
		a.open(route{page: pageVault})
	})
	if a.pl.Current() != nil {
		add("signal", T("Show Playback Details"), T("Measured playback details"), T("Navigation"), func() {
			a.nowPlaying, a.signalOpen = true, true
		})
		add("queue", T("Open Queue"), T("Playback queue"), T("Navigation"), a.openQueueDrawer)
		add("play", T("Play/Pause"), T("Playback"), T("Playback"), a.pl.TogglePlay)
		if len(a.pl.Queue()) > 0 {
			add("next", T("Next"), T("Playback"), T("Playback"), a.pl.Next)
			add("previous", T("Previous"), T("Playback"), T("Playback"), a.pl.Prev)
		}
	}
	for _, section := range []struct{ id, title string }{
		{"general", T("General")}, {"playback", T("Playback")}, {"cache", T("Cache")},
		{"experiments", T("musme Lab")}, {"library", T("Music Library")},
	} {
		id, title := section.id, section.title
		add("settings:"+id, title, T("Settings"), T("Settings"), func() {
			a.settingsPage, a.settingsQuery = id, ""
			a.openSettings()
		})
	}
	if a.updates {
		add("settings:updates", T("Updates"), T("Settings"), T("Settings"), func() {
			a.settingsPage, a.settingsQuery = "updates", ""
			a.openSettings()
		})
	}
	if a.captionsShown() && a.anyCan("shows") {
		add("settings:podcasts", T("Podcasts"), T("Settings"), T("Settings"), func() {
			a.settingsPage, a.settingsQuery = "podcasts", ""
			a.openSettings()
		})
	}
	return items
}

func lensMatch(text, query string) bool {
	_, at := lensMatchRange(text, query)
	return at >= 0
}

func lensMatchRange(text, query string) ([]rune, int) {
	needle, haystack := []rune(query), []rune(text)
	if len(needle) == 0 || len(needle) > len(haystack) {
		return nil, -1
	}
	for start := 0; start+len(needle) <= len(haystack); start++ {
		if strings.EqualFold(string(haystack[start:start+len(needle)]), query) {
			return haystack, start
		}
	}
	return nil, -1
}

func (a *app) executeLens() {
	l := &a.lens
	if l.selected < 0 || l.selected >= len(l.items) || l.items[l.selected].disabled {
		return
	}
	action := l.items[l.selected].action
	a.closeLens()
	action()
}

// lensView is the app-wide native search and command panel.
func (a *app) lensView(c *ui.Context) {
	if !a.lens.open {
		return
	}
	p := a.pal
	dialog := ui.DialogBase(c.Key("lens"), &a.lens.open, func(backdrop, panel ui.Element) {
		w, h := c.Size()
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(min(640, w-32)).Height(min(600, h-32)).Padding(14).Gap(12).
			Background(p.surface).Border(1, p.hairline).Radius(16).
			Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.38))
		panel.OnShortcut(ui.Cmd, ui.KeyK, a.closeLens)
		panel.OnShortcut(0, ui.KeyUp, func() {
			a.lens.selected = max(0, a.lens.selected-1)
			a.lens.list.ScrollIntoView(a.lens.selected)
		})
		panel.OnShortcut(0, ui.KeyDown, func() {
			a.lens.selected = min(max(0, len(a.lens.items)-1), a.lens.selected+1)
			a.lens.list.ScrollIntoView(a.lens.selected)
		})
		ui.Row(c).Height(46).Radius(10).Border(1, p.hairline).Background(p.bg).PaddingX(13).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconSearch).Size(17, 17).TextColor(p.muted)
			in := ui.TextInputBase(c.Key("lens-input"), &a.lens.query).Bind(&a.lens.input).Grow(1).MinWidth(0).
				Placeholder(T("Search music and commands")).Label(T("Lens Search")).FontSize(15).AutoFocus()
			in.OnChange(func() { a.beginLensSearch(strings.TrimSpace(a.lens.query)) })
			in.OnSubmit(a.executeLens)
			shortcut := "Ctrl K"
			if runtime.GOOS == "darwin" {
				shortcut = "⌘K"
			}
			ui.Text(c, shortcut).FontSize(11).TextColor(p.faint)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, iconLens).Size(15, 15).TextColor(p.accent)
			ui.Text(c, T("Lens")).FontSize(12).FontWeight(700).TextColor(p.accent)
			ui.Text(c, T("Search music and commands")).FontSize(12).TextColor(p.muted)
		})
		a.lens.list.Key = func(row int) any {
			if row < 0 || row >= len(a.lens.items) {
				return row
			}
			return a.lens.items[row].key
		}
		ui.List(c.Key("lens-results"), &a.lens.list, len(a.lens.items), func(row int) {
			item := &a.lens.items[row]
			selected := row == a.lens.selected
			button := ui.ButtonBase(c.Key(item.key)).Height(56).PaddingX(10).Gap(11).Radius(9).AlignItems(ui.Center).FocusRing(false).Label(item.title)
			if item.track != nil {
				button.ContextMenu(a.songItems(item.track, ""))
			}
			if selected {
				button.Background(p.accent.Alpha(0.13))
			} else if button.Hovered() {
				button.Background(p.hover)
			}
			if item.disabled {
				button.Opacity(0.45).Description(T("Unavailable"))
			}
			button.Children(func() {
				if item.image != "" {
					a.cover(c, item.image, 72, 36, 5)
				} else {
					ui.Box(c).Size(36, 36).Center().Radius(8).Background(p.press).Children(func() {
						ui.Icon(c, iconSearch).Size(15, 15).TextColor(p.muted)
					})
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					a.lensMatchText(c, item.title, a.lens.query)
					if item.subtitle != "" {
						ui.Text(c, item.subtitle).FontSize(11.5).TextColor(p.muted).SingleLine()
					}
					if item.disabled {
						ui.Text(c, T("Unavailable")).FontSize(11.5).TextColor(p.muted).SingleLine()
					}
				})
				ui.Text(c, item.category).FontSize(10.5).TextColor(p.faint).SingleLine()
			})
			if button.Clicked() && !item.disabled {
				a.lens.selected = row
				a.executeLens()
			}
		}).Grow(1).MinHeight(0).Gap(2)
		if len(a.lens.items) == 0 {
			if a.lens.loading {
				a.empty(c, T("Searching…"))
			} else if a.lens.failed {
				ui.Text(c, T("The search failed. Try again.")).Role(ui.RoleAlert).
					FontSize(13).TextColor(p.danger).Padding(40, 0).AlignSelf(ui.Center)
			} else {
				a.empty(c, T("Nothing found"))
			}
		} else if a.lens.loading {
			ui.Text(c, T("Searching…")).FontSize(11.5).TextColor(p.muted)
		} else if a.lens.failed {
			ui.Text(c, T("The search failed. Try again.")).Role(ui.RoleAlert).FontSize(11.5).TextColor(p.danger)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(14).Children(func() {
			ui.Text(c, "↑ ↓").FontSize(11).TextColor(p.faint)
			ui.Text(c, T("Navigate")).FontSize(11).TextColor(p.muted)
			ui.Text(c, "Enter").FontSize(11).TextColor(p.faint)
			ui.Text(c, T("Open")).FontSize(11).TextColor(p.muted)
			ui.Text(c, "Esc").FontSize(11).TextColor(p.faint)
			ui.Text(c, T("Close")).FontSize(11).TextColor(p.muted)
		})
	})
	if dialog.Dismissed() {
		a.closeLens()
	}
}

func (a *app) lensMatchText(c *ui.Context, text, query string) {
	query = strings.TrimSpace(query)
	if query == "" || !lensMatch(text, query) {
		ui.Text(c, text).FontSize(13.5).FontWeight(600).SingleLine()
		return
	}
	rich := ui.RichText(c).MinWidth(0).SingleLine()
	rich.Children(func() {
		runes, at := lensMatchRange(text, query)
		width := len([]rune(query))
		if at > 0 {
			ui.Text(c, string(runes[:at])).FontSize(13.5).FontWeight(600)
		}
		ui.Text(c, string(runes[at:at+width])).FontSize(13.5).FontWeight(700).Background(a.pal.accent.Alpha(0.18))
		if at+width < len(runes) {
			ui.Text(c, string(runes[at+width:])).FontSize(13.5).FontWeight(600)
		}
	})
}
