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

    def call(method, path, token='', client=None, body=b'', extra=None):
        conn = (HTTPConnection('127.0.0.1', private, timeout=5) if client is None else
                HTTPSConnection('127.0.0.1', public, context=clients[client], timeout=5))
        try:
            headers = {'Authorization': 'Bearer ' + token} if token else {}
            headers.update(extra or {})
            conn.request(method, path, body, headers)
            res = conn.getresponse()
            data = res.read()
            return res.status, json.loads(data) if res.status == 200 else res.headers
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
    requests = '/api/devices/' + alpha[0]['id'] + '/requests'

    def ready():
        status, headers = call('POST', '/v1/availability', client=winner)
        assert status == 204 and headers.get('X-WeRemote-Organization') == 'alpha'
        return headers.get('X-WeRemote-Request'), headers.get('X-WeRemote-State')

    def decision(req, client=winner, approve=True):
        return call('POST', '/v1/approve' if approve else '/v1/decline', client=client, extra={
            'X-WeRemote-Request': req['id'], 'X-WeRemote-Code': req['pin']})[0]

    assert call('POST', requests, a)[0] == 409  # CLI presence only
    assert ready() == (None, None)
    assert call('POST', requests, new_b)[0] == 409
    with ThreadPoolExecutor(max_workers=2) as pool:
        attempts = list(pool.map(lambda _: call('POST', requests, a), range(2)))
    assert sorted(x[0] for x in attempts) == [200, 409]
    req = next(body for status, body in attempts if status == 200)
    assert ready() == (req['id'], 'pending')
    assert decision(req, other) == 409
    assert call('POST', requests + '/' + req['id'] + '/cancel', new_b)[0] == 404
    assert decision({**req, 'pin': '000001' if req['pin'] == '000000' else '000000'}) == 409
    assert decision(req) == 409
    assert devices(a)[0]['decision'] == 'declined'
    req = call('POST', requests, a)[1]
    assert decision(req, approve=False) == 204 and decision(req) == 409
    req = call('POST', requests, a)[1]
    assert decision(req) == 204 and ready() == (req['id'], 'approved')
    assert decision(req) == 409
    assert decision(req, approve=False) == 204
    assert devices(a)[0]['decision'] == 'withdrawn'
    req = call('POST', requests, a)[1]
    sql("UPDATE devices SET decision_until=now() WHERE tenant='alpha'")
    assert decision(req) == 409 and ready() == (None, None)
    req = call('POST', requests, a)[1]
    assert decision(req) == 204
    sql("UPDATE devices SET ready_until=now() WHERE tenant='alpha'")
    assert ready() == (None, None)
    assert devices(a)[0]['decision'] == 'expired'
    req = call('POST', requests, a)[1]
    assert call('POST', '/v1/unavailable', client=winner)[0] == 204
    assert decision(req) == 409 and not devices(a)[0]['available']
    ready()
    req = call('POST', requests, a)[1]
    a = key('alpha', 'rotate')
    assert decision(req) == 409
    assert ready() == (None, None)
    print('PASS: consent isolation, one-time code, refusal, withdrawal, expiry, disconnect and rotation')
    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM') or shutil.which('chromium'))
        page = browser.new_page()
        page.clock.install()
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
        if os.getenv('WEREMOTE_CONTROL_TEST'):
            from websockets.sync.client import connect
            from websockets.exceptions import ConnectionClosed, InvalidStatus
            import socket
            import threading

            cap = {'X-WeRemote-Capability': 'control-v1'}
            assert call('POST', '/v1/availability', client=winner, extra=cap)[0] == 204
            page.reload()
            page.fill('#key', a)
            page.click('#login button')
            page.wait_for_selector('.connect')
            page.evaluate("""() => {
                window.messages = []
                const send = RTCDataChannel.prototype.send
                RTCDataChannel.prototype.send = function(data) {
                  window.messages.push([this.label, new Uint8Array(data)[0]])
                  return send.call(this, data)
                }
            }""")
            page.click('.connect')
            page.wait_for_selector('#pin:visible')
            _, headers = call('POST', '/v1/availability', client=winner, extra=cap)
            assert headers['X-WeRemote-Mode'] == 'control'
            rid = headers['X-WeRemote-Request']
            path = '/api/devices/' + alpha[0]['id'] + '/control/' + rid
            url = f'wss://127.0.0.1:{public}/v1/control/{rid}'

            def forbidden(client):
                try:
                    with connect(url, ssl=clients[client], proxy=None):
                        raise AssertionError('unexpected upgrade')
                except InvalidStatus as e:
                    assert e.response.status_code == 403

            forbidden(winner)
            assert decision({'id': rid, 'pin':page.inner_text('#pin')}) == 409
            status, approval = call('POST', '/v1/approve', client=winner, extra={
                **cap, 'X-WeRemote-Request':rid, 'X-WeRemote-Code':page.inner_text('#pin')})
            assert status == 204 and approval['X-WeRemote-Mode'] == 'control'
            forbidden(other)
            with connect(url, ssl=clients[winner], proxy=None, compression=None, close_timeout=1) as ws:
                forbidden(winner)
                assert call('GET', path, new_b)[0] == 404
                assert call('GET', path, a)[0] == 404
                offer = ws.recv(timeout=9)
                assert 'candidate:' not in offer
                with subprocess.Popen(['./probe'], cwd=ROOT / '.build', stdin=subprocess.PIPE, stdout=subprocess.PIPE) as probe:
                    try:
                        probe.stdin.write(offer.encode())
                        probe.stdin.close()
                        answer = probe.stdout.read(int(probe.stdout.readline())).decode()
                        host = next(line.split() for line in answer.splitlines() if line.startswith('a=candidate:'))
                        assert host[4] == '127.0.0.1'
                        with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as udp:
                            udp.connect((host[4], int(host[5])))
                            udp.settimeout(0.25)
                            ended = threading.Event()

                            def receive():
                                try:
                                    for data in ws:
                                        udp.send(data)
                                except ConnectionClosed:
                                    pass
                                finally:
                                    ended.set()

                            def send():
                                while not ended.is_set():
                                    try:
                                        ws.send(udp.recv(2048))
                                    except TimeoutError:
                                        pass
                                    except (OSError, ConnectionClosed):
                                        break

                            ws.send(answer)
                            threading.Thread(target=receive, daemon=True).start()
                            threading.Thread(target=send, daemon=True).start()
                            for _ in range(120):
                                if page.evaluate("document.querySelector('video').videoWidth > 0"):
                                    break
                                page.wait_for_timeout(100)
                            else:
                                raise AssertionError(page.text_content('#viewerStatus'))
                            page.wait_for_timeout(500)
                            page.click('video')
                            page.keyboard.press('a')
                            assert page.evaluate('[1,2,3,5,6].every(t => messages.some(([label,b]) => b===t))')
                            assert decision({'id':rid,'pin':''}, approve=False) == 204
                            assert ended.wait(3)
                            page.wait_for_selector('#viewer',state='hidden')
                            print('PASS: authenticated control, native TailRTC video, pointer and key events, local stop')
                    finally:
                        probe.terminate()
            ready()
            page.reload()
            page.fill('#key', a)
            page.click('#login button')
        page.click('.request')
        page.wait_for_selector('#pin:visible')
        rid, state = ready()
        assert state == 'pending'
        assert decision({'id': rid, 'pin': page.inner_text('#pin')}) == 204
        page.wait_for_selector('#requestTitle:has-text("Accord temporaire donné")')
        assert page.inner_text('#pin') == ''
        page.click('#cancelRequest')
        page.wait_for_selector('#requestTitle:has-text("annulée")')
        assert ready() == (None, None)
        page.click('#cancelRequest')
        page.click('.request')
        page.wait_for_selector('#pin:visible')
        req = {'id': ready()[0], 'pin': page.inner_text('#pin')}
        page.context.set_offline(True)
        page.clock.fast_forward(61000)
        assert page.is_hidden('#pin') and not page.text_content('#pin')
        page.context.set_offline(False)
        page.on('dialog', lambda dialog: dialog.accept())
        page.click('.danger')
        page.wait_for_selector('tbody .revoked')
        assert decision(req) == 409
        assert call('POST', '/v1/availability', client=winner)[0] == 403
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
