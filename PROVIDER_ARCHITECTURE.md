# Provider Architecture

## Scope and status

This report describes the current working tree, principally `internal/enrichment`, `internal/app/enrichment.go`, `internal/secret`, and `internal/local`. It is based on source and test inspection; executed verification is recorded separately below. Live provider behavior and real-library matching accuracy are not claimed here.

The enrichment package implements six provider interfaces, five active adapters, matching, cache, pacing/retry/breaker, offline/cancellation, durable locks/reviews/global-ID bindings, and credential storage. Fanart.tv has no adapter and is disabled. The application composes the service in the Vault, but online enrichment is default-off and enabling it does not start work. Provider order is registration order; production pacing and storage paths are configured by the app.

Status labels: **IMPLEMENTED** means present in source; **NOT_IMPLEMENTED** means absent; **NOT_TESTED** means not executed or validated here.

## 1. Six provider roles

| Role | Interface / result | Current adapter and requirement |
|---|---|---|
| Lyrics | `LyricsProvider.Lyrics` → `Answer[Lyrics]` | LRCLIB; title + artist |
| Artwork | `ArtworkProvider.Artwork` → `Answer[Artwork]` | Cover Art Archive; exact release MBID |
| Artist image | `ArtistImageProvider.ArtistImage` → `Answer[ArtistImage]` | Wikimedia Commons; artist MBID |
| Artist profile | `ArtistProfileProvider.ArtistProfile` → `Answer[ArtistProfile]` | Wikidata; artist MBID |
| Album metadata | `AlbumMetadataProvider.AlbumMetadata` → `Answer[AlbumMetadata]` | MusicBrainz album adapter; exact release MBID |
| Recording metadata | `RecordingMetadataProvider.RecordingMetadata` → `Answer[RecordingMetadata]` | MusicBrainz recording adapter; exact recording MBID |

Providers declare `Info().Name` and `Requirements`. Names must be non-empty and unique within a role. Registration is per role and appends in call order; there is no priority field, fan-out, or merge. MusicBrainz's recording and album adapters share the same name, pacing, and breaker when used in one service.

## 2. Selection: first auto-apply, review retention

For each role, the service takes a registration-order snapshot and runs sequentially:

1. Merge any durably accepted global identity, validate the merged request, and compute its cache key.
2. Return a valid cached answer before network, unless its fingerprint conflicts with a lock.
3. If locked and no matching cached answer exists, return `skipped_locked` without calling providers.
4. Skip providers with missing requirements; record each outcome in `Result.Attempts` and audit.
5. The first **AutoApply** answer is durably locked when state is configured, cached, and returned. A successful call yielding Review or Reject does not stop the chain.
6. Retain the **first Review** answer while continuing to look for AutoApply. If none appears, persist that review when state exists, cache it, and return it with `Found=true`, `Decision=review`.
7. Reject candidates and `AnswersRequest=false` answers are not retained. Later review candidates are not merged or compared.
8. Provider errors fall through to the next provider, except cancellation, which returns immediately.

Thus “first success” means first auto-applicable answer, not first non-error provider response. Positive auto-apply and review answers are cached; misses, errors, and skipped work are not negatively cached.

## 3. Identity boundaries

Source IDs remain authoritative for playback/source operations; they are not global catalogue IDs (`internal/music/music.go`).

| Boundary | Implemented local identity | Enrichment identity |
|---|---|---|
| Logical track | Stable random 32-hex `TrackID`; separate RFC 4122 v4 `UUID` | `TrackID`, `UUID` |
| Artist | Catalog ID hashes normalized artist name; not an MBID | `ArtistID`, `ArtistMBID` |
| Work | No persisted local Work ID | `WorkID` |
| Recording | Advisory metadata hash `RecordingID`; `RecordingVersion` increments when retagging changes it | `RecordingID`, `LocalRecordingID`, `RecordingMBID`, `ISRC` |
| Release | Local album grouping is not release identity | `ReleaseID`, `ReleaseMBID` |
| Release Group | No persisted local identity | `ReleaseGroupID`, `ReleaseGroupMBID` |
| Local file | `FileID` from size + sampled content; `SampleHash` retained | `LocalFileID` |

`ContentHash`, `PCMHash`, and acoustic `Fingerprint` are reserved, not computed. Recording IDs never merge tracks. A moved file inherits a ghost track only when FileID and RecordingID both match; two present copies stay separate.

Filename-derived title/artist is local fallback metadata, never remote evidence. No adapter may copy it into `CandidateIdentity` as provider-observed data. Current adapters populate candidates from responses. TrackID, UUID, LocalFileID, WorkID, and LocalRecordingID are not authoritative matching proof. Recording MBID is not release-group MBID, and local album IDs must not be relabelled as release IDs.

`internal/app/enrichment.go` adapts present Vault tracks to requests. It sends stable identity, title, artist, album, artists, and duration only; local paths and audio bytes are excluded. It merges accepted global IDs both when selecting eligible tracks and when executing tasks.

## 4. Cache

Defaults: `MemoryCache`, TTL 24 hours. Callers may inject another `Cache`, including `DiskCache`.

Key format:

```text
kind + "\x00v1\x00" + TrackID + "\x00" + hex(SHA-256(canonical JSON))
```

The JSON contains kind, complete `Identity`, title, artist, album, sorted artists/aliases/version tags, duration milliseconds, and track number. No path is included. Matching-relevant changes invalidate the key; slice order does not.

Disk cache:

- Version-1 envelope: key, expiry, value; filename is SHA-256(key) + `.json`.
- Default cap `2 << 30` bytes (**2 GiB**); non-positive constructor cap selects it.
- Oversized single items are rejected before storage.
- Atomic temp write, mode `0600`, file sync, close, rename; directory mode `0700`.
- Cap enforced after put by deleting oldest-modification-time `.json` files first, path tie-break.
- Expiry checked on read; successful reads update mtime for recency. Memory cache has TTL but no byte cap.

Cache read failure is audited and network may continue; write failure is audited after the decision. Corrupt JSON is a miss. Eviction runs on put, not continuously.

## 5. Pacing, retry, breaker, offline, cancellation

| Control | Default |
|---|---|
| Retry | 3 attempts; 500 ms base; ×2; 8 s cap |
| Jitter | Factor 0.75–1.25 |
| HTTP | 15 s timeout; 8 MiB body; provider JSON 2 MiB |
| Breaker | 5 failures; 60 s cooldown |
| Pacing | Zero unless `ProviderPolicy.MinInterval` is set |

Pacing reserves start times per **provider name**, not per host. `ProviderPolicy` can override attempts and breaker settings. Production uses 1.1 s for MusicBrainz/LRCLIB, 500 ms for Cover Art Archive, and 350 ms for Commons/Wikidata. These are app defaults, not a claim that every upstream aggregate or concurrency limit is enforced.

Only typed transient and rate-limited errors retry. Transport errors are sanitized as transient. HTTP 404/410 → not found; 429 → rate limited; 502/503/504 → transient; other non-2xx → invalid. `Retry-After` supports seconds and HTTP date; a positive rate-limit delay is honored exactly, without jitter or max-delay clamp, and remains cancelable.

Breaker state is per provider name and counts the final invocation outcome after retries. Transient/rate-limited outcomes count; success/not found/invalid/incomplete reset; cancellation does not count. Cooldown admits one half-open probe; generation guards ignore stale releases.

`SetOffline` is manual. Cache remains usable; a miss records `skipped_offline` and returns `ErrOffline` without network. Context cancellation is checked around admission, pacing, backoff, transport, and provider completion.

## 6. Durable locks, reviews, credentials

`StateStore` is atomically written version-1 JSON with locks and reviews keyed by `kind + "\x00" + TrackID`, plus per-track global identity bindings; files are `0600`, parent directories `0700`. Corrupt state or unsupported versions fail rather than reset.

- Auto-apply fingerprint covers kind, TrackID, data, provenance; lock is saved before cache.
- Any lock blocks later answers for that kind/track. Only a cached answer with the identical fingerprint can be returned.
- A different lock fingerprint is refused; `ClearLock` is explicit unlock.
- Reviews retain data, candidate identity, match evidence, provenance, and creation time. Accept atomically creates the lock, binds confirmed global IDs, and removes the review; reject removes only the review. Save failure rolls back all three changes.
- Bindings cover ArtistMBID, WorkID, RecordingMBID, ReleaseMBID, ReleaseGroupMBID, and ISRC only. Source-scoped TrackID, UUID, LocalFileID, ArtistID, RecordingID, LocalRecordingID, ReleaseID, and ReleaseGroupID are never replaced. Contradictory rebinding is refused.
- Cached reviews retain candidate identity and are backfilled into durable state when state is configured later.
- Locked data is never overwritten by the service. Serialization is in-process only; no cross-process file lock exists.

Production audit output is `audit.jsonl`, capped at 8 MiB with one `.1` backup. The first write/rotation failure is retained and surfaced in the Vault; later events stop rather than silently continuing.

`CredentialStore` seals its provider-keyed JSON through `internal/secret`: Windows DPAPI (current user/machine, musme entropy, no prompt); non-Windows `plain` envelope, which is **not encryption**. Legacy plain JSON is readable; store mismatch and newer envelopes fail. Writes are atomic and private. No active adapter currently consumes credentials. The secret redactor is not automatically wired to enrichment; audit detail is sanitized outcome text, not raw provider errors/queries.

## 7. HTTP security

`HTTPClient` enforces HTTPS except loopback or explicit `allowHTTP`, rejects userinfo/unsupported schemes, supports an optional exact hostname allowlist, and does **not** follow redirects. It applies timeout, Content-Length and streamed body bounds, cancellation, and sanitized transport errors.

Production adapter bases are fixed HTTPS. Tests replace unexported bases with local servers. An arbitrary injected `HTTPDoer` can bypass `HTTPClient`; adapters do not duplicate its checks. Returned artwork URLs are not downloaded or decoded by these adapters.

### 7.1 Source-scoped artist image pool

`Pool` stores records by `(source, artist ID, image ID)`, so identical local artist names or image IDs from different sources cannot collide. Content-hash dedupe is scoped the same way. Records retain creator, license, source page, provider, dimensions, content hash, favorite, recency, local cache path, provenance, and AI-generated status.

The pool performs no discovery or download. Importers must first establish the source and artist identity. Remote record URLs must be HTTPS without userinfo. Cached-byte verification rejects absolute paths, traversal, symlink escape, and hash mismatch. Persistence is atomic with in-memory rollback; old records without a source are rejected rather than guessed.

## 8. Official constraints and adapter reality

| Provider | Implemented | Limits / rights |
|---|---|---|
| MusicBrainz | Exact recording/release MBID JSON endpoints; returned-ID validation; identified UA; first artist/label; summed media tracks | No search/fallback; production pacing 1.1 s. Core CC0; supplementary CC BY-NC-SA 3.0. |
| Cover Art Archive | Exact release endpoint; first front image; `large` or largest numeric thumbnail | No release-group route; unknown author/license stay empty. Art has separate copyright. |
| LRCLIB | `/api/get`; track/artist plus optional album/duration (whole seconds); synced preferred and parsed; identified UA; `Retry-After` | Provider track ID is not authoritative recording proof. Lyrics authorization unverified. |
| Wikidata | Exact MusicBrainz artist relation lookup, then `wbgetentities`; en/zh labels/descriptions, birth date, country-label follow-up | Resolves QID only from an actual validated Wikidata relation URL; missing relation is not found, malformed/contradictory relation is invalid. Live viability NOT_TESTED. Structured data CC0; linked text may differ. |
| Wikimedia Commons | Resolved Wikidata QID, P18, then one `imageinfo` query; 1200 px thumb; creator/license/source/dimensions required | No title search or automatic pool import. Per-file creator/license/source must be honored. |
| Fanart.tv | None | Disabled; official terms research blocked by Cloudflare/403. Credential test key is not enablement. |

Upstream software licenses do not grant rights to downloaded content. No GPL or CC BY-NC upstream implementation was copied.

## 9. Explicit gaps and known limits

- **NOT_IMPLEMENTED**: idle scheduler, network recovery, credential injection, image download/decode, Cinema, artist-media archives, source-file writes.
- **NOT_IMPLEMENTED**: MusicBrainz search/disambiguation, multi-candidate answers, cross-provider merge.
- **NOT_TESTED**: live endpoints, real rate behavior, production DPAPI/cache/state behavior, and real-library matching accuracy. Existing adapter tests use mock servers.
- Cover Art Archive emits only ReleaseMBID in its candidate, so the generic matcher currently keeps its answer at Review.
- Review cache hits can delay another provider attempt until TTL expiry or key change.
- No unsupported accuracy percentage is claimed.

## 10. Verification commands and status

Mock-server package tests and app enrichment tests have been executed during implementation; final consolidated results are recorded in the delivery acceptance report. Live endpoints, production DPAPI/cache/state behavior, and real-library matching remain separate validation gates.

```sh
go test ./internal/enrichment ./internal/secret ./internal/local
go test -race ./internal/enrichment ./internal/secret
go vet ./internal/enrichment ./internal/secret ./internal/local
```

Optional real-library integrity tests (not matching validation):

```sh
MUSME_REAL_LIBRARY="/path/to/library" go test ./internal/local -run '^TestRealLibraryScanEvidence$' -count=1 -v
MUSME_REAL_INDEX="/path/to/old/data" go test ./internal/local -run '^TestRealIndexMigration$' -count=1 -v
```

These do not validate live enrichment. A separate rights-reviewed live test plan is required.
