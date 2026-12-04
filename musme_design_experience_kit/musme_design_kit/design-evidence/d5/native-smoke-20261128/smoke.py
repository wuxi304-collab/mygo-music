from __future__ import annotations

import ctypes
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import time

ctypes.windll.user32.SetProcessDpiAwarenessContext(ctypes.c_void_p(-4))

import psutil
import pyautogui
import win32api
import win32con
import win32gui
import win32process

ROOT = Path(r"C:/Users/wuxi3/Desktop/musme")
OUT = ROOT / ".tmp/d5/native-smoke-final-20261128"
PACKAGE = Path(r"C:/Users/wuxi3/Desktop/musme-design-experience-1.0.3-dev")
PROFILE = OUT / "profile-preaudit"
PIDFILE = OUT / "process.json"
EXE = PACKAGE / "musme.exe"


def windows(pid: int) -> list[int]:
    found = []
    def callback(hwnd, _):
        value = win32process.GetWindowThreadProcessId(hwnd)[1]
        if value == pid and win32gui.IsWindowVisible(hwnd) and not win32gui.GetParent(hwnd):
            found.append(hwnd)
    win32gui.EnumWindows(callback, None)
    return found


def foreground(hwnd: int, keep_topmost: bool = False) -> None:
    win32gui.ShowWindow(hwnd, win32con.SW_RESTORE)
    left, top, right, bottom = win32gui.GetWindowRect(hwnd)
    screen_width = win32api.GetSystemMetrics(0)
    screen_height = win32api.GetSystemMetrics(1)
    visible_left = max(0, min(left, screen_width - (right - left)))
    visible_top = max(0, min(top, screen_height - (bottom - top)))
    win32gui.SetWindowPos(hwnd, win32con.HWND_TOPMOST, visible_left, visible_top, 0, 0, win32con.SWP_NOSIZE)
    foreground_hwnd = win32gui.GetForegroundWindow()
    foreground_thread = win32process.GetWindowThreadProcessId(foreground_hwnd)[0] if foreground_hwnd else 0
    current_thread = ctypes.windll.kernel32.GetCurrentThreadId()
    attached = bool(foreground_thread and foreground_thread != current_thread and ctypes.windll.user32.AttachThreadInput(foreground_thread, current_thread, True))
    try:
        win32gui.BringWindowToTop(hwnd)
        win32gui.SetActiveWindow(hwnd)
        win32gui.SetForegroundWindow(hwnd)
    except win32gui.error:
        pass
    time.sleep(0.5)
    if attached:
        ctypes.windll.user32.AttachThreadInput(foreground_thread, current_thread, False)
    if not keep_topmost:
        win32gui.SetWindowPos(hwnd, win32con.HWND_NOTOPMOST, 0, 0, 0, 0, win32con.SWP_NOMOVE | win32con.SWP_NOSIZE)
    if win32gui.GetForegroundWindow() != hwnd:
        raise RuntimeError(f"native smoke window {hwnd} is not foreground")


def window_rect(hwnd: int) -> tuple[int, int, int, int]:
    return win32gui.GetWindowRect(hwnd)


def main_windows(pid: int) -> list[int]:
    return [hwnd for hwnd in windows(pid) if win32gui.GetWindowText(hwnd) == "musme"]


def settings_windows(pid: int) -> list[int]:
    return [hwnd for hwnd in windows(pid) if win32gui.GetWindowText(hwnd) != "musme"]


def capture(name: str, hwnd: int | None = None) -> dict:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    handles = main_windows(process["pid"])
    if not handles:
        raise RuntimeError("no visible main window for exact smoke PID")
    targeted = hwnd is not None
    if hwnd is None:
        hwnd = handles[0]
    foreground(hwnd, keep_topmost=targeted)
    left, top, right, bottom = window_rect(hwnd)
    path = OUT / f"{name}.png"
    image = pyautogui.screenshot(region=(left, top, right - left, bottom - top))
    image.save(path)
    return {"path": str(path), "width": image.width, "height": image.height, "hwnd": hwnd, "rect": [left, top, right, bottom], "foreground_hwnd": win32gui.GetForegroundWindow()}


def launch() -> None:
    source = ROOT / ".tmp/d5/performance/d5-remediation-20261127/profiles/current"
    if not PROFILE.exists():
        shutil.copytree(source, PROFILE, ignore=shutil.ignore_patterns("session.json"))
    environment = os.environ.copy()
    environment["APPDATA"] = str(PROFILE / "appdata")
    environment["LOCALAPPDATA"] = str(PROFILE / "localappdata")
    for key in ("MM_FRAMES", "MM_METRICS", "MM_PLAY", "MYGO_AUTOMATION"):
        environment.pop(key, None)
    with (OUT / "stdout.log").open("wb") as stdout, (OUT / "stderr.log").open("wb") as stderr:
        process = subprocess.Popen([str(EXE)], cwd=str(PACKAGE), env=environment, stdout=stdout, stderr=stderr)
    PIDFILE.write_text(json.dumps({"pid": process.pid, "executable": str(EXE), "profile": str(PROFILE)}, indent=2) + "\n", encoding="utf-8")
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        if process.poll() is not None:
            raise RuntimeError(f"app exited during startup: {process.returncode}")
        if windows(process.pid):
            break
        time.sleep(0.1)
    else:
        raise RuntimeError("no visible native window in 30 seconds")
    PIDFILE.write_text(json.dumps({"pid": process.pid, "executable": str(EXE), "profile": str(PROFILE)}, indent=2) + "\n", encoding="utf-8")
    time.sleep(8)
    print(json.dumps(capture("01-home"), indent=2))


def click_relative(x: int, y: int, name: str, settings: bool = False) -> None:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    if not psutil.pid_exists(process["pid"]):
        raise RuntimeError("smoke PID is absent")
    handles = settings_windows(process["pid"]) if settings else main_windows(process["pid"])
    if not handles:
        raise RuntimeError("requested native window is not visible")
    hwnd = handles[0]
    foreground(hwnd, keep_topmost=settings)
    left, top, _, _ = window_rect(hwnd)
    win32gui.SetActiveWindow(hwnd)
    win32api.SetCursorPos((left + x, top + y))
    time.sleep(0.5)
    hit = win32gui.WindowFromPoint(win32api.GetCursorPos())
    if not hit:
        raise RuntimeError("no native window at click point")
    win32api.mouse_event(win32con.MOUSEEVENTF_LEFTDOWN, 0, 0, 0, 0)
    time.sleep(0.12)
    win32api.mouse_event(win32con.MOUSEEVENTF_LEFTUP, 0, 0, 0, 0)
    time.sleep(3)
    print(json.dumps(capture(name, hwnd), indent=2))


def click(x: int, y: int, name: str) -> None:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    if not psutil.pid_exists(process["pid"]):
        raise RuntimeError("smoke PID is absent")
    hwnd = windows(process["pid"])[0]
    foreground(hwnd)
    win32gui.SetActiveWindow(hwnd)
    win32api.SetCursorPos((x, y))
    time.sleep(0.5)
    win32api.mouse_event(win32con.MOUSEEVENTF_LEFTDOWN, 0, 0, 0, 0)
    time.sleep(0.12)
    win32api.mouse_event(win32con.MOUSEEVENTF_LEFTUP, 0, 0, 0, 0)
    time.sleep(3)
    print(json.dumps(capture(name), indent=2))


def scroll_relative(x: int, y: int, amount: int, name: str, settings: bool = False) -> None:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    handles = settings_windows(process["pid"]) if settings else main_windows(process["pid"])
    if not handles:
        raise RuntimeError("requested native window is not visible")
    hwnd = handles[0]
    foreground(hwnd, keep_topmost=settings)
    left, top, _, _ = window_rect(hwnd)
    win32gui.SetActiveWindow(hwnd)
    win32api.SetCursorPos((left + x, top + y))
    time.sleep(0.5)
    win32api.mouse_event(win32con.MOUSEEVENTF_WHEEL, 0, 0, amount, 0)
    time.sleep(2)
    print(json.dumps(capture(name, hwnd), indent=2))


def press_escape(name: str) -> None:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    hwnd = windows(process["pid"])[0]
    foreground(hwnd)
    win32api.keybd_event(win32con.VK_ESCAPE, 0, 0, 0)
    time.sleep(0.12)
    win32api.keybd_event(win32con.VK_ESCAPE, 0, win32con.KEYEVENTF_KEYUP, 0)
    time.sleep(2)
    print(json.dumps(capture(name), indent=2))


def cleanup() -> None:
    process = json.loads(PIDFILE.read_text(encoding="utf-8"))
    pid = process["pid"]
    record = {"pid": pid, "pid_absent_before": not psutil.pid_exists(pid), "exact_pid_terminate_used": False, "pid_absent_after": False}
    if psutil.pid_exists(pid):
        handles = windows(pid)
        if handles:
            win32gui.PostMessage(handles[0], win32con.WM_CLOSE, 0, 0)
        try:
            psutil.Process(pid).wait(timeout=4)
            record["exit_after_wm_close"] = True
        except psutil.TimeoutExpired:
            record["exact_pid_terminate_used"] = True
            psutil.Process(pid).terminate()
            try:
                psutil.Process(pid).wait(timeout=10)
            except psutil.TimeoutExpired:
                raise RuntimeError("exact smoke PID did not exit after terminate")
    record["pid_absent_after"] = not psutil.pid_exists(pid)
    (OUT / "cleanup.json").write_text(json.dumps(record, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(record, indent=2))


if __name__ == "__main__":
    action = sys.argv[1]
    if action == "launch":
        launch()
    elif action == "capture":
        print(json.dumps(capture(sys.argv[2]), indent=2))
    elif action == "click":
        click(int(sys.argv[2]), int(sys.argv[3]), sys.argv[4])
    elif action == "click-rel":
        click_relative(int(sys.argv[2]), int(sys.argv[3]), sys.argv[4])
    elif action == "click-settings-rel":
        click_relative(int(sys.argv[2]), int(sys.argv[3]), sys.argv[4], settings=True)
    elif action == "capture-settings":
        process = json.loads(PIDFILE.read_text(encoding="utf-8"))
        handles = settings_windows(process["pid"])
        if not handles:
            raise RuntimeError("no separate Settings window for exact smoke PID")
        print(json.dumps(capture(sys.argv[2], handles[0]), indent=2))
    elif action == "resume-lab":
        click_relative(120, 272, "38-lab-resumed", settings=True)
        scroll_relative(700, 500, -600, "39-lab-stage-options", settings=True)
    elif action == "close-settings":
        process = json.loads(PIDFILE.read_text(encoding="utf-8"))
        handles = settings_windows(process["pid"])
        if not handles:
            raise RuntimeError("no Settings window to close")
        win32gui.PostMessage(handles[0], win32con.WM_CLOSE, 0, 0)
        time.sleep(1)
    elif action == "fresh-lab":
        click_relative(125, 924, "46-settings-fresh")
        click_relative(120, 272, "47-lab-fresh", settings=True)
        click_relative(915, 168, "48-lab-stage-on", settings=True)
    elif action == "scroll-rel":
        scroll_relative(int(sys.argv[2]), int(sys.argv[3]), int(sys.argv[4]), sys.argv[5])
    elif action == "scroll-settings-rel":
        scroll_relative(int(sys.argv[2]), int(sys.argv[3]), int(sys.argv[4]), sys.argv[5], settings=True)
    elif action == "escape":
        press_escape(sys.argv[2])
    elif action == "cleanup":
        cleanup()
    else:
        raise SystemExit("unknown action")
