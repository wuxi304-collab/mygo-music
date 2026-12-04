package enrichment

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type MemoryAudit struct {
	mu       sync.Mutex
	entries  []AuditEvent
	capacity int
}

func NewMemoryAudit(capacity int) *MemoryAudit {
	if capacity <= 0 {
		capacity = 1000
	}
	return &MemoryAudit{capacity: capacity}
}

func (a *MemoryAudit) Record(event AuditEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.entries) == a.capacity {
		copy(a.entries, a.entries[1:])
		a.entries[len(a.entries)-1] = event
		return
	}
	a.entries = append(a.entries, event)
}

func (a *MemoryAudit) Snapshot() []AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]AuditEvent(nil), a.entries...)
}

type fakeLyricsProvider struct {
	name         string
	requirements []Requirement
	calls        int
	answer       Answer[Lyrics]
	err          error
}

func (p *fakeLyricsProvider) Info() ProviderInfo {
	return ProviderInfo{Name: p.name, Requirements: p.requirements}
}

func (p *fakeLyricsProvider) Lyrics(context.Context, Request, HTTPDoer) (Answer[Lyrics], error) {
	p.calls++
	return p.answer, p.err
}

type fakeRecordingProvider struct {
	name         string
	requirements []Requirement
	calls        int
	answer       Answer[RecordingMetadata]
}

func (p *fakeRecordingProvider) Info() ProviderInfo {
	return ProviderInfo{Name: p.name, Requirements: p.requirements}
}

func (p *fakeRecordingProvider) RecordingMetadata(context.Context, Request, HTTPDoer) (Answer[RecordingMetadata], error) {
	p.calls++
	return p.answer, nil
}

func testRequest() Request {
	return Request{
		Identity:   Identity{TrackID: "track-1"},
		Title:      "Song",
		Artist:     "Artist",
		Album:      "Album",
		DurationMS: 180000,
	}
}

// Exact recording evidence can auto-apply only when the visible metadata agrees.
func TestExactRecordingIdentityCanAutoApply(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	candidate := CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist, DurationMS: req.DurationMS}
	match := MatchCandidate(LyricsKind, req, candidate)
	if match.Decision != AutoApply {
		t.Fatalf("decision=%v evidence=%v", match.Decision, match.Evidence)
	}
}

// Conflicting recording identifiers must reject an otherwise exact candidate.
func TestContradictoryRecordingIdentityIsRejected(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	candidate := CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174001", Title: req.Title, Artist: req.Artist}
	match := MatchCandidate(LyricsKind, req, candidate)
	if match.Decision != Reject || len(match.Contradictions) != 1 {
		t.Fatalf("match=%+v", match)
	}
}

// Name-only and different-version candidates remain review-only.
func TestNameOnlyAndVersionMismatchStayInReview(t *testing.T) {
	req := testRequest()
	candidate := CandidateIdentity{Title: req.Title, Artist: req.Artist}
	if match := MatchCandidate(LyricsKind, req, candidate); match.Decision != Review {
		t.Fatalf("name-only decision=%v", match.Decision)
	}
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	candidate.RecordingMBID = req.Identity.RecordingMBID
	candidate.Title = "Song (Live)"
	if match := MatchCandidate(LyricsKind, req, candidate); match.Decision != Review {
		t.Fatalf("version-mismatch decision=%v", match.Decision)
	}
}

// A provider miss and a provider skipped for missing evidence stay distinct.
func TestProviderLedgerSeparatesNotFoundAndMissingIdentifier(t *testing.T) {
	req := testRequest()
	first := &fakeLyricsProvider{name: "first", err: &ProviderError{Provider: "first", Kind: ErrorNotFound}}
	second := &fakeLyricsProvider{name: "second", requirements: []Requirement{NeedRecordingMBID}}
	service := NewService(Config{})
	if err := service.RegisterLyrics(first); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterLyrics(second); err != nil {
		t.Fatal(err)
	}
	result, err := service.Lyrics(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if result.Found || len(result.Attempts) != 2 || result.Attempts[0].Outcome != OutcomeNotFound || result.Attempts[1].Outcome != OutcomeSkippedRequirement {
		t.Fatalf("result=%+v", result)
	}
	if second.calls != 0 {
		t.Fatalf("second provider called %d times", second.calls)
	}
}

// A successful answer is served from cache on the next identical request.
func TestSuccessfulAnswerIsCachedWithoutAnotherProviderCall(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	provider := &fakeLyricsProvider{name: "source", answer: Answer[Lyrics]{
		Data:           Lyrics{Original: "words"},
		Candidate:      CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist},
		AnswersRequest: true,
	}}
	service := NewService(Config{})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	first, err := service.Lyrics(context.Background(), req)
	if err != nil || !first.Found || first.Cached {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := service.Lyrics(context.Background(), req)
	if err != nil || !second.Found || !second.Cached || provider.calls != 1 {
		t.Fatalf("second=%+v calls=%d err=%v", second, provider.calls, err)
	}
}

// Offline cache misses must not call any provider.
func TestOfflineCacheMissDoesNotCallProviders(t *testing.T) {
	req := testRequest()
	provider := &fakeLyricsProvider{name: "source"}
	service := NewService(Config{Offline: true})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	result, err := service.Lyrics(context.Background(), req)
	if !errors.Is(err, ErrOffline) || provider.calls != 0 || len(result.Attempts) != 1 || result.Attempts[0].Outcome != OutcomeSkippedOffline {
		t.Fatalf("result=%+v calls=%d err=%v", result, provider.calls, err)
	}
}

// Rate limiting waits for Retry-After without shortening it through jitter.
func TestRateLimitRetryHonorsRetryAfter(t *testing.T) {
	req := testRequest()
	provider := &fakeLyricsProvider{name: "source"}
	service := NewService(Config{
		Retry: RetryConfig{MaxAttempts: 2, Jitter: func() float64 { return 0.5 }},
		Sleep: func(_ context.Context, delay time.Duration) error {
			if delay != time.Second {
				t.Fatalf("delay=%v", delay)
			}
			return nil
		},
	})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	provider.err = &ProviderError{Provider: "source", Kind: ErrorRateLimited, RetryAfter: time.Second}
	_, _ = service.Lyrics(context.Background(), req)
	if provider.calls != 2 {
		t.Fatalf("calls=%d", provider.calls)
	}
}

// The configured failure threshold opens the breaker before another call.
func TestCircuitBreakerSkipsAfterThreshold(t *testing.T) {
	req := testRequest()
	provider := &fakeLyricsProvider{name: "source", err: &ProviderError{Provider: "source", Kind: ErrorTransient}}
	service := NewService(Config{Policies: map[string]ProviderPolicy{"source": {FailureThreshold: 1, Cooldown: time.Minute, MaxAttempts: 1}}})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	_, _ = service.Lyrics(context.Background(), req)
	result, _ := service.Lyrics(context.Background(), req)
	if provider.calls != 1 || result.Attempts[0].Outcome != OutcomeSkippedBreaker {
		t.Fatalf("calls=%d result=%+v", provider.calls, result)
	}
}

// A release group alone cannot select the correct release artwork.
func TestReleaseGroupDoesNotAutoApplyArtwork(t *testing.T) {
	req := testRequest()
	req.Identity.ReleaseGroupMBID = "123e4567-e89b-12d3-a456-426614174000"
	candidate := CandidateIdentity{ReleaseGroupMBID: req.Identity.ReleaseGroupMBID, Artist: req.Artist, Album: req.Album}
	if match := MatchCandidate(ArtworkKind, req, candidate); match.Decision != Review {
		t.Fatalf("decision=%v evidence=%v", match.Decision, match.Evidence)
	}
}

// Different measured durations remain review-only until calibrated on real samples.
func TestDurationMismatchDoesNotAutoApply(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	candidate := CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist, DurationMS: req.DurationMS + 1}
	if match := MatchCandidate(LyricsKind, req, candidate); match.Decision != Review {
		t.Fatalf("decision=%v evidence=%v", match.Decision, match.Evidence)
	}
}

// Concurrent failures all count toward opening the breaker.
func TestConcurrentFailuresCountTowardThreshold(t *testing.T) {
	breaker := &circuitBreaker{threshold: 2, cooldown: time.Minute}
	now := time.Unix(1000, 0)
	first, ok := breaker.admit(now)
	if !ok {
		t.Fatal("first call not admitted")
	}
	second, ok := breaker.admit(now)
	if !ok {
		t.Fatal("second call not admitted")
	}
	breaker.release(OutcomeTransient, now, first)
	breaker.release(OutcomeTransient, now, second)
	if _, ok := breaker.admit(now); ok {
		t.Fatal("breaker remained closed after concurrent failures")
	}
}

// Canceling the half-open probe releases its slot for a later request.
func TestCanceledHalfOpenProbeCanBeRetried(t *testing.T) {
	breaker := &circuitBreaker{threshold: 1, cooldown: time.Second}
	now := time.Unix(1000, 0)
	generation, _ := breaker.admit(now)
	breaker.release(OutcomeTransient, now, generation)
	generation, ok := breaker.admit(now.Add(2 * time.Second))
	if !ok {
		t.Fatal("probe not admitted")
	}
	breaker.release(OutcomeCanceled, now.Add(2*time.Second), generation)
	if _, ok := breaker.admit(now.Add(2 * time.Second)); !ok {
		t.Fatal("canceled probe stayed stuck")
	}
}

// A later authoritative answer wins over an earlier review-only candidate.
func TestLaterAutoApplyBeatsReviewCandidate(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	review := &fakeLyricsProvider{name: "review", answer: Answer[Lyrics]{Data: Lyrics{Original: "review"}, Candidate: CandidateIdentity{Title: req.Title, Artist: req.Artist}, AnswersRequest: true}}
	exact := &fakeLyricsProvider{name: "exact", answer: Answer[Lyrics]{Data: Lyrics{Original: "exact"}, Candidate: CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist}, AnswersRequest: true}}
	service := NewService(Config{})
	if err := service.RegisterLyrics(review); err != nil {
		t.Fatal(err)
	}
	if err := service.RegisterLyrics(exact); err != nil {
		t.Fatal(err)
	}
	result, err := service.Lyrics(context.Background(), req)
	if err != nil || result.Match.Decision != AutoApply || result.Data.Original != "exact" || review.calls != 1 || exact.calls != 1 {
		t.Fatalf("result=%+v review=%d exact=%d err=%v", result, review.calls, exact.calls, err)
	}
}

// HTTP reads accept the exact byte limit and reject an extra streamed byte.
func TestHTTPBodyLimitAcceptsExactSizeAndRejectsOverflow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/exact" {
			_, _ = w.Write([]byte("12345"))
			return
		}
		_, _ = w.Write([]byte("12345"))
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("6"))
		w.(http.Flusher).Flush()
	}))
	defer server.Close()
	client := NewHTTPClient(time.Second, 5, true, nil)
	for _, test := range []struct {
		path string
		ok   bool
	}{
		{path: "/exact", ok: true},
		{path: "/overflow"},
	} {
		response, err := client.Do(mustRequest(t, server.URL+test.path))
		if err != nil {
			if test.ok || !errors.Is(err, ErrBodyTooLarge) {
				t.Fatalf("%s err=%v", test.path, err)
			}
			continue
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if test.ok && (readErr != nil || string(body) != "12345") {
			t.Fatalf("exact body=%q err=%v", body, readErr)
		}
		if !test.ok && !errors.Is(readErr, ErrBodyTooLarge) {
			t.Fatalf("overflow err=%v", readErr)
		}
	}
}

// Redirects are not followed and hosts outside the allowlist are not contacted.
func TestHTTPClientRejectsRedirectsAndUnapprovedHosts(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirect.Close()
	client := NewHTTPClient(time.Second, 1024, true, []string{"127.0.0.1"})
	response, err := client.Do(mustRequest(t, redirect.URL))
	if err != nil || response.StatusCode != http.StatusFound {
		t.Fatalf("redirect response=%v err=%v", response, err)
	}
	response.Body.Close()
	if _, err := client.Do(mustRequest(t, strings.Replace(target.URL, "127.0.0.1", "localhost", 1)+"/other")); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("host err=%v", err)
	}
}

func mustRequest(t *testing.T, rawURL string) *http.Request {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// Audit events retain outcomes but not provider error text or query contents.
func TestAuditRecordsOutcomesWithoutQueryOrURL(t *testing.T) {
	req := testRequest()
	audit := NewMemoryAudit(10)
	provider := &fakeLyricsProvider{name: "source", err: &ProviderError{Provider: "source", Kind: ErrorNotFound, Err: errors.New("private query")}}
	service := NewService(Config{Audit: audit})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	_, _ = service.Lyrics(context.Background(), req)
	events := audit.Snapshot()
	if len(events) != 1 || events[0].Outcome != OutcomeNotFound || events[0].TrackID != req.Identity.TrackID {
		t.Fatalf("events=%+v", events)
	}
	if events[0].Detail != "not found" {
		t.Fatalf("detail=%q", events[0].Detail)
	}
}

// Cache usage and clearing cover only enrichment entries, never adjacent pool or user files.
func TestDiskCacheUsageAndClear(t *testing.T) {
	dir := t.TempDir()
	cache, err := NewDiskCache(dir, 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.Put(context.Background(), "answer", []byte("cached"), time.Hour); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dir, "pool.json")
	if err := os.WriteFile(keep, []byte("artist pool"), 0o600); err != nil {
		t.Fatal(err)
	}
	usage, err := cache.Size()
	if err != nil || usage <= 0 {
		t.Fatalf("usage=%d err=%v", usage, err)
	}
	if err := cache.Clear(); err != nil {
		t.Fatal(err)
	}
	if value, ok, err := cache.Get(context.Background(), "answer"); err != nil || ok || value != nil {
		t.Fatalf("cleared value=%q ok=%v err=%v", value, ok, err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("clear removed an adjacent pool: %v", err)
	}
}

// Disk cache entries expire and oversized items are rejected before storage.
func TestDiskCacheExpiresAndEnforcesByteCap(t *testing.T) {
	now := time.Unix(1000, 0)
	dir := t.TempDir()
	cache, err := NewDiskCache(dir, 1024, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := cache.Put(ctx, "a", []byte("value"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if value, ok, err := cache.Get(ctx, "a"); err != nil || !ok || string(value) != "value" {
		t.Fatalf("value=%q ok=%v err=%v", value, ok, err)
	}
	now = now.Add(2 * time.Minute)
	if _, ok, err := cache.Get(ctx, "a"); err != nil || ok {
		t.Fatalf("expired ok=%v err=%v", ok, err)
	}
	small, err := NewDiskCache(filepath.Join(dir, "small"), 512, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if err := small.Put(ctx, "large", make([]byte, 600), 0); !errors.Is(err, ErrCacheTooLarge) {
		t.Fatalf("err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "small")); err != nil {
		t.Fatal(err)
	}
}
