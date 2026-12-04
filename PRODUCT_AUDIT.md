# PRODUCT_AUDIT — musme 2.0

**Date:** 2026-11-29
**Audited tree:** `C:\Users\wuxi3\Desktop\musme`
**Branch at audit start:** `musme/fidelity-audio-r0-r1-r3`, HEAD `b295dba`
**Runtime:** Go + MyGo native `ui`, Windows/amd64, no cgo, no Electron/WebView.
**Method:** read the actual source, run the existing tests, build the app, and compare the result with the previous design and audio documents. Nothing below is inferred from a README claim.

## 1. Baseline state before this work

| Check | Result |
|---|---|
| `go test ./internal/...` | **FAIL** — `internal/i18n` reported 115 strings with no Simplified Chinese translation, all added by earlier uncommitted UI work. Every other package passed. |
| Working tree | 77 files modified/untracked before this audit. The tree is not a clean release baseline. |
| `go test ./internal/local` | PASS |
| `go test ./internal/player` | PASS |
| `go test ./internal/enrichment` | PASS |
| Existing screenshots | `design-evidence/` holds D2–D5 captures; no 2.0 captures exist yet. |

The translation failure was fixed in this pass. The catalog test now passes. This matters because it is the first real quality gate the product has: without it, a Chinese UI silently mixes English strings.

## 2. Actual module map

```text
main.go
└─ internal/app            native views, routes, settings, enrichment orchestration
   ├─ internal/local       folder scan, index, catalog, vault, lyrics reader
   ├─ internal/player      queue, decode, output, metrics, cache, fading
   ├─ internal/music       source-neutral track/album/artist model
   ├─ internal/lyrics      LRC, enhanced LRC/QRC/Folia, TTML parsers
   ├─ internal/enrichment  provider service, matching, cache, identity, gallery
   ├─ internal/plugin      moejs plugin runtime and permissions
   ├─ internal/secret      platform secret store
   ├─ internal/fidelity    source integrity evidence
   ├─ internal/speech      captions
   └─ internal/i18n        English keys and Simplified Chinese catalog
```

253 Go files under `internal/`. The UI is one package (`internal/app`) of roughly 37,600 lines, which is the main structural cost: components, pages, state and platform glue share a package, so reuse depends on discipline rather than the compiler.

## 3. Home page audit

This is the page the request names first, and the code confirms the complaints.

| Finding | Evidence | Consequence |
|---|---|---|
| Duplicate welcome copy | `internal/app/ui_pages.go:81` `listeningHomeHeader` renders all three of “Good evening — back to musme”, “Welcome back to musme” and “Let good music be heard in a better state.” | The first screen spends its strongest position saying nothing about music. |
| Oversized hero | `continueListening` gives the card `MinHeight(248)` and a 168 px cover, `Grow(1)` across the page | On a 1440 px window it occupies most of the first viewport even with no track playing. |
| Technical audit in the visual centre | `homeShortcuts` renders two 292 px cards (“Signal Path”, “Lyrics Lab”) beside the hero | Signal metrics outrank albums; the request explicitly forbids this. |
| Small type in places | 9.5–11 px labels inside those cards | Fails comfortable reading at 100% and worse at 125%. |
| No content width cap | `ui.Column(c).PaddingX(12)` inside a full-width scroll; only grids cap card size | At 1920 px and above the page stretches rather than composing. |
| Only two album shelves | `homeAlbumShelf` reads only the `Recently Added` and `Featured Albums` sections, and `Recently Added` is capped at 20 tracks (`homeRows`) | A large library shows at most 20 albums, so “most of my covers are missing” is partly a shelf-model problem, not only a data problem. |
| No Daily Mix / Spotlight / Hi-Fi / Rediscover | No code path builds them from the local catalog | The requested music-first home does not exist yet. |
| Listening Journal absent | No journal route; `library.Recent` is an order-only list with no timestamps | Daily/weekly/monthly statistics cannot be truthful yet. |

## 4. Cover audit — why covers are missing

The request requires causes to be separated before any bulk download. The old code could only say “cover: true/false”, which conflates every cause below. This pass adds provenance (`embedded`, `sidecar`, `none`, `unreadable`, or empty for an old index) at scan time, exposes it in the Vault inspector and the Covers metric, and adds a real “Find Missing Covers” action that runs the existing artwork provider only for tracks the index says have no art.

| Possible cause | How the code can now identify it | Current state |
|---|---|---|
| The file has no artwork | `CoverSource == "none"` | Recorded on the next scan |
| Embedded artwork exists but cannot be decoded | `CoverSource == "unreadable"`; `keepCover` returns empty after `inspectCover` fails | Recorded; the file remains untouched |
| A sidecar was not matched | Sidecar matching is `chooseSidecar` in `scan.go`; valid same-name, `cover`, `folder`, `front`, `album` files in JPG/PNG/WebP are accepted | Recorded as `sidecar`; unmatched folders show `none` |
| Cache file was deleted or moved | `coverKept` checks the path; a missing file forces a re-read instead of a blank card | Self-heals on rescan |
| Image decoding fails at display time | `artOf`/`decodeImage` return an error; the artwork cache stores `failed` | Not yet surfaced in the Vault; the card falls back to the placeholder |
| Data association is wrong | Album images are taken from the first track with art (`finishAlbum`), track images from their own entry | Not a known defect; album-level sharing is intentional |
| Online artwork was never fetched | Vault count of tracks without art; enrichment artwork task | Available via **Find Missing Covers** |

Current-tree follow-up, measured on 2026-11-30: the installed version-5 index holds 307 tracks (238 FLAC, 50 MP3, 19 M4A). Of these, 301 have a cover or sidecar reference and six have neither; every referenced cache/sidecar file exists. All 307 existing records have blank `CoverSource` and `Format`, so this installed index cannot yet classify them. An isolated scan into a temporary cache re-read all 307 tracks and classified **301 embedded, 0 sidecar, 6 none, 0 unreadable, 0 unrecorded**. The six confirmed coverless files are 胡歌 — 逍遥叹, Disney/Shakira — Zoo, ZxKAI&SLXUGHTER — NO BATIDÃO (Explicit), 山内惠介 — この世は祭り, 拾光里 — 一直下雨的星期天 (拾光里Remix), and 松原健之 — 愛が泣く 日本海. The scan verified all 835 source files unchanged in size and modification time. This separates absent artwork from extraction failure; native display-time decoding still requires screenshot verification and is not claimed here.

Also fixed: an older index without provenance is re-read once on the next scan (the same path already used when a kept cover file is gone), so the explanation arrives without discarding stable track IDs.

## 5. Component and duplication audit

| Area | Finding |
|---|---|
| Album card | `albumCard` (`ui_album.go:324`) and `coverCardWithOptions` (`ui_pages.go`) both implement a lifting cover with a play affordance. They differ in menu and like behaviour. This is the largest duplication to remove in P1 follow-up. |
| Section title | `section`, `browseTitle` and ad-hoc rows implement three heading treatments. The new `heading`/`section` now take type/spacing tokens, but the browse title still has its own margins. |
| Segmented controls | `segmented` in `ui_kit.go` draws an AppKit-style control; other pages use pill rows (`homeShelf`, enrichment kinds). Both are legitimate but the choice is not documented at call sites. |
| Signal | `signalFields`/`signalPopover` are one source of truth, and Home duplicates a four-field summary inline. That summary should call the same field filter. |
| Skeletons | `ui_skeleton.go` has page, track and playlist skeletons; not all pages use them (`empty` is used instead in some error paths). |
| Icons | `icons.go` is one set; no second icon library. Good. |
| Theme | `paletteFor` is one palette; `useAccent` maps it into MyGo. Hard-coded colours still exist in `segmented` and the liked-page gradient. Those are the remaining token violations. |

## 6. Playback and audio audit

The playback core is real and must not be rewritten: queue, decode, seek, fade, cache, metrics and device selection all have tests. The audit only records what is and is not proven.

| Capability | Status | Evidence |
|---|---|---|
| Decode MP3/FLAC/OGG/WAV/M4A/AAC | IMPLEMENTED | `internal/player`, existing tests |
| Queue, seek, repeat, shuffle, fade | IMPLEMENTED | player tests |
| Output device selection | IMPLEMENTED (Windows path patched, see `WASAPI_EXCLUSIVE_VALIDATION.md`) | device enumeration tests |
| Real signal fields | IMPLEMENTED | `metrics.go`, `ui_signal.go`; unknown stays unknown |
| Gapless | NOT_IMPLEMENTED | queue ends call `Next`; no pre-roll |
| ReplayGain | PARTIAL | tags read and gain applied; no album-gain mode verification |
| PEQ / AutoEQ | NOT_IMPLEMENTED | no DSP chain |
| WASAPI exclusive / bit-perfect | BLOCKED | no verified exclusive-mode path in this tree |
| Real waveform | NOT_IMPLEMENTED | `Levels()` supplies live bands; the scrubber draws those, never a fake waveform |
| CUE | NOT_IMPLEMENTED | no sheet parser |

No new audio switch was added in this pass, and none will be added before the lower layer exists.

## 7. Enrichment audit

The engine is substantially real, not a UI shell:

- providers: LRCLIB, MusicBrainz (recording and album), Cover Art Archive, Wikimedia Commons, Wikidata;
- rate limits per provider, disk cache with a 2 GB budget, audit log, review queue, offline mode, metered-network pause, battery/idle gating;
- automatic pass for new tracks, idle maintenance, artist-image gallery pool;
- no audio upload and no tag writing.

Gaps: no next-track prefetch, no candidate gallery for lyrics/artwork beyond the review decision, no per-track retry backoff, and the UI review queue shows at most eight items. `ENRICHMENT_ENGINE.md` records these as PARTIAL.

## 8. Documentation vs reality

The repository already contains strong evidence documents (`RELEASE_ACCEPTANCE.md`, `AUDIO_ENGINE_ACCEPTANCE.md`, `BIT_PERFECT_TEST_REPORT.md`, `ENRICHMENT_REPO_RESEARCH.md`). The gap is not honesty in those files; it is that they describe earlier iterations and some of their “PASS” results predate the current uncommitted tree. The 2.0 matrix therefore uses its own status vocabulary and re-tests the specific behaviours it claims.

## 9. Priorities

1. **P0 (this pass):** unblock the test gate; make cover failures explainable; record the real state.
2. **P1 (this pass, partial):** tokens, typed roles, component inventory; migrate duplicated cards next.
3. **P2 (done in phase 2):** Home now renders every source section as a shelf, with rule-based Daily Mix, Spotlight, Hi-Fi (scan-recorded container) and Rediscover. The Journal remains out because no play timestamps exist. The Signal/Lyrics rail is compacted but not yet moved below the shelves.
4. **P4 (next):** prefetch, retry, and candidate selection on top of the existing service.
5. P3/P5/P6 after the Home data model is stable, then P7/P8/P9/P10, then P11 evidence.

## 10. Rollback

Every phase is a separate commit on `musme/2.0`. `git checkout <phase>^` restores the previous phase. The audited starting point is `b295dba` plus the pre-existing uncommitted changes, which are preserved rather than rewritten.

## 11. Current-tree follow-up (2026-11-30)

| Check | Result |
|---|---|
| New files while running | Recursive folder watches coalesce filesystem hints into one rescan. A native temporary-file probe changed Home from 307 → 308 → 307 without a manual rescan; the probe file and its ghost index record were removed afterward. |
| Selected-state contrast | The light Copper accent measured 3.98:1 on the selected surface. A separate `onSelection` token now preserves the action accent while keeping selected text at or above 4.5:1 in light, dark and adaptive palettes. |
| Idle repaint regressions | Home, catalog pages with breadcrumbs, Now Playing, retro players, suspension and the static Lab preview have deterministic requested-frame tests. Album Adaptive verifies that a track change settles without another repaint loop. These tests do not measure GPU frame cost. |
| Automatic queue lifecycle | A track deleted before the refreshed snapshot no longer blocks automatic enrichment forever. `TestAutomaticEnrichmentPrunesOnlyTracksMissingAtRefreshStart` proves only IDs already pending when the refresh began are pruned; IDs discovered during the refresh remain queued. |
| Customer-visible technical noise | Sign-in failures, lyric import/save/load/apply/export failures, saved draft paths, ordinary library-update status, lyric-tool explanations and caption-model descriptions now use customer language. Raw sign-in and lyric-workbench errors stay in logs; explicit quality, source and security details remain available. Three focused regression tests passed with `-count=5`. |
| Verification after these changes | `go test ./internal/...`, `go tool mygo vet .` and `git diff --check` pass. The Windows/amd64 dev binary was rebuilt and restarted; native Music Library and expanded update options were inspected with the real 307-track library. Playback was left paused. |
| Verification | `go test ./internal/...`, new targeted tests with `-count=5`, and `go tool mygo vet .` pass. The Windows/amd64 test binary was rebuilt and the native Home/Lab surfaces were reopened successfully. |
| Remaining limits | Native `MYGO_FRAME_STATS` capture for the new surfaces, race testing (no cgo/gcc toolchain), candidate pickers, full-track waveform peaks, and the earlier unexplained one-time empty-window observation remain open. |
