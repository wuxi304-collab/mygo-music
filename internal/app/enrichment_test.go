package app

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	enrich "musme/internal/enrichment"
	"musme/internal/local"
	"musme/internal/lyrics"
	"musme/internal/music"
)

type enrichmentTestProvider struct {
	calls     chan enrich.Request
	started   chan struct{}
	release   chan struct{}
	candidate enrich.CandidateIdentity
	lyrics    enrich.Lyrics
	artwork   string
	portrait  string
}

func (p *enrichmentTestProvider) Info() enrich.ProviderInfo {
	return enrich.ProviderInfo{Name: "Test Lyrics", Requirements: []enrich.Requirement{enrich.NeedTitle, enrich.NeedArtist}}
}

func (p *enrichmentTestProvider) Lyrics(ctx context.Context, req enrich.Request, _ enrich.HTTPDoer) (enrich.Answer[enrich.Lyrics], error) {
	if p.calls != nil {
		p.calls <- req
	}
	if p.started != nil {
		p.started <- struct{}{}
	}
	if p.release != nil {
		select {
		case <-p.release:
		case <-ctx.Done():
			return enrich.Answer[enrich.Lyrics]{}, ctx.Err()
		}
	}
	candidate := p.candidate
	if candidate.Title == "" {
		candidate = enrich.CandidateIdentity{Title: req.Title, Artist: req.Artist, Album: req.Album, DurationMS: req.DurationMS, RecordingID: req.Identity.RecordingID}
	}
	data := p.lyrics
	if data.State == "" {
		data = enrich.Lyrics{Original: "words", State: enrich.LyricPlain}
	}
	return enrich.Answer[enrich.Lyrics]{
		Data: data, Candidate: candidate,
		Provenance:     enrich.Provenance{Provider: "Test Lyrics", SourceURL: "https://example.invalid/lyrics"},
		AnswersRequest: true,
	}, nil
}

func (p *enrichmentTestProvider) Artwork(ctx context.Context, req enrich.Request, _ enrich.HTTPDoer) (enrich.Answer[enrich.Artwork], error) {
	if p.calls != nil {
		p.calls <- req
	}
	candidate := p.candidate
	if candidate.Title == "" {
		candidate = enrich.CandidateIdentity{Title: req.Title, Artist: req.Artist, Album: req.Album, DurationMS: req.DurationMS, ReleaseMBID: req.Identity.ReleaseMBID}
	}
	return enrich.Answer[enrich.Artwork]{
		Data: enrich.Artwork{URL: p.artwork, MIMEType: "image/jpeg", Width: 1000, Height: 1000}, Candidate: candidate,
		Provenance:     enrich.Provenance{Provider: "Test Artwork", SourceURL: "https://example.invalid/artwork"},
		AnswersRequest: true,
	}, nil
}

func (p *enrichmentTestProvider) ArtistImage(ctx context.Context, req enrich.Request, _ enrich.HTTPDoer) (enrich.Answer[enrich.ArtistImage], error) {
	if p.calls != nil {
		p.calls <- req
	}
	candidate := p.candidate
	if candidate.Title == "" {
		candidate = enrich.CandidateIdentity{Title: req.Title, Artist: req.Artist, ArtistID: req.Identity.ArtistID}
	}
	return enrich.Answer[enrich.ArtistImage]{
		Data: enrich.ArtistImage{URL: p.portrait, MIMEType: "image/jpeg", Width: 800, Height: 1200}, Candidate: candidate,
		Provenance:     enrich.Provenance{Provider: "Test Artist Image", SourceURL: "https://example.invalid/artist"},
		AnswersRequest: true,
	}, nil
}

type enrichmentBlockingProvider struct {
	started chan struct{}
	ended   chan struct{}
}

func (p *enrichmentBlockingProvider) Info() enrich.ProviderInfo {
	return enrich.ProviderInfo{Name: "Blocking Lyrics", Requirements: []enrich.Requirement{enrich.NeedTitle, enrich.NeedArtist}}
}

func (p *enrichmentBlockingProvider) Lyrics(ctx context.Context, req enrich.Request, _ enrich.HTTPDoer) (enrich.Answer[enrich.Lyrics], error) {
	p.started <- struct{}{}
	<-ctx.Done()
	close(p.ended)
	return enrich.Answer[enrich.Lyrics]{}, ctx.Err()
}

func enrichmentTestService(t *testing.T, provider *enrichmentTestProvider) (*enrich.Service, *enrich.StateStore) {
	t.Helper()
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterArtwork(provider); err != nil {
		t.Fatal(err)
	}
	return service, state
}

func enrichmentPower(t *testing.T, battery bool) {
	t.Helper()
	old := enrichmentOnBattery
	enrichmentOnBattery = func() bool { return battery }
	t.Cleanup(func() { enrichmentOnBattery = old })
}

func enrichmentVaultApp(t *testing.T) (*app, string, []byte) {
	t.Helper()
	a := newTestApp()
	a.route = route{page: pageVault, src: "fake"}
	a.settings.EnrichmentEnabled = true
	path := filepath.Join(t.TempDir(), "song.flac")
	before := []byte("original audio bytes")
	if err := os.WriteFile(path, before, 0o600); err != nil {
		t.Fatal(err)
	}
	track := song("track", "Song", "Artist")
	track.Source = local.ID
	track.UUID = "123e4567-e89b-42d3-a456-426614174000"
	track.Artists[0].ID = "artist"
	track.Album.ID = "album"
	track.Album.Name = "Album"
	a.vault.snapshot = &local.VaultSnapshot{
		Total: 1,
		Tracks: []local.VaultTrack{{
			Track: track, Path: path, RecordingID: "recording", FileID: "file",
			Available: "present", Lyrics: "missing",
		}},
	}
	return a, path, before
}

// A newly indexed song requests missing lyrics and artwork, keeps ambiguous matches for review, and never changes its audio.
func TestAutomaticEnrichmentFillsOnlyMissingInformation(t *testing.T) {
	enrichmentPower(t, false)
	a, path, before := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{
		calls: make(chan enrich.Request, 4), artwork: "https://example.invalid/cover.jpg",
		candidate: enrich.CandidateIdentity{Title: "Song", Artist: "Artist", Album: "Album", DurationMS: 200000, RecordingID: "recording", ReleaseID: "album"},
	}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	a.vault.snapshot.Tracks[0].Cover = false
	a.vault.snapshot.Tracks[0].Lyrics = "missing"
	complete := song("complete", "Complete", "Artist")
	complete.Source = local.ID
	a.vault.snapshot.Tracks = append(a.vault.snapshot.Tracks, local.VaultTrack{
		Track: complete, Path: path, Available: "present", Cover: true, Lyrics: "present",
	})
	a.enrichment.newTracks = []string{"track", "complete"}
	ch := posts(a)
	a.startNewTrackEnrichment()
	until(t, ch, func() bool { return !a.enrichment.running && a.enrichment.done == 2 })
	if a.enrichment.autoApplied != 1 || a.enrichment.review != 1 || a.enrichment.failures != 0 || a.enrichment.skipped != 1 {
		t.Fatalf("automatic task did not apply exact lyrics, review artwork and skip the complete song: %+v", a.enrichment)
	}
	if len(provider.calls) != 2 {
		t.Fatalf("requested %d updates for one incomplete song", len(provider.calls))
	}
	for i := 0; i < 2; i++ {
		if req := wait(t, provider.calls, "automatic request"); req.Identity.TrackID != "track" {
			t.Fatalf("requested existing information for %q", req.Identity.TrackID)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("automatic enrichment changed the audio: %q, err=%v", after, err)
	}
}

// A network drop keeps pending songs and a connection return resumes them.
func TestAutomaticEnrichmentResumesAfterNetworkReturn(t *testing.T) {
	enrichmentPower(t, false)
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{calls: make(chan enrich.Request, 2)}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	a.enrichment.newTracks = []string{"track"}
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: false})
	if len(a.enrichment.newTracks) != 1 || a.enrichment.running {
		t.Fatal("going offline lost pending work")
	}

	ch := posts(a)
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	until(t, ch, func() bool { return !a.enrichment.running && a.enrichment.done == 1 })
	if got := wait(t, provider.calls, "request after reconnect"); got.Identity.TrackID != "track" {
		t.Fatalf("reconnect requested %q", got.Identity.TrackID)
	}
	if len(a.enrichment.newTracks) != 0 || service.Offline() {
		t.Fatal("reconnect left stale offline or pending state")
	}
}

// Songs discovered during an automatic batch start after that batch finishes.
func TestAutomaticEnrichmentContinuesWithTheNextBatch(t *testing.T) {
	enrichmentPower(t, false)
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{
		calls: make(chan enrich.Request, 4), started: make(chan struct{}, 4),
	}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	second := a.vault.snapshot.Tracks[0]
	second.Track.ID, second.Track.Name = "second", "Second"
	a.vault.snapshot.Tracks = append(a.vault.snapshot.Tracks, second)
	a.enrichment.newTracks = []string{"track"}
	ch := posts(a)
	a.startNewTrackEnrichment()
	wait(t, provider.started, "the first batch")
	a.enrichment.newTracks = []string{"second"}
	until(t, ch, func() bool {
		return !a.enrichment.running && a.enrichment.done == 1 && len(provider.calls) == 4
	})
	for _, want := range []string{"track", "track", "second", "second"} {
		if got := wait(t, provider.calls, "continued request"); got.Identity.TrackID != want {
			t.Fatalf("continued with %q, want %q", got.Identity.TrackID, want)
		}
	}
}

// Duplicate scan notifications never request the same song twice in a row.
func TestAutomaticEnrichmentDeduplicatesPendingSongs(t *testing.T) {
	if got := strings.Join(mergeTrackIDs([]string{"track", "", "track"}, []string{"second", "track"}), ","); got != "track,second" {
		t.Fatalf("pending songs = %q", got)
	}
}

// A song deleted before the library refresh leaves the queue, while songs discovered during that refresh stay pending.
func TestAutomaticEnrichmentPrunesOnlyTracksMissingAtRefreshStart(t *testing.T) {
	a := newTestApp()
	a.enrichment.newTracks = []string{"deleted", "discovered-during-refresh"}
	a.vault.newTracksAtStart = []string{"deleted"}
	a.finishVault(0, local.VaultSnapshot{}, nil)
	if got := strings.Join(a.enrichment.newTracks, ","); got != "discovered-during-refresh" {
		t.Fatalf("pending songs after refresh = %q", got)
	}
}

// Starting playback interrupts automatic work and keeps the current and remaining songs queued.
func TestAutomaticEnrichmentPlaybackCancellationRequeuesCurrentTrack(t *testing.T) {
	enrichmentPower(t, false)
	a, _, _ := enrichmentVaultApp(t)
	release := make(chan struct{})
	provider := &enrichmentTestProvider{started: make(chan struct{}, 2), release: release}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	second := a.vault.snapshot.Tracks[0]
	second.Track.ID, second.Track.Name = "second", "Second"
	a.vault.snapshot.Tracks = append(a.vault.snapshot.Tracks, second)
	a.enrichment.newTracks = []string{"track", "second", "track"}
	a.pl.Cue([]music.Track{a.vault.snapshot.Tracks[0].Track})
	a.startNewTrackEnrichment()
	wait(t, provider.started, "the interrupted request")
	a.pl.Hold(0)
	a.playbackChanged()
	if a.enrichment.running {
		t.Fatal("playback left automatic enrichment running")
	}
	close(release)
	if got := strings.Join(a.enrichment.newTracks, ","); got != "track,second" {
		t.Fatalf("cancelled work was not kept in order: %q", got)
	}
}

// Newly added songs wait for permission, AC power and a ready library snapshot.
func TestAutomaticEnrichmentRespectsItsStartGates(t *testing.T) {
	for _, tc := range []struct {
		name    string
		battery bool
		set     func(*app)
	}{
		{name: "battery", battery: true, set: func(*app) {}},
		{name: "disabled", set: func(a *app) { a.settings.EnrichmentEnabled = false }},
		{name: "low power", set: func(a *app) { a.settings.LowPower = true }},
		{name: "offline", set: func(a *app) { a.settings.EnrichmentOffline = true }},
		{name: "metered", set: func(a *app) { a.enrichment.networkKnown, a.enrichment.networkMetered = true, true }},
		{name: "no snapshot", set: func(a *app) { a.vault.snapshot = nil }},
		{name: "preparing", set: func(a *app) { a.enrichment.preparing = true }},
		{name: "cache clear", set: func(a *app) { a.enrichment.cacheBusy = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			enrichmentPower(t, false)
			if tc.battery {
				enrichmentPower(t, true)
			}
			a, _, _ := enrichmentVaultApp(t)
			service, state := enrichmentTestService(t, &enrichmentTestProvider{})
			a.enrichment.service, a.enrichment.store = service, state
			a.enrichment.newTracks = []string{"track"}
			tc.set(a)
			a.startNewTrackEnrichment()
			if a.enrichment.running || len(a.enrichment.newTracks) != 1 {
				t.Fatalf("gated work started or lost its pending song: %+v", a.enrichment)
			}
		})
	}
}

// Turning off automatic enrichment disables manual updates until it is enabled again.
func TestEnrichmentCanBeDisabled(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	a.settings.EnrichmentEnabled = false
	tt := ui.NewTester(a.view, 1280, 850)
	tt.Frame()
	vaultReveal(t, tt, "Update Library")
	run, ok := tt.AccessByRole(ui.RoleButton, "Update Library")
	if !ok || !run.Disabled {
		t.Fatalf("default-off task is enabled: %+v, present=%v", run, ok)
	}
}

// A Vault task sends stable identity and necessary metadata, caches the answer, and never rewrites the audio file.
func TestEnrichmentTaskCachesWithoutWritingAudio(t *testing.T) {
	a, path, before := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{calls: make(chan enrich.Request, 1)}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	ch := posts(a)
	tt := ui.NewTester(a.view, 1280, 850)
	tt.Frame()
	vaultReveal(t, tt, "Update Library")
	if err := tt.Click("Update Library"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return !a.enrichment.running && a.enrichment.done == 1 })
	req := wait(t, provider.calls, "enrichment request")
	if req.Identity.TrackID != "track" || req.Identity.UUID != "123e4567-e89b-42d3-a456-426614174000" || req.Identity.RecordingID != "recording" || req.Identity.LocalFileID != "file" {
		t.Fatalf("stable identity was not mapped: %+v", req.Identity)
	}
	if req.Identity.LocalReleaseID != a.vault.snapshot.Tracks[0].Track.Album.ID {
		t.Fatalf("local release identity was not mapped: %+v", req.Identity)
	}
	if req.Title != "Song" || req.Artist != "Artist" || req.Album != "Album" || req.DurationMS != 200000 {
		t.Fatalf("necessary metadata changed: %+v", req)
	}
	if a.enrichment.autoApplied != 1 || a.enrichment.failures != 0 || state.LockedFingerprint(enrich.LyricsKind, "track") == "" {
		t.Fatalf("task did not cache and lock the exact answer: %+v", a.enrichment)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("audio changed after enrichment: %q, err=%v", after, err)
	}
}

// Ambiguous lyrics are retained for review, and Use This Match resolves the review without touching source files.
func TestEnrichmentReviewCanBeKeptExplicitly(t *testing.T) {
	a, path, before := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{
		calls: make(chan enrich.Request, 1),
		candidate: enrich.CandidateIdentity{
			Title: "Song", Artist: "Artist", Album: "Other Album", DurationMS: 200000,
		},
	}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	ch := posts(a)
	tt := ui.NewTester(a.view, 1280, 850)
	tt.Frame()
	vaultReveal(t, tt, "Update Library")
	if err := tt.Click("Update Library"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return !a.enrichment.running && len(a.enrichment.reviews) == 1 })
	tt.Frame()
	if a.enrichment.review != 1 || a.enrichment.autoApplied != 0 {
		t.Fatalf("ambiguous answer was auto-applied: %+v", a.enrichment)
	}
	vaultReveal(t, tt, "Use This Match")
	if err := tt.Click("Use This Match"); err != nil {
		t.Fatal(err)
	}
	until(t, ch, func() bool { return len(a.enrichment.reviews) == 0 })
	if state.LockedFingerprint(enrich.LyricsKind, "track") == "" {
		t.Fatal("keeping a review did not lock its accepted payload")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("review resolution changed audio: %q, err=%v", after, err)
	}
}

// Canceling a task rejects its late completion and keeps the last completed cache state.
func TestEnrichmentRejectsObsoleteCompletion(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	a.enrichment.gen, a.enrichment.running = 4, true
	a.enrichment.done = 1
	a.cancelEnrichment("paused")
	a.finishEnrichment(3, "late")
	if a.enrichment.running || a.enrichment.done != 1 || a.enrichment.status != "paused" {
		t.Fatalf("obsolete completion replaced cancellation: %+v", a.enrichment)
	}
}

// Losing the network cancels provider work, and recovery never starts it again.
func TestEnrichmentNetworkLossCancelsWithoutAutoRecovery(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentBlockingProvider{started: make(chan struct{}, 1), ended: make(chan struct{})}
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	a.enrichment.service, a.enrichment.store = service, state
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	a.startEnrichment(enrich.LyricsKind)
	wait(t, provider.started, "provider call")
	a.vault.snapshot = nil
	a.setEnrichmentNetwork(mygo.NetworkStatus{})
	wait(t, provider.ended, "provider cancellation")
	if a.enrichment.running || !service.Offline() || a.enrichment.status != "Offline. Cached answers were kept." {
		t.Fatalf("offline transition did not cancel provider work: %+v offline=%v", a.enrichment, service.Offline())
	}
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	if a.enrichment.running || service.Offline() {
		t.Fatalf("recovery did not restore an idle online service: %+v offline=%v", a.enrichment, service.Offline())
	}
	select {
	case <-provider.started:
		t.Fatal("network recovery automatically started another provider call")
	default:
	}
}

// Explicit offline mode blocks tasks while accepted cached lyrics remain readable.
func TestEnrichmentOfflineKeepsCachedAnswers(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{calls: make(chan enrich.Request, 2)}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	req := enrichmentRequest(a.vault.snapshot.Tracks[0])
	if result, err := service.Lyrics(context.Background(), req); err != nil || !result.Found {
		t.Fatalf("could not seed accepted cache: result=%+v err=%v", result, err)
	}
	a.vault.snapshot = nil
	a.setEnrichmentOffline(true)
	a.startEnrichment(enrich.LyricsKind)
	if !service.Offline() || a.enrichment.running {
		t.Fatalf("explicit offline mode allowed a task: %+v offline=%v", a.enrichment, service.Offline())
	}
	result, accepted, err := service.LookupLyrics(context.Background(), req)
	if err != nil || !accepted || !result.Found || result.Data.Original != "words" {
		t.Fatalf("offline cache lookup failed: result=%+v accepted=%v err=%v", result, accepted, err)
	}
	a.setEnrichmentNetwork(mygo.NetworkStatus{})
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	if !a.enrichmentOffline() {
		t.Fatal("network recovery overrode explicit offline mode")
	}
	if len(provider.calls) != 1 {
		t.Fatalf("offline mode called providers %d times", len(provider.calls))
	}
}

// Settings exposes the same explicit offline control without starting provider work.
func TestEnrichmentOfflineSettingDoesNotStartWork(t *testing.T) {
	a := newTestApp()
	a.settings.EnrichmentEnabled = true
	tt := ui.NewTester(a.settingsView, 780, 1200)
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleSwitch, "Use Saved Information Only")
	tt.Frame()
	if !a.settings.EnrichmentOffline || a.enrichment.running || a.enrichment.preparing {
		t.Fatalf("offline setting started work or was not saved: %+v", a.enrichment)
	}
}

// The Vault offline switch disables provider tasks and can be switched back.
func TestEnrichmentOfflineControlDisablesRun(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	tt := ui.NewTester(a.view, 1280, 850)
	tt.Frame()
	vaultReveal(t, tt, "Use Saved Information Only")
	clickSettingRole(t, tt, ui.RoleSwitch, "Use Saved Information Only")
	tt.Frame()
	if !a.settings.EnrichmentOffline {
		t.Fatal("offline switch did not update settings")
	}
	run, ok := tt.AccessByRole(ui.RoleButton, "Update Library")
	if !ok || !run.Disabled {
		t.Fatalf("offline task button is enabled: %+v present=%v", run, ok)
	}
	clickSettingRole(t, tt, ui.RoleSwitch, "Use Saved Information Only")
	tt.Frame()
	run, ok = tt.AccessByRole(ui.RoleButton, "Update Library")
	if !ok || run.Disabled {
		t.Fatalf("online task button stayed disabled: %+v present=%v", run, ok)
	}
}

// Clearing enrichment cache removes cached answers but keeps listener lyrics and durable locks.
func TestEnrichmentCacheClearPreservesListenerLyricsAndLocks(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	dir := t.TempDir()
	cache, err := enrich.NewDiskCache(dir, 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	provider := &enrichmentTestProvider{}
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := enrich.NewService(enrich.Config{Cache: cache, State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	req := enrichmentRequest(a.vault.snapshot.Tracks[0])
	if _, err := service.Lyrics(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	lock := state.LockedFingerprint(enrich.LyricsKind, req.Identity.TrackID)
	if lock == "" {
		t.Fatal("fixture did not create a durable lock")
	}
	a.enrichment.service, a.enrichment.store = service, state
	track := a.vault.snapshot.Tracks[0].Track
	a.pl.Cue([]music.Track{track})
	listener := []lyrics.Line{{Text: "listener words"}}
	a.setListenerLyrics(listener, lyrics.Meta{Source: "listener"})
	ch := posts(a)
	a.clearEnrichmentCache()
	until(t, ch, func() bool { return !a.enrichment.cacheBusy })
	lines, loaded := a.pl.Lyrics()
	if !loaded || !equalLyricLines(lines, listener) || !a.enrichment.lyricListenerOwned[a.currentLyricTrackKey()] {
		t.Fatalf("cache clear replaced listener lyrics: %+v", lines)
	}
	if state.LockedFingerprint(enrich.LyricsKind, req.Identity.TrackID) != lock {
		t.Fatal("cache clear removed a durable user lock")
	}
	if _, accepted, err := service.LookupLyrics(context.Background(), req); err != nil || accepted {
		t.Fatalf("cached answer survived clear: accepted=%v err=%v", accepted, err)
	}
	if usage, err := service.CacheUsage(); err != nil || usage != 0 {
		t.Fatalf("cache usage after clear=%d err=%v", usage, err)
	}
}

// Eligibility excludes missing files, existing lyrics and requests without enough identity to query safely.
func TestEnrichmentCandidatesUseRealEvidence(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	missing := a.vault.snapshot.Tracks[0]
	missing.Available = "missing"
	existing := missing
	existing.Available, existing.Lyrics = "present", "timed"
	unknownArtist := missing
	unknownArtist.Track.Artists = nil
	a.vault.snapshot.Tracks = []local.VaultTrack{missing, existing, unknownArtist}
	if got := a.enrichmentCandidates(enrich.LyricsKind); len(got) != 0 {
		t.Fatalf("ineligible tracks entered the task: %+v", got)
	}
}

type enrichmentIdleTimer struct {
	delay time.Duration
	fn    func()
}

func enrichmentIdleFixture(t *testing.T, count int) (*app, *enrichmentTestProvider, chan enrich.Request, *[]enrichmentIdleTimer, *time.Duration, *bool) {
	t.Helper()
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{calls: make(chan enrich.Request, count+1)}
	service, state := enrichmentTestService(t, provider)
	a.enrichment.service, a.enrichment.store = service, state
	a.settings.EnrichmentIdle = true
	a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true})
	base := a.vault.snapshot.Tracks[0]
	tracks := make([]local.VaultTrack, count)
	for i := range tracks {
		tracks[i] = base
		tracks[i].Track.ID = string(rune('a' + i))
		tracks[i].Track.Name = "Song " + tracks[i].Track.ID
		tracks[i].FileID = "file-" + tracks[i].Track.ID
	}
	a.vault.snapshot.Tracks = tracks
	a.vault.snapshot.Total = count
	var timers []enrichmentIdleTimer
	idle := enrichmentIdleDelay
	battery := false
	oldAfter, oldIdle, oldBattery := enrichmentAfter, enrichmentIdleTime, enrichmentOnBattery
	enrichmentAfter = func(delay time.Duration, fn func()) {
		timers = append(timers, enrichmentIdleTimer{delay: delay, fn: fn})
	}
	enrichmentIdleTime = func() time.Duration { return idle }
	enrichmentOnBattery = func() bool { return battery }
	t.Cleanup(func() {
		a.cancelEnrichmentIdle()
		enrichmentAfter, enrichmentIdleTime, enrichmentOnBattery = oldAfter, oldIdle, oldBattery
	})
	return a, provider, provider.calls, &timers, &idle, &battery
}

// Idle maintenance waits for real input inactivity, caps each batch at eight, then rotates the cursor.
func TestEnrichmentIdleWaitsCapsAndRotates(t *testing.T) {
	a, provider, calls, timers, idle, _ := enrichmentIdleFixture(t, 12)
	ch := posts(a)
	a.scheduleEnrichmentIdle(enrichmentIdleDelay)
	if len(*timers) != 1 || (*timers)[0].delay != enrichmentIdleDelay {
		t.Fatalf("idle timer=%+v", *timers)
	}
	*idle = enrichmentIdleDelay - time.Second
	(*timers)[0].fn()
	if a.enrichment.running || len(*timers) != 2 {
		t.Fatalf("active input started idle work: %+v timers=%+v", a.enrichment, *timers)
	}
	*idle = enrichmentIdleDelay
	(*timers)[1].fn()
	if !a.enrichment.running || !a.enrichment.background || a.enrichment.total != 8 {
		t.Fatalf("idle batch was not bounded: %+v", a.enrichment)
	}
	until(t, ch, func() bool { return !a.enrichment.running })
	for i := 0; i < 8; i++ {
		if got := wait(t, calls, "first idle request").Identity.TrackID; got != string(rune('a'+i)) {
			t.Fatalf("first batch order[%d]=%q", i, got)
		}
	}
	if len(*timers) != 3 || (*timers)[2].delay != enrichmentIdleInterval || a.enrichment.background {
		t.Fatalf("idle follow-up=%+v background=%v", (*timers)[2], a.enrichment.background)
	}
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "second-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	a.enrichment.service, a.enrichment.store = service, state
	(*timers)[2].fn()
	until(t, ch, func() bool { return !a.enrichment.running })
	for i := 0; i < 8; i++ {
		want := string(rune('a' + 8 + i))
		if i >= 4 {
			want = string(rune('a' + i - 4))
		}
		if got := wait(t, calls, "rotated idle request").Identity.TrackID; got != want {
			t.Fatalf("second batch order[%d]=%q want=%q", i, got, want)
		}
	}
}

// Playback and resource gates prevent idle work, and playback cancels an active provider call.
func TestEnrichmentIdleGatesAndPlaybackCancellation(t *testing.T) {
	t.Run("gates", func(t *testing.T) {
		a, _, _, timers, _, _ := enrichmentIdleFixture(t, 1)
		ch := posts(a)
		blocking := &enrichmentBlockingProvider{started: make(chan struct{}, 1), ended: make(chan struct{})}
		state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), State: state})
		if err := service.RegisterLyrics(blocking); err != nil {
			t.Fatal(err)
		}
		a.enrichment.service, a.enrichment.store = service, state
		a.startEnrichmentIdle()
		wait(t, blocking.started, "idle provider call")
		a.pl.Hold(0)
		a.cancelEnrichment("Paused for playback")
		wait(t, blocking.ended, "playback cancellation")
		until(t, ch, func() bool { return !a.enrichment.running })
		if a.enrichment.background || len(*timers) != 0 {
			t.Fatalf("playback left idle work scheduled: %+v timers=%+v", a.enrichment, *timers)
		}
	})
	for _, tc := range []struct {
		name string
		set  func(*app, *bool)
	}{
		{"disabled", func(a *app, _ *bool) { a.settings.EnrichmentIdle = false }},
		{"permission", func(a *app, _ *bool) { a.settings.EnrichmentEnabled = false }},
		{"offline", func(a *app, _ *bool) { a.settings.EnrichmentOffline = true }},
		{"metered", func(a *app, _ *bool) { a.enrichment.networkMetered = true }},
		{"battery", func(_ *app, battery *bool) { *battery = true }},
		{"low power", func(a *app, _ *bool) { a.settings.LowPower = true }},
		{"hidden", func(a *app, _ *bool) { a.windowHidden = true }},
		{"minimized", func(a *app, _ *bool) { a.windowMinimized = true }},
		{"playing", func(a *app, _ *bool) { a.pl.Hold(0) }},
		{"no snapshot", func(a *app, _ *bool) { a.vault.snapshot = nil }},
		{"no providers", func(a *app, _ *bool) { a.enrichment.service = nil }},
		{"running", func(a *app, _ *bool) { a.enrichment.running = true }},
		{"preparing", func(a *app, _ *bool) { a.enrichment.preparing = true }},
		{"cache clear", func(a *app, _ *bool) { a.enrichment.cacheBusy = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, _, timers, _, battery := enrichmentIdleFixture(t, 1)
			tc.set(a, battery)
			a.scheduleEnrichmentIdle(enrichmentIdleDelay)
			if len(*timers) != 0 || a.enrichmentIdleAllowed() {
				t.Fatalf("gate allowed idle scheduling: %+v timers=%+v", a.enrichment, *timers)
			}
		})
	}
}

// Turning idle maintenance off or moving to a metered network cancels its active provider call.
func TestEnrichmentIdleCanBeStoppedMidBatch(t *testing.T) {
	for _, stop := range []string{"switch off", "metered network"} {
		t.Run(stop, func(t *testing.T) {
			a, _, _, timers, _, _ := enrichmentIdleFixture(t, 1)
			provider := &enrichmentBlockingProvider{started: make(chan struct{}, 1), ended: make(chan struct{})}
			state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
			if err != nil {
				t.Fatal(err)
			}
			service := enrich.NewService(enrich.Config{Cache: enrich.NewMemoryCache(nil), State: state})
			if err := service.RegisterLyrics(provider); err != nil {
				t.Fatal(err)
			}
			a.enrichment.service, a.enrichment.store = service, state
			a.startEnrichmentIdle()
			wait(t, provider.started, "idle provider call")
			if stop == "switch off" {
				a.setEnrichmentIdle(false)
			} else {
				a.setEnrichmentNetwork(mygo.NetworkStatus{Online: true, Metered: true})
			}
			wait(t, provider.ended, "idle cancellation")
			if a.enrichment.running || a.enrichment.background || len(*timers) != 0 {
				t.Fatalf("stop left idle work running: %+v timers=%+v", a.enrichment, *timers)
			}
		})
	}
}

// Replaced timers cannot start stale idle work, and manual tasks remain independent of the idle setting.
func TestEnrichmentIdleTimerInvalidationAndManualTasks(t *testing.T) {
	a, _, calls, timers, _, _ := enrichmentIdleFixture(t, 1)
	ch := posts(a)
	a.scheduleEnrichmentIdle(enrichmentIdleDelay)
	stale := (*timers)[0].fn
	a.scheduleEnrichmentIdle(enrichmentIdleDelay)
	stale()
	if a.enrichment.running || len(calls) != 0 {
		t.Fatal("stale timer started idle work")
	}
	a.cancelEnrichmentIdle()
	a.settings.EnrichmentIdle = false
	a.startEnrichment(enrich.LyricsKind)
	until(t, ch, func() bool { return !a.enrichment.running && a.enrichment.done == 1 })
	wait(t, calls, "manual request")
	if a.enrichment.background || len(*timers) != 2 {
		t.Fatalf("manual task depended on idle scheduling: %+v timers=%+v", a.enrichment, *timers)
	}
}

// Idle maintenance is default-off and the Vault switch enables only its scheduler, not a provider task.
func TestEnrichmentIdleControlDoesNotStartWork(t *testing.T) {
	a, _, calls, timers, _, _ := enrichmentIdleFixture(t, 1)
	a.settings.EnrichmentIdle = false
	tt := ui.NewTester(a.view, 1280, 850)
	tt.Frame()
	vaultReveal(t, tt, "Update in the Background")
	clickSettingRole(t, tt, ui.RoleSwitch, "Update in the Background")
	tt.Frame()
	if !a.settings.EnrichmentIdle || len(*timers) != 1 || a.enrichment.running || len(calls) != 0 {
		t.Fatalf("idle switch started work or failed to schedule: %+v timers=%+v", a.enrichment, *timers)
	}
}

// The online-enrichment permission survives the same settings load/save path as the rest of the app.
func TestEnrichmentPermissionRoundTrip(t *testing.T) {
	old, _ := mygo.App.Path(mygo.PathUserData)
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	defer mygo.App.SetPath(mygo.PathUserData, old)
	s := defaultSettings()
	if s.EnrichmentEnabled || s.EnrichmentIdle {
		t.Fatal("online enrichment or idle maintenance is enabled by default")
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	s.path, s.EnrichmentEnabled, s.EnrichmentOffline, s.EnrichmentIdle = path, true, true, true
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettings()
	if !loaded.EnrichmentEnabled || !loaded.EnrichmentOffline || !loaded.EnrichmentIdle {
		t.Fatal("online-enrichment permission, offline mode or idle maintenance did not survive restart")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil || values["enrichmentEnabled"] == nil {
		t.Fatalf("permission has no stable JSON key: %s, err=%v", raw, err)
	}
}

// Audit write failures are surfaced, and a full log rotates to one bounded backup.
func TestEnrichmentAuditReportsFailureAndRotates(t *testing.T) {
	t.Run("write failure", func(t *testing.T) {
		audit := &enrichmentAudit{path: filepath.Join(t.TempDir(), "missing", "audit.jsonl")}
		audit.Record(enrich.AuditEvent{Detail: "event"})
		if audit.AuditError() == nil {
			t.Fatal("audit write failure was hidden")
		}
	})
	t.Run("rotation", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "audit.jsonl")
		audit := &enrichmentAudit{path: path, maxBytes: 1}
		audit.Record(enrich.AuditEvent{Detail: "first"})
		audit.Record(enrich.AuditEvent{Detail: "second"})
		if audit.AuditError() != nil {
			t.Fatal(audit.AuditError())
		}
		backup, err := os.ReadFile(path + ".1")
		if err != nil || !bytes.Contains(backup, []byte("first")) {
			t.Fatalf("backup=%q err=%v", backup, err)
		}
		current, err := os.ReadFile(path)
		if err != nil || !bytes.Contains(current, []byte("second")) || bytes.Contains(current, []byte("first")) {
			t.Fatalf("current=%q err=%v", current, err)
		}
	})
}

// Vault requests reuse accepted global IDs without replacing source-scoped identity.
func TestEnrichmentRequestUsesAcceptedGlobalIdentity(t *testing.T) {
	track := local.VaultTrack{Track: music.Track{ID: "source-id", UUID: "123e4567-e89b-42d3-a456-426614174000"}, FileID: "bytes", RecordingID: "local-recording"}
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	review := enrich.ReviewRecord{
		Key: enrich.ReviewKey(enrich.LyricsKind, track.Track.ID), Kind: enrich.LyricsKind, TrackID: track.Track.ID,
		Data:      json.RawMessage(`{"Original":"candidate"}`),
		Candidate: enrich.CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174000", RecordingID: "remote-recording"},
		Match:     enrich.Match{Decision: enrich.Review},
	}
	if err := state.PutReview(review); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(review.Key, true); err != nil {
		t.Fatal(err)
	}
	req, err := enrichmentRequestWithState(track, state)
	if err != nil {
		t.Fatal(err)
	}
	if req.Identity.RecordingMBID != review.Candidate.RecordingMBID || req.Identity.RecordingID != "local-recording" || req.Identity.LocalRecordingID != "local-recording" || req.Identity.LocalFileID != "bytes" {
		t.Fatalf("identity boundaries collapsed: %+v", req.Identity)
	}
}

// Provider requests carry no local path, and canonical UUID remains distinct from the source track ID.
func TestEnrichmentRequestIdentityBoundaries(t *testing.T) {
	track := local.VaultTrack{Track: music.Track{ID: "source-id", UUID: "123e4567-e89b-42d3-a456-426614174000"}, Path: `C:\private\song.flac`, FileID: "bytes", RecordingID: "recording"}
	req := enrichmentRequest(track)
	if req.Identity.TrackID != "source-id" || req.Identity.UUID == req.Identity.TrackID || req.Identity.LocalRecordingID != "recording" {
		t.Fatalf("identity boundaries collapsed: %+v", req.Identity)
	}
	raw, _ := json.Marshal(req)
	if bytes.Contains(raw, []byte("private")) || bytes.Contains(raw, []byte(".flac")) {
		t.Fatalf("request exposes a local path: %s", raw)
	}
}

type enrichmentBlockingCache struct {
	base    enrich.Cache
	started chan struct{}
	release chan struct{}
}

func (c *enrichmentBlockingCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	select {
	case c.started <- struct{}{}:
	default:
	}
	<-c.release
	return c.base.Get(ctx, key)
}

func (c *enrichmentBlockingCache) Put(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.base.Put(ctx, key, value, ttl)
}

func bindEnrichmentTestIdentity(t *testing.T, state *enrich.StateStore, trackID string, candidate enrich.CandidateIdentity) {
	t.Helper()
	record := enrich.ReviewRecord{
		Key: enrich.ReviewKey(enrich.RecordingKind, trackID), Kind: enrich.RecordingKind, TrackID: trackID,
		Data: json.RawMessage(`{"Title":"Song"}`), Candidate: candidate, Match: enrich.Match{Decision: enrich.Review},
	}
	if err := state.PutReview(record); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(record.Key, true); err != nil {
		t.Fatal(err)
	}
}

func enrichmentMediaFixture(t *testing.T) (*app, *enrichmentTestProvider, *enrich.StateStore, enrich.Request) {
	t.Helper()
	a, _, _ := enrichmentVaultApp(t)
	track := a.vault.snapshot.Tracks[0]
	provider := &enrichmentTestProvider{
		calls:    make(chan enrich.Request, 3),
		artwork:  "https://example.invalid/cover.jpg",
		portrait: "https://example.invalid/artist.jpg",
		lyrics: enrich.Lyrics{State: enrich.LyricSynced, Lines: []enrich.LyricLine{
			{StartMS: 1000, EndMS: 2000, Text: "cached line"},
		}},
	}
	service, state := enrichmentTestService(t, provider)
	if err := service.RegisterArtistImage(provider); err != nil {
		t.Fatal(err)
	}
	bindEnrichmentTestIdentity(t, state, track.Track.ID, enrich.CandidateIdentity{
		ReleaseMBID: "123e4567-e89b-12d3-a456-426614174000",
	})
	req, err := enrichmentRequestWithState(track, state)
	if err != nil {
		t.Fatal(err)
	}
	for name, result := range map[string]enrich.Match{
		"lyrics":  serviceMustRun(t, func() (enrich.Result[enrich.Lyrics], error) { return service.Lyrics(context.Background(), req) }),
		"artwork": serviceMustRun(t, func() (enrich.Result[enrich.Artwork], error) { return service.Artwork(context.Background(), req) }),
		"portrait": serviceMustRun(t, func() (enrich.Result[enrich.ArtistImage], error) {
			return service.ArtistImage(context.Background(), req)
		}),
	} {
		if result.Decision != enrich.AutoApply {
			t.Fatalf("%s was not auto-applied: %+v", name, result)
		}
	}
	a.enrichment.service, a.enrichment.store = service, state
	return a, provider, state, req
}

func serviceMustRun[T any](t *testing.T, run func() (enrich.Result[T], error)) enrich.Match {
	t.Helper()
	result, err := run()
	if err != nil || !result.Found {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	return result.Match
}

// Accepted cache entries project only while the current Vault metadata and permission still match.
func TestCachedEnrichmentProjectsAcceptedMediaAndRejectsStaleIdentity(t *testing.T) {
	a, _, _, _ := enrichmentMediaFixture(t)
	ch := posts(a)
	a.startEnrichmentMedia()
	until(t, ch, func() bool { return a.enrichment.mediaDone })
	track := &a.vault.snapshot.Tracks[0].Track
	if got := a.displayTrack(track); got.Album.ImageURL != "https://example.invalid/cover.jpg" {
		t.Fatalf("accepted artwork was not projected: %+v", got)
	}
	if portrait, ok := a.verifiedPortraitForTrack(track); !ok || portrait.ArtistID != "artist" {
		t.Fatalf("accepted portrait was not projected: %+v, ok=%v", portrait, ok)
	}

	changed := *track
	changed.Name = "Renamed"
	if got := a.displayTrack(&changed); got.Album.ImageURL != "" {
		t.Fatalf("stale player metadata reused artwork: %+v", got)
	}
	a.vault.snapshot.Tracks[0].Track.Album.ID = "different-release"
	if got := a.displayTrack(track); got.Album.ImageURL != "" {
		t.Fatalf("same-name release reused artwork: %+v", got)
	}
	a.vault.snapshot.Tracks[0].Track.Album.ID = "album"
	indexed := *track
	indexed.Album.ImageURL = "https://example.invalid/indexed.jpg"
	if got := a.displayTrack(&indexed); got.Album.ImageURL != indexed.Album.ImageURL {
		t.Fatalf("enrichment replaced indexed artwork: %+v", got)
	}
	wrongArtist := *track
	wrongArtist.Artists = append([]music.Artist(nil), wrongArtist.Artists...)
	wrongArtist.Artists[0].ID = "another-artist"
	if _, ok := a.verifiedPortraitForTrack(&wrongArtist); ok {
		t.Fatal("portrait crossed artist identity")
	}
	wrongSource := *track
	wrongSource.Source = "fake"
	if got := a.displayTrack(&wrongSource); got.Album.ImageURL != "" {
		t.Fatalf("artwork crossed source identity: %+v", got)
	}
	a.settings.EnrichmentEnabled = false
	if got := a.displayTrack(track); got.Album.ImageURL != "" {
		t.Fatalf("disabled enrichment still projected artwork: %+v", got)
	}
}

// A name-only cached candidate stays hidden until its review is explicitly accepted.
func TestCachedEnrichmentReviewRequiresAcceptanceBeforeDisplay(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	provider := &enrichmentTestProvider{
		calls: make(chan enrich.Request, 1), artwork: "https://example.invalid/review.jpg",
		candidate: enrich.CandidateIdentity{Title: "Song", Artist: "Artist", Album: "Album"},
	}
	service, state := enrichmentTestService(t, provider)
	req, err := enrichmentRequestWithState(a.vault.snapshot.Tracks[0], state)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Artwork(context.Background(), req)
	if err != nil || !result.Found || result.Match.Decision != enrich.Review {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	a.enrichment.service, a.enrichment.store = service, state
	a.enrichment.reviews = state.Reviews()
	ch := posts(a)
	a.startEnrichmentMedia()
	until(t, ch, func() bool { return a.enrichment.mediaDone })
	track := &a.vault.snapshot.Tracks[0].Track
	if got := a.displayTrack(track); got.Album.ImageURL != "" {
		t.Fatalf("unaccepted review entered display: %+v", got)
	}

	a.resolveEnrichmentReview(enrich.ReviewKey(enrich.ArtworkKind, track.ID), true)
	until(t, ch, func() bool { return len(a.enrichment.reviews) == 0 && a.enrichment.mediaDone })
	if got := a.displayTrack(track); got.Album.ImageURL != provider.artwork {
		t.Fatalf("accepted review was not projected: %+v, media=%+v, lock=%q", got, a.enrichment.media, state.LockedFingerprint(enrich.ArtworkKind, track.ID))
	}
}

// Automatic lyrics yield to listener edits and clears, but unchanged automatic lines are removed when stale.
func TestCachedEnrichmentLyricsPreserveUserChangesAndRemoveStaleAutomaticLines(t *testing.T) {
	a, _, state, req := enrichmentMediaFixture(t)
	track := a.vault.snapshot.Tracks[0].Track
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(nil)
	lines, meta, ok := enrichmentLyrics(enrich.Lyrics{State: enrich.LyricSynced, Lines: []enrich.LyricLine{
		{StartMS: 1000, EndMS: 2000, Text: "cached line"},
	}}, enrich.Provenance{Provider: "Test Lyrics"})
	if !ok {
		t.Fatal("fixture lyrics were rejected")
	}
	a.enrichment.media = map[string]enrichmentMedia{
		track.ID: {request: enrichmentRequestKey(req), lyricLines: lines, lyricMeta: meta},
	}
	a.applyCachedLyrics()
	if got, _ := a.pl.Lyrics(); !reflect.DeepEqual(got, lines) {
		t.Fatalf("automatic lyrics were not applied: %+v", got)
	}

	edited := []lyrics.Line{{At: time.Second, End: 2 * time.Second, Text: "listener edit"}}
	a.pl.SetLyrics(edited)
	a.applyCachedLyrics()
	if got, _ := a.pl.Lyrics(); !reflect.DeepEqual(got, edited) {
		t.Fatalf("automatic lyrics overwrote an edit: %+v", got)
	}

	a.enrichment.lyricMedia = nil
	a.enrichment.lyricListenerOwned = nil
	a.pl.SetLyrics(nil)
	a.pl.SetLyricsInfo(lyrics.Meta{})
	a.applyCachedLyrics()
	a.pl.SetLyrics(nil)
	a.pl.SetLyricsInfo(lyrics.Meta{})
	a.applyCachedLyrics()
	if got, _ := a.pl.Lyrics(); len(got) != 0 {
		t.Fatalf("automatic lyrics undid a listener clear: %+v", got)
	}

	a.enrichment.lyricMedia = nil
	a.enrichment.lyricListenerOwned = nil
	a.pl.SetLyrics(nil)
	a.pl.SetLyricsInfo(lyrics.Meta{})
	a.applyCachedLyrics()
	a.vault.snapshot.Tracks[0].Track.Name = "Renamed"
	a.applyCachedLyrics()
	if got, loaded := a.pl.Lyrics(); !loaded || len(got) != 0 || a.pl.LyricsInfo() != (lyrics.Meta{}) {
		t.Fatalf("stale automatic lyrics remained: %+v, meta=%+v", got, a.pl.LyricsInfo())
	}

	a.vault.snapshot.Tracks[0].Track.Name = track.Name
	if _, err := enrichmentRequestWithState(a.vault.snapshot.Tracks[0], state); err != nil {
		t.Fatal(err)
	}
	a.enrichment.lyricMedia = nil
	a.enrichment.lyricListenerOwned = nil
	a.pl.SetLyrics(nil)
	a.pl.SetLyricsInfo(lyrics.Meta{})
	a.applyCachedLyrics()
	a.settings.EnrichmentEnabled = false
	a.applyCachedLyrics()
	if got, _ := a.pl.Lyrics(); len(got) != 0 {
		t.Fatalf("disabling enrichment left automatic lyrics: %+v", got)
	}
}

// With MM_FRAMES set, saves accepted cached lyrics, cover and portrait in the native renderer.
func TestCachedEnrichmentPlaybackFrames(t *testing.T) {
	dir := framesDir(t)
	a, provider, _, _ := enrichmentMediaFixture(t)
	giveCover(a, provider.artwork, coverImage(ui.RGB(48, 92, 130), ui.RGB(210, 142, 86)))
	giveCover(a, provider.portrait, coverImage(ui.RGB(86, 54, 42), ui.RGB(206, 164, 112)))
	a.art.art[sized(provider.portrait, 900)] = a.art.art[sized(provider.portrait, 600)]
	ch := posts(a)
	a.startEnrichmentMedia()
	until(t, ch, func() bool { return a.enrichment.mediaDone })
	track := a.vault.snapshot.Tracks[0].Track
	a.pl.Cue([]music.Track{track})
	a.pl.SetLyrics(nil)
	a.pl.SetLyricsInfo(lyrics.Meta{})
	a.applyCachedLyrics()
	a.pl.Hold(1500 * time.Millisecond)
	a.nowPlaying, a.npPane = true, paneLyrics
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settled(tt)
	saveFrame(t, dir, "cached-enrichment-lyrics.png", tt.Image())
	a.npPane = paneStage
	a.settings.StageStyle = cinemaPortraitID
	tt.Frame()
	saveFrame(t, dir, "cached-enrichment-portrait.png", tt.Image())
}

// With MM_FRAMES set, saves the Vault task center in its offline cache-only state.
func TestEnrichmentOfflineVaultFrame(t *testing.T) {
	dir := framesDir(t)
	a, _, _ := enrichmentVaultApp(t)
	a.settings.EnrichmentOffline = true
	a.settings.EnrichmentIdle = true
	oldBattery := enrichmentOnBattery
	enrichmentOnBattery = func() bool { return false }
	defer func() { enrichmentOnBattery = oldBattery }()
	a.enrichment.networkKnown = true
	a.enrichment.cacheBytes, a.enrichment.cacheMeasured = 384<<20, true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.SetDark(true)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	vaultReveal(t, tt, "Clear Saved Information")
	settled(tt)
	saveFrame(t, dir, "enrichment-offline-vault.png", tt.Image())
}

// Listener edits and clears stay authoritative when another track receives cached lyrics and the first track returns.
func TestCachedEnrichmentLyricChoicesSurviveTrackSwitches(t *testing.T) {
	for _, action := range []string{"unchanged", "draft edit", "workbench apply", "clear"} {
		t.Run(action, func(t *testing.T) {
			a, _, state, req := enrichmentMediaFixture(t)
			first := a.vault.snapshot.Tracks[0]
			second := first
			second.Track.ID = "track-b"
			second.Track.UUID = "123e4567-e89b-42d3-a456-426614174001"
			second.Track.Name = "Second Song"
			second.FileID = "file-b"
			a.vault.snapshot.Tracks = append(a.vault.snapshot.Tracks, second)
			reqB, err := enrichmentRequestWithState(second, state)
			if err != nil {
				t.Fatal(err)
			}
			linesA, metaA, ok := enrichmentLyrics(enrich.Lyrics{State: enrich.LyricSynced, Lines: []enrich.LyricLine{
				{StartMS: 1000, EndMS: 2000, Text: "cached first"},
			}}, enrich.Provenance{Provider: "Test Lyrics"})
			if !ok {
				t.Fatal("fixture lyrics were rejected")
			}
			linesB, metaB, ok := enrichmentLyrics(enrich.Lyrics{State: enrich.LyricSynced, Lines: []enrich.LyricLine{
				{StartMS: 1000, EndMS: 2000, Text: "cached second"},
			}}, enrich.Provenance{Provider: "Test Lyrics"})
			if !ok {
				t.Fatal("fixture lyrics were rejected")
			}
			a.enrichment.media = map[string]enrichmentMedia{
				first.Track.ID:  {request: enrichmentRequestKey(req), lyricLines: linesA, lyricMeta: metaA},
				second.Track.ID: {request: enrichmentRequestKey(reqB), lyricLines: linesB, lyricMeta: metaB},
			}
			switchTo := func(track music.Track) {
				a.pl.Cue([]music.Track{track})
				a.pl.SetLyrics(nil)
				a.pl.SetLyricsInfo(lyrics.Meta{})
				a.applyCachedLyrics()
			}
			switchTo(first.Track)
			if got, _ := a.pl.Lyrics(); !reflect.DeepEqual(got, linesA) {
				t.Fatalf("first track did not receive cached lyrics: %+v", got)
			}
			switch action {
			case "draft edit":
				a.openLyricDraft()
				d := &a.lyricDraft
				d.text = "listener edit"
				a.editLyricDraft(&d.text, &d.translation)
				a.applyLyricDraft()
			case "workbench apply":
				w := &a.lyricWorkbench
				a.bindWorkbenchSource(w, linesA, metaA, true)
				w.Locked = false
				w.Lines[0].Text = "listener workbench edit"
				w.Modified = true
				if err := a.applyLyricWorkbench(w); err != nil {
					t.Fatal(err)
				}
			case "clear":
				a.pl.SetLyrics(nil)
				a.pl.SetLyricsInfo(lyrics.Meta{})
				a.applyCachedLyrics()
			}
			switchTo(second.Track)
			if got, _ := a.pl.Lyrics(); !reflect.DeepEqual(got, linesB) {
				t.Fatalf("second track did not receive cached lyrics: %+v", got)
			}
			switchTo(first.Track)
			got, _ := a.pl.Lyrics()
			if action == "unchanged" {
				if !reflect.DeepEqual(got, linesA) {
					t.Fatalf("unchanged automatic lyrics were not restored: %+v", got)
				}
			} else if len(got) != 0 {
				t.Fatalf("cached lyrics undid the listener's %s: %+v", action, got)
			}
		})
	}
}

// Playback cancellation stops cache hydration, and obsolete generations cannot publish media.
func TestEnrichmentMediaPlaybackCancellationRejectsLatePublication(t *testing.T) {
	a, _, _ := enrichmentVaultApp(t)
	state, err := enrich.NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	cache := &enrichmentBlockingCache{
		base: enrich.NewMemoryCache(nil), started: make(chan struct{}, 1), release: make(chan struct{}),
	}
	a.enrichment.service = enrich.NewService(enrich.Config{Cache: cache, State: state})
	a.enrichment.store = state
	ch := posts(a)
	a.startEnrichmentMedia()
	wait(t, cache.started, "cache hydration")
	a.pl.Hold(time.Second)
	a.cancelEnrichment("Paused for playback")
	close(cache.release)
	runPost(t, ch)
	if a.enrichment.mediaRunning || len(a.enrichment.media) != 0 {
		t.Fatalf("canceled hydration published media: %+v", a.enrichment)
	}

	a.enrichment.mediaGen = 7
	a.publishEnrichmentMedia(6, map[string]enrichmentMedia{
		"track": {request: "stale", artworkURL: "https://example.invalid/late.jpg"},
	})
	if len(a.enrichment.media) != 0 {
		t.Fatalf("late generation published media: %+v", a.enrichment.media)
	}
}

// A completed snapshot is not rescanned by repeated paused player change notifications.
func TestEnrichmentMediaRunsOncePerSnapshot(t *testing.T) {
	a, _, _, _ := enrichmentMediaFixture(t)
	ch := posts(a)
	a.startEnrichmentMedia()
	until(t, ch, func() bool { return a.enrichment.mediaDone })
	gen := a.enrichment.mediaGen
	a.startEnrichmentMedia()
	if a.enrichment.mediaRunning || a.enrichment.mediaGen != gen {
		t.Fatalf("completed snapshot restarted hydration: %+v", a.enrichment)
	}
}
