# musme Design & Experience — D5 Acceptance

> **2026-11-28 supersession:** The dated D5 acceptance below retains its original `52a95db` scope. Final uncommitted remediation was rebuilt as 30,258,688 bytes / SHA-256 `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc` and repackaged with supplied brand/icons. Final four-scenario performance passed (worst active p95 9.0 ms); dedicated settled idle passed with 0 unique frames in the final 10 s; playback advanced 91.80 s with 93/93 device-open/playing samples and 0 underruns; 830 library files / 8,972,990,824 bytes were unchanged. Current native smoke passed the exercised Home/Vault/Lab paths, but the Lab stage selector/toggle remains incomplete. The current native 125% Stage is **NOT_TESTED**; the historical Stage PASS below does not transfer to the final binary. Audible playback, GPU, physical 150%/200%, hot-plug, complete focus/resize, hidden/minimized native behavior and physical gestures remain **NOT_TESTED**. Current authoritative records are `musme_design_experience_kit/musme_design_kit/design-evidence/{DESIGN_ACCEPTANCE.md,README.md,UI_REGRESSION.md,PERFORMANCE_PROFILE.md}` and `d5/{current-performance,native-smoke-20261128,target-review-20261128,asset-review-20261128}/`. Overall remains **PARTIAL / BLOCKED**; no installation over 1.0.1 or publication occurred.

- **Date:** 2026-11-27
- **Version:** `1.0.3-dev` (Design & Experience dev; not a stable `1.1.0` release)
- **Branch:** `musme/design-experience`
- **Application source revision:** `52a95dbeb2bb08750198262483b84f3a5ae67dfc`
- **Overall verdict:** **PARTIAL**

No measured gate failed. Overall acceptance remains PARTIAL because the unmeasured native, hardware and listening gates listed below are required for release acceptance and were deliberately not converted into PASS claims.

## 1. Stage and safety record

| Stage | Commit | Result |
|---|---|---|
| D0 baseline | `51d1242` | Read-only audit and captured baseline |
| D1 design foundation | `d26eb7e` | Copper/Graphite theme and native components |
| D2 Home and Signal | `c09e117` | Truthful listening state and signal fields |
| D3 lyrics, Lab and motion | `5909e0a` | Lyric tools, previews and motion policy |
| D4 Vault, Lens and queue | `52a95db` | Audit surface, command palette and queue drawer |
| D5 validation and package | This change set | Matrix, interactions, performance, library integrity and Windows test package |

- Existing user changes were preserved. The supplied `musme_design_experience_kit/` remains untracked and is excluded from stage commits.
- The installed `1.0.1` application was not replaced.
- No commit was pushed and no release was published.
- No real music file was moved, deleted, retagged, transcoded or uploaded.
- The application remains the native Go/MyGo Windows application; no Electron or WebView migration was introduced.

## 2. Required gates and skip consequences

**Must** rows block a formal release claim. **Should** rows may be deferred only with the stated risk recorded. NOT_TESTED is not PASS.

| Required? | Gate | Verdict | If skipped |
|---|---|---|---|
| Must | Existing player, queue, stable IDs, lyric parsers, PCM spectrum and native widgets remain in use | PASS | Would make the D1–D4 compatibility claim unverifiable |
| Must | No overwrite of uncommitted work or installed 1.0.1; no publication | PASS | Would violate the authorized execution boundary |
| Must | Seven populated surfaces plus empty Home, light/dark, 1280×800 / 1440×900 / 1920×1080 | PASS — 48 PNGs | Would leave required layouts and empty/error-adjacent states unaccepted |
| Must | Geometry, opacity and horizontal-overflow checks before each capture | PASS | A filename or green build alone would be false visual evidence |
| Must | Progress click and keyboard bounds | PASS — `-count=5` | Seeking behavior could regress unnoticed |
| Must | Lyric click seeks and current line relocates | PASS — `-count=5` | The lyric stage could display a false current line |
| Must | Lab/lyric/playback settings survive the real JSON load/save path | PASS — `-count=5` | Settings could appear to work only in memory |
| Must | Full internal behavior suite | PASS — 9 packages | Would leave cross-package behavior unverified |
| Must | MyGo stored-value and goroutine checks | PASS | Native view identity/lifetime defects could reach users |
| Must | Windows/amd64 development build | PASS | No runnable Windows test artifact |
| Must | Same-machine baseline/current process and frame comparison | PASS for measured gates | No evidence that the new experience preserves startup, memory and frame budgets |
| Must | Normal playback device chain and zero underruns | PASS — 93/93 samples per build; Stage 43/43 per build | A visually playing row would not prove decoded output |
| Must | Settled cold/warm/idle frame behavior | PASS — zero frames in final 10 s | Idle views could waste CPU without detection |
| Must | Native 125% DPI Playback Stage with real song and timed lyrics | PASS | Headless geometry would not prove the native Stage presentation |
| Must | Real-library before/after integrity | PASS — 828 files unchanged | The validation itself could not be called read-only |
| Must | Independent Windows test package with exact binary, resources, docs, notices and hashes | PASS | The reviewed binary could not be reproduced or distinguished from a rebuild |
| Must | Audible playback reviewed by a listener | NOT_TESTED | Device-open and decoder peak do not prove the listener heard correct sound |
| Must | GPU utilization | NOT_TESTED | Frame timing alone does not establish GPU load |
| Must | 150% and 200% DPI visual matrix | NOT_TESTED | Text, hit targets and overflow remain unmeasured at those scales |
| Must | Hot-plug and output switching | NOT_TESTED | Recovery from endpoint changes remains unknown |
| Must | Native focus/resize checks for every surface | NOT_TESTED | Tester focus and logical-size geometry do not prove window-manager behavior |
| Should | Hidden/minimized frame behavior | NOT_TESTED | Background rendering policy remains unmeasured |
| Should | Native gesture review for drag, context menu and touch | NOT_TESTED | Automated actions do not prove physical pointer/touch ergonomics |

The skipped Must rows keep the release verdict at PARTIAL. They are follow-up work, not defects hidden by this document.

## 3. Final automated validation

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

Cross-compilation is a source compatibility check only. No non-Windows runtime was tested, and the Windows test package remains Windows/amd64 only.

## 4. Visual and interaction evidence

`TestDesignD5Matrix` generated 48 unique PNGs covering Home, Song List, Playback Stage, Signal, Vault, Lens and Lab, plus empty Home, in both themes at all three logical sizes. Each capture asserted substantive anchors, nonzero bounds, opaque anchor-center pixels and no horizontal semantic overflow before writing the PNG.

Independent verification recomputed PNG dimensions and SHA-256 from `design-evidence/d5/d5-manifest.json`; all 48 entries passed. The six empty-Home captures and all remaining matrix images were inspected. Playback Stage is deliberately fixed dark, so its light/dark files are byte-identical. The Song-list fixture displays `Buffering…` because the synthetic source has no decoded audio; that fixture limitation is not used as playback-chain evidence.

The four D5 interaction tests run five times each and cover:

- progress click commits near the selected position;
- keyboard seeking respects declared step and bounds;
- lyric click seeks and relocates the active line;
- Lab, lyric and playback values round-trip through the production JSON settings path.

## 5. Performance comparison

Measured on one Windows host at 125% display scaling, normal 60 Hz cap, isolated profiles and pinned baseline/current binaries. Active p95 excludes the first two unique frames; repeated repaint records are counted. The target is p95 ≤16.7 ms, not maximum latency.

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

The accepted current run was inspected in the native window at 120 DPI / 125%: `Die alte Norne`, playing transport, Now Playing, Stage controls and `Stage frame budget line 016` were present, and the accessibility tree matched the screenshot. An earlier current run that never opened Stage was preserved and rejected even though the sampler's frame-count/p95 gate printed PASS.

## 6. Exact reviewed binaries

```text
baseline
29,762,560 bytes
SHA-256 a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382

current
30,115,328 bytes
SHA-256 66e16463e8d0a3ea0bbc8fe65e49895f412fb2abc83eb01d03fbd3122b11d8ac
```

The packaged current executable is byte-for-byte the measured current binary, not a later rebuild. Go build metadata identifies application revision `52a95dbeb2bb08750198262483b84f3a5ae67dfc`; D5 changes after that revision are validation tests, scripts and documentation. Build metadata also records `vcs.modified=true`, as expected for the uncommitted D5 test/documentation work at build time.

## 7. Real-library integrity

The real library at `C:/Users/wuxi3/Desktop/music` was bracketed by read-only recursive manifests before and after all eight performance scenarios:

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

The comparison checks additions/removals, file type, size, nanosecond mtime, SHA-256 and symlink target. No changed entries were found.

## 8. Independent Windows test package

Destination:

```text
C:\Users\wuxi3\Desktop\musme-design-experience-1.0.3-dev
```

The package contains the exact reviewed `musme.exe`, `icon.png`, `.mygo-files`, acceptance and validation documentation, the AGPL license, vendored dependency notices/licenses and `SHA256SUMS`. Every package file hash is verified. The package is a portable development test artifact, not an installer; it does not replace the installed 1.0.1 application and was not published.

## 9. Evidence index

| Evidence | Location |
|---|---|
| 48-image manifest and PNGs | `design-evidence/d5/` |
| Eight-scenario performance report | `design-evidence/d5/performance-results.md` |
| Condensed performance summary | `design-evidence/d5/performance-summary.json` |
| Library before/after/comparison | `design-evidence/d5/library-*.json` |
| Accepted Stage summaries | `design-evidence/d5/stage-*-summary.json` |
| Independent verifier output | `design-evidence/d5/verification.txt` |
| Detailed UI matrix and limits | `UI_REGRESSION.md` |
| Motion measurements | `MOTION_PROFILE.md` |
| Performance method and reproduction | `PERFORMANCE_PROFILE.md` |
| Feature disposition | `FEATURE_MATRIX.md` |
| Components and evidence mapping | `COMPONENT_MAP.md` |
| Design tokens and rules | `DESIGN_SYSTEM.md` |

## 10. Acceptance decision

- **PASS:** implemented D0–D5 scope, measured layout/interaction/performance gates, native 125% Stage, package integrity and real-library read-only integrity.
- **PARTIAL:** formal release acceptance, solely because audible listening, GPU utilization, 150/200% DPI, hot-plug/output switching, native focus/resize coverage and hidden/minimized behavior remain NOT_TESTED.
- **FAIL:** none in the measured gates.

This document does not authorize installation over another release, publication, or relabeling `1.0.3-dev` as a stable `1.1.0` release.
