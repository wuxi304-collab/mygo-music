# ENRICHMENT_REPO_RESEARCH

Date: 2026-11-29  
Scope: E0–E1 source research for musme Enrichment & Cinema.  
Research root: `C:/Users/wuxi3/Desktop/musme-enrichment-research/`  
Overall status: **PARTIAL**

All 11 requested repositories were inspected at the fixed commits below. All 11 repository clones had zero modified or untracked files at the end of this audit. This report distinguishes source inspection, offline execution, upstream runtime behavior, and content rights. A software license is not treated as permission to use downloaded lyrics, photographs, or artwork.

No local audio, file path, library inventory, or playback history was uploaded during this research. No authentication, geographic restriction, CAPTCHA, or anti-bot mechanism was bypassed.

## 1. Fixed source inventory

| Repository | Inspected commit | Commit date | Software license | musme reuse status |
|---|---|---|---|---|
| `chenmozhijin/LDDC` | `84631e8cd011fcc3f71ca0ae017e2c9758958ffc` | 2025-06-24 | GPL-3.0 | **PARTIAL** — matching lessons only; no commercial-platform adapters copied |
| `AlFarrizi-Studio/Liriqo` | `9511c2449b382379df24b9e8c0bb69968a48a445` | 2026-11-25 | MIT | **PASS** — parser selection and bounded HTTP lessons; reimplement in Go |
| `Rranssu/Myusic` | `fa61e748e259caf7ee08e03902de779944df1446` | 2026-09-20 | MIT | **PARTIAL** — visual reference; identity and request strategy rejected |
| `famesjranko/musicmeta` | `244310bc454f02ddb00385a935f303ede67b7778` | 2026-11-09 | Apache-2.0 | **PASS** — provider/identity architecture reference; reimplement in Go |
| `pkscout/script.artistslideshow` | `2cdd1181db21884caadb8a71f74b6660765f5480` | 2026-11-11 | GPL-2.0-only | **PARTIAL** — gallery state/cache lessons; no addon runtime |
| `laoning666/lyricFlow` | `ef2aef4a615f03e66d9942b6f6ec2d061405befa` | 2026-01-20 | CC BY-NC 4.0 | **PARTIAL** — batch workflow reference; provider adapters and writes excluded |
| `antongpopov/lyrics-downloader` | `bfc36deb39f7c5e206eddfe46fd8f141614bc540` | 2026-10-07 | MIT | **PARTIAL** — candidate and atomic-write lessons; cache location differs |
| `beetbox/beets` | `61ae14e0f7291df1588b300b2ac72072bb697950` | 2026-11-27 | MIT | **PARTIAL** — source audit complete; test execution blocked |
| `saitatter/pylrcget` | `23d7235b77ba9c043091a0cf37ef93a95fd94e73` | 2026-11-19 | MIT | **PARTIAL** — source audit complete; test execution blocked |
| `msitarzewski/AudioPaper` | `c185f432f2598fab3f0e06af6ca7366ff96b45a4` | 2026-10-07 | MIT | **PARTIAL** — artist-pool reference; macOS-only runtime excluded |
| `lokal-music/desktop` | `285646b6ac52d604282cf0ca1a1a2f695d6727ce` | 2026-11-27 | MIT | **PARTIAL** — disambiguation UX reference; Electron excluded |

All 11 requested repositories are now pinned. The commit date is evidence of the inspected snapshot, not proof that a project is healthy. For Artist Slideshow, AudioPaper, and Lokal, maintenance, release, entry-point, and test observations are recorded in `agent-reports/gallery-desktop.md`.

## 2. Executable evidence

| Subject | Command/result evidence | Status | What it proves |
|---|---|---|---|
| Liriqo | `node --test test/*.test.mjs`; exit 0; 82 tests, 82 pass, 0 fail, 0 skipped; 443.0435 ms | **PASS** | The inspected JavaScript parser package passes its offline unit suite |
| LDDC | `py_compile` for `LDDC/core/algorithm.py`; exit 0 | **PASS** | Python syntax only |
| lyrics-downloader | `py_compile` for `lyrics_downloader.py` and `lyrics_downloader_gui.py`; exit 0 | **PASS** | Python syntax only |
| lyricFlow | `compileall -q src tests`; exit 0 | **PASS** | Python syntax/bytecode only |
| lyricFlow | provider tests with `NO_PROXY`/`no_proxy` removed; exit 0; 20 passed, 2 integration tests deselected; 11.92 s | **PASS** | Offline provider unit tests under a normalized test environment |
| lyricFlow | full non-integration suite; exit 2; three collection errors | **BLOCKED** | `mutagen` is absent; scanner/embed/STRM tests did not execute |
| pylrcget | `pytest`; exit 2; five collection errors | **BLOCKED** | `langdetect` and `mutagen` are absent; no algorithm result is inferred |
| beets | lyrics tests; exit 4; `conftest.py` import error | **BLOCKED** | `confuse` is absent; no test executed |
| Artist Slideshow | `compileall` passed with three invalid-escape warnings; no test files found | **PARTIAL** | Python collection only; no Kodi integration |
| AudioPaper | Swift/Xcode unavailable | **BLOCKED** | macOS app and tests cannot run here |
| Lokal Desktop | Four targeted Node test files; 13 passed; one file failed to load | **PARTIAL** | `better-sqlite3` missing prevents complete targeted execution |
| musicmeta | No test command executed in this phase | **NOT_TESTED** | Kotlin/Gradle runtime not validated here |
| Myusic | No test command executed in this phase | **NOT_TESTED** | Visual/source inspection only |

Raw logs:

- `results/liriqo-tests.log`
- `results/pylrcget-tests.log`
- `results/beets-lyrics-tests.log`
- `results/python-source-compile.log`
- `results/lyricflow-compile.log`
- `results/lyricflow-provider-tests.log`
- `results/lyricflow-provider-tests-env-failure.log`
- `results/lyricflow-tests.log`
- `agent-reports/gallery-desktop.md`

A blocked upstream suite is not evidence that the upstream algorithm fails. It is also not evidence that it passes.

## 3. LDDC: matching lessons without copying GPL code

Source evidence: `LDDC/core/algorithm.py`, `LDDC/core/api/lyrics/lrclib.py`.

Reusable design observations:

- Normalize full-width symbols, trim text, and collapse whitespace before comparison.
- Parse artist credits, aliases, parentheses, featured artists, organizations, and separators before scoring.
- Treat Live, Remix, Remaster, Instrumental, and TV-size tags as explicit version evidence. An unmatched version tag must reduce confidence.
- Pair translated/original lines one-to-one by time proximity rather than aligning by list position.
- Generate LRCLIB requests with track, artist, album, and duration; prefer synced text over plain text after matching.

Do not copy:

- GPL-3.0 implementation text into musme.
- Commercial-platform provider/decryption paths.
- Regex-heavy scoring constants before they are measured on musme's library.
- The inspected LRCLIB client's request strategy unchanged: it has a 30-second client timeout and `LDDC/{version}` User-Agent, but no identified contact, explicit pacing, retry policy, or cancellation path in that adapter.

musme conclusion: reimplement normalization, alias expansion, version-tag extraction, and one-to-one line pairing as independently written Go behavior with musme-specific tests.

## 4. lyricFlow: batch workflow reference with excluded provider adapters

Source evidence: `README.zh-CN.md`, `src/main.py`, `src/scanner.py`, `src/metadata_handler.py`, `src/embed_handler.py`, `src/config.py`, `src/providers/base.py`, `src/providers/lrcapi.py`, `src/providers/tunehub.py`, and `tests/`.

Reusable design observations:

- A common provider result separates search identity, lyrics URL, and artwork URL.
- Incremental processing skips files that already have the requested sidecars.
- One album-directory cover is downloaded once and reused for tracks in that directory.
- Lyrics are fetched once and can feed both sidecar and embedded-tag paths.
- Format-specific embedding is isolated for MP3, FLAC, M4A, and Ogg.
- Tag/sidecar writes are configurable; the inspected defaults disable embedded metadata updates.
- Batch statistics distinguish scanned, saved, updated, skipped, and failed items.

Do not copy:

- CC BY-NC 4.0 implementation text or assets.
- TuneHub/commercial-platform aggregation or LrcApi adapters without separate access and rights review.
- Automatic redirect following, unbounded response bodies, and the lack of request cancellation.
- Substring artist/title scoring with a threshold of 30; it can confuse covers, live versions, and namesakes.
- Default folder-name identity inference as authoritative metadata.
- Writes beside original music, non-atomic sidecar writes, or forced replacement of embedded lyrics/art.
- Content-type-or-length image validation as a substitute for real image decoding and format validation.

Test evidence: `compileall` passed. The full non-integration suite is **BLOCKED** by missing `mutagen`. The provider-only file passes **20/20** offline tests after removing a malformed `NO_PROXY`/`no_proxy` value from the test process; the original environment failure remains in `results/lyricflow-provider-tests-env-failure.log`. Two network integration tests were deselected. This is a test-environment normalization, not a product-code change.

musme conclusion: reuse the workflow ideas only. musme keeps enrichment in app cache, uses stable identities, validates real images, and requires explicit authorization before any source-file write.

## 5. Liriqo: bounded transport and evidence-first lyrics selection

Source evidence: `lyrics-parser/src/api.js`, `lyrics-parser/src/index.js`, `lyrics-parser/src/select.js`.

Verified mechanisms worth reimplementing:

- HTTPS/loopback URL checks; redirect rejection.
- Default 15-second timeout; 8 MiB streamed body bound; fatal UTF-8 decoding; JSON-object validation.
- Request deduplication by normalized URL, timeout, and metadata.
- One consumer cancellation does not cancel other consumers; all consumers aborting may cancel upstream.
- At most 128 distinct in-flight requests.
- HTTP 429/503 Retry-After parsing and sanitized errors.
- Parse order covering TTML, QRC, YRC/KRC/LRCX/MRC/WSY/richsync, normalized timed lyrics, then LRC.
- Selection based first on native granular evidence, then canonical provider priority, then stable response order.
- `hasNativeGranular` requires real non-cue, non-instrumental word units, non-phrase granularity, non-empty text, and positive duration.
- Plain lyrics do not displace a richer valid result.
- RichSync starts stay native; word ends derived from phrases are labeled derived.

Do not copy:

- `allowMisfit=true` behavior. musme must expose version mismatch for review instead of silently applying it.
- Provider-specific parsers for YRC/KRC unless real musme demand justifies them.
- Node, npm, or Electron as a musme runtime dependency.

The 82 passing offline tests cover request deduplication, cancellation, timeout/body bounds, Retry-After, Unicode/surrogates, word timing, provider priority, attribution, and fallback. This is the strongest executable parser-package evidence in this research set.

## 6. Myusic: visual reference, not an identity authority

Source evidence: `electron/metadataService.cjs`, `src/utils/colorExtractor.ts`, `src/components/player/NowPlayingScreen.tsx`.

Useful observations:

- Dual-buffer background palette transitions.
- Thumbnail-derived background colors with saturation/brightness scoring.
- A layered now-playing composition using artwork, lyrics, and artist media.

Rejected behavior:

- iTunes lookup takes `results[0]` after artist+album search without identity proof.
- Wikipedia search takes the first hit; artist lookup chains first results.
- LRCLIB falls back to a search result without a musme-grade identity decision.
- Cache keys use artist/album name hashes or truncated base64 artist names, not stable identities.
- Synchronous requests and filesystem cache writes lack musme's cancellation and background-I/O requirements.
- The inspected color path lacks explicit native bitmap release; musme must release decode resources.
- Lyrics and artist requests lack a track-generation guard, so fast song changes can apply stale results.
- Third-party animated artwork and Apple HLS composition are outside musme's approved-source and rights model.

musme conclusion: retain the visual hierarchy idea only. Build a Go-native palette/crossfade path with track generation, cancellation, bounded decode, and explicit bitmap cleanup.

## 7. musicmeta: separate identity confidence from answer completeness

Source evidence:

- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/engine/DefaultEnrichmentEngine.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/engine/ProviderChain.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/engine/ConfidenceCalculator.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/engine/IdentityHelper.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/http/RateLimiter.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/http/CircuitBreaker.kt`
- `musicmeta-core/src/main/kotlin/com/landofoz/musicmeta/http/BudgetedTransientRetry.kt`

Adopted architectural lessons:

1. Cache read precedes identity resolution and provider fan-out.
2. Identity confidence and payload completeness are separate decisions.
3. A supplied identifier that contradicts local metadata remains latched; later name matches cannot erase the contradiction.
4. Recording MBID is not release-group MBID.
5. Provider execution distinguishes success, not found, transient error, rate limit, missing identifier, and open breaker.
6. A provider that was never asked is not a provider that found nothing.
7. Mergeable data collects successful answers; regular data can use first success.
8. Stale/cache-filtered empty results do not create negative cache entries.
9. Circuit-breaker admission occurs next to the call and is abandoned in `finally`.
10. Cancellation does not count as provider failure.
11. Retry only transport failures and 429/502/503/504; respect Retry-After and the enclosing deadline.

Rejected implementation details:

- Do not copy numeric confidence weights without real-library calibration.
- Do not use the inspected rate limiter unchanged: one shared mutex can serialize unrelated hosts despite per-host-looking configuration.
- Do not import Kotlin coroutines or a second runtime into musme.

musme conclusion: this is the primary architectural reference for E2/E3. Implement an equivalent execution ledger and evidence model in Go, with per-provider pacing and context cancellation.

## 8. pylrcget: candidate scoring and metadata fingerprints

Source evidence: `src/lyrics/providers/matching.py`, `router.py`, `lrclib.py`, `src/ui/services/lyrics_match_retry.py`, `src/core/request_pacing.py`, `src/core/lrclib_client.py`.

Verified observations:

- NFKC, case folding, and Unicode word normalization.
- Strict ISRC format validation.
- Fingerprints cover metadata fields capable of changing catalog identity.
- Candidate scoring considers title, artist, album, duration, and track number.
- Live/Remaster/Acoustic/Karaoke/Instrumental mismatches are penalized.
- Router records health, cooldown, cancellation, and provider execution.
- LRCLIB adapter retains provider track ID, score, method, remote metadata, duration, ISRC, and diagnostics.
- Process-wide cancellable pacing is checked during waits.

Do not copy:

- The HIGH/MEDIUM/LOW/REJECT thresholds (80/60/35) without musme measurement.
- Progressive relaxation to title-only automatic application.
- The challenge solver or any anti-bot behavior.

The inspected package could not collect tests because `langdetect` and `mutagen` are missing. Its source audit is complete for the listed paths; runtime quality remains **BLOCKED**.

## 9. beets: query expansion and duration sanity checks

Source evidence: `beetsplug/lyrics.py`.

Reusable observations:

- Generate alternate artist/title search pairs, including featured-artist removal and carefully bounded title cleanup.
- LRCLIB candidate search can precede the direct `/get` route.
- Compare duration and prefer synced candidates only after identity plausibility.
- The final non-empty LRC timestamp should not exceed track duration.
- Synced text can degrade to plain text when necessary.

Do not copy:

- Unmeasured duration tolerance or scoring constants.
- Beets' plugin/runtime architecture.
- Any assumption that a first search result is correct.

Targeted tests did not start because `confuse` is absent in the environment. Status remains **BLOCKED**.

## 10. lyrics-downloader: conservative source checks and atomic writes

Source evidence: `lyrics_downloader.py`, `lyrics_downloader_gui.py`.

Reusable observations:

- Identified User-Agent with version and repository URL.
- Direct LRCLIB `/get`, then `/search`, with duration and synced-text preference.
- MusicBrainz pacing at 1.1 seconds.
- Retry-After handling and bounded backoff.
- Temporary `.part` file plus atomic replacement.
- Cover Art Archive release-group matching requires a high score and exact normalized title; iTunes fallback requires exact artist and album and explicit opt-in.

Do not copy:

- Default writes beside original music. musme writes enhanced data to its app cache unless the user explicitly authorizes tag/sidecar changes.
- Unmeasured tolerance values or a 30-day negative-cache lifetime without musme evidence.

Both Python entry files compile. No behavioral test result is claimed.

## 11. Artist Slideshow, AudioPaper, and Lokal Desktop

Detailed source evidence is in `agent-reports/gallery-desktop.md`.

### Artist Slideshow

Adopt the distinction between cached display, ongoing enrichment, artist change, fallback, user override, pause, and cleanup. Reject whole-artist-directory eviction, filename-substring deduplication, first-result artist fallback, synchronized-list assumptions, and embedded third-party API keys. GPL-2.0-only code is not copied.

### AudioPaper

Adopt the separation of durable artist pool, per-play selection, presentation generation, and network budget. Persist shown recency; cap each artist pool; use unseen/least-recently-shown candidates; retain attribution; bound downloads and cache bytes. Reject normalized artist-name pool keys because same-name artists can share a pool. musme must key pools by Artist ID. The macOS app, Vision pipeline, wallpaper integration, and Swift tests are not reused.

### Lokal Desktop

Adopt explicit namesake disambiguation and manual photo/bio choices. Require catalogue proof before applying external logos or visuals. Reject Electron and single-result automatic identity resolution. The targeted Node run was partial: 13 tests passed, but the artist-visuals file could not load because `better-sqlite3` is absent.

## 12. Official provider constraints verified for E2

| Provider | Verified constraint | musme decision | Status |
|---|---|---|---|
| MusicBrainz | Meaningful app/version User-Agent with contact; default average 1 request/s per source IP; 503 on excess | Identified UA, global per-provider pacing, no synchronous bursts | **PASS** for specification; implementation **NOT_TESTED** |
| Cover Art Archive | Release and release-group endpoints; thumbnails; images retain separate copyright | Resolve release identity before artwork; preserve attribution | **PASS** for specification |
| LRCLIB | Identified User-Agent; `/api/get` requires track and artist, album/duration improve matching; honor Retry-After | Exact provider route plus bounded transport and jitter | **PARTIAL** — access/rate verified, content rights unresolved |
| Fanart.tv | Official docs/terms attempts returned Cloudflare/403 | No key copied; provider disabled pending terms verification | **BLOCKED** |
| Wikimedia Commons | Meaningful UA/contact; concurrency at most 3; anonymous identified limit about 200 requests/min; honor 429/503 Retry-After | Bounded concurrency and per-host backoff | **PASS** for specification |
| Wikidata Query Service | v2 SPARQL endpoint; 60-second backend timeout; anonymous aggregate limits and concurrency bounds | Small, purpose-built queries; no polling | **PASS** for specification |

Data-license distinction:

- MusicBrainz core data is CC0.
- MusicBrainz supplementary data is CC BY-NC-SA 3.0.
- Cover art is not licensed as part of the MusicBrainz dataset.
- Wikidata structured data is CC0; linked text can have other licenses.
- Commons media requires per-file creator/license/source records.
- LRCLIB lyrics content authorization is **NOT_TESTED/unverified**.
- Fanart.tv content terms are **BLOCKED**.

Official references consulted:

- https://musicbrainz.org/doc/Development/Rate_Limiting
- https://musicbrainz.org/doc/Cover_Art_Archive/API
- https://musicbrainz.org/doc/About/Data_License
- https://lrclib.net/docs
- https://www.mediawiki.org/wiki/API:Etiquette
- https://www.wikidata.org/wiki/Wikidata:SPARQL_query_service/Wikidata_Query_Service_User_Manual

## 13. Cross-repository decisions for musme

| Requirement | Selected approach | Rejected shortcut |
|---|---|---|
| Stable identity | Existing local TrackID plus optional canonical UUID; separate Artist/Work/Recording/Release/Release Group/File IDs | Rename TrackID to look like a UUID; use recording MBID as release-group ID |
| Lyrics match | Artist/title/album/duration evidence, aliases, version tags, recording identifiers, retained candidate evidence | Title-only automatic application; first search result |
| Lyrics quality | Native word timing outranks line timing; derived ends labeled; locked lyrics preserved | Treat a word-sync flag as proof; richer invalid result displaces valid result |
| Provider execution | Per-provider outcome ledger, pacing, bounded retries, breaker, cancellation, offline state | Missing provider treated as NotFound |
| Artwork | Exact release identity before candidate selection; user lock and provenance | Replace correct low-res release art with a different release's HD image |
| Artist media | Per-Artist-ID pool, creator/license records, recency, exclusions, local additions | Pool by artist name; random unrelated image; generated real-person photo |
| Cache | App cache by default, bounded bytes, atomic writes, no negative cache for skipped work | Write original tags/sidecars without explicit permission |
| Presentation | Cached art first, async enrichment, stale-result cancellation, bounded decode | Block UI/audio on network or image decode |
| Tests | Real-library false-positive and false-negative measurements before thresholds | Copy upstream weights and call them validated |

## 14. Phase status

- Repository pinning and license inspection: **PASS** — all 11 requested repositories pinned; all clones unmodified.
- musme integration-seam mapping: **PASS** — local identity, lyrics parsers, secret store, plugin permissions, artwork cache, stage, artist/album pages, and Vault were inspected in current musme source.
- Official provider access/rate specification: **PARTIAL** — Fanart blocked; LRCLIB content rights unresolved.
- Executable upstream validation: **PARTIAL** — Liriqo 82/82 and lyricFlow provider 20/20 PASS; several projects blocked or not tested.
- Code reuse approval: **PASS** for independently reimplemented mechanisms only; no whole application or unlicensed content adopted.
- E1 overall: **PARTIAL**.

E2 may proceed with MusicBrainz, Cover Art Archive, LRCLIB, Wikimedia Commons, and Wikidata behind opt-in, evidence, cache, rate, cancellation, and rights controls. Fanart.tv remains disabled. lyricFlow's provider adapters and CC BY-NC code are excluded.
