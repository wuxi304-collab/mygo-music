package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const wikidataProductionURL = "https://www.wikidata.org"

var (
	mediaWikiUserAgentPattern = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._+-]*\s+\(([^()\r\n]+)\)$`)
	mediaWikiEmailPattern     = regexp.MustCompile(`(?i)^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	wikidataQIDPattern        = regexp.MustCompile(`^Q[1-9][0-9]*$`)
	wikidataTimePattern       = regexp.MustCompile(`^([+-]?[0-9]{4,}-[0-9]{2}-[0-9]{2})T`)
)

type WikidataProvider struct {
	baseURL            string
	musicBrainzBaseURL string
	userAgent          string
}

var _ ArtistProfileProvider = (*WikidataProvider)(nil)

func NewWikidataProvider(userAgent string) (*WikidataProvider, error) {
	identified, err := validateMediaWikiUserAgent(userAgent)
	if err != nil {
		return nil, err
	}
	return &WikidataProvider{
		baseURL: wikidataProductionURL, musicBrainzBaseURL: musicBrainzBaseURL, userAgent: identified,
	}, nil
}

func (p *WikidataProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "Wikidata", Requirements: []Requirement{NeedArtistMBID}}
}

func (p *WikidataProvider) ArtistProfile(ctx context.Context, req Request, client HTTPDoer) (Answer[ArtistProfile], error) {
	if err := requireArtistMBID("Wikidata", req); err != nil {
		return Answer[ArtistProfile]{}, err
	}
	qid, err := resolveWikidataQID(ctx, client, p.musicBrainzBaseURL, p.userAgent, "Wikidata", req.Identity.ArtistMBID)
	if err != nil {
		return Answer[ArtistProfile]{}, err
	}
	entity, err := fetchWikidataEntity(ctx, client, p.baseURL, p.userAgent, "Wikidata", qid, "claims|labels|descriptions")
	if err != nil {
		return Answer[ArtistProfile]{}, err
	}

	name := localizedWikidataText(entity.Labels, "en", "zh")
	biography := localizedWikidataText(entity.Descriptions, "en", "zh")
	born, err := wikidataBirthDate(entity, "Wikidata")
	if err != nil {
		return Answer[ArtistProfile]{}, err
	}
	country, err := p.country(ctx, client, entity)
	if err != nil {
		return Answer[ArtistProfile]{}, err
	}
	if name == "" && biography == "" && born == "" && country == "" {
		return Answer[ArtistProfile]{}, invalidProviderResponse("Wikidata", errors.New("incomplete Wikidata profile"))
	}
	candidateName := name
	sourcePage := wikidataEntityPage(qid)
	return Answer[ArtistProfile]{
		Data: ArtistProfile{
			Name:       name,
			Biography:  biography,
			Born:       born,
			Country:    country,
			SourcePage: sourcePage,
		},
		Candidate: CandidateIdentity{ArtistMBID: req.Identity.ArtistMBID, Artist: candidateName},
		Provenance: Provenance{
			Provider:  "Wikidata",
			SourceURL: sourcePage,
		},
		AnswersRequest: true,
	}, nil
}

func (p *WikidataProvider) country(ctx context.Context, client HTTPDoer, entity wikidataEntity) (string, error) {
	values, err := wikidataClaimValues(entity, "P27", "wikibase-entityid")
	if err != nil {
		return "", invalidProviderResponse("Wikidata", err)
	}
	ids := make([]string, 0, len(values))
	for _, raw := range values {
		id, present, err := decodeWikidataCountryID(raw)
		if err != nil {
			return "", invalidProviderResponse("Wikidata", err)
		}
		if present && len(ids) < 50 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	labels, err := fetchWikidataLabels(ctx, client, p.baseURL, p.userAgent, "Wikidata", ids)
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if label := localizedWikidataText(labels[id], "en", "zh"); label != "" {
			return label, nil
		}
	}
	return "", nil
}

type mediaWikiAPIError struct {
	Code string `json:"code"`
	Info string `json:"info"`
}

type wikidataText struct {
	Language string `json:"language"`
	Value    string `json:"value"`
}

type wikidataValue struct {
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

type wikidataSnak struct {
	Snaktype  string         `json:"snaktype"`
	Property  string         `json:"property"`
	Datavalue *wikidataValue `json:"datavalue"`
}

type wikidataClaim struct {
	Mainsnak wikidataSnak `json:"mainsnak"`
}

type wikidataEntity struct {
	ID           string                     `json:"id"`
	Type         string                     `json:"type"`
	Missing      *string                    `json:"missing"`
	Labels       map[string]wikidataText    `json:"labels"`
	Descriptions map[string]wikidataText    `json:"descriptions"`
	Claims       map[string][]wikidataClaim `json:"claims"`
}

func validateMediaWikiUserAgent(value string) (string, error) {
	value = strings.TrimSpace(value)
	match := mediaWikiUserAgentPattern.FindStringSubmatch(value)
	if match == nil {
		return "", errors.New("enrichment: Wikimedia requires an identified application/version User-Agent with contact")
	}
	for _, r := range value {
		if r < 0x20 || r > 0x7e {
			return "", errors.New("enrichment: Wikimedia User-Agent must be ASCII")
		}
	}
	contact := strings.TrimSpace(match[1])
	if mediaWikiEmailPattern.MatchString(contact) {
		return value, nil
	}
	parsed, err := url.Parse(contact)
	if err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" && parsed.User == nil {
		return value, nil
	}
	return "", errors.New("enrichment: Wikimedia User-Agent contact must be an email address or HTTP(S) URL")
}

func requireArtistMBID(provider string, req Request) error {
	if !uuidPattern.MatchString(req.Identity.ArtistMBID) {
		return invalidProviderResponse(provider, errors.New("a valid artist MBID is required"))
	}
	return nil
}

type musicBrainzArtistRelation struct {
	Type string `json:"type"`
	URL  *struct {
		Resource string `json:"resource"`
	} `json:"url"`
}

func resolveWikidataQID(ctx context.Context, client HTTPDoer, baseURL, userAgent, provider, artistMBID string) (string, error) {
	request, _, err := newMusicBrainzJSONRequest(baseURL, userAgent, "artist", artistMBID, "url-rels")
	if err != nil {
		return "", err
	}
	var response struct {
		ID        string                      `json:"id"`
		Relations []musicBrainzArtistRelation `json:"relations"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return "", err
	}
	if response.ID == "" || response.ID != strings.TrimSpace(response.ID) || !sameID(response.ID, artistMBID) {
		return "", invalidProviderResponse(provider, errors.New("MusicBrainz returned a different or missing artist MBID"))
	}
	qid := ""
	for _, relation := range response.Relations {
		if relation.Type != "wikidata" {
			continue
		}
		if relation.URL == nil {
			return "", invalidProviderResponse(provider, errors.New("Wikidata relation has no URL"))
		}
		candidate, err := wikidataQIDFromRelationURL(relation.URL.Resource)
		if err != nil {
			return "", invalidProviderResponse(provider, err)
		}
		if qid != "" && qid != candidate {
			return "", invalidProviderResponse(provider, errors.New("MusicBrainz returned contradictory Wikidata relations"))
		}
		qid = candidate
	}
	if qid == "" {
		return "", &ProviderError{Provider: provider, Kind: ErrorNotFound, Err: errors.New("artist has no Wikidata relation")}
	}
	return qid, nil
}

func wikidataQIDFromRelationURL(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host != "www.wikidata.org" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("invalid Wikidata relation URL")
	}
	id, ok := strings.CutPrefix(parsed.Path, "/wiki/")
	if !ok || strings.Contains(id, "/") || !wikidataQIDPattern.MatchString(id) {
		return "", errors.New("invalid Wikidata relation QID")
	}
	return id, nil
}

func fetchWikidataEntity(ctx context.Context, client HTTPDoer, baseURL, userAgent, provider, id, props string) (wikidataEntity, error) {
	query := url.Values{
		"action":    {"wbgetentities"},
		"ids":       {id},
		"props":     {props},
		"languages": {"en|zh"},
		"format":    {"json"},
	}
	endpoint, err := providerURL(strings.TrimRight(baseURL, "/")+"/w/api.php", query)
	if err != nil {
		return wikidataEntity{}, err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return wikidataEntity{}, invalidProviderResponse(provider, errors.New("invalid Wikidata request"))
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")
	var response struct {
		Error    *mediaWikiAPIError        `json:"error"`
		Entities map[string]wikidataEntity `json:"entities"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return wikidataEntity{}, err
	}
	if response.Error != nil {
		return wikidataEntity{}, invalidProviderResponse(provider, errors.New("Wikidata API error"))
	}
	entity, ok := response.Entities[id]
	if !ok {
		return wikidataEntity{}, invalidProviderResponse(provider, errors.New("Wikidata response omits the requested entity"))
	}
	if entity.Missing != nil {
		return wikidataEntity{}, &ProviderError{Provider: provider, Kind: ErrorNotFound, Err: errors.New("Wikidata entity not found")}
	}
	if entity.ID == "" || entity.ID != id || entity.Type != "" && entity.Type != "item" {
		return wikidataEntity{}, invalidProviderResponse(provider, errors.New("Wikidata response has a different entity identity"))
	}
	return entity, nil
}

func fetchWikidataLabels(ctx context.Context, client HTTPDoer, baseURL, userAgent, provider string, ids []string) (map[string]map[string]wikidataText, error) {
	query := url.Values{
		"action":    {"wbgetentities"},
		"ids":       {strings.Join(ids, "|")},
		"props":     {"labels"},
		"languages": {"en|zh"},
		"format":    {"json"},
	}
	endpoint, err := providerURL(strings.TrimRight(baseURL, "/")+"/w/api.php", query)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, invalidProviderResponse(provider, errors.New("invalid Wikidata label request"))
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")
	var response struct {
		Error    *mediaWikiAPIError        `json:"error"`
		Entities map[string]wikidataEntity `json:"entities"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return nil, err
	}
	if response.Error != nil {
		return nil, invalidProviderResponse(provider, errors.New("Wikidata label API error"))
	}
	if response.Entities == nil {
		return nil, invalidProviderResponse(provider, errors.New("Wikidata label response omits entities"))
	}
	labels := make(map[string]map[string]wikidataText, len(response.Entities))
	for key, entity := range response.Entities {
		if entity.Missing != nil {
			continue
		}
		if entity.ID == "" || !sameID(entity.ID, key) {
			return nil, invalidProviderResponse(provider, errors.New("Wikidata label response has a different entity identity"))
		}
		labels[key] = entity.Labels
	}
	return labels, nil
}

func localizedWikidataText(texts map[string]wikidataText, languages ...string) string {
	for _, language := range languages {
		if text := strings.TrimSpace(texts[language].Value); text != "" {
			return text
		}
	}
	return ""
}

func wikidataClaimValues(entity wikidataEntity, property, valueType string) ([]json.RawMessage, error) {
	claims, exists := entity.Claims[property]
	if !exists {
		return nil, nil
	}
	values := make([]json.RawMessage, 0, len(claims))
	for _, claim := range claims {
		snak := claim.Mainsnak
		if snak.Snaktype == "novalue" || snak.Snaktype == "somevalue" {
			continue
		}
		if snak.Snaktype != "" && snak.Snaktype != "value" {
			return nil, errors.New("unsupported Wikidata claim snak type")
		}
		if snak.Datavalue == nil || snak.Datavalue.Type != valueType || len(snak.Datavalue.Value) == 0 || string(snak.Datavalue.Value) == "null" {
			return nil, errors.New("incomplete Wikidata claim value")
		}
		values = append(values, snak.Datavalue.Value)
	}
	return values, nil
}

func wikidataBirthDate(entity wikidataEntity, provider string) (string, error) {
	values, err := wikidataClaimValues(entity, "P569", "time")
	if err != nil {
		return "", invalidProviderResponse(provider, err)
	}
	for _, raw := range values {
		var value struct {
			Time string `json:"time"`
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", invalidProviderResponse(provider, errors.New("invalid Wikidata birth time"))
		}
		match := wikidataTimePattern.FindStringSubmatch(value.Time)
		if match == nil {
			return "", invalidProviderResponse(provider, errors.New("invalid Wikidata birth date"))
		}
		date := strings.TrimPrefix(match[1], "+")
		if _, err := time.Parse("2006-01-02", date); err != nil {
			return "", invalidProviderResponse(provider, errors.New("invalid Wikidata birth date"))
		}
		return date, nil
	}
	return "", nil
}

func decodeWikidataCountryID(raw json.RawMessage) (string, bool, error) {
	var value struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false, errors.New("invalid Wikidata country identifier")
	}
	if value.ID == "" {
		return "", false, nil
	}
	if !wikidataQIDPattern.MatchString(value.ID) {
		return "", false, errors.New("invalid Wikidata country identifier")
	}
	return value.ID, true, nil
}

func wikidataEntityPage(id string) string {
	return wikidataProductionURL + "/wiki/" + url.PathEscape(id)
}

func invalidProviderResponse(provider string, err error) error {
	return &ProviderError{Provider: provider, Kind: ErrorInvalid, Err: err}
}
