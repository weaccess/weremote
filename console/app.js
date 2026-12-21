import {setViewerOffer} from './codec.js';
import {videoCodec, videoPreferences} from './video.js';

const $ = id => document.getElementById(id);
const video = document.querySelector('video');
const token = location.hash.slice(1);
history.replaceState(null, '', location.pathname);
let current;
const reports = [];

// Poll only between tests. A running session consumes the waiting socket.
async function presence() {
  const badge = $('availability');
  if (!current) {
    let ready;
    try {
      const res = await fetch('/api/agent', {
        headers: {Authorization: 'Bearer ' + token}, signal: AbortSignal.timeout(3000)
      });
      if (res.ok) ready = (await res.json()).ready;
    } catch { /* The SSH connection to the console may itself be down. */ }
    if (!current) {
      badge.dataset.ready = String(ready === true);
      badge.textContent = ready === undefined ? 'État indisponible'
        : ready ? 'Agent prêt' : 'En attente de l’agent';
      badge.hidden = false;
    }
  }
  setTimeout(presence, 2000);
}

// Never serialize the session object, ICE addresses, SDP or exception text.
function summary(s, outcome) {
  return {
    outcome, transport: s.remote ? 'WSS' : 'local', codec: s.codec ?? null,
    durationMs: Math.round(performance.now() - s.began), validatedMs: s.validatedMs ?? null,
    frames: s.frames, videoKbps: s.rate ?? null, iceRttMs: s.rtt ?? null,
    channels: s.open ?? 0, pong: !!s.pong, dtls: !!s.secure, turnTcp: !!s.relayed
  };
}

$('export').onclick = () => {
  const tests = current?.ok ? [...reports, summary(current, 'running')] : reports;
  const blob = new Blob([JSON.stringify({tests: tests.slice(-10)}, null, 2)], {type: 'application/json'});
  const link = document.createElement('a');
  link.href = URL.createObjectURL(blob);
  link.download = 'weremote-reseau.json';
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
};

const remoteMode = fetch('/mode').then(r => r.text()).then(mode => {
  if (mode === 'wss') {
    if (token) presence();
    document.querySelector('.label').textContent = 'Agent autonome / WebSocket TLS mutuel';
  }
  return mode === 'wss';
}).catch(() => false);

function theme(dark) {
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  $('theme').textContent = dark ? 'Mode clair' : 'Mode sombre';
}
theme(localStorage.theme ? localStorage.theme === 'dark' : matchMedia('(prefers-color-scheme: dark)').matches);
$('theme').onclick = () => {
  theme(document.documentElement.dataset.theme !== 'dark');
  localStorage.theme = document.documentElement.dataset.theme;
};

async function request(method, id, body) {
  const headers = {Authorization: 'Bearer ' + token};
  if (id) headers['X-WeRemote-Session'] = id;
  if (body) headers['Content-Type'] = 'application/sdp';
  const res = await fetch('/api/session', {method, headers, body, keepalive: method === 'DELETE'});
  // Closing the peer connection can release the reservation before DELETE
  // arrives. Only a DELETE for an already absent session is idempotent.
  if (!res.ok && !(method === 'DELETE' && res.status === 404)) {
    throw new Error((await res.text()).trim());
  }
  return res;
}

function result(text, outcome = '') {
  $('result').textContent = text;
  $('result').dataset.outcome = outcome;
}

async function stop(error) {
  const session = current;
  if (!session) return;
  current = null;
  $('action').disabled = true;
  clearTimeout(session.timer);
  session.pc?.close();
  video.srcObject = null;
  video.hidden = true;
  $('placeholder').hidden = false;
  try {
    if (session.id) await request('DELETE', session.id);
  } catch {
    if (!error && Date.now() < session.expiry) error = 'Fermeture non confirmée. La réservation expire automatiquement.';
  }
  reports.push(summary(session, error ? 'interrupted' : session.ok ? 'validated' : 'stopped'));
  if (reports.length > 10) reports.shift();
  $('export').disabled = false;
  $('state').textContent = error ? 'Interrompu' : 'Terminé';
  if (error) result(error, 'error');
  else if (!session.ok) result('Test arrêté avant validation.');
  $('time').textContent = 'Durée maximale de 60 s';
  $('action').textContent = 'Relancer le test';
  $('action').disabled = false;
  return !error && Date.now() < session.expiry;
}

async function retryAvc(s) {
  if (current !== s || !s.canRetry) return;
  if (await stop()) await start(true);
}

async function monitor(s) {
  const stats = await s.pc.getStats();
  if (current !== s) return;
  const elapsed = Date.now() - s.start;
  const values = [...stats.values()];
  const transport = values.find(v => v.type === 'transport');
  const pair = stats.get(transport?.selectedCandidatePairId);
  const local = stats.get(pair?.localCandidateId);
  const remote = stats.get(pair?.remoteCandidateId);
  const stream = values.find(v => v.type === 'inbound-rtp' && v.kind === 'video');
  const codec = videoCodec(stats.get(stream?.codecId)?.mimeType);
  const frames = stream?.framesDecoded || 0;
  const count = s.channels.filter(ch => ch.readyState === 'open').length;
  // With the WSS bridge, ICE can discover the agent's loopback port instead
  // of TURN's allocation port. Chromium then selects a peer-reflexive candidate.
  const mapped = s.remote && local?.candidateType === 'prflx'
    && s.pc.getConfiguration().iceTransportPolicy === 'relay'
    && values.some(v => v.type === 'local-candidate' && v.candidateType === 'relay'
      && v.relayProtocol === 'tcp');
  const relayed = (local?.candidateType === 'relay' || mapped) && local.relayProtocol === 'tcp'
    && remote?.candidateType === 'host' && remote.protocol === 'udp';
  const secure = transport?.dtlsState === 'connected';
  s.open = count;
  s.secure = secure;
  s.relayed = relayed;
  if (['H264', 'H265'].includes(codec)) s.codec = codec;
  if (Number.isFinite(pair?.currentRoundTripTime)) s.rtt = Math.round(pair.currentRoundTripTime * 1000);
  if (Number.isFinite(stream?.bytesReceived)) {
    const previous = s.sample;
    if (!previous || stream.timestamp - previous.time >= 1000) {
      if (previous && stream.bytesReceived >= previous.bytes) {
        s.rate = Math.round(8 * (stream.bytesReceived - previous.bytes) / (stream.timestamp - previous.time));
      }
      s.sample = {time: stream.timestamp, bytes: stream.bytesReceived};
    }
  }
  $('rate').textContent = s.rate == null ? '—' : s.rate + ' kbit/s';
  $('rtt').textContent = s.rtt == null ? '—' : s.rtt + ' ms';
  $('time').textContent = Math.max(0, Math.ceil((s.expiry - Date.now()) / 1000)) + ' s restantes';
  $('relay').textContent = relayed ? 'TCP → UDP' : 'En attente';
  $('dtls').textContent = secure ? 'Établi' : 'En attente';
  $('codec').textContent = codec || '—';
  $('frames').textContent = frames;
  $('channels').textContent = count + ' / 2';
  $('ping').textContent = s.pong ? 'Reçue' : 'En attente';
  if (Date.now() >= s.expiry) return stop();
  if (s.pc.connectionState === 'failed') return stop('Liaison interrompue.');
  // Retry only when HEVC packets actually arrive but the decoder produces no image.
  if (s.canRetry && codec === 'H265' && secure && stream.packetsReceived > 0 && !frames) {
    s.firstPacket ??= Date.now();
    if (Date.now() - s.firstPacket >= 3000) return retryAvc(s);
  }
  if (frames > s.frames) s.lastFrame = Date.now();
  s.frames = frames;
  if (s.ok && (Date.now() - s.lastFrame > 3500 || count < 2)) return stop('Flux ou canal interrompu.');
  if (!s.ok && relayed && secure && ['H265', 'H264'].includes(codec) && frames >= 10 && count === 2 && s.pong) {
    s.ok = true;
    s.validatedMs = Math.round(performance.now() - s.began);
    $('export').disabled = false;
    $('state').textContent = 'Connecté';
    const format = codec === 'H265' ? 'H.265' : 'H.264';
    result(`Liaison validée en ${format}. La vidéo et les deux canaux fonctionnent.`, 'ok');
  }
  if (!s.ok && elapsed > 12000) return stop('La liaison n’a pas pu être validée en 12 secondes.');
  s.timer = setTimeout(() => monitor(s).catch(() => {
    if (current === s) stop('Statistiques indisponibles.');
  }), 250);
}

async function start(forceAvc = false) {
  const s = current = {start: Date.now(), began: performance.now(), frames: 0};
  $('availability').hidden = true;
  $('action').disabled = true;
  $('state').textContent = 'Connexion…';
  result(forceAvc ? 'Décodage H.265 indisponible. Nouvel essai en H.264…' : 'Négociation avec le moteur TailRTC…');
  for (const el of document.querySelectorAll('dd')) el.textContent = '—';
  try {
    s.remote = await remoteMode;
    const grant = await (await request('POST')).json();
    s.id = grant.id;
    s.expiry = Date.parse(grant.expires);
    const pc = s.pc = new RTCPeerConnection({iceServers: [grant.ice], iceTransportPolicy: 'relay'});
    const input = pc.createDataChannel('input');
    const mouse = pc.createDataChannel('mouse', {ordered: false, maxRetransmits: 0});
    s.channels = [input, mouse];
    input.onopen = () => input.send('ping');
    input.onmessage = event => { if (event.data === 'pong') s.pong = true; };
    pc.ontrack = event => {
      if (current !== s) return;
      video.srcObject = new MediaStream([event.track]);
      video.hidden = false;
      $('placeholder').hidden = true;
    };
    const tr = pc.addTransceiver('video', {direction: 'recvonly'});
    const prefs = videoPreferences(RTCRtpReceiver.getCapabilities('video').codecs, forceAvc);
    s.canRetry = prefs.canRetry;
    tr.setCodecPreferences(prefs.codecs);
    await setViewerOffer(pc, {pixelWidth: 640, pixelHeight: 360}, 10, prefs.preferred);
    // TailRTC learns the relay from incoming checks. Never send peer addresses.
    const offer = pc.localDescription.sdp.replace(/^a=candidate:.*\r\n/gm, '');
    const answer = await (await request('PUT', s.id, offer)).text();
    try {
      await pc.setRemoteDescription({type: 'answer', sdp: answer});
    } catch (error) {
      if (s.canRetry && /a=rtpmap:\d+ H265\/90000/i.test(answer)) return retryAvc(s);
      throw error;
    }
    $('action').textContent = 'Arrêter le test';
    $('action').disabled = false;
    await monitor(s);
  } catch (error) {
    if (current === s) await stop(error.message);
  }
}
$('action').onclick = () => current ? stop() : start();
if (token) $('action').disabled = false;
else result('Ouvrez le lien privé affiché dans le terminal.', 'error');
window.addEventListener('pagehide', () => { if (current) stop(); });
