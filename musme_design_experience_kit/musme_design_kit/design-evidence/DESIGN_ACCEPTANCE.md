# musme Design & Experience — D5 Acceptance

- **Date:** 2026-11-28
- **Version:** `1.0.3-dev` (development only; not a stable release)
- **Branch:** `musme/design-experience`
- **HEAD:** `1c9f64e929eee91c03debe109283fd6f6f29dc5e`
- **Working tree:** remediation after HEAD remains uncommitted; the verified build embeds `vcs.revision=1c9f64e`, `vcs.modified=true`
- **Overall verdict:** **PARTIAL / BLOCKED** for release

Current source tests, the Windows/amd64 rebuild, D5 screenshots, current-only four-scenario performance and real-library integrity are verified. Release remains blocked by untested native, hardware and listening gates. Historical D0–D5 results below apply only to their recorded binaries, fixtures, host and methods.

## 1. Stage and safety record

| Stage | Commit | Result |
|---|---|---|
| D0 baseline | `51d1242` | Historical read-only audit and captured baseline |
| D1 design foundation | `d26eb7e` | Historical Copper/Graphite theme and native components |
| D2 Home and Signal | `c09e117` | Historical truthful listening state and signal fields |
| D3 lyrics, Lab and motion | `5909e0a` | Historical lyric tools, previews and motion policy |
| D4 Vault, Lens and queue | `52a95db` | Historical audit surface, command palette and queue drawer |
| D5 validation and package | `1c9f64e` | Historical test/package commit; current remediation is later and uncommitted |

The stage table is not a rerun. D0–D5 measurements are retained as historical evidence, not presented as current performance or native acceptance.

- Existing user changes were preserved. The supplied `musme_design_experience_kit/` remains untracked and excluded from stage commits.
- The installed `1.0.1` application was not replaced.
- No commit was pushed and no release was published.
- No real music file was moved, deleted, retagged, transcoded or uploaded.
- The application remains the native Go/MyGo Windows application; no Electron or WebView migration was introduced.

## 2. Current verified checks

| Check | Current status | Evidence |
|---|---|---|
| Source identity | PASS — branch and full HEAD recorded; remediation uncommitted and embedded `modified=true` | Build metadata and working-tree record |
| Internal behavior suite | PASS — all 9 internal packages; app 59.508s | `go test ./internal/...` |
| Full suite without cgo | PASS | `CGO_ENABLED=0 go test ./...` |
| MyGo stored-value/goroutine checks | PASS | `go tool mygo vet .` |
| New UI regressions | PASS — `-count=5` | Current new UI regression run |
| Windows/amd64 rebuild | PASS — Go 1.27.3, `CGO_ENABLED=0`, revision `1c9f64e`, modified=true | `go tool mygo build -platform windows/amd64 -skip-installer` |
| Rebuilt artifact identity | PASS — 30,258,688 bytes; SHA-256 `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc` | Current rebuilt `musme.exe` |
| Primary visual matrix | PASS — 48 rows / 48 unique hashes; dimensions and hashes verified | `d5/d5-manifest.json` |
| Supplemental visual states | PASS — 20 rows / 20 unique hashes after distinct fixtures | `d5/d5-supplemental-manifest.json` |
| Headless 125%/150% raster matrix | PASS as headless coverage — 12 rows / 11 unique hashes | `d5/d5-dpi-manifest.json`; only the 1.5× Stage light/dark pair intentionally reuses the same dark stage |
| Total current PNG inventory | PASS — 80 rows / 79 unique hashes | Three manifests under `musme_design_experience_kit/musme_design_kit/design-evidence/d5/` |
| Current-only performance comparison | PASS — four scenarios; worst active p95 9.0 ms | `d5/current-performance/RESULTS.md`; final binary `bfd5e14d…` |
| Current playback chain and settled idle | PASS — 93/93 device-open, 91.80 s advance, 0 underruns; dedicated idle final 10 s has 0 unique frames after settlement | `d5/current-performance/experiments/` |
| Current real-library integrity | PASS — 830 files / 8,972,990,824 bytes unchanged | `d5/current-performance/library/comparison.json` |
| Packaged-app Home insight → Vault and Lab smoke | PASS for the exercised paths; no panic after the regression fix | `d5/native-smoke-20261128/smoke.json`; stage toggle/style selector not completed |
| Supplied brand and icon provenance | PASS for supplied PNG-derived executable icons; supplied ICO scaler difference and unmatched generic icons disclosed | `d5/asset-review-20261128/executable-icon.json`; `assets-manifest.json` |
| Independent package identity | PASS — package `musme.exe` matches the current rebuild | Package `BUILD_INFO.json` and regenerated `SHA256SUMS` |
| Race | BLOCKED — no gcc; not run | No race PASS claim |

The 125%/150% files are `ui.Tester.SetScale` headless raster coverage, not physical-display or system-scaling tests. Native 125% Stage evidence remains historical. The independent package-root `musme.exe` is the 30,258,688-byte `bfd5e14d…` rebuild recorded above; package metadata and checksums describe that final file.

### Native smoke regression found and fixed

The first packaged-app smoke run expanded Home's library insight before any Vault audit and crashed on a nil `vault.snapshot` dereference. The lookup is now nil-safe: total tracks remains available, other metrics show `Not scanned`, and expanding insight does not start an expensive audit. `TestHomeInsightBeforeAudit` covers the real initial state and passed with `-count=5`; the prior test had pre-populated a snapshot and could not detect this defect. The rebuilt package then completed the real click path from insight expansion to Total Tracks, Vault audit and Export enablement without panic. The final fresh-profile run measured 302 total/available tracks, 214 lyrics, 300 covers, 22 metadata issues, zero suspected duplicates, 302 indexed audio entries and 231 ReplayGain entries. It also opened real timed lyrics through Home's Lyrics Lab preview and navigated to Lab Settings, where advanced lyric options were expanded. The Lab stage style selector and stage toggle were not successfully exercised and remain explicitly incomplete. Evidence is in `d5/native-smoke-20261128/`; its screenshots/logs contain real-library metadata and remain local.

## 3. Historical automated validation

These outputs are preserved from the D5 run. They were not rerun against the current uncommitted source and must not be cited as current PASS evidence. Current results are in §2.

Commands run from the repository root:

```text
go test ./internal/app -run '^TestD5' -count=5
ok musme/internal/app 1.275s

go test ./internal/...
ok musme/internal/app 50.113s
ok musme/internal/i18n 0.351s
ok musme/internal/local (cached)
ok musme/internal/lyrics (cached)
ok musme/internal/music (cached)
ok musme/internal/player (cached)
ok musme/internal/plugin (cached)
ok musme/internal/secret (cached)
ok musme/internal/speech (cached)

go tool mygo vet .
exit code 0; no output

CGO_ENABLED=0 go test ./...
?    musme [no test files]
?    musme/icon [no test files]
?    musme/icon/tray [no test files]
ok   musme/internal/app (cached)
ok   musme/internal/i18n (cached)
ok   musme/internal/local (cached)
ok   musme/internal/lyrics (cached)
ok   musme/internal/music (cached)
ok   musme/internal/player (cached)
ok   musme/internal/plugin (cached)
ok   musme/internal/secret (cached)
ok   musme/internal/speech (cached)
?    musme/scripts/sherpa [no test files]

GOOS=darwin GOARCH=amd64 go build ./...
GOOS=linux GOARCH=amd64 go build ./...
CROSS_OK
```

Historical cross-compilation was a source compatibility check only. No non-Windows runtime was tested, and the Windows test package remains Windows/amd64 only.

## 4. Required gates and skip consequences

**Must** rows block a formal release claim. **Should** rows may be deferred only with the stated risk recorded. NOT_TESTED is not PASS; IN_PROGRESS is not PASS.

| Required? | Gate | Exact current status | If skipped |
|---|---|---|---|
| Must | Existing player, queue, stable IDs, lyric parsers, PCM spectrum and native widgets remain in use | PASS — current internal suite and vet | D1–D4 compatibility would be unverifiable |
| Must | No overwrite of uncommitted work or installed 1.0.1; no publication | PASS — remediation preserved; version remains `1.0.3-dev` | Would violate the authorized execution boundary |
| Must | Seven populated surfaces plus empty Home, light/dark, three logical sizes | PASS — current primary 48/48 unique hashes | Required layouts and empty states would lack evidence |
| Must | Supplemental error, unavailable, plugin, quality and long-metadata states | PASS — current supplemental 20/20 unique hashes | Truthful fallback states would remain unaccepted |
| Must | Geometry, opacity and horizontal-overflow checks before capture | PASS — current capture gates | A filename or green build alone would be false visual evidence |
| Must | 125%/150% headless raster coverage | PASS — 12 rows / 11 unique hashes; intentional Stage duplicate | Scaled logical raster layout would be unmeasured; this still does not satisfy native DPI gates |
| Must | Progress click and keyboard bounds | PASS — current internal suite; new UI regressions passed `-count=5` | Seeking behavior could regress unnoticed |
| Must | Lyric click seeks and current line relocates | PASS — current internal suite; new UI regressions passed `-count=5` | The lyric stage could display a false current line |
| Must | Lab/lyric/playback settings survive the real JSON load/save path | PASS — current internal suite; new UI regressions passed `-count=5` | Settings could appear to work only in memory |
| Must | Full internal behavior suite | PASS — 9 packages, app 59.508s | Cross-package behavior would be unverified |
| Must | MyGo stored-value and goroutine checks | PASS | Native view identity/lifetime defects could reach users |
| Must | Full suite with `CGO_ENABLED=0` | PASS | The no-cgo build contract would be unverified |
| Must | Current Windows/amd64 development build and exact identity | PASS — 30,258,688 bytes; SHA-256 `bfd5e14d…a615bc`; modified=true | No distinguishable current Windows artifact |
| Must | Current-only cold/warm/idle/playback performance | PASS — worst active p95 9.0 ms; maxima disclosed | Current startup, memory and frame budgets would remain unaccepted |
| Must | Normal playback device chain and zero underruns on current build | PASS — 93/93 device-open and playing samples, 91.80 s advance, 0 underruns | A visually playing row would not prove current decoded output |
| Must | Settled idle frame behavior on current build | PASS — dedicated idle scenario rendered 0 unique frames in the final 10 s after the declared quiet period; cold/warm/playback idle NOT_TESTED | Idle views could waste CPU without current detection |
| Must | Audible playback reviewed by a listener | NOT_TESTED | Device-open and decoder peak do not prove the listener heard correct sound |
| Must | GPU utilization | NOT_TESTED | Frame timing alone does not establish GPU load |
| Must | Native 125% Playback Stage with real song and timed lyrics on current build | NOT_TESTED — historical native 125% PASS retained | Headless geometry cannot prove the current native Stage |
| Must | Physical-display/system-scaling 150% visual matrix | NOT_TESTED — headless 1.5× is not equivalent | Text, hit targets and native overflow remain unmeasured |
| Must | Physical-display/system-scaling 200% visual matrix | NOT_TESTED | Text, hit targets and native overflow remain unmeasured |
| Must | Hot-plug and output switching | NOT_TESTED | Recovery from endpoint changes remains unknown |
| Must | Native focus/resize checks for every surface | NOT_TESTED | Tester focus and logical-size geometry do not prove window-manager behavior |
| Must | Real-library before/after integrity for current validation | PASS — 830/830 entries; file set, bytes, hashes, sizes and nanosecond mtimes identical | The current validation could not be called read-only |
| Should | Hidden/minimized native frame behavior | NOT_TESTED | Background rendering policy remains unmeasured |
| Should | Native gesture review for drag, context menu and touch | NOT_TESTED | Automated actions do not prove physical pointer/touch ergonomics |
| Should | Race detection | BLOCKED — no gcc | Concurrency defects may remain undetected; record the environmental limitation |

The unresolved Must rows block release acceptance. Current build/tests/screenshots/performance/library-integrity checks are not blockers; untested native/hardware/listening gates still prevent a release PASS.

## 5. Current visual and interaction evidence

Current evidence lives under `musme_design_experience_kit/musme_design_kit/design-evidence/d5/`, not only in repository-root `design-evidence/`:

- Primary: 48 PNG rows / 48 unique hashes for Home, Song List, Playback Stage, Signal, Vault, Lens and Lab, plus empty Home, in both themes at 1280×800, 1440×900 and 1920×1080.
- Supplemental: 20 PNG rows / 20 unique hashes after distinct fixtures, including plugin states, quality states, long metadata, lyric read errors, unavailable tracks and last-source-disabled states.
- DPI: 12 PNG rows / 11 unique hashes for Home, Signal and Stage at 1.25×/1.5×. Only the 1.5× Stage light/dark pair intentionally uses the same dark stage.
- Total: 80 PNG rows / 79 unique hashes. All filenames, dimensions and hashes were verified.
- Authoritative target review: 8 additional rows / 8 unique hashes for Home at the supplied 1672×941 reference size and Lab at 1448×1086, each in light/dark, plus 1440×900 companions. These are target-layout comparisons, not extra native DPI coverage.
- Supplied brand/icon evidence: original asset hashes, executable resource derivation for 16/24/32/48/64/128/256 px, tray preview and explicit unmatched-icon limits are under `d5/asset-review-20261128/`.

The DPI captures use `ui.Tester.SetScale`; they do not test a physical display, Windows system scaling or native window-manager behavior. The Song-list fixture's `Buffering…` reflects a synthetic source without decoded audio and is not playback-chain evidence.

New UI regressions passed `-count=5`; the full current internal suite also passed. Historical D5 interaction procedures and their original `-count=5` results remain in §6.

## 6. Historical visual record (48/46)

The old D5 record contained 48 captures but only 46 unique SHA-256 hashes. Stage 1440×900 and 1920×1080 each had byte-identical light/dark pairs. At 1280×800 exactly five pixels differed by one in one channel: `(696,248)` red, `(373,256)` green, `(675,263)` red, `(405,276)` blue and `(109,327)` red. That record did not demonstrate Stage theme separation. It is preserved for history and is not the current 48/48 inventory.

The four historical D5 interaction tests ran five times each and covered progress click, keyboard seeking, lyric click/relocation and Lab/lyric/playback JSON round-trip.

## 7. Performance evidence

### Current rerun

The final current-only run passed against `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc`. Raw results are in `d5/current-performance/`; isolated runtime profiles are excluded because they contain copied index/runtime data. The previous 2026-11-27 run is preserved under `d5/current-performance-20261127/` and is historical.

| Scenario | First visible ms | CPU after visible s | WS peak MiB | Private peak MiB | Active p95 / max ms | Final unique frames / records / fps |
|---|---:|---:|---:|---:|---:|---:|
| Cold | 872.7 | 1.77 | 323.66 | 335.98 | 9.0 / 24.0 | 0 / 0 / 0.0 |
| Warm | 345.4 | 1.19 | 289.59 | 306.81 | 3.9 / 7.6 | 0 / 0 / 0.0 |
| Idle | 324.2 | 1.27 | 289.36 | 306.18 | 2.7 / 8.4 | 0 / 0 / 0.0 |
| Playback | 326.2 | 4.73 | 315.78 | 324.05 | 2.5 / 13.7 | 10 / 20 / 1.0 |

Playback recorded 93/93 device-open and 93/93 playing samples, 91.80 s position advance over 90 s, zero underruns and decoder peak 0.857147. This proves a functioning decoded output chain, not audible listening. All four native windows measured 120 DPI (125%), 1457×965 physical pixels and 1165.6×772.0 logical pixels. Graceful `WM_CLOSE` was attempted for every process; none exited gracefully, so only each exact child PID was terminated and later verified absent. No kill fallback was used.

The dedicated idle scenario waited at least 25 seconds after first visibility, then 2.0 seconds without a new unique frame, before measuring its final 10 seconds. Repaint records retain repeated frame numbers and are reported separately; they do not reset the quiet period. The unchanged bounds are active p95 <=16.7 ms and settled idle <=3.0 unique-frame requests/s. Cold, warm and playback idle verdicts are NOT_TESTED rather than inferred from a loading or active window.

### Historical D5 same-machine comparison

The following measurements were made on one Windows host at 125% display scaling, normal 60 Hz cap, isolated profiles and pinned `52a95db`-era baseline/current binaries. They are raw historical results, not current-tree validation. Active p95 excludes the first two unique frames; repeated repaint records are counted. The target is p95 ≤16.7 ms, not maximum latency.

| Scenario | First visible ms B/C | CPU after visible s B/C | WS peak MiB B/C | Private peak MiB B/C | Active p95 ms B/C |
|---|---:|---:|---:|---:|---:|
| Cold | 378.3 / 222.3 | 1.72 / 1.66 | 355.25 / 334.09 | 364.61 / 347.73 | 3.30 / 2.10 |
| Warm | 196.6 / 196.3 | 0.84 / 1.00 | 351.26 / 310.29 | 368.36 / 327.77 | 1.60 / 1.80 |
| Idle | 175.1 / 174.9 | 0.89 / 0.94 | 336.42 / 325.69 | 354.20 / 343.46 | 2.10 / 2.00 |
| Playback | 199.3 / 175.0 | 3.05 / 2.55 | 373.40 / 353.87 | 382.75 / 362.44 | 1.50 / 1.30 |

Playback advanced 92.01 / 92.00 s over 90 s, with 93/93 device-open samples per build, decoder peak 0.8571 and zero underruns. Post-startup p95 was 1.10 / 1.10 ms. Active maxima were 18.20 / 18.40 ms and remain disclosed. Cold/warm/idle rendered zero frames in their final ten seconds. Playback rendered 20 frames / 2 fps in its final ten seconds; that is intentional active rendering, not a settled-idle PASS.

A separate controlled native Stage comparison opened Now Playing on window readiness, copied one real song into a temporary library and supplied a labeled 180-line synthetic LRC beside the copy:

| Stage | Sampled frames | p50 ms | p95 ms | Max ms | Playback samples | Underruns |
|---|---:|---:|---:|---:|---:|---:|
| Baseline | 7,212 | 0.5 | 1.1 | 8.6 | 43/43 device-open | 0 |
| Current | 7,104 | 0.5 | 1.1 | 7.9 | 43/43 device-open | 0 |

The historical current run was inspected in the native window at 120 DPI / 125%: `Die alte Norne`, playing transport, Now Playing, Stage controls and `Stage frame budget line 016` were present, and the accessibility tree matched the screenshot. An earlier run that never opened Stage was preserved and rejected even though the sampler's frame-count/p95 gate printed PASS. The lyric fixture was synthetic and does not validate source word timing.

## 8. Binary identities and availability

```text
Current verified rebuild (present)
30,258,688 bytes
Go 1.27.3, CGO_ENABLED=0, revision 1c9f64e, modified=true
SHA-256 bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc

D0 baseline (historical; binary unavailable for re-verification)
29,762,560 bytes
SHA-256 496e1457175a5d11be8addcd2a7c43755779672e01a0b736e909acd9e85b9549

D5 baseline (historical; binary unavailable for re-verification)
29,762,560 bytes
SHA-256 a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382

Historical packaged current executable (superseded; not the rebuild above)
30,115,328 bytes
revision 52a95db, modified=true
SHA-256 66e16463e8d0a3ea0bbc8fe65e49895f412fb2abc83eb01d03fbd3122b11d8ac
```

The two historical baseline hashes have equal recorded sizes but different content identities; neither binary is present, so they cannot be independently rechecked or merged. The independent package now contains the current rebuild, and its executable hash is included in the regenerated package checksum manifest.

## 9. Current and historical real-library integrity

The final current-only run bracketed all four scenarios with read-only recursive manifests of `C:/Users/wuxi3/Desktop/music`. The result is **PASS**: 830 files and 8,972,990,824 bytes before and after, identical file set, hashes, sizes and nanosecond mtimes, with no additions, removals or changed entries. File-set SHA-256 is `b63b18d96b00ab1a82cd4233f8b7c19689f91d05e4f330e21962c10af18a7664`; content SHA-256 is `b1de6398bff9fbd4335ef9cb24d4edc4ff52db697e5cdf3e9103c2aa0b06bc68`. Raw current comparison is `d5/current-performance/library/comparison.json`.

The historical eight-scenario record remains separate. The real library was historically bracketed by read-only recursive manifests before and after all eight performance scenarios:

```text
828 files before / after
8,909,986,330 bytes before / after
identical=true
same_file_set=true
changed_hash=[]
changed_mtime_ns=[]
changed_size=[]
file-set SHA-256 85a32e11c04d3f89990af44d2e671cb2618753fc64b57c3911733f1ba318ec30
content SHA-256  7c0eb36c1a4dd5dc4aacdf869eee3bdbdd08d798586bde2e3ac62c4ac950af1f
```

The comparison checks additions/removals, file type, size, nanosecond mtime, SHA-256 and symlink target. No changed entries were found in the historical run. The current run above established its own independent integrity result.

## 10. Current Windows test package and documentation mirror

Destination:

```text
C:\Users\wuxi3\Desktop\musme-design-experience-1.0.3-dev
```

The package contains the final reviewed `musme.exe`, `icon.png`, `.mygo-files`, documentation, AGPL license, vendored notices/licenses, current performance evidence, native smoke evidence and a regenerated `SHA256SUMS`. It is a portable development test artifact, not an installer; it does not replace installed 1.0.1 and was not published.

The evidence Markdown documents are mirrored directly into the package root. The package-root executable, `BUILD_INFO.json`, `VALIDATION.md` and `SHA256SUMS` describe the final build. Version remains `1.0.3-dev`.

## 11. Evidence index

Unless marked historical, paths are relative to `musme_design_experience_kit/musme_design_kit/design-evidence/`.

| Evidence | Location |
|---|---|
| Evidence boundaries and current inventory | `README.md` |
| Current primary 48-row manifest and PNGs | `d5/d5-manifest.json`; `d5/d5-*.png` |
| Current supplemental 20-row manifest and PNGs | `d5/d5-supplemental-manifest.json`; matching `d5/d5-*.png` |
| Current headless DPI 12-row manifest and PNGs | `d5/d5-dpi-manifest.json`; matching `d5/d5-*-1.25x-*` / `*-1.5x-*` |
| Historical eight-scenario performance report (its opening “current acceptance” paragraph is an obsolete historical status, superseded by this document and `d5/verification.txt`) | `d5/performance-results.md` |
| Condensed historical performance summary | `d5/performance-summary.json` |
| Historical library before/after/comparison | `d5/library-*.json` |
| Historical accepted Stage summaries | `d5/stage-*-summary.json` |
| Current verification and preserved historical measurements | `d5/verification.txt` |
| Current four-scenario performance report and raw artifacts | `d5/current-performance/RESULTS.md`; `d5/current-performance/artifact-manifest.json` |
| Preserved 2026-11-27 performance run | `d5/current-performance-20261127/`; historical binary and method boundaries retained |
| Final packaged-app Home insight → Vault and Lab smoke | `d5/native-smoke-20261128/smoke.json`; nine selected screenshots/logs; real-library metadata, local only |
| Authoritative Home/Lab target review | `d5/target-review-20261128/target-manifest.json`; eight light/dark captures |
| Supplied icon/logo and executable provenance | `d5/asset-review-20261128/executable-icon.json`; `assets-manifest.json`; `verify-executable-icon.py` |
| Detailed current/historical UI matrix and limits | `UI_REGRESSION.md` |
| Motion measurements and limits | `MOTION_PROFILE.md` |
| Performance method, history and reproduction | `PERFORMANCE_PROFILE.md` |
| Feature disposition | `FEATURE_MATRIX.md` |
| Components and evidence mapping | `COMPONENT_MAP.md` |
| Design tokens and rules | `DESIGN_SYSTEM.md` |

Repository-root `design-evidence/` remains the location for D0–D4 historical captures and the old D5 48/46 record; it is not the current PNG inventory.

## 12. Acceptance decision

- **Current PASS:** source identity, internal/full tests, vet, new UI regressions `-count=5`, Windows/amd64 rebuild and artifact hash, screenshot inventory, headless scaled raster coverage, four-scenario performance, playback chain, dedicated settled idle, current real-library integrity, packaged Home insight → Vault/Lab paths and supplied PNG-derived executable icon provenance.
- **Current BLOCKED:** race detection because no gcc is available.
- **Current NOT_TESTED:** audible listening, GPU, hot-plug/output switching, native focus/resize, hidden/minimized native behavior, physical gestures, native 150%/200% and current native 125% Playback Stage. The Lab stage style selector/toggle also remains incomplete after native click attempts.
- **Historical PASS/PARTIAL:** preserved D0–D5 measurements retain their original scope; no historical measured gate reported failure. The old visual matrix remains PARTIAL at 48 captures / 46 unique hashes.
- **Overall:** PARTIAL / BLOCKED for release. No publication, installation over 1.0.1 or stable-release relabeling is authorized.
