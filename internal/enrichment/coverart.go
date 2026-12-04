package enrichment

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const coverArtArchiveBaseURL = "https://coverartarchive.org"

type coverArtArchiveImage struct {
	Types      []string          `json:"types"`
	Image      string            `json:"image"`
	Thumbnails map[string]string `json:"thumbnails"`
	Comment    string            `json:"comment"`
	Front      bool              `json:"front"`
}

// CoverArtArchiveProvider retrieves front artwork for one exact release MBID.
type CoverArtArchiveProvider struct {
	baseURL   string
	userAgent string
}

var _ ArtworkProvider = (*CoverArtArchiveProvider)(nil)

func NewCoverArtArchiveProvider(userAgent string) (*CoverArtArchiveProvider, error) {
	identified, err := validateProviderUserAgent("Cover Art Archive", userAgent)
	if err != nil {
		return nil, err
	}
	return &CoverArtArchiveProvider{baseURL: coverArtArchiveBaseURL, userAgent: identified}, nil
}

func (p *CoverArtArchiveProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "Cover Art Archive", Requirements: []Requirement{NeedReleaseMBID}}
}

func (p *CoverArtArchiveProvider) Artwork(ctx context.Context, req Request, client HTTPDoer) (Answer[Artwork], error) {
	mbid := strings.TrimSpace(req.Identity.ReleaseMBID)
	if !uuidPattern.MatchString(mbid) {
		return Answer[Artwork]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("Cover Art Archive requires an exact release MBID")}
	}
	endpoint, err := providerURL(p.baseURL+"/release/"+url.PathEscape(mbid), nil)
	if err != nil {
		return Answer[Artwork]{}, err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return Answer[Artwork]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("invalid Cover Art Archive request")}
	}
	request.Header.Set("User-Agent", p.userAgent)
	request.Header.Set("Accept", "application/json")
	var response struct {
		Images []coverArtArchiveImage `json:"images"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return Answer[Artwork]{}, err
	}

	var front *coverArtArchiveImage
	for i := range response.Images {
		image := &response.Images[i]
		if strings.TrimSpace(image.Image) != "" && (image.Front || coverArtHasFrontType(image.Types)) {
			front = image
			break
		}
	}
	if front == nil {
		return Answer[Artwork]{}, &ProviderError{Kind: ErrorNotFound, Err: errors.New("front artwork not found")}
	}

	artworkType := ""
	if len(front.Types) > 0 {
		artworkType = front.Types[0]
	}
	data := Artwork{
		URL: front.Image, ThumbnailURL: coverArtThumbnail(front.Thumbnails),
		Type: artworkType, SourcePage: endpoint.String(),
	}
	return Answer[Artwork]{
		Data:      data,
		Candidate: CandidateIdentity{ReleaseMBID: mbid},
		Provenance: Provenance{
			Provider: "Cover Art Archive", SourceURL: endpoint.String(),
		},
		AnswersRequest: true,
	}, nil
}

func coverArtHasFrontType(types []string) bool {
	for _, artworkType := range types {
		if strings.EqualFold(strings.TrimSpace(artworkType), "Front") {
			return true
		}
	}
	return false
}

func coverArtThumbnail(thumbnails map[string]string) string {
	if large := strings.TrimSpace(thumbnails["large"]); large != "" {
		return large
	}
	bestSize := -1
	bestKey := ""
	bestURL := ""
	for key, rawURL := range thumbnails {
		imageURL := strings.TrimSpace(rawURL)
		size, err := strconv.Atoi(key)
		if err != nil || imageURL == "" || size < 0 {
			continue
		}
		if size > bestSize || size == bestSize && key < bestKey {
			bestSize = size
			bestKey = key
			bestURL = imageURL
		}
	}
	return bestURL
}
