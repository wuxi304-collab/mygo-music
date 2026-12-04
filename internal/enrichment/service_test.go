package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type lookupTestCache struct {
	base Cache
	gets int
	puts int
	err  error
}

func (c *lookupTestCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	c.gets++
	if c.err != nil {
		return nil, false, c.err
	}
	return c.base.Get(ctx, key)
}

func (c *lookupTestCache) Put(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	c.puts++
	return c.base.Put(ctx, key, value, ttl)
}

type lookupTestProvider struct {
	calls int
}

func (p *lookupTestProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "lookup-must-not-call"}
}

func (p *lookupTestProvider) Lyrics(context.Context, Request, HTTPDoer) (Answer[Lyrics], error) {
	p.calls++
	return Answer[Lyrics]{}, nil
}

func (p *lookupTestProvider) Artwork(context.Context, Request, HTTPDoer) (Answer[Artwork], error) {
	p.calls++
	return Answer[Artwork]{}, nil
}

func (p *lookupTestProvider) ArtistImage(context.Context, Request, HTTPDoer) (Answer[ArtistImage], error) {
	p.calls++
	return Answer[ArtistImage]{}, nil
}

func newLookupTestService(t *testing.T, cache Cache, state State) (*Service, *lookupTestProvider, *MemoryAudit) {
	t.Helper()
	audit := NewMemoryAudit(10)
	service := NewService(Config{Cache: cache, State: state, Audit: audit})
	provider := &lookupTestProvider{}
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterArtwork(provider); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterArtistImage(provider); err != nil {
		t.Fatal(err)
	}
	return service, provider, audit
}

func lookupTestProvenance() Provenance {
	return Provenance{
		Provider: "source", SourceURL: "https://example.test/source", Author: "Author",
		License: "CC0", RetrievedAt: time.Unix(1000, 0).UTC(), Native: true,
	}
}

func putLookupTestAnswer[T any](t *testing.T, cache Cache, kind Kind, req Request, answer cachedAnswer[T]) {
	t.Helper()
	raw, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Put(context.Background(), cacheKey(kind, req), raw, time.Hour); err != nil {
		t.Fatal(err)
	}
}

func requireAcceptedLookup[T any](t *testing.T, result Result[T], accepted bool, err error, want cachedAnswer[T]) {
	t.Helper()
	if err != nil || !accepted {
		t.Fatalf("accepted=%v err=%v", accepted, err)
	}
	if !result.Found || !result.Cached {
		t.Fatalf("result=%+v", result)
	}
	if !reflect.DeepEqual(result.Data, want.Data) || !reflect.DeepEqual(result.Match, want.Match) || result.Provenance != want.Provenance {
		t.Fatalf("result=%+v want=%+v", result, want)
	}
}

func requireHiddenLookup[T any](t *testing.T, result Result[T], accepted bool, err error, zero T) {
	t.Helper()
	if err != nil || accepted || result.Found || result.Cached || !reflect.DeepEqual(result.Data, zero) {
		t.Fatalf("result=%+v accepted=%v err=%v", result, accepted, err)
	}
}

func requireHiddenLookupError[T any](t *testing.T, result Result[T], accepted bool, err, wantErr error, zero T) {
	t.Helper()
	if !errors.Is(err, wantErr) || accepted || result.Found || result.Cached || !reflect.DeepEqual(result.Data, zero) {
		t.Fatalf("result=%+v accepted=%v err=%v wantErr=%v", result, accepted, err, wantErr)
	}
}

func exerciseAcceptedLookup[T any](t *testing.T, kind Kind, want cachedAnswer[T], lookup func(*Service, context.Context, Request) (Result[T], bool, error)) {
	t.Helper()
	req := testRequest()
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	service, provider, audit := newLookupTestService(t, cache, nil)
	putLookupTestAnswer(t, cache.base, kind, req, want)
	result, accepted, err := lookup(service, context.Background(), req)
	requireAcceptedLookup(t, result, accepted, err, want)
	if provider.calls != 0 {
		t.Fatalf("provider called %d times", provider.calls)
	}
	if cache.gets != 1 || cache.puts != 0 {
		t.Fatalf("cache gets=%d puts=%d", cache.gets, cache.puts)
	}
	if events := audit.Snapshot(); len(events) != 0 {
		t.Fatalf("audit events=%+v", events)
	}
}

// Cache-only lookups return each auto-applied type without provider, cache-write, or audit activity.
func TestLookupFindsAutoAppliedCachedAnswers(t *testing.T) {
	match := Match{Decision: AutoApply, Evidence: []string{"exact identity"}}
	provenance := lookupTestProvenance()
	t.Run("lyrics", func(t *testing.T) {
		exerciseAcceptedLookup(t, LyricsKind, cachedAnswer[Lyrics]{
			Data:  Lyrics{Original: "words", Lines: []LyricLine{{StartMS: 100, EndMS: 200, Text: "words"}}},
			Match: match, Provenance: provenance,
		}, func(service *Service, ctx context.Context, req Request) (Result[Lyrics], bool, error) {
			return service.LookupLyrics(ctx, req)
		})
	})
	t.Run("artwork", func(t *testing.T) {
		exerciseAcceptedLookup(t, ArtworkKind, cachedAnswer[Artwork]{
			Data:  Artwork{URL: "https://example.test/cover.jpg", MIMEType: "image/jpeg", Width: 1000, Height: 1000},
			Match: match, Provenance: provenance,
		}, func(service *Service, ctx context.Context, req Request) (Result[Artwork], bool, error) {
			return service.LookupArtwork(ctx, req)
		})
	})
	t.Run("artist image", func(t *testing.T) {
		exerciseAcceptedLookup(t, ArtistImageKind, cachedAnswer[ArtistImage]{
			Data:  ArtistImage{URL: "https://example.test/artist.jpg", MIMEType: "image/jpeg", Width: 800, Height: 1200},
			Match: match, Provenance: provenance,
		}, func(service *Service, ctx context.Context, req Request) (Result[ArtistImage], bool, error) {
			return service.LookupArtistImage(ctx, req)
		})
	})
}

// A cached review stays hidden until durable acceptance, then its unchanged Review match is displayable.
func TestLookupReviewRequiresDurableAcceptance(t *testing.T) {
	req := testRequest()
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	path := filepath.Join(t.TempDir(), "state.json")
	state, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	want := cachedAnswer[Lyrics]{
		Data:       Lyrics{Original: "candidate"},
		Candidate:  CandidateIdentity{Title: req.Title, Artist: req.Artist},
		Match:      Match{Decision: Review, Evidence: []string{"name-only candidate"}},
		Provenance: lookupTestProvenance(),
	}
	putLookupTestAnswer(t, cache.base, LyricsKind, req, want)
	service, provider, audit := newLookupTestService(t, cache, state)

	result, accepted, err := service.LookupLyrics(context.Background(), req)
	requireHiddenLookup(t, result, accepted, err, Lyrics{})
	if reviews := state.Reviews(); len(reviews) != 0 {
		t.Fatalf("lookup backfilled reviews: %+v", reviews)
	}

	raw, err := json.Marshal(want.Data)
	if err != nil {
		t.Fatal(err)
	}
	record := ReviewRecord{
		Key: ReviewKey(LyricsKind, req.Identity.TrackID), Kind: LyricsKind, TrackID: req.Identity.TrackID,
		Data: raw, Candidate: want.Candidate, Match: want.Match, Provenance: want.Provenance,
		CreatedAt: time.Unix(1000, 0).UTC(),
	}
	if err := state.PutReview(record); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(record.Key, true); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	service, provider, audit = newLookupTestService(t, cache, reloaded)
	result, accepted, err = service.LookupLyrics(context.Background(), req)
	requireAcceptedLookup(t, result, accepted, err, want)
	if result.Match.Decision != Review {
		t.Fatalf("accepted match=%+v", result.Match)
	}
	if reloaded.LockedFingerprint(LyricsKind, req.Identity.TrackID) == "" {
		t.Fatal("accepted review has no durable lock")
	}

	stored, ok, err := cache.base.Get(context.Background(), cacheKey(LyricsKind, req))
	if err != nil || !ok {
		t.Fatalf("stored ok=%v err=%v", ok, err)
	}
	var unchanged cachedAnswer[Lyrics]
	if err := json.Unmarshal(stored, &unchanged); err != nil {
		t.Fatal(err)
	}
	if unchanged.Match.Decision != Review {
		t.Fatalf("cached match was rewritten: %+v", unchanged.Match)
	}
	if provider.calls != 0 || cache.puts != 0 {
		t.Fatalf("provider calls=%d cache puts=%d", provider.calls, cache.puts)
	}
	if events := audit.Snapshot(); len(events) != 0 {
		t.Fatalf("audit events=%+v", events)
	}
}

// Durable global identity is merged before computing the lookup cache key, just as it is for run.
func TestLookupUsesBoundIdentity(t *testing.T) {
	req := testRequest()
	const recordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	merged := req
	merged.Identity.RecordingMBID = recordingMBID
	want := cachedAnswer[Lyrics]{
		Data:       Lyrics{Original: "bound"},
		Match:      Match{Decision: AutoApply},
		Provenance: lookupTestProvenance(),
	}
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	putLookupTestAnswer(t, cache.base, LyricsKind, merged, want)
	state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	record := ReviewRecord{
		Key: ReviewKey(RecordingKind, req.Identity.TrackID), Kind: RecordingKind, TrackID: req.Identity.TrackID,
		Data: json.RawMessage(`{"Title":"Song"}`), Candidate: CandidateIdentity{RecordingMBID: recordingMBID},
		Match: Match{Decision: Review},
	}
	if err := state.PutReview(record); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(record.Key, true); err != nil {
		t.Fatal(err)
	}
	service, provider, audit := newLookupTestService(t, cache, state)

	result, accepted, err := service.LookupLyrics(context.Background(), req)
	requireAcceptedLookup(t, result, accepted, err, want)
	if provider.calls != 0 || cache.puts != 0 {
		t.Fatalf("provider calls=%d cache puts=%d", provider.calls, cache.puts)
	}
	if events := audit.Snapshot(); len(events) != 0 {
		t.Fatalf("audit events=%+v", events)
	}

	conflict := req
	conflict.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174001"
	_, accepted, err = service.LookupLyrics(context.Background(), conflict)
	if err == nil || accepted {
		t.Fatalf("conflicting bound identity accepted=%v err=%v", accepted, err)
	}
}

// Rejected answers, mismatched locks, and payload tampering never expose cached data.
func TestLookupHidesRejectedMismatchedAndTamperedAnswers(t *testing.T) {
	req := testRequest()
	provenance := lookupTestProvenance()
	t.Run("reject without lock", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		putLookupTestAnswer(t, cache.base, LyricsKind, req, cachedAnswer[Lyrics]{
			Data: Lyrics{Original: "rejected"}, Match: Match{Decision: Reject}, Provenance: provenance,
		})
		service, provider, _ := newLookupTestService(t, cache, nil)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
	t.Run("reject with matching lock", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		want := cachedAnswer[Lyrics]{
			Data: Lyrics{Original: "rejected"}, Match: Match{Decision: Reject}, Provenance: provenance,
		}
		putLookupTestAnswer(t, cache.base, LyricsKind, req, want)
		state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint, err := answerFingerprint(LyricsKind, req.Identity.TrackID, want.Data, want.Provenance)
		if err != nil {
			t.Fatal(err)
		}
		if err := state.Lock(LyricsKind, req.Identity.TrackID, fingerprint); err != nil {
			t.Fatal(err)
		}
		service, provider, _ := newLookupTestService(t, cache, state)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
	t.Run("mismatched lock", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		putLookupTestAnswer(t, cache.base, LyricsKind, req, cachedAnswer[Lyrics]{
			Data: Lyrics{Original: "cached"}, Match: Match{Decision: AutoApply}, Provenance: provenance,
		})
		state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint, err := answerFingerprint(LyricsKind, req.Identity.TrackID, Lyrics{Original: "other"}, provenance)
		if err != nil {
			t.Fatal(err)
		}
		if err := state.Lock(LyricsKind, req.Identity.TrackID, fingerprint); err != nil {
			t.Fatal(err)
		}
		service, provider, _ := newLookupTestService(t, cache, state)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
	t.Run("tampered payload", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		original := cachedAnswer[Lyrics]{
			Data: Lyrics{Original: "accepted"}, Match: Match{Decision: Review}, Provenance: provenance,
		}
		putLookupTestAnswer(t, cache.base, LyricsKind, req, original)
		state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint, err := answerFingerprint(LyricsKind, req.Identity.TrackID, original.Data, original.Provenance)
		if err != nil {
			t.Fatal(err)
		}
		if err := state.Lock(LyricsKind, req.Identity.TrackID, fingerprint); err != nil {
			t.Fatal(err)
		}
		tampered := original
		tampered.Data.Original = "tampered"
		putLookupTestAnswer(t, cache.base, LyricsKind, req, tampered)
		service, provider, _ := newLookupTestService(t, cache, state)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
}

// A rejected cache entry stays hidden even when its payload matches a durable lock.
func TestRunHidesRejectedCachedAnswerWithMatchingLock(t *testing.T) {
	req := testRequest()
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	want := cachedAnswer[Lyrics]{
		Data: Lyrics{Original: "rejected"}, Match: Match{Decision: Reject}, Provenance: lookupTestProvenance(),
	}
	putLookupTestAnswer(t, cache.base, LyricsKind, req, want)
	state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := answerFingerprint(LyricsKind, req.Identity.TrackID, want.Data, want.Provenance)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Lock(LyricsKind, req.Identity.TrackID, fingerprint); err != nil {
		t.Fatal(err)
	}
	service, provider, _ := newLookupTestService(t, cache, state)
	result, err := service.Lyrics(context.Background(), req)
	if err != nil || result.Found || result.Cached || !reflect.DeepEqual(result.Data, Lyrics{}) {
		t.Fatalf("rejected cache entry was exposed: result=%+v err=%v", result, err)
	}
	if provider.calls != 0 {
		t.Fatalf("provider called %d times", provider.calls)
	}
}

// Misses and corrupt cache values are empty answers, while real read failures are returned.
func TestLookupHandlesCacheMissCorruptionAndReadErrors(t *testing.T) {
	req := testRequest()
	t.Run("miss", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		service, provider, _ := newLookupTestService(t, cache, nil)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
	t.Run("corrupt", func(t *testing.T) {
		cache := &lookupTestCache{base: NewMemoryCache(nil)}
		if err := cache.base.Put(context.Background(), cacheKey(LyricsKind, req), []byte("not json"), time.Hour); err != nil {
			t.Fatal(err)
		}
		service, provider, _ := newLookupTestService(t, cache, nil)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookup(t, result, accepted, err, Lyrics{})
		if provider.calls != 0 {
			t.Fatalf("provider called %d times", provider.calls)
		}
	})
	t.Run("read error", func(t *testing.T) {
		readErr := errors.New("cache unavailable")
		cache := &lookupTestCache{base: NewMemoryCache(nil), err: readErr}
		service, provider, audit := newLookupTestService(t, cache, nil)
		result, accepted, err := service.LookupLyrics(context.Background(), req)
		requireHiddenLookupError(t, result, accepted, err, readErr, Lyrics{})
		if provider.calls != 0 || cache.puts != 0 {
			t.Fatalf("provider calls=%d cache puts=%d", provider.calls, cache.puts)
		}
		if events := audit.Snapshot(); len(events) != 0 {
			t.Fatalf("audit events=%+v", events)
		}
	})
}

// A canceled lookup returns the context error even when an accepted cache entry exists.
func TestLookupRespectsContextCancellation(t *testing.T) {
	req := testRequest()
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	putLookupTestAnswer(t, cache.base, LyricsKind, req, cachedAnswer[Lyrics]{
		Data: Lyrics{Original: "cached"}, Match: Match{Decision: AutoApply}, Provenance: lookupTestProvenance(),
	})
	service, provider, audit := newLookupTestService(t, cache, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result, accepted, err := service.LookupLyrics(ctx, req)
	requireHiddenLookupError(t, result, accepted, err, context.Canceled, Lyrics{})
	if cache.gets != 0 || provider.calls != 0 || cache.puts != 0 {
		t.Fatalf("cache gets=%d provider calls=%d cache puts=%d", cache.gets, provider.calls, cache.puts)
	}
	if events := audit.Snapshot(); len(events) != 0 {
		t.Fatalf("audit events=%+v", events)
	}
}

// Invalid requests fail validation before any cache or provider activity.
func TestLookupValidatesRequestBeforeCacheRead(t *testing.T) {
	req := testRequest()
	req.Title = ""
	cache := &lookupTestCache{base: NewMemoryCache(nil)}
	service, provider, _ := newLookupTestService(t, cache, nil)
	result, accepted, err := service.LookupLyrics(context.Background(), req)
	if err == nil || accepted || result.Found || result.Cached || !reflect.DeepEqual(result.Data, Lyrics{}) {
		t.Fatalf("result=%+v accepted=%v err=%v", result, accepted, err)
	}
	if cache.gets != 0 || provider.calls != 0 {
		t.Fatalf("cache gets=%d provider calls=%d", cache.gets, provider.calls)
	}
}
