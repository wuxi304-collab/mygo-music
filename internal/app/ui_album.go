package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"musme/internal/i18n"
	"musme/internal/music"
)

// albumData is what the app has of an album.
type albumData struct {
	album   *music.AlbumPage
	loading bool
	saving  bool
	err     string
	ready   []func([]music.Track)
}

func (a *app) loadAlbum(lib *library, id string, ready ...func([]music.Track)) {
	d := lib.albums[id]
	if d == nil {
		d = &albumData{}
		lib.albums[id] = d
	}
	if d.album != nil {
		for _, fn := range ready {
			fn(d.album.Tracks)
		}
		return
	}
	if len(ready) > 0 {
		d.ready = append(d.ready, ready...)
	}
	if d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		al, err := answered(lib.src.Album(id))
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = a.problem(lib, err, T("Couldn't load this album"))
				if len(d.ready) > 0 {
					a.actionFailed(lib, err, T("Couldn't load this album"))
				}
				d.ready = nil
				return
			}
			d.album = al
			callbacks := d.ready
			d.ready = nil
			for _, fn := range callbacks {
				fn(al.Tracks)
			}
		})
	}()
}

func (a *app) playAlbum(lib *library, al *music.Album) {
	a.loadAlbum(lib, al.ID, func(tracks []music.Track) {
		a.pl.PlayQueue(tracks, firstPlayable(tracks))
	})
}

func (a *app) queueAlbum(lib *library, al *music.Album, next bool) {
	a.loadAlbum(lib, al.ID, func(tracks []music.Track) {
		if next {
			a.pl.PlayNext(tracks)
			a.toast = T("Playing next")
			return
		}
		if a.pl.Enqueue(tracks) > 0 {
			a.toast = T("Added to queue")
		}
	})
}

func (a *app) albumMenu(lib *library, al *music.Album) func(*ui.Menu) {
	return func(m *ui.Menu) {
		if m.Item(T("Play Album")).Chosen() {
			a.playAlbum(lib, al)
		}
		if m.Item(T("Play Album Next")).Chosen() {
			a.queueAlbum(lib, al, true)
		}
		if m.Item(T("Add Album to Queue")).Chosen() {
			a.queueAlbum(lib, al, false)
		}
		if lib.can("saveAlbum") {
			m.Separator()
			label := T("Save Album")
			if al.Saved {
				label = T("Unsave Album")
			}
			if m.Item(label).Chosen() {
				a.toggleCardAlbumSaved(lib, al)
			}
		}
		if m.Item(T("Open Album")).Chosen() && lib.can("album") {
			a.openPage(route{page: pageAlbum, src: lib.id, id: al.ID})
		}
	}
}

func (a *app) albumPage(c *ui.Context) {
	id := a.route.id
	lib := a.library
	d := a.albums[id]
	if d == nil {
		a.loadAlbum(lib, id)
		d = a.albums[id]
	}
	if d.album == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadAlbum(lib, id) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, false, func(c *ui.Context) { a.playlistHeaderSkeleton(c, s) })
		return
	}
	a.trackRows(c, d.album.Tracks, false, func(c *ui.Context) { a.albumHeader(c, d) })
}

func (a *app) albumHeader(c *ui.Context, d *albumData) {
	p := a.pal
	lib := a.library
	al := &d.album.Album
	tracks := d.album.Tracks
	ui.Row(c).Gap(space6).AlignItems(ui.End).Padding(0, 0, 26, 0).Children(func() {
		ui.Box(c).Size(212, 212).Radius(radiusHero).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, al.ImageURL, 600, radiusHero)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space2).Children(func() {
			ui.Text(c, T("Album")).FontSize(typeCaption).FontWeight(weightSemibold).LetterSpacing(0.6).TextColor(p.accent)
			ui.Text(c, al.Name).FontSize(typePageTitle).FontWeight(weightBold).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(c).FontSize(typeCaption).TextColor(p.muted).Children(func() {
				for i, ar := range al.Artists {
					if i > 0 {
						ui.Text(c, ", ")
					}
					if ar.ID != "" && a.can("artist") {
						a.link(c.Key(i), ar.Name, p.muted, p.text, route{page: pageArtist, id: ar.ID})
					} else {
						ui.Text(c, ar.Name)
					}
				}
				meta := []string{i18n.Songs(len(tracks))}
				if al.Released != "" {
					meta = append([]string{al.Released}, meta...)
				}
				sep := ""
				if len(al.Artists) > 0 {
					sep = " · "
				}
				ui.Text(c, sep+strings.Join(meta, " · "))
			})
			ui.Row(c).Gap(10).Margin(space3, 0, 0, 0).Children(func() {
				a.playButtons(c, tracks)
				if lib.can("saveAlbum") {
					icon, label := iconPlus, TC("Save", "library")
					if al.Saved {
						icon, label = iconCheck, T("Saved")
					}
					if pillButton(c.Key("save"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
						a.toggleAlbumSaved(lib, d)
					}
				}
			})
		})
	})
}

// toggleAlbumSaved saves an album or lets it go, at once in the app and then
// with its source, going back if it refuses.
func (a *app) toggleAlbumSaved(lib *library, d *albumData) {
	a.setAlbumSaved(lib, &d.album.Album, !d.album.Album.Saved, d)
}

func (a *app) toggleCardAlbumSaved(lib *library, al *music.Album) {
	d := lib.albums[al.ID]
	if d == nil {
		d = &albumData{}
		lib.albums[al.ID] = d
	}
	a.setAlbumSaved(lib, al, !al.Saved, d)
}

func (a *app) setAlbumSaved(lib *library, al *music.Album, save bool, d *albumData) {
	if lib.signedOut() {
		a.promptSignIn(lib)
		return
	}
	if d.saving || !lib.can("saveAlbum") {
		return
	}
	was := al.Saved
	al.Saved, d.saving = save, true
	id := al.ID
	a.updateAlbumSaved(lib, id, save)
	go func() {
		err := lib.src.SaveAlbum(id, save)
		a.post(func() {
			d.saving = false
			if err != nil {
				if d.album != nil {
					d.album.Album.Saved = was
				}
				al.Saved = was
				a.updateAlbumSaved(lib, id, was)
				a.actionFailed(lib, err, T("That didn't work. Try again later."))
				return
			}
			if d.album != nil {
				d.album.Album.Saved = save
			}
			// Their page lists it, or doesn't, once it loads anew.
			lib.savedAlbums, lib.savedAlbumsPaged = nil, paged{}
			if a.route.page == pageSavedAlbums && a.route.src == lib.id {
				a.loadSavedAlbums(lib)
			}
		})
	}()
}

// updateAlbumSaved keeps every cached card and its open album page in sync.
func (a *app) updateAlbumSaved(lib *library, id string, saved bool) {
	update := func(albums []music.Album) {
		for i := range albums {
			if albums[i].ID == id {
				albums[i].Saved = saved
			}
		}
	}
	sections := func(list []music.Section) {
		for i := range list {
			update(list[i].Albums)
		}
	}
	if d := lib.albums[id]; d != nil && d.album != nil {
		d.album.Album.Saved = saved
	}
	for _, d := range lib.artists {
		if d.page != nil {
			update(d.page.Albums)
		}
	}
	for _, d := range lib.browses {
		if d.page != nil {
			sections(d.page.Sections)
		}
	}
	for _, d := range lib.searches {
		update(d.res.Albums)
	}
	update(lib.savedAlbums)
	if lib == a.library && a.home != nil {
		sections(a.home.Sections)
	}
}

// loadSavedAlbums loads the next page of the albums the listener saved.
func (a *app) loadSavedAlbums(lib *library) {
	if lib.savedAlbumsPaged.loading {
		return
	}
	lib.savedAlbumsPaged.loading, lib.savedAlbumsPaged.err = true, ""
	offset := len(lib.savedAlbums)
	go func() {
		page, err := answered(lib.src.SavedAlbums(offset))
		a.post(func() {
			lib.savedAlbumsPaged.loading = false
			if err != nil {
				lib.savedAlbumsPaged.err = a.problem(lib, err, T("Couldn't load your albums"))
				return
			}
			lib.savedAlbums = append(lib.savedAlbums, page.Albums...)
			lib.savedAlbumsPaged.loaded, lib.savedAlbumsPaged.more = true, page.More && len(page.Albums) > 0
		})
	}()
}

// savedAlbumsPage lists the albums the listener saved.
func (a *app) savedAlbumsPage(c *ui.Context) {
	lib := a.library
	a.scrollPage(c, func() {
		ui.Box(c).PaddingX(12).Children(func() { a.heading(c, a.builtinTitle("savedAlbums"), "") })
		ui.Box(c).PaddingX(12).Children(func() { a.albumGrid(c, lib.savedAlbums) })
		a.pageFoot(c, &lib.savedAlbumsPaged, func() { a.loadSavedAlbums(lib) })
		if lib.savedAlbumsPaged.loaded && len(lib.savedAlbums) == 0 {
			a.empty(c, T("Albums you save will show here"))
		}
	})
}

type albumIdentity struct {
	source string
	id     string
}

// albumGrid shows albums as cards, each opening its page.
func (a *app) albumGrid(c *ui.Context, albums []music.Album) {
	ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
		for i := range albums {
			a.albumCard(c.Key(albumIdentity{a.library.id, albums[i].ID}), &albums[i])
		}
	})
}

// artistNames joins the names of an album's artists.
func artistNames(artists []music.Artist) string {
	names := make([]string, len(artists))
	for i, ar := range artists {
		names[i] = ar.Name
	}
	return strings.Join(names, ", ")
}

// albumCard is an album's cover, lifting under the pointer, with playback and
// source-supported library actions without opening its page.
func (a *app) albumCard(c *ui.Context, al *music.Album) {
	item := *al
	al = &item
	lib := a.library
	p := a.pal
	var play func()
	var menu func(*ui.Menu)
	titleTrailing := func() {}
	if lib.can("album") {
		play = func() { a.playAlbum(lib, al) }
		menu = a.albumMenu(lib, al)
		titleTrailing = func() {
			more := iconButton(c.Key("more"), iconMore, 16, p.muted, T("More"))
			more.Menu(a.albumMenu(lib, al)).Shrink(0).Margin(0, 0, 0, -4)
		}
	}
	var meta []string
	if a.route.page != pageArtist && len(al.Artists) > 0 {
		meta = append(meta, artistNames(al.Artists))
	}
	if len(al.Released) >= 4 {
		meta = append(meta, al.Released[:4])
	}
	if a.coverCardShell(c, coverCardContent{
		name: al.Name, cover: al.ImageURL, subtitle: strings.Join(meta, " · "), subtitleAlways: true, gap: 8,
		play: play, menu: menu, titleTrailing: titleTrailing,
	}) && lib.can("album") {
		a.openPage(route{page: pageAlbum, src: lib.id, id: al.ID})
	}
}
