"""Regression tests for the Windows desktop build (real input / real windows).

Covers the "open app -> paste -> frozen" bug: the UI message loop goroutine
must stay on its OS thread, otherwise the settings window stops pumping
messages after startup. Also verifies settings paste + save and the global
Alt+Q selection replacement in Notepad.

Usage:  python test/win_hang_regression.py
Exit code 0 means every check passed. Requires the Windows desktop session.
"""

import ctypes
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
from ctypes import wintypes
from pathlib import Path

APP = Path(__file__).resolve().parent.parent / "output" / "TypeTranslate-dev.exe"

u = ctypes.WinDLL("user32", use_last_error=True)
k = ctypes.WinDLL("kernel32", use_last_error=True)

ENUMPROC = ctypes.WINFUNCTYPE(wintypes.BOOL, wintypes.HWND, ctypes.c_ssize_t)
u.FindWindowW.argtypes = [wintypes.LPCWSTR, wintypes.LPCWSTR]
u.FindWindowW.restype = wintypes.HWND
u.GetWindowRect.argtypes = [wintypes.HWND, ctypes.c_void_p]
u.GetForegroundWindow.restype = wintypes.HWND
u.IsWindowVisible.argtypes = [wintypes.HWND]
u.IsHungAppWindow.argtypes = [wintypes.HWND]
u.IsHungAppWindow.restype = wintypes.BOOL
u.EnumChildWindows.argtypes = [wintypes.HWND, ENUMPROC, ctypes.c_ssize_t]
u.GetClassNameW.argtypes = [wintypes.HWND, wintypes.LPWSTR, ctypes.c_int]
u.GetWindowTextW.argtypes = [wintypes.HWND, wintypes.LPWSTR, ctypes.c_int]
u.GetWindowTextLengthW.argtypes = [wintypes.HWND]
u.GetWindowTextLengthW.restype = ctypes.c_int
u.SetCursorPos.argtypes = [ctypes.c_int, ctypes.c_int]
u.SendMessageTimeoutW.argtypes = [wintypes.HWND, wintypes.UINT, ctypes.c_size_t,
                                  ctypes.c_ssize_t, wintypes.UINT, wintypes.UINT, ctypes.c_void_p]
u.SendMessageTimeoutW.restype = ctypes.c_ssize_t
u.PostMessageW.argtypes = [wintypes.HWND, wintypes.UINT, ctypes.c_size_t, ctypes.c_ssize_t]
u.SendInput.argtypes = [wintypes.UINT, ctypes.c_void_p, ctypes.c_int]
u.OpenClipboard.argtypes = [wintypes.HWND]
u.GetClipboardData.argtypes = [wintypes.UINT]
u.GetClipboardData.restype = ctypes.c_void_p
u.SetClipboardData.argtypes = [wintypes.UINT, ctypes.c_void_p]
u.SetClipboardData.restype = ctypes.c_void_p
k.GlobalAlloc.argtypes = [wintypes.UINT, ctypes.c_size_t]
k.GlobalAlloc.restype = ctypes.c_void_p
k.GlobalLock.argtypes = [ctypes.c_void_p]
k.GlobalLock.restype = ctypes.c_void_p
k.GlobalUnlock.argtypes = [ctypes.c_void_p]
k.GlobalSize.argtypes = [ctypes.c_void_p]
k.GlobalSize.restype = ctypes.c_size_t


class KI(ctypes.Structure):
    _fields_ = [("wVk", wintypes.WORD), ("wScan", wintypes.WORD), ("dwFlags", wintypes.DWORD),
                ("time", wintypes.DWORD), ("dwExtraInfo", ctypes.c_size_t)]


class MI(ctypes.Structure):
    _fields_ = [("dx", wintypes.LONG), ("dy", wintypes.LONG), ("mouseData", wintypes.DWORD),
                ("dwFlags", wintypes.DWORD), ("time", wintypes.DWORD), ("dwExtraInfo", ctypes.c_size_t)]


class UN(ctypes.Union):
    _fields_ = [("mi", MI), ("ki", KI)]


class INP(ctypes.Structure):
    _anonymous_ = ("u",)
    _fields_ = [("type", wintypes.DWORD), ("u", UN)]


def send(*ins):
    arr = (INP * len(ins))(*ins)
    return u.SendInput(len(ins), ctypes.byref(arr), ctypes.sizeof(INP))


def kb(vk, up=False):
    return INP(type=1, ki=KI(wVk=vk, wScan=0, dwFlags=2 if up else 0, time=0, dwExtraInfo=0))


def click(x, y):
    u.SetCursorPos(x, y)
    time.sleep(0.08)
    send(INP(type=0, mi=MI(0, 0, 0, 2, 0, 0)))
    time.sleep(0.04)
    send(INP(type=0, mi=MI(0, 0, 0, 4, 0, 0)))


def ctrl(vk, hold=0.04, after=0.15):
    send(kb(0xA2))
    time.sleep(0.012)
    send(kb(vk))
    time.sleep(hold)
    send(kb(vk, True))
    time.sleep(0.012)
    send(kb(0xA2, True))
    time.sleep(after)


def type_text(text):
    for ch in text:
        data = ch.encode("utf-16-le")
        for i in range(0, len(data), 2):
            unit = int.from_bytes(data[i:i + 2], "little")
            send(INP(type=1, ki=KI(wVk=0, wScan=unit, dwFlags=4, time=0, dwExtraInfo=0)), kb(0, True))
        time.sleep(0.01)


def tap(vk):
    send(kb(vk))
    time.sleep(0.03)
    send(kb(vk, True))


def alt_q():
    send(kb(0xA4))
    time.sleep(0.03)
    send(kb(ord("Q")))
    time.sleep(0.03)
    send(kb(ord("Q"), True), kb(0xA4, True))


def clip_set(text):
    data = (text + "\0").encode("utf-16-le")
    for _ in range(40):
        if u.OpenClipboard(0):
            break
        time.sleep(0.03)
    else:
        return False
    try:
        u.EmptyClipboard()
        h = k.GlobalAlloc(2, len(data))
        p = k.GlobalLock(h)
        ctypes.memmove(p, data, len(data))
        k.GlobalUnlock(h)
        u.SetClipboardData(13, h)
        return True
    finally:
        u.CloseClipboard()


def clip_get():
    if not u.OpenClipboard(0):
        return None
    try:
        h = u.GetClipboardData(13)
        if not h:
            return None
        p = k.GlobalLock(h)
        if not p:
            return None
        try:
            size = k.GlobalSize(h)
            return ctypes.wstring_at(p, min(size // 2, 4096)).rstrip("\0")
        finally:
            k.GlobalUnlock(h)
    finally:
        u.CloseClipboard()


def wnd_text(h, timeout_ms=400):
    res = ctypes.c_size_t(0)
    ptr = ctypes.cast(ctypes.byref(res), ctypes.c_void_p).value
    if not u.SendMessageTimeoutW(h, 0x000E, 0, 0, 0x0002, timeout_ms, ptr):
        return "<timeout>"
    n = int(res.value)
    if n <= 0:
        return ""
    buf = ctypes.create_unicode_buffer(n + 4)
    res2 = ctypes.c_size_t(0)
    ptr2 = ctypes.cast(ctypes.byref(res2), ctypes.c_void_p).value
    if not u.SendMessageTimeoutW(h, 0x000D, len(buf), ctypes.cast(buf, ctypes.c_void_p).value, 0x0002, timeout_ms, ptr2):
        return "<timeout>"
    return buf.value


def responsive(h, timeout_ms=300):
    res = ctypes.c_size_t(0)
    ptr = ctypes.cast(ctypes.byref(res), ctypes.c_void_p).value
    return bool(u.SendMessageTimeoutW(h, 0, 0, 0, 0x0002, timeout_ms, ptr))


def title_text(h):
    n = u.GetWindowTextLengthW(h)
    buf = ctypes.create_unicode_buffer(n + 2)
    u.GetWindowTextW(h, buf, n + 2)
    return buf.value


def children(parent, cls):
    found = []

    @ENUMPROC
    def cb(h, lp):
        b = ctypes.create_unicode_buffer(128)
        u.GetClassNameW(h, b, 128)
        if b.value.lower() == cls.lower():
            found.append(h)
        return True

    u.EnumChildWindows(parent, cb, 0)
    return found


def kill(names):
    for n in names:
        subprocess.run(["taskkill", "/F", "/IM", n], capture_output=True)


def wait_window(cls, visible=True, timeout=6.0):
    deadline = time.time() + timeout
    while time.time() < deadline:
        h = u.FindWindowW(cls, None)
        if h and (not visible or u.IsWindowVisible(h)):
            return h
        time.sleep(0.04)
    return 0


def wait_until(cond, timeout=3.0, interval=0.03):
    deadline = time.time() + timeout
    while time.time() < deadline:
        if cond():
            return True
        time.sleep(interval)
    return False


def scenario_settings_responsive(tmp):
    """The settings window must stay responsive for the first 2 seconds in 10 cold starts."""
    for run in range(10):
        cfg = os.path.join(tmp, f"cfg-{run}.json")
        kill(["TypeTranslate-dev.exe"])
        time.sleep(0.25)
        app = subprocess.Popen([str(APP), "--config", cfg])
        try:
            sw = wait_window("TypeTranslateSettingsWnd")
            if not sw:
                print(f"FAIL | settings window did not open (run {run + 1})")
                return False
            for _ in range(10):
                time.sleep(0.2)
                if not responsive(sw, 250) or u.IsHungAppWindow(sw):
                    print(f"FAIL | settings window froze within 2s (run {run + 1})")
                    return False
        finally:
            app.terminate()
            kill(["TypeTranslate-dev.exe"])
            time.sleep(0.2)
    print("PASS | settings window responsive over 2s in 10/10 cold starts")
    return True


def frame_scale(hwnd, logical_w):
    rc = wintypes.RECT()
    u.GetWindowRect(hwnd, ctypes.byref(rc))
    return rc.left, rc.top, (rc.right - rc.left) / float(logical_w), rc


def click_logical(hwnd, logical_w, lx, ly):
    left, top, sc, _ = frame_scale(hwnd, logical_w)
    click(left + int(lx * sc), top + int(ly * sc))


def scenario_settings_ui(tmp):
    """Custom glass settings window: paste URL/key, save, verify persisted config."""
    cfg = os.path.join(tmp, "save.json")
    kill(["TypeTranslate-dev.exe"])
    time.sleep(0.3)
    app = subprocess.Popen([str(APP), "--config", cfg])
    try:
        sw = wait_window("TypeTranslateSettingsWnd")
        if not sw:
            print("FAIL | settings window did not open for settings UI test")
            return False
        time.sleep(0.5)
        # API URL field (logical center x=336, y=102)
        click_logical(sw, 560, 336, 102)
        time.sleep(0.2)
        ctrl(ord("A"), after=0.12)
        clip_set("https://paste.example/v1")
        ctrl(ord("V"), after=0.25)
        # API Key field (logical center x=336, y=158)
        click_logical(sw, 560, 336, 158)
        time.sleep(0.2)
        clip_set("sk-regression-2468")
        ctrl(ord("V"), after=0.25)
        alive_ok = responsive(sw, 400)
        # Save button (logical center x=480, y=455)
        click_logical(sw, 560, 480, 455)
        closed = wait_until(lambda: not u.FindWindowW("TypeTranslateSettingsWnd", None), 2.5)
        data = {}
        if os.path.exists(cfg):
            with open(cfg, encoding="utf-8") as f:
                data = json.load(f)
        ok = (closed and alive_ok and data.get("api_url") == "https://paste.example/v1"
              and data.get("api_key") == "sk-regression-2468" and data.get("model") == "deepseek-chat"
              and data.get("hotkey") == "Alt+Q" and app.poll() is None)
        print("PASS | glass settings: paste URL + API key and save persisted" if ok
              else f"FAIL | settings ui: closed={closed} alive={alive_ok} url={data.get('api_url')!r} key={data.get('api_key')!r} model={data.get('model')!r}")
        return ok
    finally:
        app.terminate()
        kill(["TypeTranslate-dev.exe"])
        time.sleep(0.25)


def scenario_panel_price(tmp):
    """Statistics panel opens from startup flag, edits the per-1M token price and hides on Esc."""
    cfg = os.path.join(tmp, "panel.json")
    with open(cfg, "w", encoding="utf-8") as f:
        json.dump({"api_url": "https://api.deepseek.com/chat/completions", "api_key": "k",
                   "model": "deepseek-chat", "hotkey": "Alt+Q", "auto_start": False, "price_per_million": 2.0}, f)
    kill(["TypeTranslate-dev.exe"])
    time.sleep(0.3)
    app = subprocess.Popen([str(APP), "--config", cfg, "--panel"])
    try:
        panel = wait_window("TypeTranslatePanelWnd")
        if not panel:
            print("FAIL | statistics panel did not open")
            return False
        time.sleep(0.5)
        alive_ok = responsive(panel, 400)
        # Price field (panel logical width 420): center (332, 194)
        click_logical(panel, 420, 332, 194)
        time.sleep(0.2)
        ctrl(ord("A"), after=0.12)
        type_text("1.5")
        time.sleep(0.15)
        tap(0x0D)  # Enter commits
        price_ok = wait_until(lambda: _read_price(cfg) == 1.5, 2.0, 0.05)
        still_visible = bool(u.IsWindowVisible(panel))
        # Escape hides the panel.
        kill_ok = False
        ctrl(ord("A"), after=0.05)  # no focus -> harmless
        tap(0x1B)
        kill_ok = wait_until(lambda: not u.IsWindowVisible(panel), 2.0, 0.05)
        ok = alive_ok and price_ok and still_visible and kill_ok and app.poll() is None
        print(f"PASS | stats panel: price edit persisted ({_read_price(cfg)}) and Esc hides panel" if ok
              else f"FAIL | panel: alive={alive_ok} price_ok={price_ok} visible={still_visible} hidden={kill_ok} price={_read_price(cfg)}")
        return ok
    finally:
        app.terminate()
        kill(["TypeTranslate-dev.exe"])
        time.sleep(0.25)


def _read_price(cfg):
    try:
        with open(cfg, encoding="utf-8") as f:
            return json.load(f).get("price_per_million")
    except Exception:
        return None


def scenario_hotkey_notepad(tmp):
    """Alt+Q replaces the selected word in Notepad and restores the clipboard."""
    cfg = os.path.join(tmp, "hotkey.json")
    with open(cfg, "w", encoding="utf-8") as f:
        json.dump({"api_url": "https://api.deepseek.com", "api_key": "", "model": "deepseek-chat",
                   "hotkey": "Alt+Q", "auto_start": False}, f)
    kill(["TypeTranslate-dev.exe", "notepad.exe"])
    time.sleep(0.3)
    clip_set("CLIP-REG-ORIG")
    subprocess.Popen(["notepad.exe"])
    note = wait_window("Notepad", timeout=8.0)
    if not note:
        print("FAIL | Notepad did not open")
        return False
    time.sleep(1.0)
    app = subprocess.Popen([str(APP), "--config", cfg])
    try:
        rc = wintypes.RECT()
        u.GetWindowRect(note, ctypes.byref(rc))
        click((rc.left + rc.right) // 2, (rc.top + rc.bottom) // 2)
        time.sleep(0.4)
        ctrl(ord("A"), after=0.1)
        tap(0x2E)
        time.sleep(0.1)
        type_text("苹果")
        time.sleep(0.2)
        ctrl(ord("A"), after=0.15)
        time.sleep(0.9)
        if u.GetForegroundWindow() != note:
            click((rc.left + rc.right) // 2, (rc.top + rc.bottom) // 2)
            time.sleep(0.3)
            ctrl(ord("A"), after=0.12)
        t0 = time.perf_counter()
        alt_q()
        replaced = wait_until(lambda: "apple" in title_text(note), 3.0, 0.02)
        ms = (time.perf_counter() - t0) * 1000 if replaced else -1
        restored = wait_until(lambda: clip_get() == "CLIP-REG-ORIG", 2.0, 0.05)
        ok = replaced and restored and responsive(note, 500)
        print(f"PASS | Notepad Alt+Q replace 苹果->apple ({ms:.0f} ms) + clipboard restored" if ok
              else f"FAIL | Notepad hotkey: replaced={replaced} title={title_text(note)!r} clip={clip_get()!r}")

        # No selection: Alt+Q must be a silent no-op (the input popup was removed).
        ctrl(ord("A"), after=0.12)
        tap(0x27)  # collapse selection to the end
        time.sleep(0.15)
        clip_set("CLIP-NOSEL")
        before_title = title_text(note)
        alt_q()
        time.sleep(1.2)
        no_popup = not u.FindWindowW("TypeTranslatePopupWnd", None)
        silent_ok = (title_text(note) == before_title and clip_get() == "CLIP-NOSEL" and no_popup
                     and responsive(note, 500))
        print("PASS | no selection: silent no-op, no input popup, clipboard untouched" if silent_ok
              else f"FAIL | no-selection: title={title_text(note)!r} clip={clip_get()!r} popup_absent={no_popup}")
        return ok and silent_ok
    finally:
        app.terminate()
        kill(["TypeTranslate-dev.exe", "notepad.exe"])
        time.sleep(0.2)


def main():
    if sys.platform != "win32":
        print("SKIP | Windows only")
        return 0
    if not APP.exists():
        print(f"FAIL | missing build: {APP}")
        return 1
    u.SetProcessDPIAware()
    tmp = tempfile.mkdtemp(prefix="tt-regression-")
    results = []
    try:
        results.append(scenario_settings_responsive(tmp))
        results.append(scenario_settings_ui(tmp))
        results.append(scenario_panel_price(tmp))
        results.append(scenario_hotkey_notepad(tmp))
    finally:
        kill(["TypeTranslate-dev.exe", "notepad.exe"])
        shutil.rmtree(tmp, ignore_errors=True)
    print(f"SUMMARY | passed={sum(results)}/{len(results)}")
    return 0 if all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
