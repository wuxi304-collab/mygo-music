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
	coverArtTestReleaseMBID = "123e4567-e89b-12d3-a456-426614174001"
	coverArtTestGroupMBID   = "123e4567-e89b-12d3-a456-426614174002"
	coverArtTestUserAgent   = "musme/1.0 (test@example.invalid)"
)

// Cover Art Archive construction requires an identified client and defaults to HTTPS.
func TestCoverArtArchiveConstructorRequiresIdentifiedHTTPSProvider(t *testing.T) {
	provider, err := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	if provider.baseURL != "https://coverartarchive.org" {
		t.Fatalf("baseURL=%q", provider.baseURL)
	}
	if got := provider.Info(); got.Name != "Cover Art Archive" || !reflect.DeepEqual(got.Requirements, []Requirement{NeedReleaseMBID}) {
		t.Fatalf("info=%+v", got)
	}
	for _, userAgent := range []string{"", "   ", "musme", "musme/1.0", "/1.0", "musme/", "musme/1.0 (test@example.invalid)\nInjected: yes"} {
		if _, err := NewCoverArtArchiveProvider(userAgent); err == nil {
			t.Errorf("constructor accepted User-Agent %q", userAgent)
		}
	}
}

// Artwork lookup chooses the front image without inventing license or identity data.
func TestCoverArtArchiveArtworkContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/release/"+coverArtTestReleaseMBID || r.URL.RawQuery != "" {
			t.Errorf("request=%s %s", r.Method, r.URL.String())
		}
		if r.Header.Get("User-Agent") != coverArtTestUserAgent || r.Header.Get("Accept") != "application/json" {
			t.Errorf("headers=%v", r.Header)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"images": []map[string]any{
				{
					"types": []string{"Back"}, "image": "https://images.example.invalid/back.jpg",
					"thumbnails": map[string]string{"250": "https://images.example.invalid/back-250.jpg"},
					"comment":    "Back artwork",
				},
				{
					"types": []string{"Front", "Booklet"}, "image": "https://images.example.invalid/front.jpg",
					"thumbnails": map[string]string{
						"250":  "https://images.example.invalid/front-250.jpg",
						"500":  "https://images.example.invalid/front-500.jpg",
						"1200": "https://images.example.invalid/front-1200.jpg",
					},
					"comment": "Cover Artist",
				},
			},
		})
	}))
	defer server.Close()
	provider, err := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	provider.baseURL = server.URL
	req := Request{
		Identity: Identity{TrackID: "track-1", ReleaseMBID: coverArtTestReleaseMBID},
		Artist:   "Artist", Album: "Album",
	}
	answer, err := provider.Artwork(context.Background(), req, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
	if err != nil {
		t.Fatal(err)
	}
	source := server.URL + "/release/" + coverArtTestReleaseMBID
	wantData := Artwork{
		URL: "https://images.example.invalid/front.jpg", ThumbnailURL: "https://images.example.invalid/front-1200.jpg",
		Type: "Front", SourcePage: source,
	}
	if answer.Data != wantData {
		t.Fatalf("data=%+v want=%+v", answer.Data, wantData)
	}
	if answer.Data.License != "" {
		t.Fatalf("invented license=%q", answer.Data.License)
	}
	wantCandidate := CandidateIdentity{ReleaseMBID: coverArtTestReleaseMBID}
	if !reflect.DeepEqual(answer.Candidate, wantCandidate) {
		t.Fatalf("candidate=%+v want=%+v", answer.Candidate, wantCandidate)
	}
	wantProvenance := Provenance{Provider: "Cover Art Archive", SourceURL: source}
	if answer.Provenance != wantProvenance || !answer.AnswersRequest {
		t.Fatalf("provenance=%+v answers=%v", answer.Provenance, answer.AnswersRequest)
	}
	if match := MatchCandidate(ArtworkKind, req, answer.Candidate); match.Decision != Review {
		t.Fatalf("match=%+v", match)
	}
}

// Missing artwork attribution stays unknown instead of being inferred from the request.
func TestCoverArtArchiveLeavesMissingAuthorAndLicenseEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"images": []map[string]any{{
				"types": []string{"Front"}, "image": "https://images.example.invalid/front.jpg",
			}},
		})
	}))
	defer server.Close()
	provider, _ := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	provider.baseURL = server.URL
	answer, err := provider.Artwork(context.Background(), Request{
		Identity: Identity{ReleaseMBID: coverArtTestReleaseMBID}, Artist: "Local Artist", Album: "Local Album",
	}, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Data.Author != "" || answer.Data.License != "" {
		t.Fatalf("artwork=%+v", answer.Data)
	}
}

// Cover Art Archive never substitutes names, release groups, or local IDs for a release MBID.
func TestCoverArtArchiveRequiresExactReleaseMBIDWithoutFallback(t *testing.T) {
	provider, err := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		req  Request
	}{
		{name: "names only", req: testRequest()},
		{name: "release group only", req: Request{Identity: Identity{ReleaseGroupMBID: coverArtTestGroupMBID}, Album: "Album"}},
		{name: "local release ID only", req: Request{Identity: Identity{ReleaseID: "local-release"}, Album: "Album"}},
		{name: "malformed release MBID", req: Request{Identity: Identity{ReleaseMBID: "not-a-uuid"}, Album: "Album"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &coverArtCountingDoer{}
			_, err := provider.Artwork(context.Background(), test.req, client)
			providerErr := ErrorAs(err)
			if providerErr == nil || providerErr.Kind != ErrorInvalid || client.calls != 0 {
				t.Fatalf("err=%v calls=%d", err, client.calls)
			}
		})
	}
}

// A release without usable front artwork is a typed miss rather than a back-cover answer.
func TestCoverArtArchiveClassifiesMissingFrontArtwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"images": []map[string]any{
				{"types": []string{"Back"}, "image": "https://images.example.invalid/back.jpg"},
				{"types": []string{"Front"}, "image": ""},
			},
		})
	}))
	defer server.Close()
	provider, _ := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	provider.baseURL = server.URL
	_, err := provider.Artwork(context.Background(), Request{Identity: Identity{ReleaseMBID: coverArtTestReleaseMBID}}, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorNotFound {
		t.Fatalf("err=%v", err)
	}
}

// Cover Art Archive retains HTTP status and rate-limit classifications.
func TestCoverArtArchiveClassifiesHTTPFailures(t *testing.T) {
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
			provider, _ := NewCoverArtArchiveProvider(coverArtTestUserAgent)
			provider.baseURL = server.URL
			_, err := provider.Artwork(context.Background(), Request{Identity: Identity{ReleaseMBID: coverArtTestReleaseMBID}}, NewHTTPClient(time.Second, 0, false, []string{"127.0.0.1"}))
			providerErr := ErrorAs(err)
			if providerErr == nil || providerErr.Kind != test.kind || providerErr.RetryAfter != test.retryWait {
				t.Fatalf("err=%v", err)
			}
		})
	}
}

// The shared HTTP client accepts an exact JSON body size and rejects one byte less.
func TestCoverArtArchiveHTTPClientResponseSizeBoundary(t *testing.T) {
	body := []byte(`{"images":[{"types":["Front"],"image":"https://images.example.invalid/front.jpg"}]}`)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	provider, _ := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	provider.baseURL = server.URL
	req := Request{Identity: Identity{ReleaseMBID: coverArtTestReleaseMBID}}
	if _, err := provider.Artwork(context.Background(), req, NewHTTPClient(time.Second, int64(len(body)), false, []string{"127.0.0.1"})); err != nil {
		t.Fatalf("exact size err=%v", err)
	}
	_, err := provider.Artwork(context.Background(), req, NewHTTPClient(time.Second, int64(len(body)-1), false, []string{"127.0.0.1"}))
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorInvalid || !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("overflow err=%v", err)
	}
}

// HTTPClient rejects non-loopback HTTP before the adapter can contact a transport.
func TestCoverArtArchiveRejectsUnsafeHTTPThroughHTTPClient(t *testing.T) {
	provider, _ := NewCoverArtArchiveProvider(coverArtTestUserAgent)
	provider.baseURL = "http://example.invalid"
	client := NewHTTPClient(time.Second, 0, false, nil)
	transportCalls := 0
	client.client.Transport = coverArtRoundTripFunc(func(*http.Request) (*http.Response, error) {
		transportCalls++
		return nil, errors.New("unexpected transport call")
	})
	_, err := provider.Artwork(context.Background(), Request{Identity: Identity{ReleaseMBID: coverArtTestReleaseMBID}}, client)
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != ErrorInvalid || transportCalls != 0 {
		t.Fatalf("err=%v transportCalls=%d", err, transportCalls)
	}
}

type coverArtCountingDoer struct {
	calls int
}

func (d *coverArtCountingDoer) Do(*http.Request) (*http.Response, error) {
	d.calls++
	return nil, errors.New("unexpected HTTP request")
}

type coverArtRoundTripFunc func(*http.Request) (*http.Response, error)

func (f coverArtRoundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}
