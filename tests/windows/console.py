"""Supply a synthetic code through a private Win32 console, via tailremote.com."""
import ctypes as c
from ctypes import wintypes as w
from pathlib import Path
import subprocess
import sys
import time

# Only this short-lived child has a new console. Never write into a caller's terminal.
if len(sys.argv) == 2:
    subprocess.run([sys.executable, __file__, sys.argv[1], '--child'],
                   creationflags=subprocess.CREATE_NEW_CONSOLE, check=True, timeout=20)
    sys.exit(0)

assert len(sys.argv) == 3 and sys.argv[2] == '--child'
kernel = c.WinDLL('kernel32', use_last_error=True)
kernel.CreateFileW.restype = w.HANDLE
kernel.CreateFileW.argtypes = [w.LPCWSTR, w.DWORD, w.DWORD, w.LPVOID, w.DWORD, w.DWORD, w.HANDLE]
handle = w.HANDLE(kernel.CreateFileW('CONIN$', 0xc0000000, 3, None, 3, 0, None))
pids = (w.DWORD * 8)()
if kernel.GetConsoleProcessList(pids, 8) != 1:
    raise RuntimeError('Expected an isolated console')


class Key(c.Structure):
    _fields_ = [('kind', w.WORD), ('down', w.BOOL), ('repeat', w.WORD),
                ('key', w.WORD), ('scan', w.WORD), ('char', w.WCHAR), ('state', w.DWORD)]


def mode():
    result = w.DWORD()
    if not kernel.GetConsoleMode(handle, c.byref(result)):
        raise c.WinError(c.get_last_error())
    return result.value


initial = mode()
echo = 4
assert initial & echo
launcher = Path(sys.argv[1]).with_name('tailremote.com')
proc = subprocess.Popen([launcher, 'weremote', 'enroll', '127.0.0.1:1'])
deadline = time.monotonic() + 6
while mode() & echo:
    if proc.poll() is not None or time.monotonic() > deadline:
        raise RuntimeError('No masked prompt')
    time.sleep(0.05)
time.sleep(0.6)
assert proc.poll() is None and not mode() & echo
# Invalid length avoids any network operation or identity creation.
events = [Key(1, down, 1, vk, 0, ch, 0) for vk, ch in [(65, 'a'), (13, '\r')] for down in (1, 0)]
written = w.DWORD()
if not kernel.WriteConsoleInputW(handle, (Key * len(events))(*events), len(events), c.byref(written)):
    raise c.WinError(c.get_last_error())
assert written.value == len(events)
assert proc.wait(timeout=5) == 1
assert mode() == initial
