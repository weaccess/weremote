"""Test guest mode changes with Compose in a temporary project. No containers started."""
import os
from pathlib import Path
import secrets
import shutil
import stat
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
env = {k: v for k, v in os.environ.items() if not k.startswith(('DIRECTORY_', 'COMPOSE_', 'WEREMOTE_'))}
env['COMPOSE_PROJECT_NAME'] = 'guest-config-' + secrets.token_hex(5)

with tempfile.TemporaryDirectory() as folder:
    root = Path(folder)
    for name in ('directory.sh', 'compose.directory.yaml'):
        shutil.copy(ROOT / name, root / name)
    (root / 'infrastructure').symlink_to(ROOT / 'infrastructure')
    config = root / '.env.directory'

    def guests(mode, ok=True, **extra):
        result = subprocess.run(['./directory.sh', 'guests', mode], cwd=root,
                                env={**env, **extra}, capture_output=True, text=True)
        assert (result.returncode == 0) == ok, (mode, result.stderr)
        assert 'test-private' not in result.stderr + result.stdout
        return result.stdout

    basic = 'DB_ROOT=test-private\nDB_APP=test-private\nDIRECTORY_SMTP_PASSWORD="test-private # !"\n'
    config.write_text(basic)
    guests('enable', ok=False)
    assert config.read_text() == basic
    base = basic + 'DIRECTORY_RELAY_HOST=relay.test\nDIRECTORY_ALLOWED_CIDRS=192.0.2.1/32\n# DIRECTORY_GUESTS=true\n'
    config.write_text(base)
    assert '404' in guests('status')
    config.write_text(base + 'export DIRECTORY_GUESTS=false\nDIRECTORY_GUESTS=true\nDIRECTORY_GUEST_TECHNICIANS=false')
    guests('enable')
    guests('enable')
    expected = base + 'DIRECTORY_GUESTS=true\nDIRECTORY_GUEST_TECHNICIANS=true\n'
    assert config.read_text() == expected
    assert stat.S_IMODE(config.stat().st_mode) == 0o600
    assert 'sans compte activés' in guests('status')
    guests('disable', ok=False, DIRECTORY_GUESTS='true')
    assert config.read_text() == expected
    guests('downloads')
    assert 'téléchargements seuls' in guests('status')
    guests('disable')
    assert '404' in guests('status')
    print('PASS: shared port required, no secrets exposed, private settings preserved, guest modes reversible')
