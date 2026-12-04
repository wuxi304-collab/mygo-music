#!/usr/bin/env python3
"""Run isolated D5 performance experiments against the current build, or the historical baseline when available."""

from __future__ import annotations

import argparse
import ctypes
from ctypes import wintypes
from datetime import datetime, timezone
import hashlib
import json
import math
import os
from pathlib import Path
import re
import statistics
import subprocess
import sys
import threading
import time
from typing import Any, Iterable

import psutil
import win32con
import win32gui

ROOT = Path(__file__).resolve().parents[1]
DEFAULT_OUTPUT = ROOT / ".tmp" / "d5" / "performance"
DEFAULT_LIBRARY = Path("C:/Users/wuxi3/Desktop/music")
BASELINE_EXE = ROOT / ".tmp" / "d5" / "baseline" / "build" / "windows-amd64" / "musme.exe"
CURRENT_EXE = ROOT / "build" / "windows-amd64" / "musme.exe"
BASELINE_SHA256 = "a4db228860aa509c925b17c7babe3166f35d88f1abdcc3c047f271e28f1a0382"
BASELINE_SIZE = 29_762_560
FRAME_PATTERN = re.compile(r"mygo: frame (\d+) took ([0-9]+(?:\.[0-9]+)?) ms:")
POLL_SECONDS = 0.020
SAMPLE_SECONDS = 0.250
STARTUP_AFTER_VISIBLE_SECONDS = 5.0
IDLE_FINAL_WINDOW_SECONDS = 10.0
IDLE_SETTLE_QUIET_SECONDS = 2.0
IDLE_MAX_AFTER_VISIBLE_SECONDS = 60.0
IDLE_BOUND_FPS = 3.0
ACTIVE_P95_LIMIT_MS = 16.7
EXPERIMENTS = (
    ("baseline", "cold", 30.0),
    ("baseline", "warm", 20.0),
    ("baseline", "idle", 25.0),
    ("baseline", "playback", 90.0),
    ("current", "cold", 30.0),
    ("current", "warm", 20.0),
    ("current", "idle", 25.0),
    ("current", "playback", 90.0),
)

user32 = ctypes.WinDLL("user32", use_last_error=True)
user32.GetDpiForWindow.argtypes = [wintypes.HWND]
user32.GetDpiForWindow.restype = wintypes.UINT
user32.GetWindowThreadProcessId.argtypes = [wintypes.HWND, ctypes.POINTER(wintypes.DWORD)]
user32.GetWindowThreadProcessId.restype = wintypes.DWORD
user32.SetProcessDpiAwarenessContext.argtypes = [wintypes.HANDLE]
user32.SetProcessDpiAwarenessContext.restype = wintypes.BOOL
user32.SetProcessDPIAware.argtypes = []
user32.SetProcessDPIAware.restype = wintypes.BOOL

# Window rectangles must be physical pixels. Python starts DPI-unaware here.
PER_MONITOR_AWARE_V2 = ctypes.c_void_p(-4)
per_monitor_aware = bool(user32.SetProcessDpiAwarenessContext(PER_MONITOR_AWARE_V2))
if not per_monitor_aware and not user32.SetProcessDPIAware():
    raise RuntimeError("could not make the measurement process DPI-aware")
MEASUREMENT_DPI_AWARENESS = "per-monitor-v2" if per_monitor_aware else "system-aware-fallback"


def utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def write_json(path: Path, value: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")
    os.replace(temporary, path)


def append_jsonl(path: Path, value: Any) -> None:
    with path.open("a", encoding="utf-8") as stream:
        stream.write(json.dumps(value, ensure_ascii=False) + "\n")
        stream.flush()


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        while block := stream.read(4 * 1024 * 1024):
            digest.update(block)
    return digest.hexdigest()


def binary_record(label: str, path: Path, expected_size: int, expected_sha256: str) -> dict:
    stat = path.stat()
    actual = sha256_file(path)
    record = {
        "label": label,
        "path": str(path.resolve()),
        "size": stat.st_size,
        "sha256": actual,
        "expected_size": expected_size,
        "expected_sha256": expected_sha256,
        "verified": stat.st_size == expected_size and actual == expected_sha256,
    }
    if not record["verified"]:
        raise RuntimeError(f"{label} binary does not match the supplied artifact: {record}")
    return record


def percentile(values: Iterable[float], fraction: float) -> float | None:
    ordered = sorted(values)
    if not ordered:
        return None
    rank = max(1, math.ceil(fraction * len(ordered)))
    return ordered[rank - 1]


def frame_stats(frames: list[dict]) -> dict:
    durations = [frame["took_ms"] for frame in frames]
    return {
        "count": len(frames),
        "unique_frame_count": len({frame["number"] for frame in frames}),
        "p50_ms": percentile(durations, 0.50),
        "p95_ms": percentile(durations, 0.95),
        "max_ms": max(durations) if durations else None,
        "mean_ms": statistics.fmean(durations) if durations else None,
    }


def visible_windows(pid: int) -> list[int]:
    found: list[int] = []

    def callback(hwnd: int, _: int) -> bool:
        try:
            process_id = wintypes.DWORD()
            user32.GetWindowThreadProcessId(hwnd, ctypes.byref(process_id))
            if process_id.value != pid or not win32gui.IsWindowVisible(hwnd):
                return True
            if win32gui.GetParent(hwnd) or win32gui.GetWindow(hwnd, win32con.GW_OWNER):
                return True
            found.append(hwnd)
        except (win32gui.error, OSError):
            pass
        return True

    win32gui.EnumWindows(callback, 0)
    return sorted(found)


def window_record(pid: int, hwnd: int | None = None) -> dict:
    if hwnd is None:
        windows = visible_windows(pid)
        if not windows:
            return {"status": "NOT_TESTED", "reason": "no visible top-level window for exact PID"}
        hwnd = windows[0]
    left, top, right, bottom = win32gui.GetWindowRect(hwnd)
    client_left, client_top, client_right, client_bottom = win32gui.GetClientRect(hwnd)
    screen_left, screen_top = win32gui.ClientToScreen(hwnd, (client_left, client_top))
    dpi = int(user32.GetDpiForWindow(hwnd))
    physical_width = client_right - client_left
    physical_height = client_bottom - client_top
    record = {
        "status": "TESTED" if dpi else "PARTIAL",
        "hwnd": int(hwnd),
        "pid": pid,
        "title": win32gui.GetWindowText(hwnd),
        "class_name": win32gui.GetClassName(hwnd),
        "outer_physical_rect": [left, top, right, bottom],
        "client_physical_rect": [screen_left, screen_top, screen_left + physical_width, screen_top + physical_height],
        "client_physical_width": physical_width,
        "client_physical_height": physical_height,
        "GetDpiForWindow": dpi,
        "logical_width": physical_width * 96 / dpi if dpi else None,
        "logical_height": physical_height * 96 / dpi if dpi else None,
    }
    if not dpi:
        record["reason"] = "GetDpiForWindow returned zero"
    return record


class LogPump:
    """Preserve exact child bytes and timestamp each observed complete line."""

    def __init__(self, process: subprocess.Popen, directory: Path, launch_monotonic: float):
        self.process = process
        self.directory = directory
        self.launch_monotonic = launch_monotonic
        self.threads: list[threading.Thread] = []
        self.errors: list[str] = []
        for name, stream in (("stdout", process.stdout), ("stderr", process.stderr)):
            if stream is None:
                continue
            raw_path = directory / f"{name}.log"
            observed_path = directory / f"{name}.observed.jsonl"
            observed_path.write_text("", encoding="utf-8")
            raw = raw_path.open("wb")
            thread = threading.Thread(target=self._pump, args=(name, stream, raw, observed_path), daemon=True)
            thread.start()
            self.threads.append(thread)

    def _pump(self, name: str, stream: Any, raw: Any, observed_path: Path) -> None:
        try:
            for block in stream:
                raw.write(block)
                raw.flush()
                text = block.decode("utf-8", "replace").rstrip("\r\n")
                append_jsonl(observed_path, {
                    "stream": name,
                    "observed_monotonic_s": time.monotonic() - self.launch_monotonic,
                    "observed_epoch_ns": time.time_ns(),
                    "line": text,
                })
        except Exception as error:
            self.errors.append(f"{name}: {error}")
        finally:
            raw.close()

    def finish(self) -> None:
        for thread in self.threads:
            thread.join(timeout=5.0)
        alive = [thread.name for thread in self.threads if thread.is_alive()]
        if alive:
            self.errors.append("log pumps did not finish: " + ", ".join(alive))


def profile_inventory(profile: Path) -> dict:
    entries = []
    if profile.exists():
        for path in sorted(item for item in profile.rglob("*") if item.is_file()):
            stat = path.stat()
            entries.append({
                "relative_path": path.relative_to(profile).as_posix(),
                "size": stat.st_size,
                "mtime_ns": stat.st_mtime_ns,
            })
    return {"profile": str(profile), "file_count": len(entries), "entries": entries}


def prepare_profile(profile: Path, library: Path, cold: bool) -> dict:
    appdata = profile / "appdata"
    localappdata = profile / "localappdata"
    local = appdata / "musme" / "local"
    if cold:
        if profile.exists():
            raise RuntimeError(f"cold profile already exists: {profile}")
        local.mkdir(parents=True, exist_ok=False)
        localappdata.mkdir(parents=True, exist_ok=True)
        seed = {"folders": [str(library.resolve())]}
        (local / "library.json").write_text(json.dumps(seed, indent=2) + "\n", encoding="utf-8")
        return {"cold": True, "seeded_library_json": seed, "profile_created": True}
    index = local / "index.json"
    if not index.is_file():
        raise RuntimeError(f"warm/idle/playback profile has no index from cold run: {index}")
    return {"cold": False, "seeded_library_json": None, "profile_created": False, "reused_index": str(index)}


def process_sample(process: psutil.Process, elapsed: float, previous_cpu: tuple[float, float] | None,
                   previous_at: float | None) -> tuple[dict, tuple[float, float], float]:
    cpu = process.cpu_times()
    cpu_seconds = cpu.user + cpu.system
    memory = process.memory_info()
    private = getattr(memory, "private", None)
    interval = elapsed - previous_at if previous_at is not None else None
    cpu_delta = cpu_seconds - sum(previous_cpu) if previous_cpu is not None else None
    sample = {
        "elapsed_since_launch_s": elapsed,
        "epoch_ns": time.time_ns(),
        "cpu_user_s": cpu.user,
        "cpu_system_s": cpu.system,
        "cpu_seconds_total": cpu_seconds,
        "cpu_seconds_delta_interval": cpu_delta,
        "cpu_percent_interval": cpu_delta / interval * 100 if interval and cpu_delta is not None else None,
        "working_set_bytes": memory.rss,
        "private_bytes": private,
        "threads": process.num_threads(),
        "handles": process.num_handles(),
    }
    return sample, (cpu.user, cpu.system), elapsed


def sample_summary(samples: list[dict], errors: list[str]) -> dict:
    def values(key: str) -> list[float]:
        return [sample[key] for sample in samples if sample.get(key) is not None]

    working = values("working_set_bytes")
    private = values("private_bytes")
    threads = values("threads")
    handles = values("handles")
    cpu_delta = None
    cpu_percent_mean = None
    if samples:
        cpu_delta = samples[-1]["cpu_seconds_total"] - samples[0]["cpu_seconds_total"]
        rates = values("cpu_percent_interval")
        cpu_percent_mean = statistics.fmean(rates) if rates else None
    return {
        "sample_count": len(samples),
        "sample_errors": errors,
        "sample_interval_target_s": SAMPLE_SECONDS,
        "cpu_seconds_delta_after_visible": cpu_delta,
        "cpu_percent_mean_after_visible": cpu_percent_mean,
        "working_set_peak_bytes": max(working) if working else None,
        "working_set_mean_bytes": statistics.fmean(working) if working else None,
        "private_bytes_available": bool(private),
        "private_peak_bytes": max(private) if private else None,
        "threads_peak": max(threads) if threads else None,
        "handles_peak": max(handles) if handles else None,
    }


def parse_frames(directory: Path, launch_monotonic: float, visible_elapsed: float | None,
                 sampled_end_elapsed: float | None, duration: float) -> dict:
    frames: list[dict] = []
    observed_lines = 0
    parse_errors: list[str] = []
    for observed_path in sorted(directory.glob("*.observed.jsonl")):
        for line in observed_path.read_text(encoding="utf-8").splitlines():
            observed_lines += 1
            try:
                observation = json.loads(line)
            except json.JSONDecodeError as error:
                parse_errors.append(f"{observed_path.name}: {error}")
                continue
            match = FRAME_PATTERN.search(observation["line"])
            if not match:
                continue
            elapsed = observation["observed_monotonic_s"]
            frames.append({
                "number": int(match.group(1)),
                "took_ms": float(match.group(2)),
                "observed_elapsed_since_launch_s": elapsed,
                "observed_epoch_ns": observation["observed_epoch_ns"],
                "stream": observation["stream"],
                "line": observation["line"],
            })
    frames.sort(key=lambda frame: (frame["observed_elapsed_since_launch_s"], frame["number"]))
    numbers = [frame["number"] for frame in frames]
    unique_numbers = list(dict.fromkeys(numbers))
    number_counts: dict[int, int] = {}
    for number in numbers:
        number_counts[number] = number_counts.get(number, 0) + 1
    duplicate_numbers = sorted(number for number, count in number_counts.items() if count > 1)
    missing_numbers: list[int] = []
    if unique_numbers:
        missing_numbers = sorted(set(range(min(unique_numbers), max(unique_numbers) + 1)) - set(unique_numbers))
    # A repaint logs the same frame number again. Exclude the first two unique
    # frames, including every repaint record belonging to those frames.
    first_two_numbers = unique_numbers[:2]
    first_two = [frame for frame in frames if frame["number"] in first_two_numbers]
    remaining = [frame for frame in frames if frame["number"] not in first_two_numbers]
    startup_cutoff = visible_elapsed + STARTUP_AFTER_VISIBLE_SECONDS if visible_elapsed is not None else None
    startup = [frame for frame in frames if startup_cutoff is not None and frame["observed_elapsed_since_launch_s"] <= startup_cutoff]
    post_startup = [frame for frame in frames if startup_cutoff is not None and frame["observed_elapsed_since_launch_s"] > startup_cutoff]
    post_startup_excluding_first_two = [frame for frame in post_startup if frame["number"] not in set(first_two_numbers)]
    # "Active" means frames the app actually rendered, with the first two
    # unique startup frames removed. A settled idle view may have no post-5s
    # frames at all; that absence is reported separately and is not slow work.
    active = remaining
    final_start = sampled_end_elapsed - IDLE_FINAL_WINDOW_SECONDS if sampled_end_elapsed is not None else None
    # Repaint passes keep the requested frame's number; they are work within
    # that frame, not additional idle frame requests.
    final_numbers = {
        frame["number"] for frame in frames
        if final_start is not None and frame["observed_elapsed_since_launch_s"] >= final_start
    }
    final_records = [
        frame for frame in frames
        if final_start is not None
        and frame["observed_elapsed_since_launch_s"] >= final_start
        and frame["number"] in final_numbers
    ]
    actual_final_window = min(IDLE_FINAL_WINDOW_SECONDS, sampled_end_elapsed - visible_elapsed) if sampled_end_elapsed is not None and visible_elapsed is not None else 0.0
    result = {
        "parser_pattern": FRAME_PATTERN.pattern,
        "parser_saw_frames": bool(frames),
        "observed_log_lines": observed_lines,
        "parse_errors": parse_errors,
        "duplicate_frame_numbers": duplicate_numbers,
        "repaint_record_count": len(frames) - len(unique_numbers),
        "first_two_frame_numbers": first_two_numbers,
        "missing_frame_number_count": len(missing_numbers),
        "missing_frame_numbers_first_100": missing_numbers[:100],
        "frame_number_min": min(numbers) if numbers else None,
        "frame_number_max": max(numbers) if numbers else None,
        "all": frame_stats(frames),
        "excluding_first_two": frame_stats(remaining),
        "first_two": [{"number": frame["number"], "took_ms": frame["took_ms"]} for frame in first_two],
        "startup_definition": f"observed through {STARTUP_AFTER_VISIBLE_SECONDS:.1f}s after first visible window",
        "startup": frame_stats(startup),
        "post_startup": frame_stats(post_startup),
        "post_startup_excluding_first_two": frame_stats(post_startup_excluding_first_two),
        "active_excluding_first_two": frame_stats(active),
        "final_window_definition": f"last {IDLE_FINAL_WINDOW_SECONDS:.1f}s of sampled run",
        "final_window_actual_s": actual_final_window,
        "final_window_frames": len(final_numbers),
        "final_window_frame_records": len(final_records),
        "final_window_fps": len(final_numbers) / actual_final_window if actual_final_window > 0 else None,
        "idle_bound_fps": IDLE_BOUND_FPS,
        "frames": frames,
    }
    if not frames:
        result["evidence_error"] = "all-frame parser saw zero frames"
    if missing_numbers:
        result["evidence_error"] = "frame log has missing frame numbers"
    return result


def idle_verdict(frame_stats: dict) -> str:
    if frame_stats["final_window_actual_s"] < 9.5:
        return "NOT_TESTED"
    return "PASS" if frame_stats["final_window_fps"] <= IDLE_BOUND_FPS else "FAIL"


def observed_frame_numbers(directory: Path) -> set[int]:
    numbers: set[int] = set()
    for path in directory.glob("*.observed.jsonl"):
        for line in path.read_text(encoding="utf-8").splitlines():
            try:
                observation = json.loads(line)
            except json.JSONDecodeError:
                continue
            match = FRAME_PATTERN.search(observation.get("line", ""))
            if match:
                numbers.add(int(match.group(1)))
    return numbers


def update_idle_settlement(seen: set[int], last_change: float, observed: set[int], now: float) -> tuple[set[int], float, bool]:
    new = observed - seen
    return seen | observed, now if new else last_change, bool(new)


def parse_metrics(path: Path, expected: bool) -> dict:
    if not expected:
        return {"status": "NOT_TESTED", "reason": "MM_METRICS and MM_PLAY=3 are enabled only for playback"}
    if not path.is_file():
        return {"status": "NOT_TESTED", "reason": f"metrics file was not created: {path}", "sample_count": 0, "playback_reasons": ["metrics file was not created"]}
    samples: list[dict] = []
    malformed: list[dict] = []
    for number, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        if not line.strip():
            continue
        try:
            samples.append(json.loads(line))
        except json.JSONDecodeError as error:
            malformed.append({"line": number, "error": str(error), "text": line})
    if not samples:
        return {"status": "NOT_TESTED", "reason": "metrics parser saw zero samples", "sample_count": 0, "malformed": malformed, "playback_reasons": ["metrics parser saw zero samples"]}

    def numbers(key: str) -> list[float]:
        return [sample[key] for sample in samples if isinstance(sample.get(key), (int, float))]

    positions = numbers("Position")
    position_advance = sum(max(0, right - left) for left, right in zip(positions, positions[1:]))
    underruns = numbers("Underruns")
    peaks = numbers("Peak")
    heap = numbers("heapBytes")
    goroutines = numbers("goroutines")
    device_errors = sorted({sample.get("DeviceErr", "") for sample in samples if sample.get("DeviceErr")})
    device_open_samples = sum(bool(sample.get("DeviceOpen")) for sample in samples)
    reasons: list[str] = []
    if len(samples) < 2:
        reasons.append("fewer than two metrics samples")
    if not any(sample.get("Playing") for sample in samples):
        reasons.append("no sample reports Playing=true")
    if not numbers("DecodedFrames") or max(numbers("DecodedFrames")) <= 0:
        reasons.append("decoder produced no frames")
    if position_advance <= 0:
        reasons.append("playback position never advanced")
    if device_open_samples == 0:
        reasons.append("output device never opened")
    if device_errors:
        reasons.append("device errors: " + " | ".join(device_errors))
    if not peaks or max(peaks) <= 0:
        reasons.append("decoder peak stayed zero")
    return {
        "status": "TESTED",
        "sample_count": len(samples),
        "malformed": malformed,
        "first_at": samples[0].get("at"),
        "last_at": samples[-1].get("at"),
        "playing_samples": sum(bool(sample.get("Playing")) for sample in samples),
        "tracks": sorted({sample.get("Track", "") for sample in samples if sample.get("Track")}),
        "position_first_ns": positions[0] if positions else None,
        "position_last_ns": positions[-1] if positions else None,
        "position_advance_ns": position_advance,
        "position_span_ns": positions[-1] - positions[0] if positions else None,
        "decoded_frames_max": max(numbers("DecodedFrames")) if numbers("DecodedFrames") else None,
        "underruns_max": max(underruns) if underruns else None,
        "underruns_last": underruns[-1] if underruns else None,
        "device_open_samples": device_open_samples,
        "device_open_any": device_open_samples > 0,
        "device_open_last": bool(samples[-1].get("DeviceOpen")),
        "device_errors": device_errors,
        "device_names": sorted({sample.get("DeviceName", "") for sample in samples if sample.get("DeviceName")}),
        "peak_max": max(peaks) if peaks else None,
        "heap_bytes_peak": max(heap) if heap else None,
        "heap_bytes_mean": statistics.fmean(heap) if heap else None,
        "heap_bytes_last": heap[-1] if heap else None,
        "goroutines_peak": max(goroutines) if goroutines else None,
        "goroutines_mean": statistics.fmean(goroutines) if goroutines else None,
        "goroutines_last": goroutines[-1] if goroutines else None,
        "can_play": not reasons,
        "playback_reasons": reasons,
        "audible_playback": "NOT_TESTED",
    }


def graceful_cleanup(process: subprocess.Popen | None, pid: int | None, directory: Path) -> dict:
    record: dict[str, Any] = {"pid": pid, "graceful_window_close_attempted": False, "exact_pid_terminate_used": False, "exact_pid_kill_used": False}
    if process is None or pid is None:
        record["reason"] = "process was not created"
        return record
    try:
        windows = visible_windows(pid)
        if windows:
            win32gui.PostMessage(windows[0], win32con.WM_CLOSE, 0, 0)
            record["graceful_window_close_attempted"] = True
            record["graceful_hwnd"] = windows[0]
        else:
            record["reason"] = "no visible top-level window at cleanup"
    except Exception as error:
        record["graceful_close_error"] = str(error)
    try:
        process.wait(timeout=4.0)
        record["exit_after_graceful_close"] = True
    except subprocess.TimeoutExpired:
        record["exit_after_graceful_close"] = False
        record["exact_pid_terminate_used"] = True
        process.terminate()  # psutil/Popen object created for this exact child PID only.
        try:
            process.wait(timeout=5.0)
        except subprocess.TimeoutExpired:
            record["exact_pid_kill_used"] = True
            process.kill()  # Exact child PID only; never a process image name.
            process.wait(timeout=5.0)
    except Exception as error:
        record["cleanup_error"] = str(error)
    record["returncode"] = process.poll()
    write_json(directory / "cleanup.json", record)
    return record


def run_experiment(build: str, scenario: str, duration: float, binary: Path, binary_info: dict,
                   library: Path, artifact_root: Path) -> dict:
    name = f"{build}-{scenario}"
    directory = artifact_root / "experiments" / name
    directory.mkdir(parents=True, exist_ok=False)
    profile = artifact_root / "profiles" / build
    process: subprocess.Popen | None = None
    pumps: LogPump | None = None
    pid: int | None = None
    errors: list[str] = []
    sample_errors: list[str] = []
    samples: list[dict] = []
    visible_elapsed: float | None = None
    sampled_end_elapsed: float | None = None
    first_window: dict = {"status": "NOT_TESTED", "reason": "not reached"}
    final_window: dict = {"status": "NOT_TESTED", "reason": "not reached"}
    time_to_visible_ms: float | None = None
    launch_monotonic = time.monotonic()
    result: dict[str, Any] = {
        "name": name,
        "build": build,
        "scenario": scenario,
        "duration_s": duration,
        "binary": binary_info,
        "profile": str(profile),
        "artifact_directory": str(directory),
        "started_utc": utc_now(),
    }
    try:
        profile_info = prepare_profile(profile, library, scenario == "cold")
        result["profile_setup"] = profile_info
        if scenario != "cold":
            index = profile / "appdata" / "musme" / "local" / "index.json"
            result["reused_index_size"] = index.stat().st_size
            result["reused_index_mtime_ns"] = index.stat().st_mtime_ns
        metrics_path = directory / "metrics.jsonl"
        environment = os.environ.copy()
        environment["APPDATA"] = str(profile / "appdata")
        environment["LOCALAPPDATA"] = str(profile / "localappdata")
        environment["MYGO_FRAME_STATS"] = "all"
        environment.pop("MYGO_UNCAPPED", None)
        environment.pop("MM_FRAMES", None)
        environment.pop("MM_TRACK_CONTAINS", None)
        environment.pop("MM_SEEK_SECONDS", None)
        environment.pop("MYGO_AUTOMATION", None)
        if scenario == "playback":
            environment["MM_METRICS"] = str(metrics_path)
            environment["MM_PLAY"] = "3"
        else:
            environment.pop("MM_METRICS", None)
            environment.pop("MM_PLAY", None)
        result["environment"] = {
            "APPDATA": environment["APPDATA"],
            "LOCALAPPDATA": environment["LOCALAPPDATA"],
            "MYGO_FRAME_STATS": environment["MYGO_FRAME_STATS"],
            "MYGO_UNCAPPED": environment.get("MYGO_UNCAPPED"),
            "MM_METRICS": environment.get("MM_METRICS"),
            "MM_PLAY": environment.get("MM_PLAY"),
        }
        launch_monotonic = time.monotonic()
        process = subprocess.Popen(
            [str(binary.resolve())],
            cwd=str(binary.resolve().parent),
            env=environment,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            bufsize=0,
        )
        pid = process.pid
        result["pid"] = pid
        result["launch_monotonic_s"] = launch_monotonic
        pumps = LogPump(process, directory, launch_monotonic)
        monitored = psutil.Process(pid)
        result["process_create_time"] = monitored.create_time()
        startup_deadline = launch_monotonic + 120.0
        hwnd = None
        while time.monotonic() < startup_deadline:
            if process.poll() is not None:
                raise RuntimeError(f"process exited before a visible window with code {process.returncode}")
            windows = visible_windows(pid)
            if windows:
                hwnd = windows[0]
                visible_elapsed = time.monotonic() - launch_monotonic
                time_to_visible_ms = visible_elapsed * 1000
                first_window = window_record(pid, hwnd)
                break
            time.sleep(POLL_SECONDS)
        if visible_elapsed is None:
            raise RuntimeError("no visible top-level window for exact PID within 120 seconds")
        result["time_to_first_visible_ms"] = time_to_visible_ms
        result["native_window_first_visible"] = first_window
        append_jsonl(directory / "samples.jsonl", {"event": "first_visible", "elapsed_since_launch_s": visible_elapsed, "window": first_window})
        previous_cpu: tuple[float, float] | None = None
        previous_at: float | None = None
        next_sample = time.monotonic()
        idle_seen: set[int] = set()
        idle_last_change = time.monotonic()
        idle_measurement_start: float | None = None
        result["idle_settlement"] = {
            "status": "NOT_TESTED",
            "quiet_seconds": IDLE_SETTLE_QUIET_SECONDS,
            "minimum_after_visible_s": duration,
            "maximum_after_visible_s": IDLE_MAX_AFTER_VISIBLE_SECONDS if scenario == "idle" else None,
            "measurement_start_elapsed_s": None,
            "unique_frames_during_observation": 0,
        }
        while True:
            now = time.monotonic()
            elapsed = now - launch_monotonic
            after_visible = elapsed - visible_elapsed
            if scenario == "idle":
                idle_seen, idle_last_change, _ = update_idle_settlement(
                    idle_seen, idle_last_change, observed_frame_numbers(directory), now
                )
                result["idle_settlement"]["unique_frames_during_observation"] = len(idle_seen)
                if idle_measurement_start is None and after_visible >= duration and now - idle_last_change >= IDLE_SETTLE_QUIET_SECONDS:
                    idle_measurement_start = elapsed
                    result["idle_settlement"]["measurement_start_elapsed_s"] = idle_measurement_start
                if idle_measurement_start is not None and elapsed - idle_measurement_start >= IDLE_FINAL_WINDOW_SECONDS:
                    result["idle_settlement"]["status"] = "TESTED"
                    break
                if after_visible >= IDLE_MAX_AFTER_VISIBLE_SECONDS:
                    result["idle_settlement"]["status"] = "TIMEOUT"
                    break
            elif after_visible >= duration:
                break
            if process.poll() is not None:
                raise RuntimeError(f"process exited during sampling with code {process.returncode}")
            try:
                sample, previous_cpu, previous_at = process_sample(monitored, elapsed, previous_cpu, previous_at)
                samples.append(sample)
                append_jsonl(directory / "samples.jsonl", sample)
            except (psutil.NoSuchProcess, psutil.AccessDenied, OSError) as error:
                sample_errors.append(f"{elapsed:.3f}s: {error}")
            next_sample += SAMPLE_SECONDS
            delay = next_sample - time.monotonic()
            if delay > 0:
                time.sleep(delay)
            else:
                next_sample = time.monotonic()
        sampled_end_elapsed = time.monotonic() - launch_monotonic
        result["sampled_duration_after_visible_s"] = sampled_end_elapsed - visible_elapsed
        try:
            final_window = window_record(pid, hwnd)
        except Exception as error:
            final_window = {"status": "NOT_TESTED", "reason": str(error)}
        result["native_window_final"] = final_window
    except Exception as error:
        errors.append(str(error))
        result["failure_reason"] = str(error)
    finally:
        cleanup = graceful_cleanup(process, pid, directory)
        result["cleanup"] = cleanup
        if pumps is not None:
            pumps.finish()
            if pumps.errors:
                errors.extend(pumps.errors)
        result["profile_inventory"] = profile_inventory(profile)
        write_json(directory / "profile-inventory.json", result["profile_inventory"])

    # Read logs only after both pipe pumps have drained the exact child.
    result["samples_summary"] = sample_summary(samples, sample_errors)
    result["samples_summary"]["sample_artifact"] = str(directory / "samples.jsonl")
    result["frame_stats"] = parse_frames(directory, launch_monotonic, visible_elapsed, sampled_end_elapsed, duration)
    result["metrics"] = parse_metrics(directory / "metrics.jsonl", scenario == "playback")
    result["errors"] = errors
    if sample_errors:
        errors.append(f"{len(sample_errors)} psutil sample errors")
    if scenario == "playback" and result["metrics"].get("status") != "TESTED":
        errors.append("metrics parser did not see samples: " + result["metrics"].get("reason", "unknown"))
    frame_error = result["frame_stats"].get("evidence_error")
    active_p95 = result["frame_stats"]["active_excluding_first_two"]["p95_ms"]
    if frame_error:
        errors.append(frame_error)
        result["active_frame_verdict"] = "NOT_TESTED"
    elif active_p95 is None:
        errors.append("no frames remained after excluding the first two unique frames")
        result["active_frame_verdict"] = "NOT_TESTED"
    else:
        result["active_frame_verdict"] = "PASS" if active_p95 <= ACTIVE_P95_LIMIT_MS else "FAIL"
    if scenario == "playback":
        result["idle_verdict"] = "NOT_TESTED"
        result["idle_reason"] = "playback is intentionally active"
        result["playback_verdict"] = "PASS" if result["metrics"].get("can_play") else "FAIL"
        if result["metrics"].get("status") == "TESTED" and result["metrics"].get("underruns_max") is not None:
            result["underrun_verdict"] = "PASS" if result["metrics"]["underruns_max"] == 0 else "FAIL"
        else:
            result["underrun_verdict"] = "NOT_TESTED"
    elif scenario == "idle":
        if result["idle_settlement"]["status"] != "TESTED":
            errors.append("idle view did not settle before the measurement deadline")
            result["idle_verdict"] = "NOT_TESTED"
            result["idle_reason"] = "no complete measurement window after the declared quiet period"
        else:
            result["idle_verdict"] = idle_verdict(result["frame_stats"])
            result["idle_reason"] = f"unique frame-request count in 10.0s after {IDLE_SETTLE_QUIET_SECONDS:.1f}s without a new unique frame; repaint records reported separately; bound {IDLE_BOUND_FPS:.1f} fps"
        result["playback_verdict"] = "NOT_TESTED"
        result["underrun_verdict"] = "NOT_TESTED"
    else:
        result["idle_verdict"] = "NOT_TESTED"
        result["idle_reason"] = f"{scenario} includes startup or loading; only the idle scenario is gated on settled idle frames"
        result["playback_verdict"] = "NOT_TESTED"
        result["underrun_verdict"] = "NOT_TESTED"
    result["gpu_utilization_verdict"] = "NOT_TESTED"
    result["audible_playback_verdict"] = "NOT_TESTED"
    result["measured_verdict"] = "FAIL" if "FAIL" in (result["active_frame_verdict"], result["idle_verdict"], result["playback_verdict"], result["underrun_verdict"]) else ("PARTIAL" if errors else "PASS")
    result["finished_utc"] = utc_now()
    write_json(directory / "result.json", result)
    return result


def run_manifest_command(script: Path, arguments: list[str], log_path: Path,
                         accepted_returncodes: tuple[int, ...] = (0,)) -> subprocess.CompletedProcess:
    completed = subprocess.run([sys.executable, str(script), *arguments], cwd=str(ROOT), text=True, capture_output=True)
    log_path.parent.mkdir(parents=True, exist_ok=True)
    log_path.write_text(completed.stdout + completed.stderr, encoding="utf-8")
    if completed.returncode not in accepted_returncodes:
        raise RuntimeError(f"manifest command failed ({completed.returncode}): {arguments}; see {log_path}")
    return completed


def mib(value: float | None) -> str:
    return "NOT_TESTED" if value is None else f"{value / (1024 * 1024):.2f}"


def num(value: float | None, digits: int = 2) -> str:
    return "NOT_TESTED" if value is None else f"{value:.{digits}f}"


def delta(baseline: float | None, current: float | None, digits: int = 2) -> str:
    if baseline is None or current is None:
        return "N/A"
    return f"{current - baseline:+.{digits}f}"


def result_lookup(results: list[dict], build: str, scenario: str) -> dict:
    return next(result for result in results if result["build"] == build and result["scenario"] == scenario)


def scenario_table(baseline: dict, current: dict) -> list[str]:
    b, c = baseline, current
    bs, cs = b["samples_summary"], c["samples_summary"]
    bf, cf = b["frame_stats"], c["frame_stats"]
    bm, cm = b["metrics"], c["metrics"]
    rows = [
        ("Time to first visible (ms)", num(b["time_to_first_visible_ms"], 1), num(c["time_to_first_visible_ms"], 1), delta(b["time_to_first_visible_ms"], c["time_to_first_visible_ms"], 1)),
        ("CPU delta after visible (s)", num(bs["cpu_seconds_delta_after_visible"]), num(cs["cpu_seconds_delta_after_visible"]), delta(bs["cpu_seconds_delta_after_visible"], cs["cpu_seconds_delta_after_visible"])),
        ("Working set peak (MiB)", mib(bs["working_set_peak_bytes"]), mib(cs["working_set_peak_bytes"]), delta(bs["working_set_peak_bytes"] / 1048576 if bs["working_set_peak_bytes"] is not None else None, cs["working_set_peak_bytes"] / 1048576 if cs["working_set_peak_bytes"] is not None else None)),
        ("Working set mean (MiB)", mib(bs["working_set_mean_bytes"]), mib(cs["working_set_mean_bytes"]), delta(bs["working_set_mean_bytes"] / 1048576 if bs["working_set_mean_bytes"] is not None else None, cs["working_set_mean_bytes"] / 1048576 if cs["working_set_mean_bytes"] is not None else None)),
        ("Private bytes peak (MiB)", mib(bs["private_peak_bytes"]), mib(cs["private_peak_bytes"]), delta(bs["private_peak_bytes"] / 1048576 if bs["private_peak_bytes"] is not None else None, cs["private_peak_bytes"] / 1048576 if cs["private_peak_bytes"] is not None else None)),
        ("Threads peak", num(bs["threads_peak"], 0), num(cs["threads_peak"], 0), delta(bs["threads_peak"], cs["threads_peak"], 0)),
        ("Handles peak", num(bs["handles_peak"], 0), num(cs["handles_peak"], 0), delta(bs["handles_peak"], cs["handles_peak"], 0)),
        ("Unique frames / log records", f"{bf['all']['unique_frame_count']} / {bf['all']['count']}", f"{cf['all']['unique_frame_count']} / {cf['all']['count']}", f"{cf['all']['unique_frame_count'] - bf['all']['unique_frame_count']:+d}"),
        ("Log records excluding first 2 unique", str(bf["excluding_first_two"]["count"]), str(cf["excluding_first_two"]["count"]), f"{cf['excluding_first_two']['count'] - bf['excluding_first_two']['count']:+d}"),
        ("Startup p95 (ms)", num(bf["startup"]["p95_ms"]), num(cf["startup"]["p95_ms"]), delta(bf["startup"]["p95_ms"], cf["startup"]["p95_ms"])),
        ("Post-startup p95 (ms)", num(bf["post_startup_excluding_first_two"]["p95_ms"]), num(cf["post_startup_excluding_first_two"]["p95_ms"]), delta(bf["post_startup_excluding_first_two"]["p95_ms"], cf["post_startup_excluding_first_two"]["p95_ms"])),
        ("Active p95 (ms)", num(bf["active_excluding_first_two"]["p95_ms"]), num(cf["active_excluding_first_two"]["p95_ms"]), delta(bf["active_excluding_first_two"]["p95_ms"], cf["active_excluding_first_two"]["p95_ms"])),
        ("Active max (ms)", num(bf["active_excluding_first_two"]["max_ms"]), num(cf["active_excluding_first_two"]["max_ms"]), delta(bf["active_excluding_first_two"]["max_ms"], cf["active_excluding_first_two"]["max_ms"])),
        ("Final 10s unique frames / fps", f"{bf['final_window_frames']} / {num(bf['final_window_fps'])}", f"{cf['final_window_frames']} / {num(cf['final_window_fps'])}", f"{cf['final_window_frames'] - bf['final_window_frames']:+d}"),
        ("Final 10s frame log records", str(bf.get("final_window_frame_records", "NOT_TESTED")), str(cf.get("final_window_frame_records", "NOT_TESTED")), "—"),
    ]
    if b["scenario"] == "playback":
        rows.extend([
            ("Metrics samples", str(bm.get("sample_count", 0)), str(cm.get("sample_count", 0)), f"{cm.get('sample_count', 0) - bm.get('sample_count', 0):+d}"),
            ("Position advance (s)", num(bm.get("position_advance_ns", 0) / 1e9 if bm.get("position_advance_ns") is not None else None), num(cm.get("position_advance_ns", 0) / 1e9 if cm.get("position_advance_ns") is not None else None), delta(bm.get("position_advance_ns") / 1e9 if bm.get("position_advance_ns") is not None else None, cm.get("position_advance_ns") / 1e9 if cm.get("position_advance_ns") is not None else None)),
            ("Underruns max", num(bm.get("underruns_max"), 0), num(cm.get("underruns_max"), 0), delta(bm.get("underruns_max"), cm.get("underruns_max"), 0)),
            ("Device-open samples", num(bm.get("device_open_samples"), 0), num(cm.get("device_open_samples"), 0), delta(bm.get("device_open_samples"), cm.get("device_open_samples"), 0)),
            ("Decoder peak max", num(bm.get("peak_max"), 4), num(cm.get("peak_max"), 4), delta(bm.get("peak_max"), cm.get("peak_max"), 4)),
            ("Heap peak (MiB)", mib(bm.get("heap_bytes_peak")), mib(cm.get("heap_bytes_peak")), delta(bm.get("heap_bytes_peak") / 1048576 if bm.get("heap_bytes_peak") is not None else None, cm.get("heap_bytes_peak") / 1048576 if cm.get("heap_bytes_peak") is not None else None)),
            ("Goroutines peak / mean", f"{num(bm.get('goroutines_peak'), 0)} / {num(bm.get('goroutines_mean'), 1)}", f"{num(cm.get('goroutines_peak'), 0)} / {num(cm.get('goroutines_mean'), 1)}", delta(bm.get("goroutines_peak"), cm.get("goroutines_peak"), 0)),
        ])
    rows.extend([
        ("Active frame <=16.7ms", b["active_frame_verdict"], c["active_frame_verdict"], "—"),
        ("No sustained idle (>3fps fails)", b["idle_verdict"], c["idle_verdict"], "—"),
        ("Zero underruns", b["underrun_verdict"], c["underrun_verdict"], "—"),
        ("Playback chain", b["playback_verdict"], c["playback_verdict"], "—"),
        ("Measured verdict", b["measured_verdict"], c["measured_verdict"], "—"),
    ])
    return [
        "| Metric | Baseline | Current | Delta (current-baseline) |",
        "|---|---:|---:|---:|",
        *[f"| {label} | {left} | {right} | {change} |" for label, left, right, change in rows],
    ]


def write_results(path: Path, suite: dict, results: list[dict], comparison: dict | None) -> None:
    current_only = suite.get("comparison_mode") == "current-only"
    expected = 4 if current_only else 8
    if len(results) != expected:
        lines = [
            "# D5 performance evidence",
            "",
            f"Suite verdict: **FAIL**. The {expected}-experiment suite did not complete.",
            "",
            f"- Fatal error: `{suite.get('fatal_error', 'NOT_TESTED')}`",
            f"- Completed experiments: {len(results)} / {expected}",
            f"- Artifact root: `{suite['artifact_root']}`",
            f"- Final library comparison: `{comparison.get('verdict') if comparison else 'NOT_TESTED'}`",
            "- GPU utilization, audible playback, native 150/200% DPI, and hot-plug remain NOT_TESTED.",
            "",
        ]
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text("\n".join(lines), encoding="utf-8")
        return
    measured_failures = [result["name"] for result in results if result["measured_verdict"] == "FAIL"]
    library_ok = comparison is not None and comparison.get("identical")
    suite_verdict = "FAIL" if measured_failures or not library_ok else "PARTIAL"
    windows = [result.get("native_window_first_visible", {}) for result in results]
    dpis = sorted({window.get("GetDpiForWindow") for window in windows if window.get("GetDpiForWindow")})
    lines = [
        "# D5 performance evidence",
        "",
        f"Suite verdict: **{suite_verdict}**. Measured failures: {', '.join(measured_failures) if measured_failures else 'none'}. "
        "PARTIAL is mandatory because GPU utilization, audible playback, native 150/200% DPI, and hot-plug were not tested.",
        "",
        "## Method",
        "",
        f"- Run artifact root: `{suite['artifact_root']}`",
        f"- Real library: `{suite['library']}`; before/after manifests bracket all {expected} runs.",
        f"- Comparison mode: `{suite['comparison_mode']}`.",
        "- Order per build: cold 30s (fresh profile/index), warm 20s, idle 25s minimum plus settling, playback 90s; each scenario is a new process reusing that build's isolated profile after cold. The idle scenario waits for 2s without a new unique frame after its nominal 25s, with a 60s deadline, then measures 10s; cold/warm/playback idle verdicts are NOT_TESTED.",
        "- `MYGO_FRAME_STATS=all`, no `MYGO_UNCAPPED`; playback uses `MM_METRICS` and `MM_PLAY=3`. psutil samples every 0.25s after a 20ms-polled visible top-level window.",
        "- Frame p50/p95 use nearest rank. Startup is through 5s after first visibility. Active p95/max use all rendered frames excluding the first two unique frames; post-startup p95 is reported separately and may be NOT_TESTED when a settled view renders nothing. Legitimate repaint records retain their repeated frame number and are counted separately.",
        "- Idle is the unique frame-request count in the measured 10s after the declared quiet period, not an inference from missing slow-frame logs. MyGo repaint passes retain the requested frame number and are reported separately as log records. The bounded-idle gate remains <=3 fps; cold/warm/playback idle verdicts are NOT_TESTED.",
        "- Graceful `WM_CLOSE` was attempted first; only the exact child PID was terminated if it remained. GPU counters are NOT_TESTED rather than estimated.",
        "",
        "## Native window / DPI",
        "",
        f"- `GetDpiForWindow` values: {dpis if dpis else 'NOT_TESTED'} ({[round(dpi / 96 * 100) for dpi in dpis]}% scaling).",
    ]
    for result in results:
        window = result.get("native_window_first_visible", {})
        lines.append(f"- {result['name']}: client {window.get('client_physical_width', 'NOT_TESTED')}x{window.get('client_physical_height', 'NOT_TESTED')} physical px; {num(window.get('logical_width'), 1)}x{num(window.get('logical_height'), 1)} logical; `{window.get('class_name', 'NOT_TESTED')}`.")
    lines.extend(["", "## Current-build measurements" if current_only else "## Baseline/current measurements", ""])
    for scenario in ("cold", "warm", "idle", "playback"):
        current = result_lookup(results, "current", scenario)
        if current_only:
            table = scenario_table(current, current)
            lines.extend([f"### {scenario.title()}", "", table[0].replace("Baseline | Current | Delta (current-baseline)", "Current"), "|---|---:|", *[f"| {label} | {right} |" for label, _, right, _ in (row.strip("| ").split(" | ") for row in table[2:])], ""])
        else:
            baseline = result_lookup(results, "baseline", scenario)
            lines.extend([f"### {scenario.title()}", "", *scenario_table(baseline, current), ""])
            for result in (baseline, current):
                if result.get("failure_reason"):
                    lines.append(f"- {result['name']} exact failure: `{result['failure_reason']}`")
                if result["scenario"] == "playback" and result["metrics"].get("playback_reasons"):
                    lines.append(f"- {result['name']} playback reasons: `{' | '.join(result['metrics']['playback_reasons'])}`")
            lines.append("")
        if current_only and current.get("failure_reason"):
            lines.append(f"- {current['name']} exact failure: `{current['failure_reason']}`")
        if current_only and scenario == "playback" and current["metrics"].get("playback_reasons"):
            lines.append(f"- {current['name']} playback reasons: `{' | '.join(current['metrics']['playback_reasons'])}`")
        if current_only:
            lines.append("")
    lines.extend([
        "## Library integrity and coverage",
        "",
        f"- Final before/after comparison: **{comparison.get('verdict', 'NOT_TESTED') if comparison else 'NOT_TESTED'}**; identical=`{comparison.get('identical') if comparison else 'NOT_TESTED'}`; same file set=`{comparison.get('same_file_set') if comparison else 'NOT_TESTED'}`.",
        f"- Files: {comparison.get('before_file_count') if comparison else 'NOT_TESTED'} before / {comparison.get('after_file_count') if comparison else 'NOT_TESTED'} after; bytes: {comparison.get('before_total_bytes') if comparison else 'NOT_TESTED'} / {comparison.get('after_total_bytes') if comparison else 'NOT_TESTED'}.",
        f"- Comparison JSON: `{suite['library_comparison']}`",
        "- Audible playback: **NOT_TESTED** (device-open, nonzero decoder peak, playing state, and advancing position are evidence of a functioning chain, not listening).",
        "- GPU utilization: **NOT_TESTED** (no GPU counters collected).",
        "- 150% and 200% DPI: **NOT_TESTED**. Hot-plug: **NOT_TESTED**.",
        "- Cold/warm/idle underruns and playback metrics: **NOT_TESTED** by design; playback metrics cover the playback scenarios only.",
        "",
        "## Raw artifacts",
        "",
        "Each experiment directory contains `result.json`, `samples.jsonl`, `metrics.jsonl` (playback), exact `stdout.log`/`stderr.log`, timestamped `*.observed.jsonl`, native window records, cleanup evidence, and a profile inventory.",
        "",
    ])
    for result in results:
        lines.append(f"- `{result['artifact_directory']}`")
    lines.extend([
        f"- `{suite['library_before']}`",
        f"- `{suite['library_after']}`",
        f"- `{suite['summary_json']}`",
        "",
        "## Reproduce",
        "",
        "```sh",
        "python scripts/design-d5-performance.py --current-only --output .tmp/d5/performance --library C:/Users/wuxi3/Desktop/music" if current_only else "python scripts/design-d5-performance.py --output .tmp/d5/performance --library C:/Users/wuxi3/Desktop/music",
        "python scripts/design-d5-library-manifest.py compare --before <run>/library/before.json --after <run>/library/after.json --output <run>/library/comparison.json",
        "```",
        "",
    ])
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(lines), encoding="utf-8")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=DEFAULT_OUTPUT)
    parser.add_argument("--library", type=Path, default=DEFAULT_LIBRARY)
    parser.add_argument("--run-id", default=None)
    parser.add_argument("--current-only", action="store_true", help="measure the current build without the unavailable historical baseline")
    args = parser.parse_args()
    output = args.output.resolve()
    library = args.library.resolve(strict=True)
    experiments = tuple(item for item in EXPERIMENTS if item[0] == "current") if args.current_only else EXPERIMENTS
    run_id = args.run_id or datetime.now(timezone.utc).strftime("run-%Y%m%dT%H%M%SZ")
    artifact_root = output / run_id
    artifact_root.mkdir(parents=True, exist_ok=False)
    results: list[dict] = []
    comparison: dict | None = None
    suite: dict[str, Any] = {
        "started_utc": utc_now(),
        "artifact_root": str(artifact_root),
        "library": str(library),
        "run_id": run_id,
        "python": sys.version,
        "psutil": psutil.__version__,
        "platform": os.name,
        "host_scaling_note": "supplied environment: 125%; measured per window below",
        "measurement_dpi_awareness": MEASUREMENT_DPI_AWARENESS,
        "comparison_mode": "current-only" if args.current_only else "baseline-current",
        "experiment_order": [{"build": build, "scenario": scenario, "duration_s": duration} for build, scenario, duration in experiments],
        "active_p95_limit_ms": ACTIVE_P95_LIMIT_MS,
        "idle_bound_fps": IDLE_BOUND_FPS,
        "idle_settle_quiet_s": IDLE_SETTLE_QUIET_SECONDS,
        "idle_max_after_visible_s": IDLE_MAX_AFTER_VISIBLE_SECONDS,
        "library_before": str(artifact_root / "library" / "before.json"),
        "library_after": str(artifact_root / "library" / "after.json"),
        "library_comparison": str(artifact_root / "library" / "comparison.json"),
        "summary_json": str(artifact_root / "summary.json"),
    }
    write_json(artifact_root / "suite.json", suite)
    manifest_script = ROOT / "scripts" / "design-d5-library-manifest.py"
    before_ok = False
    after_ok = False
    try:
        current_info = binary_record("current", CURRENT_EXE, CURRENT_EXE.stat().st_size, sha256_file(CURRENT_EXE))
        suite["binaries"] = [current_info] if args.current_only else [
            binary_record("baseline", BASELINE_EXE, BASELINE_SIZE, BASELINE_SHA256),
            current_info,
        ]
        write_json(artifact_root / "suite.json", suite)
        run_manifest_command(manifest_script, ["create", "--library", str(library), "--output", suite["library_before"]], artifact_root / "library" / "before-command.log")
        before_ok = True
        for build, scenario, duration in experiments:
            binary = BASELINE_EXE if build == "baseline" else CURRENT_EXE
            binary_info = next(info for info in suite["binaries"] if info["label"] == build)
            print(f"[D5] start {build}-{scenario} ({duration:.0f}s)", flush=True)
            result = run_experiment(build, scenario, duration, binary, binary_info, library, artifact_root)
            results.append(result)
            write_json(artifact_root / "summary.json", {"suite": suite, "results": results, "library_comparison": comparison})
            print(f"[D5] done {build}-{scenario}: {result['measured_verdict']}", flush=True)
    except Exception as error:
        suite["fatal_error"] = str(error)
        print(f"[D5] fatal: {error}", file=sys.stderr, flush=True)
    finally:
        try:
            run_manifest_command(manifest_script, ["create", "--library", str(library), "--output", suite["library_after"]], artifact_root / "library" / "after-command.log")
            after_ok = True
            if before_ok:
                run_manifest_command(manifest_script, ["compare", "--before", suite["library_before"], "--after", suite["library_after"], "--output", suite["library_comparison"]], artifact_root / "library" / "compare-command.log", accepted_returncodes=(0, 1))
                comparison = json.loads(Path(suite["library_comparison"]).read_text(encoding="utf-8"))
        except Exception as error:
            suite["library_guard_error"] = str(error)
            print(f"[D5] library guard failed: {error}", file=sys.stderr, flush=True)
        suite["before_manifest_ok"] = before_ok
        suite["after_manifest_ok"] = after_ok
        suite["finished_utc"] = utc_now()
        suite["library_identical"] = bool(comparison and comparison.get("identical"))
        write_json(artifact_root / "suite.json", suite)
        write_json(artifact_root / "summary.json", {"suite": suite, "results": results, "library_comparison": comparison})
        write_results(output / "RESULTS.md", suite, results, comparison)
    passed = before_ok and after_ok and bool(comparison and comparison.get("identical")) and len(results) == len(experiments) and not suite.get("fatal_error") and all(result["measured_verdict"] == "PASS" for result in results)
    print(f"[D5] artifacts: {artifact_root}", flush=True)
    print(f"[D5] results: {output / 'RESULTS.md'}", flush=True)
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
