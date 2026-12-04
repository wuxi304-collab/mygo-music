# D5 performance evidence

Historical suite verdict: **PARTIAL**. Measured failures: none. PARTIAL was mandatory because GPU utilization, audible playback, 150/200% DPI, and hot-plug were not tested. **Current acceptance: PARTIAL / BLOCKED** because the source has uncommitted remediation, the packaged executable is stale, and no current-tree evidence, actual 150% DPI review or current-source package verification exists.

All values below are preserved historical measurements from the pinned `52a95db`-era binaries. They were not regenerated for the current working tree.

## Method

- Run artifact root: `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final`
- Real library: `C:\Users\wuxi3\Desktop\music`; before/after manifests bracket all eight runs.
- Order per build: cold 30s (fresh profile/index), warm 20s, idle 25s, playback 90s; each scenario is a new process reusing that build's isolated profile after cold.
- `MYGO_FRAME_STATS=all`, no `MYGO_UNCAPPED`; playback uses `MM_METRICS` and `MM_PLAY=3`. psutil samples every 0.25s after a 20ms-polled visible top-level window.
- Frame p50/p95 use nearest rank. Startup is through 5s after first visibility. Active p95/max use all rendered frames excluding the first two unique frames; post-startup p95 is reported separately and may be NOT_TESTED when a settled view renders nothing. Legitimate repaint records retain their repeated frame number and are counted separately.
- Idle is the actual all-frame count in the final 10s, not an inference from missing slow-frame logs. The bounded-idle gate is <=3 fps; playback idle is NOT_TESTED.
- Graceful `WM_CLOSE` was attempted first; only the exact child PID was terminated if it remained. GPU counters are NOT_TESTED rather than estimated.

## Native window / DPI

- `GetDpiForWindow` values: [120] ([125]% scaling).
- baseline-cold: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- baseline-warm: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- baseline-idle: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- baseline-playback: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-cold: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-warm: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-idle: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-playback: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.

## Baseline/current measurements

### Cold

| Metric | Baseline | Current | Delta (current-baseline) |
|---|---:|---:|---:|
| Time to first visible (ms) | 378.3 | 222.3 | -155.9 |
| CPU delta after visible (s) | 1.72 | 1.66 | -0.06 |
| Working set peak (MiB) | 355.25 | 334.09 | -21.16 |
| Working set mean (MiB) | 181.39 | 153.12 | -28.27 |
| Private bytes peak (MiB) | 364.61 | 347.73 | -16.89 |
| Threads peak | 98 | 86 | -12 |
| Handles peak | 694 | 581 | -113 |
| Unique frames / log records | 104 / 104 | 98 / 98 | -6 |
| Log records excluding first 2 unique | 102 | 96 | -6 |
| Startup p95 (ms) | 4.10 | 5.40 | +1.30 |
| Post-startup p95 (ms) | NOT_TESTED | NOT_TESTED | N/A |
| Active p95 (ms) | 3.30 | 2.10 | -1.20 |
| Active max (ms) | 14.20 | 14.00 | -0.20 |
| Final 10s idle frames / fps | 0 / 0.00 | 0 / 0.00 | +0 |
| Active frame <=16.7ms | PASS | PASS | — |
| No sustained idle (>3fps fails) | PASS | PASS | — |
| Zero underruns | NOT_TESTED | NOT_TESTED | — |
| Playback chain | NOT_TESTED | NOT_TESTED | — |
| Measured verdict | PASS | PASS | — |


### Warm

| Metric | Baseline | Current | Delta (current-baseline) |
|---|---:|---:|---:|
| Time to first visible (ms) | 196.6 | 196.3 | -0.3 |
| CPU delta after visible (s) | 0.84 | 1.00 | +0.16 |
| Working set peak (MiB) | 351.26 | 310.29 | -40.97 |
| Working set mean (MiB) | 177.20 | 156.29 | -20.91 |
| Private bytes peak (MiB) | 368.36 | 327.77 | -40.59 |
| Threads peak | 84 | 85 | +1 |
| Handles peak | 557 | 567 | +10 |
| Unique frames / log records | 95 / 95 | 99 / 99 | +4 |
| Log records excluding first 2 unique | 93 | 97 | +4 |
| Startup p95 (ms) | 3.80 | 2.60 | -1.20 |
| Post-startup p95 (ms) | NOT_TESTED | NOT_TESTED | N/A |
| Active p95 (ms) | 1.60 | 1.80 | +0.20 |
| Active max (ms) | 4.80 | 5.30 | +0.50 |
| Final 10s idle frames / fps | 0 / 0.00 | 0 / 0.00 | +0 |
| Active frame <=16.7ms | PASS | PASS | — |
| No sustained idle (>3fps fails) | PASS | PASS | — |
| Zero underruns | NOT_TESTED | NOT_TESTED | — |
| Playback chain | NOT_TESTED | NOT_TESTED | — |
| Measured verdict | PASS | PASS | — |


### Idle

| Metric | Baseline | Current | Delta (current-baseline) |
|---|---:|---:|---:|
| Time to first visible (ms) | 175.1 | 174.9 | -0.1 |
| CPU delta after visible (s) | 0.89 | 0.94 | +0.05 |
| Working set peak (MiB) | 336.42 | 325.69 | -10.73 |
| Working set mean (MiB) | 162.41 | 152.22 | -10.19 |
| Private bytes peak (MiB) | 354.20 | 343.46 | -10.74 |
| Threads peak | 84 | 85 | +1 |
| Handles peak | 553 | 559 | +6 |
| Unique frames / log records | 100 / 100 | 103 / 103 | +3 |
| Log records excluding first 2 unique | 98 | 101 | +3 |
| Startup p95 (ms) | 2.50 | 2.50 | +0.00 |
| Post-startup p95 (ms) | NOT_TESTED | NOT_TESTED | N/A |
| Active p95 (ms) | 2.10 | 2.00 | -0.10 |
| Active max (ms) | 6.90 | 3.00 | -3.90 |
| Final 10s idle frames / fps | 0 / 0.00 | 0 / 0.00 | +0 |
| Active frame <=16.7ms | PASS | PASS | — |
| No sustained idle (>3fps fails) | PASS | PASS | — |
| Zero underruns | NOT_TESTED | NOT_TESTED | — |
| Playback chain | NOT_TESTED | NOT_TESTED | — |
| Measured verdict | PASS | PASS | — |


### Playback

| Metric | Baseline | Current | Delta (current-baseline) |
|---|---:|---:|---:|
| Time to first visible (ms) | 199.3 | 175.0 | -24.3 |
| CPU delta after visible (s) | 3.05 | 2.55 | -0.50 |
| Working set peak (MiB) | 373.40 | 353.87 | -19.54 |
| Working set mean (MiB) | 168.91 | 156.05 | -12.86 |
| Private bytes peak (MiB) | 382.75 | 362.44 | -20.30 |
| Threads peak | 88 | 87 | -1 |
| Handles peak | 652 | 644 | -8 |
| Unique frames / log records | 228 / 317 | 232 / 321 | +4 |
| Log records excluding first 2 unique | 315 | 319 | +4 |
| Startup p95 (ms) | 1.60 | 1.60 | +0.00 |
| Post-startup p95 (ms) | 1.10 | 1.10 | +0.00 |
| Active p95 (ms) | 1.50 | 1.30 | -0.20 |
| Active max (ms) | 18.20 | 18.40 | +0.20 |
| Final 10s idle frames / fps | 20 / 2.00 | 20 / 2.00 | +0 |
| Metrics samples | 93 | 93 | +0 |
| Position advance (s) | 92.01 | 92.00 | -0.01 |
| Underruns max | 0 | 0 | +0 |
| Device-open samples | 93 | 93 | +0 |
| Decoder peak max | 0.8571 | 0.8571 | +0.0000 |
| Heap peak (MiB) | 152.47 | 132.22 | -20.25 |
| Goroutines peak / mean | 7 / 6.0 | 7 / 6.0 | +0 |
| Active frame <=16.7ms | PASS | PASS | — |
| No sustained idle (>3fps fails) | NOT_TESTED | NOT_TESTED | — |
| Zero underruns | PASS | PASS | — |
| Playback chain | PASS | PASS | — |
| Measured verdict | PASS | PASS | — |


## Library integrity and coverage

- Final before/after comparison: **PASS**; identical=`True`; same file set=`True`.
- Files: 828 before / 828 after; bytes: 8909986330 / 8909986330.
- Comparison JSON: `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\library\comparison.json`
- Audible playback: **NOT_TESTED** (device-open, nonzero decoder peak, playing state, and advancing position are evidence of a functioning chain, not listening).
- GPU utilization: **NOT_TESTED** (no GPU counters collected).
- 150% and 200% DPI: **NOT_TESTED**. Hot-plug: **NOT_TESTED**.
- Cold/warm/idle underruns and playback metrics: **NOT_TESTED** by design; playback metrics cover the playback scenarios only.

## Raw artifacts

Each experiment directory contains `result.json`, `samples.jsonl`, `metrics.jsonl` (playback), exact `stdout.log`/`stderr.log`, timestamped `*.observed.jsonl`, native window records, cleanup evidence, and a profile inventory.

- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\baseline-cold`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\baseline-warm`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\baseline-idle`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\baseline-playback`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\current-cold`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\current-warm`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\current-idle`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\experiments\current-playback`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\library\before.json`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\library\after.json`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-perf-20261127-final\summary.json`

## Reproduce

```sh
python scripts/design-d5-performance.py --output .tmp/d5/performance --library C:/Users/wuxi3/Desktop/music
python scripts/design-d5-library-manifest.py compare --before <run>/library/before.json --after <run>/library/after.json --output <run>/library/comparison.json
```
