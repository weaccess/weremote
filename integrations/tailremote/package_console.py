"""Import a verified WeRemote Windows CI artifact into the offline controller build."""
import argparse
import hashlib
import io
import json
import re
from pathlib import Path, PurePosixPath
import zipfile

HERE = Path(__file__).resolve().parent
WEB = HERE.parents[1] / 'cmd/directory/web'


def extract(data, digest):
    if 'sha256:' + hashlib.sha256(data).hexdigest() != digest:
        raise ValueError('Artifact differs from the GitHub Actions digest')
    with zipfile.ZipFile(io.BytesIO(data)) as artifact:
        manifest, = (n for n in artifact.namelist() if n.endswith('/build.json') or n == 'build.json')
        info = json.loads(artifact.read(manifest))
        if (info['revision'] != (HERE / 'windows-revision').read_text().strip() or
                info['repository'] != 'https://github.com/weaccess/tailremote.git'):
            raise ValueError('Unexpected Windows source or revision')
        msi = artifact.read(str(PurePosixPath(manifest).with_name('WeRemote-x64.msi')))
        if not msi.startswith(bytes.fromhex('d0cf11e0a1b11ae1')):
            raise ValueError('Invalid Windows installer')
        # WiX stores the product version separately from TailRemote's version.
        version, = re.findall(rb'ProductVersion([0-9]+\.[0-9]+\.[0-9]+)UpgradeCode', msi)
        raw = artifact.read(str(PurePosixPath(manifest).with_name(info['package'])))
    if hashlib.sha256(raw).hexdigest() != info['sha256']:
        raise ValueError('Invalid package digest')
    with zipfile.ZipFile(io.BytesIO(raw)) as archive:
        exe = archive.read('TailRemote/TailRemote.exe')
        notices = archive.read('TailRemote/THIRD_PARTY_LICENSES.md')
        if not exe.startswith(b'MZ') or archive.testzip() is not None:
            raise ValueError('Invalid Windows archive')
        # Both editions share the same filename. Check the revision sent by
        # the WeRemote client, not just the metadata of the surrounding ZIP.
        header = f"X-WeRemote-Revision: {info['revision']}\r\n".encode('utf-16le')
        if header not in exe:
            raise ValueError('Windows client does not announce the expected WeRemote revision')
        if archive.read('TailRemote/LICENSE').replace(b'\r\n', b'\n').strip() != (WEB / 'LICENSE').read_bytes().strip():
            raise ValueError('Check the updated license before distributing')
    (WEB / 'WeRemote-x64.msi').write_bytes(msi)
    (WEB / 'TailRemote.exe').write_bytes(exe)
    (WEB / 'THIRD_PARTY_LICENSES.md').write_bytes(notices.replace(b'\r\n',b'\n'))
    meta = dict(revision=info['revision'], version=info['version'], packageVersion=version.decode('ascii'),
                installerSha256=hashlib.sha256(msi).hexdigest(),
                sha256=hashlib.sha256(exe).hexdigest(), artifact=digest)
    (WEB / 'windows.json').write_text(json.dumps(meta, indent=2) + '\n')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('artifact', type=Path)
    parser.add_argument('digest', help='sha256:... reported by the successful CI job')
    args = parser.parse_args()
    extract(args.artifact.read_bytes(), args.digest)
