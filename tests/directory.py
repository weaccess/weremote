"""Isolated multi-tenant Compose test. Requires Docker, OpenSSL and Playwright."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection, HTTPSConnection
import json
import os
from pathlib import Path
import secrets
import shutil
import ssl
import subprocess
import tempfile

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
PROJECT = 'directory-test-' + secrets.token_hex(6)


def certificate(folder, label):
    key, cert = folder / (label + '.key'), folder / (label + '.crt')
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes',
                    '-days', '1', '-subj', '/CN=localhost', '-addext',
                    'subjectAltName=IP:127.0.0.1', '-keyout', key, '-out', cert],
                   stderr=subprocess.DEVNULL, check=True)
    for path in (cert, key):
        path.chmod(0o640)
    return cert, key


def check(folder, compose):
    server, _ = certificate(folder, 'server')
    clients = []
    for i in range(4):
        ctx = ssl.create_default_context(cafile=str(server))
        if i:
            ctx.load_cert_chain(*certificate(folder, str(i)))
        clients.append(ctx)
    compose('up', '--build', '-d', '--wait')
    public, private = (int(compose('port', 'weremote', port).split(':')[-1])
                       for port in ('8443', '8080'))

    def key(tenant, action='create'):
        return compose('exec', '-T', 'weremote', '/directory', action, tenant)

    def sql(statement):
        compose('exec', '-T', 'db', 'psql', '-v', 'ON_ERROR_STOP=1', '-U',
                'postgres', '-d', 'weremote', '-c', statement)

    def call(method, path, token='', client=None, body=b''):
        conn = (HTTPConnection('127.0.0.1', private, timeout=5) if client is None else
                HTTPSConnection('127.0.0.1', public, context=clients[client], timeout=5))
        try:
            headers = {'Authorization': 'Bearer ' + token} if token else {}
            conn.request(method, path, body, headers)
            res = conn.getresponse()
            data = res.read()
            return res.status, json.loads(data) if res.status == 200 else None
        finally:
            conn.close()

    def invite(admin):
        status, data = call('POST', '/api/invitations', admin)
        assert status == 200, status
        return data['code']

    def enroll(token, client):
        return call('POST', '/v1/enroll', token, client, b'WIN10-TEST')[0]

    def presence(client):
        return call('POST', '/v1/presence', client=client)[0]

    def devices(admin):
        status, data = call('GET', '/api/devices?tenant=bravo', admin)
        assert status == 200
        return data['devices']

    a, b = key('alpha'), key('bravo')
    assert call('GET', '/api/devices')[0] == 401
    assert call('GET', '/api/devices', a, 1)[0] == 404
    assert presence(1) == 403
    expired = invite(a)
    sql("UPDATE invitations SET expires=now()-interval '1 minute'")
    assert enroll(expired, 1) == 403
    token = invite(a)
    assert enroll(token, 0) == 401
    assert call('GET', '/api/devices', token)[0] == 401
    with ThreadPoolExecutor(max_workers=2) as pool:
        results = list(pool.map(lambda i: enroll(token, i), [1, 2]))
    assert sorted(results) == [201, 403], results
    winner = results.index(201) + 1
    other = 3 - winner
    assert enroll(token, other) == 403
    assert devices(b) == []
    second = invite(b)
    assert enroll(second, winner) == 403
    assert enroll(second, other) == 201
    assert presence(winner) == 204
    alpha, bravo = devices(a), devices(b)
    assert len(alpha) == len(bravo) == 1
    assert alpha[0]['name'] == bravo[0]['name'] == 'WIN10-TEST'
    assert alpha[0]['id'] != bravo[0]['id']
    assert alpha[0]['state'] == 'online' and bravo[0]['state'] == 'offline'
    revoke = '/api/devices/' + alpha[0]['id'] + '/revoke'
    assert call('POST', revoke, b)[0] == 404
    assert presence(winner) == 204
    sql("UPDATE devices SET last_seen=now()-interval '46 seconds'")
    assert devices(a)[0]['state'] == 'offline'
    assert presence(winner) == 204
    pending = invite(b)
    new_b = key('bravo', 'rotate')
    assert call('GET', '/api/devices', b)[0] == 401
    assert enroll(pending, 3) == 403
    assert devices(new_b)[0]['id'] == bravo[0]['id']
    print('PASS: isolation, concurrent enrollment, expiration, lease and rotation')
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM') or shutil.which('chromium'))
        page = browser.new_page()
        page.set_default_timeout(5000)
        page.goto(f'http://127.0.0.1:{private}')
        page.fill('#key', a)
        page.click('#login button')
        page.wait_for_selector('tbody .online')
        assert page.inner_text('#org') == 'alpha'
        page.click('#theme')
        page.click('#invite')
        page.wait_for_selector('#invitation[open]')
        assert len(page.inner_text('#code')) == 64
        page.click('#close')
        page.on('dialog', lambda dialog: dialog.accept())
        page.click('.danger')
        page.wait_for_selector('tbody .revoked')
        page.click('#logout')
        assert page.is_visible('#login') and not page.locator('tbody tr').count()
        browser.close()
    assert presence(winner) == 403 and presence(other) == 204
    compose('restart', 'weremote')
    compose('up', '-d', '--wait', '--no-build')
    # Docker can reassign ephemeral ports after a restart.
    public = int(compose('port', 'weremote', '8443').split(':')[-1])
    assert presence(winner) == 403 and presence(other) == 204
    print('PASS: browser, persistent revocation, unaffected second tenant')


if __name__ == '__main__':
    os.chdir(ROOT)
    (ROOT / '.build').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=ROOT / '.build') as path:
        folder = Path(path)
        folder.chmod(0o750)
        env = dict(os.environ, DB_ROOT=secrets.token_hex(32), DB_APP=secrets.token_hex(32),
                   DIRECTORY_TLS_DIR=path, DIRECTORY_TLS_GID=str(os.getgid()),
                   DIRECTORY_ADMIN_PORT='0', DIRECTORY_PORT='0', DIRECTORY_BIND='127.0.0.1')
        base = ['docker', 'compose', '-p', PROJECT, '-f', 'compose.directory.yaml',
                '-f', 'compose.directory.pem.yaml']
        if env.get('WEREMOTE_BUILD_CA'):
            base.extend(['-f', 'compose.ca.yaml'])

        def docker(*args):
            return subprocess.check_output([*base, *args], env=env, text=True).strip()

        try:
            check(folder, docker)
        finally:
            docker('down', '--volumes')
