package app

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	enrich "musme/internal/enrichment"
)

func (a *app) artistGalleryCount(source, artistID string) int {
	if a.enrichment.gallery == nil || source == "" || artistID == "" {
		return 0
	}
	return len(a.enrichment.gallery.List(source, artistID))
}

func (a *app) artistGallery(c *ui.Context, source, artistID string, dark bool) {
	a.prepareEnrichmentGallery()
	var images []enrich.GalleryImage
	if a.enrichment.gallery != nil && source != "" && artistID != "" {
		images = a.enrichment.gallery.List(source, artistID)
	}
	view := ui.Column(c.Key("artist-gallery-" + source + "-" + artistID)).MinHeight(0).Role(ui.RoleRegion).Label(T("Images"))
	if dark {
		view.Grow(1).Basis(0)
	}
	selected := *ui.Local(view, "selected", func() *string { return new(string) })
	content := func() {
		ui.Text(c, Tf("%d images", len(images))).FontSize(11).TextColor(a.galleryMuted(dark))
		if len(images) == 0 {
			empty := ui.Column(c).Center().Gap(6).Padding(40, 0)
			empty.Children(func() {
				ui.Text(c, T("No artist photos yet")).FontSize(16).FontWeight(650).TextColor(a.galleryText(dark))
				ui.Text(c, T("Photos from trusted sources will appear here.")).FontSize(11.5).
					TextColor(a.galleryMuted(dark)).MaxLines(2).LineHeight(1.4).TextAlign(ui.Center)
			})
			return
		}
		if *selected == "" {
			*selected = images[0].ID
		}
		body := ui.Column(c).WidthPercent(100).Gap(16)
		body.Children(func() {
			ui.GridView(c, nil, len(images), 142, 136, func(i int) {
				image := images[i]
				card := ui.ButtonBase(c.Key(galleryImageKey(image))).Column().Height(136).Padding(8).Gap(7).Radius(10).
					AlignItems(ui.Center).FocusRing(false).Label(image.ID).ContextMenu(a.galleryMenu(image))
				if *selected == image.ID {
					card.Border(1, a.galleryAccent(dark)).Background(a.galleryAccent(dark).Alpha(0.12))
				} else if card.Hovered() {
					card.Background(a.galleryText(dark).Alpha(0.07))
				}
				card.Children(func() {
					a.cinemaCover(c, galleryURL(image), 480, 86, 8)
					ui.Text(c, galleryKind(image.Kind)).FontSize(11.5).FontWeight(650).TextColor(a.galleryText(dark)).SingleLine()
					ui.Text(c, image.Provider).FontSize(10).TextColor(a.galleryMuted(dark)).SingleLine()
				})
				if card.Clicked() {
					*selected = image.ID
				}
			}).Gap(10).Padding(2, 2, 8, 2)
			for _, image := range images {
				if image.ID == *selected {
					a.galleryDetails(c, image, dark)
					break
				}
			}
		})
	}
	content()
}

func (a *app) galleryDetails(c *ui.Context, image enrich.GalleryImage, dark bool) {
	text, muted := a.galleryText(dark), a.galleryMuted(dark)
	panel := ui.Row(c.Key(fmt.Sprintf("gallery-details-%s-%s-%s", image.Source, image.ArtistID, image.ID))).WidthPercent(100).MinWidth(0).Gap(18)
	panel.Children(func() {
		size := float32(180)
		if dark {
			size = 160
		}
		a.cinemaCover(c, galleryURL(image), 1000, size, 10)
		details := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4)
		details.Children(func() {
			ui.Text(c, galleryKind(image.Kind)).FontSize(17).FontWeight(750).TextColor(text)
			if image.Creator != "" {
				ui.Text(c, image.Creator).FontSize(12).TextColor(muted).MaxLines(2).LineHeight(1.35)
			}
			actions := ui.Row(c).Gap(8)
			actions.Children(func() {
				heart, favoriteLabel := iconHeart, T("Favorite")
				if image.Favorite {
					heart, favoriteLabel = iconHeartFill, T("Favorited")
				}
				favorite := pillButton(c.Key(fmt.Sprintf("favorite-%s-%s-%s", image.Source, image.ArtistID, image.ID)), heart, favoriteLabel, a.galleryAccent(dark).Alpha(0.13), a.galleryAccent(dark))
				favorite.Disabled(a.enrichment.galleryBusy)
				if favorite.Clicked() {
					a.toggleGalleryFavorite(image, !image.Favorite)
				}
				source := pillButton(c.Key(fmt.Sprintf("gallery-source-%s-%s-%s", image.Source, image.ArtistID, image.ID)), iconGlobe, T("Source"), text.Alpha(0.08), text)
				if source.Clicked() {
					_ = mygo.Shell.OpenExternal(image.SourcePage)
				}
			})
			field := func(label, value string) {
				column := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2)
				column.Children(func() {
					ui.Text(c, label).FontSize(10).FontWeight(700).TextColor(muted)
					ui.Text(c, value).FontSize(11.5).TextColor(text).SingleLine()
				})
			}
			pair := func(firstLabel, firstValue, secondLabel, secondValue string) {
				row := ui.Row(c).Gap(12)
				row.Children(func() {
					field(firstLabel, firstValue)
					field(secondLabel, secondValue)
				})
			}
			pair(T("Source"), image.Provider, T("License"), image.License)
			pair(T("Dimensions"), fmt.Sprintf("%d × %d", image.Width, image.Height), T("Added"), image.AddedAt.Local().Format("2006-01-02"))
		})
	})
}

func (a *app) galleryMenu(image enrich.GalleryImage) func(*ui.Menu) {
	return func(m *ui.Menu) {
		if m.Item(T("Open Full Image")).Chosen() {
			_ = mygo.Shell.OpenExternal(image.URL)
		}
		if m.Item(T("Open Source Page")).Chosen() {
			_ = mygo.Shell.OpenExternal(image.SourcePage)
		}
		if m.Item(T("Copy Source Page")).Chosen() {
			_ = copyText(image.SourcePage)
		}
	}
}

type galleryImageIdentity struct {
	source, artistID, imageID string
}

func galleryImageKey(image enrich.GalleryImage) galleryImageIdentity {
	return galleryImageIdentity{image.Source, image.ArtistID, image.ID}
}

func galleryURL(image enrich.GalleryImage) string {
	if image.ThumbnailURL != "" {
		return image.ThumbnailURL
	}
	return image.URL
}

func galleryKind(kind enrich.GalleryImageKind) string {
	switch kind {
	case enrich.GalleryAvatar:
		return T("Avatar")
	case enrich.GalleryBanner:
		return T("Banner")
	case enrich.GalleryStage:
		return T("Stage")
	default:
		return T("Other")
	}
}

func (a *app) galleryText(dark bool) ui.Color {
	if dark {
		return white
	}
	return a.pal.text
}

func (a *app) galleryMuted(dark bool) ui.Color {
	if dark {
		return white.Alpha(0.55)
	}
	return a.pal.muted
}

func (a *app) galleryAccent(dark bool) ui.Color {
	if dark {
		return cinemaCopper
	}
	return a.pal.accent
}
