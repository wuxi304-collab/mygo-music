# musme Design & Experience — Motion Profile

**Status:** Current branch `musme/design-experience`, HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e`; remediation remains uncommitted and the verified build has `vcs.modified=true`. Current tests and new UI regressions `-count=5` passed. Numeric D1–D5 measurements and native 125% Stage remain historical; the final current-only four-scenario performance run passed separately. Release is **PARTIAL / BLOCKED**: GPU, audible playback, physical/native 150%/200%, hot-plug, native focus/resize, hidden/minimized native behavior and physical gestures remain NOT_TESTED.

## 1. Timing tokens

| Motion | Duration | Purpose |
|---|---:|---|
| Hover / tint | 120 ms | Immediate pointer feedback without delaying the action |
| Selection / state | 160 ms | Confirms a changed native control or route |
| Drawer / overlay | 220 ms | Spatial open/close transition; reversible |
| Cover-to-stage | 320 ms | Connects the player-bar cover to Now Playing |
| Lyric line glide | Playback-derived | Keeps the active line readable; not a decorative loop |

These are design targets for the existing native MyGo animations, not a claim that every platform paints at 60 Hz.

## 2. Mandatory stop conditions

Current `internal/app/ui_kit.go:122–140` treats desktop `ReduceMotion`, persisted Energy Saver, a hidden window or a minimized window as reduced motion. Energy Saver is a user setting; the OS preference remains mandatory and cannot be disabled by Lab. Hidden/minimized native behavior has not been exercised, so this is a source-level correction, not a measured runtime PASS.

When reduced motion is active:

- Fog does not move or request decorative frames.
- Progress smoke and stage sparks are not drawn.
- Cover-to-stage morphs use the direct/reduced path.
- The D4 queue drawer uses its direct native path without the 220 ms enter/exit transition.
- The stage does not schedule repeated spring, glow, drift or spark frames.
- Playback, seeking, lyric-clock offset, text edits and transport remain operational.

Paused playback also stops stage sparks and progress smoke. Synthetic Lab previews never call the audio engine. Current Stage code passes `a.sparksEnabled(c)` to Tilt, fixing the Energy Saver spark exception found in `52a95db`; because that spark predicate also uses `reducedMotion`, hidden/minimized state is included in source.

## 3. Frame scheduling

The lyrics pane asks for a frame when the next timed line begins. The stage uses `stageNextFrame` (`internal/app/ui_stage.go:171`) only while playing and not reduced:

- Active word spring/fill/glow requests animation frames.
- Drift is sampled a few times per second.
- A quiet gap waits for the next word or a bounded 250 ms refresh.
- Reduced motion skips this decorative scheduler entirely.

`TestReducedMotionStopsStageFrames` historically verified that both the OS preference and Energy Saver left no pending decorative stage frames after settling. The current internal suite, including frame-budget tests, passed; new UI regressions passed `-count=5`. Hidden/minimized cases can establish headless scheduling behavior, but native hidden/minimized window behavior remains NOT_TESTED. Existing `TestNowPlayingFrameBudget` remains the normal-motion budget gate.

## 4. Historical D3 verification

| Check | Result | Evidence |
|---|---|---|
| OS Reduce Motion stops stage frames | PASS — `-count=5` | `TestReducedMotionStopsStageFrames` |
| Energy Saver stops stage frames | PASS — `-count=5` | Same test |
| Energy Saver disables decorative Lab switches | PASS — `-count=5` | `TestLabSwitchAndScopedReset` |
| Reading size changes rendered lyric geometry | PASS — `-count=5` | `TestLyricReadingStyleChangesRendering` |
| Lyrics, Stage and Lab visual states | PASS — 11 headless frames inspected | `design-evidence/d3/` |
| Full internal suite | PASS — 9 packages | `go test ./internal/...` |
| MyGo vet | PASS | `go tool mygo vet .` |
| Windows development build | PASS — `1.0.3-dev` | SHA-256 `252c6d21952485e409abab3aa383afd7dedc23864dcdb66eea11d794d379e333` |

## 5. D4 overlay verification

The queue drawer uses the same 220 ms native enter/exit transition in normal motion and bypasses it when `reducedMotion` is true. Its open/close, Escape/backdrop, focus restoration and compact-control tests pass with `-count=5`; `TestQueueDrawerRestoresFocus` advances beyond the transition before checking restored focus. Lens has no decorative transition and cancels pending search work on every close path.

## 6. Historical D5 native Stage verification

The Stage was opened with Ctrl+L immediately when each native window appeared. Sampling began after the opening transition, with the normal 60 Hz cap, one copied real song and a clearly identified temporary synthetic timed LRC.

| Build | Window | Sampled frames | p50 | p95 | Max | Playback |
|---|---|---:|---:|---:|---:|---|
| Baseline | 1180×780 physical / 944×624 logical, 120 DPI | 7,212 | 0.5 ms | 1.1 ms | 8.6 ms | 43/43 device-open, 0 underruns |
| Current | 1180×780 physical / 944×624 logical, 120 DPI | 7,104 | 0.5 ms | 1.1 ms | 7.9 ms | 43/43 device-open, 0 underruns |

The current native screenshot and accessibility tree showed the real track, active transport, Stage controls and a changing synthetic lyric line. An earlier current run that did not open Stage was retained as rejected evidence and is not counted. Raw historical verification is in `musme_design_experience_kit/musme_design_kit/design-evidence/d5/verification.txt`.

Native GPU work, audible playback, physical/system scaling, hot-plug behavior, native focus/resize and hidden-window motion remain **NOT_TESTED**. The historical D5 matrix had 48 captures / 46 unique SHA-256 hashes; Stage light/dark pairs were byte-identical at 1440×900 and 1920×1080 and differed at five pixels at 1280×800.

Current scoped evidence is 80 PNG rows / 79 unique hashes: primary 48/48, supplemental 20/20 and DPI 12/11. Only the 1.5× Stage light/dark pair intentionally reuses the same dark Stage. Its 1.25×/1.5× files are `ui.Tester.SetScale` headless raster output, not native Windows or physical-display DPI tests. Native 125% Stage above remains historical.
