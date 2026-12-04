package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	enrich "musme/internal/enrichment"
	"musme/internal/local"
	"musme/internal/lyrics"
)

const (
	enrichmentCacheLimit   = 2 << 30
	enrichmentIdleDelay    = 5 * time.Minute
	enrichmentIdleInterval = 30 * time.Minute
	enrichmentIdleBatch    = 8
)

var (
	enrichmentAfter = func(delay time.Duration, fn func()) {
		time.AfterFunc(delay, func() { mygo.RunOnMain(fn) })
	}
	enrichmentIdleTime    = func() time.Duration { return mygo.Power.IdleTime() }
	enrichmentOnBattery   = func() bool { return mygo.Power.IsOnBattery() }
	makeEnrichmentGallery = func() (*enrich.Pool, error) {
		cacheDir, err := mygo.App.Path(mygo.PathCache)
		if err != nil {
			return nil, err
		}
		return enrich.NewFilePool(filepath.Join(cacheDir, "artist-gallery.json"))
	}
)

type enrichmentState struct {
	kind        enrich.Kind
	running     bool
	preparing   bool
	reviewBusy  bool
	done        int
	total       int
	current     string
	status      string
	failed      string
	cached      int
	autoApplied int
	review      int
	skipped     int
	failures    int
	cancel      func()
	gen         uint64
	storeGen    uint64
	service     *enrich.Service
	store       *enrich.StateStore
	reviews     []enrich.ReviewRecord
	gallery     *enrich.Pool
	galleryGen  uint64
	galleryBusy bool

	media        map[string]enrichmentMedia
	mediaRunning bool
	mediaDone    bool
	mediaCancel  context.CancelFunc
	mediaGen     uint64

	lyricMedia         *enrichmentAppliedLyrics
	lyricListenerOwned map[string]bool

	networkKnown   bool
	networkOnline  bool
	networkMetered bool
	networkOff     func()

	cacheBytes    int64
	cacheMeasured bool
	cacheBusy     bool
	cacheGen      uint64

	idleWaiting     bool
	idleGen         uint64
	background      bool
	automatic       bool
	newTracks       []string
	activeRemaining []string
	idleAfter       string
}

var makeEnrichmentService = func() (*enrich.Service, *enrich.StateStore, error) {
	cacheDir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return nil, nil, err
	}
	stateDir := userDataDir("enrichment")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return nil, nil, err
	}
	cache, err := enrich.NewDiskCache(filepath.Join(cacheDir, "enrichment"), enrichmentCacheLimit, nil)
	if err != nil {
		return nil, nil, err
	}
	state, err := enrich.NewStateStore(filepath.Join(stateDir, "state.json"))
	if err != nil {
		return nil, nil, err
	}
	userAgent := fmt.Sprintf("%s/%s (https://github.com/egoist/mygo-music)", mygo.App.Name(), mygo.App.Version())
	lrclib, err := enrich.NewLRCLIBProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	recording, err := enrich.NewMusicBrainzProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	album, err := enrich.NewMusicBrainzAlbumProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	coverArt, err := enrich.NewCoverArtArchiveProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	commons, err := enrich.NewCommonsProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	wikidata, err := enrich.NewWikidataProvider(userAgent)
	if err != nil {
		return nil, nil, err
	}
	service := enrich.NewService(enrich.Config{
		Cache: cache,
		State: state,
		HTTP:  enrich.NewHTTPClient(15*time.Second, 8<<20, false, nil),
		Policies: map[string]enrich.ProviderPolicy{
			"MusicBrainz":       {MinInterval: 1100 * time.Millisecond},
			"LRCLIB":            {MinInterval: 1100 * time.Millisecond},
			"Cover Art Archive": {MinInterval: 500 * time.Millisecond},
			"Wikimedia Commons": {MinInterval: 350 * time.Millisecond},
			"Wikidata":          {MinInterval: 350 * time.Millisecond},
		},
		Audit: &enrichmentAudit{path: filepath.Join(stateDir, "audit.jsonl")},
	})
	for _, register := range []func() error{
		func() error { return service.RegisterLyrics(lrclib) },
		func() error { return service.RegisterRecordingMetadata(recording) },
		func() error { return service.RegisterAlbumMetadata(album) },
		func() error { return service.RegisterArtwork(coverArt) },
		func() error { return service.RegisterArtistImage(commons) },
		func() error { return service.RegisterArtistProfile(wikidata) },
	} {
		if err := register(); err != nil {
			return nil, nil, err
		}
	}
	return service, state, nil
}

type enrichmentAudit struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	err      error
}

func (a *enrichmentAudit) Record(event enrich.AuditEvent) {
	raw, err := json.Marshal(event)
	if err != nil {
		a.setError(err)
		return
	}
	raw = append(raw, '\n')
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return
	}
	if a.maxBytes <= 0 {
		a.maxBytes = 8 << 20
	}
	file, err := os.OpenFile(a.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		a.err = err
		return
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		a.err = err
		return
	}
	if info.Size() > 0 && info.Size()+int64(len(raw)) > a.maxBytes {
		if err := file.Close(); err != nil {
			a.err = err
			return
		}
		if err := os.Remove(a.path + ".1"); err != nil && !errors.Is(err, os.ErrNotExist) {
			a.err = err
			return
		}
		if err := os.Rename(a.path, a.path+".1"); err != nil {
			a.err = err
			return
		}
		file, err = os.OpenFile(a.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			a.err = err
			return
		}
	}
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil {
		a.err = writeErr
	} else {
		a.err = closeErr
	}
}

func (a *enrichmentAudit) setError(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err == nil {
		a.err = err
	}
}

func (a *enrichmentAudit) AuditError() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.err
}

func (a *app) watchEnrichmentNetwork() {
	a.enrichment.networkOff = mygo.Network.OnChanged(func(status mygo.NetworkStatus) {
		a.post(func() { a.setEnrichmentNetwork(status) })
	})
	go func() {
		status := mygo.Network.Status()
		a.post(func() { a.setEnrichmentNetwork(status) })
	}()
}

func (a *app) setEnrichmentNetwork(status mygo.NetworkStatus) {
	wasOffline := a.enrichmentOffline()
	wasMetered := a.enrichment.networkKnown && a.enrichment.networkMetered
	a.enrichment.networkKnown = true
	a.enrichment.networkOnline = status.Online
	a.enrichment.networkMetered = status.Metered
	a.syncEnrichmentOffline()
	offline := a.enrichmentOffline()
	if offline && !wasOffline {
		a.cancelEnrichment(T("Offline. Cached answers were kept."))
		a.restartEnrichmentMedia()
		return
	}
	if a.enrichment.networkMetered {
		a.pauseEnrichmentIdle(T("Idle maintenance paused for a metered network"))
		a.pauseAutomaticEnrichment(T("Waiting for an unmetered network"))
	}
	if !offline && wasOffline {
		a.prepareEnrichment()
		a.restartEnrichmentMedia()
		a.resumeAutomaticEnrichment()
	}
	if !offline && !a.enrichment.networkMetered && (wasOffline || wasMetered) {
		a.scheduleEnrichmentIdle(enrichmentIdleDelay)
		a.resumeAutomaticEnrichment()
	}
}

func (a *app) enrichmentOffline() bool {
	return a.settings.EnrichmentOffline || (a.enrichment.networkKnown && !a.enrichment.networkOnline)
}

func (a *app) syncEnrichmentOffline() {
	if a.enrichment.service != nil {
		a.enrichment.service.SetOffline(a.enrichmentOffline())
	}
}

func (a *app) setEnrichmentOffline(offline bool) {
	wasOffline := a.enrichmentOffline()
	a.settings.EnrichmentOffline = offline
	a.syncEnrichmentOffline()
	if a.enrichmentOffline() && !wasOffline {
		a.cancelEnrichment(T("Offline. Cached answers were kept."))
		a.restartEnrichmentMedia()
	} else if !a.enrichmentOffline() && wasOffline {
		a.prepareEnrichment()
		a.restartEnrichmentMedia()
		a.resumeAutomaticEnrichment()
		a.scheduleEnrichmentIdle(enrichmentIdleDelay)
	}
	a.changed()
}

func (a *app) measureEnrichmentCache() {
	service := a.enrichment.service
	if service == nil {
		return
	}
	a.enrichment.cacheGen++
	gen := a.enrichment.cacheGen
	go func() {
		usage, err := service.CacheUsage()
		a.post(func() {
			if a.enrichment.cacheGen != gen {
				return
			}
			if err == nil {
				a.enrichment.cacheBytes = usage
				a.enrichment.cacheMeasured = true
			}
		})
	}()
}

func (a *app) clearEnrichmentCache() {
	service := a.enrichment.service
	if service == nil || a.enrichment.cacheBusy || a.enrichment.running || a.enrichment.preparing {
		return
	}
	a.enrichment.cacheBusy = true
	a.enrichment.cacheGen++
	gen := a.enrichment.cacheGen
	a.cancelEnrichmentMedia()
	if applied := a.enrichment.lyricMedia; applied != nil && applied.track == a.currentLyricTrackKey() {
		a.pl.SetLyrics(nil)
		a.pl.SetLyricsInfo(lyrics.Meta{})
	}
	a.enrichment.lyricMedia = nil
	a.enrichment.media = nil
	a.applyCachedLyrics()
	go func() {
		err := service.ClearCache()
		a.post(func() {
			if a.enrichment.cacheGen != gen {
				return
			}
			a.enrichment.cacheBusy = false
			a.scheduleEnrichmentIdle(enrichmentIdleDelay)
			if err != nil {
				a.enrichment.failed = T("The enrichment cache could not be cleared. Try again.")
				a.measureEnrichmentCache()
				a.restartEnrichmentMedia()
				return
			}
			a.enrichment.cacheBytes = 0
			a.enrichment.cacheMeasured = true
			a.enrichment.failed = ""
			a.enrichment.status = T("Saved information cleared. Your choices were kept.")
			a.restartEnrichmentMedia()
			a.resumeAutomaticEnrichment()
		})
	}()
}

func (a *app) prepareEnrichmentGallery() {
	if a.enrichment.gallery != nil || a.enrichment.galleryBusy || a.quitting {
		return
	}
	a.enrichment.galleryBusy = true
	a.enrichment.galleryGen++
	gen := a.enrichment.galleryGen
	go func() {
		pool, err := makeEnrichmentGallery()
		a.post(func() {
			if a.quitting || a.enrichment.galleryGen != gen {
				return
			}
			a.enrichment.galleryBusy = false
			if err == nil {
				a.enrichment.gallery = pool
			}
		})
	}()
}

func (a *app) toggleGalleryFavorite(image enrich.GalleryImage, favorite bool) {
	pool := a.enrichment.gallery
	if pool == nil || a.enrichment.galleryBusy {
		return
	}
	a.enrichment.galleryBusy = true
	a.enrichment.galleryGen++
	gen := a.enrichment.galleryGen
	go func() {
		err := pool.SetFavorite(image.Source, image.ArtistID, image.ID, favorite)
		a.post(func() {
			if a.quitting || a.enrichment.galleryGen != gen {
				return
			}
			a.enrichment.galleryBusy = false
			if err != nil {
				a.toast = T("Couldn't update this image")
			}
		})
	}()
}

func (a *app) prepareEnrichment() {
	if !a.settings.EnrichmentEnabled || a.enrichment.store != nil || a.enrichment.preparing {
		return
	}
	a.enrichment.preparing = true
	a.enrichment.storeGen++
	gen := a.enrichment.storeGen
	go func() {
		service, store, err := makeEnrichmentService()
		a.post(func() {
			if a.enrichment.storeGen != gen {
				return
			}
			a.enrichment.preparing = false
			if err != nil {
				a.enrichment.failed = T("Enrichment could not be opened. Try again.")
				return
			}
			a.enrichment.service, a.enrichment.store = service, store
			a.enrichment.reviews = store.Reviews()
			a.enrichment.failed = ""
			a.syncEnrichmentOffline()
			a.measureEnrichmentCache()
			a.restartEnrichmentMedia()
			a.scheduleEnrichmentIdle(enrichmentIdleDelay)
			a.resumeAutomaticEnrichment()
		})
	}()
}

func (a *app) collectNewLocalTracks() {
	if a.local == nil {
		return
	}
	ids := a.local.TakeNewTracks()
	if len(ids) == 0 {
		return
	}
	a.enrichment.newTracks = mergeTrackIDs(a.enrichment.newTracks, ids)
	if !a.newTrackSnapshotReady() {
		a.startVault()
		return
	}
	a.resumeAutomaticEnrichment()
}

func (a *app) newTrackSnapshotReady() bool {
	if a.vault.snapshot == nil {
		return false
	}
	known := make(map[string]bool, len(a.vault.snapshot.Tracks))
	for _, track := range a.vault.snapshot.Tracks {
		known[track.Track.ID] = true
	}
	for _, id := range a.enrichment.newTracks {
		if !known[id] {
			return false
		}
	}
	return true
}

func (a *app) resumeAutomaticEnrichment() {
	if !a.settings.EnrichmentEnabled {
		return
	}
	if a.enrichment.service == nil {
		a.prepareEnrichment()
		return
	}
	a.startNewTrackEnrichment()
}

func (a *app) pauseAutomaticEnrichment(reason string) {
	if a.enrichment.running && a.enrichment.automatic {
		a.cancelEnrichment(reason)
	}
}

func mergeTrackIDs(groups ...[]string) []string {
	seen := make(map[string]bool)
	var ids []string
	for _, group := range groups {
		for _, id := range group {
			if id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (a *app) newTrackCandidates() []local.VaultTrack {
	if a.vault.snapshot == nil || len(a.enrichment.newTracks) == 0 {
		return nil
	}
	wanted := make(map[string]bool, len(a.enrichment.newTracks))
	for _, id := range a.enrichment.newTracks {
		wanted[id] = true
	}
	var tracks []local.VaultTrack
	for _, track := range a.vault.snapshot.Tracks {
		if wanted[track.Track.ID] && track.Available == "present" {
			tracks = append(tracks, track)
		}
	}
	return tracks
}

func (a *app) automaticEnrichmentAllowed() bool {
	return a.settings.EnrichmentEnabled && !a.settings.LowPower &&
		!a.enrichmentOffline() && !(a.enrichment.networkKnown && a.enrichment.networkMetered) &&
		!enrichmentOnBattery() && a.enrichment.service != nil && a.enrichment.store != nil &&
		a.vault.snapshot != nil && !a.enrichment.running && !a.enrichment.preparing &&
		!a.enrichment.cacheBusy && (a.pl == nil || (!a.pl.Playing() && !a.pl.Loading()))
}

func (a *app) startNewTrackEnrichment() {
	if len(a.enrichment.newTracks) == 0 || !a.automaticEnrichmentAllowed() || !a.newTrackSnapshotReady() {
		return
	}
	tracks := a.newTrackCandidates()
	queued := make([]string, 0, len(tracks))
	for _, track := range tracks {
		queued = append(queued, track.Track.ID)
	}
	a.enrichment.newTracks = nil
	if len(tracks) == 0 {
		return
	}
	a.cancelEnrichment("")
	ctx, cancel := context.WithCancel(context.Background())
	a.enrichment.kind = enrich.LyricsKind
	a.enrichment.running, a.enrichment.automatic, a.enrichment.background = true, true, true
	a.enrichment.done, a.enrichment.total = 0, len(tracks)
	a.enrichment.current, a.enrichment.status, a.enrichment.failed = "", T("Adding lyrics and covers…"), ""
	a.enrichment.cached, a.enrichment.autoApplied, a.enrichment.review = 0, 0, 0
	a.enrichment.skipped, a.enrichment.failures = 0, 0
	a.enrichment.cancel = cancel
	a.enrichment.activeRemaining = append([]string(nil), queued...)
	a.enrichment.gen++
	gen := a.enrichment.gen
	service, store := a.enrichment.service, a.enrichment.store
	go func() {
		var reviewCount, failureCount int
		for i, track := range tracks {
			if ctx.Err() != nil {
				return
			}
			if enrichmentOnBattery() {
				a.post(func() {
					if a.enrichment.gen == gen {
						a.pauseAutomaticEnrichment(T("Waiting for AC power"))
					}
				})
				return
			}
			a.post(func() {
				if a.enrichment.gen == gen {
					a.enrichment.current = track.Track.Name
					a.enrichment.activeRemaining = append([]string(nil), queued[i:]...)
				}
			})
			req, err := enrichmentRequestWithState(track, store)
			needLyrics := err == nil && (track.Lyrics == "missing" || track.Lyrics == "unknown") && enrich.ValidateRequest(enrich.LyricsKind, req) == nil
			needArtwork := err == nil && !track.Cover && enrich.ValidateRequest(enrich.ArtworkKind, req) == nil
			var found, cached, failed bool
			var decision enrich.Decision
			// One song can be handled differently per field: its lyrics may be
			// exact while its cover still needs a person, and both are reported.
			var applied, reviewed bool
			cached = true
			if needLyrics {
				var answer, answerCached bool
				var answerDecision enrich.Decision
				answer, answerCached, answerDecision, err = callEnrichment(ctx, service, enrich.LyricsKind, req)
				found = found || answer
				cached = cached && (!answer || answerCached)
				failed = failed || err != nil
				if answer && !answerCached {
					applied = applied || answerDecision == enrich.AutoApply
					reviewed = reviewed || answerDecision == enrich.Review
				}
			}
			if needArtwork {
				if enrichmentOnBattery() {
					a.post(func() {
						if a.enrichment.gen == gen {
							a.pauseAutomaticEnrichment(T("Waiting for AC power"))
						}
					})
					return
				}
				var answer, answerCached bool
				var answerDecision enrich.Decision
				answer, answerCached, answerDecision, err = callEnrichment(ctx, service, enrich.ArtworkKind, req)
				found = found || answer
				cached = cached && (!answer || answerCached)
				failed = failed || err != nil
				if answer && !answerCached {
					applied = applied || answerDecision == enrich.AutoApply
					reviewed = reviewed || answerDecision == enrich.Review
				}
				if answerDecision == enrich.Review {
					decision = enrich.Review
				} else if decision != enrich.Review && answerDecision == enrich.AutoApply {
					decision = enrich.AutoApply
				}
			}
			cached = found && cached
			if failed && ctx.Err() == nil {
				failureCount++
			} else if decision == enrich.Review && found {
				reviewCount++
			}
			a.post(func() {
				if a.enrichment.gen != gen {
					return
				}
				a.enrichment.done = i + 1
				switch {
				case failed && ctx.Err() == nil:
					a.enrichment.failures++
				case !found:
					a.enrichment.skipped++
				case cached:
					a.enrichment.cached++
				default:
					if applied {
						a.enrichment.autoApplied++
					}
					if reviewed {
						a.enrichment.review++
					}
					if !applied && !reviewed {
						a.enrichment.skipped++
					}
				}
			})
		}
		status := T("Lyrics and covers are up to date.")
		if reviewCount > 0 {
			status = T("Some matches need your review.")
		} else if failureCount > 0 {
			status = T("Some lyrics or covers couldn't be added.")
		}
		reviews := store.Reviews()
		a.post(func() {
			if a.enrichment.gen != gen {
				return
			}
			a.enrichment.service, a.enrichment.store, a.enrichment.reviews = service, store, reviews
			a.syncEnrichmentOffline()
			a.measureEnrichmentCache()
			a.finishEnrichment(gen, status)
		})
	}()
}

func enrichmentRequest(track local.VaultTrack) enrich.Request {
	t := track.Track
	artists := make([]string, 0, len(t.Artists))
	for _, artist := range t.Artists {
		artists = append(artists, artist.Name)
	}
	artistID := ""
	if len(t.Artists) > 0 {
		artistID = t.Artists[0].ID
	}
	return enrich.Request{
		Identity: enrich.Identity{
			TrackID: t.ID, UUID: t.UUID, LocalFileID: track.FileID,
			ArtistID: artistID, RecordingID: track.RecordingID, LocalRecordingID: track.RecordingID,
			LocalReleaseID: t.Album.ID,
		},
		Title: t.Name, Artist: t.ArtistNames(), Album: t.Album.Name,
		Artists: artists, DurationMS: t.Duration,
	}
}

func enrichmentRequestWithState(track local.VaultTrack, state *enrich.StateStore) (enrich.Request, error) {
	req := enrichmentRequest(track)
	if state == nil {
		return req, nil
	}
	return enrich.MergeBoundIdentity(req, state.BoundIdentity(req.Identity.TrackID))
}

func (a *app) enrichmentCandidates(kind enrich.Kind) []local.VaultTrack {
	if a.vault.snapshot == nil {
		return nil
	}
	var tracks []local.VaultTrack
	for _, track := range a.vault.snapshot.Tracks {
		if track.Available != "present" {
			continue
		}
		switch kind {
		case enrich.LyricsKind:
			if track.Lyrics != "missing" && track.Lyrics != "unknown" {
				continue
			}
		case enrich.ArtworkKind:
			if track.Cover {
				continue
			}
		}
		req, err := enrichmentRequestWithState(track, a.enrichment.store)
		if err != nil || enrich.ValidateRequest(kind, req) != nil {
			continue
		}
		tracks = append(tracks, track)
	}
	return tracks
}

func (a *app) setEnrichmentIdle(idle bool) {
	a.settings.EnrichmentIdle = idle
	if idle {
		a.scheduleEnrichmentIdle(enrichmentIdleDelay)
	} else {
		a.pauseEnrichmentIdle(T("Stopped. Saved information was kept."))
	}
	a.changed()
}

func (a *app) enrichmentIdleAllowed() bool {
	return a.settings.EnrichmentEnabled && a.settings.EnrichmentIdle && !a.settings.LowPower &&
		!a.windowHidden && !a.windowMinimized && !a.enrichmentOffline() &&
		!(a.enrichment.networkKnown && a.enrichment.networkMetered) &&
		a.enrichment.service != nil && a.enrichment.store != nil && a.vault.snapshot != nil &&
		!a.enrichment.running && !a.enrichment.preparing && !a.enrichment.cacheBusy &&
		(a.pl == nil || (!a.pl.Playing() && !a.pl.Loading())) && !enrichmentOnBattery()
}

func (a *app) scheduleEnrichmentIdle(delay time.Duration) {
	a.cancelEnrichmentIdle()
	if delay <= 0 || !a.enrichmentIdleAllowed() {
		return
	}
	a.enrichment.idleWaiting = true
	a.enrichment.idleGen++
	gen := a.enrichment.idleGen
	enrichmentAfter(delay, func() {
		if a.enrichment.idleGen != gen || !a.enrichment.idleWaiting {
			return
		}
		a.enrichment.idleWaiting = false
		if !a.enrichmentIdleAllowed() {
			return
		}
		if enrichmentIdleTime() < enrichmentIdleDelay {
			a.scheduleEnrichmentIdle(enrichmentIdleDelay)
			return
		}
		a.startEnrichmentIdle()
	})
}

func (a *app) cancelEnrichmentIdle() {
	a.enrichment.idleGen++
	a.enrichment.idleWaiting = false
}

func (a *app) pauseEnrichmentIdle(reason string) {
	a.cancelEnrichmentIdle()
	if a.enrichment.running && a.enrichment.background && !a.enrichment.automatic {
		a.cancelEnrichment(reason)
	}
}

func (a *app) startEnrichmentIdle() {
	kind := a.enrichment.kind
	if kind == "" {
		kind = enrich.LyricsKind
	}
	tracks := a.enrichmentCandidates(kind)
	if len(tracks) == 0 {
		a.enrichment.idleAfter = ""
		a.scheduleEnrichmentIdle(enrichmentIdleInterval)
		return
	}
	if after := a.enrichment.idleAfter; after != "" {
		for i, track := range tracks {
			if track.Track.ID == after {
				tracks = append(append([]local.VaultTrack(nil), tracks[i+1:]...), tracks[:i]...)
				break
			}
		}
	}
	if len(tracks) > enrichmentIdleBatch {
		tracks = tracks[:enrichmentIdleBatch]
	}
	a.enrichment.idleAfter = tracks[len(tracks)-1].Track.ID
	a.startEnrichmentTracks(kind, tracks, true)
}

func (a *app) startEnrichment(kind enrich.Kind) {
	if !a.settings.EnrichmentEnabled {
		a.toast = T("Turn on automatic lyrics and covers in Settings first")
		return
	}
	if a.enrichmentOffline() {
		a.toast = T("Offline. Cached answers are still available")
		return
	}
	if a.pl != nil && (a.pl.Playing() || a.pl.Loading()) {
		a.toast = T("Pause music before updating the library")
		return
	}
	if a.enrichment.running || a.enrichment.preparing {
		return
	}
	tracks := a.enrichmentCandidates(kind)
	if len(tracks) == 0 {
		a.toast = T("No tracks are eligible for this task")
		return
	}
	a.startEnrichmentTracks(kind, tracks, false)
}

func (a *app) startEnrichmentTracks(kind enrich.Kind, tracks []local.VaultTrack, background bool) {
	a.cancelEnrichment("")
	ctx, cancel := context.WithCancel(context.Background())
	a.enrichment.kind = kind
	a.enrichment.running = true
	a.enrichment.background = background
	a.enrichment.automatic = false
	a.enrichment.activeRemaining = nil
	a.enrichment.done, a.enrichment.total = 0, len(tracks)
	a.enrichment.current, a.enrichment.status, a.enrichment.failed = "", T("Getting ready to find lyrics and covers…"), ""
	a.enrichment.cached, a.enrichment.autoApplied, a.enrichment.review = 0, 0, 0
	a.enrichment.skipped, a.enrichment.failures = 0, 0
	a.enrichment.cancel = cancel
	a.enrichment.gen++
	gen := a.enrichment.gen
	service, store := a.enrichment.service, a.enrichment.store
	gallery := a.enrichment.gallery
	var galleryClient enrich.HTTPDoer
	if kind == enrich.ArtistImageKind && gallery != nil {
		galleryClient = enrich.NewHTTPClient(15*time.Second, 8<<20, false, nil)
	}
	offline := a.enrichmentOffline()
	go func() {
		if service == nil || store == nil {
			var err error
			service, store, err = makeEnrichmentService()
			if err != nil {
				a.post(func() {
					if a.enrichment.gen == gen {
						a.enrichment.running, a.enrichment.cancel, a.enrichment.background = false, nil, false
						a.enrichment.failed = T("Enrichment could not be opened. Try again.")
						a.scheduleEnrichmentIdle(enrichmentIdleInterval)
					}
				})
				return
			}
			service.SetOffline(offline)
		}
		status := T("Looking for missing song details…")
		if background {
			status = T("Idle maintenance is looking up a small batch…")
		}
		for i, track := range tracks {
			if ctx.Err() != nil {
				break
			}
			a.post(func() {
				if a.enrichment.gen == gen {
					a.enrichment.current = track.Track.Name
				}
			})
			req, err := enrichmentRequestWithState(track, store)
			var found, cached bool
			var decision enrich.Decision
			var artistResult enrich.Result[enrich.ArtistImage]
			if err == nil && kind == enrich.ArtistImageKind {
				artistResult, err = service.ArtistImage(ctx, req)
				found, cached, decision = artistResult.Found, artistResult.Cached, artistResult.Match.Decision
			} else if err == nil {
				found, cached, decision, err = callEnrichment(ctx, service, kind, req)
			}
			if err == nil && found && decision == enrich.AutoApply && gallery != nil && galleryClient != nil {
				err = cacheArtistImage(ctx, galleryClient, gallery, track.Track.Source, req.Identity.ArtistID, artistResult)
			}
			a.post(func() {
				if a.enrichment.gen != gen {
					return
				}
				a.enrichment.done = i + 1
				if err != nil {
					if ctx.Err() == nil {
						a.enrichment.failures++
					}
				} else if !found {
					a.enrichment.skipped++
				} else if cached {
					a.enrichment.cached++
				} else if decision == enrich.AutoApply {
					a.enrichment.autoApplied++
				} else if decision == enrich.Review {
					a.enrichment.review++
				} else {
					a.enrichment.skipped++
				}
			})
		}
		reviews := store.Reviews()
		if ctx.Err() != nil {
			status = T("Task paused. Cached answers were kept.")
		} else if background {
			status = T("Idle maintenance finished. No music files were changed.")
		} else {
			status = T("Task finished. No music files were changed.")
		}
		auditFailed := service.AuditError() != nil
		if auditFailed {
			status = T("The update finished, but its history couldn't be saved.")
		}
		a.post(func() {
			if a.enrichment.gen != gen {
				return
			}
			if auditFailed {
				a.enrichment.failed = T("Couldn't save the update history.")
			}
			a.enrichment.service, a.enrichment.store, a.enrichment.reviews = service, store, reviews
			a.syncEnrichmentOffline()
			a.measureEnrichmentCache()
			a.finishEnrichment(gen, status)
		})
	}()
}

func cacheArtistImage(ctx context.Context, client enrich.HTTPDoer, pool *enrich.Pool, source, artistID string, result enrich.Result[enrich.ArtistImage]) error {
	if source == "" || artistID == "" || result.Provenance.Provider == "" || result.Match.Decision != enrich.AutoApply {
		return nil
	}
	for _, image := range pool.List(source, artistID) {
		if image.URL == result.Data.URL {
			return nil
		}
	}
	if _, err := enrich.CacheArtistImage(ctx, client, pool, source, artistID, result.Provenance.Provider, result.Data); err != nil {
		return fmt.Errorf("cache artist image: %w", err)
	}
	return nil
}

func callEnrichment(ctx context.Context, service *enrich.Service, kind enrich.Kind, req enrich.Request) (bool, bool, enrich.Decision, error) {
	switch kind {
	case enrich.LyricsKind:
		result, err := service.Lyrics(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	case enrich.ArtworkKind:
		result, err := service.Artwork(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	case enrich.ArtistImageKind:
		result, err := service.ArtistImage(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	case enrich.ArtistProfileKind:
		result, err := service.ArtistProfile(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	case enrich.AlbumMetadataKind:
		result, err := service.AlbumMetadata(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	case enrich.RecordingKind:
		result, err := service.RecordingMetadata(ctx, req)
		return result.Found, result.Cached, result.Match.Decision, err
	default:
		return false, false, enrich.Reject, errors.New("unknown enrichment task")
	}
}

func (a *app) finishEnrichment(gen uint64, status string) {
	if a.enrichment.gen != gen {
		return
	}
	a.enrichment.running, a.enrichment.cancel, a.enrichment.current = false, nil, ""
	a.enrichment.status = status
	background := a.enrichment.background
	automatic := a.enrichment.automatic
	a.enrichment.background, a.enrichment.automatic = false, false
	a.enrichment.activeRemaining = nil
	a.restartEnrichmentMedia()
	if background && !automatic {
		a.scheduleEnrichmentIdle(enrichmentIdleInterval)
	}
	a.resumeAutomaticEnrichment()
}

func (a *app) cancelEnrichment(reason string) {
	a.cancelEnrichmentIdle()
	if a.enrichment.cancel != nil {
		a.enrichment.cancel()
	}
	if a.enrichment.automatic {
		a.enrichment.newTracks = mergeTrackIDs(a.enrichment.activeRemaining, a.enrichment.newTracks)
	}
	a.enrichment.gen++
	a.enrichment.running, a.enrichment.cancel, a.enrichment.current = false, nil, ""
	a.enrichment.background, a.enrichment.automatic = false, false
	a.enrichment.activeRemaining = nil
	if reason != "" {
		a.enrichment.status = reason
	}
	a.enrichment.preparing = false
	a.enrichment.storeGen++
	a.cancelEnrichmentMedia()
	a.applyCachedLyrics()
}

func (a *app) resolveEnrichmentReview(key string, accept bool) {
	if a.enrichment.store == nil || a.enrichment.reviewBusy {
		return
	}
	a.enrichment.reviewBusy = true
	store := a.enrichment.store
	go func() {
		err := store.ResolveReview(key, accept)
		a.post(func() {
			a.enrichment.reviewBusy = false
			if err != nil {
				a.enrichment.failed = T("The review could not be resolved. Try again.")
				return
			}
			a.enrichment.reviews = store.Reviews()
			a.enrichment.failed = ""
			a.restartEnrichmentMedia()
		})
	}()
}

var enrichmentKinds = []struct {
	kind  enrich.Kind
	label string
}{
	{enrich.LyricsKind, T("Lyrics")},
	{enrich.ArtworkKind, T("Artwork")},
	{enrich.ArtistImageKind, T("Artist Images")},
	{enrich.ArtistProfileKind, T("Artist Profiles")},
	{enrich.AlbumMetadataKind, T("Album Details")},
	{enrich.RecordingKind, T("Song Details")},
}

func (a *app) enrichmentCacheUsage() string {
	if !a.enrichment.cacheMeasured {
		return T("Checking saved information…")
	}
	return Tf("%.1f MB of 2 GB used", float64(a.enrichment.cacheBytes)/(1<<20))
}

func (a *app) enrichmentNetworkStatus() string {
	if !a.enrichment.networkKnown {
		return T("Checking network status…")
	}
	if !a.enrichment.networkOnline {
		return T("Network offline")
	}
	if a.enrichment.networkMetered {
		return T("Online · Metered connection")
	}
	return T("Online")
}

func (a *app) enrichmentIdleStatus() string {
	if !a.settings.EnrichmentEnabled {
		return T("Background updates are off until automatic updates are turned on")
	}
	if !a.settings.EnrichmentIdle {
		return T("Idle maintenance is off")
	}
	if a.enrichment.running && a.enrichment.background {
		return T("Idle maintenance is running")
	}
	if a.enrichmentOffline() {
		return T("Idle maintenance is paused while offline")
	}
	if a.settings.LowPower {
		return T("Idle maintenance paused by Energy Saver")
	}
	if a.enrichment.networkKnown && a.enrichment.networkMetered {
		return T("Idle maintenance is paused on metered networks")
	}
	if enrichmentOnBattery() {
		return T("Idle maintenance is paused on battery")
	}
	if a.windowHidden || a.windowMinimized {
		return T("Idle maintenance paused while the window is hidden")
	}
	if a.pl != nil && (a.pl.Playing() || a.pl.Loading()) {
		return T("Idle maintenance yields to playback")
	}
	if a.enrichment.service == nil || a.enrichment.store == nil || a.vault.snapshot == nil {
		return T("Background updates are waiting for your music library.")
	}
	if a.enrichment.idleWaiting {
		return T("Waiting for five minutes without input")
	}
	return T("Idle maintenance is ready")
}

func (a *app) enrichmentPanel(c *ui.Context) {
	if a.vault.snapshot == nil {
		return
	}
	p := a.pal
	kind := a.enrichment.kind
	if kind == "" {
		kind = enrich.LyricsKind
	}
	labels := make([]string, len(enrichmentKinds))
	at := 0
	for i, item := range enrichmentKinds {
		labels[i] = item.label
		if item.kind == kind {
			at = i
		}
	}
	candidates := a.enrichmentCandidates(kind)
	panel := ui.Column(c.Key("enrichment-panel")).Padding(16).Gap(12).Radius(14).Background(p.surface).Border(1, p.hairline).Margin(0, 0, 14, 0).
		Role(ui.RoleRegion).Label(T("Lyrics and Covers")).Description(T("Fill in missing information without changing your music files."))
	panel.Children(func() {
		ui.Text(c, T("Lyrics and Covers")).FontSize(15).FontWeight(700)
		ui.Text(c, T("New songs are filled in automatically. You can also update songs already in your library.")).
			FontSize(11.5).TextColor(p.muted).MaxWidth(760)
		ui.Column(c.Key("enrichment-connection")).Gap(8).Padding(10).Radius(10).Background(p.bg).Children(func() {
			ui.Row(c).Gap(12).Wrap().AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(3).Grow(1).Children(func() {
					ui.Text(c, T("Music Information")).FontSize(12).FontWeight(650)
					ui.Text(c, a.enrichmentNetworkStatus()).FontSize(11).TextColor(p.muted)
				})
				offline := ui.Switch(c.Key("offline-enrichment"), &a.settings.EnrichmentOffline).Label(T("Use Saved Information Only")).Disabled(!a.settings.EnrichmentEnabled)
				if offline.Changed() {
					a.setEnrichmentOffline(a.settings.EnrichmentOffline)
				}
				idle := ui.Switch(c.Key("idle-enrichment"), &a.settings.EnrichmentIdle).Label(T("Update in the Background")).Disabled(!a.settings.EnrichmentEnabled)
				if idle.Changed() {
					a.setEnrichmentIdle(a.settings.EnrichmentIdle)
				}
				if ui.Button(c.Key("clear-enrichment-cache"), T("Clear Saved Information")).Disabled(a.enrichment.service == nil || a.enrichment.cacheBusy || a.enrichment.running || a.enrichment.preparing).Clicked() {
					a.clearEnrichmentCache()
				}
			})
			if a.settings.EnrichmentIdle {
				ui.Text(c, a.enrichmentIdleStatus()).FontSize(10.5).TextColor(p.faint)
			}
		})
		ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				ui.Text(c, T("What to Update")).FontSize(10.5).FontWeight(650).TextColor(p.faint)
				if selected, ok := choice(c, "enrichment-kind", T("What to Update"), labels, at); ok {
					a.enrichment.kind = enrichmentKinds[selected].kind
				}
			})
			if a.enrichment.running {
				if pillButton(c.Key("cancel-enrichment"), iconX, T("Stop"), p.hover, p.text).Clicked() {
					a.cancelEnrichment(T("Stopped. Saved information was kept."))
				}
			} else {
				run := ui.Button(c.Key("run-enrichment"), T("Update Library")).Disabled(!a.settings.EnrichmentEnabled || a.enrichmentOffline() || a.enrichment.preparing || len(candidates) == 0)
				if !a.settings.EnrichmentEnabled {
					run.Description(T("Turn on automatic lyrics and covers in Settings first"))
				} else if a.enrichmentOffline() {
					run.Disabled(true).Description(T("Offline. Cached answers are still available"))
				} else if a.pl != nil && (a.pl.Playing() || a.pl.Loading()) {
					run.Disabled(true).Description(T("Pause music before updating the library"))
				} else {
					run.Description(Tf("%d songs can be updated", len(candidates)))
				}
				if run.Clicked() {
					chosen := a.enrichment.kind
					if chosen == "" {
						chosen = enrich.LyricsKind
					}
					a.startEnrichment(chosen)
				}
			}
		})
		if !a.settings.EnrichmentEnabled {
			ui.Text(c, T("Automatic updates are turned off in Settings.")).FontSize(11.5).TextColor(p.faint)
		}
		if a.enrichment.failed != "" {
			ui.Text(c, a.enrichment.failed).FontSize(12).TextColor(p.danger)
		}
		if a.enrichment.running || a.enrichment.total > 0 {
			ui.Column(c).Gap(6).Children(func() {
				ui.Row(c).Gap(10).Children(func() {
					ui.Text(c, a.enrichment.current).FontSize(12).Grow(1).MinWidth(0).SingleLine()
					ui.Text(c, fmt.Sprintf("%d / %d", a.enrichment.done, a.enrichment.total)).FontSize(12).TextColor(p.muted)
				})
				if a.enrichment.total > 0 {
					ui.Box(c).Height(4).Radius(2).Background(p.press).Children(func() {
						ui.Box(c).WidthPercent(float32(a.enrichment.done) / float32(a.enrichment.total) * 100).Height(4).Radius(2).Background(p.accent)
					})
				}
			})
		}
		if a.enrichment.status != "" {
			ui.Text(c, a.enrichment.status).FontSize(11.5).TextColor(p.muted)
		}
		if a.enrichment.total > 0 {
			ui.Text(c, Tf("Added %d · Already saved %d · Needs review %d · Skipped %d · Couldn't update %d", a.enrichment.cached, a.enrichment.autoApplied, a.enrichment.review, a.enrichment.skipped, a.enrichment.failures)).
				FontSize(11.5).TextColor(p.muted)
		}
		a.enrichmentReviewQueue(c)
	})
}

func (a *app) enrichmentReviewQueue(c *ui.Context) {
	if len(a.enrichment.reviews) == 0 {
		return
	}
	p := a.pal
	ui.Text(c, Tf("Needs Your Review (%d)", len(a.enrichment.reviews))).FontSize(13).FontWeight(700).Margin(4, 0, 0, 0)
	for i, review := range a.enrichment.reviews {
		if i >= 8 {
			ui.Text(c, T("More matches need your review.")).FontSize(11).TextColor(p.faint)
			break
		}
		name := T("Unknown song")
		for _, track := range a.vault.snapshot.Tracks {
			if track.Track.ID == review.TrackID {
				name = track.Track.Name
				break
			}
		}
		row := ui.Column(c.Key(fmt.Sprintf("enrichment-review-%d", i))).Padding(10).Gap(6).Radius(10).Background(p.bg).Border(1, p.hairline)
		row.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Gap(2).Grow(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontSize(12).FontWeight(650).SingleLine()
					kind := T("Music information")
					if review.Kind == enrich.LyricsKind {
						kind = T("Lyrics")
					} else if review.Kind == enrich.ArtworkKind {
						kind = T("Cover")
					}
					ui.Text(c, kind).FontSize(10.5).TextColor(p.muted).SingleLine()
				})
				if review.Provenance.SourceURL != "" {
					if ui.Button(c.Key(fmt.Sprintf("review-source-%d", i)), T("View Source")).Clicked() {
						_ = mygo.Shell.OpenExternal(review.Provenance.SourceURL)
					}
				}
				if ui.Button(c.Key(fmt.Sprintf("review-keep-%d", i)), T("Use This Match")).Disabled(a.enrichment.reviewBusy).Clicked() {
					a.resolveEnrichmentReview(review.Key, true)
				}
				if ui.Button(c.Key(fmt.Sprintf("review-discard-%d", i)), T("Ignore")).Disabled(a.enrichment.reviewBusy).Clicked() {
					a.resolveEnrichmentReview(review.Key, false)
				}
			})
		})
	}
}
