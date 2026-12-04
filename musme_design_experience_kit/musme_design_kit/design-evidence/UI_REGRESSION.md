# musme Design & Experience — UI Regression

**Status:** Current branch `musme/design-experience`, HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; remediation remains uncommitted and the verified build has `vcs.modified=true`. Current tests, Windows/amd64 rebuild and screenshots passed; release acceptance remains **PARTIAL / BLOCKED** for untested native/hardware/listening gates. Historical D0–D5 rows retain their original binary and method boundaries.
**Rule:** A green build or unit suite is not a native visual acceptance result. Runtime claims below name the actual view, input and observed state; headless raster coverage is not physical DPI evidence.

## 1. Historical automated baseline

The baseline binary is absent. Its recorded size/hash below cannot be independently reverified and must not be conflated with the D5 baseline.

| Check | Command | Result |
|---|---|---|
| Internal behavior suite | `go test ./internal/...` | PASS — 9 packages |
| MyGo stored-value/goroutine checks | `go tool mygo vet .` | PASS — exit 0, no findings |
| Windows native build | `go tool mygo build -platform windows/amd64 -skip-installer` | PASS — 29,762,560 bytes |
| Baseline binary SHA-256 | `sha256sum build/windows-amd64/musme.exe` | `496e1457175a5d11be8addcd2a7c43755779672e01a0b736e909acd9e85b9549` |

The app suite took 60.300 s in this run. Existing performance and frame-budget evidence remains in `PERFORMANCE_PROFILE.md`; this UI iteration must not silently invalidate it.

## 2. Captured baseline

| Surface | Evidence | State |
|---|---|---|
| Empty library home | `design-evidence/baseline/home-empty.png` | Isolated runtime, no library selected |
| Empty home accessibility tree | `design-evidence/baseline/home-empty-accessibility.txt` | Native labels and controls captured |
| Experimental settings | `design-evidence/baseline/lab.png` | Existing three toggles, light theme |
| Supplied populated home | `musme_design_experience_kit/musme_design_kit/references/home-before.png` | Reference only |
| Supplied Lab | `musme_design_experience_kit/musme_design_kit/references/lab-before.png` | Reference only |

The baseline app was stopped after capture. Runtime configuration was isolated under `%TEMP%/musme-design-baseline.r5ePpd`; the installed application and music files were not intentionally modified.

## 3. Current runtime matrix and evidence boundary

Each applicable row needs a screenshot and a written result. **NOT_TESTED** is not PASS. Current PNGs live in `musme_design_experience_kit/musme_design_kit/design-evidence/d5/`, not only in repository-root `design-evidence/`.

| Surface | Light | Dark | 1280×800 | 1440×900 | 1920×1080 | Headless 1.25×/1.5× | Native/system DPI |
|---|---|---|---|---|---|---|---|
| Home / empty | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED |
| Home / populated | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED |
| Song list | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED | NOT_TESTED |
| Playback stage | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS — same dark Stage reused only at 1.5× | Historical native 125% only; current native and 150%/200% NOT_TESTED |
| Signal inspector | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED |
| Vault / audit | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED | NOT_TESTED |
| Command palette | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED | NOT_TESTED |
| Lab | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | HEADLESS PASS | NOT_TESTED | NOT_TESTED |

`HEADLESS PASS` means a deterministic `ui.NewTester` capture with substantive anchors, nonzero bounds, opaque center pixels and no horizontal semantic overflow. Current inventory is 48 primary rows / 48 unique hashes, 20 supplemental rows / 20 unique hashes, and 12 DPI rows / 11 unique hashes: **80 rows / 79 unique hashes**, all dimensions and hashes verified. The single duplicate is intentional Stage dark-stage reuse across themes only at the 1.5× headless scale; the 1.25× Stage pair has distinct hashes.

The 1.25×/1.5× files use `ui.Tester.SetScale`; they are raster coverage, not physical-display/system-scaling tests. Native 125% Stage with real decoded audio and synthetic timed LRC remains historical. Native 150%, native 200%, native focus/resize and the remaining surface/DPI matrix are NOT_TESTED.

### Historical D5 matrix (48/46)

The old record had 48 captures / 46 unique hashes. Stage 1440×900 and 1920×1080 each had byte-identical light/dark pairs. At 1280×800 exactly five pixels differed by one in one channel: `(696,248)` red, `(373,256)` green, `(675,263)` red, `(405,276)` blue and `(109,327)` red. It did not establish Stage theme separation and is not the current inventory.

## 4. Historical interaction regression

The rows preserve the D2–D5 interaction record. The current internal suite passed and new UI regressions passed `-count=5`; that does not turn native gesture/window-manager observations into PASS.

| Behavior | Procedure | Required observation | Status |
|---|---|---|---|
| Navigate home | Click Home from another route | Home renders, player state unchanged | AUTOMATED PASS — compact navigation changes route; native NOT_TESTED |
| Empty library | Open home with no folders | One add/browse action; no invented counts | PARTIAL — baseline captured; D2 not-scanned/no-folder states covered |
| Continue listening | Play a real track, return home | Real cover/title/progress; continue uses same queue | AUTOMATED PASS — real player track/position and Resume/Pause actions; audible/native NOT_TESTED |
| Favorite | Click favorite on current track | Stable track ID stays liked after route change | AUTOMATED PASS — D2 recent card requests its stable ID; native NOT_TESTED |
| Seek click | Click a point on player progress | Position commits near the clicked fraction | AUTOMATED PASS — `TestD5ProgressClickCommits`, `-count=5`; native gesture NOT_TESTED |
| Seek drag/cancel | Drag preview, release outside/cancel | Preview may move; committed position does not | AUTOMATED PASS — `TestScrubSeeksOnRelease`; native gesture NOT_TESTED |
| Keyboard seek | Focus progress, use arrows/Home/End | Position changes by the declared step/bounds | AUTOMATED PASS — `TestD5ProgressKeyboardBounds`, `-count=5`; native keys NOT_TESTED |
| Queue | Open drawer, jump, right-click, remove/move/clear | Shared current track; invalid current-row edits refused; duplicate enqueue suppressed | AUTOMATED PASS — open/close/focus/backdrop/jump/actions/removal rules, `-count=5`; native gesture NOT_TESTED |
| Volume | Change volume independently | Volume changes without opening device/quality UI | AUTOMATED PASS — Signal/volume exclusivity preserves level; native gesture NOT_TESTED |
| Signal truthfulness | Open quality with known and unknown fields | Known values shown; missing values read Unknown | AUTOMATED PASS — pre-decode, measured, remote and visible-field tests; native DPI/audio NOT_TESTED |
| Output selection | Click Signal → Output Settings | Existing Settings → Playback endpoint selector opens | AUTOMATED PASS — real click sets playback settings route; native window NOT_TESTED |
| Lyrics seek | Click a valid lyric timestamp | Player seeks and current line relocates immediately | AUTOMATED PASS — `TestD5LyricClickSeeksAndRelocates`, `-count=5`; native gesture NOT_TESTED |
| Lyrics fallback | Edit a word-timed line | Edited line uses line timing; original word timings remain unchanged | AUTOMATED PASS — `TestLyricDraftClearsWordTiming`, `-count=5`; native NOT_TESTED |
| Lyric draft | Edit, preview, audition, undo, apply and discard | Preview leaves player copy untouched; apply/discard remain in memory; audition seeks | AUTOMATED PASS — D3 draft/tools tests, `-count=5`; no file/tag writer |
| Vault filter | Click metric/availability and search | Filtered list matches metric definition; selected evidence follows the row | AUTOMATED PASS — metric/search/availability/evidence tests, `-count=5`; native NOT_TESTED |
| Vault audit | Run, cancel, retry; deliver obsolete completion | Progress visible; cancel stops loading; old completion cannot replace snapshot | AUTOMATED PASS — `TestVaultCancelAndRetry`, `TestVaultRejectsObsoleteAuditCompletion`, `-count=5` |
| Vault export | Export selected JSON report | Stable keys and selected path only; no indexed music mutation | AUTOMATED PASS — `TestVaultExportReport`; local no-write manifest test PASS |
| Command palette | Ctrl+K, type, arrows, Enter, Escape | Real local action runs; one debounce; stale replies rejected | AUTOMATED PASS — Lens command/search/stale/rebuild tests, `-count=5`; native focus restoration NOT_TESTED |
| Lab persistence | Toggle, save and reload settings | Value persists and takes effect without touching audio files | AUTOMATED PASS — `TestD5SettingsRoundTrip`, `-count=5`; native restart NOT_TESTED |
| Lab rollback | Restore defaults | Only documented experimental settings reset | AUTOMATED PASS — volume/device/offset preserved, `-count=5`; restart persistence NOT_TESTED |
| Compact width | Resize below 960 px | No page-level horizontal overflow; required controls remain | AUTOMATED PASS — 900×700 Home/Signal and 640×800 preview-first Lab; native resize NOT_TESTED |
| Reduced motion | Enable OS reduce motion, Energy Saver, hide or minimize | Nonessential stage movement and frame requests stop | Current automated suite PASS for tested reduced-motion behavior; `reducedMotion` includes `LowPower`, `windowHidden` and `windowMinimized`; Tilt uses `sparksEnabled(c)`; native hidden/minimized states NOT_TESTED |

## 5. Layout and accessibility gates

For every changed surface, verify all of the following rather than judging the screenshot alone:

1. Measure the native window's logical width/height and DPI; do not infer CSS pixels from a bitmap.
2. Assert no horizontal page overflow at 1280, 960 and below 960 logical px.
3. Measure required control hit boxes; minimum target is 40×40 logical px unless the platform control is larger.
4. Tab through the surface. Focus must be visible, ordered and never trapped.
5. Check long titles, missing covers, zero results, offline tracks, unknown signal fields and error states.
6. Stop animations before acceptance screenshots and assert the surface is fully opaque/visible.
7. Confirm no decorative/runtime tool element is present in the saved screenshot.
8. Re-open transient surfaces after navigation to catch stale handles, duplicate timers and lost focus.

## 6. Historical performance regression

Historical D5 compared baseline `a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382` (recorded 29,762,560 bytes) with then-current `66e16463e8d0a3ea0bbc8fe65e49895f412fb2abc83eb01d03fbd3122b11d8ac` (30,115,328 bytes) on the same Windows host, native 60 Hz cap and isolated profiles. The baseline binary is now absent and cannot be reverified; the package-root then-current binary is not the present rebuild. The real library supplied 828 files / 8,909,986,330 bytes. All values below are preserved historical measurements recomputed from raw frame, process and playback records; none is current performance validation.

| Scenario | First visible ms B/C | CPU after visible s B/C | Working-set peak MiB B/C | Active frame p95 ms B/C | Final 10s idle frames B/C | Playback |
|---|---:|---:|---:|---:|---:|---|
| Cold | 378.3 / 222.3 | 1.72 / 1.66 | 355.25 / 334.09 | 3.30 / 2.10 | 0 / 0 | NOT_TESTED |
| Warm | 196.6 / 196.3 | 0.84 / 1.00 | 351.26 / 310.29 | 1.60 / 1.80 | 0 / 0 | NOT_TESTED |
| Idle | 175.1 / 174.9 | 0.89 / 0.94 | 336.42 / 325.69 | 2.10 / 2.00 | 0 / 0 | NOT_TESTED |
| Playback | 199.3 / 175.0 | 3.05 / 2.55 | 373.40 / 353.87 | 1.50 / 1.30 | 20 / 20 (2 fps) | PASS — 93/93 device-open, 0 underruns |

The active target is p95 ≤16.7 ms, not maximum latency. Playback maxima were 18.20 / 18.40 ms; post-startup p95 was 1.10 / 1.10 ms. Heap peaks were 152.47 / 132.22 MiB and position advanced 92.01 / 92.00 s in 90 s scenarios. Cold/warm/idle produced no rendered frame in their final ten seconds.

A separate controlled native 125% DPI Stage run opened Now Playing immediately on window readiness, played one copied real song with a temporary 180-line synthetic LRC, and excluded startup/opening frames:

| Stage | Sampled frames | p50 ms | p95 ms | Max ms | Playback samples | Underruns |
|---|---:|---:|---:|---:|---:|---:|
| Baseline | 7,212 | 0.5 | 1.1 | 8.6 | 43/43 device-open | 0 |
| Historical current | 7,104 | 0.5 | 1.1 | 7.9 | 43/43 device-open | 0 |

The historical current native accessibility tree and screenshot showed `Die alte Norne`, playing transport, Stage controls and `Stage frame budget line 016` at about 0:14. An earlier current run that never opened Stage was preserved and rejected rather than counted.

**Historical verdict: PASS for measured frame/playback/idle gates only.** The final current-only rerun separately passed all four scenarios on `bfd5e14d…a615bc`: worst active p95 9.0 ms, dedicated settled idle with 0 unique frames in the final 10 s after a 2 s quiet period, 93/93 playback device-open/playing samples, 91.80 s advance and zero underruns. Cold/warm/playback idle is NOT_TESTED. Its real-library comparison passed: 830 entries / 8,972,990,824 bytes with identical bytes, hashes, sizes and nanosecond mtimes. The earlier `966aecf7…2922a` and `d488649d…` reruns remain historical; current raw evidence is in `d5/current-performance/`, with 2026-11-27 records under `d5/current-performance-20261127/`; details are in `PERFORMANCE_PROFILE.md` §11. GPU utilization, audible listening, physical/native 150/200% DPI, hot-plug, native focus/resize, current native Stage and hidden-window behavior remain **NOT_TESTED**.

## 7. D1 theme and shell verification

| Check | Result | Evidence |
|---|---|---|
| Copper/Graphite light and dark palette | PASS | `TestDesignThemePreferences`, `-count=5` |
| Desktop text scale and high contrast | PASS — 1.5× text, stronger border/focus, product accent retained | Automated test |
| Opaque Windows sidebar | PASS | Native `design-evidence/d1/1-home.png`; pixel assertion in `TestSidebarOpaque` |
| Compact navigation below 960 logical px | PASS — Plugins click changes route | `TestCompactNavigationAndPlayerTargets`, `-count=5` |
| Required player targets at 900 logical px | PASS — play/progress/lyrics/queue/volume at least 40×40 | Same test; progress hit height corrected from 14 to 40 |
| Internal suite | PASS — 9 packages | `go test ./internal/...` |
| MyGo vet | PASS | `go tool mygo vet .` |
| Windows build | PASS — `1.0.3-dev` | `go tool mygo build -platform windows/amd64 -skip-installer` |

D1 native capture was taken at the host's 125% display scaling (1457×965 bitmap). It is visual evidence for the shell, not a substitute for the D5 DPI matrix. The first D1 capture exposed a black Windows sidebar material; the explicit opaque sidebar fill fixed it and the fresh capture was inspected. GPU, audible playback and hot-plug behavior remain **NOT_TESTED**.

## 8. D2 Home and Signal verification

| Check | Result | Evidence |
|---|---|---|
| Continue Listening uses current track, clamped progress and shared transport | PASS — `-count=5` | `TestContinueListeningControlsCurrentTrack` |
| Recent card play/favorite/context actions use real track and stable ID | PASS — `-count=5` | `TestHomeRecentCardActions` |
| Local strip reads the real index and opens the real local songs route | PASS — `-count=5` | `TestHomeLocalLibraryUsesIndex`; temporary WAV directory only |
| Required Home/player controls remain reachable at 900×700 | PASS — `-count=5` | `TestHomeNarrowKeepsControlsReachable` |
| Signal hides premature/local-looking measurements for remote playback | PASS — `-count=5` | `TestSignalUnknownBeforeDecoding`, `TestSignalMeasuredPlayback`, `TestSignalRemoteDoesNotClaimLocalOutput` |
| Home Signal, player Signal and volume are mutually exclusive | PASS — `-count=5` | `TestSignalPopoversAreExclusive` |
| Signal fields have nonzero visible geometry | PASS — light/dark/narrow frames inspected | Same UI test plus six `design-evidence/d2/*.png` frames |
| Signal → Settings → Playback route | PASS — real Tester click | `TestSignalPopoversAreExclusive` |
| Home scroll position survives Now Playing; edges follow long content | PASS — `-count=3` | `TestCoveredPageKeepsItsPlace`, `TestScrollEdgesFollowContent` |
| English/Chinese catalog completeness | PASS | `go test ./internal/i18n` |

The first Signal render exposed a zero-height fields scroll caused by `Grow(1).Basis(0)` inside an intrinsically sized popover. The panel now computes explicit available height from its anchor; the UI test checks actual field geometry rather than only the data formatter.

The old long-Home fixtures stopped overflowing when playlists became one horizontal shelf. They now include a real recent-track shelf, preserving the original scroll-position and edge assertions without weakening them.

D2 screenshots are deterministic headless MyGo Tester frames at 1440×900 and 900×700 logical px, using generated test data. They are not native Windows DPI captures and do not prove audible playback, GPU behavior, hot-plug recovery or the D5 runtime matrix.

## 9. D3 lyrics, Lab and motion verification

| Check | Result | Evidence |
|---|---|---|
| Draft preview/apply/discard use only in-memory player lyrics | PASS — `-count=5` | `TestLyricDraftPreviewApplyDiscard` |
| Real draft text input reaches edits and preview without changing player copy | PASS — `-count=5` | `TestLyricDraftTextInputReachesPreview` |
| A stale draft cannot apply or discard over a new track | PASS — `-count=5` | `TestLyricDraftDoesNotCrossTracks` |
| Undo after apply synchronizes draft and playback; an applied edit can be reverted to original | PASS — `-count=5` | `TestLyricDraftUndoRestoresAppliedPlayback`, `TestLyricDraftCanApplyOriginalAfterEdit` |
| Discard and reopen leaves a usable edit map | PASS — `-count=5` | `TestLyricDraftCanEditAfterDiscard` |
| Edited lines clear stale word timing without mutating the source copy | PASS — `-count=5` | `TestLyricDraftClearsWordTiming` |
| Tools open from Lyrics; Edit Current Line opens one modal; Audition seeks | PASS — `-count=5` | `TestLyricToolsOpenAndAudition` |
| Reading size changes real lyric-row geometry; center alignment is applied | PASS — `-count=5` | `TestLyricReadingStyleChangesRendering` |
| Lab Energy Saver disables decorative controls; scoped reset preserves playback/safety settings | PASS — `-count=5` | `TestLabSwitchAndScopedReset` |
| Lab Demo preview and reset are visible in the first screen at 780 and 640 px widths | PASS — geometry assertion and inspected frames | `design-evidence/d3/d3-lab-narrow-{light,dark}.png` |
| OS Reduce Motion and Energy Saver stop pending decorative stage frames | PASS — `-count=5` | `TestReducedMotionStopsStageFrames`; `MOTION_PROFILE.md` |
| Lyrics / Stage / Lab / Draft visual matrix | PASS — 11 deterministic headless frames inspected | `design-evidence/d3/` |
| English/Chinese catalog completeness | PASS | `go test ./internal/i18n` |
| Full internal suite | PASS — 9 packages | `go test ./internal/...`; app 47.683 s in this run |
| MyGo stored-value/goroutine checks | PASS | `go tool mygo vet .` |
| Windows development build | PASS — `1.0.3-dev` | `build/windows-amd64/musme.exe`; SHA-256 `252c6d21952485e409abab3aa383afd7dedc23864dcdb66eea11d794d379e333` |

The first D3 frame pass exposed two evidence/layout defects: the dark narrow Lab frame overwrote the light filename, and the 640 px Lab preview fell below the first screen. The generator now writes distinct narrow light/dark files, and the compact layout places the Demo preview and scoped reset before the controls. The draft frame also uses the real edit path so its difference preview is populated.

D3 screenshots are headless MyGo Tester output at 1180×780, 1000×800, 900×700 and 640×800 logical px with synthetic data. They do not prove native DPI, GPU behavior, audible playback, hot-plug recovery or persistence across an app restart. The draft never writes a lyrics sidecar or audio tag.

## 10. D4 Vault, Lens and queue verification

| Check | Result | Evidence |
|---|---|---|
| Vault distinguishes measured zero from not scanned; unscanned cards cannot filter | PASS — `-count=5` | `TestVaultMetricsShowZeroAndUnknown`, `TestVaultUnscannedMetricDoesNotFilter` |
| Vault metric, availability and text filters use real snapshot fields | PASS — `-count=5` | `TestVaultMetricFilterAndEvidence`, `TestVaultSearchFiltersTracks`, `TestVaultAvailabilityFilters` |
| Vault duplicate zero is unknown without complete RecordingID + FileID coverage | PASS — `-count=5` | `TestVaultDuplicateZeroRequiresCompleteIdentity`; positive counts disclose incomplete coverage |
| Vault unreadable lyrics are errors, not missing lyrics | PASS — `-count=5` | `TestVaultUnreadableLyricsAreNotMissing`; public player lyric contract unchanged |
| Vault progress, cancel, retry and stale completion | PASS — `-count=5` | `TestVaultCancelAndRetry`, `TestVaultRejectsObsoleteAuditCompletion` |
| Vault export has stable JSON keys and selected-path write only | PASS | `TestVaultExportReport`; `0o600` output in `exportVault` |
| Vault never changes source catalog or library files | PASS — `-count=5` | `TestVaultSnapshotDoesNotWrite`, including before/after SHA-256 manifests |
| Compact Vault filters remain inside 760 px and clickable after scrolling | PASS — `-count=5` | `TestVaultCompactFiltersRemainReachable`; measured bounds and real clicks |
| Lens app shortcut, focus and real keyboard command | PASS — `-count=5` | `TestLensShortcutAndFocus`, compact `TestLensKeyboardExecutesRealCommand` |
| Lens source results play; unavailable results do not | PASS — `-count=5` | `TestLensSearchPlaysSourceResult`, `TestLensDisabledResultAndUnicodeMatch` |
| Lens rejects old query/closed/source replies and keeps one debounce across rebuilds | PASS — `-count=5` | `TestLensRejectsStaleSearchResults`, `TestLensRebuildKeepsSinglePendingSearch` |
| Lens Escape/backdrop dismissal cancels its pending search | PASS — `-count=5` | `TestLensDismissalCancelsPendingSearch` |
| Lens track context menu adds to the real queue once | PASS — `-count=5` | `TestLensResultAddsToQueue` |
| Queue drawer closes by button/Escape/backdrop and restores focus | PASS — `-count=5` | `TestQueueDrawerOpensAndCloses`, `TestQueueDrawerRestoresFocus`, `TestQueueDrawerBackdropCloses` |
| Queue row focus follows stable track identity through reorder/removal | PASS — `-count=5` | `TestQueueDrawerFocusFollowsTrack`; per-build queue snapshot prevents duplicate row keys |
| Queue actions preserve current audio and enforce row rules | PASS — `-count=5` | `TestQueueDrawerContextActions`, `TestQueueDrawerRemovalRules`; seven player queue tests |
| Clear Upcoming preserves played history for Previous | PASS — `-count=5` | `TestClearUpcomingKeepsHistoryAndCurrentTrack` |
| Duplicate enqueue/play-next still saves radio termination | PASS — `-count=5` | `TestDuplicateQueueEditSavesRadioTermination` |
| Every real queue edit ends radio continuation | PASS — `-count=5` | `TestQueueEditsEndRadio` |
| Compact queue actions and long titles stay inside the drawer | PASS — `-count=5` | `TestQueueDrawerClearUpcoming`, `TestQueueDrawerLongTitleStaysInsideCompactDrawer` |
| English/Chinese catalog completeness | PASS | `go test ./internal/i18n` |
| Full internal suite | PASS — 9 packages | `go test ./internal/...`; app 46.191 s in this run |
| MyGo stored-value/goroutine checks | PASS | `go tool mygo vet .` |
| Windows development build | PASS — `1.0.3-dev`, 30,115,328 bytes | `build/windows-amd64/musme.exe`; SHA-256 `c4b51672854acd5e1b1bc02a01a3bf2b1506780dbabdc725ac164c087abaa0d2` |
| D4 visual matrix | PASS — 12 deterministic headless frames regenerated and inspected | `design-evidence/d4/`; Vault/Lens/queue in light/dark at 1440×900 and 760×800 |

The first D4 Vault render crowded metric labels, values and detail into one line. Cards now use a fixed vertical hierarchy, and the batch preview calls the metadata count “issues” rather than falsely calling it completion. The final review also disabled unscanned metric cards, made incomplete duplicate identity conservative, preserved lyric read errors, kept Previous history when clearing upcoming rows, and saved radio termination even when a duplicate queue edit adds no row.

Queue rows and buttons use separate stable key namespaces. Each drawer build snapshots queue order and track values before assigning list keys, because a native menu action can mutate the player while MyGo is laying out the list; reading the live order during key lookup produced duplicate keys in the five-repeat regression. Focus now follows the song through reorder and removal, and Enter activates that same song.

Lens stops its pending debounce on query change, explicit close, Escape and backdrop dismissal, and rejects stale replies by generation, query, open state and active-library identity. `music.Source.Search` has no context parameter, so an already-running four-kind search cannot be aborted; this is a documented limitation, not a cancellation claim. Searches remain serial to avoid changing source concurrency behavior without evidence.

D4 screenshots are headless MyGo Tester output at 1440×900 and 760×800 logical px with synthetic data. They do not prove native Windows DPI, focus behavior under the real window manager, GPU, audible playback, hot-plug recovery or restart persistence. Those items remain D5/NOT_TESTED.

## 11. Current D5 validation and historical limits

| Check | Current result | Evidence |
|---|---|---|
| Seven surfaces plus empty Home, light/dark, three logical sizes | PASS — 48 rows / 48 unique hashes | `d5/d5-manifest.json` |
| Supplemental distinct fixtures | PASS — 20 rows / 20 unique hashes | `d5/d5-supplemental-manifest.json` |
| Headless 125%/150% raster | PASS — 12 rows / 11 unique hashes; intentional Stage dark reuse | `d5/d5-dpi-manifest.json` |
| Total PNG signatures, names, dimensions and hashes | PASS — 80 rows / 79 unique hashes | `d5/verification.txt` |
| Progress click, keyboard bounds, lyric seek/relocation | PASS — new UI regressions `-count=5` | Current regression run |
| Lab/lyric/playback settings JSON round-trip | PASS — new UI regressions `-count=5` | Real `settingsPath`/save/load path |
| Full internal suite | PASS — 9 packages; app 59.508s | `go test ./internal/...` |
| Full no-cgo suite | PASS | `CGO_ENABLED=0 go test ./...` |
| MyGo stored-value/goroutine checks | PASS | `go tool mygo vet .` |
| Current Windows/amd64 build | PASS — 30,258,688 bytes; SHA-256 `bfd5e14d…a615bc`; modified=true | `go tool mygo build -platform windows/amd64 -skip-installer` |
| Current-only four-scenario performance | PASS — cold/warm/idle/playback; worst active p95 9.0 ms | `d5/current-performance/RESULTS.md`; final binary `bfd5e14d…a615bc` |
| Current playback chain | PASS — 93/93 device-open and playing samples, 91.80 s advance, 0 underruns | `d5/current-performance/experiments/current-playback/` |
| Settled idle | PASS — dedicated idle scenario: 0 unique frames in final 10 s after 2 s quiet; cold/warm/playback idle NOT_TESTED | `d5/current-performance/RESULTS.md` |
| Race | BLOCKED — no gcc | Not run |
| Controlled native 125% DPI Stage | Historical PASS only | §6; not regenerated for current source |
| Real-library read-only integrity | PASS — 830/830 entries, bytes/hashes/sizes/mtimes unchanged | `d5/current-performance/library/comparison.json` |
| Packaged-app Home insight → Vault and Lab smoke | PASS for exercised paths; no panic after regression fix | `d5/native-smoke-20261128/smoke.json`; stage selector/toggle incomplete |
| Supplied brand/icon provenance | PASS for PNG-derived executable resources; ICO scaler difference and unmatched icons disclosed | `d5/asset-review-20261128/` |
| Windows package | PASS — package exe matches current rebuild; metadata and checksums regenerated | Version stays `1.0.3-dev`; no install/publication |

The Song-list fixture shows `Buffering…` because its synthetic source has no decoded audio; this is a fixture limitation, not a playback-chain failure. A real packaged-app smoke first exposed a nil-pointer crash when Home insight was expanded before the first Vault audit; the nil-safe lookup and `TestHomeInsightBeforeAudit` regression now pass. The final fresh-profile package completed insight expansion, Total Tracks navigation, a 302-track read-only audit, Export enablement, Home audit details, real timed-lyrics Lab preview, Lab Settings navigation and advanced lyric options without panic. The Lab stage style selector/toggle was not successfully exercised and remains incomplete. Screenshots/logs contain real-library metadata and remain local. Current native focus/resize, physical/system 150%/200%, current native 125% Stage, GPU, audible listening, hidden/minimized native rendering, physical gestures, output switching and hot-plug remain **NOT_TESTED**. No headless, smoke or meter result is promoted into those claims.

The old 48/46 visual record remains historical: Stage had byte-identical light/dark pairs at 1440×900 and 1920×1080 and a five-pixel near-duplicate at 1280×800. Current primary fixtures instead yield 48/48 unique hashes.

## 12. Test authorship rules

Follow `AGENTS.md`: tests cover behavior that can break, not labels or static row order. UI tests use `ui.NewTester`, `newTestApp`, real model actions and accessibility labels. New UI tests run with `-count=5`; a flaky test is fixed or removed, not retried into a green result.
