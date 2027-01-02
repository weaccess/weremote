"""Drive only the native WeRemote dialog spawned on the disposable CI runner."""
import ctypes as c
from ctypes import wintypes as w
import base64
import hashlib
from pathlib import Path
import re
import subprocess
import sys
import time
import winreg

user = c.WinDLL("user32", use_last_error=True)
user.FindWindowExW.restype = w.HWND
user.FindWindowExW.argtypes = [w.HWND, w.HWND, w.LPCWSTR, w.LPCWSTR]
user.GetWindowLongW.argtypes = [w.HWND, c.c_int]
user.GetDlgItem.restype = w.HWND
user.GetDlgItem.argtypes = [w.HWND, c.c_int]
user.GetWindowThreadProcessId.argtypes = [w.HWND, c.POINTER(w.DWORD)]
user.SendMessageW.argtypes = [w.HWND, w.UINT, w.WPARAM, w.LPARAM]
user.PostMessageW.argtypes = user.SendMessageW.argtypes
user.IsWindowVisible.argtypes = [w.HWND]
user.IsWindowEnabled.argtypes = [w.HWND]
user.IsIconic.argtypes = [w.HWND]
user.ShowWindow.argtypes = [w.HWND, c.c_int]


def wait(test, label):
    end = time.monotonic() + 8
    while time.monotonic() < end:
        if test():
            return
        time.sleep(0.05)
    raise RuntimeError(label)


def check_version(root, pid):
    # Exercise the actual focus event and the two former update notifications.
    for msg in (0x0007, 0x8000 + 20, 0x8000 + 21):
        user.SendMessageW(root, msg, 0, 0)
    script = r"""
    $ErrorActionPreference = 'Stop'
    Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
    $window = [Windows.Automation.AutomationElement]::FromHandle([IntPtr]$handle)
    $filter = [Windows.Automation.PropertyCondition]::new(
        [Windows.Automation.AutomationElement]::AutomationIdProperty, 'FooterVersion')
    $footer = $window.FindFirst([Windows.Automation.TreeScope]::Children, $filter)
    $expected = 'v' + (Get-Process -Id $clientPid).MainModule.FileVersionInfo.FileVersion
    if (!$footer -or $footer.Current.Name -ne $expected -or $footer.Current.IsOffscreen -or
        $footer.Current.ControlType -ne [Windows.Automation.ControlType]::Text -or
        $footer.Current.IsKeyboardFocusable -or $footer.Current.BoundingRectangle.Width -le 26) {
        throw "Expected a visible, read-only WeRemote version label $expected"
    }
    """
    subprocess.run(['powershell.exe', '-NoProfile', '-NonInteractive', '-Command',
                    f'$handle={root}; $clientPid={pid};' + script], check=True, timeout=12)


def dialog(register):
    # The runner can expose its temp directory under an 8.3 alias.
    exe = Path(sys.argv[1]).resolve(strict=True)
    proc = subprocess.Popen([str(exe)])
    root = hwnd = None

    @c.WINFUNCTYPE(w.BOOL, w.HWND, w.LPARAM)
    def find(window, _):
        nonlocal root, hwnd
        pid = w.DWORD()
        user.GetWindowThreadProcessId(window, c.byref(pid))
        child = user.FindWindowExW(window, None, '#32770', None) if pid.value == proc.pid else None
        if child and user.GetDlgItem(child, 6101):
            root, hwnd = window, child
            return False
        return True

    def found():
        user.EnumWindows(find, 0)
        return hwnd and user.IsWindowVisible(hwnd)

    def check_directory_only():
        # Upstream 2.4 enables its LAN server by default without Tailscale.
        # Check only our own client on the disposable Windows runner.
        output = subprocess.check_output(['netstat', '-ano', '-p', 'tcp'], timeout=5)
        for line in output.splitlines():
            fields = line.split()
            if len(fields) == 5 and fields[-1] == str(proc.pid).encode():
                assert fields[3] != b'LISTENING' and not fields[2].endswith(b':0'), 'unexpected TCP listener'

    def item(control):
        return user.GetDlgItem(hwnd, control)

    def visible(control):
        return user.IsWindowVisible(item(control))

    def status():
        label = c.create_unicode_buffer(160)
        user.SendMessageW(item(6105), 0x0D, len(label), c.addressof(label))
        return label.value

    def click(control):
        wait(lambda: visible(control) and user.IsWindowEnabled(item(control)), f"button {control}")
        user.SendMessageW(item(control), 0xF5, 0, 0)  # BM_CLICK

    def checked(control):
        return user.SendMessageW(item(control), 0xF0, 0, 0) == 1  # BM_GETCHECK

    def fill(control, value):
        buf = c.create_unicode_buffer(value)
        assert user.SendMessageW(item(control), 0x0C, 0, c.addressof(buf))  # WM_SETTEXT

    try:
        wait(found, 'dialog')
        assert not item(6117)
        if register is True:
            check_version(root, proc.pid)
        def activate(control):
            user.SendMessageW(root, 0x8000 + 22, control, 0)  # panel UI Automation
        activate(21)  # legacy LAN tab must be inert
        assert user.IsWindowVisible(hwnd)
        activate(20)
        assert user.IsWindowVisible(hwnd)
        if register == 'attended':
            # Quit left the switch on. A transient failure at startup must
            # retry without giving this passwordless client any control grant.
            wait(lambda: 'Nouvelle tentative' in status(), 'temporary startup failure')
            wait(lambda: status().startswith('En ligne'), 'attended automatic reconnect')
            assert visible(6113) and not visible(6107) and not visible(6118)
            activate(35)
            wait(lambda: visible(6127) and user.IsWindowEnabled(item(6127)), 'explicit stop')
            user.SendMessageW(root, 0x10, 0, 0)
            assert proc.wait(timeout=8) == 0
            return
        if register is None:
            assert visible(6127) and not visible(6113), 'switch off lost on restart'
            # Refusing the reset preserves the identity. Confirming returns
            # to the enrollment form, even when the directory is offline.
            def confirmation():
                popup = user.FindWindowExW(None, None, '#32770', 'WeRemote · Réinitialiser')
                pid = w.DWORD()
                if popup:
                    user.GetWindowThreadProcessId(popup, c.byref(pid))
                return popup if pid.value == proc.pid else None
            for answer in (7, 6):  # IDNO, IDYES
                wait(lambda: visible(6127) and user.IsWindowEnabled(item(6127)), 'reset available')
                assert user.PostMessageW(item(6127), 0xF5, 0, 0)
                wait(confirmation, 'local reset confirmation')
                user.SendMessageW(user.GetDlgItem(confirmation(), answer), 0xF5, 0, 0)
                wait(lambda: not confirmation(), 'reset decision')
            wait(lambda: visible(6102) and visible(6103), 'new invitation')
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, r"Software\WeRemote\TailRemote") as profile:
                for name in ('Identity', 'Grant', 'AvailableGrant', 'PasswordSharing'):
                    try:
                        winreg.QueryValueEx(profile, name)
                        raise AssertionError('stale enrollment after reset')
                    except FileNotFoundError:
                        pass
            user.SendMessageW(root, 0x10, 0, 0)
            assert proc.wait(timeout=8)==0
            return
        if register:
            # Exercise the actual footer control in the disposable user's profile.
            with winreg.CreateKey(winreg.HKEY_CURRENT_USER, r"Software\Microsoft\Windows\CurrentVersion\Run") as run:
                def startup():
                    try:
                        return winreg.QueryValueEx(run, "WeRemote")[0]
                    except FileNotFoundError:
                        return None

                assert startup() is None
                activate(13)
                launch = re.fullmatch(r'"([^"]+)" --tray', startup() or '')
                assert launch and Path(launch[1]).samefile(exe), 'wrong executable or flags at login'
                activate(13)
                assert startup() is None
            assert visible(6102) and user.SendMessageW(item(6102), 0xD2, 0, 0)  # EM_GETPASSWORDCHAR
            assert not item(6130)
            def server():
                value = c.create_unicode_buffer(272)
                user.SendMessageW(item(6101), 0x0D, len(value), c.addressof(value))
                return value.value
            def invite(origin):
                payload=origin.encode('ascii')+b'\0'+bytes.fromhex('a'*64)
                return 'WR2-'+base64.urlsafe_b64encode(payload).decode('ascii').rstrip('=')
            def locked():
                assert user.GetWindowLongW(item(6101), -16) & 0x800  # ES_READONLY
                before=server()
                user.SendMessageW(item(6101), 0x102, ord('x'), 0)  # WM_CHAR
                assert server()==before
            assert server()=='' and not user.IsWindowEnabled(item(6103))
            locked()
            for malformed in ('a'*64, 'WR1|windows|'+'a'*64+'|https://example.test',
                              invite('https://bad.test@evil.test'),invite('http://bad.test')):
                fill(6102, malformed)
                assert server()=='' and not user.IsWindowEnabled(item(6103))
            fill(6102,invite('https://directory.customer.test:8443'))
            assert server() == 'directory.customer.test:8443' and user.IsWindowEnabled(item(6103))
            locked()
            def confirm_server():
                popup = user.FindWindowExW(None, None, '#32770', 'WeRemote · Vérifier le serveur')
                pid = w.DWORD()
                if popup:
                    user.GetWindowThreadProcessId(popup, c.byref(pid))
                return popup if pid.value == proc.pid else None
            for answer in (7, 6):
                if answer == 6:
                    fill(6102, "")
                    assert server()=='' and not user.IsWindowEnabled(item(6103))
                    locked()
                    fill(6102, invite('https://'+sys.argv[2]))
                    assert server()==sys.argv[2]
                assert user.PostMessageW(item(6103), 0xF5, 0, 0)
                wait(confirm_server, 'server confirmation')
                user.SendMessageW(user.GetDlgItem(confirm_server(), answer), 0xF5, 0, 0)
                wait(lambda: not confirm_server(), 'server decision')
            wait(lambda: visible(6122), 'enrollment')
            for control in (6122, 6124):
                assert user.SendMessageW(item(control), 0xD2, 0, 0)
                fill(control, "Disposable-test-719!")
            click(6125)
            wait(lambda: visible(6126), 'password configured')
            activate(35)
            wait(lambda: visible(6113) and status().startswith('En ligne'), 'password availability')
            assert all(visible(i) and not checked(i) for i in (6131, 6132))
            click(6131)
            assert checked(6131) and not checked(6132)
            click(6132)
            click(6131)
            assert not checked(6131) and checked(6132)
            click(6131)
            assert checked(6131) and checked(6132)
            check_directory_only()
        else:
            assert not visible(6102)
            wait(Path(sys.argv[3] + '.automatic').exists, 'automatic password session after restart')
            # The WebSocket may open before render() finishes switching from
            # saved preferences to the read-only controls of this session.
            wait(lambda: visible(6108) and user.IsWindowEnabled(item(6108)), 'automatic session controls')
            assert all(not visible(i) for i in (6131, 6132))
            assert all(visible(i) and checked(i) and not user.IsWindowEnabled(item(i)) for i in (6119, 6120))
            click(6108)
            wait(lambda: visible(6113) and visible(6131), 'automatic availability after withdrawal')
            assert checked(6131) and checked(6132)
            marker = Path(sys.argv[3] + '.poll')
            wait(marker.exists, 'delayed background renewal')
            try:
                # Repaint while HTTPS is pending. A greyed-out WrToggle
                # ignores activation, even when the previous frame was blue.
                user.SendMessageW(root, 0x0113, 1, 0)  # WM_TIMER, panel refresh
                activate(35)
                assert status() == 'Arrêt en cours…', 'toggle disabled during renewal'
            finally:
                marker.unlink(missing_ok=True)
            wait(lambda: visible(6126), 'saved password after restart')
            assert not visible(6107) and not visible(6129), 'late request survived stop'
            click(6126)
            wait(lambda: not visible(6126), 'password removed')
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, r"Software\WeRemote\TailRemote") as profile:
                try:
                    winreg.QueryValueEx(profile, 'PasswordSharing')
                    raise AssertionError('stale sharing permissions after password removal')
                except FileNotFoundError:
                    pass
            activate(35)
            wait(lambda: visible(6113) and status().startswith('En ligne'), 'available')
            user.SendMessageW(root, 0x10, 0, 0)  # close to tray
            wait(lambda: not user.IsWindowVisible(hwnd) or user.IsIconic(root), 'background')
            wait(lambda: visible(6107) and not user.IsIconic(root), 'incoming request')
            def technician():
                label = c.create_unicode_buffer(300)
                user.SendMessageW(item(6129), 0x0D, len(label), c.addressof(label))
                return label.value
            assert visible(6129) and technician() == 'Technicien : support@example.org'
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
            # Exercise the actual minimize button while the control socket is open.
            time.sleep(0.5)
            activate(28)
            wait(lambda: user.IsIconic(root), 'minimize')
            time.sleep(1)
            assert user.IsIconic(root) and user.IsWindowVisible(root)
            check_directory_only()
            user.ShowWindow(root, 9)  # SW_RESTORE
            wait(lambda: visible(6108) and not user.IsIconic(root), 'restore during sharing')
            user.SendMessageW(root, 0x10, 0, 0)
            wait(lambda: not user.IsWindowVisible(hwnd) or user.IsIconic(root), 'close during sharing')
            time.sleep(0.5)
            subprocess.run([sys.argv[1]], check=True, timeout=5)
            wait(lambda: visible(6108) and not user.IsIconic(root), 'restore after closing')
            title = c.create_unicode_buffer(96)
            user.SendMessageW(root, 0x0D, len(title), c.addressof(title))
            assert title.value == "WeRemote · Partage en cours"
            assert visible(6129) and technician() == 'Technicien : support@example.org'
            click(6108)
            wait(lambda: not visible(6108), 'withdrawal')
            assert not visible(6129) and not technician()
            user.SendMessageW(root, 0x10, 0, 0)
            wait(lambda: not user.IsWindowVisible(hwnd) or user.IsIconic(root), 'hide')
            subprocess.run([sys.argv[1], "--weremote"], check=True, timeout=5)
            wait(lambda: visible(6113) and not user.IsIconic(root), 'restore existing window')
        click(6113)
        assert proc.wait(timeout=8) == 0
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()


dialog(True)
dialog(False)
dialog('attended')
dialog(None)
