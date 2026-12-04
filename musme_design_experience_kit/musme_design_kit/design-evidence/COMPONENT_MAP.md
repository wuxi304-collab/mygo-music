# musme Design & Experience — Component Map

**Status:** Current branch `musme/design-experience`, HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; remediation remains uncommitted and the verified build embeds `vcs.modified=true`. Current source tests, new UI regressions `-count=5`, Windows/amd64 rebuild, screenshots and four-scenario performance passed. D0–D5 implementation history and measurements retain their original scope. Release remains **PARTIAL / BLOCKED** for the native/hardware/listening gates in `DESIGN_ACCEPTANCE.md`.

## 1. Root and identity

| Component | Existing implementation | Reuse / stage work | Evidence |
|---|---|---|---|
| Root view / theme | `internal/app/ui_main.go:15` | Keep native view lifetime; D1 applies Copper/Graphite theme and responsive shell | Baseline empty home and Lab screenshots |
| App identity | `mygo.config.ts`; `internal/app/assets.go` | Keep `1.0.3-dev`; replace application/window icon, brand mark, wordmark, matching feature icons and tray art with supplied finest-kit originals | `d5/asset-review-20261128/executable-icon.json`; `native-smoke-20261128/52-lab-stage-toggle-check.png` |
| Navigation | `internal/app/ui_main.go:219`, `:253` | D1 compact sidebar, tooltips and palette-aware states | `design-evidence/baseline/home-empty-accessibility.txt` |
| Native icons | `internal/app/icons.go`; `internal/app/assets.go` | Reuse unmatched existing icons, replace matching navigation/feature/brand/tray icons with supplied SVG/PNG originals; disclose the unmatched set rather than claiming full coverage | `d5/asset-review-20261128/assets-manifest.json` |
| Settings persistence | `internal/app/settings.go` | Preserve existing settings; D3 adds only documented experimental settings | Baseline Lab screenshot |

## 2. Foundation components

| Component | Existing implementation | Contract / planned change |
|---|---|---|
| Palette and theme | `internal/app/ui_kit.go:12–69`; `ui_main.go:16–21` | D1 maps complete theme fields, selection/focus/status colors; follows desktop text scale/high contrast |
| Icon button | `internal/app/ui_kit.go:72–77`, `:111–125` | Keep native button behavior; palette hover, 40 px minimum target |
| Play/pause | `internal/app/ui_kit.go:80–109` | Preserve real transport; MyGo `ReduceMotion` applies |
| Pill button | `internal/app/ui_kit.go:127–147` | Palette foreground/hover and pressed feedback |
| Artwork / cover | `internal/app/ui_kit.go:149–206`; `ui_pages.go:228–239` | Real source art; D1 original native placeholder; never concept artwork |
| Cover tile | `internal/app/ui_pages.go:187–226`; `ui_album.go:197–224` | Reuse native buttons and real play/open actions |
| Track row | `internal/app/ui_pages.go:471–538` | D1 52 px row/token pass; preserve queue, favorite, context menu and real playing state |
| Segmented control | `internal/app/ui_kit.go:280–326` | D1 palette and reduced-motion-aware native selection |
| Pagination status | `internal/app/ui_kit.go:328–356` | Preserve loading/error/retry semantics |
| Empty state | `internal/app/ui_pages.go:119–158` | Preserve local scanning/add-folder/sign-in/no-content branches; no invented metrics |
| Scroll edges | `internal/app/ui_main.go:328–383` | Keep native scroll edge behavior; D1 motion token |

## 3. Player and lyrics

| Component | Existing implementation | Contract / planned change |
|---|---|---|
| Scrubber | `internal/app/ui_player.go:31–130` | Keep drag preview separate from committed seek; preserve keyboard behavior |
| Player bar | `internal/app/ui_player.go:369` | D2 92 px shell and truthful Signal entry; shared `player.Player` state; Signal, volume and Home Signal are mutually exclusive |
| Volume and device | `internal/app/ui_player.go:180`; `ui_settings.go:459` | Volume remains independent; Signal's Output Settings action opens the existing real endpoint selector |
| Playback metrics | `internal/player/metrics.go:60–149`; `internal/app/ui_signal.go:38` | D2 source of Signal fields; missing values remain Unknown; remote playback does not claim local measurements |
| Spectrum | `internal/player/stream.go:660–803`; `internal/player/player.go:750–758` | Implemented real PCM analysis: 1024-point FFT, 24 log-spaced bands from 40 Hz to 14 kHz, 10 s bounded ring; `Levels()` exposes measured bands to native visualizers |
| Now Playing | `internal/app/ui_nowplaying.go` | D3 preserves morph/throw/reduced-motion path and player clock; Energy Saver stops decorative work |
| Lyrics timeline | `internal/app/ui_nowplaying.go`; `ui_stage.go` | Reuse parsers and valid timestamp seek only; reading size/alignment and global offset affect both panes |
| Lyrics tools / draft | `internal/app/ui_lyrictools.go` | D3 session-only edit, undo, preview, audition, apply and discard; no file/tag writer |
| Lab preview | `internal/app/ui_lab.go`; `ui_settings.go` | D3 synthetic Demo preview, responsive preview-first layout below 820 px, scoped reset |
| Motion policy | `internal/app/ui_kit.go:122–140`; `MOTION_PROFILE.md` | Current code suspends decorative motion for OS Reduce Motion, Energy Saver, hidden or minimized windows; Tilt uses `sparksEnabled(c)`, so its spark exception is fixed in source; native hidden/minimized behavior remains unmeasured |
| Queue drawer | `internal/app/ui_queue.go`; `internal/player/player.go` | D4 native modal, per-build queue snapshot, stable song focus, real jump/play-next/remove/move/clear actions, preserved Previous history, stable-ID deduplication and current-track protection |
| Quality badge | `internal/app/ui_nowplaying.go:547–553` | D2 removes extension-based lossless inference |

## 4. D4 product surfaces

| Surface | Source of truth | Stage |
|---|---|---|
| Listening Home | `internal/app/ui_pages.go:77`; `library.recent`, source `home`, current player queue | D2 implemented: real continue state, shortcuts, local index strip and horizontal shelves |
| Signal inspector | `internal/app/ui_signal.go:38`, `:168`; `player.Metrics`, actual output enumeration | D2 implemented: known fields only, local/remote separation and real Settings route |
| Vault | `internal/local/vault.go`; immutable local catalog, live `os.Stat`, existing lyrics reader | D4 implemented: measured/unknown metrics, filters, evidence, progress/cancel/retry, read-only impact preview and JSON export |
| Lens | `internal/app/ui_lens.go`; active source Search, existing routes and player APIs | D4 implemented: app-scoped Ctrl/Cmd+K, debounced search, stale-result rejection, real commands and track context actions |
| Queue drawer | `internal/app/ui_queue.go`; `player.Player` queue/order/current state | D4 implemented: native modal, stable per-build keys and focus, real queue actions, current-row protection, Previous-history preservation and stable-ID deduplication |
| Context menus | `internal/app/ui_songmenu.go`, `ui_queue.go`, `ui_lens.go` | D4 reuses real play, queue and route actions; unavailable capabilities stay absent |
| Lab preview | Persisted experimental settings and actual visual components | D3 implemented: synthetic Demo state only; preview-first compact layout |
| Motion policy | `DESIGN_SYSTEM.md` §8 and native preferences | D3 implemented; current automated tests passed; historical D5 native 125% Stage p95 1.1 ms only. GPU/audible/native focus/resize/physical DPI NOT_TESTED |

## 5. Screenshot mapping

| Screenshot | Native surface | Baseline interpretation |
|---|---|---|
| `design-evidence/baseline/home-empty.png` | Root shell + local empty home + player bar | Existing purple identity, 232 px sidebar, 84 px player |
| `design-evidence/baseline/home-empty-accessibility.txt` | Same surface | Native accessible labels/actions captured |
| `design-evidence/baseline/lab.png` | Separate settings window | Existing three persisted experiment toggles |
| Kit `references/*.png` | Supplied visual references | Reference only; not runtime evidence or asset source. Author/generator/prompt/license are not recorded in the kit; see the repository kit's `design-evidence/README.md` |
| `design-evidence/d2/d2-home-{light,dark,narrow}.png` | Listening Home in headless MyGo Tester | D2 1440×900 light/dark and 900×700 narrow; generated test data, not native DPI evidence |
| `design-evidence/d2/d2-signal-{light,dark,narrow}.png` | Signal popover in headless MyGo Tester | D2 known/unknown fields and compact scroll layout; native runtime acceptance remains D5 |
| `design-evidence/d3/d3-{lyrics,stage}-{light,dark,narrow}.png` | Real lyrics pane and stage in headless MyGo Tester | D3 reading controls, tools entry and real timed lyrics; 1180×780 and 900×700 logical px |
| `design-evidence/d3/d3-lab-{light,dark}.png` | Lab at 1000×800 logical px | D3 Demo preview and persisted visual controls |
| `design-evidence/d3/d3-lab-narrow-{light,dark}.png` | Lab at 640×800 logical px | D3 preview and reset remain in the first screen; controls continue below |
| `design-evidence/d3/d3-lyric-draft.png` | Session-only draft dialog | D3 difference preview and explicit in-memory apply/discard actions |
| `design-evidence/d4/d4-vault-{light,dark,narrow-light,narrow-dark}.png` | Vault metrics, filters, track list and evidence | D4 1440×900 and 760×800 logical px; deterministic indexed fixture |
| `design-evidence/d4/d4-lens-{light,dark,narrow-light,narrow-dark}.png` | Lens command panel | D4 real command model filtered by Queue; no synthetic source result |
| `design-evidence/d4/d4-queue-{light,dark,narrow-light,narrow-dark}.png` | Native queue drawer | D4 shared player queue with generated covers; current/future rows remain distinct |
| `musme_design_experience_kit/musme_design_kit/design-evidence/d5/d5-{surface}-{light,dark}-{1280x800,1440x900,1920x1080}.png` | Home, song list, Stage, Signal, Vault, Lens and Lab | Current deterministic logical-size matrix; with empty Home below, 48 primary rows / 48 unique hashes |
| `musme_design_experience_kit/musme_design_kit/design-evidence/d5/d5-home-empty-{light,dark}-{1280x800,1440x900,1920x1080}.png` | Empty Home | Six current primary captures |
| `musme_design_experience_kit/musme_design_kit/design-evidence/d5/d5-supplemental-manifest.json` and matching PNGs | Plugin, quality, long metadata, lyric error, unavailable and last-source-disabled states | Current supplemental 20 rows / 20 unique hashes after distinct fixtures |
| `musme_design_experience_kit/musme_design_kit/design-evidence/d5/d5-dpi-manifest.json` and matching PNGs | Home, Signal and Stage at 1.25×/1.5× | Current headless `ui.Tester.SetScale` raster: 12 rows / 11 unique hashes; only the 1.5× Stage light/dark pair intentionally reuses its dark stage; not physical/system DPI evidence |
| `musme_design_experience_kit/musme_design_kit/design-evidence/d5/performance-*`, `stage-*-summary.json`, `library-*.json`, `verification.txt` | Runtime and integrity evidence | Historical D5 same-machine comparison, native Stage and library manifests; current four-scenario results and library comparison are under `d5/current-performance/` |
| `d5/current-performance/RESULTS.md` and raw records | Final current-only four-scenario run on 2026-11-28 | 30,258,688-byte `bfd5e14d…` build; settled-idle method corrected; 830-file library unchanged |
| `d5/current-performance-20261127/` | Previous current-only performance run | Preserved historical `d488649d…` build and 828-file library; not final package evidence |
| `d5/native-smoke-20261128/` | Nine packaged-app native captures at 125% plus logs/cleanup | Home pre-audit insight, Vault audit/filter, real timed-lyrics Lab preview, Lab navigation/advanced options; stage selector/toggle incomplete; local only |
| `d5/target-review-20261128/` | Eight target-layout captures | Home/Lab light/dark at supplied target dimensions and 1440×900; 8 unique hashes; not native DPI evidence |
| `d5/asset-review-20261128/` | Executable icon, tray and supplied-asset identity | Seven embedded Windows icon sizes match MyGo rendering of supplied PNG; ICO scaler difference, unmatched icons and macOS limit disclosed |

### Historical D5 mapping note

The old primary matrix had 42 populated-surface captures / 40 unique hashes plus six empty-Home captures, totaling 48 / 46. Stage 1440×900 and 1920×1080 light/dark pairs were byte-identical; the 1280×800 pair differed at five pixels by one channel value. Those historical files under repository-root `design-evidence/d5/` are not the current 48/48 primary inventory above.

## 6. Implementation boundaries

D1–D5 modify existing files first. No Electron/WebView runtime, replacement playback engine, second lyrics parser, resident LLM or new font dependency is introduced. The supplied finest resource kit now replaces the app icon, brand/wordmark, matching feature icons and tray art; unmatched generic icons remain and are explicitly inventoried. Windows executable icons are verified pixel-for-pixel against MyGo's resampling of supplied `app-icon.png`; supplied ICO scaling differs and macOS Icon Composer runtime rendering is untested. Security and consistency mechanisms remain enforced and read-only in product surfaces.

## 7. D5 validation harness

| Evidence | Implementation |
|---|---|
| Progress click, keyboard bounds, lyric timestamp seek and settings round-trip | `internal/app/design_d5_interaction_test.go` |
| Required surface/size/theme frames and geometry | `internal/app/design_d5_test.go`; `musme_design_experience_kit/musme_design_kit/design-evidence/d5/` |
| Same-machine cold/warm/idle/playback comparison | `scripts/design-d5-performance.py` |
| Active Stage frame timing with real decoded audio and a temporary timed sidecar | `scripts/design-d5-stage-performance.py` |
| Real-library SHA/size/mtime integrity | `scripts/design-d5-library-manifest.py` |
