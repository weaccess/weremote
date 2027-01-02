"""Isolated multi-tenant Compose test. Requires Docker, OpenSSL and Playwright."""
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection, HTTPSConnection
import base64
import re
from email import policy
from email.parser import BytesParser
import hmac
import struct
import time
import hashlib
import contextlib
import json
import os
from pathlib import Path
import secrets
import shutil
import ssl
import subprocess
import tempfile

from urllib.parse import urlsplit

from playwright.sync_api import sync_playwright

ROOT = Path(__file__).resolve().parents[1]
PROJECT = 'directory-test-' + secrets.token_hex(6)


def mail_text(msg):
    # The sink never forwards mail. Exercise both alternatives on the wire.
    assert msg.get_content_type() == 'multipart/alternative'
    plain, related = msg.iter_parts()
    assert plain.get_content_type() == 'text/plain'
    assert related.get_content_type() == 'multipart/related'
    html, *images = related.iter_parts()
    assert html.get_content_type() == 'text/html'
    text, markup = plain.get_content(), html.get_content()
    assert 2 <= len(images) <= 4 and 'ZgotmplZ' not in markup
    for image in images:
        assert image.get_content_type() == 'image/png'
        assert image.get_content_disposition() == 'inline'
        assert 'src="cid:' + image['Content-ID'][1:-1] + '"' in markup
    assert markup.count('src=') == len(images)
    links = re.findall(r'https?://\S+/#(?:activate|reset)=[a-f0-9]{64}', text)
    assert re.findall(r'href="([^"]+)"', markup) == links
    if 'class="otp"' in markup:
        assert re.search(r'\b[0-9]{6}\b', text).group() in markup
    return text


def otp(seed, offset=0):
    step = int(time.time()) // 30 + offset
    code = hmac.digest(base64.b32decode(seed), struct.pack('>Q', step), 'sha1')
    index = code[-1] & 15
    value = int.from_bytes(code[index:index+4], 'big') & 0x7fffffff
    return f'{value % 1000000:06d}'


def certificate(folder, label):
    key, cert = folder / (label + '.key'), folder / (label + '.crt')
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes',
                    '-days', '1', '-subj', '/CN=localhost', '-addext',
                    'subjectAltName=IP:127.0.0.1,DNS:smtp,DNS:console.test,DNS:directory.remote.test,DNS:relay.remote.test,DNS:legacy.test', '-keyout', key, '-out', cert],
                   stderr=subprocess.DEVNULL, check=True)
    for path in (cert, key):
        path.chmod(0o640)
    return cert, key


def accounts_ui(browser,origin,mail,sql,issue):
    context=browser.new_context(locale='en-US')
    page=context.new_page()
    page.set_default_timeout(6500)
    page.on('pageerror',lambda e: print('UI error',str(e)[:145]))
    page.on('response',lambda r: print(r.status,r.url.split('/')[-1]) if '/auth/' in r.url else None)
    client=context.new_cdp_session(page)
    client.send('WebAuthn.enable')
    client.send('WebAuthn.addVirtualAuthenticator',{'options':dict(
        protocol='ctap2',transport='internal',hasResidentKey=True,
        hasUserVerification=True,isUserVerified=True,automaticPresenceSimulation=True)})
    page.goto(origin)
    page.wait_for_selector('#switchAuth:visible')
    assert page.get_attribute('html','lang')=='en' and page.inner_text('#switchAuth')=='Sign up'
    assert page.input_value('#loginLanguage')=='auto'
    page.select_option('#loginLanguage','fr')
    assert page.inner_text('#authTitle')=='Connexion'
    page.reload()
    page.wait_for_selector('#switchAuth:visible')
    assert page.inner_text('#switchAuth')=='Créer un compte' and page.input_value('#loginLanguage')=='fr'
    page.select_option('#loginLanguage','auto')
    assert page.inner_text('#switchAuth')=='Sign up'
    assert page.locator('#loginOrg,#adminInvite,#joinMode').count()==0
    page.click('#switchAuth')
    page.fill('#newOrg','example')
    assert page.locator('#guestLink,#visitorLink,#guestStart,#visitorStart').count()==0
    page.fill('#newLogin','probe@sub.yopmail.fr')
    page.click('#signup button')
    page.wait_for_selector('#loginError:has-text("Disposable email addresses")')
    page.fill('#newLogin','alex@example.org')
    page.click('#signup button')
    page.wait_for_selector('#checkMail:visible')
    assert 'already in use' in page.inner_text('#signupHelp')
    link=mail('alex@example.org')
    page.goto(origin+'/#activate='+link)
    page.wait_for_selector('#otpSeed:visible')
    assert page.url==origin+'/'
    seed=page.inner_text('#otpSeed')
    assert page.evaluate('document.querySelector("#otpQR").naturalWidth')>0
    page.fill('#fullName','Alex Martin')
    page.select_option('#loginLanguage','fr')
    assert page.inner_text('#otpSeed')==seed and page.input_value('#fullName')=='Alex Martin'
    page.select_option('#loginLanguage','en')
    for field in ['newPassword','repeatPassword']:
        page.fill('#'+field,'Temporary-pass-for-test-230!')
    page.fill('#confirmCode',otp(seed))
    page.click('#verify button')
    page.wait_for_selector('#directory:visible')
    assert page.input_value('#language')=='en'
    page.click('#settings')
    page.wait_for_selector('#teamPanel:visible')
    assert page.locator('#settingsTabs [role=tab]:visible').count()==3
    assert page.is_hidden('#fleetHome') and page.is_hidden('#panel')
    page.click('#licenseButton')
    assert page.inner_text('#licenseTitle')=='Concurrent sessions'
    page.click('#activateLicense')
    assert 'License required' in page.inner_text('#licenseState')
    assert page.inner_text('#licenseTotal')=='0 / 0' and page.is_enabled('#licenseToken')
    assert 'A valid license' in page.inner_text('#licenseReason')
    page.click('#licenseDialog [data-close]')
    assert page.is_hidden('#inviteUser')
    page.click('#activateLicense')
    page.fill('#licenseToken',issue('example'))
    page.click('#licenseSubmit')
    page.wait_for_selector('#licenseState:has-text("Active license")')
    page.click('#licenseDialog [data-close]')
    print('PASS: new account can access English activation panel under mandatory licensing')
    page.click('#account')
    page.on('dialog',lambda dialog:dialog.accept())
    assert page.inner_text('#toggleFallback')=='Enable email fallback'
    page.click('#toggleFallback')
    page.wait_for_selector('#securityStatus:has-text("Email fallback enabled")')
    page.click('#generateBackup')
    page.wait_for_selector('#backupList:visible')
    codes=page.inner_text('#backupList').splitlines()
    assert len(set(codes))==10
    page.click('#showEvents')
    page.wait_for_selector('#eventList:has-text("Backup codes generated")')
    page.click('#registerKey')
    page.wait_for_selector('#keyCount:has-text("1")')
    page.click('#security [data-close]')
    page.click('#users')
    page.click('#inviteUser')
    page.fill('#inviteEmail','sophie@example.org')
    page.select_option('#inviteRole','admin')
    page.click('#inviteAdmin')
    page.wait_for_selector('#members:has-text("sophie@example.org")')
    page.wait_for_selector('#memberStatus:has-text("does not expire")')
    invitation=mail('sophie@example.org')
    assert page.is_hidden('#team')
    page.fill('#memberQuery','sophie')
    assert page.locator('#members .urow').count()==1
    page.select_option('#roleFilter','technician')
    assert page.locator('#members .urow').count()==0
    page.fill('#memberQuery','')
    page.select_option('#roleFilter','')
    page.focus('#users')
    page.keyboard.press('ArrowRight')
    page.wait_for_selector('#networkEnabled:enabled')
    assert page.inner_text('#networksTitle')=='IP address filtering'
    page.check('#networkEnabled')
    page.click('#addNetworkIP')
    # A change immediately navigates back to sign-in. Chromium discards the
    # outgoing document's response body at this point.
    with page.expect_navigation(wait_until='domcontentloaded'):
        with page.expect_response(lambda res: res.request.method=='PUT' and res.url.endswith('/api/console-networks')) as saved:
            page.click('#networkSave')
    assert saved.value.status==200
    page.wait_for_selector('#login:visible')
    assert not any(c['name']=='__Host-weremote' for c in context.cookies())
    print('PASS: save network rules in Chromium and force the editing administrator to sign in again')
    sql("UPDATE tenants SET console_networks=ARRAY['192.0.2.9'] WHERE slug='example'")
    page.click('#passkeyLogin')
    page.wait_for_selector('#loginError:has-text("does not allow")')
    assert page.is_hidden('#directory')
    sql("UPDATE tenants SET console_networks='{}' WHERE slug='example'")
    page.click('#passkeyLogin')
    page.wait_for_selector('#directory:visible')
    page.click('#settings')
    page.click('#networkAccess')
    page.wait_for_selector('#networkStatus:has-text("Sign in again")')
    assert page.is_disabled('#networkSave')
    page.click('[data-scope=all]')
    print('PASS: passkey login obeys network policy and network changes require fresh MFA')
    assert page.inner_text('#org')=='example' and page.inner_text('#pageTitle')=='All devices'
    page.click('#account')
    assert page.is_disabled('#registerKey')
    page.click('#security [data-close]')
    page.click('#logout')
    page.wait_for_selector('#login:visible')
    page.fill('#loginName','alex@example.org')
    page.fill('#loginPassword','Temporary-pass-for-test-230!')
    page.click('#signin button')
    page.wait_for_selector('#emailCode:visible')
    assert page.inner_text('#emailCode')=='Email me a code'
    page.fill('#loginCode','123')
    page.click('#emailCode')
    page.wait_for_selector('#factorText:has-text("emailed")')
    assert not page.input_value('#loginCode') and page.is_hidden('#emailCode') and page.is_hidden('#trustLabel')
    page.fill('#loginCode',mail('alex@example.org',True))
    page.click('#factorForm button')
    page.wait_for_selector('#directory:visible')
    page.click('#account')
    assert page.is_disabled('#toggleFallback') and page.is_disabled('#registerKey')
    page.click('#security [data-close]')
    page.click('#logout')
    page.wait_for_selector('#login:visible')
    page.fill('#loginName','alex@example.org')
    page.fill('#loginPassword','Temporary-pass-for-test-230!')
    page.click('#signin button')
    page.wait_for_selector('#factorText:has-text("authenticator")')
    print('PASS: email fallback after password, no browser trust, authenticator remains the default')
    page.fill('#loginCode',otp(seed,1))
    page.click('#factorForm button')
    page.wait_for_selector('#directory:visible')
    page.click('#account')
    page.click('#removeKeys')
    page.wait_for_selector('#keyCount:has-text("0")')
    page.click('#security [data-close]')
    page.wait_for_selector('#backupList:empty',state='attached')
    page.click('#logout')
    page.click('#forgotLink')
    page.fill('#resetEmail','alex@example.org')
    page.click('#forgotForm button')
    page.wait_for_selector('#recoverySent:visible')
    reset=mail('alex@example.org',reset=True)
    page.goto(origin+'/#reset='+reset)
    page.wait_for_selector('#resetPasswordForm:visible')
    assert page.url==origin+'/'
    updated='Long-replacement-596!pass'
    page.fill('#resetPassword',updated)
    page.fill('#resetConfirm',updated)
    page.click('#resetPasswordForm button')
    page.wait_for_selector('#loginError:has-text("Password changed")')
    page.fill('#loginName','alex@example.org')
    page.fill('#loginPassword',updated)
    page.click('#signin button')
    page.wait_for_selector('#loginCode:visible')
    assert page.is_hidden('#emailCode')
    page.click('#switchAuth')
    page.fill('#loginName','alex@example.org')
    page.fill('#loginPassword',updated)
    page.check('#useBackup')
    page.click('#signin button')
    page.wait_for_selector('#factorLabel:has-text("Backup code")')
    page.fill('#loginCode',codes[0])
    page.click('#factorForm button')
    page.wait_for_selector('#directory:visible')
    page.click('#account')
    page.click('#showEvents')
    page.wait_for_selector('#eventList:has-text("Backup code sign-in")')
    assert updated not in page.inner_text('#eventList') and codes[0] not in page.inner_text('#eventList')
    print('PASS: password reset, backup codes and security log in Chromium')
    context.close()
    # The five-minute setup form can expire without consuming the invitation.
    idle=browser.new_page(locale='fr-FR')
    idle.clock.install()
    idle.goto(origin+'/#activate='+invitation)
    idle.wait_for_selector('#otpSeed:visible')
    idle.clock.fast_forward(301000)
    assert 'Rouvrez votre invitation' in idle.inner_text('#loginError')
    idle.close()
    member=browser.new_page(locale='fr-FR')
    member.set_default_timeout(6500)
    member.on('response', lambda r: print('member',r.status,r.url.split('/')[-1]) if '/auth/' in r.url else None)
    member.goto(origin+'/#activate='+invitation)
    member.wait_for_selector('#otpSeed:visible')
    assert member.inner_text('#enrolling')=='example / sophie@example.org'
    member.fill('#fullName','Sophie Martin')
    for field in ['newPassword','repeatPassword']:
        member.fill('#'+field,'Temporary-pass-for-test-567!')
    member.select_option('#factorChoice','email')
    member.click('#verify button')
    member.wait_for_selector('#directory:visible')
    assert member.inner_text('#org')=='example'
    member.click('#settings')
    assert member.is_hidden('#users') and member.is_visible('#networks')
    assert member.locator('#settingsTabs [role=tab]:visible').count()==2
    member.click('[data-scope=all]')
    notice=mail('alex@example.org',notice=True)
    assert 'sophie@example.org' in notice and 'Administrator' in notice
    def start_login():
        member.click('#logout')
        member.wait_for_selector('#login:visible')
        member.fill('#loginName','sophie@example.org')
        member.fill('#loginPassword','Temporary-pass-for-test-567!')
        member.click('#signin button')
    start_login()
    member.wait_for_selector('#loginCode:visible')
    assert member.is_hidden('#emailCode')
    member.fill('#loginCode',mail('sophie@example.org',True))
    member.check('#trustBrowser')
    member.click('#factorForm button')
    member.wait_for_selector('#directory:visible')
    start_login()
    member.wait_for_selector('#directory:visible')
    member.click('#account')
    assert member.is_disabled('#registerKey')
    assert member.is_hidden('#openClosure')
    member.click('#forget')
    member.wait_for_selector('#securityStatus:has-text("oubliés")')
    member.click('#security [data-close]')
    start_login()
    member.wait_for_selector('#loginCode:visible')
    member.close()
    print('PASS: owner invitation, French email MFA and trusted browser with restricted security actions')
    print('PASS: signup, TOTP sign-in, verified WebAuthn enrollment, sign-in and removal')


@contextlib.contextmanager
def synthetic_desktop(page,ws,offer):
    import socket
    import threading
    from websockets.exceptions import ConnectionClosed
    probe_dir = Path(os.environ.get("WEREMOTE_TEST_BUILD", ROOT / '.build'))
    with subprocess.Popen(['./probe'], cwd=probe_dir, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as probe:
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
                # During the handoff the lock screen may still be streaming.
                # Close WebSocket first, then drain both workers before closing UDP.
                with ThreadPoolExecutor(max_workers=2) as pool, contextlib.closing(ws):
                    workers = [pool.submit(receive), pool.submit(send)]
                    for _ in range(120):
                        if page.evaluate("document.querySelector('video').videoWidth > 0"):
                            break
                        page.wait_for_timeout(100)
                    else:
                        raise AssertionError(page.text_content('#viewerStatus'))
                    yield ended
                for worker in workers:
                    worker.result()
        finally:
            probe.terminate()


def expect_forbidden_upgrade(call, path, client, token='', headers=None):
    # A refused upgrade is an ordinary HTTP response. Reading it as such
    # avoids a race in the Python WebSocket reader when the peer closes.
    upgrade = {'Connection':'Upgrade', 'Upgrade':'websocket', 'Sec-WebSocket-Version':'13',
               'Sec-WebSocket-Key':base64.b64encode(secrets.token_bytes(16)).decode()}
    upgrade.update(headers or {})
    status, _ = call('GET', path, token=token, client=client, extra=upgrade)
    assert status == 403, (path, status)


def check_android(page, public, tls, call, a):
    import socket
    from websockets.sync.client import connect
    from websockets.exceptions import ConnectionClosed
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM

    from cryptography.hazmat.primitives import serialization
    from cryptography.hazmat.primitives.asymmetric import ec

    def phone(proof,key):
        headers={'Authorization':'Bearer '+proof}
        if key is not None:
            headers['X-WeRemote-Key']=key
        path='android/assist'
        return connect(f'wss://directory.remote.test:{public}/v1/'+path,
                       sock=socket.create_connection(("127.0.0.1",public)), ssl=tls,
                       proxy=None,compression=None,close_timeout=1,
                       additional_headers=headers)

    def rejected(proof,key):
        headers={'X-WeRemote-Key':key} if key is not None else {}
        expect_forbidden_upgrade(call, '/v1/android/assist', 0, proof, headers)

    assert call('GET','/android/assist',a,extra={'Origin':'https://other.test'})[0]==403
    assert call('GET','/api/android-package')[0]==401
    assert call('GET','/WeRemote-Assistance.apk',a)[0]==404
    page.click('#deploy')
    assert page.get_attribute('#deployWindows','aria-selected')=='true'
    page.focus('#deployWindows')
    page.keyboard.press('ArrowRight')
    assert page.get_attribute('#deployAndroid','aria-selected')=='true'
    assert page.is_visible('#androidPanel') and page.is_hidden('#windowsPanel')
    assert page.is_visible('#pilotWarning') and page.is_hidden('#apkUpdate')
    page.keyboard.press('ArrowLeft')
    assert page.is_visible('#windowsPanel') and page.is_hidden('#androidPanel')
    page.click('#deployAndroid')
    page.click('#androidPanel summary')
    assert page.is_visible('#apkHost') and page.is_visible('#apkDigest')
    with page.expect_download() as downloaded:
        page.click('#apk')
    assert downloaded.value.suggested_filename=='WeRemote-Assistance.apk'
    assert hashlib.sha256(downloaded.value.path().read_bytes()).hexdigest()==page.text_content('#apkDigest')
    assert page.text_content('#apkVersion')=='0.10.1'
    page.click('#androidPanel summary')
    video=subprocess.check_output(['ffmpeg','-loglevel','error','-f','lavfi','-i','color=red:size=208x304:rate=30',
            '-frames:v','2','-c:v','libx264','-threads','1','-preset','ultrafast','-tune','zerolatency',
            '-x264-params','aud=1:repeat-headers=1','-f','h264','-'])
    split=video.index(bytes.fromhex('0000000109'),5)
    first,delta=video[:split],video[split:]
    def nonce(index):
        return index.to_bytes(12,'big')
    for scenario in ('guide','view','fallback','decline','talk'):
        if scenario!='guide':
            page.click('#deploy')
            page.click('#deployAndroid')
        mode='view' if scenario=='fallback' else 'talk' if scenario=='decline' else scenario
        if scenario=='fallback':
            # Simulate a browser that advertises HEVC but cannot open the decoder.
            # Only the HEVC failure is mocked. The AVC decoder below is real.
            page.evaluate("""() => {
                const supports=VideoDecoder.isConfigSupported, configure=VideoDecoder.prototype.configure;
                VideoDecoder.isConfigSupported=function(config) {
                    if(config.codec.startsWith('hvc1')) return Promise.resolve({supported:true});
                    return supports.call(this,config);
                };
                VideoDecoder.prototype.configure=function(config) {
                    if(config.codec.startsWith('hvc1')) throw new Error('test decoder failure');
                    configure.call(this,config);
                };
                window.restoreDecoder=()=>{
                    VideoDecoder.isConfigSupported=supports;
                    VideoDecoder.prototype.configure=configure;
                };
            }""")
        page.select_option('#androidCodec','avc' if scenario=='view' else 'auto')
        page.click('#androidCreate')
        page.wait_for_selector('#androidCode:visible')
        number=page.text_content('#androidCode')
        assert re.fullmatch(r'[0-9]{3} [0-9]{3} [0-9]{3}',number)
        proof=hashlib.sha256(b'WeRemote Android pairing v1 '+number.replace(' ','').encode()).hexdigest()
        assert page.is_hidden('#deploymentHome') and page.is_visible('#androidSession')
        assert page.inner_text('#androidTitle')=='Assistance Android' and page.is_hidden('#deployment')
        private=ec.generate_private_key(ec.SECP256R1())
        key=base64.b64encode(private.public_key().public_bytes(
            serialization.Encoding.DER,serialization.PublicFormat.SubjectPublicKeyInfo)).decode()
        if scenario=='view':
            rejected('0'*64,key)
            rejected(proof,None)
            rejected(proof,'invalid')
        with phone(proof,key) as ws:
            peer=json.loads(ws.recv(timeout=4))
            remote=serialization.load_der_public_key(base64.b64decode(peer['peer']))
            digest=hashlib.sha256(b'WeRemote device session v1 '+private.exchange(ec.ECDH(),remote)).digest()
            code=bytes(b'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'[b&31] for b in digest[:24])
            assert peer['guide'] and peer['voice']
            assert peer['operator']=='admin@alpha.example' and peer['organization']=='alpha'
            page.wait_for_selector('#androidInvite',state='hidden')
            assert not page.text_content('#androidCode') and page.is_hidden('#androidScreen')
            # Exercise code reuse during and after visual and voice sessions
            # without exhausting the shared mobile IP quota with duplicate probes.
            if scenario in ('view','talk'):
                rejected(proof,key)
            prk=hmac.digest(peer['id'].encode(),code,'sha256')
            def channel(direction):
                return AESGCM(hmac.digest(prk,b'WeRemote Android v2 '+direction+b'\x01','sha256'))
            ws.send(mode)
            if mode=='talk':
                voice=json.loads(ws.recv(timeout=4))
                assert voice['state']=='voice'
                ice=voice['ice']
                assert ice['urls']==f'turns:relay.remote.test:{public}?transport=tcp'
            if scenario=='view':
                assert peer['hevc'] is False
            else:
                assert peer['hevc']==page.evaluate("VideoDecoder.isConfigSupported({codec:'hvc1.1.6.L120.B0',optimizeForLatency:true}).then(c=>c.supported).catch(()=>false)")
            def packet(index,flags,unit,codec=4):
                header=struct.pack('>BBBI',0,codec,flags,1600000)
                return channel(b'frames').encrypt(nonce(index),header+unit,None)
            def gesture_data():
                while True:
                    message=ws.recv(timeout=3)
                    if len(message)!=25: return message
            start=1
            if scenario=='fallback':
                assert peer['hevc']
                ws.send(packet(1,3,bytes.fromhex('000000014001'),5))
                signal=channel(b'feedback').decrypt(nonce(1),ws.recv(timeout=3),None)
                assert struct.unpack('>QB',signal)==(1,2)
                page.evaluate('restoreDecoder()')
                start=2
            frame=packet(start,3,first)
            ws.send(frame)
            page.wait_for_selector('#androidScreen:visible')
            capacity=call('GET','/api/devices',a)[1]['capacity']
            assert capacity['used']==capacity['mine']==1 and capacity['reason']=='quota_tenant'
            assert page.evaluate('document.querySelector("#androidScreen").width')==208
            assert 'H.264' in page.inner_text('#androidStats') and '1600' in page.inner_text('#androidStats')
            ack=channel(b'feedback').decrypt(nonce(start),ws.recv(timeout=3),None)
            assert struct.unpack('>QB',ack)==(start,0)
            if mode!='talk':
                assert page.is_hidden('#voiceJoin')
                page.click('#androidScreen')
            if mode=='guide':
                assert page.is_visible('#androidScreen.guide:not(.touch)')
                marker=channel(b'pointers').decrypt(nonce(1),gesture_data(),None)
                n,x,y=struct.unpack('>QHH',marker)
                assert n==1 and max(abs(x-5000),abs(y-5000))<60
                page.click('#androidEnd')
                page.wait_for_selector('#androidViewer',state='hidden')
                print('PASS: authenticated Android visual guidance, AVC and pointer only')
            elif mode=='talk':
                assert page.is_visible('#voiceJoin')
                if scenario=='decline':
                    page.evaluate("""() => {
                        window.getMic=navigator.mediaDevices.getUserMedia;
                        navigator.mediaDevices.getUserMedia=()=>Promise.reject(new DOMException('Denied','NotAllowedError'));
                    }""")
                    page.click('#voiceJoin')
                    assert ws.recv(timeout=4)=='voice.off'
                    page.evaluate("()=>{ navigator.mediaDevices.getUserMedia=window.getMic; }")
                    assert 'refusé' in page.inner_text('#voiceState')
                else:
                    page.context.grant_permissions(['clipboard-read','clipboard-write','microphone'])
                    page.click('#voiceJoin')
                    signal=ws.recv(timeout=20)
                    assert signal.startswith('voice.offer.'), (signal[:16],page.inner_text('#voiceState'))
                    offer=channel(b'voice-offer').decrypt(nonce(1),base64.b64decode(signal.split('.')[-1]),None).decode()
                    assert ' opus/48000/2' in offer and 'm=video' not in offer and ' typ relay' in offer
                    answer=page.evaluate("""async ([ice,sdp])=>{
                        const pc=window.phonePC=new RTCPeerConnection({iceServers:[ice],iceTransportPolicy:'relay'});
                        const stream=window.phoneAudio=await navigator.mediaDevices.getUserMedia({audio:true});
                        await pc.setRemoteDescription({type:'offer',sdp});
                        pc.addTrack(stream.getAudioTracks()[0],stream);
                        await pc.setLocalDescription(await pc.createAnswer());
                        if(pc.iceGatheringState!=='complete') await new Promise((ok,fail)=>{
                            const timeout=setTimeout(()=>fail(new Error('ICE timeout')),12000);
                            pc.onicegatheringstatechange=()=>{if(pc.iceGatheringState==='complete'){clearTimeout(timeout);ok();}};
                        });
                        return pc.localDescription.sdp;
                    }""",[ice,offer])
                    assert ' typ relay' in answer and '127.0.0.1' in answer
                    box=channel(b'voice-answer').encrypt(nonce(1),answer.encode(),None)
                    ws.send("voice.answer."+base64.b64encode(box).decode())
                    page.wait_for_function("""async ()=>{
                        const stats=Array.from((await phonePC.getStats()).values());
                        return stats.some(x=>x.type==='inbound-rtp' && x.packetsReceived>5) &&
                            stats.some(x=>x.type==='outbound-rtp' && x.packetsSent>5) &&
                            document.querySelector('#voiceRemote').srcObject?.active;
                    }""",timeout=15000)
                    page.click('#voiceMute')
                    assert page.get_attribute('#voiceMute','aria-pressed')=='true'
                    page.click('#voiceMute')
                    page.fill('#voiceVolume','0.5')
                    assert page.eval_on_selector('#voiceRemote','n=>n.volume')==0.5
                    page.click('#voiceEnd')
                    assert ws.recv(timeout=4)=='voice.off'
                    assert page.eval_on_selector('#voiceRemote','n=>n.srcObject===null')
                    page.evaluate("()=>{phoneAudio.getTracks().forEach(t=>t.stop());phonePC.close();}")
                    print('PASS: authenticated voice offer, Opus both ways via isolated TURN/TLS, mute, volume and hangup')
                # Decoder feedback is throttled to one report per 150 ms.
                page.wait_for_timeout(220)
                ws.send(packet(2,2,delta))
                assert len(ws.recv(timeout=4))==25 and page.is_visible('#androidScreen')
                page.click('#androidEnd')
            else:
                try:
                    ws.recv(timeout=0.25)
                    raise AssertionError('Unexpected gesture in view-only mode')
                except TimeoutError:
                    pass
                # A replay fails authentication with the next frame counter.
                ws.send(frame)
                page.wait_for_selector('#androidViewer',state='hidden')
            try:
                ws.recv(timeout=3)
                raise AssertionError('Android channel did not close')
            except ConnectionClosed:
                pass
        page.wait_for_selector('#androidViewer',state='hidden')
        assert page.is_hidden('#deployment') and page.is_visible('#fleetHome')
        assert not page.text_content('#androidCode')
        if scenario in ('view','talk'):
            rejected(proof,key)
    page.wait_for_selector('#deployment',state='hidden')
    assert not page.text_content('#androidCode')
    page.click('#deploy')
    assert page.is_visible('#windowsPanel')
    page.click('#deployAndroid')
    page.click('#androidCreate')
    page.wait_for_selector('#androidCode:visible')
    page.click('#androidEnd')
    assert page.is_hidden('#deployment') and page.is_hidden('#androidSession') and page.is_visible('#snack')
    assert not page.text_content('#androidCode')
    assert page.inner_text('#deploymentTitle')=='Déploiement'
    assert call('POST','/v1/presence',client=0)[0]==401
    assert len(call('GET','/api/devices',a)[1]['devices'])==1
    events={e['event'] for e in call('GET','/api/security',a)[1]}
    assert {'android_invite','android_view','android_guide','android_end'} <= events
    print('PASS: Android APK, short code, ECDH, HEVC fallback, AVC IDR and delta, feedback, microphone refusal, view-only mode, replay and disconnect')


def check_apk_qr(page,browser,public,call,admin,sql):
    import io
    import zxingcpp
    from PIL import Image

    def scan():
        page.wait_for_selector('#apkQR:visible')
        qr=zxingcpp.read_barcode(Image.open(io.BytesIO(page.locator('#apkQR').screenshot())))
        assert qr
        url=urlsplit(qr.text)
        host='directory.remote.test' if public==443 else f'directory.remote.test:{public}'
        assert url.scheme=='https' and url.netloc==host and not url.fragment
        assert url.path=='/v1/android/WeRemote-Assistance.apk' and re.fullmatch('t=[0-9a-f]{64}',url.query)
        return url

    url=scan()
    path=url.path+'?'+url.query
    assert call('GET',url.path,client=0)[0]==404
    assert call('GET',path,admin)[0]==404
    assert call('GET',path+'0',client=0)[0]==404
    assert call('GET','/api/devices',url.query[2:])[0]==401
    assert call('POST','/v1/android/preview',url.query[2:],5)[0]==403
    status,headers=call('HEAD',path,client=0)
    assert status==200 and headers['Content-Type']=='application/vnd.android.package-archive'
    assert headers['Cache-Control']=='no-store' and headers['X-Content-Type-Options']=='nosniff'
    assert headers['Referrer-Policy']=='no-referrer' and not headers.get('Set-Cookie')

    # A separate browser context has neither a console cookie nor a device certificate.
    phone=browser.new_page(is_mobile=True,has_touch=True,viewport={'width':390,'height':844})
    phone.set_content(f'<a href="{url.geturl()}">APK</a>')
    with phone.expect_download(timeout=8000) as downloaded:
        phone.click('a')
    assert downloaded.value.suggested_filename=='WeRemote-Assistance.apk'
    assert hashlib.sha256(downloaded.value.path().read_bytes()).hexdigest()==page.text_content('#apkDigest')
    assert not phone.context.cookies()
    phone.close()
    assert not call('GET','/api/devices',admin)[1]['devices']
    # HEAD does not exhaust the link. Concurrent range requests share the same budget.
    with ThreadPoolExecutor(max_workers=5) as pool:
        results=list(pool.map(lambda _:call('GET',path,client=0,extra={'Range':'bytes=0-31'})[0],range(5)))
    assert sorted(results)==[206,206,206,404,404],results
    assert [ev['event'] for ev in call('GET','/api/security',admin)[1]].count('apk_download')==1
    page.clock.fast_forward(301000)
    assert page.get_attribute('#apkQR','src') is None and 'expiré' in page.inner_text('#apkQRStatus')
    page.click('#renewApkQR')
    renewed=scan()
    assert renewed.query!=url.query
    path=renewed.path+'?'+renewed.query
    assert call('HEAD',path,client=0)[0]==200
    sql("UPDATE android_downloads SET expires=now()-interval '1 second' WHERE session_hash=decode('"+
        hashlib.sha256(admin.encode()).hexdigest()+"','hex')")
    assert call('GET',path,client=0)[0]==404
    print('PASS: scanned APK QR, anonymous mobile download, checksum, scoped permissions, resume limit and expiry')


def check_registered_phone(browser,origin,public,clients,call,admin,other,sql):
    import io
    import socket
    import zxingcpp
    from PIL import Image
    from websockets.sync.client import connect
    from websockets.exceptions import ConnectionClosed
    from cryptography.hazmat.primitives import serialization
    from cryptography.hazmat.primitives.asymmetric import ec
    from cryptography.hazmat.primitives.ciphers.aead import AESGCM

    page=browser.new_page(locale='fr-FR')
    page.set_default_timeout(6000)
    page.context.add_cookies([dict(name='__Host-weremote',value=admin,url=origin+'/',secure=True,httpOnly=True,sameSite='Strict')])
    page.clock.install()
    page.goto(origin)
    page.click('#deploy')
    page.click('#deployAndroid')
    check_apk_qr(page,browser,public,call,admin,sql)
    page.click('#registerPhone')
    page.wait_for_selector('#apkQR[src]',state='detached')
    assert page.is_hidden('#deployment') and page.is_visible('#invitation')
    assert page.input_value('#platform')=='android'
    page.fill('#newAlias','Téléphone test')
    page.fill('#newSite','Lille')
    page.fill('#newGroup','Support')
    page.click('#generateCode')
    page.wait_for_selector('#phoneQR:visible')
    raw=page.text_content('#code')
    assert re.fullmatch('WR(-[A-HJ-NP-Z2-9]{4}){4}',raw)
    qr=zxingcpp.read_barcode(Image.open(io.BytesIO(page.locator('#phoneQR').screenshot())))
    host='directory.remote.test' if public==443 else f'directory.remote.test:{public}'
    assert page.text_content('#invitationHost')==host==page.text_content('#apkHost')
    assert qr and qr.text==f'WR2|android|{host}|phones|{raw}'
    assert page.text_content('#phoneTenant')=='phones'
    assert page.is_visible('#copyInvitation')
    key=hashlib.sha256(('WeRemote Android enroll v1 '+raw.replace('-','')).encode()).hexdigest()
    ref=hashlib.sha256(f'WeRemote Android compare v1\n{host}\nphones\n{key}'.encode()).hexdigest()[:12].upper()
    assert page.text_content('#phoneReference')==f'{ref[:4]}-{ref[4:8]}-{ref[8:]}'
    page.check('#legacyPhoneQR')
    legacy=zxingcpp.read_barcode(Image.open(io.BytesIO(page.locator('#phoneQR').screenshot())))
    assert legacy and legacy.text==f'WR1|android|{host}|{raw}' and page.is_hidden('#phoneComparison')
    page.uncheck('#legacyPhoneQR')
    assert page.is_visible('#phoneComparison')
    assert call('POST','/v1/android/preview',key,0)[0]==401
    assert call('POST','/v1/enroll',key,5,b'windows')[0]==403
    preview=call('POST','/v1/android/preview',key,5)[1]
    assert preview['organization']=='phones' and preview['alias']=='Téléphone test'
    assert preview['operator'] and preview['expires'].endswith('Z')
    print('PASS: Android organization, comparison reference, legacy QR and directory preview')
    assert not call('GET','/api/devices',admin)[1]['devices']
    pilot={'X-WeRemote-Version':'0.9.1','X-WeRemote-Version-Code':'16','X-WeRemote-Package':'pro.weaccess.assist.pilot'}
    assert call('POST','/v1/android/enroll',key,5,b'Android-Pixel',pilot)[0]==200
    assert call('POST','/v1/android/enroll',key,6,b'Android-replay')[0]==403
    assert call('POST','/v1/presence',client=5)[0]==403
    record=call('GET','/api/devices',admin)[1]['devices'][0]
    assert record['clientVersion']=='0.9.1' and record['updateStatus']=='available'
    assert record['state']=='offline' and record['android'] and record['alias']=='Téléphone test'
    assert record['site']=='Lille' and record['group']=='Support'
    assert 'expires' not in record and 'inactiveDays' not in record
    sql("UPDATE devices SET last_seen=now()-interval '125 days' WHERE tenant='phones'")
    assert call('GET','/api/devices',admin)[1]['devices'][0]['inactiveDays']==125
    device=record['id']
    assert all(row['id']!=device for row in call('GET','/api/devices',other)[1]['devices'])
    assert call('POST','/api/devices/'+device+'/revoke',other)[0]==404
    notify_path='/api/devices/'+device+'/notify'
    assert call('POST',notify_path,admin)[0]==404  # no Firebase on private installations
    # Simulate the cloud alert acknowledgement in a separate tab. The controller
    # stays offline until the real phone certificate publishes a new key below.
    tab=browser.new_page(locale='fr-FR')
    tab.context.add_cookies(page.context.cookies())
    tab.set_default_timeout(6000)
    offline=call('GET','/api/devices',admin)[1]
    assert offline['devices'][0]['state']=='offline' and not offline['devices'][0].get('androidNotify')
    offline['devices'][0]['androidNotify']=True
    tab.route('**/api/devices',lambda route:route.fulfill(json=offline))
    tab.route('**'+notify_path,lambda route:route.fulfill(status=202))
    tab.goto(origin)
    tab.click('tbody .connect:has-text("Notifier")')
    tab.wait_for_selector('#androidStatus:has-text("transmise à Firebase")')
    assert tab.is_visible('tbody .offline') and not tab.is_visible('#androidScreen')
    assert not call('GET','/api/devices',admin)[1]['devices'][0].get('androidKey')
    tab.click('#androidEnd')
    tab.wait_for_selector('#androidViewer',state='hidden')
    tab.close()
    print('PASS: Firebase acknowledgement is not presence, cancellation leaves the device offline')
    def new_offer():
        private=ec.generate_private_key(ec.SECP256R1())
        return private,private.public_key().public_bytes(serialization.Encoding.DER,serialization.PublicFormat.SubjectPublicKeyInfo)
    private,pub=new_offer()
    latest=offline['android']
    pilot.update({'X-WeRemote-Version':latest['version'],'X-WeRemote-Version-Code':str(latest['versionCode'])})
    def ready():
        return call('POST','/v1/android/ready',client=5,body=pub,extra=pilot)
    assert call('POST','/v1/android/ready',client=6,body=pub)[0]==410
    assert call('POST','/v1/android/ready',client=5,body=b'invalid')[0]==400
    def idle_ready():
        return call('POST','/v1/android/ready',client=5,body=pub,extra={**pilot,'Prefer':'wait=5'})
    started=time.monotonic()
    assert idle_ready()[0]==200 and time.monotonic()-started>=4.9
    current=call('GET','/api/devices',admin)[1]['devices'][0]
    assert current['clientVersion']==latest['version'] and current['updateStatus']=='current'
    assert current['state']=='online' and 'inactiveDays' not in current
    assert call('POST','/api/devices/'+device+'/requests',admin)[0]==409
    page.wait_for_selector('#phoneComplete:visible')
    assert page.text_content('#code')=='' and page.get_attribute('#phoneQR','src') is None
    assert page.text_content('#phoneReference')=='' and page.text_content('#phoneTenant')==''
    assert 'Téléphone test' in page.text_content('#registeredName')
    page.click('#callPhone')
    def accept_request():
        page.wait_for_selector('#androidStatus:has-text("Demande envoyée")')
        assert page.is_visible('#androidViewer') and page.is_hidden('#deployment')
        assert page.is_hidden('#androidCode')
        started=time.monotonic()
        peer=serialization.load_der_public_key(base64.b64decode(idle_ready()[1]['peer']))
        assert time.monotonic()-started < 4
        digest=hashlib.sha256(b'WeRemote device session v1 '+private.exchange(ec.ECDH(),peer)).digest()
        code=bytes(b'ABCDEFGHJKLMNPQRSTUVWXYZ23456789'[b&31] for b in digest[:24])
        proof=hashlib.sha256(b'WeRemote Android v2 '+code).hexdigest()
        return code,proof
    code,proof=accept_request()
    print('PASS: idle Android HTTPS pacing, immediate delivery of a pending offer')
    def phone(index):
        return connect(f'wss://directory.remote.test:{public}/v1/android/assist',
                       sock=socket.create_connection(('127.0.0.1',public)),ssl=clients[index],
                       proxy=None,compression=None,close_timeout=1,additional_headers={'Authorization':'Bearer '+proof})
    for index in (0,6):
        expect_forbidden_upgrade(call, '/v1/android/assist', index, proof)
    with phone(5) as ws:
        invitation=json.loads(ws.recv(timeout=4))
        assert invitation['organization']=='phones' and invitation['operator']=='admin@phones.example'
        assert call('GET','/api/history',admin)[1]==[]
        ws.send('view')
        prk=hmac.digest(invitation['id'].encode(),code,'sha256')
        cipher=AESGCM(hmac.digest(prk,b'WeRemote Android v2 frames\x01','sha256'))
        first=subprocess.check_output(['ffmpeg','-loglevel','error','-f','lavfi','-i','color=blue:size=864x1920:rate=30',
            '-frames:v','1','-c:v','libx264','-threads','1','-preset','ultrafast','-tune','zerolatency','-f','h264','-'])
        ws.send(cipher.encrypt((1).to_bytes(12,'big'),struct.pack('>BBBI',0,4,3,3200000)+first,None))
        page.wait_for_selector('#androidScreen:visible')
        assert page.eval_on_selector('#androidScreen','c=>[c.width,c.height]')==[864,1920]
        assert '3200' in page.inner_text('#androidStats')
        original=page.viewport_size
        for width,height in [(1024,600),(375,700),(640,360)]:
            page.set_viewport_size(dict(width=width,height=height))
            # Inspect the layout without evaluating a JS string inside the CSP-protected page.
            deadline=time.monotonic()+5
            while True:
                box=page.locator('#androidScreen').bounding_box()
                if (box and box['height']>height*.77 and box['y']+box['height']<=height
                        and abs(box['width']/box['height']-.45)<.01):
                    break
                assert time.monotonic()<deadline, (width,height,box)
                page.wait_for_timeout(30)
            assert page.locator('#androidEnd').bounding_box()['y'] < height
        before=page.locator('#androidScreen').bounding_box()['height']
        page.select_option('#androidZoom','2')
        assert page.locator('#androidScreen').bounding_box()['height']>before*1.9
        page.click('#androidPan')
        assert page.get_attribute('#androidPan','aria-pressed')=='true'
        initial_scroll=page.eval_on_selector('#androidStage','el=>el.scrollTop')
        page.mouse.move(320,180)
        page.mouse.down()
        page.mouse.move(320,130)
        page.mouse.up()
        assert page.eval_on_selector('#androidStage','el=>el.scrollTop')>initial_scroll
        page.select_option('#androidZoom','1')
        assert page.is_hidden('#androidPan') and page.is_hidden('#deployment')
        page.set_viewport_size(original)
        if page.evaluate('document.fullscreenEnabled'):
            page.click('#androidFull')
            page.wait_for_selector('#androidSession:fullscreen')
            page.click('#androidFull')
            page.wait_for_selector(':fullscreen',state='detached')
        print('PASS: Android viewer portrait, landscape, zoom, panning and fullscreen')
        assert len(ws.recv(timeout=3))==25
        assert call('GET','/api/history',admin)[1][0]['active']
        page.click('#androidEnd')
    # Hold the next authenticated heartbeat until the console has rendered
    # the gap after the call. Presence must not offer the previous key.
    page.wait_for_selector('#androidViewer',state='hidden')
    page.wait_for_selector('#panel dd:has-text("En attente du téléphone")')
    assert page.inner_text('#fleet tr.selected .status')=='En ligne'
    assert not page.locator('#fleet .connect, #panel .connect').count()
    record=call('GET','/api/devices',admin)[1]['devices'][0]
    assert record['state']=='online' and not record['available'] and not record.get('androidKey')
    assert not call('GET','/api/history',admin)[1][0]['active']
    private,pub=new_offer()
    assert ready()[0]==200
    page.wait_for_selector('#fleet tr.selected .connect',timeout=2500)
    page.click('#fleet tr.selected .connect')
    code,proof=accept_request()
    with phone(5) as ws:
        again=json.loads(ws.recv(timeout=4))
        assert again['id']!=invitation['id']
        ws.send('view')
        page.wait_for_selector('#androidStatus:has-text("En attente de la première image")')
        assert call('GET','/api/history',admin)[1][0]['active']
        print('PASS: Android stays online after ending assistance, fresh offer required for next session')
        assert call('POST','/api/devices/'+device+'/revoke',admin)[0]==204
        try:
            ws.recv(timeout=9)
            raise AssertionError('revocation did not stop the session')
        except ConnectionClosed:
            pass
    page.wait_for_selector('#androidViewer',state='hidden')
    assert page.is_hidden('#deployment') and page.is_visible('#fleetHome')
    assert 'Téléphone test' in page.inner_text('#fleet tr.selected')
    assert ready()[0]==410
    assert call('GET','/api/devices',admin)[1]['devices'][0]['state']=='revoked'
    page.reload()
    page.wait_for_selector('#panel .removeDevice:visible')
    def invitation_proof():
        status, invite=call('POST','/api/android-invitations',admin)
        assert status==200
        normalized=invite['code'].replace('-','')
        return hashlib.sha256(('WeRemote Android enroll v1 '+normalized).encode()).hexdigest()

    # Revoked certificate cannot be re-used or consume another invitation.
    token=invitation_proof()
    assert call('POST','/v1/android/enroll',token,5,b'Android-old')[0]==409
    # Declining leaves the revoked record and its history intact.
    assert call('DELETE','/api/devices/'+device,other)[0]==404
    page.once('dialog',lambda dialog:dialog.dismiss())
    page.click('#panel .removeDevice')
    assert call('GET','/api/history',admin)[1] and call('GET','/api/devices',admin)[1]['devices']
    prompts=[]
    page.once('dialog',lambda dialog:(prompts.append(dialog.message),dialog.accept()))
    page.click('#panel .removeDevice')
    page.wait_for_selector('#empty:visible')
    assert 'historique' in prompts[0] and 'irréversible' in prompts[0]
    assert not call('GET','/api/devices',admin)[1]['devices']
    assert not call('GET','/api/history',admin)[1]
    assert any(e['event']=='device_deleted' for e in call('GET','/api/security',admin)[1])
    assert call('DELETE','/api/devices/'+device,admin)[0]==404 and ready()[0]==410
    page.close()
    print('PASS: confirmed permanent deletion of revoked phone and history, cross-tenant refusal and audit')
    assert call('POST','/v1/android/enroll',token,6,b'Android-new')[0]==200
    assert call('POST','/v1/android/ready',client=6,body=pub)[0]==200
    assert call('POST','/v1/android/push-stop',client=6)[0]==204
    assert call('POST','/v1/android/ready',client=6,body=pub)[0]==200
    assert call('POST','/v1/android/unlink',client=6)[0]==204
    assert call('POST','/v1/android/unlink',client=6)[0]==204
    assert call('POST','/v1/android/ready',client=6,body=pub)[0]==410

    token=invitation_proof()
    assert call('POST','/v1/android/preview',token,6)[0]==200
    def apk_link():
        status,body=call('POST','/api/android-package/qr',admin)
        assert status==200 and 0<body['validFor']<=300
        qr=zxingcpp.read_barcode(Image.open(io.BytesIO(base64.b64decode(body['qr']))))
        url=urlsplit(qr.text)
        return url.path+'?'+url.query
    old,active=apk_link(),apk_link()
    assert call('GET',old,client=0)[0]==404 and call('HEAD',active,client=0)[0]==200
    assert call('POST','/api/auth/logout',admin,body=b'{}',extra={'Content-Type':'application/json'})[0]==204
    assert call('GET',active,client=0)[0]==404
    assert call('POST','/v1/android/preview',token,6)[0]==403
    assert call('POST','/v1/android/enroll',token,6,b'No-session')[0]==403
    print('PASS: Android local unlink, revoked certificate, pending invitation invalidated on logout')
    print('PASS: phone enrollment QR read from Chromium, certificate, tenant and session binding, AVC, history, live revocation')


def check(folder, compose, env, offline):
    import socket
    server, _ = certificate(folder, 'server')
    clients = []
    for i in range(11 if os.getenv('WEREMOTE_PUBLIC_TEST') else 7):
        ctx = ssl.create_default_context(cafile=str(server))
        if i:
            ctx.load_cert_chain(*certificate(folder, str(i)))
        clients.append(ctx)
    (folder/'mail').mkdir()
    subprocess.run(['go','build','-o',folder/'smtp-test','tests/testdata/smtp.go'],check=True,env=dict(os.environ,CGO_ENABLED='0'))
    issuer=offline/'issuer'
    key=offline/'issuer.wrkey'
    subprocess.run(['go','build','-o',issuer,'./cmd/weremote-license'],check=True)
    public_key=subprocess.check_output([issuer,'keygen','-key',key],text=True).strip().split('=',1)[1]
    # Legacy switches copied from an older .env must no longer open public endpoints.
    ops_address='operations@example.test'
    env.update(DIRECTORY_GUESTS='true',DIRECTORY_GUEST_TECHNICIANS='true',OPS_ALERT_EMAIL=ops_address)
    env.update(DIRECTORY_LICENSE_PUBLIC_KEY=public_key,DIRECTORY_LICENSE_REQUIRED='false',
               DIRECTORY_MAX_SESSIONS='50',DIRECTORY_MAX_USER_SESSIONS='3',DIRECTORY_MAX_ORG_SESSIONS='10')
    def issue(tenant,revision=1,users=None,devices=None):
        extra=[]
        if users is not None: extra.extend(['-users',str(users)])
        if devices is not None: extra.extend(['-devices',str(devices)])
        return subprocess.check_output([issuer,'issue','-key',key,'-origin',origin,'-tenant',tenant,
            '-revision',str(revision),'-sessions','1','-per-user','1','-until','2099-12-31',*extra],text=True).strip()
    def activate(account,token):
        return call('POST','/api/license',account,body=json.dumps({'token':token}).encode(),
                    extra={'Content-Type':'application/json'})[0]
    compose('up', '--build', '-d', '--wait')
    public, private = (int(compose('port', 'weremote', port).split(':')[-1])
                       for port in ('8443', '8080'))

    origin = f'http://localhost:{private}'
    shared=False

    def sql(statement):
        compose('exec', '-T', 'db', 'psql', '-v', 'ON_ERROR_STOP=1', '-U',
                'postgres', '-d', 'weremote', '-c', statement)

    def call(method, path, token='', client=None, body=b'', extra=None):
        if shared:
            host='console.test' if client is None else 'directory.remote.test'
            conn=HTTPSConnection(host, public, context=clients[client or 0], timeout=9)
            conn._create_connection=lambda addr,*args:socket.create_connection(('127.0.0.1',public),9)
        else:
            conn = (HTTPConnection('127.0.0.1', private, timeout=5) if client is None else
                    HTTPSConnection('127.0.0.1', public, context=clients[client], timeout=5))
        try:
            headers = {'Authorization': 'Bearer ' + token} if token else {}
            if client is None:
                headers = {'Host': origin.split('://')[1], 'Origin': origin, 'X-WeRemote': '1'}
                if token:
                    headers['Cookie'] = '__Host-weremote=' + token
            headers.update(extra or {})
            conn.request(method, path, body, headers)
            res = conn.getresponse()
            data = res.read()
            return res.status, json.loads(data) if res.status == 200 and method!='HEAD' else res.headers
        finally:
            conn.close()

    def check_device_quota(browser, owner, other_org):
        # Nine offline enrollments, plus three historical records that do not count.
        sql("""INSERT INTO devices(tenant,id,fingerprint,hostname,android,expires,revoked,locked_access)
            SELECT 'charlie',lpad(n::text,32,'0'),convert_to('mixed-'||n,'UTF8'),'PC-'||n,n%2=0,
            CASE WHEN n=10 THEN now()-interval '1 day' ELSE now()+interval '1 year' END,
            CASE WHEN n=11 THEN now() END,n=12 FROM generate_series(1,12) n""")

        def capacity():
            return call('GET','/api/devices',owner)[1]['capacity']

        requests=[]
        for i in [7,8,9,10]:
            if i%2:
                requests.append(('/v1/enroll',invite(owner),i))
            else:
                status,invitation=call('POST','/api/android-invitations',owner)
                assert status==200
                normalized=invitation['code'].replace('-','')
                proof=hashlib.sha256(('WeRemote Android enroll v1 '+normalized).encode()).hexdigest()
                requests.append(('/v1/android/enroll',proof,i))
        assert capacity()['devices']==9 and capacity()['deviceLimit']==10

        def claim(params):
            return call('POST',*params,b'Quota-Test')

        def full(result):
            status,headers=result
            assert status==409 and headers.get('X-WeRemote-Limit')=='quota_devices',status

        with ThreadPoolExecutor(max_workers=4) as pool:
            outcomes=list(pool.map(claim,requests))
        waiting=[params for params,result in zip(requests,outcomes) if result[0]==409]
        assert len(waiting)==3 and capacity()['devices']==10, [r[0] for r in outcomes]
        for params,result in zip(requests,outcomes):
            if params in waiting:
                full(result)
            else:
                assert result[0]==(201 if params[0]=='/v1/enroll' else 200)
        for route in ['invitations','android-invitations']:
            full(call('POST','/api/'+route,owner))
            assert call('POST','/api/'+route,other_org)[0]==200
        print('PASS: one shared tenth device across concurrent Android and Windows codes, isolated from other tenants')

        tab=browser.new_page(locale='fr-FR')
        tab.set_default_timeout(6000)
        tab.context.add_cookies([dict(name='__Host-weremote',value=owner,url=origin+'/',secure=True,httpOnly=True,sameSite='Strict')])
        tab.goto(origin)
        tab.click('#invite')
        assert tab.inner_text('#inviteUsage')=='10 / 10' and tab.is_disabled('#generateCode')
        assert 'Révoquez' in tab.inner_text('#quotaNotice')
        tab.click('#deviceForm [data-close]')
        tab.click('#settings')
        tab.click('#licenseButton')
        assert tab.inner_text('#deviceUsage')=='10 / 10'
        tab.close()

        # The losing invitations stay usable until their original expiry.
        assert call('POST','/api/devices/'+str(1).zfill(32)+'/revoke',owner)[0]==204
        assert capacity()['devices']==9
        assert claim(waiting.pop())[0] in (200,201)
        full(claim(waiting[0]))
        # The two unspent codes now compete for the single extra licensed place.
        assert activate(owner,issue('charlie',devices=11))==204
        assert capacity()['deviceLimit']==11 and not capacity().get('userLimit')
        with ThreadPoolExecutor(max_workers=2) as pool:
            outcomes=list(pool.map(claim,waiting))
        assert sum(r[0] in (200,201) for r in outcomes)==1
        pending=next(params for params,result in zip(waiting,outcomes) if result[0]==409)
        full(claim(pending))
        for route in ['invitations','android-invitations']:
            full(call('POST','/api/'+route,owner))
        assert activate(owner,issue('charlie',2,devices=10))==409
        assert capacity()['revision']==1 and capacity()['devices']==11
        assert activate(owner,issue('charlie',2,users=2))==204
        assert not capacity().get('deviceLimit') and capacity()['userLimit']==2
        assert claim(pending)[0] in (200,201)

        # Both invitations are valid until a concurrent activation fills the last slot.
        offers=[join_token(owner,'charlie',login) for login in ('first','second')]
        flows=[auth('setup',token_value=token)[1]['flow'] for token in offers]
        assert capacity()['users']==1
        def register(flow):
            return auth('signup',flow=flow,name='New User',password=secret_login,factor='email')
        def user_limit(result):
            status,headers=result
            assert status==409 and headers.get('X-WeRemote-Limit')=='quota_users',status
        with ThreadPoolExecutor(max_workers=2) as pool:
            outcomes=list(pool.map(register,flows))
        assert sorted(r[0] for r in outcomes)==[204,409]
        user_limit(next(r for r in outcomes if r[0]==409))
        user_limit(auth('team/invite',owner,email=address('charlie','extra'),role='admin'))
        assert capacity()['users']==2
        assert activate(owner,issue('charlie',3,users=1))==409
        assert capacity()['revision']==2
        member=next(m for m in call('GET','/api/team',owner)[1] if not m['pending'])
        assert auth('team/disable',owner,id=member['id'])[0]==204
        assert capacity()['users']==1
        assert activate(owner,issue('charlie',3,users=1,devices=12))==204
        assert capacity()['userLimit']==1 and capacity()['deviceLimit']==12
        user_limit(auth('team/invite',owner,email=address('charlie','extra'),role='admin'))
        print('PASS: signed account and device limits, concurrent activation, deactivation and undersized renewal')
        assert capacity()['devices']==12 and presence(7)==204
        sql("UPDATE tenants SET session_license='',license_revision=0 WHERE slug='charlie'")
        full(call('POST','/api/invitations',owner))
        assert capacity()['devices']==12 and presence(7)==204
        print('PASS: device meter, slot release, pending codes, signed upgrade and existing fleets above ten')

    def windows_token(value):
        assert re.fullmatch(r'WR2-[A-Za-z0-9_-]+',value)
        host='directory.remote.test' if public==443 else f'directory.remote.test:{public}'
        assert host not in value and 'https://' not in value and len(value)<=404
        payload=base64.urlsafe_b64decode(value[4:]+'='*(-len(value)%4))
        assert payload[:-32]==('https://'+host).encode()+b'\0'
        return payload[-32:].hex()

    def invite(admin):
        status, data = call('POST', '/api/invitations', admin)
        assert status == 200, status
        return windows_token(data['code'])

    def enroll(token, client):
        return call('POST', '/v1/enroll', token, client, b'WIN10-TEST')[0]

    def presence(client):
        return call('POST', '/v1/presence', client=client)[0]

    def devices(admin):
        status, data = call('GET', '/api/devices?tenant=bravo', admin)
        assert status == 200
        return data['devices']

    seeds={}
    used_codes={}
    secret_login='Secure-test-Credentials-99!'
    def auth(path,token='',flow='',**fields):
        if 'token_value' in fields:fields['token']=fields.pop('token_value')
        return call('POST','/api/auth/'+path,token,body=json.dumps(fields).encode(),
                    extra={'Content-Type':'application/json','X-WeRemote-Flow':flow})

    def cookie(res):
        status,headers=res
        assert status==204, status
        value=headers['Set-Cookie']
        assert 'HttpOnly' in value and 'Secure' in value and 'SameSite=Strict' in value
        return value.split(';')[0].split('=',1)[1]

    seen=set()
    def mail(address,code=False,notice=False,reset=False,subject=None):
        for _ in range(90):
            for file in (folder/'mail').iterdir():
                if file in seen:continue
                msg=BytesParser(policy=policy.default).parsebytes(file.read_bytes())
                if msg['To']!=address:continue
                content=mail_text(msg)
                if not content:continue
                if subject:
                    if msg['Subject']!=subject:continue
                    assert msg['Message-ID'] and 'UTC' in content
                    assert all(s not in content for s in ('#activate=', '#reset=',secret_login, 'https://','http://'))
                    seen.add(file)
                    return content
                if reset:
                    if '#reset=' not in content:continue
                    assert origin+'/#reset=' in content and '15 minutes' in content
                    seen.add(file)
                    return content.split('#reset=')[1][:64]
                if notice:
                    if not ('compte activé' in msg['Subject'] or 'account activated' in msg['Subject']):continue
                    assert '#activate=' not in content and secret_login not in content
                    seen.add(file)
                    return content
                seen.add(file)
                if code:return re.search(r'\b[0-9]{6}\b',content).group()
                assert origin+'/#activate=' in content
                return content.split('#activate=')[1][:64]
            time.sleep(.1)
        raise AssertionError('No mail received for '+address)
    def address(tenant,login='admin'):
        return login+'@'+tenant+'.example'
    def join_token(a,tenant,login,role='admin',site='',group=''):
        email=address(tenant,login)
        status,_=auth('team/invite',a,email=email,role=role,site=site,group=group)
        assert status==204,status
        return mail(email)
    def signup(tenant,login='admin',invitation=''):
        email=address(tenant,login)
        if not invitation:
            assert auth('request',tenant=tenant,email=email)[0]==204
            invitation=mail(email)
        status,info=auth('setup',token_value=invitation)
        assert status==200 and info['data']['tenant']==tenant and info['data']['email']==email,status
        seed=info['data']['secret']
        seeds[tenant,login]=seed
        used_codes[tenant,login]=otp(seed)
        result=auth('signup',flow=info['flow'],name='Demo User',factor='totp',password=secret_login,code=used_codes[tenant,login])
        assert result[0]==204,result[0]
        assert auth('signup',flow=info['flow'],name='Demo User',factor='totp',password=secret_login,code=otp(seed))[0]==400
        assert auth('setup',token_value=invitation)[0]==403
        return cookie(result)
    def login(tenant,code):
        status,info=auth('login',email=address(tenant).upper(),password=secret_login)
        assert status==200 and info['data']['factor']=='totp',status
        return auth('factor',flow=info['flow'],code=code)
    def reset_sessions(tenant):
        seed=seeds[tenant,'admin']
        session=cookie(login(tenant,otp(seed,1)))
        assert auth('team/reset',session)[0]==204
        return session

    def check_fallback(owner,tenant):
        email=address(tenant)
        def challenge(enabled=True):
            status,res=auth('login',email=email,password=secret_login)
            assert status==200 and res['data']=={'factor':'totp','emailFallback':enabled}
            return res['flow']
        assert auth('factor/email',flow=challenge(False))[0]==401
        assert auth('email-fallback/enable',owner)[0]==204
        assert auth('factor/email',flow=challenge(),email='other@test.example')[0]==401
        original=challenge()
        status,res=auth('factor/email',flow=original)
        assert status==200 and res['data']['factor']=='email_fallback'
        code=mail(email,True)
        assert auth('factor/email',flow=original)[0]==401
        assert auth('factor',flow=original,code=code)[0]==401
        result=auth('factor',flow=res['flow'],code=code,trust=True)
        session=cookie(result)
        assert '__Host-weremote-browser=' not in str(result[1])
        assert auth('factor',flow=res['flow'],code=code)[0]==401
        account=call('GET','/api/devices',session)[1]['account']
        assert account['factor']=='totp' and not account['recent'] and not account['canSetEmailFallback']
        assert auth('backup',session)[0]==403
        assert auth('email-fallback/disable',session)[0]==403
        assert auth('register/start',session)[0]==403
        assert 'signin_email_fallback' in {e['event'] for e in call('GET','/api/security',owner)[1]}
        flow=auth('factor/email',flow=challenge())[1]['flow']
        code=mail(email,True)
        wrong='111111' if code=='000000' else '000000'
        assert auth('factor',flow=flow,code=wrong)[0]==401
        assert auth('factor',flow=flow,code=code)[0]==401
        flow=auth('factor/email',flow=challenge())[1]['flow']
        code=mail(email,True)
        assert auth('email-fallback/disable',owner)[0]==204
        assert call('GET','/api/devices',session)[0]==401
        assert auth('email-fallback/enable',owner)[0]==204
        assert auth('factor',flow=flow,code=code)[0]==401
        print('PASS: public email fallback requires an opt-in and live challenge, single attempt, scoped rights and revocation')

    def signup_status(email,tenant):
        result=compose('exec','-T','weremote','/directory','signup-status',input=email+'\n'+tenant+'\n')
        assert email not in result
        return result

    requested='WeRemote · Demande d’inscription'
    activated='WeRemote · Inscription validée'
    assert ops_address not in str(call('GET','/api/options')[1])
    old=secrets.token_hex(32)
    sql("INSERT INTO tenants(slug,admin_hash) VALUES ('alpha',decode('%s','hex'))" % hashlib.sha256(old.encode()).hexdigest())
    assert call('GET','/api/devices',extra={'Authorization':'Bearer '+old})[0]==401
    assert auth('setup',tenant='alpha',login='attendant')[0]==400
    assert auth('request',tenant='bad',email='invalid')[0]==400
    assert auth('bootstrap',token_value=old,email=address('alpha'))[0]==204
    assert auth('request',tenant='junk',email='temp@Sub.YOPmail.fr')[0]==422
    bootstrap=mail(address('alpha'))
    prior=secrets.token_hex(32)
    sql("INSERT INTO invitations(tenant,token_hash) VALUES ('alpha',decode('%s','hex'))" % hashlib.sha256(prior.encode()).hexdigest())
    device_subject='WeRemote · Nouvel appareil enregistré'
    revoked_subject='WeRemote · Appareil révoqué'
    deleted_subject='WeRemote · Appareil supprimé'
    closed_subject='WeRemote · Organisation clôturée'
    reject=folder/'reject-mail'
    reject.touch()
    assert enroll(prior,4)==201 and presence(4)==204
    for _ in range(25):
        if 'device notice=registered status=smtp_failed attempt=1 reason=smtp_451' in compose('logs','weremote'):break
        time.sleep(.25)
    else: raise AssertionError('No device notification retry')
    reject.unlink()
    sql("UPDATE device_notices SET due=now() WHERE attempts=1")
    registered_notice=mail(ops_address,subject=device_subject)
    assert 'Organisation : alpha' in registered_notice and 'Appareil : WIN10-TEST' in registered_notice
    assert 'Plateforme : Windows' in registered_notice and prior not in registered_notice
    print('PASS: independent device alert delivery after SMTP failure, fallback to host name')
    a=signup('alpha',invitation=bootstrap)
    assert auth('request',tenant='bravo',email=address('bravo'))[0]==204
    activation=mail(address('bravo'))
    request_notice=mail(ops_address,subject=requested)
    assert address('bravo') in request_notice and activation not in request_notice
    assert 'Lien en attente' in signup_status(address('bravo').upper(),'Bravo')
    assert auth('request',tenant='bravo',email=address('bravo'))[0]==204
    assert auth('setup',token_value=activation)[0]==200
    assert 'notice=activated' not in compose('logs','weremote')
    b=signup('bravo',invitation=activation)
    activation_notice=mail(ops_address,subject=activated)
    assert address('bravo') in activation_notice and activation not in activation_notice
    status=signup_status(address('bravo'),'BRAVO')
    assert 'déjà rattachée' in status and 'déjà utilisé' in status
    print('PASS: request and committed activation only, private signup diagnostic and no secrets in operator mail')
    assert auth('team/invite',a,email='second@alpha.example',role='admin')[0]==409
    free=call('GET','/api/devices',a)[1]['capacity']
    assert free['status']=='default' and free['limit']==free['perUser']==1
    assert activate(a,issue('alpha'))==204
    assert auth('team/invite',a,email='owner@mailinator.com',role='admin')[0]==422
    # Previously sent invitations must also be blocked after a list update.
    dormant=secrets.token_hex(32)
    digest=hashlib.sha256(dormant.encode()).hexdigest()
    sql("INSERT INTO email_links(token_hash,purpose,tenant,email) VALUES(decode('%s','hex'),'invite','alpha','a@yopmail.fr')" % digest)
    assert auth('setup',token_value=dormant)[0]==403
    sql("DELETE FROM email_links WHERE token_hash=decode('%s','hex')" % digest)
    print('PASS: disposable addresses rejected for self signup, team invitations and pending activation')
    assert presence(4)==204 and devices(a)[0]['name']=='WIN10-TEST' and devices(b)==[]
    sql("DELETE FROM devices WHERE tenant='alpha'")
    print('PASS: existing device certificate retained across web migration')
    assert auth('bootstrap',token_value=old,email='other@test.example')[0]==403
    assert login('alpha',used_codes['alpha','admin'])[0]==401
    assert auth('login',tenant='alpha',email=address('alpha'),password=secret_login)[0]==400
    assert auth('request',tenant='alpha',email='other@test.example')[0]==204
    assert auth('request',tenant='extra',email=address('alpha'))[0]==204
    reject=folder/'reject-mail'
    reject.touch()
    assert auth('request',tenant='outage',email=address('outage'))[0]==204
    for _ in range(25):
        logs=compose('logs','weremote')
        if 'notice=requested status=smtp_failed attempt=1 reason=smtp_451' in logs:break
        time.sleep(.25)
    else: raise AssertionError('No operator retry')
    assert all(x in logs for x in ('link=smtp_failed reason=smtp_451','link=smtp_accepted',
        'link=rate_limited','email_taken=true','organization_taken=true'))
    assert all(x not in logs for x in (address('alpha'),address('outage'),ops_address,activation))
    assert 'Aucun lien actif' in signup_status(address('outage'),'outage')
    reject.unlink()
    assert call('POST','/api/invitations',a,extra={'Origin':'https://example.net'})[0]==403
    assert call('POST','/api/invitations',a,extra={'X-WeRemote':''})[0]==403
    # A private console must know its agent endpoint before issuing a Windows code.
    assert call('POST','/api/invitations',a)[0]==422
    # Simulate the last release's active and expired invitations before migration.
    sql("""INSERT INTO email_links(token_hash,purpose,tenant,email,expires) VALUES
        ('older','invite','alpha','older@alpha.example',now()+interval '20 minutes'),
        ('expired','invite','alpha','expired@alpha.example',now()-interval '1 minute')""")
    env.update(DIRECTORY_HOST='directory.remote.test',DIRECTORY_PORT=str(public))
    compose('up','--no-build','--wait','-d','weremote')
    sql("UPDATE signup_notices SET due=now() WHERE attempts=1 AND due>now()")
    assert address('outage') in mail(ops_address,subject=requested)
    print('PASS: SMTP rejection, duplicate and rate-limit diagnostics, operator retry after restart')
    print('PASS: missing agent DNS blocks Windows invitations until the administrator configures the endpoint')
    join=join_token(a,'alpha','support')
    # Advance both the old and the new links well past the former half hour.
    sql("""UPDATE email_links SET created=created-interval '90 days',expires=expires-interval '90 days'
        WHERE tenant='alpha' AND purpose='invite'""")
    assert {u['email'] for u in call('GET','/api/team',a)[1] if u['pending']}=={
        'older@alpha.example','support@alpha.example'}
    assert auth('team/cancel',a,email='older@alpha.example')[0]==204
    print('PASS: new and active team invitations survive 90 days without reviving expired links')
    # Simulate a transient SMTP outage after invitation delivery. The member
    # can still sign in, and the same notice is retried once SMTP recovers.
    reject = folder / 'reject-mail'
    reject.touch()
    teammate=signup('alpha','support',join)
    for _ in range(20):
        if 'member_notice_failed attempt=1' in compose('logs','weremote'):
            break
        time.sleep(.25)
    else:
        raise AssertionError('No pending notification retry')
    reject.unlink()
    sql("UPDATE member_notices SET due=now() WHERE attempts=1 AND due>now()")
    notice=mail(address('alpha'),notice=True)
    assert 'support@alpha.example' in notice and 'Administrateur' in notice and 'UTC' in notice
    print('PASS: verified owner receives a creation notice after signup despite a transient SMTP failure')
    # A license change while accepting an invitation must invalidate the flow.
    pending_link=join_token(a,'alpha','late')
    setup=auth('setup',token_value=pending_link)[1]
    sql("UPDATE tenants SET session_license='',license_revision=0 WHERE slug='alpha'")
    assert auth('setup',token_value=pending_link)[0]==403
    assert auth('signup',flow=setup['flow'],name='Late',password=secret_login,factor='email')[0]==409
    assert call('GET','/api/devices',teammate)[0]==401
    assert auth('login',email=address('alpha','support'),password=secret_login)[0]==403
    assert call('GET','/api/devices',a)[0]==200
    assert activate(a,issue('alpha'))==204
    assert auth('team/cancel',a,email=address('alpha','late'))[0]==204
    print('PASS: one free owner, pending team activation, old session and new login blocked, license restored')
    assert auth('setup',token_value=join)[0]==403
    assert auth('team/invite',teammate)[0]==403
    networks='/api/console-networks'
    def network_change(session,entries,version=0,**extra):
        data={'entries':entries,'enabled':bool(entries),'version':version,**extra}
        return call('PUT',networks,session,body=json.dumps(data).encode(),extra={'Content-Type':'application/json'})
    code,current=call('GET',networks,teammate,extra={'X-Forwarded-For':'203.0.113.1'})
    assert code==200 and current['entries']==[] and current['version']==0 and current['recent']
    assert current['ip'] and current['ip']!='203.0.113.1'
    assert network_change(teammate,[current['ip']],tenant='bravo')[0]==400
    assert network_change(teammate,[],enabled=True)[0]==400
    assert network_change(teammate,['203.0.113.0/24'])[0]==422
    assert network_change(teammate,['203.0.113.42/24'])[0]==400
    assert network_change(teammate,[],1)[0]==409
    assert network_change(teammate,[])==(200,{'changed':False})
    assert call('GET',networks)[0]==401
    print('PASS: delegated admin, strict network validation, no self-lockout and no stale edits')
    def fingerprint(client):
        return hashlib.sha256(ssl.PEM_cert_to_DER_cert((folder/(str(client)+'.crt')).read_text())).hexdigest()

    def pair(parent, grant):
        common={'X-WeRemote-Capability':'control-v2','X-WeRemote-Logon':'1-123456'}
        panel={**common,'X-WeRemote-Instance':'17-42','X-WeRemote-Link':fingerprint(3),
               'X-WeRemote-Grant':grant,'X-WeRemote-Desktop':'locked'}
        service={**common,'X-WeRemote-Parent':fingerprint(parent),'X-WeRemote-Access':'paired-v2'}
        return panel,service

    def heartbeat(client,headers):
        return call('POST','/v1/availability',client=client,extra=headers)
    def lockbeat(headers,client=3):
        return call('POST','/v1/lock-availability',client=client,extra=headers)

    assert call('GET','/api/installer')[0]==401
    assert call('POST','/api/invitations',a,body=b'{"lockedAccess":true}')[0]==400
    assert call('POST','/v1/enroll-lock',invite(a),4,b'LOCK')[0]==404
    assert enroll(invite(a),4)==201
    lock_path='/api/devices/'+devices(a)[0]['id']
    lock_pw=b'Lock-Test-Secret-001'
    status,headers=call('POST','/v1/password',client=4,body=lock_pw)
    assert status==204
    panel,service=pair(4,headers['X-WeRemote-Grant'])
    assert lockbeat(service)[0]==403
    assert heartbeat(4,panel)[0]==204
    assert lockbeat(service,2)[0]==403
    assert lockbeat({**service,'X-WeRemote-Logon':'1-99'})[0]==403
    assert lockbeat({**service,'X-WeRemote-Parent':fingerprint(2)})[0]==403
    assert lockbeat(service)[0]==204
    locked,=devices(a)
    assert locked['id']==lock_path.split('/')[-1] and locked['lockedAccess'] and locked['password']
    assert devices(teammate)==[locked] and devices(b)==[]
    for route in ['/requests','/control']:
        assert call('POST',lock_path+route,a)[0]==409
    def open_lock(operator, password=lock_pw):
        return call('POST',lock_path+'/password',operator,body=password,extra={'X-WeRemote-Desktop':'locked'})[0]
    def age_session(token):
        session_hash=hashlib.sha256(token.encode()).hexdigest()
        sql("UPDATE console_sessions SET created=now()-interval '1 hour' WHERE token_hash=decode('%s','hex')" % session_hash)
        assert not call('GET','/api/devices',token)[1]['account']['recent']
    assert open_lock('')==401
    assert open_lock(b)==409
    assert call('POST',lock_path+'/password',a,body=lock_pw)[0]==409
    age_session(a)
    assert network_change(a,[current['ip']])[0]==403
    assert activate(a,issue('alpha'))==403
    assert heartbeat(4,panel)[0]==204 and lockbeat(service)[0]==204
    assert open_lock(a,lock_pw+b'wrong')==403
    assert open_lock(a)==409
    sql("UPDATE devices SET password_next=now() WHERE tenant='alpha'")
    assert open_lock(a)==200
    assert not call('GET',networks,a)[1]['recent']
    print('PASS: an older owner session can unlock with the device password without refreshing administrative rights')
    status,headers=lockbeat(service)
    assert status==204 and headers['X-WeRemote-State']=='approved' and headers['X-WeRemote-Grant']==fingerprint(3)
    locked_panel = heartbeat(4,panel)[1]
    assert 'X-WeRemote-Request' not in locked_panel
    assert 'X-WeRemote-Operator' not in headers and 'X-WeRemote-Operator' not in locked_panel
    # Simulate the short transfer window with a different process or logon.
    for field in ['X-WeRemote-Instance','X-WeRemote-Logon','X-WeRemote-Link']:
        sql("UPDATE devices SET lock_phase='switching',control_used=true WHERE tenant='alpha'")
        changed={**panel,'X-WeRemote-Desktop':'open',field:'3-8' if field!='X-WeRemote-Link' else fingerprint(1)}
        assert 'X-WeRemote-Request' not in heartbeat(4,changed)[1]
        assert devices(a)[0]['decision']=='expired'
        assert heartbeat(4,panel)[0]==204 and lockbeat(service)[0]==204
        sql("UPDATE devices SET password_next=now() WHERE tenant='alpha'")
        assert open_lock(teammate)==200
        assert lockbeat(service)[1]['X-WeRemote-State']=='approved'
    sql("UPDATE devices SET lock_phase='switching',decision_until=now() WHERE tenant='alpha'")
    assert 'X-WeRemote-Request' not in heartbeat(4,{**panel,'X-WeRemote-Desktop':'open'})[1]
    assert devices(a)[0]['decision']=='expired'
    assert call('POST',lock_path+'/revoke',a)[0]==204
    assert call('POST',lock_path+'/revoke',a)[0]==404
    assert lockbeat(service)[0]==403 and heartbeat(4,panel)[0]==403
    sql("DELETE FROM devices WHERE tenant='alpha'")
    sql("UPDATE console_sessions SET created=now() WHERE token_hash=decode('%s','hex')" % hashlib.sha256(a.encode()).hexdigest())
    print('PASS: single enrollment, owner and admin unlock, stale or mismatched handoff, revocation')
    member=call('GET','/api/team',a)[1][0]
    assert auth('team/disable',b,id=member['id'])[0]==404
    assert auth('team/disable',a,id=member['id'])[0]==204
    join=join_token(a,'alpha','cancelled')
    pending=auth('setup',token_value=join)[1]
    assert auth('team/cancel',a,email=address('alpha','cancelled'))[0]==204
    assert auth('signup',flow=pending['flow'],name='Cancelled',password=secret_login,factor='email')[0]==409
    assert call('GET','/api/devices',teammate)[0]==401
    prior_session=signup('alpha','legacy',join_token(a,'alpha','legacy'))
    sql("UPDATE admins SET email=NULL, login='ancien' WHERE email='legacy@alpha.example'")
    assert auth('migrate',email='verified@alpha.example',tenant='alpha',login='ancien',password=secret_login,code=otp(seeds['alpha','legacy'],1))[0]==204
    migration=mail('verified@alpha.example')
    assert auth('setup',token_value=migration)[1]['purpose']=='migrate'
    assert auth('confirm',token_value=migration)[0]==204
    assert auth('confirm',token_value=migration)[0]==409
    assert call('GET','/api/devices',prior_session)[0]==401
    assert auth('login',email='verified@alpha.example',password=secret_login)[1]['data']['factor']=='totp'
    print('PASS: web signup, migration, TOTP, origin, admin invitation and revocation')
    assert call('GET','/api/security')[0]==401
    assert auth('backup')[0]==401
    assert auth('forgot',email='missing@example.org')[0]==204
    assert auth('forgot',email='verified@alpha.example')[0]==204
    expired_reset=mail('verified@alpha.example',reset=True)
    assert auth('setup',token_value=expired_reset)[0]==403
    sql("UPDATE password_resets SET expires=now()-interval '1 minute'")
    assert auth('reset',token_value=expired_reset,password=secret_login)[0]==403
    assert auth('reset',token_value=migration,password=secret_login)[0]==403
    assert auth('forgot',email=address('bravo'))[0]==204
    reset=mail(address('bravo'),reset=True)
    old=auth('backup',b)[1]
    codes=auth('backup',b)[1]
    assert len(set(codes))==10 and not set(codes).intersection(old)
    def use_backup(password,code):
        res=auth('login',email=address('bravo'),password=password,factor='backup')
        assert res[0]==200
        return auth('factor',flow=res[1]['flow'],code=code,trust=True)
    assert use_backup(secret_login,old[0])[0]==401
    attempt=auth('login',email=address('bravo'),password=secret_login,factor='backup')[1]
    assert auth('reset',token_value=reset,password='short')[0]==400
    updated='Updated-Credentials-1862!'
    with ThreadPoolExecutor(max_workers=2) as pool:
        status=list(pool.map(lambda _:auth('reset',token_value=reset,password=updated)[0],range(2)))
    assert sorted(status)==[204,403]
    assert call('GET','/api/security',b)[0]==401
    assert auth('factor',flow=attempt['flow'],code=codes[0])[0]==401
    result=use_backup(updated,codes[0])
    b=cookie(result)
    assert '__Host-weremote-browser=' not in str(result[1])
    assert use_backup(updated,codes[0])[0]==401
    assert all(x['account']==address('bravo') for x in call('GET','/api/security',b)[1])
    assert all(x['account']!=address('bravo') for x in call('GET','/api/security?tenant=bravo',a)[1])
    assert 'password_reset' in {x['event'] for x in call('GET','/api/security',b)[1]}
    assert all(value not in compose('logs','weremote') for value in (codes[0],updated,reset))
    print('PASS: single use and rotation, concurrent and expired resets, revoked sessions and tenant audit isolation')
    assert call('GET', '/api/devices')[0] == 401
    assert call('GET', '/api/devices', a, 1)[0] == 404
    assert presence(1) == 403
    expired = invite(a)
    sql("UPDATE invitations SET expires=now()-interval '1 minute'")
    assert enroll(expired, 1) == 403
    for invalid in [b'null',b'{}{}',b'{"tenant":"bravo"}',b'{"site":1}',b'{"favorite":true}',
                    json.dumps({'alias':'a'*65}).encode(),json.dumps({'group':'one\ntwo'}).encode()]:
        assert call('POST','/api/invitations',a,body=invalid)[0]==400
    assignment={'alias':'Accueil Nord','site':'Paris','group':'Support'}
    status,invitation=call('POST','/api/invitations',a,body=json.dumps({**assignment,'site':' Paris '}).encode())
    assert status==200 and devices(a)==[]
    token=windows_token(invitation['code'])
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
    assert all(alpha[0][key]==value and bravo[0][key]=='' for key,value in assignment.items())
    assert alpha[0]['clientRevision']==''
    for revision in ['a'*40, 'b'*41, '<unknown>']:
        assert call('POST','/v1/presence',client=winner,extra={'X-WeRemote-Revision':revision})[0]==204
        reported=devices(a)[0]
        assert reported['clientRevision']==(revision if len(revision)==40 else '')
        assert 'clientVersion' not in reported and 'updateStatus' not in reported
    assert devices(b)[0]['clientRevision']==''
    print('PASS: atomic assignment and client metadata, invalid and legacy payloads')
    assert alpha[0]['state'] == 'online' and bravo[0]['state'] == 'offline'
    assert alpha[0]['lastSeen'] and bravo[0]['lastSeen'] is None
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
    tech=signup('alpha','tech',join_token(a,'alpha','tech','technician','Lyon','Compta'))
    assert len(devices(tech))==1
    assert activate(tech,issue('alpha'))==403
    assert not call('GET','/api/devices',tech)[1]['capacity'].get('canImport')
    assert {x['account'] for x in call('GET','/api/security',tech)[1]}=={address('alpha','tech')}
    assert call('POST','/api/invitations',tech)[0]==403
    assert call('PATCH',path,tech,body=change)[0]==403
    assert call('POST',path+'/revoke',tech)[0]==403
    assert call('DELETE',path,tech)[0]==403
    assert call('DELETE',path,a)[0]==404
    assert call('GET','/api/team',tech)[0]==403
    assert call('GET',networks,tech)[0]==403 and network_change(tech,[])[0]==403
    assert call('GET','/api/android-package',tech)[0]==403
    assert call('POST','/api/android-package/qr',tech)[0]==403
    assert call('POST','/api/android-package/qr')[0]==401
    assert call('POST','/api/android-package/qr',a)[0]==404
    assert call('GET','/android/assist',tech)[0]==403
    # A technician can unlock only within the assigned site and optional group.
    status,headers=call('POST','/v1/password',client=winner,body=lock_pw)
    assert status==204
    panel,service=pair(winner,headers['X-WeRemote-Grant'])
    lock_path=path
    assert heartbeat(winner,panel)[0]==204 and lockbeat(service)[0]==204
    assert devices(tech)[0]['password'] and open_lock(tech)==200
    assert lockbeat(service)[1]['X-WeRemote-State']=='approved'
    assert call('PATCH',path,a,body=change)[0]==204
    assert devices(tech)[0]['decision']=='approved'
    for site,group in [('Lyon','Other'),('Paris','Compta'),('','Compta')]:
        moved=json.dumps({'details':{'site':site,'group':group}}).encode()
        assert call('PATCH',path,a,body=moved)[0]==204
        assert devices(tech)==[] and call('POST',path+'/requests',tech)[0]==404
        assert open_lock(tech)==404
    assert call('PATCH',path,a,body=change)[0]==204
    assert devices(tech)[0]['decision']=='cancelled'
    assert 'X-WeRemote-Request' not in lockbeat(service)[1]
    assert call('POST','/v1/unavailable',client=winner)[0]==204
    assert call('POST','/v1/password',client=winner)[0]==204
    print('PASS: scoped technician unlock, no access across sites or groups, no revival on reassignment')
    tech_id=next(x['id'] for x in call('GET','/api/team',a)[1] if x['email']==address('alpha','tech'))
    assert auth('team/access',a,id=tech_id,role='technician',site='Marseille')[0]==204
    assert call('GET','/api/devices',tech)[0]==401
    print('PASS: technician scope and immediate role revocation')
    revoke = '/api/devices/' + alpha[0]['id'] + '/revoke'
    assert call('POST', revoke, b)[0] == 404
    assert presence(winner) == 204
    last_seen = devices(a)[0]['lastSeen']
    for _ in range(2):
        assert call('POST', '/v1/unavailable', client=winner)[0] == 204
        offline = devices(a)[0]
        assert offline['state'] == 'offline' and not offline['available']
        assert offline['lastSeen'] == last_seen and last_seen
    assert presence(winner) == 204
    assert devices(a)[0]['state'] == 'online'
    sql("UPDATE devices SET last_seen=now()-interval '46 seconds'")
    offline = devices(a)[0]
    assert offline['state'] == 'offline' and offline['lastSeen']
    assert presence(winner) == 204
    pending = invite(b)
    auth_result=auth('login',email=address('bravo'),password=updated)
    assert auth_result[1]['data']['factor']=='totp'
    new_b=cookie(auth('factor',flow=auth_result[1]['flow'],code=otp(seeds['bravo','admin'],1)))
    assert auth('team/reset',new_b)[0]==204
    assert call('GET', '/api/devices', b)[0] == 401
    assert enroll(pending, 3) == 403
    assert devices(new_b)[0]['id'] == bravo[0]['id']
    print('PASS: isolation, concurrent enrollment, expiration, lease and session reset')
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
    assert 'X-WeRemote-Operator' not in call('POST','/v1/availability',client=winner)[1]
    assert call('POST', requests, new_b)[0] == 409
    with ThreadPoolExecutor(max_workers=2) as pool:
        attempts = list(pool.map(lambda _: call('POST', requests, a), range(2)))
    assert sorted(x[0] for x in attempts) == [200, 409]
    req = next(body for status, body in attempts if status == 200)
    assert ready() == (req['id'], 'pending')
    identity=call('POST','/v1/availability',client=winner,extra={'X-WeRemote-Operator':'impostor@example.org'})[1]
    assert identity['X-WeRemote-Operator']==address('alpha')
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
    a = reset_sessions('alpha')
    assert decision(req) == 409
    assert ready() == (None, None)
    print('PASS: consent isolation, one-time code, refusal, withdrawal, expiry, disconnect and session reset')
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
    revision=call('GET','/api/devices',a)[1]['windows']['revision']
    opted={**cap,'X-WeRemote-Grant':grant,'X-WeRemote-Revision':revision}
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
        owner_backup=auth('backup',a)[1][0]
        other_admin=signup('alpha','backup',join_token(a,'alpha','backup'))
        if os.getenv('WEREMOTE_CONTROL_TEST')=='lock':
            standby=signup('alpha','second',join_token(a,'alpha','second','technician','Lyon'))
        elif os.getenv('WEREMOTE_CONTROL_TEST')=='password':
            standby=signup('alpha','second',join_token(a,'alpha','second'))
        launch={}
        if os.getenv('WEREMOTE_SHARED_TEST'):
            phones=signup('phones')
            shared=True
            # A fixed lab port avoids colliding with ephemeral TCP clients during restarts.
            test_port=os.getenv('WEREMOTE_SHARED_TEST','')
            if test_port.isdecimal() and 443<=int(test_port)<=65535:
                public=int(test_port)
            origin = 'https://console.test' if public == 443 else f'https://console.test:{public}'
            # Reissue the fixture's license for the new HTTPS origin before restart.
            sql("UPDATE tenants SET session_license='%s' WHERE slug='alpha'" % issue('alpha'))
            env.update(DIRECTORY_ORIGIN=origin,DIRECTORY_HOST='directory.remote.test',DIRECTORY_LEGACY_HOST='legacy.test',
                       DIRECTORY_RELAY_HOST='relay.remote.test',DIRECTORY_ALLOWED_CIDRS='172.16.0.0/12,127.0.0.0/8,192.168.0.0/16,10.0.0.0/8',
                       DIRECTORY_PORT=str(public),DIRECTORY_SIGNUP='invite')
            allowed=env['DIRECTORY_ALLOWED_CIDRS']
            env['DIRECTORY_ALLOWED_CIDRS']='192.0.2.1/32'
            compose('up','--no-build','--wait','-d','weremote')
            assert presence(winner)==204
            for host in ('console.test','relay.remote.test'):
                try:
                    with clients[0].wrap_socket(socket.create_connection(('127.0.0.1',public),5),server_hostname=host):
                        raise AssertionError('Network restriction did not apply to '+host)
                except ssl.SSLError as e:
                    assert 'ALERT' in e.reason, e.reason
            print('PASS: restricted HTTPS and TURN refuse an unlisted network while agent presence works')
            # Only the temporary Chromium profile trusts the test certificate.
            home=folder/'home'
            db=home/'.pki/nssdb'
            db.mkdir(parents=True)
            subprocess.run(['certutil','-N','-d','sql:'+str(db),'--empty-password'],check=True)
            subprocess.run(['certutil','-A','-d','sql:'+str(db),'-t','C,,','-n','test','-i',server],check=True)
            launch=dict(env=dict(os.environ,HOME=str(home)),args=['--use-fake-device-for-media-stream','--no-proxy-server','--host-resolver-rules=MAP console.test 127.0.0.1, MAP relay.remote.test 127.0.0.1, MAP directory.remote.test 127.0.0.1'])
            if os.getenv('WEREMOTE_PUBLIC_TEST'):
                env.update(DIRECTORY_ACCESS_MODE='public', DIRECTORY_ALLOWED_CIDRS='', DIRECTORY_TRUST_BROWSER='false',
                           DIRECTORY_SIGNUP='open', DIRECTORY_TURNSTILE_SITE_KEY='test-site', DIRECTORY_TURNSTILE_SECRET='test-secret')
                compose('up','--no-build','--wait','-d','weremote')
                options=call('GET','/api/options')[1]
                assert options['signup'] and not options['trust'] and 'test-secret' not in str(options)
                assert auth('request',tenant='denied',email='invitesonly@example.org')[0]==403
                assert call('GET','/metrics')[0]==404 and call('GET','/health')[0]==404
                assert call('GET','/api/devices')[0]==401
                assert call('POST','/api/auth/migrate')[0]==404
                stats=json.loads(compose('exec','-T','weremote','/directory','metrics'))
                assert stats['access']=='public' and stats['tenants']>=2 and stats['devices']>0
                assert stats['rx_bytes']>0 and stats['tx_bytes']>0
                assert auth('team/organization',a,tenant='test',email=address('test'))[0]==403
                print('PASS: public HTTPS, private metrics, no anonymous devices, open signup requires proof')
                wrong=dict(email='unknown@new.example',password='wrong')
                for _ in range(3):
                    assert auth('login',**wrong)[0]==401
                status,headers=auth('login',**wrong)
                assert status==429 and 'Retry-After' in headers
                time.sleep(1.1)
                status,headers=auth('login',**wrong)
                assert status==403 and headers.get('X-WeRemote-Challenge')=='login'
                verify=pw.chromium.launch(executable_path=os.getenv('CHROMIUM') or shutil.which('chromium'),**launch)
                check=verify.new_page(locale='en-US')
                check.route('https://challenges.cloudflare.com/**',lambda route:route.fulfill(content_type='application/javascript',
                    body='window.turnstile={render:(selector,cfg)=>{document.querySelector(selector).textContent=cfg.action}}'))
                check.goto(origin)
                check.fill('#loginName',wrong['email'])
                check.fill('#loginPassword',wrong['password'])
                check.click('#signin button')
                check.wait_for_selector('#check:has-text("login")',timeout=6000)
                assert check.locator('input').count()==0 and check.url==origin+'/verification'
                verify.close()
                print('PASS: progressive cooldown and isolated browser login challenge with simulated Turnstile')
                env.update(DIRECTORY_SIGNUP='invite',DIRECTORY_SIGNUP_INVITER=address('alpha'),DIRECTORY_TURNSTILE_SITE_KEY='',DIRECTORY_TURNSTILE_SECRET='')
            else:
                env['DIRECTORY_ALLOWED_CIDRS']=allowed
            compose('up','--no-build','--wait','-d','weremote')
            assert call('GET','/api/options')[1]['signup'] is False
            assert auth('request',tenant='denied',email='invitesonly@example.org')[0]==403
            assert auth('forgot',email=address('alpha'))[0]==204
            assert len(mail(address('alpha'),reset=True))==64
            assert call('GET','/api/devices',a,extra={'Host':'directory.remote.test'})[0]==421
            assert presence(0)==401 and presence(winner)==204
            assert call('GET','/api/devices',client=winner)[0]==404
            with clients[winner].wrap_socket(socket.create_connection(('127.0.0.1',public),5),server_hostname='legacy.test') as legacy:
                legacy.sendall(b'POST /v1/presence HTTP/1.1\r\nHost: legacy.test\r\nContent-Length: 0\r\n\r\n')
                assert b'204' in legacy.recv(100)
            print(f'PASS: shared TLS port {public}, HTTPS host isolation, agent certificate and legacy hostname')
        assert call('POST','/v1/availability',client=winner,extra=opted)[0]==204
        browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM') or shutil.which('chromium'),**launch)
        page = browser.new_page(locale='fr-FR')
        page.on('pageerror',lambda err: print('browser error:',str(err)[:160]))
        page.context.add_cookies([dict(name='__Host-weremote',value=a,url=origin+'/' if shared else 'https://localhost/',secure=True,httpOnly=True,sameSite='Strict')])
        page.clock.install()
        page.set_default_timeout(5000)
        assert call('GET','/inventory/watch')[0]==401
        assert call('GET','/inventory/watch',a,extra={'Origin':'https://other.example','Upgrade':'websocket'})[0]==403
        assert call('GET','/inventory/watch?tenant=bravo',a,extra={'Upgrade':'websocket'})[0]==403
        page.add_init_script("""{
          window.inventoryFrames=[];
          window.WebSocket=class extends WebSocket {
            constructor(...args) {
              super(...args);
              if (this.url.endsWith('/inventory/watch')) {
                window.inventorySocket=this;
                this.addEventListener('message',e=>inventoryFrames.push(e.data));
              }
            }
          };
        }""")
        page.goto(origin)
        page.wait_for_selector('#directory:visible')
        page.wait_for_selector('tbody .online')
        def wait_socket(state):
            deadline=time.monotonic()+4
            while page.evaluate('window.inventorySocket?.readyState')!=state:
                assert time.monotonic()<deadline, 'inventory socket state'
                page.wait_for_timeout(30)
        wait_socket(1)
        # A normal heartbeat, a rolled back change and another tenant must be silent.
        assert heartbeat(winner,opted)[0]==204
        assert presence(other)==204
        sql("BEGIN; UPDATE devices SET team='Different' WHERE tenant='alpha'; ROLLBACK")
        page.wait_for_timeout(650)
        assert page.evaluate('inventoryFrames')==[]
        last_seen = devices(a)[0]['lastSeen']
        assert call('POST','/v1/unavailable',client=winner)[0]==204
        page.wait_for_selector('tbody .offline',timeout=2500)
        assert last_seen and devices(a)[0]['lastSeen']==last_seen
        displayed = page.inner_text('tbody .last')
        assert displayed and displayed != 'Jamais'
        assert page.inner_text('#panel dt:has-text("Dernière présence") + dd') == displayed
        assert 'Enrôlement valable jusqu’au' not in page.inner_text('#panel')
        assert 'expires' not in devices(a)[0] and not page.locator('.idleFlag').count()
        assert 'Révoqués' in page.inner_text('#tabs')
        assert heartbeat(winner,opted)[0]==204
        page.wait_for_selector('tbody .online',timeout=2500)
        assert page.evaluate('inventoryFrames')==['refresh','refresh']
        # A change in the reconnect gap must be picked up without another event.
        page.evaluate('inventorySocket.close()')
        wait_socket(3)
        assert call('POST','/v1/unavailable',client=winner)[0]==204
        wait_socket(1)
        page.wait_for_selector('tbody .offline',timeout=2500)
        assert heartbeat(winner,opted)[0]==204
        page.wait_for_selector('tbody .online',timeout=2500)
        print('PASS: live inventory, silent heartbeats, origin and tenant isolation, catch-up after socket loss')
        assert page.get_attribute('html','lang')=='fr'
        assert page.inner_text('#org') == 'alpha'
        assert page.inner_text('.machine strong')=='<Écran>'
        for theme_button in ['#light','#theme']:
            assert page.inner_text(theme_button)=='' and page.get_attribute(theme_button,'aria-label')
            assert page.locator(theme_button+' svg').count()==1
        page.select_option('#language','en')
        assert page.get_attribute('#theme','title')=='Dark mode'
        assert 'Enrollment expires' not in page.inner_text('#panel')
        assert 'Online' in page.inner_text('#tabs') and page.inner_text('.machine strong')=='<Écran>'
        page.select_option('#language','auto')
        assert page.get_attribute('html','lang')=='fr' and page.get_attribute('#theme','title')=='Mode sombre'
        print('PASS: icon-only theme controls and live language selection')
        assert call('POST','/v1/unavailable',client=winner)[0]==204
        page.wait_for_selector('tbody .offline')
        sql("UPDATE devices SET last_seen=now()-interval '2159 hours' WHERE tenant='alpha'")
        assert 'inactiveDays' not in devices(a)[0]
        sql("UPDATE devices SET last_seen=now()-interval '2160 hours 1 minute' WHERE tenant='alpha'")
        assert devices(a)[0]['inactiveDays']==90
        sql("UPDATE devices SET last_seen=now()-interval '104 days' WHERE tenant='alpha'")
        page.click('#refresh')
        page.wait_for_selector('tbody .idleFlag:has-text("104 j")')
        assert page.inner_text('#panel .idleFlag')=='Sans contact depuis 104 jours'
        page.click('#filters')
        page.check('#inactiveFilter')
        page.click('#filterDialog .primary')
        assert page.locator('tbody tr').count()==1
        page.select_option('#language','en')
        assert page.inner_text('#panel .idleFlag')=='No contact for 104 days'
        assert 'No contact for over 90 days' in page.text_content('#filterDialog')
        page.select_option('#language','auto')
        assert heartbeat(winner,opted)[0]==204
        page.wait_for_selector('#empty:visible')
        assert not page.locator('.idleFlag').count()
        page.click('#filters')
        assert page.is_checked('#inactiveFilter')
        page.click('#resetFilters')
        page.wait_for_selector('tbody .online')
        print('PASS: bilingual 90-day absence filter, last heartbeat, automatic removal on return and reset')
        users=call('GET','/api/devices',a)[1]['capacity']['users']
        assert users>=2
        signed=issue('alpha',2,users=users,devices=1)
        assert signed.startswith('wr2.')
        assert activate(a,issue('bravo'))==400
        assert any(e['event']=='license_rejected' for e in call('GET','/api/security',a)[1])
        page.click('#settings')
        if shared and os.getenv('WEREMOTE_PUBLIC_TEST'):
            assert auth('team/organization',new_b,tenant='charlie',email=address('charlie'))[0]==403
            assert auth('team/organization',a,tenant='charlie',email='test@mailinator.com')[0]==422
            page.click('#orgInvitation summary')
            page.fill('#inviteOrgSlug','charlie')
            page.fill('#inviteOrgEmail',address('charlie'))
            page.click('#sendOrgInvite')
            page.wait_for_selector('#orgInviteStatus:has-text("30 minutes")')
            invited=signup('charlie',invitation=mail(address('charlie')))
            data=call('GET','/api/devices',invited)[1]
            assert data['tenant']=='charlie' and data['account']['owner'] and data['devices']==[]
            assert not data['account']['canInviteOrg'] and data['capacity']['limit']==1
            assert auth('team/invite',invited,email='extra@charlie.example',role='admin')[0]==409
            assert any(e['event']=='organization_invite' for e in call('GET','/api/security',a)[1])
            print('PASS: scoped operator invitation, separate free organization, single-use link and verified owner')
            check_fallback(invited,'charlie')
            check_device_quota(browser,invited,new_b)
        page.click('#licenseButton')
        assert page.inner_text('#licenseTotal')=='0 / 1' and page.inner_text('#licenseMine')=='0 / 1'
        assert page.inner_text('#licenseState')=='Licence active'
        assert not page.locator('#licensePanel a[target="_blank"]').count()
        assert page.inner_text('#licensePanel #activateLicense')=='Ajouter une licence'
        # An admin still sees setup instructions when the issuer key is absent.
        unconfigured=call('GET','/api/devices',a)[1]
        unconfigured['capacity'].pop('canImport',None)
        page.route('**/api/devices',lambda route:route.fulfill(json=unconfigured))
        page.click('#refresh')
        page.wait_for_selector('#licenseForm[hidden]',state='attached')
        page.click('#activateLicense')
        assert 'DIRECTORY_LICENSE_PUBLIC_KEY' in page.inner_text('#licenseSetup') and page.is_hidden('#licenseToken')
        page.click('#licenseDialog [data-close]')
        page.unroute('**/api/devices')
        page.click('#refresh')
        page.wait_for_selector('#licenseForm:not([hidden])',state='attached')
        page.click('#activateLicense')
        page.set_input_files('#licenseFile',dict(name='test.wrlicense',mimeType='text/plain',buffer=b'unrelated'))
        page.wait_for_selector('#licenseResult:has-text("Fichier invalide")')
        assert not page.input_value('#licenseToken')
        page.set_input_files('#licenseFile',dict(name='test.wrlicense',mimeType='text/plain',buffer=(signed+'\n').encode()))
        page.wait_for_selector('#licenseResult:has-text("Fichier chargé")')
        assert page.input_value('#licenseToken')==signed
        page.click('#licenseSubmit')
        # The previous revision is already active. Wait for this import to finish.
        page.wait_for_selector('#licenseResult:has-text("Licence activée.")')
        page.wait_for_selector('#licenseRevision:has-text("v2")')
        page.wait_for_selector('#licenseState:has-text("Licence active")')
        assert page.inner_text('#licenseTotal')=='0 / 1' and not page.input_value('#licenseToken')
        if os.getenv('WEREMOTE_SCREENSHOTS'):
            page.screenshot(path='.build/license.png')
        page.click('#licenseDialog [data-close]')
        assert page.inner_text('#userUsage')==f'{users} / {users}'
        assert page.inner_text('#deviceUsage')=='1 / 1'
        page.click('#activateLicense')
        page.fill('#licenseToken',issue('alpha',3,users=1))
        page.click('#licenseSubmit')
        page.wait_for_selector('#licenseResult:has-text("nombre d’utilisateurs")')
        page.click('#licenseDialog [data-close]')
        page.click('#users')
        assert page.is_visible('#userQuota') and page.is_disabled('#inviteUser')
        page.click('#licenseButton')
        print('PASS: signed limits and renewal feedback in the console')
        assert activate(a,signed)==409
        assert activate(a,issue('alpha',3))==204 and activate(a,signed)==409
        listing=call('GET','/api/devices',a)[1]
        assert listing['capacity']['revision']==3 and 'wr1.' not in json.dumps(listing) and 'wr2.' not in json.dumps(listing)
        assert call('GET','/api/devices',new_b)[1]['capacity']['status']=='default'
        free_page=browser.new_page(locale='fr-FR')
        free_page.context.add_cookies([dict(name='__Host-weremote',value=new_b,url=origin+'/' if shared else 'https://localhost/',secure=True,httpOnly=True,sameSite='Strict')])
        free_page.goto(origin)
        free_page.click('#settings',timeout=6500)
        free_page.wait_for_selector('#memberLimit:visible',timeout=4000)
        assert not free_page.is_visible('#inviteUser')
        free_page.click('#licenseButton')
        assert free_page.inner_text('#licenseState')=='Licence gratuite' and free_page.is_visible('#freeLimits')
        assert free_page.inner_text('#deviceUsage')=='1 / 10' and free_page.inner_text('#userUsage')=='1 / 1'
        free_page.close()
        assert any(e['event']=='license_activated' for e in call('GET','/api/security',a)[1])
        print('PASS: offline license, account permissions, organization isolation, UI import, renewal and rollback rejection')
        page.click('#networkAccess')
        page.wait_for_selector('#networkEnabled:enabled')
        page.check('#networkEnabled')
        page.fill('#networkList','192.0.2.1-192.0.2.8')
        page.select_option('#language','en')
        assert page.input_value('#networkList')=='192.0.2.1-192.0.2.8' and page.is_checked('#networkEnabled')
        page.select_option('#language','fr')
        page.once('dialog',lambda dialog:dialog.accept())
        page.click('#networkSave')
        page.wait_for_selector('#networkStatus:has-text("exclut")')
        page.click('#appendNetwork')
        assert '192.0.2.1-192.0.2.8' in page.inner_text('#networkEntries')
        page.click('#networkEntries button')
        assert page.inner_text('#networkEntries')==''
        page.click('#addNetworkIP')
        assert not page.text_content('#networkStatus')
        assert page.inner_text('#networkIP') in page.inner_text('#networkEntries')
        page.fill('#networkList',page.input_value('#networkList')+'\n2001:db8:20::/48')
        if os.getenv('WEREMOTE_SCREENSHOTS'):
            page.screenshot(path='.build/networks.png')
        page.click('[data-scope=all]')
        print('PASS: French network access form, current peer address and exclusion warning')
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
        assert 'Assistance Android' not in page.inner_text('#navigation')
        page.click('#deploy')
        assert page.is_visible('#windowsPanel') and page.is_hidden('#androidPanel')
        assert 'menu Démarrer' in page.inner_text('#windowsPanel')
        assert page.is_visible('#deployTabs')==shared
        page.click('#windowsPanel summary')
        assert page.is_visible('#installerDigest') and page.is_visible('#digest')
        package=json.loads((ROOT/'cmd/directory/web/windows.json').read_text())
        assert package['revision']==(ROOT/'integrations/tailremote/windows-revision').read_text().strip()
        assert page.inner_text('#clientVersion')=='WeRemote '+package['packageVersion']+' · TailRemote '+package['version']+' · '+package['revision'][:8]
        page.route('**/api/windows',lambda route: route.fulfill(body='invalid'),times=1)
        page.click('#deployment .download')
        page.wait_for_selector('#windowsPanel .downloadError:has-text("Version modifiée")')
        assert page.inner_text('#deployment .download strong')=='WeRemote.exe'
        with page.expect_download() as download:
            page.click('#deployment .download')
        assert page.is_hidden('#windowsPanel .downloadError')
        assert download.value.suggested_filename=='WeRemote.exe'
        binary=download.value.path().read_bytes()
        assert binary[:2]==b'MZ' and hashlib.sha256(binary).hexdigest()==page.inner_text('#digest')==package['sha256']
        with page.expect_download() as download:
            page.click('#installer')
        assert download.value.suggested_filename=='WeRemote-x64.msi'
        msi=download.value.path().read_bytes()
        assert hashlib.sha256(msi).hexdigest()==page.inner_text('#installerDigest')==package['installerSha256']
        page.click('#registerWindows')
        assert page.is_hidden('#deployment') and page.is_visible('#invitation')
        assert page.input_value('#platform')=='windows'
        page.keyboard.press('Escape')
        print('PASS: themes, favorites, editing, search, history, deployment and authenticated Windows downloads')
        assert 'Même révision' in page.inner_text('#panel') and revision[:8] in page.inner_text('#panel')
        assert page.inner_text('#fleet .versionCell strong')==package['packageVersion']
        assert page.inner_text('#fleet .versionCell small')=='À jour'
        old={**opted,'X-WeRemote-Revision':'4f8c2f69c5d749c66b614148efd5c0ba7e67f198'}
        assert heartbeat(winner,old)[0]==204
        page.wait_for_selector('#fleet .versionCell .available:has-text("À mettre à jour")')
        assert page.inner_text('#fleet .versionCell strong')=='2.6.57'
        assert package['packageVersion'] in page.inner_text('#panel')
        page.fill('#search','2.6.57')
        assert page.locator('#fleet tbody tr').count()==1
        page.fill('#search','')
        page.select_option('#language','en')
        assert page.inner_text('#fleet .versionCell small')=='Update available'
        page.select_option('#language','fr')
        page.click('#filters')
        page.select_option('#updateFilter','available')
        page.click('#filterDialog .primary')
        assert page.locator('#fleet tbody tr').count()==1
        assert heartbeat(winner,opted)[0]==204
        page.wait_for_selector('#empty:visible')
        page.click('#filters')
        page.click('#resetFilters')
        page.wait_for_selector('#fleet .versionCell .current')
        print('PASS: Windows package versions, update filter, search and live bilingual status')
        page.click('#filters')
        page.select_option('#clientFilter','different')
        page.click('#filterDialog .primary')
        page.wait_for_selector('#empty:visible')
        page.click('#filters')
        page.click('#resetFilters')
        page.click('#invite')
        page.wait_for_selector('#invitation[open]')
        assert page.is_hidden('#code') and not page.text_content('#code')
        assert page.locator('#newSites option').all_text_contents()==['Lyon']
        page.fill('#newSite','Lyon')
        assert page.locator('#newGroups option').all_text_contents()==['Compta']
        page.fill('#newGroup','Compta')
        page.fill('#newSite','Nantes')
        assert not page.input_value('#newGroup') and not page.locator('#newGroups option').count()
        page.fill('#newAlias','<Bureau>')
        page.fill('#newGroup','Ventes')
        page.click('#generateCode')
        page.wait_for_selector('#code:visible')
        web_code=page.inner_text('#code')
        assert page.inner_text('#assigned')=='<Bureau> · Nantes · Ventes'
        assert page.is_hidden('#phoneQR') and not page.locator('#windowsQR').count()
        host='directory.remote.test' if public==443 else f'directory.remote.test:{public}'
        assert page.inner_text('#invitationHost')==host
        assert page.locator('#legacyToken,#copyLegacy,#legacyInvitation').count()==0
        if shared:
            page.context.grant_permissions(['clipboard-read','clipboard-write'])
            page.click('#copy')
            assert page.evaluate('navigator.clipboard.readText()')==web_code
            page.evaluate("navigator.clipboard.writeText('')")
        web_code=windows_token(web_code)
        print('PASS: Windows WR2 invitation includes the configured HTTPS server without exposing the URL or raw token')
        page.click('#close')
        page.click('#invite')
        assert not page.input_value('#newAlias') and not page.text_content('#code')
        assert page.locator('#lockedAccess').count()==0
        page.click('#deviceForm [data-close]')
        print('PASS: client revision filter and site-specific invitation form')
        # The preceding browser checks may outlast the 20-second availability
        # window. Renew it as the running Windows client would before access.
        assert heartbeat(winner,opted)[0]==204
        page.click('.password')
        page.fill('#password',secret.decode())
        page.click('#passwordForm button:last-child')
        page.wait_for_selector('#viewer:visible')
        assert page.is_hidden('#unlock') and not page.input_value('#password')
        status,headers=call('POST','/v1/availability',client=winner,extra=opted)
        assert headers['X-WeRemote-State']=='approved' and headers['X-WeRemote-Grant']==grant
        assert headers['X-WeRemote-Mode']=='control'
        assert headers['X-WeRemote-Operator']==address('alpha')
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
        page.wait_for_selector('#directory:visible')
        if shared:
            assert page.locator('#guestLink,#guestStart,#visitorStart,#guestDialog').count()==0
            for path in ('/assistance', '/assistance/technicien', '/assistance/WeRemote.exe',
                         '/assistance/WeRemote-Assistance.apk','/assistance/viewer/technician.js','/android/guest'):
                assert call('GET',path)[0]==404 and call('GET',path,a)[0]==404, path
            for path in ('/api/guest','/assistance/support'):
                assert call('POST',path,a)[0]==404
            for path in ('/v1/guest/windows','/v1/guest/join/android','/v1/guest/status'):
                assert call('POST',path,client=0,extra={'X-WeRemote-Guest':'1'})[0] in (401,404)
            print('PASS: former guest routes unavailable, including for signed-in accounts')
            check_android(page,public,clients[0],call,a)
            check_registered_phone(browser,origin,public,clients,call,phones,a,sql)
            ready()
        if os.getenv('WEREMOTE_CONTROL_TEST'):
            from websockets.sync.client import connect

            switching=os.getenv('WEREMOTE_CONTROL_TEST')=='lock'
            fixed = switching or os.getenv('WEREMOTE_CONTROL_TEST') == 'password'
            operator=address('alpha')
            if switching:
                # Exercise the entire handoff with the site-wide technician.
                a,standby=standby,a
                operator=address('alpha','second')
                page.context.add_cookies([dict(name='__Host-weremote',value=a,url=origin+'/' if shared else 'https://localhost/',secure=True,httpOnly=True,sameSite='Strict')])
            if fixed:
                age_session(a)
                assert call('POST', '/v1/unavailable', client=winner)[0] == 204
                new_grant = password_config(secret)[1]['X-WeRemote-Grant']
                assert new_grant != grant
                cap = {**cap, 'X-WeRemote-Grant': new_grant}
                if switching:
                    cap,service=pair(winner,new_grant)
            assert heartbeat(winner,cap)[0]==204
            if switching: assert lockbeat(service)[0]==204
            page.reload()
            page.wait_for_selector('#directory:visible')
            if switching:
                assert page.locator('body.technician').count()==1
                page.click('.machine')
                assert page.locator('.connect').count()==0
                assert page.get_by_text('Identifiants Windows requis après connexion.',exact=True).is_visible()
                page.wait_for_selector('.password')
            else:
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
                  if (window.dropQuality && typeof data==='string' && data.startsWith('wr:quality:')) return
                  return send.call(this, data)
                }
            }""")
            page.context.grant_permissions(['clipboard-read','clipboard-write'])
            assert page.locator('#scalePanel #quality').count()==1 and not page.locator('#left #quality').count()
            if fixed:
                page.click('.password')
                page.fill('#password', secret.decode())
                page.click('#passwordForm button:last-child')
            else:
                page.click('.connect')
            page.wait_for_selector('#consent:visible')
            assert page.is_hidden('#pin')
            _, headers = lockbeat(service) if switching else heartbeat(winner,cap)
            assert headers['X-WeRemote-Mode'] == 'control'
            rid = headers['X-WeRemote-Request']
            path = '/api/devices/' + alpha[0]['id'] + '/control/' + rid
            ws_name='directory.remote.test' if shared else '127.0.0.1'
            url = f'wss://{ws_name}:{public}/v1/control/{rid}'

            def forbidden(client):
                expect_forbidden_upgrade(call, '/v1/control/'+rid, client)

            if fixed:
                assert headers['X-WeRemote-Grant'] == (fingerprint(3) if switching else new_grant)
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
            def display_stream(client):
                with connect(url, sock=socket.create_connection(("127.0.0.1",public)), ssl=clients[client], proxy=None, compression=None, close_timeout=1,
                             additional_headers={'X-WeRemote-Display':'3840x2160'}) as ws:
                    forbidden(winner)
                    forbidden(3)
                    assert call('GET', path, new_b)[0] == 404
                    assert call('GET', path, a)[0] == 404
                    offer = ws.recv(timeout=9)
                    assert 'candidate:' not in offer
                    profile='native' if switching and client!=3 else 'auto'
                    assert 'a=x-weremote-video:'+profile+' 2560 1440 ' in offer and 'm=audio ' in offer
                    with synthetic_desktop(page,ws,offer) as ended:
                        page.wait_for_timeout(500)
                        page.wait_for_selector('#streamInfo:has-text("Première image")',state='attached')
                        latency=re.search(r'Première image · (\d+) ms',page.text_content('#streamInfo'))
                        assert latency and int(latency[1])>0
                        print('First frame with test source (ms):', latency[1])
                        capacity=call('GET','/api/devices',a)[1]['capacity']
                        assert capacity['used']==capacity['mine']==capacity['limit']==1
                        status,limit=call('POST',control,a)
                        assert status==409 and limit['X-WeRemote-Limit']=='quota_tenant'
                        # The toolbar auto-hides while a new stream is negotiating.
                        # Reveal it as a user would before trying to pin it or go full screen.
                        page.hover('#viewer', position={'x':20,'y':8})
                        page.wait_for_selector('#toolbar:not(.collapsed)')
                        def quality(value, width):
                            page.select_option('#quality',value)
                            page.wait_for_function("""([value,width])=>{
                                const q=document.getElementById('quality')
                                return !q.disabled && q.value===value && document.getElementById('screen').videoWidth===width
                                    && messages.some(([label,b])=>label==='input' && b==='wr:quality:'+value)
                            }""",arg=[value,width])
                            assert not page.text_content('#qualityStatus')
                            assert not ended.is_set()
                        if switching and client==3:
                            assert devices(a)[0]['lockPhase']=='screen'
                            assert lockbeat(service)[0]==204
                            page.evaluate("receiveTool('wr:info:0,0,3840x2160*')")
                            assert page.is_disabled('#sound') and page.is_disabled('#clipboardButton')
                            page.click('#qualityButton')
                            quality('native',640)
                            page.click('#qualityButton')
                            page.click('#expand')
                            page.wait_for_selector('#viewer:fullscreen')
                            return
                        if switching:
                            assert page.evaluate('document.fullscreenElement!==null')
                            page.click('#expand')
                            page.wait_for_selector(':fullscreen',state='detached')
                            print('PASS: desktop resumed in same full-screen viewer after lock stream')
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
                            page.evaluate("keyEvents.length=0")
                        # The desktop announces the permissions chosen on the PC,
                        # independently of whether a code or a password authorized it.
                        page.evaluate("receiveTool('wr:info:1,0,3840x2160*')")
                        assert page.is_enabled('#sound') and page.is_disabled('#clipboardButton')
                        page.evaluate("receiveTool('wr:info:0,1,3840x2160*')")
                        assert page.is_disabled('#sound') and page.is_enabled('#clipboardButton')
                        page.evaluate("receiveTool('wr:info:1,1,3840x2160*,1920x1080')")
                        assert page.is_enabled('#sound') and page.is_enabled('#clipboardButton')
                        page.click('#sound')
                        assert page.evaluate('messages.some(([,b]) => b === "wr:audio:1")')
                        page.wait_for_function('''() => {
                            const a=document.getElementById('audio')
                            return !a.muted && !a.paused && a.currentTime>0 && a.srcObject?.getAudioTracks()[0]?.muted===false
                        }''')
                        page.click('#sound')
                        assert page.evaluate("document.getElementById('audio').muted")
                        print('PASS: independent permissions and Opus playback on the unlocked desktop')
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
                        assert page.evaluate('messages.some(([,b])=>b==="wr:copy")')
                        # The transient notice can be replaced when video playback resumes.
                        # Wait for the acknowledged transfer and verify the actual clipboard.
                        page.wait_for_selector('#clipResult:has-text("Texte copié sur ce poste")', state='attached')
                        assert page.evaluate('navigator.clipboard.readText()') == 'Sélection distante'
                        page.evaluate("navigator.clipboard.writeText('Coller café')")
                        page.keyboard.press('Control+v')
                        page.wait_for_function("() => keyEvents.some(([action,key])=>action===6 && key==='KeyV')")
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
                        assert page.input_value('#quality')==profile
                        page.evaluate("window.originalTrack=document.getElementById('screen').srcObject.getVideoTracks()[0]")
                        page.evaluate("window.dropQuality=true")
                        page.select_option('#quality','eco')
                        assert page.is_disabled('#quality')
                        page.evaluate("v=>receiveTool('wr:quality:'+v)",profile)
                        assert page.is_disabled('#quality')
                        page.evaluate("receiveTool('wr:error:quality'); window.dropQuality=false")
                        assert page.input_value('#quality')==profile and page.is_enabled('#quality')
                        assert 'pas confirmé' in page.text_content('#qualityStatus')
                        quality('eco',320)
                        quality('native',640)
                        quality('auto',640)
                        assert page.evaluate("document.getElementById('screen').srcObject.getVideoTracks()[0]===originalTrack && originalTrack.readyState==='live'")
                        assert len(call('GET','/api/history',a)[1])==1
                        print('PASS: live video quality, failed change, ordered acknowledgements and resize on one track')
                        assert page.is_hidden('#tailVisionRow')
                        page.evaluate("receiveTool('wr:tailvision:normal')")
                        assert page.is_visible('#tailVision') and page.input_value('#tailVision')=='normal'
                        page.select_option('#tailVision','saver')
                        assert page.is_disabled('#tailVision') and page.is_hidden('#tailVisionHint')
                        assert page.evaluate('messages.some(([,b]) => b === "wr:tailvision:saver")')
                        page.evaluate("receiveTool('wr:tailvision:saver')")
                        assert page.is_enabled('#tailVision') and page.is_visible('#tailVisionHint')
                        page.select_option('#tailVision','normal')
                        assert page.evaluate('messages.some(([,b]) => b === "wr:tailvision:normal")')
                        page.evaluate("receiveTool('wr:error:tailvision')")
                        assert page.input_value('#tailVision')=='saver'
                        page.select_option('#tailVision','normal')
                        page.evaluate("receiveTool('wr:tailvision:normal')")
                        assert page.is_hidden('#tailVisionHint') and page.is_enabled('#tailVision')
                        print('PASS: TailVision hidden for legacy clients, confirmed modes and failed change')
                        page.select_option('#scale','actual')
                        assert page.evaluate("document.querySelector('video').getBoundingClientRect().width") == 640
                        assert page.is_visible('#resolutionHint')
                        page.set_viewport_size({'width':500,'height':500})
                        page.wait_for_function('document.getElementById("stage").clientWidth<=500')
                        page.select_option('#scale','125')
                        assert page.locator('#screen').bounding_box()['width']==800
                        page.select_option('#scale','150')
                        assert page.evaluate("document.querySelector('video').getBoundingClientRect().width") == 960
                        assert page.eval_on_selector('#screen','v=>getComputedStyle(v).imageRendering')=='auto'
                        center='s=>(s.scrollLeft+s.clientWidth/2)/s.scrollWidth'
                        page.eval_on_selector('#stage','s=>s.scrollLeft=140')
                        before=page.eval_on_selector('#stage',center)
                        page.select_option('#scale','200')
                        assert page.locator('#screen').bounding_box()['width']==1280
                        assert page.eval_on_selector('#screen','v=>getComputedStyle(v).imageRendering')=='pixelated'
                        assert abs(page.eval_on_selector('#stage',center)-before)<.005
                        page.evaluate("receiveTool('wr:info:1,1,640x360*')")
                        assert page.is_hidden('#resolutionHint')
                        page.select_option('#scale','fit')
                        assert page.eval_on_selector('#screen','v=>getComputedStyle(v).imageRendering')=='auto'
                        assert page.eval_on_selector('#stage','s=>!s.scrollLeft && !s.scrollTop')
                        page.set_viewport_size({'width':1280,'height':720})
                        print('PASS: small-screen zoom, stable focus, integer rendering and reduced stream hint')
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
                        if switching:
                            moved=json.dumps({'details':{'site':'Paris','group':'Compta','alias':'Accueil'}}).encode()
                            assert call('PATCH',control.removesuffix('/control'),standby,body=moved)[0]==204
                            assert devices(a)==[]
                        elif fixed:
                            assert auth('logout',a)[0]==204
                            assert call('GET','/api/devices',a)[0]==401
                        else:
                            page.click('#leave')
                        assert ended.wait(3)
                        page.wait_for_selector('#viewer',state='hidden')
                        assert page.evaluate("document.getElementById('audio').srcObject === null")
                        assert not page.locator('[data-display-id]').count()
                        assert page.evaluate('document.getElementById("tailVisionRow").hidden')
                        print('PASS: monitor controls, scale, fullscreen and cleanup')
                        print('PASS: native TailRTC video, pointer and key events,',
                              'technician session stopped on site change' if switching else
                              'password session stopped on logout' if fixed else 'code session stopped in viewer')
            if switching:
                display_stream(3)
                for _ in range(30):
                    if devices(a)[0]['lockPhase']=='switching': break
                    page.wait_for_timeout(50)
                assert devices(a)[0]['lockPhase']=='switching'
                cap={**cap,'X-WeRemote-Desktop':'open'}
                status,resumed=heartbeat(winner,cap)
                assert status==204 and resumed['X-WeRemote-Request']==rid and resumed['X-WeRemote-Grant']==new_grant
                assert resumed['X-WeRemote-Operator']==operator
                assert lockbeat(service)[0]==403
                forbidden(3)
                assert devices(a)[0]['lockPhase']=='desktop'
            display_stream(winner)
            if switching:
                restored=json.dumps({'details':{'site':'Lyon','group':'Compta','alias':'Accueil'}}).encode()
                assert call('PATCH',control.removesuffix('/control'),standby,body=restored)[0]==204
                assert devices(a)[0]['decision']=='cancelled'
                assert auth('logout',a)[0]==204
            if fixed:
                a=standby
                page.context.add_cookies([dict(name='__Host-weremote',value=a,url=origin+'/' if shared else 'https://localhost/',secure=True,httpOnly=True,sameSite='Strict')])
            ready()
            page.reload()
            page.wait_for_selector('#directory:visible')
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
        page.wait_for_selector('#login:visible')
        assert call('GET','/api/devices',a)[0]==401
        a=other_admin
        assert page.is_visible('#login') and not page.locator('tbody tr').count()
        browser.close()
    assert presence(winner) == 403 and presence(other) == 204
    assert enroll(web_code,4)==201 and enroll(web_code,3)==403
    registered=next(d for d in devices(a) if d['alias']=='<Bureau>')
    assert registered['site']=='Nantes' and registered['group']=='Ventes'
    assert len(devices(new_b))==1
    print('PASS: browser invitation persisted through enrollment in the correct tenant')
    # Simulate the same signed-in users moving to another egress network.
    # There is no client-controlled IP override in the application.
    a_ip=call('GET',networks,a)[1]['ip']
    admin_backup=auth('backup',a)[1][0]
    status,pending=auth('login',email=address('alpha','backup'),password=secret_login,factor='backup')
    assert status==200
    sql("UPDATE tenants SET console_networks=ARRAY['192.0.2.55'] WHERE slug='alpha'")
    assert call('GET','/api/devices',a,extra={'X-Forwarded-For':'192.0.2.55','X-Real-IP':'192.0.2.55'})[0]==401
    assert auth('login',email=address('alpha'),password=secret_login)[0]==403
    assert auth('factor',flow=pending['flow'],code=admin_backup)[0]==403
    assert presence(4)==204 and call('GET','/api/devices',new_b)[0]==200
    if shared:
        assert call('HEAD','/assistance/technicien')[0]==404
    sql("UPDATE tenants SET console_networks='{}' WHERE slug='alpha'")
    rules=sorted([a_ip,'192.0.2.5-192.0.2.10','2001:db8::/32'])
    # An ordinary admin can apply the restriction to the owner as well.
    status,owner_flow=auth('login',email=address('alpha'),password=secret_login,factor='backup')
    assert status==200
    owner=cookie(auth('factor',flow=owner_flow['flow'],code=owner_backup))
    assert call('GET',networks,owner)[1]['entries']==[]
    assert network_change(a,rules)==(200,{'changed':True})
    assert call('GET',networks,a)[0]==401 and call('GET',networks,owner)[0]==401
    assert call('GET',networks,new_b)[1]['entries']==[]
    # A fresh login from an allowed address works. Preserve it across restart.
    status,challenge=auth('login',email=address('alpha','backup'),password=secret_login,factor='backup')
    assert status==200
    a=cookie(auth('factor',flow=challenge['flow'],code=admin_backup))
    assert call('GET',networks,a)[1]['entries']==rules
    assert network_change(a,[],0)[0]==409
    print('PASS: network enforcement on active sessions, login, pending MFA, agents and tenant isolation')
    # Force the long-lived throttle to its threshold without flooding the service.
    sql("UPDATE signin_limits SET attempts=15")
    env['DIRECTORY_LICENSE_REQUIRED']='true'
    compose('up', '-d', '--wait', '--no-build')
    # Docker can reassign ephemeral ports after a restart.
    public, private = (int(compose('port','weremote',port).split(':')[-1]) for port in ('8443','8080'))
    assert any(d['alias']=='Accueil' and d['site']=='Lyon' for d in devices(a))
    licensed=call('GET','/api/devices',a)[1]['capacity']
    assert licensed['revision']==3 and licensed['status']=='licensed' and licensed['used']==0
    unlicensed=call('GET','/api/devices',new_b)[1]['capacity']
    assert unlicensed['status']=='required' and unlicensed['limit']==0
    status,headers=call('POST','/api/devices/'+bravo[0]['id']+'/control',new_b)
    assert status==409 and headers['X-WeRemote-Limit']=='quota_license'
    print('PASS: persisted terms and mandatory licensing after restart, unlicensed users keep console access')
    if os.getenv('WEREMOTE_CONTROL_TEST'):
        events=call('GET','/api/history',a)[1]
        assert len(events)==1 and events[0]['operator']==operator and events[0]['ended'] and not events[0]['active']
        assert not call('GET','/api/history',new_b)[1]
        print('PASS: closed session history and shared metadata survive controller restart')
    assert presence(winner) == 403 and presence(other) == 204
    revoked_path='/api/devices/'+alpha[0]['id']
    assert call('DELETE',revoked_path,new_b)[0]==404
    reject.touch()
    assert call('DELETE',revoked_path,a)[0]==204
    assert call('DELETE',revoked_path,a)[0]==404
    for _ in range(25):
        if 'removal notice=deleted status=smtp_failed attempt=1 reason=smtp_451' in compose('logs','weremote'):break
        time.sleep(.25)
    else: raise AssertionError('No deletion notification retry')
    reject.unlink()
    sql("UPDATE removal_notices SET due=now() WHERE attempts=1")
    for _ in range(2 if shared else 1):
        if 'Appareil : Accueil' in mail(ops_address,subject=deleted_subject):break
    else: raise AssertionError('No mail after permanent deletion')
    print('PASS: permanent deletion survives a failed SMTP attempt and notification retry')
    assert not call('GET','/api/history',a)[1] and len(devices(a))==1 and devices(a)[0]['id']==registered['id']
    assert presence(winner)==403 and presence(other)==204
    print('PASS: revoked Windows record erased, old certificate refused and other devices unaffected')
    assert auth('login',email=address('bravo'),password=updated)[0]==429
    assert any(e['event']=='password_reset' for e in call('GET','/api/security',new_b)[1])
    print('PASS: persistent sign-in limit and security log after restart')
    config=call('GET',networks,a)[1]
    assert config['entries']==rules and config['version']==1
    assert any(e['event']=='network_updated' for e in call('GET','/api/security',a)[1])
    assert network_change(a,[],1)==(200,{'changed':True})
    assert call('GET',networks,a)[0]==401 and call('GET',networks,new_b)[0]==200
    print('PASS: persistent network policy, change audit, explicit disable and logout')
    if shared and os.getenv('WEREMOTE_PUBLIC_TEST'):
        # The previous test forced every login bucket to its limit.
        sql("DELETE FROM signin_limits")
        assert auth('closure/start',invited,tenant='bravo',password=secret_login)[0]==400
        assert auth('closure/start',invited,tenant='charlie',password='wrong')[0]==401
        status,challenge=auth('closure/start',invited,tenant='charlie',password=secret_login)
        assert status==200 and challenge['data']['factor']=='totp'
        assert auth('closure/finish',new_b,flow=challenge['flow'],tenant='bravo',code='000000')[0]==403
        assert auth('closure/finish',invited,flow=challenge['flow'],tenant='charlie',code='000000')[0]==403
        assert presence(7)==204
        status,challenge=auth('closure/start',invited,tenant='charlie',password=secret_login)
        assert status==200
        code=otp(seeds['charlie','admin'],1)
        result=auth('closure/finish',invited,flow=challenge['flow'],tenant='charlie',code=code)
        assert result[0]==204 and 'Max-Age=0' in result[1]['Set-Cookie']
        assert call('GET','/api/devices',invited)[0]==401 and presence(7)==403
        assert presence(other)==204 and call('GET','/api/devices',new_b)[0]==200
        assert auth('login',email=address('charlie'),password=secret_login)[0]==401
        print('PASS: owner-only closure bound to session and TOTP, mixed fleet disconnected, other organization intact')
    if not shared:
        # Keep browser account journeys in their own rate-limit window.
        with sync_playwright() as pw:
            browser = pw.chromium.launch(executable_path=os.getenv('CHROMIUM') or shutil.which('chromium'))
            accounts_ui(browser,origin,mail,sql,issue)
            # Exercise the separate email challenge and explicit confirmation
            # from a narrow viewport on an organization without a license.
            page=browser.new_page(locale='fr-FR',viewport={'width':390,'height':740})
            page.set_default_timeout(10000)
            name='fermeture'
            email=address(name)
            assert auth('request',tenant=name,email=email)[0]==204
            page.goto(origin+'/#activate='+mail(email))
            page.wait_for_selector('#otpSeed:visible')
            page.fill('#fullName','Compte Test')
            for field in ['newPassword','repeatPassword']:
                page.fill('#'+field,secret_login)
            page.select_option('#factorChoice','email')
            page.click('#verify button')
            page.wait_for_selector('#directory:visible')
            owner_token=next(c['value'] for c in page.context.cookies() if c['name']=='__Host-weremote')
            page.click('#menu')
            page.click('#account')
            page.click('#openClosure')
            page.fill('#closurePassword',secret_login)
            page.click('#cancelClosure')
            assert call('GET','/api/devices',owner_token)[0]==200
            if page.is_hidden('#account'):page.click('#menu')
            page.click('#account')
            page.click('#openClosure')
            assert page.input_value('#closurePassword')=='' and page.inner_text('#closureName')==name
            page.fill('#closurePassword',secret_login)
            page.click('#closureStart button')
            page.wait_for_selector('#closureCode:visible')
            assert page.input_value('#closurePassword')=='' and 'e-mail' in page.inner_text('#closureHint')
            page.fill('#closureConfirm','bravo')
            page.fill('#closureCode',mail(email,True))
            assert page.is_disabled('#deleteOrganization')
            page.fill('#closureConfirm',name)
            assert page.locator('#closure').evaluate('d=>d.scrollWidth<=d.clientWidth')
            page.click('#deleteOrganization')
            page.wait_for_selector('#closureDone:visible')
            assert page.is_visible('#login') and page.is_hidden('#directory')
            assert call('GET','/api/devices',owner_token)[0]==401
            assert call('GET','/api/devices',new_b)[0]==200
            print('PASS: mobile closure, cancel and retry, scoped email challenge, organization confirmation and logout')
            browser.close()
    if not shared or os.getenv('WEREMOTE_PUBLIC_TEST'):
        closed=mail(ops_address,subject=closed_subject)
        assert 'Organisation : '+('charlie' if shared else 'fermeture') in closed
        assert 'Appareil' not in closed and 'Plateforme' not in closed and '@' not in closed
    notices=[]
    removal_mail=[]
    operator_mail=[]
    registered_mail=[]
    for file in (folder/'mail').iterdir():
        msg=BytesParser(policy=policy.default).parsebytes(file.read_bytes())
        if msg['To']==ops_address and msg['Subject']==device_subject:
            body=mail_text(msg)
            assert 'UTC' in body and 'Organisation : ' in body
            assert not any(x in body for x in ('#activate=', 'WR2-', 'WR-', 'Android-replay', 'Android-Pixel', secret_login))
            registered_mail.append(body)
        elif msg['Subject'] in (revoked_subject,deleted_subject,closed_subject):
            body=mail_text(msg)
            assert msg['To']==ops_address and 'UTC' in body and 'Organisation : ' in body
            assert not any(x in body for x in ('#activate=', 'WR2-', 'WR-', '@', 'Android-Pixel', secret_login))
            removal_mail.append((msg['Subject'],body))
        elif msg['To']==ops_address:
            body=mail_text(msg)
            assert msg['Subject'] in (requested,activated) and '#activate=' not in body
            assert not any(x in body for x in ('@alpha.example','other@test.example','sophie@example.org','yopmail.fr'))
            operator_mail.append((msg['Subject'],body))
        if 'compte activé' in msg['Subject'] or 'account activated' in msg['Subject']:
            body=mail_text(msg)
            assert 'cancelled@' not in body and msg['To'] in ['admin@alpha.example','alex@example.org','admin@charlie.example']
            notices.append(body)
    assert sum('Organisation : bravo' in body and 'Appareil : WIN10-TEST' in body for body in registered_mail)==1
    assert sum('Organisation : alpha' in body and 'Appareil : Accueil Nord' in body and 'Plateforme : Windows' in body for body in registered_mail)==1
    if shared:
        assert sum('Organisation : phones' in body and 'Appareil : Téléphone test' in body and 'Plateforme : Android' in body for body in registered_mail)==1
    print('PASS: one operator mail per enrollment, alias preferred, no operator secret or replay')
    # Exact counts also exclude refused cross-tenant actions, repeated unlink
    # and deletion, disabled push notifications and cascading fleet erasure.
    expected=[(revoked_subject,'alpha','WIN10-TEST','Windows'),
              (revoked_subject,'alpha','Accueil','Windows'),
              (deleted_subject,'alpha','Accueil','Windows')]
    if shared:
        expected.extend([(revoked_subject,'phones','Téléphone test','Android'),
                         (deleted_subject,'phones','Téléphone test','Android'),
                         (revoked_subject,'phones','Android-new','Android')])
        if os.getenv('WEREMOTE_PUBLIC_TEST'):
            expected.append((revoked_subject,'charlie','PC-1','Windows'))
    for subject,tenant,label,platform in expected:
        fields={'Organisation : '+tenant,'Appareil : '+label,'Plateforme : '+platform}
        assert sum(s==subject and fields.issubset(body.splitlines()) for s,body in removal_mail)==1, (subject,tenant,label)
    assert len(removal_mail)==len(expected)+int(not shared or bool(os.getenv('WEREMOTE_PUBLIC_TEST')))
    print('PASS: one operator mail per revocation, deletion or closure, current labels, no cascade or replay')
    for subject in (requested,activated):
        assert sum(s==subject and address('bravo') in body for s,body in operator_mail)==1
    assert [s for s,body in operator_mail if address('outage') in body]==[requested]
    if shared and os.getenv('WEREMOTE_PUBLIC_TEST'):
        assert [s for s,body in operator_mail if address('charlie') in body]==[activated]
    assert sum('support@alpha.example' in body for body in notices)==1
    assert sum('tech@alpha.example' in body and 'Technicien' in body for body in notices)==1
    print('PASS: notification language, tenant isolation, no notice on cancellation or duplicate after restart')
    print('PASS: browser, persistent revocation, unaffected second tenant')


if __name__ == '__main__':
    os.chdir(ROOT)
    (ROOT / '.build').mkdir(exist_ok=True)
    with tempfile.TemporaryDirectory(dir=ROOT / '.build') as path:
        folder = Path(path)
        folder.chmod(0o750)
        import socket
        with socket.socket() as reservation:
            reservation.bind(('127.0.0.1',0))
            admin_port=reservation.getsockname()[1]
        env = dict(os.environ, SMTP_TEST_UID=str(os.getuid()), DIRECTORY_AUTH_KEY=secrets.token_hex(32), DIRECTORY_ORIGIN=f'http://localhost:{admin_port}', DB_ROOT=secrets.token_hex(32), DB_APP=secrets.token_hex(32),
                   DIRECTORY_TLS_DIR=path, DIRECTORY_TLS_GID=str(os.getgid()),
                   DIRECTORY_ADMIN_PORT=str(admin_port), DIRECTORY_HOST='', DIRECTORY_PORT='0', DIRECTORY_BIND='127.0.0.1')
        base = ['docker', 'compose', '-p', PROJECT, '-f', 'compose.directory.yaml',
                '-f', 'compose.directory.pem.yaml','-f','tests/compose.smtp.yaml']
        if env.get('WEREMOTE_BUILD_CA'):
            base.extend(['-f', 'compose.ca.yaml'])

        def docker(*args, **kwargs):
            return subprocess.check_output([*base, *args], env=env, text=True, **kwargs).strip()

        try:
            with tempfile.TemporaryDirectory() as offline:
                check(folder, docker, env, Path(offline))
        finally:
            docker('down', '--volumes')
