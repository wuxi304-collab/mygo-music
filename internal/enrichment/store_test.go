package enrichment

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Automatically accepted data is locked durably before later providers can replace it.
func TestAutoApplyLockSurvivesReloadAndBlocksNewAnswer(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	path := filepath.Join(t.TempDir(), "state.json")
	state, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeLyricsProvider{name: "source", answer: Answer[Lyrics]{
		Data: Lyrics{Original: "first"}, AnswersRequest: true,
		Candidate: CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist},
	}}
	service := NewService(Config{State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	result, err := service.Lyrics(context.Background(), req)
	if err != nil || result.Match.Decision != AutoApply || state.LockedFingerprint(LyricsKind, req.Identity.TrackID) == "" {
		t.Fatalf("result=%+v state=%+v err=%v", result, state.LockedFingerprint(LyricsKind, req.Identity.TrackID), err)
	}

	reloaded, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := &fakeLyricsProvider{name: "replacement", answer: Answer[Lyrics]{
		Data: Lyrics{Original: "second"}, AnswersRequest: true,
		Candidate: CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist},
	}}
	second := NewService(Config{State: reloaded})
	if err := second.RegisterLyrics(replacement); err != nil {
		t.Fatal(err)
	}
	result, err = second.Lyrics(context.Background(), req)
	if err != nil || result.Found || replacement.calls != 0 || len(result.Attempts) != 1 || result.Attempts[0].Outcome != OutcomeSkippedLocked {
		t.Fatalf("result=%+v calls=%d err=%v", result, replacement.calls, err)
	}
}

// Review-only answers survive reload and accepting one creates a lock.
func TestReviewAcceptancePersistsLock(t *testing.T) {
	req := testRequest()
	path := filepath.Join(t.TempDir(), "state.json")
	state, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeLyricsProvider{name: "source", answer: Answer[Lyrics]{
		Data: Lyrics{Original: "candidate"}, AnswersRequest: true,
		Candidate: CandidateIdentity{Title: req.Title, Artist: req.Artist},
	}}
	service := NewService(Config{State: state})
	if err := service.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	result, err := service.Lyrics(context.Background(), req)
	if err != nil || result.Match.Decision != Review {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	reviews := state.Reviews()
	if len(reviews) != 1 || reviews[0].TrackID != req.Identity.TrackID {
		t.Fatalf("reviews=%+v", reviews)
	}
	if err := state.ResolveReview(reviews[0].Key, true); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.LockedFingerprint(LyricsKind, req.Identity.TrackID) == "" || len(reloaded.Reviews()) != 0 {
		t.Fatalf("reloaded locks=%+v reviews=%+v", reloaded.data, reloaded.Reviews())
	}
}

// A review cached before durable state existed is backfilled without another provider call.
func TestCachedReviewIsBackfilledWhenStateIsConfigured(t *testing.T) {
	req := testRequest()
	cache := NewMemoryCache(nil)
	provider := &fakeLyricsProvider{name: "source", answer: Answer[Lyrics]{
		Data: Lyrics{Original: "candidate"}, AnswersRequest: true,
		Candidate: CandidateIdentity{Title: req.Title, Artist: req.Artist},
	}}
	first := NewService(Config{Cache: cache})
	if err := first.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	if result, err := first.Lyrics(context.Background(), req); err != nil || result.Match.Decision != Review {
		t.Fatalf("first result=%+v err=%v", result, err)
	}
	state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	second := NewService(Config{Cache: cache, State: state})
	if err := second.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	result, err := second.Lyrics(context.Background(), req)
	if err != nil || !result.Cached || result.Match.Decision != Review || provider.calls != 1 {
		t.Fatalf("cached result=%+v calls=%d err=%v", result, provider.calls, err)
	}
	if reviews := state.Reviews(); len(reviews) != 1 || reviews[0].TrackID != req.Identity.TrackID {
		t.Fatalf("cached review was not backfilled: %+v", reviews)
	}
}

// Accepting a review durably binds its global IDs for later exact lookups.
func TestAcceptedReviewBindsGlobalIdentityAcrossReload(t *testing.T) {
	req := testRequest()
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	path := filepath.Join(t.TempDir(), "state.json")
	state, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	record := ReviewRecord{
		Key: ReviewKey(LyricsKind, req.Identity.TrackID), Kind: LyricsKind, TrackID: req.Identity.TrackID,
		Data:      json.RawMessage(`{"Original":"candidate"}`),
		Candidate: CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist, RecordingID: "remote-recording"},
		Match:     Match{Decision: Review},
	}
	if err := state.PutReview(record); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(record.Key, true); err != nil {
		t.Fatal(err)
	}
	bound := state.BoundIdentity(req.Identity.TrackID)
	if bound.RecordingMBID != req.Identity.RecordingMBID || bound.RecordingID != "" || bound.TrackID != "" {
		t.Fatalf("bound identity=%+v", bound)
	}

	reloaded, err := NewStateStore(path)
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeRecordingProvider{name: "exact", requirements: []Requirement{NeedRecordingMBID}, answer: Answer[RecordingMetadata]{
		Data: RecordingMetadata{Title: req.Title, Artist: req.Artist}, AnswersRequest: true,
		Candidate: CandidateIdentity{RecordingMBID: req.Identity.RecordingMBID, Title: req.Title, Artist: req.Artist},
	}}
	service := NewService(Config{State: reloaded})
	if err := service.RegisterRecordingMetadata(provider); err != nil {
		t.Fatal(err)
	}
	result, err := service.RecordingMetadata(context.Background(), req)
	if err != nil || result.Match.Decision != AutoApply || provider.calls != 1 {
		t.Fatalf("result=%+v calls=%d err=%v", result, provider.calls, err)
	}
	req.Identity.RecordingMBID = "123e4567-e89b-12d3-a456-426614174001"
	if _, err := service.RecordingMetadata(context.Background(), req); err == nil || provider.calls != 1 {
		t.Fatalf("conflicting request err=%v calls=%d", err, provider.calls)
	}
}

// A cached review retains the candidate identity needed when it is accepted later.
func TestCachedReviewAcceptanceBindsIdentity(t *testing.T) {
	req := testRequest()
	cache := NewMemoryCache(nil)
	provider := &fakeLyricsProvider{name: "source", answer: Answer[Lyrics]{
		Data: Lyrics{Original: "candidate"}, AnswersRequest: true,
		Candidate: CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174000", Title: req.Title, Artist: req.Artist},
	}}
	first := NewService(Config{Cache: cache})
	if err := first.RegisterLyrics(provider); err != nil {
		t.Fatal(err)
	}
	if _, err := first.Lyrics(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	second := NewService(Config{Cache: cache, State: state})
	if _, err := second.Lyrics(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	reviews := state.Reviews()
	if len(reviews) != 1 || reviews[0].Candidate.RecordingMBID == "" {
		t.Fatalf("reviews=%+v", reviews)
	}
	if err := state.ResolveReview(reviews[0].Key, true); err != nil {
		t.Fatal(err)
	}
	if got := state.BoundIdentity(req.Identity.TrackID).RecordingMBID; got != reviews[0].Candidate.RecordingMBID {
		t.Fatalf("bound recording MBID=%q", got)
	}
}

// A conflicting accepted candidate cannot replace a previously confirmed global ID.
func TestConflictingReviewCannotReplaceBoundIdentity(t *testing.T) {
	req := testRequest()
	state, err := NewStateStore(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	first := ReviewRecord{
		Key: ReviewKey(LyricsKind, req.Identity.TrackID), Kind: LyricsKind, TrackID: req.Identity.TrackID,
		Data:      json.RawMessage(`{"Original":"first"}`),
		Candidate: CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174000"},
		Match:     Match{Decision: Review},
	}
	if err := state.PutReview(first); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(first.Key, true); err != nil {
		t.Fatal(err)
	}
	conflict := ReviewRecord{
		Key: ReviewKey(RecordingKind, req.Identity.TrackID), Kind: RecordingKind, TrackID: req.Identity.TrackID,
		Data:      json.RawMessage(`{"Title":"Song"}`),
		Candidate: CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174001"},
		Match:     Match{Decision: Review},
	}
	if err := state.PutReview(conflict); err != nil {
		t.Fatal(err)
	}
	if err := state.ResolveReview(conflict.Key, true); err == nil {
		t.Fatal("conflicting identity was accepted")
	}
	if got := state.BoundIdentity(req.Identity.TrackID).RecordingMBID; got != first.Candidate.RecordingMBID {
		t.Fatalf("bound recording MBID=%q", got)
	}
	if reviews := state.Reviews(); len(reviews) != 1 || reviews[0].Key != conflict.Key {
		t.Fatalf("reviews=%+v", reviews)
	}
	if state.LockedFingerprint(RecordingKind, req.Identity.TrackID) != "" {
		t.Fatal("conflicting review created a lock")
	}
}

// A failed atomic save restores the review, lock, and identity binding together.
func TestReviewAcceptanceRollsBackIdentityOnSaveFailure(t *testing.T) {
	req := testRequest()
	dir := t.TempDir()
	state, err := NewStateStore(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	record := ReviewRecord{
		Key: ReviewKey(LyricsKind, req.Identity.TrackID), Kind: LyricsKind, TrackID: req.Identity.TrackID,
		Data:      json.RawMessage(`{"Original":"candidate"}`),
		Candidate: CandidateIdentity{RecordingMBID: "123e4567-e89b-12d3-a456-426614174000"},
		Match:     Match{Decision: Review},
	}
	if err := state.PutReview(record); err != nil {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	state.path = filepath.Join(blocked, "state.json")
	if err := state.ResolveReview(record.Key, true); err == nil {
		t.Fatal("save failure was hidden")
	}
	if reviews := state.Reviews(); len(reviews) != 1 || reviews[0].Key != record.Key {
		t.Fatalf("reviews=%+v", reviews)
	}
	if state.LockedFingerprint(LyricsKind, req.Identity.TrackID) != "" || state.BoundIdentity(req.Identity.TrackID) != (Identity{}) {
		t.Fatalf("partial acceptance locks=%+v identity=%+v", state.data.Locks, state.data.Identities)
	}
}

// Corrupt state is reported rather than silently discarding user locks.
func TestCorruptStateIsNotReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStateStore(path); err == nil {
		t.Fatal("corrupt state was accepted")
	}
}
