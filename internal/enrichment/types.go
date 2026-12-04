package enrichment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

type Kind string

const (
	LyricsKind        Kind = "lyrics"
	ArtworkKind       Kind = "artwork"
	ArtistImageKind   Kind = "artist_image"
	ArtistProfileKind Kind = "artist_profile"
	AlbumMetadataKind Kind = "album_metadata"
	RecordingKind     Kind = "recording_metadata"
)

type Requirement string

const (
	NeedTitle            Requirement = "title"
	NeedArtist           Requirement = "artist"
	NeedAlbum            Requirement = "album"
	NeedDuration         Requirement = "duration"
	NeedTrackID          Requirement = "track_id"
	NeedArtistID         Requirement = "artist_id"
	NeedArtistMBID       Requirement = "artist_mbid"
	NeedRecordingID      Requirement = "recording_id"
	NeedRecordingMBID    Requirement = "recording_mbid"
	NeedReleaseID        Requirement = "release_id"
	NeedReleaseMBID      Requirement = "release_mbid"
	NeedReleaseGroupMBID Requirement = "release_group_mbid"
	NeedISRC             Requirement = "isrc"
)

type Identity struct {
	TrackID     string
	UUID        string
	LocalFileID string

	ArtistID         string
	ArtistMBID       string
	WorkID           string
	RecordingID      string
	LocalRecordingID string
	RecordingMBID    string
	ReleaseID        string
	LocalReleaseID   string
	ReleaseMBID      string
	ReleaseGroupID   string
	ReleaseGroupMBID string
	ISRC             string
}

type Request struct {
	Identity    Identity
	Title       string
	Artist      string
	Album       string
	Artists     []string
	Aliases     []string
	DurationMS  int64
	TrackNumber int
	VersionTags []string
}

type ProviderInfo struct {
	Name         string
	Requirements []Requirement
}

type Provider interface {
	Info() ProviderInfo
}

type HTTPDoer interface {
	Do(*http.Request) (*http.Response, error)
}

type LyricsProvider interface {
	Provider
	Lyrics(context.Context, Request, HTTPDoer) (Answer[Lyrics], error)
}

type ArtworkProvider interface {
	Provider
	Artwork(context.Context, Request, HTTPDoer) (Answer[Artwork], error)
}

type ArtistImageProvider interface {
	Provider
	ArtistImage(context.Context, Request, HTTPDoer) (Answer[ArtistImage], error)
}

type ArtistProfileProvider interface {
	Provider
	ArtistProfile(context.Context, Request, HTTPDoer) (Answer[ArtistProfile], error)
}

type AlbumMetadataProvider interface {
	Provider
	AlbumMetadata(context.Context, Request, HTTPDoer) (Answer[AlbumMetadata], error)
}

type RecordingMetadataProvider interface {
	Provider
	RecordingMetadata(context.Context, Request, HTTPDoer) (Answer[RecordingMetadata], error)
}

type CandidateIdentity struct {
	ArtistID         string
	ArtistMBID       string
	WorkID           string
	RecordingID      string
	RecordingMBID    string
	ReleaseID        string
	ReleaseMBID      string
	ReleaseGroupID   string
	ReleaseGroupMBID string
	ISRC             string
	Title            string
	Artist           string
	Artists          []string
	Album            string
	DurationMS       int64
}

type Provenance struct {
	Provider    string
	SourceURL   string
	Author      string
	License     string
	RetrievedAt time.Time
	Native      bool
}

type Answer[T any] struct {
	Data           T
	Candidate      CandidateIdentity
	Provenance     Provenance
	AnswersRequest bool
}

type Decision string

const (
	AutoApply Decision = "auto_apply"
	Review    Decision = "review"
	Reject    Decision = "reject"
)

type Match struct {
	Decision       Decision
	Evidence       []string
	Contradictions []string
}

type Outcome string

const (
	OutcomeSuccess            Outcome = "success"
	OutcomeNotFound           Outcome = "not_found"
	OutcomeTransient          Outcome = "transient"
	OutcomeRateLimited        Outcome = "rate_limited"
	OutcomeInvalid            Outcome = "invalid"
	OutcomeIncomplete         Outcome = "incomplete"
	OutcomeSkippedRequirement Outcome = "skipped_requirement"
	OutcomeSkippedBreaker     Outcome = "skipped_breaker"
	OutcomeSkippedOffline     Outcome = "skipped_offline"
	OutcomeSkippedLocked      Outcome = "skipped_locked"
	OutcomeCanceled           Outcome = "canceled"
	OutcomeCache              Outcome = "cache"
)

type Attempt struct {
	Provider string
	Outcome  Outcome
	Detail   string
}

type Result[T any] struct {
	Data       T
	Found      bool
	Match      Match
	Provenance Provenance
	Attempts   []Attempt
	Cached     bool
}

type ErrorKind string

const (
	ErrorNotFound    ErrorKind = "not_found"
	ErrorTransient   ErrorKind = "transient"
	ErrorRateLimited ErrorKind = "rate_limited"
	ErrorInvalid     ErrorKind = "invalid"
	ErrorCanceled    ErrorKind = "canceled"
)

type ProviderError struct {
	Provider   string
	Kind       ErrorKind
	RetryAfter time.Duration
	Err        error
}

func (e *ProviderError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("enrichment: %s: %s", e.Provider, e.Kind)
	}
	return fmt.Sprintf("enrichment: %s: %s: %v", e.Provider, e.Kind, e.Err)
}

func (e *ProviderError) Unwrap() error { return e.Err }

func ErrorAs(err error) *ProviderError {
	var out *ProviderError
	if errors.As(err, &out) {
		return out
	}
	return nil
}

type Cache interface {
	Get(context.Context, string) ([]byte, bool, error)
	Put(context.Context, string, []byte, time.Duration) error
}

type State interface {
	LockedFingerprint(Kind, string) string
	Lock(Kind, string, string) error
	PutReview(ReviewRecord) error
}

type ReviewRecord struct {
	Key        string            `json:"key"`
	Kind       Kind              `json:"kind"`
	TrackID    string            `json:"trackId"`
	Data       json.RawMessage   `json:"data"`
	Candidate  CandidateIdentity `json:"candidate,omitempty"`
	Match      Match             `json:"match"`
	Provenance Provenance        `json:"provenance"`
	CreatedAt  time.Time         `json:"createdAt"`
}

type AuditSink interface {
	Record(AuditEvent)
}

type AuditEvent struct {
	Time     time.Time
	Kind     Kind
	TrackID  string
	Provider string
	Outcome  Outcome
	Cached   bool
	Detail   string
}

type LyricState string

const (
	LyricInstrumental    LyricState = "instrumental"
	LyricPlain           LyricState = "plain"
	LyricSynced          LyricState = "synced"
	LyricWordByWord      LyricState = "word_by_word"
	LyricPartial         LyricState = "partial"
	LyricVersionMismatch LyricState = "version_mismatch"
	LyricFailure         LyricState = "failure"
)

type Lyrics struct {
	Original        string
	Translation     string
	Transliteration string
	Lines           []LyricLine
	Instrumental    bool
	Format          string
	State           LyricState
}

type LyricLine struct {
	StartMS         int64
	EndMS           int64
	Text            string
	Translation     string
	Transliteration string
	Singer          string
	Harmony         string
	Words           []LyricWord
}

type LyricWord struct {
	StartMS int64
	EndMS   int64
	Text    string
}

type Artwork struct {
	URL          string
	ThumbnailURL string
	MIMEType     string
	Width        int
	Height       int
	Type         string
	Author       string
	License      string
	SourcePage   string
}

type ArtistImage struct {
	URL          string
	ThumbnailURL string
	MIMEType     string
	Width        int
	Height       int
	Type         string
	Author       string
	License      string
	SourcePage   string
}

type ArtistProfile struct {
	Name       string
	Biography  string
	Born       string
	Country    string
	SourcePage string
}

type AlbumMetadata struct {
	Title       string
	Artist      string
	ReleaseDate string
	TrackCount  int
	Label       string
	SourcePage  string
}

type RecordingMetadata struct {
	Title      string
	Artist     string
	Album      string
	DurationMS int64
	ISRC       string
	SourcePage string
}
