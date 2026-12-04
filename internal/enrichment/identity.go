package enrichment

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var (
	uuidPattern    = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	isrcPattern    = regexp.MustCompile(`(?i)^[A-Z]{2}[A-Z0-9]{3}\d{7}$`)
	versionPattern = regexp.MustCompile(`(?i)\b(live|remix|remaster(?:ed)?|acoustic|karaoke|instrumental|cover|demo|edit|radio)\b`)
)

func ValidateIdentity(id Identity) error {
	if strings.TrimSpace(id.TrackID) == "" {
		return fmt.Errorf("enrichment: track ID is required")
	}
	if id.UUID != "" && !uuidPattern.MatchString(id.UUID) {
		return fmt.Errorf("enrichment: invalid canonical UUID")
	}
	if id.ISRC != "" && !isrcPattern.MatchString(id.ISRC) {
		return fmt.Errorf("enrichment: invalid ISRC")
	}
	for name, value := range map[string]string{
		"artist MBID":        id.ArtistMBID,
		"recording MBID":     id.RecordingMBID,
		"release MBID":       id.ReleaseMBID,
		"release group MBID": id.ReleaseGroupMBID,
	} {
		if value != "" && !uuidPattern.MatchString(value) {
			return fmt.Errorf("enrichment: invalid %s", name)
		}
	}
	return nil
}

func ValidateRequest(kind Kind, req Request) error {
	if err := ValidateIdentity(req.Identity); err != nil {
		return err
	}
	missing := func(name string) error { return fmt.Errorf("enrichment: %s requires %s", kind, name) }
	switch kind {
	case LyricsKind, RecordingKind:
		if strings.TrimSpace(req.Title) == "" {
			return missing("title")
		}
		if strings.TrimSpace(req.Artist) == "" && len(req.Artists) == 0 && req.Identity.ArtistMBID == "" && req.Identity.ArtistID == "" {
			return missing("artist")
		}
	case ArtworkKind:
		if strings.TrimSpace(req.Artist) == "" && len(req.Artists) == 0 && req.Identity.ArtistMBID == "" && req.Identity.ArtistID == "" {
			return missing("artist")
		}
		if strings.TrimSpace(req.Album) == "" && req.Identity.ReleaseMBID == "" && req.Identity.ReleaseGroupMBID == "" && req.Identity.ReleaseID == "" {
			return missing("album or release identity")
		}
	case ArtistImageKind, ArtistProfileKind:
		if strings.TrimSpace(req.Artist) == "" && len(req.Artists) == 0 && req.Identity.ArtistMBID == "" && req.Identity.ArtistID == "" {
			return missing("artist identity")
		}
	case AlbumMetadataKind:
		if strings.TrimSpace(req.Album) == "" && req.Identity.ReleaseMBID == "" && req.Identity.ReleaseGroupMBID == "" && req.Identity.ReleaseID == "" {
			return missing("album or release identity")
		}
	default:
		return fmt.Errorf("enrichment: unknown kind %q", kind)
	}
	return nil
}

func requirementMissing(req Request, need Requirement) bool {
	switch need {
	case NeedTitle:
		return strings.TrimSpace(req.Title) == ""
	case NeedArtist:
		return strings.TrimSpace(req.Artist) == "" && len(req.Artists) == 0
	case NeedAlbum:
		return strings.TrimSpace(req.Album) == ""
	case NeedDuration:
		return req.DurationMS <= 0
	case NeedTrackID:
		return req.Identity.TrackID == ""
	case NeedArtistID:
		return req.Identity.ArtistID == ""
	case NeedArtistMBID:
		return req.Identity.ArtistMBID == ""
	case NeedRecordingID:
		return req.Identity.RecordingID == ""
	case NeedRecordingMBID:
		return req.Identity.RecordingMBID == ""
	case NeedReleaseID:
		return req.Identity.ReleaseID == ""
	case NeedReleaseMBID:
		return req.Identity.ReleaseMBID == ""
	case NeedReleaseGroupMBID:
		return req.Identity.ReleaseGroupMBID == ""
	case NeedISRC:
		return req.Identity.ISRC == ""
	default:
		return true
	}
}

func Normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

func ExtractVersionTags(s string) []string {
	found := map[string]bool{}
	for _, raw := range versionPattern.FindAllStringSubmatch(s, -1) {
		tag := strings.ToLower(raw[1])
		if tag == "remastered" {
			tag = "remaster"
		}
		found[tag] = true
	}
	for _, tag := range []struct{ name, text string }{
		{"live", "\u73b0\u573a"}, {"remix", "\u6df7\u97f3"}, {"remaster", "\u91cd\u5236"},
		{"acoustic", "\u4e0d\u63d2\u7535"}, {"karaoke", "\u4f34\u594f"}, {"instrumental", "\u7eaf\u97f3\u4e50"},
		{"cover", "\u7ffb\u5531"}, {"demo", "demo"}, {"edit", "\u526a\u8f91\u7248"},
	} {
		if strings.Contains(strings.ToLower(s), tag.text) {
			found[tag.name] = true
		}
	}
	out := make([]string, 0, len(found))
	for tag := range found {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func MatchCandidate(kind Kind, req Request, candidate CandidateIdentity) Match {
	match := Match{Decision: Review}
	contradiction := func(name, local, remote string) {
		if local != "" && remote != "" && !sameID(local, remote) {
			match.Contradictions = append(match.Contradictions, name+" identifiers disagree")
		}
	}
	contradiction("artist", req.Identity.ArtistID, candidate.ArtistID)
	contradiction("artist MBID", req.Identity.ArtistMBID, candidate.ArtistMBID)
	contradiction("work", req.Identity.WorkID, candidate.WorkID)
	contradiction("recording", req.Identity.RecordingID, candidate.RecordingID)
	contradiction("recording MBID", req.Identity.RecordingMBID, candidate.RecordingMBID)
	contradiction("release", req.Identity.ReleaseID, candidate.ReleaseID)
	contradiction("release MBID", req.Identity.ReleaseMBID, candidate.ReleaseMBID)
	contradiction("release group", req.Identity.ReleaseGroupID, candidate.ReleaseGroupID)
	contradiction("release group MBID", req.Identity.ReleaseGroupMBID, candidate.ReleaseGroupMBID)
	contradiction("ISRC", req.Identity.ISRC, candidate.ISRC)
	if len(match.Contradictions) > 0 {
		match.Decision = Reject
		return match
	}

	localTags := append([]string(nil), req.VersionTags...)
	localTags = append(localTags, ExtractVersionTags(req.Title)...)
	localTags = append(localTags, ExtractVersionTags(req.Album)...)
	remoteTags := append([]string(nil), ExtractVersionTags(candidate.Title)...)
	remoteTags = append(remoteTags, ExtractVersionTags(candidate.Album)...)
	if differentTags(localTags, remoteTags) {
		match.Evidence = append(match.Evidence, "version tags differ")
	}

	artistExact := artistMatches(req, candidate)
	titleExact := req.Title != "" && candidate.Title != "" && Normalize(req.Title) == Normalize(candidate.Title)
	albumExact := req.Album != "" && candidate.Album != "" && Normalize(req.Album) == Normalize(candidate.Album)
	if artistExact {
		match.Evidence = append(match.Evidence, "artist matches")
	}
	if titleExact {
		match.Evidence = append(match.Evidence, "title matches")
	}
	if albumExact {
		match.Evidence = append(match.Evidence, "album matches")
	}
	if req.DurationMS > 0 && candidate.DurationMS > 0 && req.DurationMS != candidate.DurationMS {
		match.Evidence = append(match.Evidence, "durations differ")
	}

	proof := exactProof(kind, req.Identity, candidate)
	if proof != "" {
		match.Evidence = append(match.Evidence, proof)
	}
	if len(match.Evidence) == 0 {
		match.Evidence = append(match.Evidence, "name-only candidate")
	}
	if proof == "" {
		return match
	}
	if !artistExact {
		match.Evidence = append(match.Evidence, "artist evidence is incomplete")
		return match
	}
	if (kind == LyricsKind || kind == RecordingKind) && !titleExact {
		match.Evidence = append(match.Evidence, "title evidence is incomplete")
		return match
	}
	if (kind == ArtworkKind || kind == AlbumMetadataKind) && req.Album != "" && !albumExact {
		match.Evidence = append(match.Evidence, "album evidence is incomplete")
		return match
	}
	if differentTags(localTags, remoteTags) {
		return match
	}
	if req.DurationMS > 0 && candidate.DurationMS > 0 && req.DurationMS != candidate.DurationMS {
		return match
	}
	match.Decision = AutoApply
	return match
}

func exactProof(kind Kind, local Identity, remote CandidateIdentity) string {
	switch kind {
	case ArtistImageKind, ArtistProfileKind:
		if sameID(local.ArtistMBID, remote.ArtistMBID) {
			return "artist MBID matches"
		}
		if sameID(local.ArtistID, remote.ArtistID) {
			return "artist ID matches"
		}
	case ArtworkKind:
		if sameID(local.ReleaseMBID, remote.ReleaseMBID) {
			return "release MBID matches"
		}
		if sameID(local.ReleaseID, remote.ReleaseID) {
			return "release ID matches"
		}
	case AlbumMetadataKind:
		if sameID(local.ReleaseMBID, remote.ReleaseMBID) {
			return "release MBID matches"
		}
		if sameID(local.ReleaseGroupMBID, remote.ReleaseGroupMBID) {
			return "release group MBID matches"
		}
		if sameID(local.ReleaseID, remote.ReleaseID) {
			return "release ID matches"
		}
	case LyricsKind, RecordingKind:
		if sameID(local.RecordingMBID, remote.RecordingMBID) {
			return "recording MBID matches"
		}
		if sameID(local.ISRC, remote.ISRC) {
			return "ISRC matches"
		}
		if sameID(local.RecordingID, remote.RecordingID) {
			return "recording ID matches"
		}
	}
	return ""
}

func artistMatches(req Request, candidate CandidateIdentity) bool {
	if req.Artist == "" && len(req.Artists) == 0 {
		return false
	}
	locals := append([]string(nil), req.Artists...)
	if req.Artist != "" {
		locals = append(locals, req.Artist)
	}
	locals = append(locals, req.Aliases...)
	remotes := append([]string(nil), candidate.Artists...)
	if candidate.Artist != "" {
		remotes = append(remotes, candidate.Artist)
	}
	for _, local := range locals {
		for _, remote := range remotes {
			if Normalize(local) != "" && Normalize(local) == Normalize(remote) {
				return true
			}
		}
	}
	return false
}

func differentTags(a, b []string) bool {
	set := func(tags []string) map[string]bool {
		out := map[string]bool{}
		for _, tag := range tags {
			out[strings.ToLower(tag)] = true
		}
		return out
	}
	left, right := set(a), set(b)
	for tag := range left {
		if !right[tag] {
			return true
		}
	}
	for tag := range right {
		if !left[tag] {
			return true
		}
	}
	return false
}

func sameID(a, b string) bool {
	return a != "" && b != "" && strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func globalIdentity(candidate CandidateIdentity) (Identity, error) {
	identity := Identity{
		ArtistMBID: candidate.ArtistMBID, WorkID: candidate.WorkID, RecordingMBID: candidate.RecordingMBID,
		ReleaseMBID: candidate.ReleaseMBID, ReleaseGroupMBID: candidate.ReleaseGroupMBID, ISRC: candidate.ISRC,
	}
	if identity == (Identity{}) {
		return Identity{}, nil
	}
	identity.TrackID = "binding"
	if err := ValidateIdentity(identity); err != nil {
		return Identity{}, err
	}
	return identity, nil
}

func MergeBoundIdentity(req Request, bound Identity) (Request, error) {
	if bound == (Identity{}) {
		return req, nil
	}
	identity, err := mergeIdentity(req.Identity, bound)
	if err != nil {
		return Request{}, err
	}
	req.Identity = identity
	return req, nil
}

func mergeIdentity(local, bound Identity) (Identity, error) {
	if bound == (Identity{}) {
		return local, nil
	}
	bound.TrackID = local.TrackID
	if err := ValidateIdentity(bound); err != nil {
		return Identity{}, err
	}
	for _, field := range []struct {
		name  string
		local *string
		bound string
	}{
		{"artist MBID", &local.ArtistMBID, bound.ArtistMBID},
		{"work", &local.WorkID, bound.WorkID},
		{"recording MBID", &local.RecordingMBID, bound.RecordingMBID},
		{"release MBID", &local.ReleaseMBID, bound.ReleaseMBID},
		{"release group MBID", &local.ReleaseGroupMBID, bound.ReleaseGroupMBID},
		{"ISRC", &local.ISRC, bound.ISRC},
	} {
		if field.bound == "" {
			continue
		}
		if *field.local != "" && !sameID(*field.local, field.bound) {
			return Identity{}, fmt.Errorf("enrichment: %s binding conflicts with request", field.name)
		}
		if *field.local == "" {
			*field.local = field.bound
		}
	}
	return local, nil
}

type RankedCandidate struct {
	Candidate CandidateIdentity
	Match     Match
}

func RankCandidates(kind Kind, req Request, candidates []CandidateIdentity) []RankedCandidate {
	ranked := make([]RankedCandidate, len(candidates))
	for i, candidate := range candidates {
		ranked[i] = RankedCandidate{Candidate: candidate, Match: MatchCandidate(kind, req, candidate)}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		left, right := decisionRank(ranked[i].Match.Decision), decisionRank(ranked[j].Match.Decision)
		if left != right {
			return left < right
		}
		if len(ranked[i].Match.Evidence) != len(ranked[j].Match.Evidence) {
			return len(ranked[i].Match.Evidence) > len(ranked[j].Match.Evidence)
		}
		return durationDistance(req.DurationMS, ranked[i].Candidate.DurationMS) < durationDistance(req.DurationMS, ranked[j].Candidate.DurationMS)
	})
	return ranked
}

func decisionRank(decision Decision) int {
	switch decision {
	case AutoApply:
		return 0
	case Review:
		return 1
	default:
		return 2
	}
}

func durationDistance(a, b int64) int64 {
	if a <= 0 || b <= 0 {
		return 0
	}
	if a > b {
		return a - b
	}
	return b - a
}
