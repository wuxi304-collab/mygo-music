package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A credit is an exact name or an exact alias; two namesakes stay separate.
func TestExactArtistMatchesUsesNameAndAlias(t *testing.T) {
	candidates := []mbArtist{
		{ID: "one", Name: "鄧麗君", Aliases: []mbAlias{{Name: "邓丽君"}}},
		{ID: "two", Name: "Teresa Teng"},
		{ID: "three", Name: "邓丽君", Score: 72},
	}
	got := exactArtistMatches("邓丽君", candidates)
	if len(got) != 2 || got[0].ID != "one" || got[1].ID != "three" {
		t.Fatalf("matched %v, want the alias and the exact namesake", got)
	}
	if got := exactArtistMatches("Nobody", candidates); len(got) != 0 {
		t.Fatalf("matched %v for a name no candidate carries", got)
	}
}

// The same letters in another case are a different stage name when an exact
// case match exists; only a sole case-insensitive match may be used.
func TestExactArtistMatchesKeepsCaseFirst(t *testing.T) {
	candidates := []mbArtist{{ID: "right", Name: "AViVA"}, {ID: "other", Name: "Aviva"}}
	got := exactArtistMatches("AViVA", candidates)
	if len(got) != 1 || got[0].ID != "right" {
		t.Fatalf("matched %v, want only the case-exact name", got)
	}
	if got := exactArtistMatches("aviva", []mbArtist{{ID: "only", Name: "Aviva"}}); len(got) != 1 || got[0].ID != "only" {
		t.Fatalf("matched %v for a sole case-insensitive candidate", got)
	}
}

// The app's separator list is the one used here; a comma stays inside a band
// name and an ampersand does not split a credit.
func TestSplitArtistCreditUsesAppSeparators(t *testing.T) {
	for _, credit := range []string{"A / B", "A; B", "A、B", "A feat. B", "A ft. B"} {
		if got := splitArtistCredit(credit); len(got) != 2 {
			t.Errorf("%q split into %v", credit, got)
		}
	}
	for _, credit := range []string{"Earth, Wind & Fire", "ZxKAI&SLXUGHTER", "邓丽君, 王菲"} {
		if got := splitArtistCredit(credit); len(got) != 1 {
			t.Errorf("%q split into %v", credit, got)
		}
	}
}

// Wikidata facts are read only when stated; a missing claim leaves the field
// empty rather than guessing.
func TestWikidataProfileReadsOnlyStatedFacts(t *testing.T) {
	var entity wikidataEntity
	raw := `{
		"id": "Q1",
		"labels": {"zh": {"language": "zh", "value": "邓丽君"}},
		"descriptions": {"en": {"language": "en", "value": "Taiwanese singer"}},
		"claims": {
			"P569": [{"mainsnak": {"snaktype": "value", "datavalue": {"type": "time", "value": {"time": "+1953-01-29T00:00:00Z"}}}}],
			"P27": [{"mainsnak": {"snaktype": "value", "datavalue": {"type": "wikibase-entityid", "value": {"id": "Q865"}}}}]
		}
	}`
	if err := json.Unmarshal([]byte(raw), &entity); err != nil {
		t.Fatal(err)
	}
	if got := wikidataBirthDate(entity); got != "1953-01-29" {
		t.Fatalf("birth date %q", got)
	}
	if got := wikidataCountryIDs(entity); len(got) != 1 || got[0] != "Q865" {
		t.Fatalf("country ids %v", got)
	}
	if got := localizedWikidataText(entity.Descriptions, "zh", "en"); got != "Taiwanese singer" {
		t.Fatalf("description %q", got)
	}

	var empty wikidataEntity
	if got := wikidataBirthDate(empty); got != "" {
		t.Fatalf("empty entity produced a birth date %q", got)
	}
	if got := wikidataCountryIDs(empty); len(got) != 0 {
		t.Fatalf("empty entity produced countries %v", got)
	}
}

// The file the app reads keeps exactly the agreed field names and writes an
// empty string for a fact that was not found.
func TestArtistProfilesFileKeepsContractFields(t *testing.T) {
	raw, err := json.Marshal(artistProfilesFile{Version: 1, Profiles: []artistProfile{{Name: "Westlife"}}})
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, field := range []string{`"version":1`, `"profiles"`, `"name":"Westlife"`, `"ambiguous":false`, `"biography":""`, `"born":""`, `"country":""`, `"sourceUrl":""`, `"fetchedAt":""`} {
		if !strings.Contains(text, field) {
			t.Errorf("profile JSON is missing %s: %s", field, text)
		}
	}
}

// A partial run is not a replacement for the whole library: artists it did not
// visit, and lookups that failed or stayed incomplete, keep their saved facts.
func TestMergeArtistProfilesKeepsUncheckedAndFailedArtists(t *testing.T) {
	oldA := artistProfile{
		Name: "A", Biography: "old biography", Born: "1990-01-01", Country: "CN",
		SourceURL: "https://www.wikidata.org/wiki/Q1", FetchedAt: "2026-12-01T00:00:00Z",
	}
	oldB := artistProfile{
		Name: "B", Biography: "B biography", Born: "1980-02-02", Country: "GB",
		SourceURL: "https://www.wikidata.org/wiki/Q2", FetchedAt: "2026-12-01T00:00:00Z",
	}
	failed := artistLookup{
		Profile: artistProfile{Name: "A", FetchedAt: "2026-12-02T00:00:00Z"},
		Audit:   artistAudit{Name: "A", Status: "missing", Reason: "TLS handshake timeout"},
	}
	ambiguous := artistLookup{
		Profile: artistProfile{Name: "B", Ambiguous: true, FetchedAt: "2026-12-02T00:00:00Z"},
		Audit:   artistAudit{Name: "B", Status: "ambiguous"},
	}
	freshC := artistLookup{
		Profile: artistProfile{Name: "C", SourceURL: "https://www.wikidata.org/wiki/Q3"},
		Audit:   artistAudit{Name: "C", Status: "partial"},
	}

	got, kept := mergeArtistProfiles([]artistProfile{oldA, oldB}, []artistLookup{failed, ambiguous, freshC})
	if kept != 2 {
		t.Fatalf("kept %d old profiles, want 2", kept)
	}
	byName := map[string]artistProfile{}
	for _, profile := range got {
		byName[profile.Name] = profile
	}
	if !reflect.DeepEqual(byName["A"], oldA) {
		t.Fatalf("failed lookup changed A:\n got %#v\nwant %#v", byName["A"], oldA)
	}
	if !reflect.DeepEqual(byName["B"], oldB) {
		t.Fatalf("ambiguous lookup changed B:\n got %#v\nwant %#v", byName["B"], oldB)
	}
	if _, ok := byName["C"]; !ok {
		t.Fatal("a new artist from this run was not added")
	}
}

// A complete answer replaces the old facts as one sourced snapshot; a partial
// answer cannot mix its fields into that snapshot or move its source link.
func TestMergeArtistProfilesUpdatesOnlyCompleteAnswer(t *testing.T) {
	old := artistProfile{
		Name: "A", Biography: "old biography", Born: "1990-01-01", Country: "CN",
		SourceURL: "https://www.wikidata.org/wiki/Q1", FetchedAt: "2026-12-01T00:00:00Z",
	}
	partial := artistLookup{
		Profile: artistProfile{
			Name: "A", Biography: "new biography",
			SourceURL: "https://www.wikidata.org/wiki/Q9", FetchedAt: "2026-12-02T00:00:00Z",
		},
		Audit: artistAudit{Name: "A", Status: "resolved"},
	}
	got, kept := mergeArtistProfiles([]artistProfile{old}, []artistLookup{partial})
	if kept != 1 || !reflect.DeepEqual(got[0], old) {
		t.Fatalf("partial answer changed old profile: kept=%d got=%#v", kept, got)
	}

	complete := artistLookup{
		Profile: artistProfile{
			Name: "A", Biography: "new biography", Born: "1991-03-04", Country: "SG",
			SourceURL: "https://www.wikidata.org/wiki/Q9", FetchedAt: "2026-12-03T00:00:00Z",
		},
		Audit: artistAudit{Name: "A", Status: "resolved"},
	}
	got, kept = mergeArtistProfiles([]artistProfile{old}, []artistLookup{complete})
	if kept != 0 || len(got) != 1 {
		t.Fatalf("got %d profiles and kept %d, want one refreshed profile", len(got), kept)
	}
	if !reflect.DeepEqual(got[0], complete.Profile) {
		t.Fatalf("merged profile:\n got %#v\nwant %#v", got[0], complete.Profile)
	}
}

// A truncated run through the real fillArtists entry point leaves the file
// byte-for-byte intact when none of its lookups can refresh the old profiles.
func TestFillArtistsPartialRunDoesNotRewriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artist-profiles.json")
	original := []byte(`{
  "version": 1,
  "profiles": [
    {"name":"Old Artist","ambiguous":false,"biography":"keep me","born":"1970-01-01","country":"US","sourceUrl":"https://www.wikidata.org/wiki/Q1","fetchedAt":"2026-12-01T00:00:00Z"}
  ]
}
`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	r := &runner{}
	summary, err := r.fillArtists(nil, path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(summary, "kept 1 from earlier") {
		t.Fatalf("summary %q does not report the retained profile", summary)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatalf("a run with no artists rewrote the saved file:\n%s", after)
	}
}

// Corrupt or future state is not treated as an empty starting point, because
// doing so would let a successful-looking run destroy the only copy.
func TestReadArtistProfilesRefusesUnsafeExistingFile(t *testing.T) {
	for name, contents := range map[string]string{
		"corrupt": `{"version":1,"profiles":[`,
		"future":  `{"version":2,"profiles":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "artist-profiles.json")
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readArtistProfiles(path); err == nil {
				t.Fatal("accepted an unsafe existing profile file")
			}
		})
	}
	none, err := readArtistProfiles(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil || len(none) != 0 {
		t.Fatalf("a missing file should mean no old profiles, got %v, %v", none, err)
	}
}
