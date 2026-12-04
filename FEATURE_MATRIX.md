# FEATURE_MATRIX — musme 2.0

**Status vocabulary** (only these words are used):

- **VERIFIED** — implemented and covered by a test or measurement that was run for this matrix.
- **IMPLEMENTED** — real code and real behaviour; not re-measured in this pass.
- **PARTIAL** — some real capability, with named gaps.
- **UI_ONLY** — a surface exists without the capability behind it.
- **NOT_IMPLEMENTED** — no capability.
- **BLOCKED** — cannot proceed on this platform/tree without a prerequisite.

A menu entry, card or switch never makes a row IMPLEMENTED.

## P0 — Audit

| Capability | Status | Evidence / gap |
|---|---|---|
| Source, module and data-flow audit | VERIFIED | `PRODUCT_AUDIT.md`, read against the tree |
| Baseline test run | VERIFIED | `go test ./internal/...` run; i18n failure found and fixed |
| Simplified Chinese catalog complete | VERIFIED | `internal/i18n` catalog test passes after adding 115 keys |
| Cover failure provenance | VERIFIED | `CoverSource` recorded by scan, exposed by `VaultSnapshot`, test `TestCoverProvenance` |
| Cover failure counts on the user's library | VERIFIED | 2026-11-30 isolated real scan: 307 tracks; 301 embedded, 6 none, 0 unreadable, 0 unrecorded; 835 source files unchanged |
| Existing-index cover provenance backfill | VERIFIED | `TestCoverProvenanceBackfillsExistingIndex` re-reads blank provenance/format without changing track IDs |
| Feature matrix | IMPLEMENTED | this file |

## P1 — Design system

| Capability | Status | Evidence / gap |
|---|---|---|
| Light / Dark / System themes | IMPLEMENTED | `settings.Appearance`, MyGo theme, `paletteFor` |
| Album Adaptive theme | VERIFIED | `themePalette` derives restrained shell surfaces from the current cached cover, preserves the Copper action accent, and `TestAlbumAdaptivePaletteKeepsActionAccentAndTextContrast` measures WCAG contrast on both base surfaces |
| Reduced Motion | IMPLEMENTED | desktop preference + `motionSuspended` |
| Performance Mode | PARTIAL | `LowPower` stops decorative work; no 2.0 frame-budget measurement |
| Colour, spacing, radius, type, motion tokens | PARTIAL | `tokens.go` and semantic palette tokens are implemented and consumed by the shared cover shell and segmented control; remaining components still need adoption |
| High contrast | VERIFIED | `applyDesignTheme` strengthens border, muted text and focus; `TestSelectedTextContrast` and adaptive-palette tests keep selected text at ≥ 4.5:1 without changing the Copper action accent |
| Keyboard focus visibility | IMPLEMENTED | shared focus ring tokens; component-level tests exist |
| 20 core components | PARTIAL | 17 implemented, 3 partial; see `COMPONENT_LIBRARY.md` |
| Breadcrumb | VERIFIED | album, artist and playlist trails derive from loaded metadata; `TestAlbumBreadcrumbReturnsToLibrary` exercises navigation |
| One icon set | IMPLEMENTED | `icons.go` |

## P2 — Home

| Capability | Status | Evidence / gap |
|---|---|---|
| Compact Continue Listening | IMPLEMENTED | 208 px card, 140 px cover, real player state; `TestContinueListeningControlsCurrentTrack` |
| Daily Mix | IMPLEMENTED | up to three artists from `Recent`, eight tracks each; `TestHome` |
| Artist Spotlight | IMPLEMENTED | artist of the latest play, their albums; `TestHome` |
| Recently Added | IMPLEMENTED | `local.Home` section, 12-track cap; index-time order |
| Hi-Fi Collection | IMPLEMENTED | scan records `Format`; FLAC/WAV only; `TestHomeLosslessAndRediscoverUseFacts` |
| Rediscover | IMPLEMENTED | library tracks absent from `Recent`, oldest first; same test |
| Listening Journal entry | NOT_IMPLEMENTED | no play timestamps; not faked from `Recent` order |
| Adaptive column layout / max width | IMPLEMENTED | Home content capped by `contentWidth` and centred |
| Technical metrics out of the visual centre | VERIFIED | Home uses direct Playback Details and Lyrics actions; engineering cards removed; `TestHomeShortcutActionsOpenTheirSurfaces` |
| Duplicate welcome copy removed | IMPLEMENTED | one time-of-day greeting plus the real library line |
| All source sections rendered | IMPLEMENTED | generic track/album/playlist shelves; no hard-coded album-only path |

## P3 — Playback centre

| Capability | Status | Evidence / gap |
|---|---|---|
| Shared player state | IMPLEMENTED | `player.Player` feeds bar, stage, queue, notch |
| Cover, title, artist, like | IMPLEMENTED | `ui_player.go` |
| Transport, shuffle, repeat | IMPLEMENTED | `transport` |
| Progress bar | IMPLEMENTED | `scrubber` with preview/commit split |
| Real waveform | NOT_IMPLEMENTED | only live FFT bands exist; no waveform data |
| Truthful quality badge | IMPLEMENTED | `qualityBadge` + signal fields |
| Output device entry | IMPLEMENTED | Settings → Playback and Signal |
| Queue drawer | IMPLEMENTED | `ui_queue.go` |
| Lyrics entry | IMPLEMENTED | bar and Home open lyrics pane |
| Mini player | PARTIAL | notch quick player exists on macOS; no general mini window |
| Always-on-top | PARTIAL | platform window option exists; not exposed as a tested setting in 2.0 |
| Global shortcuts | IMPLEMENTED | space, back/forward, ⌘/Ctrl+F, ⌘/Ctrl+K, media keys |
| Full-screen stage from cover | IMPLEMENTED | `nowPlayingLayer` with morph and reduced-motion fallback |
| Dock crowding at narrow widths | IMPLEMENTED | every required control keeps its 40 DIP target at 880 px, with the progress bar clear of the right group; `TestPlayerBarControlsStayHitSized` |
| Unmeasured quality in the dock | IMPLEMENTED | icon-only Signal entry until a stream reports a real quality; a bordered label only for a measurement |
| Transport with an empty queue | IMPLEMENTED | previous, play and next show disabled instead of ignoring clicks |
| Bar height | IMPLEMENTED | `playerBarHeight` now reads the `playerBarH` token |

## P4 — Enrichment

| Capability | Status | Evidence / gap |
|---|---|---|
| LRCLIB lyrics provider | IMPLEMENTED | `enrichment/lrclib.go` |
| MusicBrainz recording + album | IMPLEMENTED | `musicbrainz.go` |
| Cover Art Archive artwork | IMPLEMENTED | `coverart.go` |
| Wikimedia Commons artist images | IMPLEMENTED | `commons.go` |
| Wikidata artist profile | IMPLEMENTED | `wikidata.go` |
| Provider interface | IMPLEMENTED | typed results, provenance, match decision |
| New-track discovery | VERIFIED | recursive `WatchFolders` coalesces filesystem changes into one rescan; `TestWatchedFolderFindsNewTrack` proves an added file is indexed and reported without a manual rescan; native 2026-11-30 run changed Home from 307 → 308 → 307 when a temporary song was added and removed |
| Automatic queue after deletion | VERIFIED | `TestAutomaticEnrichmentPrunesOnlyTracksMissingAtRefreshStart` removes a track deleted before the library refresh while retaining tracks discovered during that refresh |
| Customer-safe ordinary errors | VERIFIED | `TestSignInFails`, `TestLyricWorkbenchImportFailureHidesFileDetails` and `TestLyricWorkbenchDraftMessagesHideStoragePaths` keep plugin exceptions, parser reasons and internal storage paths out of ordinary customer flows; raw errors remain in logs |
| Ordinary library-update copy | IMPLEMENTED | library options say lyrics, covers, song details and saved information instead of providers, metadata, audit logs and enrichment caches; native library-options inspection completed 2026-11-30 |
| Live folder lifecycle | VERIFIED | folder removal and source close stop their watches; `TestCloseStopsWatchedFolder`; native deletion restored the real library count without a manual rescan |
| Missing lyrics fill | IMPLEMENTED | automatic + manual |
| Missing cover fill | IMPLEMENTED | automatic + Vault action added in P0 |
| Per-word lyric upgrade | PARTIAL | synced lyrics are used when offered; no explicit quality ladder |
| Artist image gallery | IMPLEMENTED | gallery pool, favorites, import |
| Artist / album profile fill | PARTIAL | providers exist; pages show what is available, not a complete profile |
| Next-track prefetch | NOT_IMPLEMENTED | — |
| Incremental scan | IMPLEMENTED | unchanged-file reuse in `scan.go` |
| Parallel work | IMPLEMENTED | bounded file readers; provider calls rate-limited |
| Cache | IMPLEMENTED | disk cache, 2 GB budget, usage display |
| Failure retry | PARTIAL | review retry and next run; no per-track backoff |
| Manual candidate choice | PARTIAL | review accept/ignore; no multi-candidate browser |
| User lock | PARTIAL | bound identity + accepted decisions; no per-field lock UI |
| Offline fallback | IMPLEMENTED | cached answers, explicit offline state |
| Writes to music files | NOT_IMPLEMENTED (by design) | no tag/cue/art writer |
| Paid APIs | NOT_IMPLEMENTED | none used |
| Audio upload | NOT_IMPLEMENTED | never uploaded |
| Repo licence review | PARTIAL | LDDC GPL-3.0, Artist Slideshow GPL-2.0, LRCLIB MIT, musicmeta Apache-2.0 confirmed; no code copied, so no copyleft obligation is introduced |

## P5 — Cinema stage

| Capability | Status | Evidence / gap |
|---|---|---|
| Album mode | IMPLEMENTED | cover-centred Now Playing |
| Artist photo mode | IMPLEMENTED | `artistPortrait` shows verified photos only, from the cached gallery and the provider |
| Lyrics mode | IMPLEMENTED | timed lyrics share the player clock |
| Minimal mode | IMPLEMENTED | `cinemaMinimalID`: cover, title, quiet progress line; no transport; Space and Escape kept; fog and smoke off |
| Artist + Lyrics mix | NOT_IMPLEMENTED | — |
| Photo interval / crossfade | IMPLEMENTED | 12 s per photo, 800 ms crossfade and a slow zoom; reduced motion cuts directly |
| Theme colour from artwork | IMPLEMENTED | `dominantColor` and backdrop |
| Full screen | IMPLEMENTED | stage layer |
| Mini / screensaver | PARTIAL | notch mini player; no screensaver |
| Quick track-change cancellation | IMPLEMENTED | portrait state is keyed by source and artist, so another artist starts at their first photo; `TestArtistPortraitRotatesVerifiedPhotos` |

## P6 — Artist and album pages

| Capability | Status | Evidence / gap |
|---|---|---|
| Artist portrait / banner | PARTIAL | image from provider gallery when present; no banner surface |
| Biography and source | PARTIAL | Wikidata profile provider; UI surface limited |
| Photo gallery | IMPLEMENTED | gallery viewer |
| Local songs / albums timeline | IMPLEMENTED | `ui_artist.go` |
| Artist header at narrow widths | IMPLEMENTED | the photo is 140 px below 900 px, and the tabs replaced a section title that repeated the chosen tab's word |
| Collaborations | IMPLEMENTED | `artistCollaborators`: the other artists credited on the artist's songs, once each, linked when the source has their page; `TestArtistCollaborators` |
| Credits (writer/composer) | NOT_IMPLEMENTED | tags do not carry it into the model |
| Recording versions | NOT_IMPLEMENTED | duplicate identity exists; no version comparison UI |
| Album page, track list, quality | IMPLEMENTED | `ui_album.go` |
| Version comparison | NOT_IMPLEMENTED | — |
| Never disguise unowned tracks | VERIFIED | unavailable tracks render as unavailable; no fake play |

## P7 — Audio

| Capability | Status | Evidence / gap |
|---|---|---|
| AudioBackend abstraction | PARTIAL | player device layer exists; no named backend interface for exclusive modes |
| Windows device selection | IMPLEMENTED | device manager, persistence |
| WASAPI shared | IMPLEMENTED | default endpoint path |
| WASAPI exclusive / bit-perfect | BLOCKED | not verified in this tree |
| Signal path fields | IMPLEMENTED | source/decoded/device distinction; unknown stays unknown |
| Gapless | NOT_IMPLEMENTED | — |
| ReplayGain | PARTIAL | track gain applied; no verified album mode |
| PEQ / AutoEQ | NOT_IMPLEMENTED | — |
| CUE | NOT_IMPLEMENTED | — |
| Fidelity verdicts | PARTIAL | CLEAN/SUSPECT/INCONCLUSIVE/CORRUPTED model exists in docs; not wired to a 2.0 surface |
| Real waveform / spectrum | PARTIAL | spectrum real; waveform absent |

## P8 — Discovery and journal

| Capability | Status | Evidence / gap |
|---|---|---|
| Home rule-based mixes | IMPLEMENTED | `local.Home` builds Daily Mix, Artist Spotlight, Hi-Fi Collection and Rediscover from indexed facts |
| Dedicated discovery playlist engine | NOT_IMPLEMENTED | Home mixes exist; saved discovery rules, Night/Cantonese/film-score collections and personalisation do not |
| Explainable Home mix rules | IMPLEMENTED | Daily Mix names recent artists; Hi-Fi requires FLAC/WAV; Rediscover excludes recent tracks |
| BPM / key / mood | NOT_IMPLEMENTED | no such tags or analysis; must not be invented |
| Listening journal | NOT_IMPLEMENTED | no play timestamps or event log |
| Valid-play threshold | NOT_IMPLEMENTED | — |

## P9 — Motion

| Capability | Status | Evidence / gap |
|---|---|---|
| Hover / selection timing | IMPLEMENTED | 120/160 ms tokens |
| Drawer transition | IMPLEMENTED | queue drawer |
| Shared element cover → stage | IMPLEMENTED | bar cover to stage |
| Inspector / context menu / palette | IMPLEMENTED | native layers |
| Skeleton | IMPLEMENTED | `ui_skeleton.go` |
| Toast | IMPLEMENTED | `c.Toast` |
| Undo | PARTIAL | queue and draft undo paths exist; no general undo |
| No idle frame loops | VERIFIED | `perf_test.go` covers Home, catalog pages with breadcrumbs, Now Playing, retro players, suspension and the static Lab preview; `TestAlbumAdaptivePaletteSettlesAfterTrackChange` verifies the changed palette settles. These measure requested repaints, not GPU frame cost |

## P10 — Settings and lab

| Capability | Status | Evidence / gap |
|---|---|---|
| Categorised settings | IMPLEMENTED | `ui_settings.go` |
| Quality / lyrics / enrichment / library sections | IMPLEMENTED | existing pages |
| Lab with real preview | IMPLEMENTED | `ui_lab.go`, Demo-labelled |
| Lab performance impact | PARTIAL | copy exists; no per-toggle measurement |
| Restore defaults | IMPLEMENTED | scoped reset |
| No fake switches | VERIFIED | enrichment toggles bind to real services; unimplemented DSP has no switch |
| Security gates unchanged | VERIFIED | plugin verification and secret store untouched |

## P11 — Quality and evidence

| Capability | Status | Evidence / gap |
|---|---|---|
| Real screenshots for every surface | PARTIAL | D2–D5 exist; no 2.0 capture set |
| 100/125/150/200% DPI matrix | PARTIAL | earlier 125% stage evidence; 2.0 not captured |
| Light / dark / adaptive | PARTIAL | light/dark natively verified; Album Adaptive implemented and contrast-tested, but the full 2.0 DPI capture set is still absent |
| Behaviour tests for new work | VERIFIED | cover provenance and catalog gate tests added |
| Start-up / memory / CPU comparison | PARTIAL | earlier baselines exist; 2.0 numbers not measured, so none are claimed |
| Audible playback | BLOCKED | evidence gate: no listening session was performed in this environment |

## Release gates

| Gate | Status |
|---|---|
| Test suite green | VERIFIED for the packages run in this pass |
| Windows build | see `RELEASE_ACCEPTANCE.md` |
| SHA256SUMS | see `RELEASE_ACCEPTANCE.md` |
| No file modification | VERIFIED by design: enrichment writes cache only; scan reads |
| Version remains a dev build | VERIFIED; no stable release is claimed |
