# D5 performance evidence

Suite verdict: **PARTIAL**. Measured failures: none. PARTIAL is mandatory because GPU utilization, audible playback, native 150/200% DPI, and hot-plug were not tested.

## Method

- Run artifact root: `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127`
- Real library: `C:\Users\wuxi3\Desktop\music`; before/after manifests bracket all 4 runs.
- Comparison mode: `current-only`.
- Order per build: cold 30s (fresh profile/index), warm 20s, idle 25s, playback 90s; each scenario is a new process reusing that build's isolated profile after cold.
- `MYGO_FRAME_STATS=all`, no `MYGO_UNCAPPED`; playback uses `MM_METRICS` and `MM_PLAY=3`. psutil samples every 0.25s after a 20ms-polled visible top-level window.
- Frame p50/p95 use nearest rank. Startup is through 5s after first visibility. Active p95/max use all rendered frames excluding the first two unique frames; post-startup p95 is reported separately and may be NOT_TESTED when a settled view renders nothing. Legitimate repaint records retain their repeated frame number and are counted separately.
- Idle is the actual all-frame count in the final 10s, not an inference from missing slow-frame logs. The bounded-idle gate is <=3 fps; playback idle is NOT_TESTED.
- Graceful `WM_CLOSE` was attempted first; only the exact child PID was terminated if it remained. GPU counters are NOT_TESTED rather than estimated.

## Native window / DPI

- `GetDpiForWindow` values: [120] ([125]% scaling).
- current-cold: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-warm: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-idle: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.
- current-playback: client 1457x965 physical px; 1165.6x772.0 logical; `MyGoWindow`.

## Current-build measurements

### Cold

| Metric | Current |
|---|---:|
| Time to first visible (ms) | 574.1 |
| CPU delta after visible (s) | 1.12 |
| Working set peak (MiB) | 353.00 |
| Working set mean (MiB) | 350.81 |
| Private bytes peak (MiB) | 361.30 |
| Threads peak | 97 |
| Handles peak | 684 |
| Unique frames / log records | 119 / 119 |
| Log records excluding first 2 unique | 117 |
| Startup p95 (ms) | 5.60 |
| Post-startup p95 (ms) | NOT_TESTED |
| Active p95 (ms) | 2.50 |
| Active max (ms) | 16.60 |
| Final 10s idle frames / fps | 0 / 0.00 |
| Active frame <=16.7ms | PASS |
| No sustained idle (>3fps fails) | PASS |
| Zero underruns | NOT_TESTED |
| Playback chain | NOT_TESTED |
| Measured verdict | PASS |


### Warm

| Metric | Current |
|---|---:|
| Time to first visible (ms) | 174.0 |
| CPU delta after visible (s) | 0.72 |
| Working set peak (MiB) | 330.12 |
| Working set mean (MiB) | 327.31 |
| Private bytes peak (MiB) | 346.37 |
| Threads peak | 83 |
| Handles peak | 551 |
| Unique frames / log records | 121 / 121 |
| Log records excluding first 2 unique | 119 |
| Startup p95 (ms) | 2.00 |
| Post-startup p95 (ms) | NOT_TESTED |
| Active p95 (ms) | 1.70 |
| Active max (ms) | 6.40 |
| Final 10s idle frames / fps | 0 / 0.00 |
| Active frame <=16.7ms | PASS |
| No sustained idle (>3fps fails) | PASS |
| Zero underruns | NOT_TESTED |
| Playback chain | NOT_TESTED |
| Measured verdict | PASS |


### Idle

| Metric | Current |
|---|---:|
| Time to first visible (ms) | 172.5 |
| CPU delta after visible (s) | 0.59 |
| Working set peak (MiB) | 314.93 |
| Working set mean (MiB) | 312.83 |
| Private bytes peak (MiB) | 331.34 |
| Threads peak | 82 |
| Handles peak | 547 |
| Unique frames / log records | 120 / 120 |
| Log records excluding first 2 unique | 118 |
| Startup p95 (ms) | 1.60 |
| Post-startup p95 (ms) | NOT_TESTED |
| Active p95 (ms) | 1.60 |
| Active max (ms) | 4.80 |
| Final 10s idle frames / fps | 0 / 0.00 |
| Active frame <=16.7ms | PASS |
| No sustained idle (>3fps fails) | PASS |
| Zero underruns | NOT_TESTED |
| Playback chain | NOT_TESTED |
| Measured verdict | PASS |


### Playback

| Metric | Current |
|---|---:|
| Time to first visible (ms) | 173.5 |
| CPU delta after visible (s) | 5.72 |
| Working set peak (MiB) | 355.34 |
| Working set mean (MiB) | 210.86 |
| Private bytes peak (MiB) | 364.05 |
| Threads peak | 86 |
| Handles peak | 635 |
| Unique frames / log records | 242 / 6479 |
| Log records excluding first 2 unique | 6477 |
| Startup p95 (ms) | 1.10 |
| Post-startup p95 (ms) | 0.50 |
| Active p95 (ms) | 0.50 |
| Active max (ms) | 11.00 |
| Final 10s idle frames / fps | 722 / 72.20 |
| Metrics samples | 93 |
| Position advance (s) | 92.00 |
| Underruns max | 0 |
| Device-open samples | 93 |
| Decoder peak max | 0.8571 |
| Heap peak (MiB) | 179.68 |
| Goroutines peak / mean | 8 / 7.2 |
| Active frame <=16.7ms | PASS |
| No sustained idle (>3fps fails) | NOT_TESTED |
| Zero underruns | PASS |
| Playback chain | PASS |
| Measured verdict | PASS |


## Library integrity and coverage

- Final before/after comparison: **PASS**; identical=`True`; same file set=`True`.
- Files: 828 before / 828 after; bytes: 8909986330 / 8909986330.
- Comparison JSON: `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\library\comparison.json`
- Audible playback: **NOT_TESTED** (device-open, nonzero decoder peak, playing state, and advancing position are evidence of a functioning chain, not listening).
- GPU utilization: **NOT_TESTED** (no GPU counters collected).
- 150% and 200% DPI: **NOT_TESTED**. Hot-plug: **NOT_TESTED**.
- Cold/warm/idle underruns and playback metrics: **NOT_TESTED** by design; playback metrics cover the playback scenarios only.

## Raw artifacts

Each experiment directory contains `result.json`, `samples.jsonl`, `metrics.jsonl` (playback), exact `stdout.log`/`stderr.log`, timestamped `*.observed.jsonl`, native window records, cleanup evidence, and a profile inventory.

- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\experiments\current-cold`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\experiments\current-warm`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\experiments\current-idle`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\experiments\current-playback`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\library\before.json`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\library\after.json`
- `C:\Users\wuxi3\Desktop\musme\.tmp\d5\performance\d5-remediation-final-20261127\summary.json`

## Reproduce

```sh
python scripts/design-d5-performance.py --current-only --output .tmp/d5/performance --library C:/Users/wuxi3/Desktop/music
python scripts/design-d5-library-manifest.py compare --before <run>/library/before.json --after <run>/library/after.json --output <run>/library/comparison.json
```
