package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	enrich "musme/internal/enrichment"
	"musme/internal/local"
	"musme/internal/lyrics"
	"musme/internal/music"
)

type enrichmentAppliedLyrics struct {
	track   string
	request string
	lines   []lyrics.Line
	meta    lyrics.Meta
}

type enrichmentMedia struct {
	request    string
	artworkURL string
	portrait   VerifiedArtistPortrait
	lyricLines []lyrics.Line
	lyricMeta  lyrics.Meta
}

func (a *app) startEnrichmentMedia() {
	if !a.settings.EnrichmentEnabled || a.enrichment.service == nil || a.enrichment.store == nil || a.vault.snapshot == nil || a.enrichment.mediaRunning || a.enrichment.mediaDone || a.enrichment.running || a.enrichment.preparing {
		return
	}
	if a.pl != nil && (a.pl.Playing() || a.pl.Loading()) {
		return
	}
	tracks := append([]local.VaultTrack(nil), a.vault.snapshot.Tracks...)
	ctx, cancel := context.WithCancel(context.Background())
	a.enrichment.mediaCancel = cancel
	a.enrichment.mediaRunning = true
	a.enrichment.mediaDone = false
	a.enrichment.mediaGen++
	gen := a.enrichment.mediaGen
	service, store := a.enrichment.service, a.enrichment.store
	go func() {
		batch := make(map[string]enrichmentMedia)
		portraits := make(map[string]VerifiedArtistPortrait)
		publish := func() {
			if len(batch) == 0 {
				return
			}
			entries := batch
			batch = make(map[string]enrichmentMedia)
			a.post(func() { a.publishEnrichmentMedia(gen, entries) })
		}
		for _, track := range tracks {
			if ctx.Err() != nil {
				break
			}
			if track.Available != "present" {
				continue
			}
			req, err := enrichmentRequestWithState(track, store)
			if err != nil {
				continue
			}
			media := enrichmentMedia{request: enrichmentRequestKey(req)}
			if (track.Lyrics == "missing" || track.Lyrics == "unknown") && enrich.ValidateRequest(enrich.LyricsKind, req) == nil {
				if result, accepted, err := service.LookupLyrics(ctx, req); err == nil && accepted {
					media.lyricLines, media.lyricMeta, _ = enrichmentLyrics(result.Data, result.Provenance)
				}
			}
			if !track.Cover && track.Track.Album.ImageURL == "" && enrich.ValidateRequest(enrich.ArtworkKind, req) == nil {
				if result, accepted, err := service.LookupArtwork(ctx, req); err == nil && accepted && result.Data.URL != "" {
					media.artworkURL = result.Data.URL
				}
			}
			if req.Identity.ArtistID != "" {
				portrait, known := portraits[req.Identity.ArtistID]
				if !known && enrich.ValidateRequest(enrich.ArtistImageKind, req) == nil {
					if result, accepted, err := service.LookupArtistImage(ctx, req); err == nil && accepted && result.Data.URL != "" {
						portrait = VerifiedArtistPortrait{
							Source: local.ID, ArtistID: req.Identity.ArtistID, URL: result.Data.URL,
							Credit: enrichmentCredit(result.Data.Author, result.Data.License, result.Provenance.Provider),
						}
						portraits[req.Identity.ArtistID] = portrait
					}
				}
				media.portrait = portrait
			}
			if media.artworkURL != "" || media.portrait.URL != "" || media.lyricMeta.Source != "" {
				batch[track.Track.ID] = media
			}
			if len(batch) >= 8 {
				publish()
			}
		}
		publish()
		a.post(func() {
			if a.enrichment.mediaGen != gen {
				return
			}
			a.enrichment.mediaRunning, a.enrichment.mediaCancel = false, nil
			a.enrichment.mediaDone = true
		})
	}()
}

func (a *app) publishEnrichmentMedia(gen uint64, entries map[string]enrichmentMedia) {
	if a.enrichment.mediaGen != gen || !a.settings.EnrichmentEnabled {
		return
	}
	if a.enrichment.media == nil {
		a.enrichment.media = make(map[string]enrichmentMedia)
	}
	for id, media := range entries {
		a.enrichment.media[id] = media
	}
	a.applyCachedLyrics()
}

func (a *app) restartEnrichmentMedia() {
	a.cancelEnrichmentMedia()
	a.startEnrichmentMedia()
}

func (a *app) cancelEnrichmentMedia() {
	if a.enrichment.mediaCancel != nil {
		a.enrichment.mediaCancel()
	}
	a.enrichment.mediaGen++
	a.enrichment.mediaRunning, a.enrichment.mediaCancel = false, nil
	a.enrichment.mediaDone = false
}

func (a *app) applyCachedLyrics() {
	if a.pl == nil {
		return
	}
	tr := a.pl.Current()
	if tr == nil || tr.Source != local.ID {
		a.enrichment.lyricMedia = nil
		return
	}
	key := tr.Source + "\x00" + tr.ID
	if a.enrichment.lyricMedia != nil && a.enrichment.lyricMedia.track != key {
		a.enrichment.lyricMedia = nil
	}
	lines, loaded := a.pl.Lyrics()
	meta := a.pl.LyricsInfo()
	if !loaded {
		a.enrichment.lyricMedia = nil
		return
	}
	if a.enrichment.lyricListenerOwned[key] {
		return
	}
	if applied := a.enrichment.lyricMedia; applied != nil {
		if !equalLyricLines(lines, applied.lines) || meta != applied.meta {
			a.markListenerLyrics(key)
			return
		}
		media, ok := a.enrichmentMediaForTrack(tr)
		if ok && media.request == applied.request && media.lyricMeta.Source != "" {
			return
		}
		a.pl.SetLyrics(nil)
		a.pl.SetLyricsInfo(lyrics.Meta{})
		a.enrichment.lyricMedia = nil
		lines, meta = nil, lyrics.Meta{}
	}
	media, ok := a.enrichmentMediaForTrack(tr)
	if !ok || media.lyricMeta.Source == "" || len(lines) > 0 || meta.Instrumental {
		return
	}
	a.pl.SetLyrics(media.lyricLines)
	a.pl.SetLyricsInfo(media.lyricMeta)
	a.enrichment.lyricMedia = &enrichmentAppliedLyrics{
		track: key, request: media.request,
		lines: cloneLyricLines(media.lyricLines), meta: media.lyricMeta,
	}
}

func (a *app) markListenerLyrics(key string) {
	if key == "" {
		return
	}
	if a.enrichment.lyricListenerOwned == nil {
		a.enrichment.lyricListenerOwned = make(map[string]bool)
	}
	a.enrichment.lyricListenerOwned[key] = true
}

func (a *app) reconcileListenerLyrics() {
	key := a.currentLyricTrackKey()
	applied := a.enrichment.lyricMedia
	lines, loaded := a.pl.Lyrics()
	if applied != nil && applied.track == key && loaded && equalLyricLines(lines, applied.lines) && a.pl.LyricsInfo() == applied.meta {
		delete(a.enrichment.lyricListenerOwned, key)
		return
	}
	a.markListenerLyrics(key)
}

func (a *app) setListenerLyrics(lines []lyrics.Line, meta lyrics.Meta) {
	a.pl.SetLyrics(lines)
	a.pl.SetLyricsInfo(meta)
	a.markListenerLyrics(a.currentLyricTrackKey())
}

func (a *app) displayTrack(tr *music.Track) *music.Track {
	if tr == nil {
		return nil
	}
	if tr.Source != local.ID || tr.Album.ImageURL != "" {
		return tr
	}
	media, ok := a.enrichmentMediaForTrack(tr)
	if !ok || media.artworkURL == "" {
		return tr
	}
	out := *tr
	out.Album.ImageURL = media.artworkURL
	return &out
}

func (a *app) verifiedPortraitForTrack(tr *music.Track) (VerifiedArtistPortrait, bool) {
	if portrait, ok := verifiedPortraitForTrack(tr); ok {
		return portrait, true
	}
	if tr != nil && tr.Source == local.ID {
		media, ok := a.enrichmentMediaForTrack(tr)
		if ok && media.portrait.Source == tr.Source {
			id, _, ok := currentArtistIdentity(tr)
			if ok && media.portrait.ArtistID == id.id && media.portrait.URL != "" {
				return media.portrait, true
			}
		}
	}
	id, _, ok := currentArtistIdentity(tr)
	if !ok || a.enrichment.gallery == nil {
		return VerifiedArtistPortrait{}, false
	}
	images := a.enrichment.gallery.List(id.source, id.id)
	if len(images) == 0 {
		return VerifiedArtistPortrait{}, false
	}
	return VerifiedArtistPortrait{Source: images[0].Source, ArtistID: images[0].ArtistID, URL: images[0].URL, Credit: images[0].Creator}, true
}

func enrichmentRequestKey(req enrich.Request) string {
	raw, err := json.Marshal(req)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (a *app) enrichmentMediaForTrack(tr *music.Track) (enrichmentMedia, bool) {
	if tr == nil || tr.Source != local.ID || a.vault.snapshot == nil || !a.settings.EnrichmentEnabled {
		return enrichmentMedia{}, false
	}
	var current local.VaultTrack
	found := false
	for _, track := range a.vault.snapshot.Tracks {
		if track.Track.ID == tr.ID && track.Track.Source == tr.Source {
			current, found = track, true
			break
		}
	}
	if !found || current.Available != "present" {
		return enrichmentMedia{}, false
	}
	candidate := current
	candidate.Track = *tr
	currentReq, err := enrichmentRequestWithState(current, a.enrichment.store)
	if err != nil {
		return enrichmentMedia{}, false
	}
	candidateReq, err := enrichmentRequestWithState(candidate, a.enrichment.store)
	if err != nil || enrichmentRequestKey(candidateReq) != enrichmentRequestKey(currentReq) {
		return enrichmentMedia{}, false
	}
	media, ok := a.enrichment.media[tr.ID]
	return media, ok && media.request != "" && media.request == enrichmentRequestKey(currentReq)
}

func enrichmentLyrics(data enrich.Lyrics, provenance enrich.Provenance) ([]lyrics.Line, lyrics.Meta, bool) {
	meta := lyrics.Meta{
		Source: provenance.Provider, Format: data.Format, Instrumental: data.Instrumental,
		Detail: strings.TrimSpace(strings.Join([]string{provenance.Author, provenance.License, provenance.SourceURL}, " · ")),
	}
	if meta.Source == "" {
		meta.Source = "Enrichment cache"
	}
	if meta.Format == "" {
		meta.Format = string(data.State)
	}
	if data.Instrumental {
		return nil, meta, true
	}
	if len(data.Lines) == 0 || data.State == enrich.LyricFailure {
		return nil, lyrics.Meta{}, false
	}
	ms := func(value int64) time.Duration { return time.Duration(value) * time.Millisecond }
	out := make([]lyrics.Line, 0, len(data.Lines))
	for _, source := range data.Lines {
		line := lyrics.Line{
			At: ms(source.StartMS), End: ms(source.EndMS), Text: strings.TrimSpace(source.Text),
			Translation: source.Translation, Transliteration: source.Transliteration,
			Singer: source.Singer, Harmony: source.Harmony,
		}
		for _, word := range source.Words {
			line.Words = append(line.Words, lyrics.Word{Text: word.Text, Start: ms(word.StartMS), End: ms(word.EndMS)})
		}
		if line.Text == "" {
			for _, word := range source.Words {
				line.Text += word.Text
			}
			line.Text = strings.TrimSpace(line.Text)
		}
		if line.Text != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return nil, lyrics.Meta{}, false
	}
	for i := range out {
		if out[i].End <= out[i].At && i+1 < len(out) {
			out[i].End = out[i+1].At
		}
	}
	return out, meta, true
}

func enrichmentCredit(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " · ")
}
