# Metadata Matching Spec

## Scope

This is the exact behavior implemented by `internal/enrichment/identity.go` and consumed by `Service.run`. It is not a proposed scoring model. Mock tests have been executed during implementation; live requests and real-library measurements are reported separately and are not implied by this specification.

Status labels: **IMPLEMENTED** means present in source; **NOT_IMPLEMENTED** means absent; **NOT_TESTED** means not executed or validated here.

## 1. Request and identity validation

`ValidateRequest` first calls `ValidateIdentity`:

- `TrackID` is required.
- Canonical `UUID`, when present, must match UUID versions 1–5 and RFC variant syntax.
- ISRC, when present, must match two letters, three alphanumerics, then seven digits.
- Artist, recording, release, and release-group MBIDs, when present, must use the same UUID syntax.

Kind-specific minimum input:

| Kind | Required before matching |
|---|---|
| Lyrics, recording metadata | Title; and artist name/artists or ArtistID/ArtistMBID |
| Artwork | Artist name/artists or ArtistID/ArtistMBID; and album or ReleaseID/ReleaseMBID/ReleaseGroupMBID |
| Artist image, artist profile | Artist name/artists or ArtistID/ArtistMBID |
| Album metadata | Album or ReleaseID/ReleaseMBID/ReleaseGroupMBID |

These are request-validity checks, not matching proof. A request may pass validation using names while every candidate remains review-only.

Before validation, `Service.run` merges the track's durably bound global identity. Missing global fields are filled; a contradictory non-empty field fails the request before cache lookup or provider calls. The Vault uses the same merge when deciding task eligibility.

## 2. Normalization and evidence

`Normalize` lowercases, trims, and collapses Unicode whitespace. It does **not** perform NFKC, punctuation stripping, transliteration, fuzzy matching, or featured-artist parsing.

Artist evidence is an exact normalized match between any pair in:

- local: `Artists`, `Artist`, `Aliases`;
- remote: candidate `Artists`, `Artist`.

Title and album evidence require both sides to be non-empty and exactly equal after `Normalize`.

Version tags are compared as sets, not ordered lists:

- Local: explicit `VersionTags` plus tags extracted from local title and album.
- Remote: tags extracted from candidate title and album.
- Recognized English tags: `live`, `remix`, `remaster`/`remastered`, `acoustic`, `karaoke`, `instrumental`, `cover`, `demo`, `edit`, `radio`.
- Recognized Chinese tags: 现场, 混音, 重制, 不插电, 伴奏, 纯音乐, 翻唱, demo, 剪辑版.
- Any set difference, including a tag present on only one side, is a version conflict.

Duration is compared in integer milliseconds. A conflict exists only when both local and candidate durations are positive and unequal. Missing duration is neither proof nor conflict. There is no tolerance: a 1 ms difference requires review.

## 3. Identifier contradictions reject

Before any positive evidence is considered, the matcher compares these fields case-insensitively after trimming:

- ArtistID, ArtistMBID
- WorkID
- RecordingID, RecordingMBID
- ReleaseID, ReleaseMBID
- ReleaseGroupID, ReleaseGroupMBID
- ISRC

If both local and remote values are non-empty and differ, the candidate is **Reject** with `<field> identifiers disagree`. Empty values do not contradict. A contradiction rejects even when another authoritative ID matches exactly.

The comparison is stateless. The matcher itself does not retain/latch a contradiction across later calls; durable auto-apply locks are a separate mechanism.

## 4. Authoritative proof by role

With no contradictions, only the following exact non-empty ID matches count as authoritative proof:

| Kind | Accepted exact proof, in this check order |
|---|---|
| Artist image, artist profile | ArtistMBID, then ArtistID |
| Artwork | ReleaseMBID, then ReleaseID |
| Album metadata | ReleaseMBID, ReleaseGroupMBID, then ReleaseID |
| Lyrics, recording metadata | RecordingMBID, ISRC, then RecordingID |

Not proof: TrackID, UUID, LocalFileID, LocalRecordingID, WorkID, release-group identity for artwork, names, filenames, provider result order, or a provider's own numeric track ID.

In particular, **artwork requires release identity**: ReleaseGroupMBID alone can never auto-apply artwork. A local release-group ID is not a release ID.

## 5. Exact decision algorithm

`MatchCandidate` returns Review by default, then applies these rules in order:

1. Any identifier contradiction → **Reject** immediately.
2. Collect evidence strings for artist/title/album equality, version difference, duration difference, and authoritative proof. If none exists, record `name-only candidate`.
3. No role-appropriate authoritative proof → **Review**.
4. Artist exact match absent → **Review** (`artist evidence is incomplete`). This applies to every role, including exact artist-ID proof.
5. Lyrics/recording: exact title absent → **Review**.
6. Artwork/album metadata: if local album is non-empty, exact album absent → **Review**. If local album is empty, the matcher does not demand remote album text, but request validation still requires release identity for artwork.
7. Version-tag sets differ → **Review**.
8. Both durations are positive and differ → **Review**.
9. Otherwise → **AutoApply**.

Therefore the current auto-apply rule is stricter than “plausible”: **exact authoritative ID + exact normalized artist + exact title for track/recording kinds or exact album when supplied for artwork/album kinds + identical version-tag sets + no duration conflict**. Names alone, however complete, never auto-apply.

The result contains `Decision`, human-readable `Evidence`, and `Contradictions`. There is no numeric confidence, probability, percentage, or hidden weight.

## 6. Service handling of decisions

Providers run in registration order. The first AutoApply is locked and cached, then returned. Review candidates do not stop the chain; the first is retained while later providers may produce AutoApply. If none does, the first review is persisted when state exists, cached, and returned as `Found=true` with Review. Reject candidates are not retained.

A durable lock is keyed by kind + TrackID and fingerprints data plus provenance. Once present, later answers cannot overwrite it; a cache hit is allowed only when its fingerprint equals the lock. Accepting a review atomically creates that lock and binds the candidate's confirmed global IDs; rejecting removes only the review. `ClearLock` is the explicit unlock operation. **Locked data is never overwritten.**

Only ArtistMBID, WorkID, RecordingMBID, ReleaseMBID, ReleaseGroupMBID, and ISRC can be bound. Local/source-scoped IDs are not replaced. A conflicting accepted candidate is refused and remains in review; an atomic-save failure restores the prior review, lock, and identity map.

Cached decisions are returned as stored rather than recomputed; the key includes all matching-relevant request fields and merged identity. Cached review records include candidate identity so acceptance after a restart can bind the same global IDs.

## 7. Current adapter outcomes

| Adapter | Candidate evidence emitted | Current matching consequence |
|---|---|---|
| LRCLIB | Remote track/artist/album/duration; no authoritative ID | Always Review under this matcher, even on exact `/api/get` |
| MusicBrainz recording | Requested recording MBID, remote title/first artist/duration/ISRC | Can AutoApply only when artist/title and non-conflicting version/duration rules pass |
| MusicBrainz album | Requested release MBID, returned release-group MBID, remote album/first artist | Can AutoApply only when artist and supplied album match and IDs do not contradict |
| Cover Art Archive | ReleaseMBID only; no artist/album text | Current answer stays Review despite exact release identity because artist evidence is absent |
| Wikidata | ArtistMBID plus remote en/zh label when available | Can AutoApply only when local artist exactly matches that remote label; missing label stays Review |
| Wikimedia Commons | ArtistMBID plus Wikidata remote label when available | Same artist-name requirement; missing label stays Review |

A local name is never inserted into a remote candidate to manufacture evidence. Wikidata and Commons first resolve an exact MusicBrainz artist's Wikidata relation; they never guess a QID from a local name. They leave the candidate artist empty when no remote label exists. The QID is a lookup bridge, not local identity or additional matching proof. LRCLIB's exact route improves lookup but does not create recording identity.

## 8. Candidate ranking

`RankCandidates` is implemented but unused by the service and current adapters. It stable-sorts by decision (AutoApply, Review, Reject), then greater evidence-string count, then smaller absolute duration distance. Evidence count is only this helper's ordering heuristic; it is not confidence and does not change decisions. Providers currently return one candidate each.

## 9. Explicit non-features and known limits

- **NOT_IMPLEMENTED**: fuzzy/alias discovery, Unicode compatibility normalization, remote alias expansion, calibrated duration tolerance, automatic title-only relaxation, candidate search in MusicBrainz, and cross-provider merging.
- **NOT_IMPLEMENTED**: idle scheduling, network recovery, Cinema/archive UI integration, or real-library-derived threshold calibration.
- **NOT_TESTED**: live provider identity behavior and real-library false-positive/false-negative rates. No accuracy percentage is supported.
- LRCLIB duration is truncated to whole seconds before conversion back to milliseconds; strict duration comparison can therefore require review for otherwise identical tracks.
- Limited version-tag vocabulary can miss tags such as “TV-size”, “remastered 2011” details, or language-specific terms.
- Exact name comparison can reject harmless spelling differences; this is intentional conservatism, not measured accuracy.
- Review cache hits may postpone further provider attempts until expiry or a matching-relevant key change.

## 10. Verification commands and status

The listed mock tests have been executed during implementation; final consolidated results belong in the delivery acceptance report. The optional real-library commands validate local scan/migration integrity, not metadata matching.

```sh
go test ./internal/enrichment ./internal/secret ./internal/local
go test -race ./internal/enrichment ./internal/secret
go vet ./internal/enrichment ./internal/secret ./internal/local
```

Existing matching tests cover exact-ID auto-apply, contradictory-ID rejection, name-only/version/duration review, release-group artwork review, later AutoApply beating an earlier review, lock persistence, accepted-ID reuse/conflict/rollback, cached-review identity backfill, and adapter candidate behavior through mock servers. Manual `MUSME_REAL_LIBRARY`/`MUSME_REAL_INDEX` tests validate local scan/migration integrity, not metadata matching.
