package app

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"musme/internal/music"
	"musme/internal/player"
)

// qualityLabel names only what the source declared, never what a suffix suggests.
func qualityLabel(st *music.Stream) string {
	if st == nil {
		return T("Unknown")
	}
	switch strings.ToLower(st.Quality) {
	case "lossless":
		return T("Lossless")
	case "high":
		return T("High")
	case "standard":
		return T("Standard")
	default:
		return T("Unknown")
	}
}

type signalField struct {
	name, label, value string
	warn               bool
}

func (f signalField) title() string {
	if f.label != "" {
		return f.label
	}
	return f.name
}

func signalFields(m player.Metrics, st *music.Stream, source string, remote bool) []signalField {
	unknown := T("Unknown")
	known := func(s string) string {
		if s == "" {
			return unknown
		}
		return s
	}
	status := T("Paused")
	switch {
	case m.Track == "":
		status = T("Not Playing")
	case m.Loading:
		status = T("Loading")
	case m.Playing:
		status = T("Playing")
	}
	format := known(m.Format)
	if format == unknown && st != nil {
		format = known(st.Type)
	}
	if format != unknown {
		format = strings.ToUpper(format)
	}
	bitrate := unknown
	if st != nil && st.BitRate > 0 {
		bitrate = fmt.Sprintf("%d kb/s", st.BitRate)
	}
	channels := unknown
	if !remote && m.DecodedFrames > 0 && m.Channels > 0 {
		channels = Tf("%d channels", m.Channels)
	}
	sampleRate := unknown
	if !remote && m.DecodedFrames > 0 && m.DeviceFormat.Rate > 0 {
		sampleRate = signalRate(m.DeviceFormat.Rate)
	}
	device := unknown
	if !remote && m.DecodedFrames > 0 {
		device = known(m.DeviceName)
	}
	issue := unknown
	warn := false
	if !remote && (m.DecodedFrames > 0 || m.DeviceErr != "") {
		issue = T("None")
		if m.DeviceErr != "" {
			issue, warn = T("Playback needs attention"), true
		} else if m.Underruns > 0 {
			issue, warn = T("Playback was interrupted"), true
		}
	}
	return []signalField{
		{name: T("Status"), value: status},
		{name: T("Track"), value: known(m.Track)},
		{name: T("Source"), value: known(source)},
		{name: T("Source container"), label: T("Format"), value: format},
		{name: T("Declared quality"), label: T("Quality"), value: qualityLabel(st)},
		{name: T("Declared bitrate"), label: T("Bitrate"), value: bitrate},
		{name: T("Decoded PCM"), label: T("Channels"), value: channels},
		{name: T("Negotiated format"), label: T("Output sample rate"), value: sampleRate},
		{name: T("Device"), label: T("Output device"), value: device},
		{name: T("Output error"), label: T("Issue"), value: issue, warn: warn},
	}
}

func findSignalField(rows []signalField, name string) signalField {
	for _, row := range rows {
		if row.name == name {
			return row
		}
	}
	return signalField{name: name, value: T("Unknown")}
}

func signalRate(rate int) string {
	if rate >= 1000 {
		return strconv.FormatFloat(float64(rate)/1000, 'f', -1, 64) + " kHz"
	}
	return fmt.Sprintf("%d Hz", rate)
}

func (a *app) signalPopover(c *ui.Context, anchor ui.Element, open *bool) {
	if !*open {
		return
	}
	w, h := c.Size()
	a.tickTimes(c)
	pop := popoverColors(a.pal.dark)
	ui.PopoverBase(c.Key("signal-popover"), anchor, open, func(panel ui.Element) {
		at, self := ui.AnchorTop, ui.AnchorBottom
		room := anchor.LayoutBounds().Y - 24
		if b := anchor.LayoutBounds(); b.Y < h*0.6 {
			at, self = ui.AnchorEnd, ui.AnchorStart
			room = h - b.Y - 24
		}
		fieldsHeight := min(500, max(64, room-220))
		panel.AttachTo(anchor, at, self).Margin(0, 0, 8, 0).Width(min(410, w-24)).MaxHeight(room).
			Padding(16).Radius(14).Background(pop.fill).Border(0.5, pop.edge).Shadow(0, 12, 36, -8, ui.RGBA(0, 0, 0, 0.24)).
			Gap(12).Label(T("Playback Details"))
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconWave).Size(18, 18).TextColor(a.pal.accent)
			ui.Column(c).Grow(1).Basis(0).Gap(1).Children(func() {
				ui.Text(c, T("Playback Details")).FontSize(15).FontWeight(700)
			})
			close := iconButton(c.Key("close"), iconX, 14, a.pal.muted, T("Close"))
			if close.Clicked() {
				*open = false
			}
		})
		tr := a.pl.Current()
		source, remote := a.library.name(), false
		if tr != nil {
			lib := a.trackLib(tr)
			source, remote = lib.name(), lib.src.Info().Playback == music.PlaybackRemote
		}
		rows := signalFields(a.pl.Metrics(), a.pl.Stream(), source, remote)
		ui.Box(c.Key("signal-fields-viewport")).Height(fieldsHeight).MaxHeight(fieldsHeight).Shrink(0).ClipY().Children(func() {
			ui.List(c.Key("signal-fields"), &a.signalList, len(rows), func(i int) {
				row := rows[i]
				color := a.pal.text
				if row.warn {
					color = a.pal.warning
				}
				ui.Row(c).MinHeight(28).Gap(16).AlignItems(ui.Center).Children(func() {
					ui.Text(c, row.title()).FontSize(11.5).TextColor(a.pal.muted).Width(130).Shrink(0).SingleLine()
					ui.Text(c, row.value).FontSize(11.5).FontWeight(600).TextColor(color).Grow(1).Shrink(1).MinWidth(0).SingleLine().TextAlign(ui.End)
				})
			}).Height(fieldsHeight).MaxHeight(fieldsHeight).Label(T("Playback information"))
		})
		ui.Column(c.Key("signal-footer")).ZIndex(1).Gap(12).Padding(8, 0, 0, 0).Background(pop.fill).Children(func() {
			if pillButton(c.Key("signal-output-settings"), iconVolume, T("Output Settings"), a.pal.accent, a.pal.onAccent).Clicked() {
				*open = false
				a.settingsPage = "playback"
				a.openSettings()
			}
		})
	})
}
