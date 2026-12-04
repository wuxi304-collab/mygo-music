package enrichment

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// LRCLIB returns parsed timed lyrics without inventing authoritative identity.
func TestLRCLIBParsesSyncedLyricsAsReviewOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/get" || r.URL.Query().Get("track_name") != "Song" || r.URL.Query().Get("artist_name") != "Artist" || r.URL.Query().Get("album_name") != "Album" || r.URL.Query().Get("duration") != "180" {
			t.Errorf("request=%s", r.URL.String())
		}
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 1, "trackName": "Song", "artistName": "Artist", "albumName": "Album", "duration": 180,
			"syncedLyrics": "[00:01.00]first\n[00:03.50]second", "plainLyrics": "first\nsecond",
		})
	}))
	defer server.Close()
	provider, err := NewLRCLIBProvider("musme/1.0 (test@example.invalid)")
	if err != nil {
		t.Fatal(err)
	}
	provider.baseURL = server.URL
	req := testRequest()
	answer, err := provider.Lyrics(context.Background(), req, NewHTTPClient(0, 0, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(answer.Data.Lines) != 2 || answer.Data.Lines[1].StartMS != 3500 || answer.Candidate.DurationMS != 180000 {
		t.Fatalf("answer=%+v", answer)
	}
	if match := MatchCandidate(LyricsKind, req, answer.Candidate); match.Decision != Review {
		t.Fatalf("decision=%v", match.Decision)
	}
}

// LRCLIB misses are typed as not found rather than provider failures.
func TestLRCLIBClassifiesMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	provider, _ := NewLRCLIBProvider("musme/1.0 (test@example.invalid)")
	provider.baseURL = server.URL
	_, err := provider.Lyrics(context.Background(), testRequest(), NewHTTPClient(0, 0, true, nil))
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorNotFound {
		t.Fatalf("err=%v", err)
	}
}

// Retry-After accepts both delta seconds and an HTTP date.
func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	if got := parseRetryAfter("7", now); got != 7*time.Second {
		t.Fatalf("seconds=%v", got)
	}
	if got := parseRetryAfter(now.Add(9*time.Second).Format(http.TimeFormat), now); got != 9*time.Second {
		t.Fatalf("date=%v", got)
	}
}
