package main

// Artist profiles come from two sources: MusicBrainz names the artist, and
// Wikidata supplies the one-line description, birth date and country. A name
// is accepted only when MusicBrainz returns exactly one artist whose name or
// alias is the same string; two candidates are reported as ambiguous and are
// never guessed. Facts that neither source states stay empty.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const artistProfilesVersion = 1

var (
	artistCreditSplit   = regexp.MustCompile(`(?i) / |;|、| feat\. | ft\. `)
	wikidataQIDPattern  = regexp.MustCompile(`^Q[1-9][0-9]*$`)
	wikidataTimePattern = regexp.MustCompile(`^([+-]?[0-9]{4,}-[0-9]{2}-[0-9]{2})T`)
)

// artistProfilesFile is what the app reads. These field names are the
// contract; a fact that was not found is an empty string, never a guess.
type artistProfilesFile struct {
	Version  int             `json:"version"`
	Profiles []artistProfile `json:"profiles"`
}

type artistProfile struct {
	Name      string `json:"name"`
	Ambiguous bool   `json:"ambiguous"`
	Biography string `json:"biography"`
	Born      string `json:"born"`
	Country   string `json:"country"`
	SourceURL string `json:"sourceUrl"`
	FetchedAt string `json:"fetchedAt"`
}

// artistAudit keeps what the app does not read but a person may want to
// check: every candidate behind an ambiguous name, both source links, and
// which facts were missing.
type artistAudit struct {
	Name           string            `json:"name"`
	Status         string            `json:"status"` // resolved, partial, ambiguous, missing
	Reason         string            `json:"reason,omitempty"`
	Candidates     []artistCandidate `json:"candidates,omitempty"`
	MusicBrainzURL string            `json:"musicbrainzUrl,omitempty"`
	WikidataURL    string            `json:"wikidataUrl,omitempty"`
	Missing        []string          `json:"missing,omitempty"`
}

type artistCandidate struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Score          int    `json:"score"`
	Type           string `json:"type,omitempty"`
	Country        string `json:"country,omitempty"`
	Disambiguation string `json:"disambiguation,omitempty"`
}

type artistLookup struct {
	Profile artistProfile
	Audit   artistAudit
}

type artistFetcher struct {
	run     *runner
	cache   map[string]*artistLookup
	order   []string
	results []artistLookup
}

// fillArtists resolves every credited artist once and merges the answers into
// the existing profile file. Artists outside this run, and lookups that failed
// or stayed ambiguous, keep their earlier profiles: a partial run must never
// look like a complete replacement of the listener's saved data. It never
// changes a music file.
func (r *runner) fillArtists(tracks []indexTrack, path string, apply bool) (string, error) {
	existing, err := readArtistProfiles(path)
	if err != nil {
		return "", err
	}
	f := &artistFetcher{run: r, cache: map[string]*artistLookup{}}
	seen := map[string]bool{}
	for _, t := range tracks {
		for _, name := range splitArtistCredit(t.Artist) {
			key := normText(name)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			f.lookup(name)
		}
	}

	r.manifest.Artists = f.audits()
	merged, kept := mergeArtistProfiles(existing, f.results)
	unchanged := len(existing) > 0 && len(merged) == len(existing) && kept == len(existing)
	file := artistProfilesFile{Version: artistProfilesVersion, Profiles: merged}
	if apply && unchanged {
		fmt.Printf("artist profiles unchanged: %s\n", path)
	} else if apply {
		if err := writeJSONAtomic(path, file); err != nil {
			return "", fmt.Errorf("write artist profiles %s: %w", path, err)
		}
		fmt.Printf("artist profiles written: %s\n", path)
	} else if !unchanged {
		fmt.Printf("artist profiles would be written: %s (%d)\n", path, len(merged))
	} else {
		fmt.Printf("artist profiles would stay unchanged: %s\n", path)
	}

	var resolved, partial, ambiguous, missing int
	for _, profile := range merged {
		switch {
		case profile.Ambiguous:
			ambiguous++
		case profile.SourceURL == "":
			missing++
		case profile.Biography == "" || profile.Country == "" || profile.Born == "":
			partial++
		default:
			resolved++
		}
	}
	summary := fmt.Sprintf("artists: %d profiles · resolved %d · partial %d · ambiguous %d · missing %d",
		len(merged), resolved, partial, ambiguous, missing)
	if kept > 0 {
		summary += fmt.Sprintf(" · kept %d from earlier", kept)
	}
	return summary, nil
}

// readArtistProfiles loads the last complete file. A missing file is the only
// safe empty starting point; an unreadable or unsupported file is an error
// because replacing it with this run's partial list could destroy facts.
func readArtistProfiles(path string) ([]artistProfile, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read existing artist profiles %s: %w", path, err)
	}
	var file artistProfilesFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("existing artist profiles %s are unreadable; refusing to replace them: %w", path, err)
	}
	if file.Version != artistProfilesVersion {
		return nil, fmt.Errorf("existing artist profiles %s have unsupported version %d; refusing to replace them", path, file.Version)
	}
	return file.Profiles, nil
}

// mergeArtistProfiles starts from every saved profile and only lets a usable
// answer update the artist it names. kept counts old profiles that were not
// successfully refreshed, including artists absent from this run.
func mergeArtistProfiles(existing []artistProfile, current []artistLookup) (merged []artistProfile, kept int) {
	merged = append([]artistProfile(nil), existing...)
	index := make(map[string]int, len(merged))
	for i, profile := range merged {
		key := normText(profile.Name)
		if key == "" {
			continue
		}
		if _, exists := index[key]; !exists {
			index[key] = i
		}
	}
	refreshed := make(map[string]bool)
	for _, result := range current {
		fresh := result.Profile
		key := normText(fresh.Name)
		if key == "" {
			continue
		}
		i, ok := index[key]
		if !ok {
			index[key] = len(merged)
			merged = append(merged, fresh)
			continue
		}
		// A failed, missing, ambiguous or incomplete answer has no authority
		// to change an old profile. In particular, do not mix facts from a
		// partial Wikidata answer into a profile whose single sourceUrl still
		// points at an earlier answer.
		if result.Audit.Status != "resolved" || fresh.Ambiguous || fresh.SourceURL == "" ||
			fresh.Biography == "" || fresh.Born == "" || fresh.Country == "" {
			continue
		}
		merged[i] = fresh
		refreshed[key] = true
	}
	for _, profile := range existing {
		if key := normText(profile.Name); key != "" && !refreshed[key] {
			kept++
		}
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].Name < merged[j].Name })
	return merged, kept
}

func (f *artistFetcher) lookup(name string) {
	key := normText(name)
	if _, ok := f.cache[key]; ok {
		return
	}
	found := f.resolve(name)
	f.cache[key] = found
	f.order = append(f.order, name)
	f.results = append(f.results, *found)
}

func (f *artistFetcher) audits() []artistAudit {
	out := make([]artistAudit, 0, len(f.order))
	for _, name := range f.order {
		if lookup := f.cache[normText(name)]; lookup != nil {
			out = append(out, lookup.Audit)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (f *artistFetcher) resolve(name string) *artistLookup {
	stamp := nowStamp()
	missingAudit := artistAudit{Name: name, Status: "missing"}
	candidates, err := f.searchArtist(name)
	if err != nil {
		return &artistLookup{
			Profile: artistProfile{Name: name, FetchedAt: stamp},
			Audit:   artistAudit{Name: name, Status: "missing", Reason: "MusicBrainz lookup failed: " + err.Error()},
		}
	}
	matches := exactArtistMatches(name, candidates)
	if len(matches) == 0 {
		missingAudit.Reason = "MusicBrainz has no artist with this exact name or alias"
		return &artistLookup{Profile: artistProfile{Name: name, FetchedAt: stamp}, Audit: missingAudit}
	}
	if len(matches) > 1 {
		audit := artistAudit{Name: name, Status: "ambiguous", Reason: "more than one MusicBrainz artist has this exact name or alias"}
		for _, match := range matches {
			audit.Candidates = append(audit.Candidates, artistCandidate{
				ID: match.ID, Name: match.Name, Score: match.Score,
				Type: match.Type, Country: match.Country, Disambiguation: match.Disambiguation,
			})
		}
		return &artistLookup{Profile: artistProfile{Name: name, Ambiguous: true, FetchedAt: stamp}, Audit: audit}
	}
	return f.profileFor(name, matches[0])
}

func (f *artistFetcher) profileFor(name string, match mbArtist) *artistLookup {
	mb := match
	detail, detailErr := f.artistDetail(match.ID)
	if detailErr == nil {
		mb = detail
	}
	mbStamp := nowStamp()
	audit := artistAudit{
		Name:           name,
		Status:         "partial",
		MusicBrainzURL: artistPage(mb.ID),
		Missing:        []string{},
	}
	profile := artistProfile{Name: name, FetchedAt: mbStamp, SourceURL: artistPage(mb.ID)}
	if mb.LifeSpan.Begin != "" {
		profile.Born = mb.LifeSpan.Begin
	}
	if mb.Country != "" {
		profile.Country = mb.Country
	}

	qid := ""
	if detailErr != nil {
		audit.Reason = "MusicBrainz artist detail failed: " + detailErr.Error()
	} else {
		qid = wikidataRelation(detail)
	}
	if qid == "" {
		if audit.Reason == "" {
			audit.Reason = "MusicBrainz artist has no Wikidata relation"
		}
		audit.Missing = append(audit.Missing, "wikidata relation")
		return &artistLookup{Profile: profile, Audit: audit}
	}

	audit.WikidataURL = wikidataPage(qid)
	entity, entityErr := f.wikidataEntity(qid)
	wdStamp := nowStamp()
	if entityErr != nil {
		audit.Reason = "Wikidata lookup failed: " + entityErr.Error()
		audit.Missing = append(audit.Missing, "wikidata entity")
		return &artistLookup{Profile: profile, Audit: audit}
	}
	description := localizedWikidataText(entity.Descriptions, "zh", "en")
	wdBorn := wikidataBirthDate(entity)
	wdCountry := ""
	if ids := wikidataCountryIDs(entity); len(ids) > 0 {
		wdCountry = f.countryLabel(ids)
	}
	if description != "" {
		profile.Biography = description
	}
	if wdBorn != "" {
		profile.Born = wdBorn
	}
	if wdCountry != "" {
		profile.Country = wdCountry
	}
	if description != "" || wdBorn != "" || wdCountry != "" {
		profile.SourceURL = wikidataPage(qid)
		profile.FetchedAt = wdStamp
		audit.Status = "resolved"
	} else {
		audit.Reason = "Wikidata states no description, birth date or country"
	}
	if profile.Biography == "" {
		audit.Missing = append(audit.Missing, "biography")
	}
	if profile.Born == "" {
		audit.Missing = append(audit.Missing, "birth date")
	}
	if profile.Country == "" {
		audit.Missing = append(audit.Missing, "country")
	}
	return &artistLookup{Profile: profile, Audit: audit}
}

// --- MusicBrainz ----------------------------------------------------------

type mbArtist struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	SortName       string       `json:"sort-name"`
	Type           string       `json:"type"`
	Country        string       `json:"country"`
	Disambiguation string       `json:"disambiguation"`
	Score          int          `json:"score"`
	Aliases        []mbAlias    `json:"aliases"`
	LifeSpan       mbLifeSpan   `json:"life-span"`
	Relations      []mbRelation `json:"relations"`
}

type mbAlias struct {
	Name string `json:"name"`
}

type mbLifeSpan struct {
	Begin string `json:"begin"`
	End   string `json:"end"`
}

type mbRelation struct {
	Type string `json:"type"`
	URL  *struct {
		Resource string `json:"resource"`
	} `json:"url"`
}

func (f *artistFetcher) searchArtist(name string) ([]mbArtist, error) {
	// A quoted phrase is precise but heavier; a single token is asked as a
	// bare term first. Either form still has to return an exact name or
	// alias, and the other form is tried when the index shard is busy.
	var queries []string
	if strings.ContainsAny(name, " \t") {
		queries = []string{fmt.Sprintf(`artist:"%s"`, escapeLucene(name)), "artist:" + escapeLuceneBare(name)}
	} else {
		queries = []string{"artist:" + escapeLuceneBare(name), fmt.Sprintf(`artist:"%s"`, escapeLucene(name))}
	}
	var last error
	for _, query := range queries {
		artists, err := f.searchArtistQuery(query)
		if err == nil {
			return artists, nil
		}
		last = err
	}
	return nil, last
}

func (f *artistFetcher) searchArtistQuery(query string) ([]mbArtist, error) {
	time.Sleep(mbDelay)
	u := mbBase + "/ws/2/artist?fmt=json&limit=25&query=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(f.run.ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := f.run.getJSON(req)
	if err != nil {
		return nil, err
	}
	var response struct {
		Artists []mbArtist `json:"artists"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, errors.New("unreadable MusicBrainz artist answer")
	}
	return response.Artists, nil
}

func escapeLuceneBare(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`, `"`, `\"`, `+`, `\+`, `-`, `\-`, `!`, `\!`, `(`, `\(`, `)`, `\)`,
		`{`, `\{`, `}`, `\}`, `[`, `\[`, `]`, `\]`, `^`, `\^`, `~`, `\~`, `*`, `\*`,
		`?`, `\?`, `:`, `\:`, `/`, `\/`, `&`, `\&`, `|`, `\|`,
	)
	return replacer.Replace(s)
}

func (f *artistFetcher) artistDetail(id string) (mbArtist, error) {
	var out mbArtist
	time.Sleep(mbDelay)
	u := mbBase + "/ws/2/artist/" + url.PathEscape(id) + "?fmt=json&inc=url-rels+aliases"
	req, err := http.NewRequestWithContext(f.run.ctx, http.MethodGet, u, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := f.run.getJSON(req)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, errors.New("unreadable MusicBrainz artist answer")
	}
	if out.ID == "" || !strings.EqualFold(out.ID, id) {
		return out, errors.New("MusicBrainz returned a different artist")
	}
	return out, nil
}

// exactArtistMatches keeps only candidates whose name or alias is exactly
// the local credit. Case is kept first, so "AViVA" does not collect every
// "Aviva"; a case-insensitive match is used only when it is the sole answer.
// The caller reports two or more as ambiguous; it never picks one by score.
func exactArtistMatches(local string, candidates []mbArtist) []mbArtist {
	if exact := artistNameMatches(local, candidates, false); len(exact) > 0 {
		return exact
	}
	return artistNameMatches(local, candidates, true)
}

func artistNameMatches(local string, candidates []mbArtist, ignoreCase bool) []mbArtist {
	want := normName(local)
	if want == "" {
		return nil
	}
	if ignoreCase {
		want = strings.ToLower(want)
	}
	var out []mbArtist
	for _, candidate := range candidates {
		if artistNameEquals(want, candidate, ignoreCase) {
			out = append(out, candidate)
		}
	}
	return out
}

func artistNameEquals(want string, candidate mbArtist, ignoreCase bool) bool {
	same := func(value string) bool {
		got := normName(value)
		if ignoreCase {
			got = strings.ToLower(got)
		}
		return got == want
	}
	if same(candidate.Name) {
		return true
	}
	for _, alias := range candidate.Aliases {
		if same(alias.Name) {
			return true
		}
	}
	return false
}

func artistPage(id string) string {
	return mbBase + "/artist/" + url.PathEscape(id)
}

func wikidataRelation(artist mbArtist) string {
	qid := ""
	for _, relation := range artist.Relations {
		if relation.Type != "wikidata" || relation.URL == nil {
			continue
		}
		candidate, ok := wikidataQID(relation.URL.Resource)
		if !ok {
			continue
		}
		if qid != "" && qid != candidate {
			return ""
		}
		qid = candidate
	}
	return qid
}

func wikidataQID(raw string) (string, bool) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "www.wikidata.org" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	id, ok := strings.CutPrefix(parsed.Path, "/wiki/")
	if !ok || strings.Contains(id, "/") || !wikidataQIDPattern.MatchString(id) {
		return "", false
	}
	return id, true
}

// --- Wikidata -------------------------------------------------------------

type wikidataEntity struct {
	ID           string                     `json:"id"`
	Missing      json.RawMessage            `json:"missing"`
	Labels       map[string]wikidataText    `json:"labels"`
	Descriptions map[string]wikidataText    `json:"descriptions"`
	Claims       map[string][]wikidataClaim `json:"claims"`
}

type wikidataText struct {
	Language string `json:"language"`
	Value    string `json:"value"`
}

type wikidataClaim struct {
	Mainsnak struct {
		Snaktype  string `json:"snaktype"`
		Datavalue *struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"datavalue"`
	} `json:"mainsnak"`
}

func (f *artistFetcher) wikidataEntity(id string) (wikidataEntity, error) {
	var out wikidataEntity
	time.Sleep(wikiDelay)
	query := url.Values{
		"action":    {"wbgetentities"},
		"ids":       {id},
		"props":     {"labels|descriptions|claims"},
		"languages": {"en|zh"},
		"format":    {"json"},
	}
	req, err := http.NewRequestWithContext(f.run.ctx, http.MethodGet, wikidataBase+"/w/api.php?"+query.Encode(), nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := f.run.getJSON(req)
	if err != nil {
		return out, err
	}
	var response struct {
		Error    *struct{ Code, Info string } `json:"error"`
		Entities map[string]wikidataEntity    `json:"entities"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return out, errors.New("unreadable Wikidata answer")
	}
	if response.Error != nil {
		return out, errors.New("Wikidata API error: " + response.Error.Code)
	}
	entity, ok := response.Entities[id]
	if !ok || len(entity.Missing) > 0 || !strings.EqualFold(entity.ID, id) {
		return out, errors.New("Wikidata entity not found")
	}
	return entity, nil
}

func (f *artistFetcher) countryLabel(ids []string) string {
	time.Sleep(wikiDelay)
	query := url.Values{
		"action":    {"wbgetentities"},
		"ids":       {strings.Join(ids, "|")},
		"props":     {"labels"},
		"languages": {"en|zh"},
		"format":    {"json"},
	}
	req, err := http.NewRequestWithContext(f.run.ctx, http.MethodGet, wikidataBase+"/w/api.php?"+query.Encode(), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	body, err := f.run.getJSON(req)
	if err != nil {
		return ""
	}
	var response struct {
		Entities map[string]wikidataEntity `json:"entities"`
	}
	if err := json.Unmarshal(body, &response); err != nil {
		return ""
	}
	var labels []string
	seen := map[string]bool{}
	for _, id := range ids {
		label := localizedWikidataText(response.Entities[id].Labels, "zh", "en")
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		labels = append(labels, label)
	}
	return strings.Join(labels, " / ")
}

func localizedWikidataText(texts map[string]wikidataText, languages ...string) string {
	for _, language := range languages {
		if text := strings.TrimSpace(texts[language].Value); text != "" {
			return text
		}
	}
	return ""
}

func wikidataBirthDate(entity wikidataEntity) string {
	for _, claim := range entity.Claims["P569"] {
		value := claim.Mainsnak.Datavalue
		if value == nil || value.Type != "time" || len(value.Value) == 0 {
			continue
		}
		var stamp struct {
			Time string `json:"time"`
		}
		if json.Unmarshal(value.Value, &stamp) != nil {
			continue
		}
		match := wikidataTimePattern.FindStringSubmatch(stamp.Time)
		if match == nil {
			continue
		}
		date := strings.TrimPrefix(match[1], "+")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			continue
		}
		return date
	}
	return ""
}

func wikidataCountryIDs(entity wikidataEntity) []string {
	var ids []string
	for _, claim := range entity.Claims["P27"] {
		value := claim.Mainsnak.Datavalue
		if value == nil || value.Type != "wikibase-entityid" || len(value.Value) == 0 {
			continue
		}
		var id struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(value.Value, &id) != nil || !wikidataQIDPattern.MatchString(id.ID) {
			continue
		}
		if len(ids) < 10 {
			ids = append(ids, id.ID)
		}
	}
	return ids
}

func wikidataPage(id string) string {
	return wikidataBase + "/wiki/" + url.PathEscape(id)
}

// --- names and output -----------------------------------------------------

// splitArtistCredit uses the same separators as the app: a comma belongs to
// the name ("Earth, Wind & Fire"), so it is never a separator here.
func splitArtistCredit(credit string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range artistCreditSplit.Split(credit, -1) {
		name := strings.TrimSpace(part)
		if name == "" || seen[normText(name)] {
			continue
		}
		seen[normText(name)] = true
		out = append(out, name)
	}
	return out
}

func writeJSONAtomic(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".artist-profiles-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, writeErr := tmp.Write(raw)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(name)
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	if err := os.Rename(name, path); err != nil {
		if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			os.Remove(name)
			return err
		}
		if err := os.Rename(name, path); err != nil {
			os.Remove(name)
			return err
		}
	}
	return nil
}
