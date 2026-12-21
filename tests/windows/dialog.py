"""Drive only the native WeRemote dialog spawned on the disposable CI runner."""
import ctypes as c
from ctypes import wintypes as w
import hashlib
from pathlib import Path
import re
import subprocess
import sys
import time

user = c.WinDLL("user32", use_last_error=True)
user.GetDlgItem.restype = w.HWND
user.GetDlgItem.argtypes = [w.HWND, c.c_int]
user.GetWindowThreadProcessId.argtypes = [w.HWND, c.POINTER(w.DWORD)]
user.SendMessageW.argtypes = [w.HWND, w.UINT, w.WPARAM, w.LPARAM]
user.IsWindowVisible.argtypes = [w.HWND]
user.IsWindowEnabled.argtypes = [w.HWND]


def wait(test, label):
    end = time.monotonic() + 8
    while time.monotonic() < end:
        if test():
            return
        time.sleep(0.05)
    raise RuntimeError(label)


def dialog(register, video=False):
    proc = subprocess.Popen([sys.argv[1], "--weremote-video-test" if video else "--weremote"])
    hwnd = None

    @c.WINFUNCTYPE(w.BOOL, w.HWND, w.LPARAM)
    def find(window, _):
        nonlocal hwnd
        pid = w.DWORD()
        user.GetWindowThreadProcessId(window, c.byref(pid))
        if pid.value == proc.pid and user.GetDlgItem(window, 7 if video else 6101):
            hwnd = window
            return False
        return True

    def found():
        user.EnumWindows(find, 0)
        return hwnd and user.IsWindowVisible(hwnd)

    def item(control):
        return user.GetDlgItem(hwnd, control)

    def visible(control):
        return user.IsWindowVisible(item(control))

    def click(control):
        wait(lambda: visible(control) and user.IsWindowEnabled(item(control)), f"button {control}")
        user.SendMessageW(item(control), 0xF5, 0, 0)  # BM_CLICK

    def fill(control, value):
        buf = c.create_unicode_buffer(value)
        assert user.SendMessageW(item(control), 0x0C, 0, c.addressof(buf))  # WM_SETTEXT

    try:
        wait(found, 'dialog')
        if video:
            click(7)  # IDNO. No desktop capture on the CI worker.
            assert proc.wait(timeout=8) == 0
            return
        assert visible(6117)
        if register:
            assert visible(6102) and user.SendMessageW(item(6102), 0xD2, 0, 0)  # EM_GETPASSWORDCHAR
            fill(6101, sys.argv[2])
            fill(6102, 'a' * 64)
            click(6103)
            wait(lambda: visible(6104), 'enrollment')
        else:
            assert not visible(6102)
            click(6104)
            wait(lambda: visible(6113), 'available')
            user.SendMessageW(hwnd, 0x10, 0, 0)  # close to tray
            wait(lambda: not user.IsWindowVisible(hwnd) or user.IsIconic(hwnd), 'background')
            wait(lambda: visible(6107) and not user.IsIconic(hwnd), 'incoming request')
            assert not visible(6106) and not visible(6118)
            for control in (6119, 6120):
                assert visible(control) and not user.SendMessageW(item(control), 0xF0, 0, 0)
                click(control)
                assert user.SendMessageW(item(control), 0xF0, 0, 0) == 1
            click(6107)
            wait(lambda: visible(6118), 'device code')
            assert all(not user.IsWindowEnabled(item(i)) for i in (6119, 6120))
            token = c.create_unicode_buffer(16)
            user.SendMessageW(item(6118), 0x0D, len(token), c.addressof(token))
            assert re.fullmatch(r'[0-9A-HJKMNP-TV-Z]{3}-[0-9A-HJKMNP-TV-Z]{3}', token.value)
            proof = hashlib.sha256((sys.argv[4] + token.value.replace('-', '')).encode()).hexdigest()
            Path(sys.argv[3]).write_text(proof, encoding='ascii')
            wait(lambda: visible(6108) and not visible(6118), 'approval')
            time.sleep(2)  # let the TLS test server observe the authenticated upgrade
            click(6108)
            wait(lambda: not visible(6108), 'withdrawal')
            click(2)
            wait(lambda: not user.IsWindowVisible(hwnd) or user.IsIconic(hwnd), 'hide')
            subprocess.run([sys.argv[1], "--weremote"], check=True, timeout=5)
            wait(lambda: visible(6113) and not user.IsIconic(hwnd), 'restore existing window')
        click(2 if register else 6113)
        assert proc.wait(timeout=8) == 0
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()


dialog(False, video=True)
dialog(True)
dialog(False)
