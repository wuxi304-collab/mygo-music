package enrichment

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	commonsTestFile     = "Artist & band #1 (live).jpg"
	commonsTestImageURL = "https://upload.wikimedia.org/wikipedia/commons/a/ab/Artist_%26_band_%231_%28live%29.jpg"
	commonsTestThumbURL = "https://upload.wikimedia.org/wikipedia/commons/thumb/a/ab/Artist_%26_band_%231_%28live%29.jpg/1200px-Artist_%26_band_%231_%28live%29.jpg"
	commonsTestPageURL  = "https://commons.wikimedia.org/wiki/File:Artist_%26_band_%231_%28live%29.jpg"
)

// Commons resolves the exact MBID to Wikidata and returns only that entity's licensed P18 image.
func TestCommonsProviderResolvesP18AndReturnsImage(t *testing.T) {
	const userAgent = "musme/1.2.3 (enrichment@example.invalid)"
	musicBrainzCalls := 0
	wikidataCalls := 0
	wikidataServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("User-Agent") != userAgent {
			t.Errorf("provider request=%s %s UA=%q", r.Method, r.URL.String(), r.Header.Get("User-Agent"))
		}
		query := r.URL.Query()
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			musicBrainzCalls++
			if query.Get("inc") != "url-rels" || query.Get("fmt") != "json" {
				t.Errorf("MusicBrainz query=%v", query)
			}
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		wikidataCalls++
		if r.URL.Path != "/w/api.php" || query.Get("action") != "wbgetentities" || query.Get("ids") != wikidataTestQID || query.Get("props") != "claims|labels" || query.Get("languages") != "en|zh" || query.Get("format") != "json" {
			t.Errorf("Wikidata request=%s query=%v", r.URL.String(), query)
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"entities": map[string]any{
				wikidataTestQID: map[string]any{
					"id": wikidataTestQID, "type": "item",
					"labels": map[string]any{
						"en": map[string]any{"language": "en", "value": "Artist"},
					},
					"claims": map[string]any{
						"P18": []any{map[string]any{"mainsnak": map[string]any{
							"snaktype": "value", "property": "P18",
							"datavalue": map[string]any{"type": "string", "value": commonsTestFile},
						}}},
					},
				},
			},
		})
	}))
	defer wikidataServer.Close()
	commonsCalls := 0
	commonsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		commonsCalls++
		if r.Method != http.MethodGet || r.URL.Path != "/w/api.php" || r.Header.Get("User-Agent") != userAgent {
			t.Errorf("Commons request=%s %s UA=%q", r.Method, r.URL.String(), r.Header.Get("User-Agent"))
		}
		query := r.URL.Query()
		if query.Get("action") != "query" || query.Get("titles") != "File:"+commonsTestFile || query.Get("prop") != "imageinfo" || query.Get("iiprop") != "url|extmetadata|size" || query.Get("iiurlwidth") != "1200" || query.Get("format") != "json" {
			t.Errorf("Commons query=%v", query)
		}
		for _, encoded := range []string{"%26", "%23", "%28", "%29", "%7C"} {
			if !strings.Contains(r.URL.RawQuery, encoded) {
				t.Errorf("missing %s in encoded query %s", encoded, r.URL.RawQuery)
			}
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"query": map[string]any{
				"pages": map[string]any{
					"7": map[string]any{
						"title": "File:" + commonsTestFile,
						"imageinfo": []any{map[string]any{
							"url": commonsTestImageURL, "thumburl": commonsTestThumbURL,
							"mime": "image/jpeg", "width": 2400, "height": 1600,
							"descriptionurl": commonsTestPageURL,
							"extmetadata": map[string]any{
								"Artist":           map[string]any{"value": `<a href="https://example.invalid/author">Jane Doe</a>`},
								"LicenseShortName": map[string]any{"value": `<a href="https://example.invalid/license">CC BY-SA 4.0</a>`},
							},
						}},
					},
				},
			},
		})
	}))
	defer commonsServer.Close()
	provider, err := NewCommonsProvider(userAgent)
	if err != nil {
		t.Fatal(err)
	}
	provider.wikidataBaseURL = wikidataServer.URL
	provider.musicBrainzBaseURL = wikidataServer.URL
	provider.baseURL = commonsServer.URL
	req := wikidataTestRequest()
	answer, err := provider.ArtistImage(context.Background(), req, NewHTTPClient(0, 0, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if musicBrainzCalls != 1 || wikidataCalls != 1 || commonsCalls != 1 {
		t.Fatalf("calls MusicBrainz=%d Wikidata=%d Commons=%d", musicBrainzCalls, wikidataCalls, commonsCalls)
	}
	if answer.Data.URL != commonsTestImageURL || answer.Data.ThumbnailURL != commonsTestThumbURL || answer.Data.Width != 2400 || answer.Data.Height != 1600 || answer.Data.Type != "artist" || answer.Data.MIMEType != "image/jpeg" {
		t.Fatalf("image=%+v", answer.Data)
	}
	if answer.Data.Author != "Jane Doe" || answer.Data.License != "CC BY-SA 4.0" || answer.Data.SourcePage != commonsTestPageURL {
		t.Fatalf("attribution=%+v", answer.Data)
	}
	if answer.Candidate.ArtistMBID != wikidataTestMBID || answer.Candidate.Artist != req.Artist || !answer.AnswersRequest {
		t.Fatalf("candidate=%+v answers=%v", answer.Candidate, answer.AnswersRequest)
	}
	if answer.Provenance.Provider != "Wikimedia Commons" || answer.Provenance.SourceURL != commonsTestPageURL {
		t.Fatalf("provenance=%+v", answer.Provenance)
	}
	if match := MatchCandidate(ArtistImageKind, req, answer.Candidate); match.Decision != AutoApply {
		t.Fatalf("matching name was not auto-applied: %+v", match)
	}
	req.Artist = "A different artist"
	if match := MatchCandidate(ArtistImageKind, req, answer.Candidate); match.Decision != Review {
		t.Fatalf("exact MBID bypassed required name matching: %+v", match)
	}
}

// Commons keeps an image for review when Wikidata supplies no remote artist label.
func TestCommonsProviderDoesNotInventArtistName(t *testing.T) {
	wikidataServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"entities": map[string]any{
				wikidataTestQID: map[string]any{
					"id": wikidataTestQID, "type": "item",
					"claims": map[string]any{
						"P18": []any{map[string]any{"mainsnak": map[string]any{
							"snaktype": "value", "property": "P18",
							"datavalue": map[string]any{"type": "string", "value": commonsTestFile},
						}}},
					},
				},
			},
		})
	}))
	defer wikidataServer.Close()
	commonsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeMediaWikiFixture(t, w, map[string]any{
			"query": map[string]any{"pages": map[string]any{"7": map[string]any{
				"title": "File:" + commonsTestFile,
				"imageinfo": []any{map[string]any{
					"url": commonsTestImageURL, "thumburl": commonsTestThumbURL,
					"mime": "image/jpeg", "width": 2400, "height": 1600,
					"descriptionurl": commonsTestPageURL,
					"extmetadata": map[string]any{
						"Artist":           map[string]any{"value": "Jane Doe"},
						"LicenseShortName": map[string]any{"value": "CC BY-SA 4.0"},
					},
				}},
			}}},
		})
	}))
	defer commonsServer.Close()
	provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	provider.wikidataBaseURL = wikidataServer.URL
	provider.musicBrainzBaseURL = wikidataServer.URL
	provider.baseURL = commonsServer.URL
	req := wikidataTestRequest()
	answer, err := provider.ArtistImage(context.Background(), req, NewHTTPClient(0, 0, true, nil))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Candidate.Artist != "" {
		t.Fatalf("invented remote artist=%q", answer.Candidate.Artist)
	}
	if match := MatchCandidate(ArtistImageKind, req, answer.Candidate); match.Decision != Review {
		t.Fatalf("match=%+v", match)
	}
}

// Commons stops at a missing Wikidata relation without entity or title searches.
func TestCommonsProviderMissingWikidataRelationIsNotFound(t *testing.T) {
	musicBrainzCalls := 0
	otherCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			musicBrainzCalls++
			writeMediaWikiFixture(t, w, map[string]any{"id": wikidataTestMBID, "relations": []any{}})
			return
		}
		otherCalls++
		http.Error(w, "unexpected search", http.StatusBadRequest)
	}))
	defer server.Close()
	provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	provider.wikidataBaseURL = server.URL
	provider.musicBrainzBaseURL = server.URL
	provider.baseURL = server.URL
	_, err := provider.ArtistImage(context.Background(), wikidataTestRequest(), server.Client())
	requireMediaWikiError(t, err, ErrorNotFound)
	if musicBrainzCalls != 1 || otherCalls != 0 {
		t.Fatalf("calls MusicBrainz=%d other=%d", musicBrainzCalls, otherCalls)
	}
}

// Commons reports no P18 as not found without attempting a title search.
func TestCommonsProviderMissingP18IsNotFound(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		if r.URL.Query().Get("action") != "wbgetentities" || r.URL.Query().Get("ids") != wikidataTestQID {
			t.Errorf("unexpected Commons search query=%v", r.URL.Query())
		}
		writeMediaWikiFixture(t, w, map[string]any{
			"entities": map[string]any{
				wikidataTestQID: map[string]any{"id": wikidataTestQID, "type": "item", "claims": map[string]any{}},
			},
		})
	}))
	defer server.Close()
	provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	provider.wikidataBaseURL = server.URL
	provider.musicBrainzBaseURL = server.URL
	provider.baseURL = server.URL
	_, err := provider.ArtistImage(context.Background(), wikidataTestRequest(), server.Client())
	requireMediaWikiError(t, err, ErrorNotFound)
	if calls != 2 {
		t.Fatalf("calls=%d", calls)
	}
}

// Commons rejects malformed P18 values and malformed or incomplete image responses.
func TestCommonsProviderRejectsInvalidResponses(t *testing.T) {
	badP18 := `{"entities":{"` + wikidataTestQID + `":{"id":"` + wikidataTestQID + `","type":"item","claims":{"P18":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"string","value":42}}}]}}}}`
	wikidataServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		w.Write([]byte(badP18))
	}))
	provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	provider.wikidataBaseURL = wikidataServer.URL
	provider.musicBrainzBaseURL = wikidataServer.URL
	_, err := provider.ArtistImage(context.Background(), wikidataTestRequest(), wikidataServer.Client())
	wikidataServer.Close()
	requireMediaWikiError(t, err, ErrorInvalid)

	validP18 := fmt.Sprintf(`{"entities":{"%s":{"id":"%s","type":"item","claims":{"P18":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"string","value":%q}}}]}}}}`, wikidataTestQID, wikidataTestQID, commonsTestFile)
	wikidataServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
			writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
			return
		}
		w.Write([]byte(validP18))
	}))
	defer wikidataServer.Close()
	provider.wikidataBaseURL = wikidataServer.URL
	provider.musicBrainzBaseURL = wikidataServer.URL
	responses := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{"query":`},
		{name: "missing page", body: `{}`},
		{name: "no image info", body: `{"query":{"pages":{"7":{"title":"File:` + commonsTestFile + `","imageinfo":[]}}}}`},
		{name: "wrong file", body: `{"query":{"pages":{"7":{"title":"File:Other.jpg","imageinfo":[{` + commonsRequiredImageFields() + commonsImageAttribution() + `}]}}}}`},
		{name: "missing image URL", body: `{"query":{"pages":{"7":{"title":"File:` + commonsTestFile + `","imageinfo":[{"thumburl":"https://example.invalid/thumb.jpg","width":2400,"height":1600,"descriptionurl":"https://example.invalid/page","extmetadata":{"Artist":{"value":"Jane Doe"},"LicenseShortName":{"value":"CC BY-SA 4.0"}}}]}}}}`},
		{name: "missing attribution", body: `{"query":{"pages":{"7":{"title":"File:` + commonsTestFile + `","imageinfo":[{` + commonsRequiredImageFields() + `,"width":2400}]}}}}`},
		{name: "invalid dimensions", body: `{"query":{"pages":{"7":{"title":"File:` + commonsTestFile + `","imageinfo":[{` + commonsRequiredImageFields() + `,"width":0,` + strings.TrimPrefix(commonsImageAttribution(), ",") + `}]}}}}`},
	}
	for _, test := range responses {
		t.Run(test.name, func(t *testing.T) {
			commonsServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(test.body))
			}))
			defer commonsServer.Close()
			provider.baseURL = commonsServer.URL
			_, err := provider.ArtistImage(context.Background(), wikidataTestRequest(), NewHTTPClient(0, 0, true, nil))
			requireMediaWikiError(t, err, ErrorInvalid)
		})
	}
}

// Commons preserves rate-limit guidance from MusicBrainz, Wikidata, and image requests.
func TestCommonsProviderPreservesRetryAfter(t *testing.T) {
	for _, stage := range []string{"MusicBrainz", "Wikidata", "Commons"} {
		t.Run(stage, func(t *testing.T) {
			limited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "9")
				w.WriteHeader(http.StatusTooManyRequests)
			}))
			defer limited.Close()
			wikidataServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/ws/2/artist/"+wikidataTestMBID {
					writeMusicBrainzWikidataRelation(t, w, wikidataTestMBID, wikidataTestQID)
					return
				}
				fmt.Fprintf(w, `{"entities":{"%s":{"id":"%s","type":"item","claims":{"P18":[{"mainsnak":{"snaktype":"value","datavalue":{"type":"string","value":%q}}}]}}}}`, wikidataTestQID, wikidataTestQID, commonsTestFile)
			}))
			defer wikidataServer.Close()
			provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
			provider.wikidataBaseURL = wikidataServer.URL
			provider.musicBrainzBaseURL = wikidataServer.URL
			provider.baseURL = limited.URL
			switch stage {
			case "MusicBrainz":
				provider.musicBrainzBaseURL = limited.URL
			case "Wikidata":
				provider.wikidataBaseURL = limited.URL
			}
			_, err := provider.ArtistImage(context.Background(), wikidataTestRequest(), NewHTTPClient(0, 0, true, nil))
			providerErr := requireMediaWikiError(t, err, ErrorRateLimited)
			if providerErr.RetryAfter != 9*time.Second {
				t.Fatalf("retry after=%v", providerErr.RetryAfter)
			}
		})
	}
}

// Commons requires a valid exact MBID and never falls back to the artist title.
func TestCommonsProviderRequiresArtistMBID(t *testing.T) {
	provider, _ := NewCommonsProvider("musme/1.0 (test@example.invalid)")
	for _, mbid := range []string{"", "not-a-uuid"} {
		req := wikidataTestRequest()
		req.Identity.ArtistMBID = mbid
		_, err := provider.ArtistImage(context.Background(), req, nil)
		requireMediaWikiError(t, err, ErrorInvalid)
	}
	if provider.Info().Name != "Wikimedia Commons" || !reflect.DeepEqual(provider.Info().Requirements, []Requirement{NeedArtistMBID}) {
		t.Fatalf("info=%+v", provider.Info())
	}
}

func commonsRequiredImageFields() string {
	return `"url":"https://example.invalid/image.jpg","thumburl":"https://example.invalid/thumb.jpg","height":1600,"descriptionurl":"https://example.invalid/page"`
}

func commonsImageAttribution() string {
	return `,"extmetadata":{"Artist":{"value":"Jane Doe"},"LicenseShortName":{"value":"CC BY-SA 4.0"}}`
}
