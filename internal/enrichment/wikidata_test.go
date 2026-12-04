package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	wikidataTestMBID = "123e4567-e89b-12d3-a456-426614174000"
	wikidataTestQID  = "Q42"
)

// Wikidata resolves the exact MBID to a QID, then returns an MBID-bound profile and P27 labels.
func TestWikidataProviderParsesProfileAndCountry(t *testing.T) {
	const userAgent = "musme/1.2.3 ( enrichment@example.invalid )"
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Method != http.MethodGet || r.Header.Get("User-Agent") != strings.TrimSpace(userAgent) {
			t.Errorf("request=%s %s UA=%q", r.Method, r.URL.String(), r.Header.Get("User-Agent"))
		}
		query := r.URL.Query()
		switch requests {
		case 1:
			if r.URL.Path != "/ws/2/artist/"+wikidataTestMBID || query.Get("inc") != "url-rels" || query.Get("fmt") != "json" {
				t.Errorf("artist lookup=%s %v", r.URL.String(), query)
			}
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		case 2:
			if r.URL.Path != "/w/api.php" || query.Get("ids") != wikidataTestQID || query.Get("props") != "claims|labels|descriptions" {
				t.Errorf("entity query=%s %v", r.URL.String(), query)
			}
		case 3:
			if query.Get("ids") != "Q30" || query.Get("props") != "labels" {
				t.Errorf("label query=%v", query)
			}
		default:
			t.Errorf("unexpected request %d", requests)
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		if !strings.Contains(r.URL.RawQuery, "%7C") {
			t.Errorf("pipe separators were not URL encoded: %s", r.URL.RawQuery)
		}
		if query.Get("action") != "wbgetentities" || query.Get("languages") != "en|zh" || query.Get("format") != "json" {
			t.Errorf("query=%v", query)
		}
		if requests == 2 {
			writeMediaWikiFixture(t, w, map[string]any{
				"entities": map[string]any{
					wikidataTestQID: map[string]any{
						"id": wikidataTestQID, "type": "item",
						"labels": map[string]any{
							"en": map[string]any{"language": "en", "value": "Artist"},
							"zh": map[string]any{"language": "zh", "value": "艺术家"},
						},
						"descriptions": map[string]any{
							"en": map[string]any{"language": "en", "value": "English biography"},
							"zh": map[string]any{"language": "zh", "value": "中文传记"},
						},
						"claims": map[string]any{
							"P569": []any{map[string]any{"mainsnak": map[string]any{
								"snaktype": "value", "property": "P569",
								"datavalue": map[string]any{"type": "time", "value": map[string]any{
									"time": "+1940-01-02T00:00:00Z", "precision": 11,
								}},
							}}},
							"P27": []any{map[string]any{"mainsnak": map[string]any{
								"snaktype": "value", "property": "P27",
								"datavalue": map[string]any{"type": "wikibase-entityid", "value": map[string]any{
									"entity-type": "item", "id": "Q30",
								}},
							}}},
						},
					},
				},
			})
			return
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"entities": map[string]any{
				"Q30": map[string]any{
					"id": "Q30", "type": "item",
					"labels": map[string]any{
						"en": map[string]any{"language": "en", "value": "United States"},
						"zh": map[string]any{"language": "zh", "value": "美国"},
					},
				},
			},
		})
	}))
	defer server.Close()
	provider, err := NewWikidataProvider(userAgent)
	if err != nil {
		t.Fatal(err)
	}
	provider.baseURL = server.URL
	provider.musicBrainzBaseURL = server.URL
	answer, err := provider.ArtistProfile(context.Background(), wikidataTestRequest(), NewHTTPClient(0, 0, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if requests != 3 {
		t.Fatalf("requests=%d", requests)
	}
	if answer.Data.Name != "Artist" || answer.Data.Biography != "English biography" || answer.Data.Born != "1940-01-02" || answer.Data.Country != "United States" {
		t.Fatalf("profile=%+v", answer.Data)
	}
	if answer.Data.SourcePage != "https://www.wikidata.org/wiki/"+wikidataTestQID || answer.Provenance.SourceURL != answer.Data.SourcePage || answer.Provenance.Provider != "Wikidata" {
		t.Fatalf("provenance=%+v source=%q", answer.Provenance, answer.Data.SourcePage)
	}
	if answer.Candidate.ArtistMBID != wikidataTestMBID || answer.Candidate.Artist != "Artist" || !answer.AnswersRequest {
		t.Fatalf("candidate=%+v answers=%v", answer.Candidate, answer.AnswersRequest)
	}
	if match := MatchCandidate(ArtistProfileKind, wikidataTestRequest(), answer.Candidate); match.Decision != AutoApply {
		t.Fatalf("match=%+v", match)
	}
}

// Wikidata falls back to Chinese descriptions and labels without guessing missing countries.
func TestWikidataProviderLanguageAndCountryFallbacks(t *testing.T) {
	tests := []struct {
		name        string
		claims      string
		labels      string
		wantBio     string
		wantCountry string
		wantCalls   int
	}{
		{name: "Chinese description and no country", claims: `{}`, wantBio: "中文传记", wantCalls: 1},
		{name: "unknown country", claims: `{"P27":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"wikibase-entityid","value":{"id":"Q999999"}}}}]}`, labels: `{"Q999999":{"id":"Q999999","missing":""}}`, wantBio: "中文传记", wantCalls: 2},
		{name: "Chinese country label", claims: `{"P27":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"wikibase-entityid","value":{"id":"Q30"}}}}]}`, labels: `{"Q30":{"id":"Q30","labels":{"zh":{"language":"zh","value":"美国"}}}}`, wantBio: "中文传记", wantCountry: "美国", wantCalls: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			wikidataCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
					writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
					return
				}
				wikidataCalls++
				if wikidataCalls == 1 {
					if r.URL.Query().Get("ids") != wikidataTestQID || r.URL.Query().Get("props") != "claims|labels|descriptions" {
						t.Errorf("entity query=%v", r.URL.Query())
					}
					w.Write([]byte(`{"entities":{"` + wikidataTestQID + `":{"id":"` + wikidataTestQID + `","type":"item","labels":{"en":{"value":"Artist"}},"descriptions":{"zh":{"value":"中文传记"}},"claims":` + test.claims + `}}}`))
					return
				}
				if r.URL.Query().Get("props") != "labels" {
					t.Errorf("props=%q", r.URL.Query().Get("props"))
				}
				w.Write([]byte(`{"entities":` + test.labels + `}`))
			}))
			defer server.Close()
			provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
			provider.baseURL = server.URL
			provider.musicBrainzBaseURL = server.URL
			answer, err := provider.ArtistProfile(context.Background(), wikidataTestRequest(), server.Client())
			if err != nil {
				t.Fatal(err)
			}
			if answer.Data.Biography != test.wantBio || answer.Data.Country != test.wantCountry || calls != test.wantCalls+1 {
				t.Fatalf("profile=%+v calls=%d", answer.Data, calls)
			}
		})
	}
}

// Wikidata never copies the local artist name into a candidate with no remote label.
func TestWikidataProviderDoesNotInventArtistName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"entities": map[string]any{
				wikidataTestQID: map[string]any{
					"id": wikidataTestQID, "type": "item",
					"descriptions": map[string]any{"en": map[string]any{"value": "Biography"}},
					"claims":       map[string]any{},
				},
			},
		})
	}))
	defer server.Close()
	provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
	provider.baseURL = server.URL
	provider.musicBrainzBaseURL = server.URL
	req := wikidataTestRequest()
	answer, err := provider.ArtistProfile(context.Background(), req, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if answer.Candidate.Artist != "" {
		t.Fatalf("invented remote artist=%q", answer.Candidate.Artist)
	}
	if match := MatchCandidate(ArtistProfileKind, req, answer.Candidate); match.Decision != Review {
		t.Fatalf("match=%+v", match)
	}
}

// Wikidata rejects title-only requests and malformed or incomplete entity responses.
func TestWikidataProviderRejectsInvalidInputAndResponses(t *testing.T) {
	provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
	for _, mbid := range []string{"", "not-a-uuid"} {
		req := wikidataTestRequest()
		req.Identity.ArtistMBID = mbid
		_, err := provider.ArtistProfile(context.Background(), req, nil)
		requireMediaWikiError(t, err, ErrorInvalid)
	}
	responses := []struct {
		name string
		body string
		kind ErrorKind
	}{
		{name: "malformed JSON", body: `{"entities":`, kind: ErrorInvalid},
		{name: "missing entities", body: `{}`, kind: ErrorInvalid},
		{name: "missing identity", body: `{"entities":{"` + wikidataTestQID + `":{"type":"item","labels":{"en":{"value":"Artist"}}}}}`, kind: ErrorInvalid},
		{name: "different identity", body: `{"entities":{"` + wikidataTestQID + `":{"id":"Q43","type":"item","labels":{"en":{"value":"Artist"}}}}}`, kind: ErrorInvalid},
		{name: "noncanonical identity", body: `{"entities":{"` + wikidataTestQID + `":{"id":"q42","type":"item","labels":{"en":{"value":"Artist"}}}}}`, kind: ErrorInvalid},
		{name: "bad birth date", body: `{"entities":{"` + wikidataTestQID + `":{"id":"` + wikidataTestQID + `","type":"item","claims":{"P569":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"time","value":{"time":"yesterday"}}}}]}}}}`, kind: ErrorInvalid},
		{name: "missing entity", body: `{"entities":{"` + wikidataTestQID + `":{"id":"` + wikidataTestQID + `","type":"item","missing":""}}}`, kind: ErrorNotFound},
	}
	for _, test := range responses {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
					writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
					return
				}
				w.Write([]byte(test.body))
			}))
			defer server.Close()
			provider.baseURL = server.URL
			provider.musicBrainzBaseURL = server.URL
			_, err := provider.ArtistProfile(context.Background(), wikidataTestRequest(), server.Client())
			requireMediaWikiError(t, err, test.kind)
		})
	}
}

// Missing Wikidata relations stop before Wikidata, while malformed or contradictory relations are invalid.
func TestWikidataProviderValidatesMusicBrainzRelation(t *testing.T) {
	tests := []struct {
		name string
		body string
		kind ErrorKind
	}{
		{name: "absent relation", body: `{"id":"` + wikidataTestMBID + `","relations":[]}`, kind: ErrorNotFound},
		{name: "unrelated relation", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"official homepage","url":{"resource":"https://www.wikidata.org/wiki/Q42"}}]}`, kind: ErrorNotFound},
		{name: "missing URL", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata"}]}`, kind: ErrorInvalid},
		{name: "malformed URL", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"://"}}]}`, kind: ErrorInvalid},
		{name: "wrong host", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"https://example.invalid/wiki/Q42"}}]}`, kind: ErrorInvalid},
		{name: "malformed QID", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Qabc"}}]}`, kind: ErrorInvalid},
		{name: "noncanonical QID", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q042"}}]}`, kind: ErrorInvalid},
		{name: "contradictory QIDs", body: `{"id":"` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q42"}},{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q43"}}]}`, kind: ErrorInvalid},
		{name: "different artist", body: `{"id":"123e4567-e89b-12d3-a456-426614174001","relations":[{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q42"}}]}`, kind: ErrorInvalid},
		{name: "padded artist", body: `{"id":" ` + wikidataTestMBID + `","relations":[{"type":"wikidata","url":{"resource":"https://www.wikidata.org/wiki/Q42"}}]}`, kind: ErrorInvalid},
		{name: "malformed JSON", body: `{"id":`, kind: ErrorInvalid},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			musicBrainzCalls := 0
			wikidataCalls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
					musicBrainzCalls++
					w.Write([]byte(test.body))
					return
				}
				wikidataCalls++
				http.Error(w, "Wikidata must not be called", http.StatusBadRequest)
			}))
			defer server.Close()
			provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
			provider.baseURL = server.URL
			provider.musicBrainzBaseURL = server.URL
			_, err := provider.ArtistProfile(context.Background(), wikidataTestRequest(), server.Client())
			requireMediaWikiError(t, err, test.kind)
			if musicBrainzCalls != 1 || wikidataCalls != 0 {
				t.Fatalf("calls MusicBrainz=%d Wikidata=%d", musicBrainzCalls, wikidataCalls)
			}
		})
	}
}

// A canceled artist lookup stops resolution without contacting either provider.
func TestWikidataProviderPreservesCancellation(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "unexpected", http.StatusBadRequest)
	}))
	defer server.Close()
	provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
	provider.baseURL = server.URL
	provider.musicBrainzBaseURL = server.URL
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := provider.ArtistProfile(ctx, wikidataTestRequest(), server.Client())
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

// Wikimedia constructors require an application/version User-Agent with a usable contact.
func TestMediaWikiUserAgentValidation(t *testing.T) {
	for _, userAgent := range []string{"musme/1.0 (test@example.invalid)", "musme-desktop/2.0.1 (https://example.invalid/musme)"} {
		if _, err := NewWikidataProvider(userAgent); err != nil {
			t.Errorf("valid UA %q: %v", userAgent, err)
		}
		if _, err := NewCommonsProvider(userAgent); err != nil {
			t.Errorf("valid Commons UA %q: %v", userAgent, err)
		}
	}
	for _, userAgent := range []string{"", "musme", "musme/1.0", "musme/1.0 (contact)", "musme/1.0 (javascript:alert)", "musme/1.0 (test@example.invalid)\nInjected: yes", "musme/1.0 (tést@example.invalid)"} {
		if _, err := NewWikidataProvider(userAgent); err == nil {
			t.Errorf("accepted invalid UA %q", userAgent)
		}
		if _, err := NewCommonsProvider(userAgent); err == nil {
			t.Errorf("Commons accepted invalid UA %q", userAgent)
		}
	}
	wikidata, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
	commons, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	if wikidata.baseURL != "https://www.wikidata.org" || wikidata.musicBrainzBaseURL != "https://musicbrainz.org" ||
		commons.baseURL != "https://commons.wikimedia.org" || commons.wikidataBaseURL != "https://www.wikidata.org" || commons.musicBrainzBaseURL != "https://musicbrainz.org" {
		t.Fatalf("production bases=%q %q %q %q %q", wikidata.baseURL, wikidata.musicBrainzBaseURL, commons.baseURL, commons.wikidataBaseURL, commons.musicBrainzBaseURL)
	}
}

// Wikidata preserves rate-limit retry guidance from MusicBrainz and Wikidata requests.
func TestWikidataProviderPreservesRetryAfter(t *testing.T) {
	for _, stage := range []string{"MusicBrainz", "Wikidata"} {
		t.Run(stage, func(t *testing.T) {
			limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer limited.Close()
			relationServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			}))
			defer relationServer.Close()
			provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
			provider.baseURL = relationServer.URL
			provider.musicBrainzBaseURL = relationServer.URL
			if stage == "MusicBrainz" {
				provider.musicBrainzBaseURL = limited.URL
			} else {
				provider.baseURL = limited.URL
			}
			_, err := provider.ArtistProfile(context.Background(), wikidataTestRequest(), NewHTTPClient(0, 0, true, nil))
			providerErr := requireMediaWikiError(t, err, ErrorRateLimited)
			if providerErr.RetryAfter != 7*time.Second {
				t.Fatalf("retry after=%v", providerErr.RetryAfter)
			}
		})
	}
}

func wikidataTestRequest() Request {
	req := testRequest()
	req.Identity.ArtistMBID = wikidataTestMBID
	return req
}

func writeMusicBrainzWikidataRelation(t *testing.T, w http.ResponseWriter, mbid, qid string) {
	t.Helper()
	writeMediaWikiFixture(t, w, map[string]any{
		"id": mbid,
		"relations": []any{map[string]any{
			"type": "wikidata",
			"url":  map[string]any{"resource": "https://www.wikidata.org/wiki/" + qid},
		}},
	})
}

func writeMediaWikiFixture(t *testing.T, w http.ResponseWriter, value any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		t.Errorf("encode fixture: %v", err)
	}
}

func requireMediaWikiError(t *testing.T, err error, kind ErrorKind) *ProviderError {
	t.Helper()
	providerErr := ErrorAs(err)
	if providerErr == nil || providerErr.Kind != kind {
		t.Fatalf("err=%v, want %s", err, kind)
	}
	return providerErr
}

func TestWikidataProviderRequirements(t *testing.T) {
	provider, _ := NewWikidataProvider("musme/1.0 (test@example.invalid)")
	if provider.Info().Name != "Wikidata" || !reflect.DeepEqual(provider.Info().Requirements, []Requirement{NeedArtistMBID}) {
		t.Fatalf("info=%+v", provider.Info())
	}
}
