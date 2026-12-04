# musme Design & Experience — Feature Matrix

**Status:** Current branch `musme/design-experience`, HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; remediation remains uncommitted and the verified build embeds `vcs.modified=true`. Current source tests, new UI regressions `-count=5`, Windows/amd64 rebuild, screenshots, four-scenario performance and real-library integrity passed. D0–D5 evidence remains historical. Release is **PARTIAL / BLOCKED** for untested native/hardware/listening gates. Exact Must/Should status and skip consequences are in `DESIGN_ACCEPTANCE.md`.

## 1. Reading the matrix

- **Must** means Design & Experience release acceptance depends on it.
- **Should** means it may be deferred only with its risk and NOT_TESTED/BLOCKED status recorded.
- **Optional** means it may remain unavailable if the UI says so truthfully.
- **Skip consequence** states what is lost or what must be shown instead; it prevents a missing capability from being disguised as a completed one.
- **Current boundary:** HEAD is `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; later remediation remains uncommitted. The verified current rebuild is 30,172,160 bytes, SHA-256 `966aecf782dcfb77fb135719824e5d45f7fd850b81e5342f564252e1a8c2922a`, revision `1c9f64e`, modified=true. The independent package-root executable is byte-identical to this rebuild; the `52a95db` executable remains historical evidence only.
- **Historical evidence boundary:** recorded PASS values apply only to the binary, fixture, host and method named in the evidence. Missing historical baseline binaries cannot be re-hashed now.
- **DPI boundary:** current 1.25×/1.5× PNGs are `ui.Tester.SetScale` headless raster coverage, not physical/system scaling. Native 125% Stage is historical; native 150% and 200% remain NOT_TESTED.

## 2. Playback and library

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Real local playback | Must | `RELEASE_ACCEPTANCE.md` §2: decoder/device/clock tests PASS; audible listening NOT_TESTED | Preserve the existing engine and shared player state | Cannot ship the player as audibly verified |
| Stable track ID | Must | `RELEASE_ACCEPTANCE.md` §3: UUID migration, rename/move and favorites PASS | Use IDs for favorite, queue and history | Favorites/playlists can attach to the wrong file |
| Output device selection | Must | `RELEASE_ACCEPTANCE.md` §4: enumeration, pinning and persistence PASS | D2 Signal opens Settings → Playback; real click-route test PASS | Users cannot choose a real endpoint |
| Hot-plug recovery | Must | NOT_TESTED, one render endpoint | Keep error/fallback truthful | Blocks release; do not claim support |
| WASAPI exclusive / bit-perfect | Optional | §4: not attempted | Hide or mark unsupported | Never label shared mode as bit-perfect |
| Progress seek | Must | §2 seek test plus D5 click/keyboard regressions `-count=5` | Click/drag/keyboard with preview/commit separation | Core player interaction is incomplete |
| Queue and transport | Must | Existing native player bar; D4 drawer/action/focus/history tests `-count=5` | One shared model across bar/stage/drawer; stable row identity, preserved Previous history, current-audio protection and radio termination on every real edit | UI can show contradictory playback state, focus the wrong song or restart the current song |
| Favorites and playlists | Must | §3: stable ID behavior PASS; D2 recent-card actions PASS | Real actions on home, rows and stage | Home actions become decorative |
| Real cover artwork | Must | Existing artwork cache and source data | Track/album art or original placeholder | Do not use concept-image covers |
| Audible listening | Must | §2.1: NOT_TESTED | User listening check on an isolated build | Keep build `1.0.3-dev`; no audible PASS claim |

## 3. Signal / quality truthfulness

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Source format | Must | Existing local/source metadata | D2 uses decoded format or source-declared stream type; suffix is not quality evidence | Show Unknown; never infer lossless |
| Decoded PCM | Must when known | Player metrics expose stream/device data | D2 shows real sample rate/channels/format only after local decoded frames exist | Show Unknown before decoding and for remote sources |
| DSP / resampling | Must when known | DSP/PEQ not implemented; endpoint format is measured | D2 marks DSP/PEQ Not implemented and reports endpoint conversion, not app-side resampling | Mark not implemented/unknown |
| Output API / negotiated format | Must | §4: WASAPI mix format measured | D2 shows actual API and negotiated format only after local decoding | Do not copy values from concept art |
| Device name | Must | §4: real endpoint enumeration | D2 inspector plus Output Settings route to existing picker | Show Unknown until measured; never claim exclusive/bit-perfect |
| Quality detail surface | Must | D2 native Signal popover; logic and visible-geometry tests PASS | Source-declared quality plus measured playback fields; D5 real-audio chain PASS | No fake quality badge; audible/native multi-DPI checks remain NOT_TESTED |

## 4. Lyrics

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| QRC / Folia / enhanced LRC / TTML | Must | `RELEASE_ACCEPTANCE.md` §1.4 and lyric tests | Reuse existing parsers | Do not build a second parser |
| Bilingual lyrics | Must | Existing parser tests | Original/translation toggle | Mark unavailable if source lacks translation |
| Timed seek | Must | D5 real lyric click seeks timestamp plus offset and relocates the row, `-count=5` | Click valid timestamp, immediate relocation | Untimed text must not seek |
| Per-word timing | Optional | `52a95db` historically invented ordinary word timings with `SpreadWords`; current `internal/lyrics/lyrics.go` removes that synthesis and retains only source-supplied timings | Current `internal/app/ui_stage.go` uses one whole-line visual fallback (`stageWords`) when a line has no supplied word timings; `SpreadWords` remains only for explicit synthetic fixtures such as `perf_test.go`; current regressions passed | Fall back to per-line; never present inferred timing as source timing |
| Offset | Must | Existing lyric offset capability | D3 persists app-level offset and applies it to pane/stage lyric clocks | Do not modify music files without authorization |
| Sidecar/tag editing | Optional | No writer is implemented in this iteration | Remain unavailable; draft explicitly says memory only | Do not simulate a file write or modify real music files |
| Reading size / alignment | Must | D3 persisted settings and rendered lyric geometry test | Small/Medium/Large and Automatic/Left/Center | Keep the previous readable default; do not claim the control works without rendered geometry |
| In-memory draft | Must | D3 preview/apply/discard/undo/audition tests | Session-only edits keyed by source and stable track ID | Never write a sidecar or audio tag without separate authorization |
| Instrumental / missing distinction | Must | Parser/model states need UI mapping | Separate empty and instrumental states | Do not show a generic error or fake lyrics |

## 5. Vault / audit

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Read-only library audit | Must | `LIBRARY_AUDIT.md` and local index; D4 `internal/local/vault.go` plus app tests | Snapshot existing immutable catalog, check indexed paths/lyrics, report progress/cancel/retry | Keep existing audit entry; no invented summary or rescan |
| Metric filtering | Must | D4 metric, availability, search and compact-geometry tests `-count=5` | Measured metric opens matching filtered records; unscanned cards are intentionally disabled; filters compose with real availability | A measured metric must not be a dead button; an unscanned metric must not pretend to be a zero-valued filter |
| Unknown vs zero | Must | D4 local/app tests distinguish non-nil zero from nil `notScanned`; unreadable lyrics stay errors | Explicit Unknown/未扫描 and 0 | Never render missing or unreadable data as zero/missing |
| Duplicate detection | Optional | D4 RecordingID/FileID group tests; incomplete identity makes a zero inconclusive | Read-only suspected-duplicate list with coverage disclosed | Never auto-merge or claim complete duplicate coverage without both IDs |
| File availability / technical metadata | Must when scanned | D4 live `os.Stat`; indexed duration/size/gain only | Show scanned evidence and timestamp; codec/sample rate/channels remain not scanned | Mark not scanned |
| Batch change preview | Must | D4 read-only impact estimate and visible no-change warning | Preview affected counts without mutating files | No delete/move/re-encode/upload action |
| Batch mutation / deletion | Optional | Not implemented; Vault has no writer or merge path | Remain unavailable | No delete/move/re-encode/upload action |
| Report export | Optional | D4 selected-path JSON export test and stable lower-camel keys | Export the existing snapshot with `0o600` permissions | Mark unavailable rather than simulate progress |

## 6. Lens / command palette

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Ctrl+K local palette | Must | D4 `TestLensShortcutAndFocus`, `-count=5`; Ctrl on Windows, Cmd on macOS | App-scoped command with existing shortcut handling | Omit only with documented shortcut conflict |
| Song/album/artist/playlist search | Must | D4 real `music.Source.Search` integration and playback tests | Reuse real search and stable IDs; track context menu uses real queue actions | Do not show unverified commands |
| Settings commands | Must | D4 command model opens existing settings pages and capability-gated sections | Open real pages/actions | No placeholder command rows |
| Keyboard navigation | Must | D4 Up/Down/Enter/Escape, compact command geometry and focus tests `-count=5`; native window-manager restoration NOT_TESTED | Native list/input behavior; close restores prior focus where the platform supports it | Palette is not acceptable; unmeasured native focus restoration must stay NOT_TESTED |
| Debounce / stale results | Must | D4 rebuild keeps one pending timer; old query/closed/source replies and Escape/backdrop cleanup rejected `-count=5` | 220 ms debounce and generation/source/query guards | Running `Source.Search` calls have no context and cannot be aborted; stale replies must never execute |
| LLM / network assistant | Optional | Not part of the product | None | Do not add a resident service |

## 7. Pulse / Flow / Lab

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Hover/selection micro-interaction | Must | MyGo animation API available | 120/160 ms, reduced-motion aware | Immediate state change is acceptable fallback |
| Drawer transition | Must | D4 queue drawer uses the native 220 ms enter/exit transition and direct reduced-motion path; D5 Stage active-frame p95 1.1 ms | 220 ms, reversible, stop when settled | Direct display under reduced motion |
| Cover-to-stage | Must | Existing playback stage | 320 ms reversible transition | No positional animation under reduced motion |
| Real audio-reactive visual | Optional | Implemented PCM spectrum: `internal/player/stream.go` uses a 1024-point FFT and 24 logarithmically spaced bands (40 Hz–14 kHz), measured while decoding and retained for 10 s; `Player.Levels` feeds native visualizers | Current automated tests passed; native runtime/DPI/GPU behavior is not revalidated; do not substitute synthetic activity for PCM | Static progress plus “not implemented” when no measured levels are available |
| Smoke progress / smoke background | Optional | Existing three Lab toggles | Preserve persisted compatibility, default off | Do not silently remove user settings |
| Economy mode | Must | Current `motionSuspended()` covers Energy Saver, hidden and minimized windows; Tilt passes `sparksEnabled(c)`; current automated tests passed | Stop fog, smoke, sparks and cover morphs; playback/seeking continue | Reduced motion remains mandatory; native hidden/minimized frame behavior is still NOT_TESTED |
| Lab preview | Must | D3 Demo preview, compact geometry test and screenshots | Synthetic content marked Demo; preview-first below 820 px | Do not send fake state to player |
| Restore defaults | Must | D3 scoped-reset behavior test | Reset visual/lyric Lab settings only | Never reset volume, device, offset, security or source settings |
| Stable ID / secret / source verification toggles | Optional | Security mechanisms already implemented | Read-only status in relevant pages | Must not become disableable experiments |

## 8. Security and release constraints

| Capability | Requirement | Evidence (historical unless marked current) | Design-iteration target | Skip consequence |
|---|---|---|---|---|
| Plugin source verification | Must | `PLUGIN_SUPPLY_CHAIN_REPORT.md` | Keep enforced and auditable | No release with weakened verification |
| Secret encryption | Must | `SECRET_STORE_REPORT.md` | Keep storage sealed | No plaintext credential migration regression |
| Real library read-only | Must | `FILE_INTEGRITY_DIFF.md` | Before/after scan snapshot | Stop and investigate any modification |
| No cgo | Must | Go module and build baseline | Preserve `CGO_ENABLED=0` builds | Do not introduce native dependencies |
| Existing release gates | Must | `RELEASE_ACCEPTANCE.md` | Inherit, do not replace | Design acceptance cannot override release acceptance |
| Formal version bump / publish | Optional | Current `1.0.3-dev` | Keep Design & Experience dev label | No unauthorized release |
