# D5 settled performance evidence — 2026-11-28

Suite verdict: **PASS for the four measured scenarios**. Overall release acceptance remains **PARTIAL / BLOCKED** because audible playback, GPU utilization, physical/system high-DPI, hot-plug and other native gates were not tested.

## Exact artifact

- Run ID: `d5-settled-final-20261128`
- Executable: `30,258,688` bytes
- SHA-256: `bfd5e14d299ee74caad48983bb3f7e601921018fd243f1e94cbde153b4a615bc`
- Binary identity verified by the runner: `True`
- Comparison mode: `current-only`
- Go/MyGo native Windows/amd64, no cgo; isolated runtime profiles.

## Corrected idle method

`MYGO_FRAME_STATS` may emit several repaint records for one frame number. The idle gate counts **unique frame-request numbers**, while repaint records remain separately visible. The idle scenario waits at least 25 seconds after first visibility and then waits for 2.0 seconds without a new unique frame, with a 60-second deadline. Only then is the final 10.0-second window measured. Cold/warm/playback idle verdicts are `NOT_TESTED`; loading or active playback is not mislabeled as settled idle.

The unchanged bounds are active p95 <= 16.7 ms and settled idle <= 3.0 unique-frame requests per second. Active p95 uses all rendered pass records and excludes the first two unique frame numbers. It is not a maximum-latency requirement.

## Measurements

| Scenario | First visible ms | CPU after visible s | WS peak MiB | Private peak MiB | Active p95 / max ms | Final unique frames / records / fps | Measured verdict |
|---|---:|---:|---:|---:|---:|---:|---|
| Cold | 872.7 | 1.77 | 323.66 | 335.98 | 9.0 / 24.0 | 0 / 0 / 0.0 | PASS |
| Warm | 345.4 | 1.19 | 289.59 | 306.81 | 3.9 / 7.6 | 0 / 0 / 0.0 | PASS |
| Idle | 324.2 | 1.27 | 289.36 | 306.18 | 2.7 / 8.4 | 0 / 0 / 0.0 | PASS |
| Playback | 326.2 | 4.73 | 315.78 | 324.05 | 2.5 / 13.7 | 10 / 20 / 1.0 | PASS |

Idle settlement: `{"maximum_after_visible_s": 60.0, "measurement_start_elapsed_s": 25.326800299983006, "minimum_after_visible_s": 25.0, "quiet_seconds": 2.0, "status": "TESTED", "unique_frames_during_observation": 110}`.

Playback recorded 93 samples, 93 playing samples, 93 device-open samples, 91.80 seconds of position advance, maximum underruns 0, and decoder peak 0.857147. Tracks: `1945`. This proves a functioning decoded output chain, not audible listening.

All four native windows measured `GetDpiForWindow=120` (125%). The captures are physical-pixel observations of the actual Windows window. Physical/system 150% and 200%, GPU load, hot-plug, native focus/resize, hidden/minimized behavior and physical gestures remain untested.

## Real-library integrity

- Verdict: **PASS**
- Files before / after: 830 / 830
- Bytes before / after: 8,972,990,824 / 8,972,990,824
- Same file set: `True`
- Identical: `True`
- File-set SHA-256: `b63b18d96b00ab1a82cd4233f8b7c19689f91d05e4f330e21962c10af18a7664`
- Content SHA-256: `b1de6398bff9fbd4335ef9cb24d4edc4ff52db697e5cdf3e9103c2aa0b06bc68`
- Additions, removals, changed hashes, mtimes, sizes and kinds/targets: all empty.

## Raw evidence and exclusions

`experiments/` contains exact result records, psutil samples, playback metrics, stdout/stderr, timestamped observation logs, native-window records, cleanup records and profile inventories. `library/` contains before/after manifests and their comparison. `suite.json` and `summary.json` are the machine-readable suite records. The isolated `profiles/` directory is intentionally excluded because it contains copied index/runtime data. Previous 2026-11-27 performance evidence remains under `current-performance-20261127/` and is not relabeled as this run.
