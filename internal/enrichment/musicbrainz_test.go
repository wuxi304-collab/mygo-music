package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

const (
	musicBrainzTestRecordingMBID = "123e4567-e89b-12d3-a456-426614174000"
	musicBrainzTestReleaseMBID   = "123e4567-e89b-12d3-a456-426614174001"
	musicBrainzTestGroupMBID     = "123e4567-e89b-12d3-a456-426614174002"
	musicBrainzTestUserAgent     = "musme/1.0 (test@example.invalid)"
)

// MusicBrainz constructors require an identified client and default to HTTPS.
func TestMusicBrainzConstructorsRequireIdentifiedHTTPSProviders(t *testing.T) {
	recording, err := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	album, err := NewMusicBrainzAlbumProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	if recording.baseURL != "https://musicbrainz.org" || album.baseURL != "https://musicbrainz.org" {
		t.Fatalf("recording=%q album=%q", recording.baseURL, album.baseURL)
	}
	if got := recording.Info(); got.Name != "MusicBrainz" || !reflect.DeepEqual(got.Requirements, []Requirement{NeedRecordingMBID}) {
		t.Fatalf("recording info=%+v", got)
	}
	if got := album.Info(); got.Name != "MusicBrainz" || !reflect.DeepEqual(got.Requirements, []Requirement{NeedReleaseMBID}) {
		t.Fatalf("album info=%+v", got)
	}
	for _, userAgent := range []string{"", "   ", "musme", "musme/1.0", "/1.0", "musme/", "musme/1.0 (test@example.invalid)\nInjected: yes"} {
		if _, err := NewMusicBrainzProvider(userAgent); err == nil {
			t.Errorf("recording constructor accepted User-Agent %q", userAgent)
		}
		if _, err := NewMusicBrainzAlbumProvider(userAgent); err == nil {
			t.Errorf("album constructor accepted User-Agent %q", userAgent)
		}
	}
}

// Recording lookup uses the exact MBID endpoint and returns authoritative metadata.
func TestMusicBrainzRecordingMetadataContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/ws/2/recording/"+musicBrainzTestRecordingMBID {
			t.Errorf("request=%s %s", r.Method, r.URL.String())
		}
		query := r.URL.Query()
		if query.Get("inc") != "artist-credits isrcs" || query.Get("fmt") != "json" || len(query) != 2 {
			t.Errorf("query=%v", query)
		}
		if r.Header.Get("User-Agent") != musicBrainzTestUserAgent || r.Header.Get("Accept") != "application/json" {
			t.Errorf("headers=%v", r.Header)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": musicBrainzTestRecordingMBID, "title": "Recorded Song", "length": 234567,
			"artist-credits": []map[string]string{{"name": "First Artist"}, {"name": "Second Artist"}},
			"isrcs":          []string{"USAAA1234567", "GBAAA7654321"},
			"releases": []map[string]any{{
				"id": musicBrainzTestReleaseMBID, "title": "Release Album",
				"release-group": map[string]string{"id": musicBrainzTestGroupMBID},
			}},
		})
	}))
	defer server.Close()
	provider, err := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	provider.baseURL = server.URL
	req := Request{
		Identity: Identity{TrackID: "track-1", RecordingMBID: musicBrainzTestRecordingMBID, ReleaseMBID: musicBrainzTestGroupMBID, ISRC: "GBAAA7654321"},
		Title:    "Recorded Song", Artist: "First Artist", DurationMS: 234567,
	}
	answer, err := provider.RecordingMetadata(context.Background(), req, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
	if err != nil {
		t.Fatal(err)
	}
	source := server.URL + "/ws/2/recording/" + musicBrainzTestRecordingMBID + "?fmt=json&inc=artist-credits+isrcs"
	wantData := RecordingMetadata{
		Title: "Recorded Song", Artist: "First Artist",
		DurationMS: 234567, ISRC: "GBAAA7654321", SourcePage: source,
	}
	if answer.Data != wantData {
		t.Fatalf("data=%+v want=%+v", answer.Data, wantData)
	}
	wantCandidate := CandidateIdentity{
		RecordingMBID: musicBrainzTestRecordingMBID,
		Title:         "Recorded Song", Artist: "First Artist",
		Artists: []string{"First Artist"}, DurationMS: 234567, ISRC: "GBAAA7654321",
	}
	if !reflect.DeepEqual(answer.Candidate, wantCandidate) {
		t.Fatalf("candidate=%+v want=%+v", answer.Candidate, wantCandidate)
	}
	wantProvenance := Provenance{Provider: "MusicBrainz", SourceURL: source}
	if answer.Provenance != wantProvenance || !answer.AnswersRequest {
		t.Fatalf("provenance=%+v answers=%v", answer.Provenance, answer.AnswersRequest)
	}
	if match := MatchCandidate(RecordingKind, req, answer.Candidate); match.Decision != AutoApply {
		t.Fatalf("match=%+v", match)
	}
}

// MusicBrainz rejects a response that omits the exact entity identity.
func TestMusicBrainzRejectsMissingResponseIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"title":"Song"}`))
	}))
	defer server.Close()
	recording, _ := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	recording.baseURL = server.URL
	album, _ := NewMusicBrainzAlbumProvider(musicBrainzTestUserAgent)
	album.baseURL = server.URL
	req := Request{Identity: Identity{RecordingMBID: musicBrainzTestRecordingMBID, ReleaseMBID: musicBrainzTestReleaseMBID}}
	_, recordingErr := recording.RecordingMetadata(context.Background(), req, server.Client())
	_, albumErr := album.AlbumMetadata(context.Background(), req, server.Client())
	for name, err := range map[string]error{"recording": recordingErr, "album": albumErr} {
		providerErr := ErrorAs(err)
		if providerErr == nil || providerErr.Kind != ErrorInvalid {
			t.Errorf("%s err=%v", name, err)
		}
	}
}

// Album lookup expands media track counts and preserves the exact release identity.
func TestMusicBrainzAlbumMetadataContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/ws/2/release/"+musicBrainzTestReleaseMBID {
			t.Errorf("request=%s %s", r.Method, r.URL.String())
		}
		query := r.URL.Query()
		if query.Get("inc") != "artist-credits labels media" || query.Get("fmt") != "json" || len(query) != 2 {
			t.Errorf("query=%v", query)
		}
		if r.Header.Get("User-Agent") != musicBrainzTestUserAgent || r.Header.Get("Accept") != "application/json" {
			t.Errorf("headers=%v", r.Header)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": musicBrainzTestReleaseMBID, "title": "Release Album", "date": "2026-03-14",
			"artist-credits": []map[string]string{{"name": "First Artist"}, {"name": "Second Artist"}},
			"label-info": []map[string]any{
				{"label": map[string]string{"name": "First Label"}},
				{"label": map[string]string{"name": "Second Label"}},
			},
			"media":         []map[string]int{{"track-count": 12}, {"track-count": 3}},
			"release-group": map[string]string{"id": musicBrainzTestGroupMBID},
		})
	}))
	defer server.Close()
	provider, err := NewMusicBrainzAlbumProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	provider.baseURL = server.URL
	req := Request{
		Identity: Identity{TrackID: "track-1", ReleaseMBID: musicBrainzTestReleaseMBID},
		Title:    "Track", Artist: "First Artist", Album: "Release Album",
	}
	answer, err := provider.AlbumMetadata(context.Background(), req, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
	if err != nil {
		t.Fatal(err)
	}
	source := server.URL + "/ws/2/release/" + musicBrainzTestReleaseMBID + "?fmt=json&inc=artist-credits+labels+media"
	wantData := AlbumMetadata{
		Title: "Release Album", Artist: "First Artist", ReleaseDate: "2026-03-14",
		TrackCount: 15, Label: "First Label", SourcePage: source,
	}
	if answer.Data != wantData {
		t.Fatalf("data=%+v want=%+v", answer.Data, wantData)
	}
	wantCandidate := CandidateIdentity{
		ReleaseMBID: musicBrainzTestReleaseMBID, ReleaseGroupMBID: musicBrainzTestGroupMBID,
		Artist: "First Artist", Artists: []string{"First Artist"}, Album: "Release Album",
	}
	if !reflect.DeepEqual(answer.Candidate, wantCandidate) {
		t.Fatalf("candidate=%+v want=%+v", answer.Candidate, wantCandidate)
	}
	wantProvenance := Provenance{Provider: "MusicBrainz", SourceURL: source}
	if answer.Provenance != wantProvenance || !answer.AnswersRequest {
		t.Fatalf("provenance=%+v answers=%v", answer.Provenance, answer.AnswersRequest)
	}
	if match := MatchCandidate(AlbumMetadataKind, req, answer.Candidate); match.Decision != AutoApply {
		t.Fatalf("match=%+v", match)
	}
}

// MusicBrainz never substitutes names or adjacent identifiers for the required MBID.
func TestMusicBrainzRequiresExactIdentifiersWithoutFallback(t *testing.T) {
	recording, err := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	album, err := NewMusicBrainzAlbumProvider(musicBrainzTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		req  Request
		call func(Request, HTTPDoer) error
	}{
		{
			name: "recording names only", req: testRequest(),
			call: func(req Request, client HTTPDoer) error {
				_, err := recording.RecordingMetadata(context.Background(), req, client)
				return err
			},
		},
		{
			name: "recording ID is not an MBID",
			req:  Request{Identity: Identity{RecordingID: "local-recording"}, Title: "Song", Artist: "Artist"},
			call: func(req Request, client HTTPDoer) error {
				_, err := recording.RecordingMetadata(context.Background(), req, client)
				return err
			},
		},
		{
			name: "recording MBID is malformed",
			req:  Request{Identity: Identity{RecordingMBID: "not-a-uuid"}, Title: "Song", Artist: "Artist"},
			call: func(req Request, client HTTPDoer) error {
				_, err := recording.RecordingMetadata(context.Background(), req, client)
				return err
			},
		},
		{
			name: "album names only", req: testRequest(),
			call: func(req Request, client HTTPDoer) error {
				_, err := album.AlbumMetadata(context.Background(), req, client)
				return err
			},
		},
		{
			name: "release group is not a release MBID",
			req:  Request{Identity: Identity{ReleaseGroupMBID: musicBrainzTestGroupMBID}, Album: "Album"},
			call: func(req Request, client HTTPDoer) error {
				_, err := album.AlbumMetadata(context.Background(), req, client)
				return err
			},
		},
		{
			name: "release MBID is malformed",
			req:  Request{Identity: Identity{ReleaseMBID: "not-a-uuid"}, Album: "Album"},
			call: func(req Request, client HTTPDoer) error {
				_, err := album.AlbumMetadata(context.Background(), req, client)
				return err
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &musicBrainzCountingDoer{}
			err := test.call(test.req, client)
			providerErr := ErrorAs(err)
			if providerErr == nil || providerErr.Kind != ErrorInvalid || client.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, client.calls)
			}
		})
	}
}

// Both MusicBrainz endpoints retain HTTP status and rate-limit classifications.
func TestMusicBrainzClassifiesHTTPFailures(t *testing.T) {
	for _, test := range []struct {
		status    int
		kind      ErrorKind
		retryWait time.Duration
	}{
		{status: http.StatusNotFound, kind: ErrorNotFound},
		{status: http.StatusTooManyRequests, kind: ErrorRateLimited, retryWait: 7 * time.Second},
		{status: http.StatusServiceUnavailable, kind: ErrorTransient},
		{status: http.StatusBadRequest, kind: ErrorInvalid},
	} {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if test.retryWait > 0 {
					w.Header().Set("Retry-After", "7")
				}
				w.WriteHeader(test.status)
			}))
			defer server.Close()
			recording, _ := NewMusicBrainzProvider(musicBrainzTestUserAgent)
			recording.baseURL = server.URL
			album, _ := NewMusicBrainzAlbumProvider(musicBrainzTestUserAgent)
			album.baseURL = server.URL
			req := Request{Identity: Identity{RecordingMBID: musicBrainzTestRecordingMBID, ReleaseMBID: musicBrainzTestReleaseMBID}}
			client := NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"})
			_, recordingErr := recording.RecordingMetadata(context.Background(), req, client)
			_, albumErr := album.AlbumMetadata(context.Background(), req, client)
			for name, err := range map[string]error{"recording": recordingErr, "album": albumErr} {
				providerErr := ErrorAs(err)
				if providerErr == nil || providerErr.Kind != test.kind || providerErr.RetryAfter != test.retryWait {
					t.Errorf("%s err=%v", name, err)
				}
			}
		})
	}
}

// The shared HTTP client accepts an exact JSON body size and rejects one byte less.
func TestMusicBrainzHTTPClientResponseSizeBoundary(t *testing.T) {
	body := []byte(`{"id":"123e4567-e89b-12d3-a456-426614174000","title":"Song"}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	provider, _ := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	provider.baseURL = server.URL
	req := Request{Identity: Identity{RecordingMBID: musicBrainzTestRecordingMBID}}
	if _, err := provider.RecordingMetadata(context.Background(), req, NewHTTPClient(time.Second, int64(len(body)), false, []string{"127.0.0.1"})); err != nil {
		t.Fatalf("exact size err=%v", err)
	}
	_, err := provider.RecordingMetadata(context.Background(), req, NewHTTPClient(time.Second, int64(len(body)-1), false, []string{"127.0.0.1"}))
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorInvalid || !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("overflow err=%v", err)
	}
}

// HTTPClient rejects non-loopback HTTP before the adapter can contact a transport.
func TestMusicBrainzRejectsUnsafeHTTPThroughHTTPClient(t *testing.T) {
	provider, _ := NewMusicBrainzProvider(musicBrainzTestUserAgent)
	provider.baseURL = "http://example.invalid"
	client := NewHTTPClient(time.Second, 0, false, nil)
	transportCalls := 0
	client.client.Transport = musicBrainzRoundTripFunc(func(*http.Request) (*http.Response, error) {
		transportCalls++
		return nil, errors.New("unexpected transport call")
	})
	_, err := provider.RecordingMetadata(context.Background(), Request{Identity: Identity{RecordingMBID: musicBrainzTestRecordingMBID}}, client)
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorInvalid || transportCalls != 0 {
		t.Fatalf("err=%v transportCalls=%d", err, transportCalls)
	}
}

type musicBrainzCountingDoer struct {
	calls int
}

func (d *musicBrainzCountingDoer) Do(*http.Request) (*http.Response, error) {
	d.calls++
	return nil, errors.New("unexpected HTTP request")
}

type musicBrainzRoundTripFunc func(*http.Request) (*http.Response, error)

func (f musicBrainzRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
