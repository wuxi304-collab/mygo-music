package app

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"musme/internal/lyrics"
)

// lyricCaption gives the song's lyric state without putting parser diagnostics
// above the words. Provenance and raw reasons remain in Lyric Details.
func (a *app) lyricCaption(c *ui.Context, meta lyrics.Meta, loaded, hasLines bool, color ui.Color) {
	status := lyricStatus(meta, loaded, hasLines)
	if status == "" {
		return
	}
	ui.Row(c.Key("lyric-caption")).Padding(0, 12, 8, 12).Children(func() {
		ui.Text(c, status).FontSize(11).TextColor(color)
	})
}

// lyricStatus distinguishes an unfinished lookup from a completed lookup with
// no words; an empty response is never evidence of an instrumental.
func lyricStatus(meta lyrics.Meta, loaded, hasLines bool) string {
	if !loaded {
		return T("Not checked")
	}
	if hasLines {
		return T("Lyrics available")
	}
	if meta.Instrumental || strings.EqualFold(strings.TrimSpace(meta.Reason), "instrumental") {
		return T("Instrumental")
	}
	if meta.Reason != "" {
		return lyricReason(meta.Reason)
	}
	return T("No lyrics found")
}

// lyricReason puts a source's short reason in the listener's language. Unknown
// parser wording stays in Lyric Details instead of the ordinary lyric view.
func lyricReason(reason string) string {
	switch reason {
	case "source has no lyrics":
		return T("This source does not provide lyrics")
	case "the source answered no lyrics", "no lyrics from this source", "no timed lines":
		return T("No lyrics found")
	case "no lyrics beside the file or in its tags":
		return T("No lyrics in a sidecar or audio tag")
	case "the file could not be read":
		return T("The audio file could not be read for lyrics")
	case "the source could not read them":
		return T("The source could not read the words")
	}
	return T("Lyrics are temporarily unavailable")
}

// lyricDetails keeps provenance and parser diagnostics readable without
// treating either as permission to edit the source file.
func (a *app) lyricDetails(c *ui.Context, meta lyrics.Meta, text, muted, surface ui.Color) {
	ui.Column(c.Key("lyric-details")).Gap(5).Padding(10).Radius(10).
		Background(surface).Role(ui.RoleRegion).Label(T("Lyric Details")).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, T("Source")).FontSize(11).TextColor(muted).Width(62)
			ui.Text(c, valueOrNotReported(meta.Source)).FontSize(11.5).Grow(1).MinWidth(0)
		})
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, T("Format")).FontSize(11).TextColor(muted).Width(62)
			ui.Text(c, valueOrNotReported(meta.Format)).FontSize(11.5).Grow(1).MinWidth(0)
		})
		if meta.Reason != "" {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, T("Reason")).FontSize(11).TextColor(muted).Width(62)
				ui.Text(c, meta.Reason).FontSize(11.5).Grow(1).MinWidth(0)
			})
		}
		if meta.Detail != "" {
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, T("Detail")).FontSize(11).TextColor(muted).Width(62)
				ui.Text(c, meta.Detail).FontSize(11.5).Grow(1).MinWidth(0)
			})
		}
	})
}

func valueOrNotReported(value string) string {
	if value == "" {
		return T("Not reported")
	}
	return value
}

// lyricToggle switches between the original words and their translation. It
// only appears for a song that has one.
func (a *app) lyricToggle(c *ui.Context, hasTranslation bool, color ui.Color) {
	if !hasTranslation && !a.settings.LyricsTranslationOnly {
		return
	}
	on := a.settings.LyricsTranslationOnly
	label, tip := T("Original"), T("Show only the translation")
	if on {
		label, tip = T("Translation"), T("Show the original and translation")
	}
	b := ui.ButtonBase(c.Key("lyric-language")).Gap(4).Padding(4, 10).Radius(999).
		AlignItems(ui.Center).FocusRing(false).Label(label).Tooltip(tip)
	fg := color.Alpha(0.55)
	if b.Hovered() {
		fg = color.Alpha(0.85)
	}
	b.TextColor(fg)
	b.Children(func() {
		ui.Text(c, label).FontSize(10.5).FontWeight(700).TextColor(fg)
	})
	if b.Clicked() {
		a.settings.LyricsTranslationOnly = !on
		a.settings.save()
	}
}

// shiftedLyricTime applies the listener's global offset to the player's
// clock, so a file whose stamps run early or late follows the music without
// being changed. A workbench preview or applied draft owns only this track's
// clock until the track changes.
func (a *app) shiftedLyricTime(pos time.Duration) time.Duration {
	w := &a.lyricWorkbench
	if w.Track != "" && w.Track == a.currentLyricTrackKey() && (w.Preview || w.Applied) {
		return pos - time.Duration(w.OffsetMS)*time.Millisecond
	}
	return pos - time.Duration(a.settings.LyricOffset)*time.Millisecond
}

// lyricOffsetText is the offset as a signed number of milliseconds, the unit
// the setting is kept in.
func lyricOffsetText(ms int64) string { return Tf("%+d ms", ms) }
