package enrichment

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const musicBrainzBaseURL = "https://musicbrainz.org"

type musicBrainzArtistCredit struct {
	Name string `json:"name"`
}

type musicBrainzReleaseGroup struct {
	ID string `json:"id"`
}

// MusicBrainzProvider retrieves metadata for one exact recording MBID.
type MusicBrainzProvider struct {
	baseURL   string
	userAgent string
}

// MusicBrainzAlbumProvider retrieves metadata for one exact release MBID.
type MusicBrainzAlbumProvider struct {
	baseURL   string
	userAgent string
}

var (
	_ RecordingMetadataProvider = (*MusicBrainzProvider)(nil)
	_ AlbumMetadataProvider     = (*MusicBrainzAlbumProvider)(nil)
)

func NewMusicBrainzProvider(userAgent string) (*MusicBrainzProvider, error) {
	identified, err := validateProviderUserAgent("MusicBrainz", userAgent)
	if err != nil {
		return nil, err
	}
	return &MusicBrainzProvider{baseURL: musicBrainzBaseURL, userAgent: identified}, nil
}

func NewMusicBrainzAlbumProvider(userAgent string) (*MusicBrainzAlbumProvider, error) {
	identified, err := validateProviderUserAgent("MusicBrainz", userAgent)
	if err != nil {
		return nil, err
	}
	return &MusicBrainzAlbumProvider{baseURL: musicBrainzBaseURL, userAgent: identified}, nil
}

func validateProviderUserAgent(provider, userAgent string) (string, error) {
	identified := strings.TrimSpace(userAgent)
	application, version, ok := strings.Cut(identified, "/")
	contact := strings.TrimSpace(version)
	if !ok || strings.TrimSpace(application) == "" || contact == "" ||
		!strings.Contains(contact, "@") && !strings.Contains(contact, "http://") && !strings.Contains(contact, "https://") {
		return "", fmt.Errorf("enrichment: %s requires an identified application/version User-Agent with contact", provider)
	}
	for _, r := range identified {
		if r < 0x20 || r > 0x7e {
			return "", fmt.Errorf("enrichment: %s User-Agent must be ASCII without control characters", provider)
		}
	}
	return identified, nil
}

func (p *MusicBrainzProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "MusicBrainz", Requirements: []Requirement{NeedRecordingMBID}}
}

func (p *MusicBrainzAlbumProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "MusicBrainz", Requirements: []Requirement{NeedReleaseMBID}}
}

func (p *MusicBrainzProvider) RecordingMetadata(ctx context.Context, req Request, client HTTPDoer) (Answer[RecordingMetadata], error) {
	mbid := strings.TrimSpace(req.Identity.RecordingMBID)
	request, endpoint, err := newMusicBrainzJSONRequest(p.baseURL, p.userAgent, "recording", mbid, "artist-credits isrcs")
	if err != nil {
		return Answer[RecordingMetadata]{}, err
	}
	var response struct {
		ID            string                    `json:"id"`
		Title         string                    `json:"title"`
		Length        int64                     `json:"length"`
		ArtistCredits []musicBrainzArtistCredit `json:"artist-credits"`
		ISRCs         []string                  `json:"isrcs"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return Answer[RecordingMetadata]{}, err
	}
	if err := validateMusicBrainzResponseID(mbid, response.ID); err != nil {
		return Answer[RecordingMetadata]{}, err
	}
	if strings.TrimSpace(response.Title) == "" || response.Length < 0 {
		return Answer[RecordingMetadata]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("incomplete MusicBrainz recording answer")}
	}

	artist := firstMusicBrainzArtist(response.ArtistCredits)
	isrc := musicBrainzISRC(req.Identity.ISRC, response.ISRCs)
	data := RecordingMetadata{
		Title: response.Title, Artist: artist,
		DurationMS: response.Length, ISRC: isrc, SourcePage: endpoint.String(),
	}
	candidate := CandidateIdentity{
		RecordingMBID: mbid,
		Title:         response.Title, DurationMS: response.Length, ISRC: isrc,
	}
	if artist != "" {
		candidate.Artist = artist
		candidate.Artists = []string{artist}
	}
	return Answer[RecordingMetadata]{
		Data: data, Candidate: candidate,
		Provenance:     Provenance{Provider: "MusicBrainz", SourceURL: endpoint.String()},
		AnswersRequest: true,
	}, nil
}

func (p *MusicBrainzAlbumProvider) AlbumMetadata(ctx context.Context, req Request, client HTTPDoer) (Answer[AlbumMetadata], error) {
	mbid := strings.TrimSpace(req.Identity.ReleaseMBID)
	request, endpoint, err := newMusicBrainzJSONRequest(p.baseURL, p.userAgent, "release", mbid, "artist-credits labels media")
	if err != nil {
		return Answer[AlbumMetadata]{}, err
	}
	var response struct {
		ID            string                    `json:"id"`
		Title         string                    `json:"title"`
		Date          string                    `json:"date"`
		ArtistCredits []musicBrainzArtistCredit `json:"artist-credits"`
		LabelInfo     []struct {
			Label struct {
				Name string `json:"name"`
			} `json:"label"`
		} `json:"label-info"`
		Media []struct {
			TrackCount int `json:"track-count"`
		} `json:"media"`
		ReleaseGroup musicBrainzReleaseGroup `json:"release-group"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return Answer[AlbumMetadata]{}, err
	}
	if err := validateMusicBrainzResponseID(mbid, response.ID); err != nil {
		return Answer[AlbumMetadata]{}, err
	}
	if strings.TrimSpace(response.Title) == "" {
		return Answer[AlbumMetadata]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("incomplete MusicBrainz album answer")}
	}

	artist := firstMusicBrainzArtist(response.ArtistCredits)
	label := ""
	if len(response.LabelInfo) > 0 {
		label = response.LabelInfo[0].Label.Name
	}
	trackCount := 0
	for _, medium := range response.Media {
		trackCount += medium.TrackCount
	}
	data := AlbumMetadata{
		Title: response.Title, Artist: artist, ReleaseDate: response.Date,
		TrackCount: trackCount, Label: label, SourcePage: endpoint.String(),
	}
	candidate := CandidateIdentity{
		ReleaseMBID: mbid, ReleaseGroupMBID: response.ReleaseGroup.ID,
		Album: response.Title, Artist: artist,
	}
	if artist != "" {
		candidate.Artists = []string{artist}
	}
	return Answer[AlbumMetadata]{
		Data: data, Candidate: candidate,
		Provenance:     Provenance{Provider: "MusicBrainz", SourceURL: endpoint.String()},
		AnswersRequest: true,
	}, nil
}

func newMusicBrainzJSONRequest(baseURL, userAgent, resource, mbid, includes string) (*http.Request, *url.URL, error) {
	if !uuidPattern.MatchString(strings.TrimSpace(mbid)) {
		return nil, nil, &ProviderError{Kind: ErrorInvalid, Err: fmt.Errorf("MusicBrainz requires an exact %s MBID", resource)}
	}
	query := url.Values{"inc": {includes}, "fmt": {"json"}}
	endpoint, err := providerURL(baseURL+"/ws/2/"+resource+"/"+url.PathEscape(mbid), query)
	if err != nil {
		return nil, nil, err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, nil, &ProviderError{Kind: ErrorInvalid, Err: errors.New("invalid MusicBrainz request")}
	}
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Accept", "application/json")
	return request, endpoint, nil
}

func validateMusicBrainzResponseID(requested, returned string) error {
	if returned == "" || !sameID(requested, returned) {
		return &ProviderError{Kind: ErrorInvalid, Err: errors.New("MusicBrainz returned a different or missing MBID")}
	}
	return nil
}

func firstMusicBrainzArtist(credits []musicBrainzArtistCredit) string {
	if len(credits) == 0 {
		return ""
	}
	return credits[0].Name
}

func musicBrainzISRC(local string, values []string) string {
	if local != "" {
		for _, value := range values {
			if sameID(local, value) {
				return strings.TrimSpace(value)
			}
		}
	}
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
