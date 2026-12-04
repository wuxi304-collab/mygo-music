package enrichment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrOffline = errors.New("enrichment: offline and no cached answer")
)

type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	Multiplier  float64
	Jitter      func() float64
}

type ProviderPolicy struct {
	MinInterval      time.Duration
	FailureThreshold int
	Cooldown         time.Duration
	MaxAttempts      int
}

type Config struct {
	Cache    Cache
	State    State
	TTL      time.Duration
	Offline  bool
	Retry    RetryConfig
	Policies map[string]ProviderPolicy
	HTTP     *HTTPClient
	Now      func() time.Time
	Sleep    func(context.Context, time.Duration) error
	Audit    AuditSink
}

type Service struct {
	cache   Cache
	state   State
	ttl     time.Duration
	retry   RetryConfig
	http    *HTTPClient
	now     func() time.Time
	sleep   func(context.Context, time.Duration) error
	audit   AuditSink
	offline atomic.Bool

	mu        sync.Mutex
	providers map[Kind][]Provider
	policies  map[string]ProviderPolicy
	breakers  map[string]*circuitBreaker
	pacer     *requestPacer
}

func NewService(config Config) *Service {
	if config.Cache == nil {
		config.Cache = NewMemoryCache(config.Now)
	}
	if config.TTL <= 0 {
		config.TTL = 24 * time.Hour
	}
	if config.Retry.MaxAttempts <= 0 {
		config.Retry.MaxAttempts = 3
	}
	if config.Retry.BaseDelay <= 0 {
		config.Retry.BaseDelay = 500 * time.Millisecond
	}
	if config.Retry.MaxDelay <= 0 {
		config.Retry.MaxDelay = 8 * time.Second
	}
	if config.Retry.Multiplier <= 0 {
		config.Retry.Multiplier = 2
	}
	if config.Retry.Jitter == nil {
		config.Retry.Jitter = rand.Float64
	}
	if config.HTTP == nil {
		config.HTTP = NewHTTPClient(15*time.Second, 8<<20, false, nil)
	}
	if config.Now == nil {
		config.Now = time.Now
	}
	if config.Sleep == nil {
		config.Sleep = sleepContext
	}
	if config.Audit == nil {
		config.Audit = noopAudit{}
	}
	policies := make(map[string]ProviderPolicy, len(config.Policies))
	for name, policy := range config.Policies {
		policies[name] = normalizePolicy(policy)
	}
	service := &Service{
		cache: config.Cache, state: config.State, ttl: config.TTL, retry: config.Retry,
		http: config.HTTP, now: config.Now, sleep: config.Sleep, audit: config.Audit,
		providers: make(map[Kind][]Provider), policies: policies,
		breakers: make(map[string]*circuitBreaker), pacer: newRequestPacer(config.Now, config.Sleep),
	}
	service.offline.Store(config.Offline)
	return service
}

func normalizePolicy(policy ProviderPolicy) ProviderPolicy {
	if policy.FailureThreshold <= 0 {
		policy.FailureThreshold = 5
	}
	if policy.Cooldown <= 0 {
		policy.Cooldown = 60 * time.Second
	}
	return policy
}

func (s *Service) SetOffline(offline bool) { s.offline.Store(offline) }
func (s *Service) Offline() bool           { return s.offline.Load() }

func (s *Service) CacheUsage() (int64, error) {
	if cache, ok := s.cache.(interface{ Size() (int64, error) }); ok {
		return cache.Size()
	}
	return 0, nil
}

func (s *Service) ClearCache() error {
	if cache, ok := s.cache.(interface{ Clear() error }); ok {
		return cache.Clear()
	}
	return nil
}

func (s *Service) AuditError() error {
	if audit, ok := s.audit.(interface{ AuditError() error }); ok {
		return audit.AuditError()
	}
	return nil
}

func (s *Service) SetPolicy(name string, policy ProviderPolicy) {
	policy = normalizePolicy(policy)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policies[name] = policy
	if breaker := s.breakers[name]; breaker != nil {
		breaker.mu.Lock()
		breaker.threshold = policy.FailureThreshold
		breaker.cooldown = policy.Cooldown
		if breaker.state == "open" {
			breaker.openedUntil = s.now().Add(policy.Cooldown)
		}
		breaker.mu.Unlock()
	}
}

func (s *Service) RegisterLyrics(provider LyricsProvider) error {
	return s.register(LyricsKind, provider)
}
func (s *Service) RegisterArtwork(provider ArtworkProvider) error {
	return s.register(ArtworkKind, provider)
}
func (s *Service) RegisterArtistImage(provider ArtistImageProvider) error {
	return s.register(ArtistImageKind, provider)
}
func (s *Service) RegisterArtistProfile(provider ArtistProfileProvider) error {
	return s.register(ArtistProfileKind, provider)
}
func (s *Service) RegisterAlbumMetadata(provider AlbumMetadataProvider) error {
	return s.register(AlbumMetadataKind, provider)
}
func (s *Service) RegisterRecordingMetadata(provider RecordingMetadataProvider) error {
	return s.register(RecordingKind, provider)
}

func (s *Service) register(kind Kind, provider Provider) error {
	if provider == nil || strings.TrimSpace(provider.Info().Name) == "" {
		return errors.New("enrichment: provider name is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.providers[kind] {
		if existing.Info().Name == provider.Info().Name {
			return fmt.Errorf("enrichment: duplicate %s provider %q", kind, provider.Info().Name)
		}
	}
	s.providers[kind] = append(s.providers[kind], provider)
	return nil
}

func (s *Service) Lyrics(ctx context.Context, req Request) (Result[Lyrics], error) {
	return run(s, ctx, LyricsKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[Lyrics], error) {
		return provider.(LyricsProvider).Lyrics(ctx, req, s.http)
	})
}

func (s *Service) LookupLyrics(ctx context.Context, req Request) (Result[Lyrics], bool, error) {
	return lookupCached[Lyrics](s, ctx, LyricsKind, req)
}

func (s *Service) Artwork(ctx context.Context, req Request) (Result[Artwork], error) {
	return run(s, ctx, ArtworkKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[Artwork], error) {
		return provider.(ArtworkProvider).Artwork(ctx, req, s.http)
	})
}

func (s *Service) LookupArtwork(ctx context.Context, req Request) (Result[Artwork], bool, error) {
	return lookupCached[Artwork](s, ctx, ArtworkKind, req)
}

func (s *Service) ArtistImage(ctx context.Context, req Request) (Result[ArtistImage], error) {
	return run(s, ctx, ArtistImageKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[ArtistImage], error) {
		return provider.(ArtistImageProvider).ArtistImage(ctx, req, s.http)
	})
}

func (s *Service) LookupArtistImage(ctx context.Context, req Request) (Result[ArtistImage], bool, error) {
	return lookupCached[ArtistImage](s, ctx, ArtistImageKind, req)
}

func (s *Service) ArtistProfile(ctx context.Context, req Request) (Result[ArtistProfile], error) {
	return run(s, ctx, ArtistProfileKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[ArtistProfile], error) {
		return provider.(ArtistProfileProvider).ArtistProfile(ctx, req, s.http)
	})
}

func (s *Service) AlbumMetadata(ctx context.Context, req Request) (Result[AlbumMetadata], error) {
	return run(s, ctx, AlbumMetadataKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[AlbumMetadata], error) {
		return provider.(AlbumMetadataProvider).AlbumMetadata(ctx, req, s.http)
	})
}

func (s *Service) RecordingMetadata(ctx context.Context, req Request) (Result[RecordingMetadata], error) {
	return run(s, ctx, RecordingKind, req, func(provider Provider, ctx context.Context, req Request) (Answer[RecordingMetadata], error) {
		return provider.(RecordingMetadataProvider).RecordingMetadata(ctx, req, s.http)
	})
}

type cachedAnswer[T any] struct {
	Data       T                 `json:"data"`
	Candidate  CandidateIdentity `json:"candidate,omitempty"`
	Match      Match             `json:"match"`
	Provenance Provenance        `json:"provenance"`
}

func lookupCached[T any](s *Service, ctx context.Context, kind Kind, req Request) (Result[T], bool, error) {
	var result Result[T]
	if err := ctx.Err(); err != nil {
		return result, false, err
	}
	if state, ok := s.state.(interface{ BoundIdentity(string) Identity }); ok {
		var err error
		req, err = MergeBoundIdentity(req, state.BoundIdentity(req.Identity.TrackID))
		if err != nil {
			return result, false, err
		}
	}
	if err := ValidateRequest(kind, req); err != nil {
		return result, false, err
	}
	key := cacheKey(kind, req)
	value, ok, err := s.cache.Get(ctx, key)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, false, ctxErr
	}
	if err != nil {
		return result, false, err
	}
	if !ok {
		return result, false, nil
	}
	var cached cachedAnswer[T]
	if json.Unmarshal(value, &cached) != nil || (cached.Match.Decision != AutoApply && cached.Match.Decision != Review) {
		return result, false, nil
	}
	var locked string
	if s.state != nil {
		locked = s.state.LockedFingerprint(kind, req.Identity.TrackID)
	}
	if locked != "" {
		fingerprint, fingerprintErr := answerFingerprint(kind, req.Identity.TrackID, cached.Data, cached.Provenance)
		if fingerprintErr != nil || fingerprint != locked {
			return result, false, nil
		}
	} else if cached.Match.Decision != AutoApply {
		return result, false, nil
	}
	result.Data = cached.Data
	result.Found = true
	result.Match = cached.Match
	result.Provenance = cached.Provenance
	result.Cached = true
	result.Attempts = []Attempt{{Provider: cached.Provenance.Provider, Outcome: OutcomeCache}}
	return result, true, nil
}

func run[T any](s *Service, ctx context.Context, kind Kind, req Request, call func(Provider, context.Context, Request) (Answer[T], error)) (Result[T], error) {
	var result Result[T]
	if state, ok := s.state.(interface{ BoundIdentity(string) Identity }); ok {
		var err error
		req, err = MergeBoundIdentity(req, state.BoundIdentity(req.Identity.TrackID))
		if err != nil {
			return result, err
		}
	}
	if err := ValidateRequest(kind, req); err != nil {
		return result, err
	}
	key := cacheKey(kind, req)
	var locked string
	if s.state != nil {
		locked = s.state.LockedFingerprint(kind, req.Identity.TrackID)
	}
	if value, ok, err := s.cache.Get(ctx, key); err == nil && ok {
		var cached cachedAnswer[T]
		if json.Unmarshal(value, &cached) == nil && (cached.Match.Decision == AutoApply || cached.Match.Decision == Review) {
			if locked != "" {
				fingerprint, fingerprintErr := answerFingerprint(kind, req.Identity.TrackID, cached.Data, cached.Provenance)
				if fingerprintErr != nil || fingerprint != locked {
					result.Attempts = []Attempt{{Provider: "local", Outcome: OutcomeSkippedLocked, Detail: "track data is locked"}}
					s.record(kind, req, "local", OutcomeSkippedLocked, false, "track data is locked")
					return result, nil
				}
			}
			if locked == "" && cached.Match.Decision == Review && s.state != nil {
				raw, err := json.Marshal(cached.Data)
				if err != nil {
					return result, &ProviderError{Kind: ErrorInvalid, Err: errors.New("review encode failed")}
				}
				record := ReviewRecord{
					Key: ReviewKey(kind, req.Identity.TrackID), Kind: kind, TrackID: req.Identity.TrackID,
					Data: raw, Candidate: cached.Candidate, Match: cached.Match, Provenance: cached.Provenance, CreatedAt: s.now(),
				}
				if err := s.state.PutReview(record); err != nil {
					result.Attempts = []Attempt{{Provider: "local", Outcome: OutcomeInvalid, Detail: "review save failed"}}
					s.record(kind, req, "local", OutcomeInvalid, false, "review save failed")
					return result, &ProviderError{Kind: ErrorInvalid, Err: errors.New("review save failed")}
				}
			}
			result.Data = cached.Data
			result.Found = true
			result.Match = cached.Match
			result.Provenance = cached.Provenance
			result.Cached = true
			result.Attempts = []Attempt{{Provider: cached.Provenance.Provider, Outcome: OutcomeCache}}
			s.record(kind, req, cached.Provenance.Provider, OutcomeCache, true, "")
			return result, nil
		}
	} else if err != nil && ctx.Err() == nil {
		s.record(kind, req, "", OutcomeInvalid, false, "cache read failed")
	}
	if locked != "" {
		result.Attempts = []Attempt{{Provider: "local", Outcome: OutcomeSkippedLocked, Detail: "track data is locked"}}
		s.record(kind, req, "local", OutcomeSkippedLocked, false, "track data is locked")
		return result, nil
	}

	providers := s.providerSnapshot(kind)
	if len(providers) == 0 {
		if s.Offline() {
			return result, ErrOffline
		}
		return result, nil
	}
	var review *cachedAnswer[T]
	var reviewProvider string
	for _, provider := range providers {
		info := provider.Info()
		if missingRequirement(req, info.Requirements) {
			result.Attempts = append(result.Attempts, Attempt{Provider: info.Name, Outcome: OutcomeSkippedRequirement})
			s.record(kind, req, info.Name, OutcomeSkippedRequirement, false, "required identifier missing")
			continue
		}
		if s.Offline() {
			result.Attempts = append(result.Attempts, Attempt{Provider: info.Name, Outcome: OutcomeSkippedOffline})
			s.record(kind, req, info.Name, OutcomeSkippedOffline, false, "")
			continue
		}
		breaker, policy := s.providerState(info.Name)
		generation, admitted := breaker.admit(s.now())
		if !admitted {
			result.Attempts = append(result.Attempts, Attempt{Provider: info.Name, Outcome: OutcomeSkippedBreaker})
			s.record(kind, req, info.Name, OutcomeSkippedBreaker, false, "")
			continue
		}
		outcome, detail, answer, err := callProvider(s, ctx, provider, req, policy, call)
		breaker.release(outcome, s.now(), generation)
		result.Attempts = append(result.Attempts, Attempt{Provider: info.Name, Outcome: outcome, Detail: detail})
		s.record(kind, req, info.Name, outcome, false, detail)
		if err != nil {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			continue
		}
		if !answer.AnswersRequest {
			continue
		}
		if answer.Provenance.Provider == "" {
			answer.Provenance.Provider = info.Name
		}
		if answer.Provenance.RetrievedAt.IsZero() {
			answer.Provenance.RetrievedAt = s.now()
		}
		match := MatchCandidate(kind, req, answer.Candidate)
		cached := cachedAnswer[T]{Data: answer.Data, Candidate: answer.Candidate, Match: match, Provenance: answer.Provenance}
		if match.Decision == AutoApply {
			if s.state != nil {
				fingerprint, fingerprintErr := answerFingerprint(kind, req.Identity.TrackID, cached.Data, cached.Provenance)
				if fingerprintErr != nil {
					continue
				}
				if err := s.state.Lock(kind, req.Identity.TrackID, fingerprint); err != nil {
					result.Attempts = append(result.Attempts, Attempt{Provider: "local", Outcome: OutcomeInvalid, Detail: "lock save failed"})
					s.record(kind, req, "local", OutcomeInvalid, false, "lock save failed")
					continue
				}
			}
			storeCache(s, ctx, kind, req, info.Name, key, cached)
			result.Data = cached.Data
			result.Found = true
			result.Match = match
			result.Provenance = cached.Provenance
			return result, nil
		}
		if match.Decision == Review && review == nil {
			copy := cached
			review = &copy
			reviewProvider = info.Name
		}
	}
	if review != nil {
		if s.state != nil {
			raw, err := json.Marshal(review.Data)
			record := ReviewRecord{
				Key: ReviewKey(kind, req.Identity.TrackID), Kind: kind, TrackID: req.Identity.TrackID,
				Data: raw, Candidate: review.Candidate, Match: review.Match, Provenance: review.Provenance, CreatedAt: s.now(),
			}
			if err != nil {
				review = nil
			} else if err := s.state.PutReview(record); err != nil {
				result.Attempts = append(result.Attempts, Attempt{Provider: "local", Outcome: OutcomeInvalid, Detail: "review save failed"})
				s.record(kind, req, "local", OutcomeInvalid, false, "review save failed")
				review = nil
			}
		}
	}
	if review != nil {
		storeCache(s, ctx, kind, req, reviewProvider, key, *review)
		result.Data = review.Data
		result.Found = true
		result.Match = review.Match
		result.Provenance = review.Provenance
		return result, nil
	}
	if s.Offline() {
		return result, ErrOffline
	}
	return result, nil
}

func callProvider[T any](s *Service, ctx context.Context, provider Provider, req Request, policy ProviderPolicy, call func(Provider, context.Context, Request) (Answer[T], error)) (Outcome, string, Answer[T], error) {
	var answer Answer[T]
	attempts := policy.MaxAttempts
	if attempts <= 0 {
		attempts = s.retry.MaxAttempts
	}
	var lastOutcome Outcome
	var lastDetail string
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return OutcomeCanceled, "", answer, err
		}
		if err := s.pacer.wait(ctx, provider.Info().Name, policy.MinInterval); err != nil {
			return OutcomeCanceled, "", answer, err
		}
		answer, lastErr = call(provider, ctx, req)
		lastOutcome, lastDetail = classifyProviderError(provider.Info().Name, lastErr)
		if lastOutcome != OutcomeTransient && lastOutcome != OutcomeRateLimited {
			return lastOutcome, lastDetail, answer, lastErr
		}
		if attempt == attempts {
			break
		}
		delay := retryDelay(s.retry, attempt, lastErr)
		if err := s.sleep(ctx, delay); err != nil {
			return OutcomeCanceled, "", answer, err
		}
	}
	return lastOutcome, fmt.Sprintf("%s after %d attempts", lastDetail, attempts), answer, lastErr
}

func classifyProviderError(provider string, err error) (Outcome, string) {
	if err == nil {
		return OutcomeSuccess, ""
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return OutcomeCanceled, "canceled"
	}
	providerErr := ErrorAs(err)
	if providerErr == nil {
		return OutcomeInvalid, "provider returned an unclassified error"
	}
	switch providerErr.Kind {
	case ErrorNotFound:
		return OutcomeNotFound, "not found"
	case ErrorTransient:
		return OutcomeTransient, "transient failure"
	case ErrorRateLimited:
		return OutcomeRateLimited, "rate limited"
	case ErrorCanceled:
		return OutcomeCanceled, "canceled"
	default:
		return OutcomeInvalid, "invalid provider response"
	}
}

func retryDelay(config RetryConfig, attempt int, err error) time.Duration {
	delay := config.BaseDelay
	for i := 1; i < attempt && delay < config.MaxDelay; i++ {
		delay = time.Duration(float64(delay) * config.Multiplier)
	}
	if providerErr := ErrorAs(err); providerErr != nil && providerErr.Kind == ErrorRateLimited && providerErr.RetryAfter > 0 {
		return providerErr.RetryAfter
	}
	if delay > config.MaxDelay {
		delay = config.MaxDelay
	}
	jitter := config.Jitter()
	if jitter < 0 {
		jitter = 0
	} else if jitter > 1 {
		jitter = 1
	}
	factor := 0.75 + jitter*0.5
	return time.Duration(float64(delay) * factor)
}

func missingRequirement(req Request, requirements []Requirement) bool {
	for _, need := range requirements {
		if requirementMissing(req, need) {
			return true
		}
	}
	return false
}

func cacheKey(kind Kind, req Request) string {
	identity := req.Identity
	payload := struct {
		Kind     Kind     `json:"kind"`
		Identity Identity `json:"identity"`
		Title    string   `json:"title"`
		Artist   string   `json:"artist"`
		Album    string   `json:"album"`
		Artists  []string `json:"artists"`
		Aliases  []string `json:"aliases"`
		Duration int64    `json:"duration"`
		Track    int      `json:"track"`
		Tags     []string `json:"tags"`
	}{kind, identity, req.Title, req.Artist, req.Album, sortedCopy(req.Artists), sortedCopy(req.Aliases), req.DurationMS, req.TrackNumber, sortedCopy(req.VersionTags)}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return string(kind) + "\x00v1\x00" + req.Identity.TrackID + "\x00" + hex.EncodeToString(sum[:])
}

func sortedCopy(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func storeCache[T any](s *Service, ctx context.Context, kind Kind, req Request, provider, key string, answer cachedAnswer[T]) {
	data, err := json.Marshal(answer)
	if err != nil {
		return
	}
	if err := s.cache.Put(ctx, key, data, s.ttl); err != nil && ctx.Err() == nil {
		s.record(kind, req, provider, OutcomeInvalid, false, "cache write failed")
	}
}

func (s *Service) providerSnapshot(kind Kind) []Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Provider(nil), s.providers[kind]...)
}

func (s *Service) providerState(name string) (*circuitBreaker, ProviderPolicy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	policy, ok := s.policies[name]
	if !ok {
		policy = normalizePolicy(ProviderPolicy{})
		s.policies[name] = policy
	}
	breaker := s.breakers[name]
	if breaker == nil {
		breaker = &circuitBreaker{threshold: policy.FailureThreshold, cooldown: policy.Cooldown}
		s.breakers[name] = breaker
	}
	return breaker, policy
}

func (s *Service) record(kind Kind, req Request, provider string, outcome Outcome, cached bool, detail string) {
	s.audit.Record(AuditEvent{Time: s.now(), Kind: kind, TrackID: req.Identity.TrackID, Provider: provider, Outcome: outcome, Cached: cached, Detail: detail})
}

type noopAudit struct{}

func (noopAudit) Record(AuditEvent) {}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type requestPacer struct {
	mu    sync.Mutex
	next  map[string]time.Time
	now   func() time.Time
	sleep func(context.Context, time.Duration) error
}

func newRequestPacer(now func() time.Time, sleep func(context.Context, time.Duration) error) *requestPacer {
	return &requestPacer{next: make(map[string]time.Time), now: now, sleep: sleep}
}

func (p *requestPacer) wait(ctx context.Context, name string, interval time.Duration) error {
	if interval <= 0 {
		return ctx.Err()
	}
	p.mu.Lock()
	now := p.now()
	start := p.next[name]
	if start.Before(now) {
		start = now
	}
	p.next[name] = start.Add(interval)
	p.mu.Unlock()
	if start.After(now) {
		return p.sleep(ctx, start.Sub(now))
	}
	return ctx.Err()
}

type circuitBreaker struct {
	mu          sync.Mutex
	state       string
	failures    int
	threshold   int
	cooldown    time.Duration
	openedUntil time.Time
	generation  uint64
	probe       bool
}

func (b *circuitBreaker) admit(now time.Time) (uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case "open":
		if now.Before(b.openedUntil) {
			return 0, false
		}
		b.state = "half-open"
		b.probe = false
		b.generation++
	}
	if b.state == "half-open" {
		if b.probe {
			return 0, false
		}
		b.probe = true
		return b.generation, true
	}
	return b.generation, true
}

func (b *circuitBreaker) release(outcome Outcome, now time.Time, generation uint64) {
	if outcome == OutcomeSkippedRequirement || outcome == OutcomeSkippedBreaker || outcome == OutcomeSkippedOffline {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if generation != b.generation {
		return
	}
	if outcome == OutcomeCanceled {
		if b.state == "half-open" {
			b.probe = false
		}
		return
	}
	if b.state == "half-open" {
		b.probe = false
		b.generation++
		if outcome == OutcomeSuccess || outcome == OutcomeNotFound || outcome == OutcomeInvalid || outcome == OutcomeIncomplete {
			b.state = "closed"
			b.failures = 0
		} else {
			b.state = "open"
			b.openedUntil = now.Add(b.cooldown)
		}
		return
	}
	if outcome == OutcomeSuccess || outcome == OutcomeNotFound || outcome == OutcomeInvalid || outcome == OutcomeIncomplete {
		b.failures = 0
		return
	}
	b.failures++
	if b.state != "open" && b.failures >= b.threshold {
		b.state = "open"
		b.openedUntil = now.Add(b.cooldown)
		b.generation++
	}
}
