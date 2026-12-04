# Performance profile — musme 1.0.3-dev

**Evidence boundary:** Sections 1–10 retain their original historical measurements. Current branch `musme/design-experience` is at HEAD `1c9f64e929eee91c03debe109283fd6f6f29dc5e` with later uncommitted remediation. The final Windows/amd64 artifact is 30,258,688 bytes, SHA-256 `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc`, Go 1.27.3, `CGO_ENABLED=0`, revision `1c9f64e`, modified=true. Its current-only four-scenario rerun **PASSED** on 2026-11-28; §11 records the final results, corrected idle method and older comparison boundaries. Historical PASS rows are not substituted for current claims.

Diagnosis first. What was measured, on what build, and which bottlenecks were
actually found. Nothing here was optimized on a number alone, and no forced GC
or shorter audio buffer was added to make a working-set figure look better.

## 1. Build and environment

```text
OS            Windows, Intel(R) Core(TM) Ultra 9 275HX, 24 logical processors
Go            go1.27.3 windows/amd64
Build         go tool mygo build -skip-build-command -skip-installer
              12.5 s, musme 1.0.3-dev
Artifact      build/windows-amd64/musme.exe, 29,731,328 bytes (28.4 MB)
Library       C:/Users/wuxi3/Desktop/music — 300 audio files, read only
Runtime data  isolated APPDATA and LOCALAPPDATA under the system temp folder;
              the installed musme data and the music files were untouched
```

The artifact is 297 KB larger than the 1.0.2 baseline, which is the
observability, identity, secret and profiling code added in G1–G5. There is
still no cgo and no frontend step. The G6 closeout rebuilt the same code at
29,752,320 bytes (28.37 MiB, SHA-256 `34192433…810cef8`); that final artifact
is recorded in `RELEASE_ACCEPTANCE.md` §9.3 and is the binary under release
validation.

## 2. How it was measured

| Hook | What it gives |
| --- | --- |
| `MM_METRICS=<file>` | One JSON line a second: frames decoded, peak, position, underruns, device, goroutines, `runtime.MemStats.HeapAlloc` |
| `MM_PLAY=<n>` | Plays n library songs on start, without simulated clicks |
| `MUSME_PPROF=<dir>`, `MUSME_PPROF_SECONDS=<n>` | CPU profile for n seconds from process start, then a heap profile and a goroutine dump. Files, not a port |
| `MYGO_FRAME_STATS=1`, `MYGO_UNCAPPED=1` | The engine logs every frame over 8 ms with its four phases and the GPU work |
| Windows `Get-Process` | Process CPU seconds, working set, private bytes, handles, thread count |

One caveat on the CPU profile: on Windows, most of the app's time is in native
blocking calls (the message loop and the WASAPI wait). Go's CPU profiler
attributes that time to `runtime.cgocall`/`syscall.SyscallN`, and its reported
"total samples" is larger than the wall-clock time. It is useful for finding a
Go-side hot spot, not for quoting a CPU percentage. The CPU percentage below
comes from the Windows process counter.

## 3. Startup

Time from process creation to the first visible top-level window, 20 ms polling:

| Run | Data directory | Time to window | CPU after settle | Working set | Private bytes | Heap |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Cold | fresh, index built on this run | 0.216 s | 1.77 s over 30 s | 176.6 MB | 188.2 MB | 12.4 MB |
| Warm | index already there | 0.305 s | 2.36 s over 20 s | 175.3 MB | 186.8 MB | 8.2 MB |

The 0.09 s difference is within the noise of a 20 ms window poll, so there is
no evidence that a warm start is slower; both are about 0.2–0.3 s. The heap is
lower on the warm run because the first start builds the index and keeps the
covers. 97–102 threads and 731–758 handles are the native UI and audio
backends, not Go goroutines (4 at rest).

## 4. Idle

A 25 s run with the frame hook on:

```text
CPU total         0.94 s over 25 s, including startup
Working set       131.4 MB
Private bytes     140.7 MB
Heap              5.28 MB
Goroutines        4
Frames over 8 ms  1 — frame 1, 125.6 ms, of which 100.8 ms was the first present
```

After the first frame, no frame crossed the 8 ms threshold. The first frame's
cost is one-off GPU setup (94 instances in 9 batches). This is the first
measurement in this project of the rendered frame budget rather than only the
source-level `perf_test.go` assertions.

## 5. Playback, 90 seconds

`MM_PLAY=3`, real library, real decoders and the real WASAPI device:

```text
Decoded frames    3,991,552          Underruns          0
Position          89.3 s of 229.3 s  Peak              0.857
Device            扬声器 (Realtek(R) Audio), 48000 Hz 2ch 32-bit float
CPU total         5.45 s over 90 s, including startup (~6% of one core)
Working set       178.1 MB           Private bytes     179.7 MB
Goroutines        6                  Heap              13.2 MB
Frames over 8 ms  2 — frame 1 at 71.5 ms, frame 2 at 14.8 ms, none after
```

Heap over the run, from the one-a-second metrics:

| Sample | Heap | Goroutines | Note |
| ---: | ---: | ---: | --- |
| 0 | 152.7 MB | 8 | index build and cover cache still settling |
| 26 | 9.0 MB | 8 | collected by the runtime without being asked; 1.21 M frames decoded |
| 52 | 10.2 MB | 8 | 2.36 M frames |
| 78 | 8.3 MB | 8 | 3.51 M frames |
| 104 | 12.3 MB | 6 | 4.65 M frames |

The startup peak (the largest sample across all runs was 209 MB) is transient:
it is the index, tags and cover bitmaps of a 300-track library being built at
once, and the runtime collects it by the third second. Across 90 seconds of
playback there is no upward trend, no growth in goroutines, and no underrun.
`TestPlayerDoesNotLeakGoroutines` says the same at the unit level: 3 goroutines
after six songs, 3 after twelve, in a fresh player.

## 6. CPU profile

Top of `cpu.pprof`, 90 seconds of playback:

```text
      flat   cum   where
   262.7s  262.9s  runtime.cgocall -> syscall.SyscallN
    87.2s   87.2s  mygo/audio.run
    87.5s   87.5s  mygo/internal/windows.(*Backend).Run
    86.4s   86.4s  mygo/audio.(*wasapiDevice).write
    87.5s   87.5s  mygo/internal/windows.(*composition).watch.func1
```

This is not 295% CPU: see §2. It says that the threads spend their time inside
Windows calls — the message loop and writing to WASAPI — which is what a
native player should do. No Go-side function (decoder, tag reader, lyric
parser, UI builder, allocator) appears in the top 20. The bottleneck, such as
it is, belongs to the platform and is inherent in playing audio and drawing a
window; there is no Go hotspot to optimize.

## 7. Synthetic large libraries

No 10,000-file folder was created on disk. Two benchmarks use made-up entries
and a made-up index, so the cost of the data structures is measured without
changing the listener's library.

Catalog build, `BenchmarkBuildCatalog` (`go test -bench`, 24 logical cores):

| Tracks | ns/op | bytes/op | allocs/op |
| ---: | ---: | ---: | ---: |
| 300 | 606,045 | 498,211 | 6,163 |
| 3,000 | 8,346,835 | 4,736,262 | 57,829 |
| 10,000 | 28,948,205 | 15,888,111 | 191,023 |

Opening an index, `BenchmarkOpenLargeIndex` (JSON decode plus catalog build,
no scan):

| Tracks | ns/op | bytes/op | allocs/op |
| ---: | ---: | ---: | ---: |
| 300 | 1,450,890 | 824,380 | 4,471 |
| 3,000 | 12,222,560 | 7,940,000 | 42,511 |
| 10,000 | 33,778,210 | 30,524,481 | 140,609 |

Both scale roughly linearly: a 10,000-track library takes about 34 ms to open
and 30 MB of short-lived allocation. That is not a startup bottleneck next to
the 0.2–0.3 s native window startup, so no index rewrite is justified.

## 8. Lyrics and frame budget

| Benchmark | ns/op | bytes/op | allocs/op |
| --- | ---: | ---: | ---: |
| Parse an 80-line enhanced/QRC song | 99,102 | 47,493 | 579 |
| Build an 80-line bilingual song | 113,445 | 139,307 | 1,316 |
| Find the current line while playing | 420 | 401 | 3 |

A song's lyrics are parsed once on load, at about 0.1 ms; the per-tick lookup
is 420 ns. No lyric optimization is justified.

The source-level frame budget tests (`internal/app/perf_test.go`) and cover
tests, including the 2000-pixel cover to a 96-pixel thumbnail budget
(`artwork_test.go`), still pass. The live frame log in §4–§5 agrees with them.

## 9. What was changed, and what was deliberately not

Added, all behind environment variables and inert by default: the pprof hook
(`internal/app/debug_profile.go`), a goroutine-leak test, and the benchmarks
above. No product behaviour changed.

Considered and rejected:

* **Forcing a GC after the first scan.** It would lower the peak heap figure,
  but the runtime already collects it by the third second, and a forced
  collection during playback is exactly the kind of pause that causes an
  underrun. No evidence justifies it.
* **A smaller audio buffer to lower the working set.** Zero underruns across
  90 seconds and 3.99 M frames; the working set is mostly the native UI, not
  audio. Trading playback stability for a number would be a regression.
* **Trimming the cover cache.** The cache has a 64 MB cap, single-flight
  loads and a decoded-size budget, all tested; the heap settles near 8 MB.
* **Rewriting the index for large libraries.** 34 ms to open 10,000 tracks.

## 10. Verdicts

| Item | Verdict | Evidence |
| --- | --- | --- |
| Cold and warm startup | PASS | 0.216 s cold, 0.305 s warm to a visible window |
| Go heap, private working set | PASS | §3–§5; transient startup peak, steady 8–13 MB heap |
| Native UI resources | PASS for the sampled runs | 97–102 threads, 648–758 handles, one slow first frame |
| Cover cache and lyric rendering | PASS | art tests, lyric benchmarks, live frame log |
| Playback CPU | PASS | 5.45 s CPU over 90 s including startup, 0 underruns |
| UI frame budget | PASS | no frame over 8 ms after the first two |
| Goroutine leaks | PASS | 3 → 3 over six more songs; binary 8 → 6 over 90 s |
| Long-play memory growth | PASS | no upward heap trend over 90 s |
| Default configuration (300 files) | PASS | §3–§5, real library read only |
| Synthetic large-library index | PASS | 10,000 tracks open in 34 ms |
| Bottleneck found requiring a change | None | Go-side work absent from the profile's top 20 |
| GPU utilisation | NOT_TESTED | no GPU counter was sampled; frame log only |

## 11. Final current rerun and historical comparisons

### Final current-only rerun — 2026-11-28

The final current-only cold/warm/idle/playback rerun **PASSED** against `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc`. First-visible times were 872.7/345.4/324.2/326.2 ms; active p95 was 9.0/3.9/2.7/2.5 ms and active max was 24.0/7.6/8.4/13.7 ms. The dedicated idle scenario measured 0 unique frame requests in its final ten seconds after a declared quiet period; cold/warm/playback idle verdicts are **NOT_TESTED**, not PASS. Playback had 93/93 device-open and playing samples, advanced 91.80 s, had zero underruns and decoder peak 0.8571. The real library remained identical at 830 files / 8,972,990,824 bytes. Graceful `WM_CLOSE` did not exit the four processes; each exact child PID was terminated and independently verified absent. Raw evidence is in `d5/current-performance/` (`RESULTS.md`, `suite.json`, `summary.json`, experiments and library comparison). GPU, audible playback and physical/system 150%/200% remain NOT_TESTED.

| Scenario | First visible ms | CPU after visible s | WS peak MiB | Private peak MiB | Active p95 / max ms | Final unique frames / records / fps | Measured verdict |
|---|---:|---:|---:|---:|---:|---:|---|
| Cold | 872.7 | 1.77 | 323.66 | 335.98 | 9.0 / 24.0 | 0 / 0 / 0.0 | PASS |
| Warm | 345.4 | 1.19 | 289.59 | 306.81 | 3.9 / 7.6 | 0 / 0 / 0.0 | PASS |
| Idle | 324.2 | 1.27 | 289.36 | 306.18 | 2.7 / 8.4 | 0 / 0 / 0.0 | PASS |
| Playback | 326.2 | 4.73 | 315.78 | 324.05 | 2.5 / 13.7 | 10 / 20 / 1.0 | PASS |

**Dated method correction (2026-11-28):** `MYGO_FRAME_STATS` can emit repaint records sharing a normal frame's number. Settled idle therefore counts unique frame-request numbers, while repaint records remain diagnostics. The idle scenario waits at least 25 seconds after first visibility, then 2.0 seconds without a new unique frame, subject to a 60-second deadline, before measuring ten seconds. A loading burst is not accepted as settled idle. Bounds remain unchanged: active p95 <= 16.7 ms and settled idle <= 3.0 unique-frame requests/s. The four Python regressions in `scripts/test_design_d5_performance.py` pass. The earlier all-record idle interpretation below is preserved only as historical method and is not used for the final verdict.

The 2026-11-27 current-only rerun against `d488649d091008bb3f5e34dc008ed5f71422c4b4d439df63c16379c707c7650d` reported first-visible times 574.1/174.0/172.5/173.5 ms, active p95 2.50/1.70/1.60/0.50 ms, 92.00 s playback advance and 828 unchanged files / 8,909,986,330 bytes. Its preserved raw evidence is `d5/current-performance-20261127/`; those values are not the final package result.

### Historical D5 baseline/current comparison

D5 kept the historical diagnosis above and added a baseline/current comparison on one Windows host at 125% scaling, normal 60 Hz cap, isolated profiles and the real 828-file library. The source library was never used as a write target. The baseline binary is absent and cannot be reverified. The 30,115,328-byte “current” binary from that historical run is the `52a95db` artifact; the package now contains the separate verified final rebuild.

```text
historical baseline  29,762,560 bytes  SHA-256 a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382
historical current   30,115,328 bytes  SHA-256 66e16463e8d0a3ea0bbc8fe65e49895f412fb2abc83eb01d03fbd3122b11d8ac
historical remediation rebuild  30,172,160 bytes  SHA-256 966aecf782dcfb77fb135719824e5d45f7fd850b81e5342f564252e1a8c2922a
final package rebuild           30,258,688 bytes  SHA-256 bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc
historical library   828 files / 8,909,986,330 bytes
```

The performance script pins both sizes and hashes, so it refuses to attribute a different binary to this run. Cold starts use a fresh profile; warm, idle and playback reuse that build's index. psutil samples every 0.25 s after a 20 ms-polled visible top-level window. Every frame log is parsed, including repaint records; active p95 excludes the first two unique frame numbers. Idle uses the actual all-frame count in the final ten seconds, not the absence of slow-frame records.

| Scenario | First visible ms B/C | CPU after visible s B/C | Private peak MiB B/C | Active p95 ms B/C | Playback position advance s B/C | Underruns B/C |
|---|---:|---:|---:|---:|---:|---:|
| Cold | 378.3 / 222.3 | 1.72 / 1.66 | 364.61 / 347.73 | 3.30 / 2.10 | NOT_TESTED | NOT_TESTED |
| Warm | 196.6 / 196.3 | 0.84 / 1.00 | 368.36 / 327.77 | 1.60 / 1.80 | NOT_TESTED | NOT_TESTED |
| Idle | 175.1 / 174.9 | 0.89 / 0.94 | 354.20 / 343.46 | 2.10 / 2.00 | NOT_TESTED | NOT_TESTED |
| Playback | 199.3 / 175.0 | 3.05 / 2.55 | 382.75 / 362.44 | 1.50 / 1.30 | 92.01 / 92.00 | 0 / 0 |

Playback used `MM_PLAY=3` and `MM_METRICS`: 93 samples per build, device open in 93/93, decoder peak 0.8571, heap peak 152.47 / 132.22 MiB and goroutine peak 7 / 7. Post-startup p95 was 1.10 / 1.10 ms. The criterion is active p95 ≤16.7 ms; playback maxima of 18.20 / 18.40 ms are reported rather than hidden. Cold/warm/idle rendered zero frames in their final ten seconds. Playback's 20 frames / 2 fps in its final ten seconds is intentional active rendering and idle is NOT_TESTED there.

A separate Stage comparison opened Now Playing immediately on native window readiness. It copied one real MP3 into a temporary library and placed a labeled 180-line synthetic LRC beside the copy. After the opening transition, baseline/current sampled 7,212 / 7,104 frames with p95 1.1 / 1.1 ms, max 8.6 / 7.9 ms, 43/43 device-open samples and zero underruns. A current run that never opened Stage was rejected despite the sampler's count gate passing; visual/accessibility confirmation is required before accepting this scenario.

The final before/after real-library comparison was historically reported PASS: identical file set, hashes, sizes and nanosecond mtimes across all 828 entries. File-set SHA-256 is `85a32e11c04d3f89990af44d2e671cb2618753fc64b57c3911733f1ba318ec30`; content SHA-256 is `7c0eb36c1a4dd5dc4aacdf869eee3bdbdd08d798586bde2e3ac62c4ac950af1f` before and after.

### Historical D5 verdicts

These verdicts apply only to the pinned historical binaries and raw records.

| Item | Verdict | Evidence |
|---|---|---|
| Cold/warm/idle/playback process and frame comparison | Historical PASS | Eight raw experiment directories; independent recomputation in `musme_design_experience_kit/musme_design_kit/design-evidence/d5/verification.txt` |
| Active 60 Hz p95 ≤16.7 ms | PASS | Worst measured scenario p95 3.30 ms; Stage p95 1.1 ms |
| No sustained settled idle rendering | PASS | Cold/warm/idle final 10 s: 0 frames |
| Normal playback adds no underrun | PASS | 0 in 93/93 samples for each build; Stage also 0 |
| Real library unchanged | PASS | 828 entries, bytes/hashes/sizes/mtimes identical |
| Native 125% DPI Stage | PASS | 120 DPI window, screenshot/accessibility inspection and raw metrics |
| GPU utilization | NOT_TESTED | No GPU counter collected |
| Audible playback | NOT_TESTED | Device-open, decoder peak and position prove the chain, not a listener |
| 150% / 200% physical/system DPI | NOT_TESTED | Current 1.25×/1.5× `ui.Tester.SetScale` PNGs are headless raster coverage, not physical-display tests; 200% remains untested |
| Hot-plug / output switching | NOT_TESTED | No second render endpoint |
| Hidden/minimized frame behavior | NOT_TESTED | Not exercised in this suite |

### Reproduce

```sh
python scripts/design-d5-performance.py --output .tmp/d5/performance --library C:/Users/wuxi3/Desktop/music
python scripts/design-d5-library-manifest.py compare --before <run>/library/before.json --after <run>/library/after.json --output <run>/library/comparison.json
python scripts/design-d5-stage-performance.py --baseline <baseline>/musme.exe --current <current>/musme.exe --variant current --source "C:/Users/wuxi3/Desktop/music/Falkenstein - Die alte Norne.mp3"
```

The Stage command prints `READY`; open Now Playing with Ctrl+L immediately, confirm the stage and changing lyric in the native window, then retain only runs whose visual state and raw metrics both pass. Stage data is supplemental and does not replace the four-scenario current-only suite. Exact historical baseline reproduction is blocked by the absent baseline binary. The final current-only suite is complete and recorded in `d5/current-performance/`; historical values above are not used as its result.
