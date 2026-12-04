package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// labFeature is one Lab row. Status rows deliberately have no switch: Signal,
// Vault and plugin verification describe features that are already available.
type labFeature struct {
	id, label, desc string
	icon            *ui.SVG
	badges          []string
	badgeKind       labBadgeKind
	highlight       bool
	advanced        bool
	control         func()
}

type labBadgeKind uint8

const (
	labBadgeBeta labBadgeKind = iota
	labBadgeRecommended
	labBadgePower
	labBadgeDevelopment
	labBadgePolicy
)

type labGroup struct {
	id, title, desc string
	icon            *ui.SVG
	features        []labFeature
}

func (a *app) labFeatureGroups(c *ui.Context) []labGroup {
	s := &a.settings
	feature := func(id, label, desc string, icon *ui.SVG, badges []string, kind labBadgeKind, control func()) labFeature {
		return labFeature{id: id, label: label, desc: desc, icon: icon, badges: badges, badgeKind: kind, control: control}
	}
	advancedFeature := func(id, label, desc string, icon *ui.SVG, badges []string, kind labBadgeKind, control func()) labFeature {
		f := feature(id, label, desc, icon, badges, kind, control)
		f.advanced = true
		return f
	}

	playback := []labFeature{
		feature("low-power", T("Energy Saver"), T("Pause decorative motion, fog, smoke, sparks and cover morphs. Playback and seeking keep working."), iconPulse, nil, labBadgeBeta, func() {
			if ui.Switch(c.Key("low-power"), &s.LowPower).Label(T("Energy Saver")).Changed() {
				if s.LowPower {
					a.pauseEnrichmentIdle(T("Idle maintenance paused by Energy Saver"))
					a.pauseAutomaticEnrichment(T("Waiting for Energy Saver to be turned off"))
				} else {
					a.scheduleEnrichmentIdle(enrichmentIdleDelay)
					a.resumeAutomaticEnrichment()
				}
				a.changed()
			}
		}),
		feature("smoke", T("Smoke on the Progress Bar"), T("Light trails follow the real progress and measured levels. Uses a little more power."), iconPulse, []string{"Beta", T("High Power")}, labBadgePower, func() {
			if ui.Switch(c.Key("smoke"), &s.Smoke).Label(T("Smoke on the Progress Bar")).Disabled(s.LowPower).Changed() {
				a.changed()
			}
		}),
		feature("grow-from-cover", T("Grow From the Cover"), T("Now Playing grows from the player bar cover and returns to it."), iconCover, []string{"Beta"}, labBadgeBeta, func() {
			if ui.Switch(c.Key("grow-from-cover"), &s.GrowFromCover).Label(T("Grow From the Cover")).Disabled(s.LowPower).Changed() {
				a.changed()
			}
		}),
		feature("fog", T("Fog Backdrop"), T("Fog moves with measured bass while music plays. Uses more power."), iconFlow, []string{"Beta", T("High Power")}, labBadgePower, func() {
			if ui.Switch(c.Key("fog"), &s.Fog).Label(T("Fog Backdrop")).Disabled(s.LowPower).Changed() {
				a.changed()
			}
		}),
		feature("signal", T("Playback Details"), T("See the current song, sound quality and output device."), iconSignal, []string{T("Recommended")}, labBadgeRecommended, func() {
			if ui.Button(c.Key("open-signal"), T("View Details")).Clicked() {
				a.nowPlaying, a.signalOpen = true, true
				a.homeSignalOpen, a.volumeOpen = false, false
				a.showMain()
				a.redraw()
			}
		}),
		func() labFeature {
			f := feature("lyrics-stage", T("Lyrics Stage"), T("Word-by-word lyrics with dynamic highlighting and immersive stage styles."), iconLyrics, []string{"Beta", T("Recommended")}, labBadgeRecommended, func() {
				if ui.Switch(c.Key("lyrics-stage"), &s.LyricsStage).Label(T("Lyrics Stage")).Changed() {
					a.changed()
				}
			})
			f.highlight = true
			return f
		}(),
		advancedFeature("stage-sparks", T("Stage Sparks"), T("Short sparks mark sung words. They stop while paused or in Energy Saver."), iconLab, nil, labBadgeBeta, func() {
			if ui.Switch(c.Key("stage-sparks"), &s.StageSparks).Label(T("Stage Sparks")).Disabled(s.LowPower).Changed() {
				a.changed()
			}
		}),
		advancedFeature("lyrics-size", T("Lyrics Size"), T("Reading size for timed lyrics and the stage."), iconLyrics, nil, labBadgeBeta, func() {
			labels := []string{T("Small"), T("Medium"), T("Large")}
			sizes := []int{24, 30, 38}
			at := 1
			for i, size := range sizes {
				if lyricsReadingSize(s.LyricsSize) == size {
					at = i
				}
			}
			if i, ok := choice(c, "lyrics-size", T("Lyrics Size"), labels, at); ok {
				s.LyricsSize = sizes[i]
				a.changed()
			}
		}),
		advancedFeature("lyrics-align", T("Lyrics Alignment"), T("Automatic keeps each stage style's composition; left and center override it."), iconLyrics, nil, labBadgeBeta, func() {
			aligns := []string{"", "start", "center"}
			labels := []string{T("Automatic"), T("Left"), T("Center")}
			at := 0
			for i, align := range aligns {
				if s.LyricsAlign == align {
					at = i
				}
			}
			if i, ok := choice(c, "lyrics-align", T("Lyrics Alignment"), labels, at); ok {
				s.LyricsAlign = aligns[i]
				a.changed()
			}
		}),
		advancedFeature("translation-only", T("Translation Only"), T("Show the translation in place of the original when a song has one."), iconLens, nil, labBadgeBeta, func() {
			if ui.Switch(c.Key("translation-only"), &s.LyricsTranslationOnly).Label(T("Translation Only")).Changed() {
				a.changed()
			}
		}),
	}

	library := []labFeature{
		feature("library-audit", T("Library Check"), T("Find missing lyrics, covers and possible duplicate songs."), iconDatabase, []string{"Beta"}, labBadgeBeta, func() {
			if ui.Button(c.Key("open-vault"), T("Open Library")).Clicked() {
				a.open(route{page: pageVault})
			}
		}),
	}

	// These are status rows, not experiments: security mechanisms cannot be
	// switched off here, and Track Identity describes an established
	// identity rather than offering a migration the listener could decline.
	extensions := []labFeature{
		feature("plugin-verification", T("Plugin File Checks"), T("Installed plugin files are checked before use."), iconShield, []string{T("Recommended")}, labBadgePolicy, func() {
			enabled := true
			ui.Switch(c.Key("plugin-verification"), &enabled).Label(T("Plugin File Checks")).Disabled(true).
				Description(T("Always On"))
		}),
		feature("stable-track-id", T("Track Identity"), T("Track files keep their identity across scans and moves."), iconShield, nil, labBadgePolicy, func() {
			enabled := false
			ui.Switch(c.Key("stable-track-id"), &enabled).Label(T("Track Identity")).Disabled(true).
				Description(T("Managed automatically"))
		}),
		feature("secret-storage", T("Account Security"), T("Plugin sign-in details are protected in your system's secure storage."), iconShield, nil, labBadgePolicy, func() {
			enabled := true
			ui.Switch(c.Key("secret-storage"), &enabled).Label(T("Account Security")).Disabled(true).
				Description(T("Always On"))
		}),
	}

	return []labGroup{
		{id: "playback-visual", title: T("Playback and Visual"), desc: T("A more immersive way to hear and see music"), icon: iconPulse, features: playback},
		{id: "library-data", title: T("Library and Data"), desc: T("Keep your music library reliable for the long term"), icon: iconDatabase, features: library},
		{id: "extensions-security", title: T("Extensions and Security"), desc: T("Open capabilities with safety and control"), icon: iconShield, features: extensions},
	}
}

// labRows keeps Lab searchable without drawing its custom page.
func (a *app) labRows(c *ui.Context, row settingsRow, block settingsBlock) {
	for _, group := range a.labFeatureGroups(c) {
		for _, feature := range group.features {
			row(feature.label, feature.desc, feature.control)
		}
	}
	if block != nil {
		block(T("Lab preview and experimental defaults"), func() {})
	}
}

func (a *app) labSettings(c *ui.Context, p palette) {
	w, _ := c.Size()
	wide := w >= 1000
	ui.Column(c.Key("lab")).Fill().Gap(22).Children(func() {
		a.labHeading(c, p)
		var content ui.Element
		if wide {
			content = ui.Row(c.Key("lab-content")).AlignItems(ui.Start).Gap(24)
		} else {
			content = ui.Column(c.Key("lab-content")).AlignItems(ui.Stretch).Gap(22)
		}
		content.Children(func() {
			controls := ui.Column(c.Key("lab-controls")).Gap(18).MinWidth(0)
			if wide {
				controls.Width(420).Shrink(0)
			} else {
				controls.FillWidth()
			}
			controls.Children(func() {
				for _, group := range a.labFeatureGroups(c) {
					a.labGroup(c, p, group)
				}
			})

			preview := ui.Column(c.Key("lab-preview-column")).Gap(14).MinWidth(0)
			if wide {
				preview.Grow(1).Basis(0)
			} else {
				preview.FillWidth()
			}
			preview.Children(func() {
				a.labPreview(c, p)
				a.labTypeAndEffects(c, p)
				reset := ui.Button(c.Key("reset-lab"), T("Restore Lab Defaults")).AlignSelf(ui.End)
				if reset.Clicked() {
					resetLabSettings(&a.settings)
					a.settings.LyricsStage = false
					a.changed()
				}
			})
		})
		a.labUsageWarning(c, p)
	})
}

func (a *app) labHeading(c *ui.Context, p palette) {
	ui.Column(c.Key("lab-heading")).Gap(10).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(42, 42).Radius(12).Background(p.selection).Center().Children(func() {
				ui.Icon(c, iconFlask).Size(23, 23).TextColor(p.accent)
			})
			ui.Text(c, T("Experiments")).FontSize(27).FontWeight(750).LetterSpacing(-0.5).Grow(1).Shrink(1).MinWidth(0)
			labBadge(c, "Beta", labBadgeBeta)
			labBadge(c, T("High Power"), labBadgePower)
		})
		ui.Text(c, T("Preview new playback and visual experiences.")).FontSize(12.5).TextColor(p.muted).LineHeight(1.5)
	})
}

func (a *app) labGroup(c *ui.Context, p palette, group labGroup) {
	ui.Column(c.Key("lab-group-"+group.id)).Radius(14).Background(p.surface).Border(1, p.hairline).Clip().Children(func() {
		ui.Row(c).Padding(16, 17, 13, 17).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, group.icon).Size(16, 16).TextColor(p.accent)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, group.title).FontSize(14).FontWeight(700)
				ui.Text(c, group.desc).FontSize(10.5).TextColor(p.muted).LineHeight(1.35)
			})
		})
		ui.Box(c).Height(1).Background(p.hairline)
		disclosed := false
		for _, feature := range group.features {
			if feature.advanced && !disclosed {
				disclosed = true
				a.labAdvancedDisclosure(c, p)
			}
			if feature.advanced && !a.labAdvanced {
				continue
			}
			a.labFeatureView(c, p, feature)
		}
	})
}

func (a *app) labAdvancedDisclosure(c *ui.Context, p palette) {
	label := T("Advanced Lyrics Options")
	if a.labAdvanced {
		label = T("Hide Advanced Lyrics Options")
	}
	b := ui.ButtonBase(c.Key("lab-advanced")).Padding(12, 15).Gap(8).AlignItems(ui.Center).Label(label).BorderWidth(0, 0, 1, 0).BorderColor(p.hairline)
	if b.Hovered() {
		b.Background(p.hover)
	}
	b.Children(func() {
		ui.Icon(c, iconUpDown).Size(14, 14).TextColor(p.muted)
		ui.Text(c, label).FontSize(11.5).FontWeight(650).TextColor(p.accent).Grow(1)
	})
	if b.Clicked() {
		a.labAdvanced = !a.labAdvanced
	}
}

func (a *app) labFeatureView(c *ui.Context, p palette, feature labFeature) {
	row := ui.Row(c.Key("lab-feature-"+feature.id)).Padding(13, 15).Gap(12).AlignItems(ui.Center).MinHeight(68)
	if feature.highlight {
		row.Background(p.selection)
	}
	row.Children(func() {
		ui.Box(c).Size(35, 35).Radius(10).Background(p.hover).Center().Children(func() {
			ui.Icon(c, feature.icon).Size(18, 18).TextColor(p.accent)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(5).Children(func() {
			ui.Row(c).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, feature.label).FontSize(12.5).FontWeight(650).Shrink(1).MinWidth(0)
				for _, badge := range feature.badges {
					labBadge(c, badge, feature.badgeKind)
				}
			})
			ui.Text(c, feature.desc).FontSize(10.5).TextColor(p.muted).LineHeight(1.45)
		})
		ui.Box(c).Shrink(0).Children(func() { feature.control() })
	})
}

func labBadge(c *ui.Context, text string, kind labBadgeKind) {
	fg, bg := pForBadge(c, kind)
	ui.Row(c).Padding(2, 7).Radius(999).Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(9).FontWeight(750).TextColor(fg).SingleLine()
	})
}

func pForBadge(c *ui.Context, kind labBadgeKind) (fg, bg ui.Color) {
	p := paletteFor(c.Theme())
	switch kind {
	case labBadgeRecommended:
		return p.success, p.success.Alpha(0.11)
	case labBadgePower:
		return p.warning, p.warning.Alpha(0.11)
	case labBadgeDevelopment:
		return p.muted, p.hover
	case labBadgePolicy:
		return p.success, p.success.Alpha(0.11)
	default:
		return p.onSelection, p.selection
	}
}

// labTypeAndEffects shows the numbers the app's type and motion are built
// from, at their real sizes, beside the ink desktop lyrics choose over a
// wallpaper. It is a specimen: it reads the same tokens the views use, so a
// change to them shows here without another list to keep in step.
func (a *app) labTypeAndEffects(c *ui.Context, p palette) {
	card := ui.Column(c.Key("lab-type-effects")).Radius(16).Background(p.surface).Border(1, p.hairline).Clip().
		Role(ui.RoleRegion).Label(T("Type and Motion"))
	card.Children(func() {
		ui.Row(c).Padding(13, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconLens).Size(15, 15).TextColor(p.muted)
			ui.Text(c, T("Type and Motion")).FontSize(typeCaption).FontWeight(weightBold).Grow(1)
			labBadge(c, T("Tokens"), labBadgeBeta)
		})
		ui.Box(c).Height(1).Background(p.hairline)
		ui.Column(c).Padding(14, 16, 15).Gap(11).Children(func() {
			ui.Text(c, T("Type scale")).FontSize(typeMicro).FontWeight(weightBold).TextColor(p.faint).LetterSpacing(0.4)
			for _, row := range []struct {
				name, sample string
				size         float32
				weight       int
			}{
				{T("Page title"), T("Music for the long way home"), typePageTitle, weightBold},
				{T("Section"), T("Recently played"), typeSection, weightBold},
				{T("Body"), T("A song, its artist and its album"), typeBody, weightRegular},
				{T("Caption"), T("Added yesterday · 3:49"), typeCaption, weightRegular},
				{T("Micro"), T("HIGH QUALITY · FLAC"), typeMicro, weightSemibold},
				{T("Lyrics"), T("Wind moves through the old streets"), float32(lyricsReadingSize(a.settings.LyricsSize)), 800},
			} {
				ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
					ui.Text(c, row.sample).FontSize(row.size).FontWeight(row.weight).TextColor(p.text).
						SingleLine().Shrink(1).MinWidth(0)
					ui.Textf(c, "%g", row.size).FontSize(9).FontFeatures("tnum").TextColor(p.faint).Shrink(0)
				})
			}
			ui.Box(c).Height(1).Background(p.hairline).Margin(0, 0, 1, 0)

			ui.Text(c, T("Motion")).FontSize(typeMicro).FontWeight(weightBold).TextColor(p.faint).LetterSpacing(0.4)
			for _, row := range []struct {
				name string
				at   time.Duration
			}{
				{T("Hover"), motionHoverDuration},
				{T("Selection"), motionSelectDuration},
				{T("Drawer"), motionDrawerDuration},
				{T("Stage transition"), motionStageDuration},
				{T("Photo crossfade"), motionPhotoDuration},
			} {
				ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
					ui.Text(c, row.name).FontSize(typeMicro).TextColor(p.muted).Width(112).Shrink(0)
					ui.Box(c).Grow(1).Height(3).Radius(1.5).Background(p.hover).Children(func() {
						ui.Box(c).Height(3).Radius(1.5).Background(p.accent.Alpha(0.8)).
							Width(float32(row.at/time.Millisecond) / 8)
					})
					ui.Textf(c, "%d ms", row.at/time.Millisecond).FontSize(9).FontFeatures("tnum").TextColor(p.faint).Width(44).TextAlign(ui.End)
				})
			}
			ui.Box(c).Height(1).Background(p.hairline).Margin(0, 0, 1, 0)

			ui.Text(c, T("Lyric ink over wallpaper")).FontSize(typeMicro).FontWeight(weightBold).TextColor(p.faint).LetterSpacing(0.4)
			ui.Row(c).Gap(7).Children(func() {
				for _, swatch := range []struct {
					name string
					lum  float64
				}{
					{T("Dark"), 0.03},
					{T("Mixed"), 0.42},
					{T("Light"), 0.92},
				} {
					ink := inkOn(bandLook{Lum: swatch.lum, Known: true}, "")
					ui.Column(c).Grow(1).Basis(0).Gap(4).Children(func() {
						v := uint8(26 + int(200*clampUnit(swatch.lum)))
						box := ui.Box(c).Height(46).Radius(radiusControl).Background(ui.RGB(v, v, v)).
							Border(1, p.hairline).Center()
						box.Children(func() {
							ui.Text(c, "Aa").FontSize(17).FontWeight(750).TextColor(ink.Ink).
								TextShadow(0, 1, 3, ink.Halo)
						})
						ui.Text(c, swatch.name).FontSize(9).TextColor(p.faint).TextAlign(ui.Center)
					})
				}
			})
			ui.Text(c, T("Automatic ink follows the wallpaper under the words; a plate appears only when neither ink stands out.")).
				FontSize(typeMicro).TextColor(p.muted).LineHeight(1.45)
		})
	})
}

// labPreview draws the stage demo: the words and the scene the Lab's
// experiments change, without asking for frames.
func (a *app) labPreview(c *ui.Context, p palette) {
	preview := ui.Column(c.Key("lab-preview")).Role(ui.RoleRegion).Label(T("Demo Preview")).Gap(12)
	style := ui.Local(preview, "demo-stage-style", func() int { return 0 })
	preview.Children(func() {
		ui.Column(c.Key("preview-card")).Radius(16).Background(p.surface).Border(1, p.hairline).Shadow(0, 8, 22, 0, p.cardShade).Clip().Children(func() {
			ui.Row(c).Padding(13, 16).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconLens).Size(15, 15).TextColor(p.muted)
				ui.Text(c, T("Demo Preview")).FontSize(12).FontWeight(700).Grow(1)
				labBadge(c, T("Demo"), labBadgeBeta)
			})
			radius := float32(12)
			if a.settings.GrowFromCover && !a.reducedMotion(c) {
				radius = 18
			}
			player := ui.Box(c.Key("demo-player")).Height(258).Radius(radius).Margin(0, 10).Clip()
			player.Children(func() {
				stage := ui.Box(c.Key("demo-stage")).Fill().Radius(radius).Clip()
				stage.Draw(func(painter *ui.Painter, r ui.Rect) {
					painter.FillGradient(r, ui.LinearGradient{Angle: 132, Oklab: true, Stops: []ui.GradientStop{
						{At: 0, Color: ui.Hex("#5A3827")}, {At: 0.45, Color: ui.Hex("#2C211D")}, {At: 1, Color: ui.Hex("#121416")},
					}}, 12)
					painter.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: 0.18, Y: 0.12}, Radius: r.W * 0.72, Oklab: true, Stops: []ui.GradientStop{
						{At: 0, Color: ui.Hex("#E7B47C").Alpha(0.52)}, {At: 1, Color: ui.Transparent},
					}}, 12)
					painter.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: 0.88, Y: 0.76}, Radius: r.W * 0.62, Oklab: true, Stops: []ui.GradientStop{
						{At: 0, Color: ui.Hex("#9B5D38").Alpha(0.34)}, {At: 1, Color: ui.Transparent},
					}}, 12)
					// A few broad, static ribbons give the demo its cinematic light
					// without asking for frames or pretending to measure audio.
					for i := range 5 {
						x := r.X + r.W*(0.56+float32(i)*0.075)
						painter.Line(x, r.Y+r.H*0.08, x+r.W*0.16, r.Y+r.H*0.74, 1, ui.Hex("#F4D2A6").Alpha(0.05+float32(i)*0.012))
					}
				})
				fog, sparks := a.fogEnabled(c), a.sparksEnabled(c)
				stage.Children(func() {
					ui.Box(c).Absolute().Top(13).Left(15).Padding(3, 7).Radius(999).Background(ui.Hex("#160F0C").Alpha(0.28)).Children(func() {
						ui.Text(c, T("Demo")).FontSize(9).FontWeight(700).TextColor(white.Alpha(0.62))
					})
					align := ui.Center
					if a.settings.LyricsAlign == "start" {
						align = ui.Start
					}
					lyrics := ui.Column(c.Key("demo-lyrics")).Absolute().Top(57).Left(20).Right(20).Gap(9).AlignItems(align)
					if sparks {
						lyrics.DrawOver(func(painter *ui.Painter, r ui.Rect) {
							for i := range 8 {
								x := r.X + r.W*(0.12+float32(i)*0.1)
								y := r.Y + 8 + float32((i*17)%29)
								painter.Line(x, y, x+3, y-5, 1, ui.Hex("#F6D29F").Alpha(0.5))
							}
						})
					}
					lyrics.Children(func() {
						line := T("Wind moves through the old streets")
						second := T("Gently put down the words left unsaid")
						if a.settings.LyricsTranslationOnly {
							second = T("Translated lyric preview")
						}
						size := float32(lyricsReadingSize(a.settings.LyricsSize)) * 0.78
						color := ui.Hex("#F6E7D2")
						if *style == 1 {
							color = ui.Hex("#E8C49D")
						} else if *style == 2 {
							color = ui.Hex("#FFF3DE")
						} else if *style == 3 {
							color = white
						}
						ui.Text(c, line).FontSize(size).FontWeight(750).TextColor(color).TextAlign(align).MaxLines(2)
						ui.Text(c, second).FontSize(size * 0.72).FontWeight(550).TextColor(color.Alpha(0.76)).TextAlign(align).MaxLines(2)
					})
					if fog {
						ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(12).Draw(func(painter *ui.Painter, r ui.Rect) {
							painter.FillRadialGradient(r, ui.RadialGradient{Center: ui.Point{X: 0.25, Y: 0.8}, Radius: r.W * 0.7, Stops: []ui.GradientStop{
								{At: 0, Color: ui.Hex("#D5A072").Alpha(0.22)}, {At: 1, Color: ui.Transparent},
							}}, 12)
						})
					}
					labTimeline(c, a.smokeEnabled(c))
				})
			})
			ui.Column(c.Key("preview-details")).Padding(15, 16, 16).Gap(10).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Start).Children(func() {
					ui.Box(c).Size(28, 28).Radius(8).Background(p.selection).Center().Children(func() {
						ui.Text(c, "A").FontSize(13).FontWeight(800).TextColor(p.accent)
					})
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
						ui.Text(c, T("Lyrics Stage")).FontSize(13).FontWeight(700)
						ui.Text(c, T("A word-by-word lyric stage that follows the song for a more immersive listening experience.")).FontSize(10.5).TextColor(p.muted).LineHeight(1.45)
					})
				})
				ui.Row(c.Key("demo-stage-styles")).Gap(7).Wrap().Children(func() {
					for i, label := range []string{T("Shimmer"), T("Breathe"), T("Soft Glow"), T("Stage Look")} {
						b := ui.ButtonBase(c.Key(fmt.Sprintf("demo-stage-style-%d", i))).Padding(6, 12).Radius(999).Label(label).Tooltip(T("Demo Preview"))
						bg, fg := p.hover, p.muted
						if *style == i {
							bg, fg = p.selection, p.onSelection
						} else if b.Hovered() {
							fg = p.text
						}
						b.Background(bg).Border(1, p.hairline)
						b.Children(func() { ui.Text(c, label).FontSize(10.5).FontWeight(650).TextColor(fg) })
						if b.Clicked() {
							*style = i
						}
					}
				})
				ui.Text(c, T("Choose a motion style for the lyrics preview.")).FontSize(10.5).TextColor(p.muted).LineHeight(1.45)
			})
		})
		ui.Text(c, T("Preview only. Your music is not affected.")).FontSize(10).TextColor(p.muted).LineHeight(1.4)
	})
}

func labTimeline(c *ui.Context, smoke bool) {
	ui.Row(c.Key("demo-timeline")).Absolute().Bottom(15).Left(16).Right(16).Gap(9).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "0:40").FontSize(9).FontWeight(600).TextColor(white.Alpha(0.68)).FontFeatures("tnum")
		ui.Box(c.Key("demo-spectrum")).Grow(1).Height(30).Draw(func(painter *ui.Painter, r ui.Rect) {
			heights := [...]float32{5, 8, 12, 7, 16, 10, 22, 14, 9, 18, 26, 13, 8, 17, 11, 21, 29, 16, 10, 24, 14, 7, 19, 12, 25, 15, 9, 17, 11, 6, 14, 8, 20, 12, 5, 10, 4, 7, 3}
			base := r.Y + r.H - 3
			painter.Line(r.X, base, r.X+r.W, base, 1, white.Alpha(0.16))
			step := r.W / float32(len(heights))
			for i, height := range heights {
				x := r.X + float32(i)*step
				color := ui.Hex("#D7AD7C").Alpha(0.34)
				if i < len(heights)*2/10 {
					color = ui.Hex("#F0C48D").Alpha(0.92)
				}
				painter.Fill(ui.Rect{X: x, Y: base - height, W: max(1.5, step*0.42), H: height}, color, 1)
			}
			if smoke {
				for i := range 3 {
					painter.Fill(ui.Rect{X: r.X + r.W*0.18 + float32(i)*5, Y: base - 24 - float32(i)*3, W: 5 + float32(i)*2, H: 5 + float32(i)*2}, white.Alpha(0.09-float32(i)*0.02), 999)
				}
			}
		})
		ui.Text(c, "3:49").FontSize(9).FontWeight(600).TextColor(white.Alpha(0.68)).FontFeatures("tnum")
	})
}

func (a *app) labUsageWarning(c *ui.Context, p palette) {
	ui.Row(c.Key("lab-usage-warning")).Padding(15, 17).Gap(12).AlignItems(ui.Center).Radius(14).
		Background(p.warning.Alpha(0.07)).Border(1, p.warning.Alpha(0.22)).Children(func() {
		ui.Box(c).Size(34, 34).Radius(10).Background(p.warning.Alpha(0.1)).Center().Children(func() {
			ui.Icon(c, iconLab).Size(18, 18).TextColor(p.warning)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, T("Usage Notice")).FontSize(12).FontWeight(700).TextColor(p.warning)
			ui.Text(c, T("Experiments may affect stability, performance or battery life. Turn off the related feature if you run into problems.")).FontSize(10.5).TextColor(p.muted).LineHeight(1.45)
		})
	})
}
