package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"musme/internal/lyrics"
)

const maxProviderJSON = 2 << 20

func doProviderJSON(ctx context.Context, client HTTPDoer, request *http.Request, target any) error {
	if client == nil {
		return &ProviderError{Kind: ErrorInvalid, Err: errors.New("HTTP client is required")}
	}
	response, err := client.Do(request.WithContext(ctx))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return HTTPStatusError(response.StatusCode, parseRetryAfter(response.Header.Get("Retry-After"), time.Now()))
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxProviderJSON+1))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return &ProviderError{Kind: ErrorTransient, Err: errors.New("reading provider response failed")}
	}
	if len(body) > maxProviderJSON {
		return &ProviderError{Kind: ErrorInvalid, Err: ErrBodyTooLarge}
	}
	if err := json.Unmarshal(body, target); err != nil {
		return &ProviderError{Kind: ErrorInvalid, Err: errors.New("invalid provider JSON")}
	}
	return nil
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
		if seconds < 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := when.Sub(now); delay > 0 {
			return delay
		}
	}
	return 0
}

func providerURL(raw string, query url.Values) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, &ProviderError{Kind: ErrorInvalid, Err: errors.New("invalid provider endpoint")}
	}
	u.RawQuery = query.Encode()
	return u, nil
}

type LRCLIBProvider struct {
	baseURL   string
	userAgent string
}

func NewLRCLIBProvider(userAgent string) (*LRCLIBProvider, error) {
	identified, err := validateProviderUserAgent("LRCLIB", userAgent)
	if err != nil {
		return nil, err
	}
	return &LRCLIBProvider{baseURL: "https://lrclib.net", userAgent: identified}, nil
}

func (p *LRCLIBProvider) Info() ProviderInfo {
	return ProviderInfo{Name: "LRCLIB", Requirements: []Requirement{NeedTitle, NeedArtist}}
}

func (p *LRCLIBProvider) Lyrics(ctx context.Context, req Request, client HTTPDoer) (Answer[Lyrics], error) {
	query := url.Values{"track_name": {req.Title}, "artist_name": {req.Artist}}
	if req.Album != "" {
		query.Set("album_name", req.Album)
	}
	if req.DurationMS > 0 {
		query.Set("duration", strconv.FormatInt(req.DurationMS/1000, 10))
	}
	endpoint, err := providerURL(p.baseURL+"/api/get", query)
	if err != nil {
		return Answer[Lyrics]{}, err
	}
	request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return Answer[Lyrics]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("invalid LRCLIB request")}
	}
	request.Header.Set("User-Agent", p.userAgent)
	request.Header.Set("Accept", "application/json")
	var response struct {
		ID           int64  `json:"id"`
		TrackName    string `json:"trackName"`
		ArtistName   string `json:"artistName"`
		AlbumName    string `json:"albumName"`
		Duration     int64  `json:"duration"`
		Instrumental bool   `json:"instrumental"`
		PlainLyrics  string `json:"plainLyrics"`
		SyncedLyrics string `json:"syncedLyrics"`
	}
	if err := doProviderJSON(ctx, client, request, &response); err != nil {
		return Answer[Lyrics]{}, err
	}
	if response.TrackName == "" || response.ArtistName == "" || !response.Instrumental && strings.TrimSpace(response.PlainLyrics) == "" && strings.TrimSpace(response.SyncedLyrics) == "" {
		return Answer[Lyrics]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("incomplete LRCLIB answer")}
	}
	data := Lyrics{Instrumental: response.Instrumental, State: LyricInstrumental}
	if text := strings.TrimSpace(response.SyncedLyrics); text != "" {
		data.Format = "LRC"
		data.State = LyricSynced
		lines, meta := lyrics.Info(text, "")
		data.Lines = enrichmentLines(lines)
		if len(data.Lines) == 0 {
			return Answer[Lyrics]{}, &ProviderError{Kind: ErrorInvalid, Err: errors.New("LRCLIB synced lyrics have no timed lines")}
		}
		if slices.ContainsFunc(data.Lines, func(line LyricLine) bool { return len(line.Words) > 0 }) {
			data.State = LyricWordByWord
		}
		data.Format = meta.Format
	} else if text := strings.TrimSpace(response.PlainLyrics); text != "" {
		data.Original = text
		data.Format = "plain"
		data.State = LyricPlain
	}
	return Answer[Lyrics]{
		Data: data,
		Candidate: CandidateIdentity{
			Title: response.TrackName, Artist: response.ArtistName, Album: response.AlbumName,
			DurationMS: response.Duration * 1000,
		},
		Provenance: Provenance{
			Provider: "LRCLIB", SourceURL: endpoint.String(),
		},
		AnswersRequest: true,
	}, nil
}

func enrichmentLines(lines []lyrics.Line) []LyricLine {
	out := make([]LyricLine, 0, len(lines))
	for _, line := range lines {
		converted := LyricLine{
			StartMS: line.At.Milliseconds(), EndMS: line.End.Milliseconds(),
			Text: line.Text, Translation: line.Translation, Singer: line.Singer, Harmony: line.Harmony,
		}
		for _, word := range line.Words {
			converted.Words = append(converted.Words, LyricWord{StartMS: word.Start.Milliseconds(), EndMS: word.End.Milliseconds(), Text: word.Text})
		}
		out = append(out, converted)
	}
	return out
}
