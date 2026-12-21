"""Isolated multi-tenant Compose test. Requires Docker, OpenSSL and Playwright."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection, HTTPSConnection
import hashlib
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
    path = '/api/devices/' + alpha[0]['id']
    change = json.dumps({'details': {'alias':'<Écran>', 'site':'Lyon', 'group':'Compta'}}).encode()
    assert call('PATCH',path,b,body=change)[0]==404
    assert call('PATCH',path,a,body=b'{"tenant":"bravo"}')[0]==400
    assert call('PATCH',path,a,body=change)[0]==204
    assert call('PATCH',path,a,body=b'{"favorite":true}')[0]==204
    row=devices(a)[0]
    assert row['favorite'] and row['site']=='Lyon' and row['group']=='Compta' and row['alias']=='<Écran>'
    assert not devices(b)[0]['site'] and not devices(b)[0]['favorite']
    assert call('GET','/api/history',a)==(200,[])
    print('PASS: tenant isolation of shared site, group, favorite and alias')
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
    control = '/api/devices/' + alpha[0]['id'] + '/control'
    cap = {'X-WeRemote-Capability': 'control-v2'}
    code = 'G7SZ01'

    def share(rid, client=winner):
        return call('POST', '/v1/share', client=client, extra={
            **cap, 'X-WeRemote-Request': rid,
            'X-WeRemote-Code-Hash': hashlib.sha256((rid+code).encode()).hexdigest()})[0]

    assert call('POST', control, a)[0] == 409
    assert call('POST', '/v1/availability', client=winner, extra=cap)[0] == 204
    for wrong in (True, False):
        status, req = call('POST', control, a)
        assert status == 200 and not req['pin']
        rid = req['id']
        unlock = control + '/' + rid + '/unlock'
        creds = {'X-WeRemote-Viewer': req['ticket'], 'X-WeRemote-Code':code}
        assert call('POST', unlock, a, extra=creds)[0] == 409
        assert share(rid, other) == 409 and share(rid) == 204
        assert share(rid) == 409 and devices(a)[0]['decision']=='confirming'
        assert decision({'id':rid,'pin':'123456'}) == 409
        assert call('POST', unlock, new_b, extra=creds)[0] == 409
        assert call('POST', unlock, a, extra={**creds, 'X-WeRemote-Viewer':'1'*64})[0] == 409
        if wrong:
            assert call('POST', unlock, a, extra={**creds,'X-WeRemote-Code':'ABC123'})[1]['decision']=='invalid'
        else:
            sql("UPDATE devices SET decision_until=now() WHERE tenant='alpha'")
        assert call('POST', unlock, a, extra=creds)[0] == 409
    ready()
    print('PASS: request-bound device codes, tenant isolation, single use and expiry')
    password_path = '/api/devices/' + alpha[0]['id'] + '/password'
    secret = b'Disposable-719!browser'
    def password_config(value):
        return call('POST','/v1/password',client=winner,body=value)
    assert password_config(secret)[0] == 409  # cannot opt in while available
    assert call('POST','/v1/unavailable',client=winner)[0] == 204
    assert password_config(b'short')[0] == 400
    assert call('POST','/v1/password',client=3,body=secret)[0] == 409
    status,headers=password_config(secret)
    assert status==204
    grant=headers['X-WeRemote-Grant']
    opted={**cap,'X-WeRemote-Grant':grant}
    assert call('POST','/v1/availability',client=winner,extra=cap)[0]==204
    assert call('POST',password_path,a,body=secret)[0]==409
    assert call('POST','/v1/availability',client=winner,extra=opted)[0]==204
    assert devices(a)[0]['password'] and not devices(new_b)[0].get('password')
    assert call('POST',password_path,new_b,body=secret)[0]==409
    assert call('POST',password_path,body=secret)[0]==401
    assert call('POST',password_path,a,body=secret+b'wrong')[0]==403
    assert call('POST',password_path,a,body=secret)[0]==409
    sql("UPDATE devices SET password_next=now() WHERE tenant='alpha'")
    print('PASS: password opt-in, tenant checks, wrong password and rate limiting')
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
        assert page.inner_text('.machine strong')=='<Écran>'
        page.click('#theme')
        assert page.get_attribute('html','data-theme')=='dark'
        page.click('[data-scope=favorites]')
        page.click('tbody .fav')
        page.wait_for_selector('#empty:visible')
        page.click('[data-scope=all]')
        page.click('#organize')
        page.fill('#alias','Accueil')
        page.click('#editForm button:last-child')
        page.wait_for_selector('tbody .machine:has-text("Accueil")')
        page.fill('#search','Compta')
        assert page.locator('tbody tr').count()==1
        page.fill('#search','')
        page.click('#history')
        page.wait_for_selector('#entries .empty')
        page.click('#log [data-close]')
        page.click('#deploy')
        with page.expect_download() as download:
            page.click('#deployment .download')
        assert download.value.suggested_filename=='TailRemote.exe'
        binary=download.value.path().read_bytes()
        assert binary[:2]==b'MZ' and hashlib.sha256(binary).hexdigest()==page.inner_text('#digest')
        page.click('#deployment [data-close]')
        print('PASS: themes, favorites, editing, search, history and authenticated Windows download')
        page.click('#invite')
        page.wait_for_selector('#invitation[open]')
        assert len(page.inner_text('#code')) == 64
        page.click('#close')
        page.click('.password')
        page.fill('#password',secret.decode())
        page.click('#passwordForm button:last-child')
        page.wait_for_selector('#viewer:visible')
        assert page.is_hidden('#unlock') and not page.input_value('#password')
        status,headers=call('POST','/v1/availability',client=winner,extra=opted)
        assert headers['X-WeRemote-State']=='approved' and headers['X-WeRemote-Grant']==grant
        assert headers['X-WeRemote-Mode']=='control'
        assert password_config(b'')[0]==409
        page.click('#cancelRequest')
        page.wait_for_selector('#viewer',state='hidden')
        assert call('POST','/v1/unavailable',client=winner)[0]==204
        assert password_config(b'')[0]==204
        assert call('POST','/v1/availability',client=winner,extra=opted)[0]==204
        assert not devices(a)[0].get('password')
        assert call('POST',password_path,a,body=secret)[0]==409
        print('PASS: browser password grant, cancellation, removal and stale grant rejection')
        ready()
        page.reload()
        page.fill('#key',a)
        page.click('#login button')
        if os.getenv('WEREMOTE_CONTROL_TEST'):
            from websockets.sync.client import connect
            from websockets.exceptions import ConnectionClosed, InvalidStatus
            import socket
            import threading

            fixed = os.getenv('WEREMOTE_CONTROL_TEST') == 'password'
            if fixed:
                assert call('POST', '/v1/unavailable', client=winner)[0] == 204
                new_grant = password_config(secret)[1]['X-WeRemote-Grant']
                assert new_grant != grant
                cap = {**cap, 'X-WeRemote-Grant': new_grant}
            assert call('POST', '/v1/availability', client=winner, extra=cap)[0] == 204
            page.reload()
            page.fill('#key', a)
            page.click('#login button')
            page.wait_for_selector('.connect')
            page.evaluate("""() => {
                window.messages = []
                window.receiveTool = data => inputChannel.dispatchEvent(new MessageEvent('message', {data}))
                window.keyEvents = []
                const send = RTCDataChannel.prototype.send
                RTCDataChannel.prototype.send = function(data) {
                  if (this.label==='input') window.inputChannel=this
                  if (typeof data!=='string') {
                    const bytes=new Uint8Array(data)
                    if (bytes[0]===5 || bytes[0]===6) keyEvents.push([bytes[0],new TextDecoder().decode(bytes.slice(4))])
                  }
                  window.messages.push([this.label, typeof data==='string'?data:new Uint8Array(data)[0]])
                  return send.call(this, data)
                }
            }""")
            page.context.grant_permissions(['clipboard-read','clipboard-write'])
            page.select_option('#quality', 'native')
            if fixed:
                page.click('.password')
                page.fill('#password', secret.decode())
                page.click('#passwordForm button:last-child')
            else:
                page.click('.connect')
            page.wait_for_selector('#consent:visible')
            assert page.is_hidden('#pin')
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

            if fixed:
                assert headers['X-WeRemote-Grant'] == new_grant
                assert headers['X-WeRemote-State'] == 'approved'
                assert page.is_hidden('#unlock')
            else:
                forbidden(winner)
                assert share(rid) == 204
                forbidden(winner)
                page.wait_for_selector('#passcode:visible')
                page.fill('#passcode','g7s-zol')
                page.click('#unlock button')
            page.wait_for_selector('#viewer:visible')
            assert devices(a)[0]['decision']=='approved'
            forbidden(other)
            with connect(url, ssl=clients[winner], proxy=None, compression=None, close_timeout=1,
                         additional_headers={'X-WeRemote-Display':'3840x2160'}) as ws:
                forbidden(winner)
                assert call('GET', path, new_b)[0] == 404
                assert call('GET', path, a)[0] == 404
                offer = ws.recv(timeout=9)
                assert 'candidate:' not in offer
                assert 'a=x-weremote-video:native ' in offer and 'm=audio ' in offer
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
                            events=call('GET','/api/history',a)[1]
                            assert len(events)==1 and events[0]['active'] and not events[0]['ended']
                            assert call('GET','/api/history?device='+alpha[0]['id'],new_b)==(200,[])
                            page.click('#pinBarButton')
                            page.click('video')
                            page.keyboard.press('a')
                            page.keyboard.press('Control+c')
                            assert not page.evaluate('messages.some(([,b])=>b==="wr:copy")')
                            assert page.evaluate('[1,2,3,5,6].every(t => messages.some(([label,b]) => b===t))')
                            assert page.is_disabled('#sound') and page.is_disabled('#clipboardButton')
                            assert page.evaluate('messages.some(([,b]) => b === "wr:list")')
                            if fixed:
                                page.evaluate("receiveTool('wr:info:0,0,3840x2160*,1920x1080')")
                                page.keyboard.press('Control+v')
                                assert page.is_disabled('#sound') and page.is_disabled('#clipboardButton')
                                assert not page.evaluate('messages.some(([,b]) => String(b).startsWith("wr:write:"))')
                                assert page.evaluate("keyEvents.filter(([,key])=>key==='KeyV')") == [[5,'KeyV'],[6,'KeyV']]
                                print('PASS: password session forwards keys without sharing clipboard text')
                            else:
                                page.evaluate("receiveTool('wr:info:1,1,3840x2160*,1920x1080')")
                                assert page.is_enabled('#sound') and page.is_enabled('#clipboardButton')
                                page.click('#sound')
                                assert page.evaluate('messages.some(([,b]) => b === "wr:audio:1")')
                                page.click('#sound')
                                assert page.evaluate('messages.some(([,b]) => b === "wr:audio:0")')
                                page.evaluate("navigator.clipboard.writeText('Depuis Chromium')")
                                page.evaluate("receiveTool('wr:text:non sollicité')")
                                assert page.evaluate('navigator.clipboard.readText()') == 'Depuis Chromium'
                                page.click('#clipboardButton')
                                page.click('#toHost')
                                page.wait_for_selector('#clipResult:has-text("sur le PC distant")')
                                assert page.evaluate('messages.some(([,b]) => b === "wr:write:Depuis Chromium")')
                                page.click('#fromHost')
                                assert page.evaluate('messages.some(([,b]) => b === "wr:read")')
                                page.wait_for_selector('#clipResult:has-text("sur ce poste")')
                                assert page.evaluate("navigator.clipboard.readText()") == 'Texte reçu'
                                page.evaluate("navigator.clipboard.writeText('é'.repeat(8193))")
                                page.click('#toHost')
                                page.wait_for_selector('#clipResult:has-text("trop long")')
                                assert page.evaluate('messages.filter(([,b]) => String(b).startsWith("wr:write:")).length') == 1
                                page.click('#clipboardButton')
                                page.evaluate("receiveTool('wr:shortcuts')")
                                page.click('video')
                                page.keyboard.press('Control+c')
                                page.wait_for_selector('#viewerStatus:has-text("Texte copié")')
                                assert page.evaluate('navigator.clipboard.readText()') == 'Sélection distante'
                                page.evaluate("navigator.clipboard.writeText('Coller café')")
                                page.keyboard.press('Control+v')
                                page.wait_for_timeout(300)
                                assert page.evaluate('messages.some(([,b])=>b==="wr:write:Coller café")')
                                assert page.evaluate("keyEvents.filter(([,key])=>key==='KeyV')") == [[5,'KeyV'],[6,'KeyV']]
                                print('PASS: Chromium clipboard and keyboard shortcuts via native SCTP, manual and oversized transfers')
                            assert page.input_value('#scale')=='auto'
                            assert page.evaluate("document.querySelector('video').getBoundingClientRect().width")==640
                            page.set_viewport_size({'width':500,'height':650})
                            page.wait_for_timeout(150)
                            assert 0 < page.evaluate("document.querySelector('video').getBoundingClientRect().width") <= 500
                            page.set_viewport_size({'width':1280,'height':720})
                            page.wait_for_timeout(150)
                            assert page.evaluate("document.querySelector('video').getBoundingClientRect().width")==640
                            print('PASS: automatic real pixels, shrinking and restoring on resize')
                            page.click('[data-display-id="1"]')
                            assert page.evaluate('messages.some(([,b]) => b === "wr:display:1")')
                            page.click('#qualityButton')
                            page.select_option('#scale','actual')
                            assert page.evaluate("document.querySelector('video').getBoundingClientRect().width") == 640
                            page.select_option('#scale','150')
                            assert page.evaluate("document.querySelector('video').getBoundingClientRect().width") == 960
                            page.select_option('#scale','fit')
                            page.click('#qualityButton')
                            page.click('#expand')
                            page.wait_for_selector('#viewer:fullscreen')
                            page.wait_for_timeout(200)
                            assert page.evaluate("document.querySelector('#stage').clientHeight === innerHeight")
                            if os.getenv('WEREMOTE_LONG_TEST'):
                                for seconds in [5]*13:
                                    assert not ended.wait(seconds)
                                    state = call('POST','/v1/availability',client=winner,extra=cap)[1]
                                    assert state['X-WeRemote-State']=='approved'
                                frames = page.evaluate("document.querySelector('video').getVideoPlaybackQuality().totalVideoFrames")
                                page.wait_for_timeout(500)
                                assert page.evaluate("document.querySelector('video').getVideoPlaybackQuality().totalVideoFrames") > frames
                                assert page.inner_text('#requestTime')==''
                                print('PASS: live video frames and renewed lease beyond 60 seconds')
                            if fixed:
                                assert decision({'id': rid, 'pin': ''}, approve=False) == 204
                            else:
                                page.click('#leave')
                            assert ended.wait(3)
                            page.wait_for_selector('#viewer',state='hidden')
                            assert page.evaluate("document.getElementById('audio').srcObject === null")
                            assert not page.locator('[data-display-id]').count()
                            print('PASS: monitor controls, scale, fullscreen and cleanup')
                            print('PASS: native TailRTC video, pointer and key events,',
                                  'password session stopped on device' if fixed else 'code session stopped in viewer')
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
    public, private = (int(compose('port','weremote',port).split(':')[-1]) for port in ('8443','8080'))
    assert devices(a)[0]['alias']=='Accueil' and devices(a)[0]['site']=='Lyon'
    if os.getenv('WEREMOTE_CONTROL_TEST'):
        events=call('GET','/api/history',a)[1]
        assert len(events)==1 and events[0]['ended'] and not events[0]['active']
        assert not call('GET','/api/history',new_b)[1]
        print('PASS: closed session history and shared metadata survive controller restart')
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
