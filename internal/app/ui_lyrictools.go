package app

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
)

type lyricLineEdit struct {
	text, translation string
}

type lyricDraftState struct {
	open              bool
	track             string
	base              []lyrics.Line
	edits             map[int]lyricLineEdit
	history           []map[int]lyricLineEdit
	selected          int
	text, translation string
	preview, applied  bool
}

func cloneLyricLines(lines []lyrics.Line) []lyrics.Line {
	out := slices.Clone(lines)
	for i := range out {
		out[i].Words = slices.Clone(out[i].Words)
	}
	return out
}

func cloneLyricEdits(edits map[int]lyricLineEdit) map[int]lyricLineEdit {
	out := make(map[int]lyricLineEdit, len(edits))
	for i, e := range edits {
		out[i] = e
	}
	return out
}

func (a *app) currentLyricTrackKey() string {
	tr := a.pl.Current()
	if tr == nil {
		return ""
	}
	return tr.Source + "\x00" + tr.ID
}

func (a *app) lyricsForDisplay(lines []lyrics.Line) []lyrics.Line {
	d := &a.lyricDraft
	if !d.preview || d.track != a.currentLyricTrackKey() {
		return lines
	}
	return d.lines()
}

func (d *lyricDraftState) lines() []lyrics.Line {
	out := cloneLyricLines(d.base)
	for i, e := range d.edits {
		if i < 0 || i >= len(out) {
			continue
		}
		out[i].Text, out[i].Translation = e.text, e.translation
		out[i].Words = nil
	}
	return out
}

func (a *app) openLyricDraft() {
	lines, loaded := a.pl.Lyrics()
	if !loaded || len(lines) == 0 {
		return
	}
	d := &a.lyricDraft
	key := a.currentLyricTrackKey()
	if d.track != key || len(d.base) == 0 {
		d.track, d.base, d.edits, d.history = key, cloneLyricLines(lines), map[int]lyricLineEdit{}, nil
		d.preview, d.applied = false, false
	}
	cur := lyrics.Index(lines, a.shiftedLyricTime(a.pl.Position()))
	d.selected = min(max(cur, 0), len(lines)-1)
	d.loadSelected()
	d.open = true
}

func (d *lyricDraftState) loadSelected() {
	line := d.base[d.selected]
	if e, ok := d.edits[d.selected]; ok {
		line.Text, line.Translation = e.text, e.translation
	}
	d.text, d.translation = line.Text, line.Translation
}

func (a *app) editLyricDraft(text, translation *string) {
	d := &a.lyricDraft
	current := d.base[d.selected]
	if e, ok := d.edits[d.selected]; ok {
		current.Text, current.Translation = e.text, e.translation
	}
	if current.Text == *text && current.Translation == *translation {
		return
	}
	d.history = append(d.history, cloneLyricEdits(d.edits))
	e := lyricLineEdit{text: *text, translation: *translation}
	base := d.base[d.selected]
	if e.text == base.Text && e.translation == base.Translation {
		delete(d.edits, d.selected)
	} else {
		d.edits[d.selected] = e
	}
	d.text, d.translation = *text, *translation
	d.preview = false
}

func (a *app) undoLyricDraft() {
	d := &a.lyricDraft
	if len(d.history) == 0 {
		return
	}
	wasApplied := d.applied
	d.edits = d.history[len(d.history)-1]
	d.history = d.history[:len(d.history)-1]
	d.loadSelected()
	d.preview, d.applied = false, wasApplied && len(d.edits) > 0
	if wasApplied && d.track == a.currentLyricTrackKey() {
		a.setListenerLyrics(d.lines(), a.pl.LyricsInfo())
		a.reconcileListenerLyrics()
	}
}

func (a *app) applyLyricDraft() {
	d := &a.lyricDraft
	if len(d.edits) == 0 && !d.applied || d.track != a.currentLyricTrackKey() {
		return
	}
	a.setListenerLyrics(d.lines(), a.pl.LyricsInfo())
	d.preview, d.applied = false, len(d.edits) > 0
}

func (a *app) discardLyricDraft() {
	d := &a.lyricDraft
	if len(d.base) > 0 && d.track == a.currentLyricTrackKey() {
		a.setListenerLyrics(cloneLyricLines(d.base), a.pl.LyricsInfo())
		a.reconcileListenerLyrics()
	}
	d.edits, d.history = map[int]lyricLineEdit{}, nil
	d.preview, d.applied = false, false
	d.open = false
	d.loadSelected()
}

func (a *app) lyricToolsButton(c *ui.Context) {
	if iconButton(c.Key("lyric-tools"), iconSettings, 15, white.Alpha(0.55), T("Lyrics Tools")).Clicked() {
		a.lyricTools = true
	}
}

func (a *app) lyricToolsDialog(c *ui.Context) {
	p := a.pal
	_, h := c.Size()
	a.lyricDraftDialog(c)
	ui.DialogBase(c.Key("lyrics-tools-dialog"), &a.lyricTools, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(520).MaxHeight(max(280, h-48)).Padding(20).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, T("Lyrics Tools")).FontSize(17).FontWeight(700).Grow(1)
			if iconButton(c.Key("close-lyric-tools"), iconX, 14, p.muted, T("Close")).Clicked() {
				a.lyricTools = false
			}
		})
		ui.Scroll(c.Key("lyrics-tools-scroll")).MaxHeight(max(160, h-210)).Gap(12).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				settingsRowView(c, p, T("Lyrics Size"), T("Reading size for timed lyrics and the stage."), func() {
					labels := []string{T("Small"), T("Medium"), T("Large")}
					sizes := []int{24, 30, 38}
					at := 1
					for i, size := range sizes {
						if lyricsReadingSize(a.settings.LyricsSize) == size {
							at = i
						}
					}
					if i, ok := choice(c, "tools-lyrics-size", T("Lyrics Size"), labels, at); ok {
						a.settings.LyricsSize = sizes[i]
						a.changed()
					}
				})
				settingsRowView(c, p, T("Lyrics Alignment"), T("Automatic keeps each stage style's composition."), func() {
					aligns := []string{"", "start", "center"}
					labels := []string{T("Automatic"), T("Left"), T("Center")}
					at := 0
					for i, align := range aligns {
						if a.settings.LyricsAlign == align {
							at = i
						}
					}
					if i, ok := choice(c, "tools-lyrics-align", T("Lyrics Alignment"), labels, at); ok {
						a.settings.LyricsAlign = aligns[i]
						a.changed()
					}
				})
				settingsRowView(c, p, T("Global Offset"), T("Shift the lyric clock without changing audio or files."), func() {
					ui.Row(c).Gap(6).Children(func() {
						if pillButton(c.Key("offset-less"), nil, "−500 ms", p.hover, p.text).Clicked() {
							a.settings.LyricOffset -= 500
							a.changed()
						}
						ui.Text(c, lyricOffsetText(a.settings.LyricOffset)).FontSize(12).FontFeatures("tnum").AlignSelf(ui.Center)
						if pillButton(c.Key("offset-more"), nil, "+500 ms", p.hover, p.text).Clicked() {
							a.settings.LyricOffset += 500
							a.changed()
						}
					})
				})
				lines, loaded := a.pl.Lyrics()
				hasTranslation := slices.ContainsFunc(lines, func(l lyrics.Line) bool { return l.Translation != "" })
				ui.Column(c).Gap(8).Children(func() {
					a.lyricToggle(c, hasTranslation, p.muted)
					a.lyricCaption(c, a.pl.LyricsInfo(), loaded, len(lines) > 0, p.muted)
					a.lyricDetails(c, a.pl.LyricsInfo(), p.text, p.muted, p.hover)
				})
				ui.Text(c, T("Your edits last while this song plays and won't change your music files.")).FontSize(12).TextColor(p.muted).LineHeight(1.4)
				if ui.Button(c.Key("open-lyric-draft"), T("Edit Current Line")).Clicked() {
					a.lyricTools = false
					a.openLyricDraft()
				}
			})
		})
	})
}

func (a *app) lyricDraftDialog(c *ui.Context) {
	d := &a.lyricDraft
	p := a.pal
	_, h := c.Size()
	ui.DialogBase(c.Key("lyric-draft-dialog"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(560).MaxHeight(max(300, h-40)).Padding(20).Radius(18).Gap(12).
			Background(p.bg).Border(1, p.hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4))
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, T("Lyric Draft")).FontSize(17).FontWeight(700)
				ui.Text(c, clock(d.base[d.selected].At)).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
			})
			if iconButton(c.Key("close-lyric-draft"), iconX, 14, p.muted, T("Close")).Clicked() {
				d.open = false
			}
		})
		ui.Scroll(c.Key("lyric-draft-scroll")).MaxHeight(max(140, h-250)).Gap(12).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				ui.Text(c, T("Original")).FontSize(12).FontWeight(600).TextColor(p.muted)
				original := ui.TextArea(c.Key("draft-original"), &d.text).Label(T("Original")).FontSize(14).MinHeight(64)
				translation := ui.TextArea(c.Key("draft-translation"), &d.translation).Label(T("Translation")).FontSize(14).MinHeight(56)
				if original.Changed() {
					a.editLyricDraft(&d.text, &d.translation)
				}
				if translation.Changed() {
					a.editLyricDraft(&d.text, &d.translation)
				}
				ui.Row(c).Gap(8).Children(func() {
					if pillButton(c.Key("draft-prev"), nil, T("Previous Line"), p.hover, p.text).Clicked() && d.selected > 0 {
						d.selected--
						d.loadSelected()
					}
					if pillButton(c.Key("draft-next"), nil, T("Next Line"), p.hover, p.text).Clicked() && d.selected+1 < len(d.base) {
						d.selected++
						d.loadSelected()
					}
					ui.Spacer(c)
					if pillButton(c.Key("draft-audition"), nil, T("Audition"), p.accent, p.onAccent).Clicked() {
						a.pl.Seek(d.base[d.selected].At)
					}
				})
				if len(d.edits) > 0 {
					ui.Column(c).Gap(8).Padding(12).Radius(10).Background(p.hover).Children(func() {
						ui.Text(c, T("Difference Preview")).FontSize(12).FontWeight(700)
						e := d.edits[d.selected]
						if e.text != d.base[d.selected].Text {
							ui.Text(c, "− "+d.base[d.selected].Text).FontSize(12).TextColor(p.muted)
							ui.Text(c, "+ "+e.text).FontSize(12).TextColor(p.text)
						}
						if e.translation != d.base[d.selected].Translation {
							ui.Text(c, "− "+d.base[d.selected].Translation).FontSize(12).TextColor(p.muted)
							ui.Text(c, "+ "+e.translation).FontSize(12).TextColor(p.text)
						}
					})
				}
				ui.Text(c, T("Edited lines keep the song's line timing; word-by-word highlighting is removed for those lines.")).FontSize(11.5).TextColor(p.muted).LineHeight(1.4)
			})
		})
		ui.Row(c).Wrap().Gap(8).Children(func() {
			if pillButton(c.Key("draft-undo"), nil, T("Undo"), p.hover, p.text).Clicked() {
				a.undoLyricDraft()
			}
			previewLabel := T("Preview")
			if d.preview {
				previewLabel = T("End Preview")
			}
			if pillButton(c.Key("draft-preview"), nil, previewLabel, p.hover, p.text).Clicked() {
				d.preview = !d.preview
			}
			if pillButton(c.Key("draft-discard"), nil, T("Discard"), p.hover, p.text).Clicked() {
				a.discardLyricDraft()
			}
			ui.Spacer(c)
			apply := pillButton(c.Key("draft-apply"), nil, T("Apply to This Playback"), p.accent, p.onAccent)
			if len(d.edits) == 0 && !d.applied {
				apply.Disabled(true).Opacity(0.5).Description(T("Edit a line before applying"))
			}
			if apply.Clicked() {
				a.applyLyricDraft()
			}
			if len(d.edits) == 0 && !d.applied {
				ui.Text(c, T("Edit a line before applying")).FontSize(11).TextColor(p.muted)
			}
		})
		if d.applied {
			ui.Text(c, T("Playback will keep your last applied edits.")).FontSize(11).TextColor(p.muted)
		}
	})
}
