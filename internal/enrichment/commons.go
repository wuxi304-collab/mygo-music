package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

const commonsProductionURL = "https://commons.wikimedia.org"

var commonsHTMLTagPattern = regexp.MustCompile(`<[^>]*>`)

type CommonsProvider struct {
	baseURL            string
	wikidataBaseURL    string
	musicBrainzBaseURL string
	userAgent          string
}

var _ ArtistImageProvider = (*CommonsProvider)(nil)

func NewCommonsProvider(userAgent string) (*CommonsProvider, error) {
	identified, err := validateMediaWikiUserAgent(userAgent)
	if err != nil {
		return nil, err
	}
	return &CommonsProvider{
		baseURL: commonsProductionURL, wikidataBaseURL: wikidataProductionURL,
		musicBrainzBaseURL: musicBrainzBaseURL, userAgent: identified,
	}, nil
}

func (p *CommonsProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "Wikimedia Commons", Requirements: []Requirement{NeedArtistMBID}}
}

func (p *CommonsProvider) ArtistImage(ctx context.Context, req Request, client HTTPDoer) (Answer[ArtistImage], error) {
	if err := requireArtistMBID(p.Info().Name, req); err != nil {
		return Answer[ArtistImage]{}, err
	}
	qid, err := resolveWikidataQID(ctx, client, p.musicBrainzBaseURL, p.userAgent, p.Info().Name, req.Identity.ArtistMBID)
	if err != nil {
		return Answer[ArtistImage]{}, err
	}
	entity, err := fetchWikidataEntity(ctx, client, p.wikidataBaseURL, p.userAgent, p.Info().Name, qid, "claims|labels")
	if err != nil {
		return Answer[ArtistImage]{}, err
	}
	filename, err := wikidataImageFilename(entity, p.Info().Name)
	if err != nil {
		return Answer[ArtistImage]{}, err
	}
	if filename == "" {
		return Answer[ArtistImage]{}, &ProviderError{
			Provider: p.Info().Name,
			Kind:     ErrorNotFound,
			Err:      errors.New("Wikidata entity has no P18 image"),
		}
	}
	image, sourcePage, err := p.imageInfo(ctx, client, filename)
	if err != nil {
		return Answer[ArtistImage]{}, err
	}
	return Answer[ArtistImage]{
		Data: ArtistImage{
			URL:          image.URL,
			ThumbnailURL: image.ThumbnailURL,
			MIMEType:     image.MIMEType,
			Width:        image.Width,
			Height:       image.Height,
			Type:         "artist",
			Author:       image.Author,
			License:      image.License,
			SourcePage:   sourcePage,
		},
		Candidate: CandidateIdentity{
			ArtistMBID: req.Identity.ArtistMBID,
			Artist:     localizedWikidataText(entity.Labels, "en", "zh"),
		},
		Provenance: Provenance{
			Provider:  "Wikimedia Commons",
			SourceURL: sourcePage,
		},
		AnswersRequest: true,
	}, nil
}

func (p *CommonsProvider) imageInfo(ctx context.Context, client HTTPDoer, filename string) (commonsImageInfo, string, error) {
	const provider = "Wikimedia Commons"
	query := url.Values{
		"action":     {"query"},
		"titles":     {"File:" + filename},
		"prop":       {"imageinfo"},
		"iiprop":     {"url|extmetadata|size"},
		"iiurlwidth": {"1200"},
		"format":     {"json"},
	}
	endpoint, err := providerURL(strings.TrimRight(p.baseURL, "/")+"/w/api.php", query)
	if err != nil {
		return commonsImageInfo{}, "", err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("invalid Commons request"))
	}
	request.Header.Set("User-Agent", p.userAgent)
	request.Header.Set("Accept", "application/json")
	var response struct {
		Error *mediaWikiAPIError `json:"error"`
		Query *struct {
			Pages map[string]commonsPage `json:"pages"`
		} `json:"query"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return commonsImageInfo{}, "", err
	}
	if response.Error != nil {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("Commons API error"))
	}
	if response.Query == nil || len(response.Query.Pages) != 1 {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("incomplete Commons page response"))
	}
	var page commonsPage
	for _, candidate := range response.Query.Pages {
		page = candidate
	}
	if page.Missing != nil {
		return commonsImageInfo{}, "", &ProviderError{Provider: provider, Kind: ErrorNotFound, Err: errors.New("Commons file not found")}
	}
	expectedTitle := "File:" + filename
	if page.Title == "" || !strings.EqualFold(strings.ReplaceAll(page.Title, "_", " "), strings.ReplaceAll(expectedTitle, "_", " ")) {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("Commons response has a different file title"))
	}
	if len(page.ImageInfo) != 1 {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("incomplete Commons image information"))
	}
	image := page.ImageInfo[0]
	image.Author = commonsMetadataText(image.ExtMetadata.Artist)
	image.License = commonsMetadataText(image.ExtMetadata.LicenseShortName)
	if image.License == "" {
		image.License = commonsMetadataText(image.ExtMetadata.License)
	}
	if strings.TrimSpace(image.URL) == "" || strings.TrimSpace(image.ThumbnailURL) == "" || image.Width <= 0 || image.Height <= 0 || strings.TrimSpace(image.DescriptionURL) == "" || image.Author == "" || image.License == "" {
		return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("incomplete Commons image information"))
	}
	for _, raw := range []string{image.URL, image.ThumbnailURL, image.DescriptionURL} {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
			return commonsImageInfo{}, "", invalidProviderResponse(provider, errors.New("invalid Commons image URL"))
		}
	}
	return image, image.DescriptionURL, nil
}

type commonsPage struct {
	Title     string             `json:"title"`
	Missing   *string            `json:"missing"`
	ImageInfo []commonsImageInfo `json:"imageinfo"`
}

type commonsImageInfo struct {
	URL            string             `json:"url"`
	ThumbnailURL   string             `json:"thumburl"`
	MIMEType       string             `json:"mime"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	DescriptionURL string             `json:"descriptionurl"`
	Author         string             `json:"-"`
	License        string             `json:"-"`
	ExtMetadata    commonsExtMetadata `json:"extmetadata"`
}

type commonsExtMetadata struct {
	Artist           commonsMetadata `json:"Artist"`
	LicenseShortName commonsMetadata `json:"LicenseShortName"`
	License          commonsMetadata `json:"License"`
}

type commonsMetadata struct {
	Value string `json:"value"`
}

func wikidataImageFilename(entity wikidataEntity, provider string) (string, error) {
	values, err := wikidataClaimValues(entity, "P18", "string")
	if err != nil {
		return "", invalidProviderResponse(provider, err)
	}
	for _, raw := range values {
		var filename string
		if err := json.Unmarshal(raw, &filename); err != nil {
			return "", invalidProviderResponse(provider, errors.New("invalid Wikidata image filename"))
		}
		if strings.TrimSpace(filename) != "" {
			return filename, nil
		}
	}
	return "", nil
}

func commonsMetadataText(metadata commonsMetadata) string {
	text := commonsHTMLTagPattern.ReplaceAllString(metadata.Value, "")
	text = html.UnescapeString(text)
	return strings.Join(strings.Fields(text), " ")
}
