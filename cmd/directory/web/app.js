import {inventory} from './inventory.js';
import {openViewer} from './viewer.js';
const $ = id => document.getElementById(id);
let key = '', devices = [], generation = 0, version = 0, timer;
function theme(mode) {
  document.documentElement.dataset.theme=mode;
  $('light').setAttribute('aria-pressed',mode==='light');
  $('theme').setAttribute('aria-pressed',mode==='dark');
  try { localStorage.setItem('weremote-theme',mode); } catch {}
}
let preference;
try { preference=localStorage.getItem('weremote-theme'); } catch {}
theme(preference || (matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light'));
$('light').onclick=()=>theme('light');
$('theme').onclick=()=>theme('dark');
function error(message='') {
  $('error').textContent = message;
  $('error').hidden = !message;
}
let tracked = null, pinTimer, requesting = false;
const decisions = {
  confirming: 'Code à saisir', invalid: 'Code incorrect · Demande annulée',
  pending: 'En attente de confirmation locale', approved: 'Accord temporaire donné',
  declined: 'Demande refusée', cancelled: 'Demande annulée', withdrawn: 'Accord retiré', expired: 'Demande expirée'
};
function clearRequest() {
  tracked?.viewer?.close();
  clearTimeout(pinTimer);
  tracked = null;
  $('unlock').hidden=true;
  $('passcode').value='';
  $('passcode').setCustomValidity('');
  $('pin').textContent = $('requestTitle').textContent = '';
  $('consent').hidden = true;
}
function displayRequest() {
  if (!tracked) return;
  const device = devices.find(d => d.id === tracked.device && d.request === tracked.id);
  if (!device) return clearRequest();
  const active = ['pending','confirming','approved'].includes(device.decision);
  if (device.decision !== 'pending') tracked.pin = '';
  $('consent').hidden = false;
  $('requestTitle').textContent = device.name + ' · ' + decisions[device.decision];
  $('pin').textContent = tracked.pin;
  $('pin').hidden = !tracked.pin;
  $('requestNote').textContent = tracked.pin
    ? 'Communiquez ce code à la personne devant le poste par un canal de confiance. Aucun écran ne sera partagé.'
    : 'Test de consentement uniquement. Aucun accès au bureau.';
  tracked.active=active;
  const unlock=!!tracked.ticket && device.decision==='confirming';
  if (!unlock) $('passcode').value='';
  if (unlock && $('unlock').hidden) {
    $('unlock').hidden=false;
    $('passcode').focus();
  }
  $('unlock').hidden=!unlock;
  if (tracked.ticket) {
    $('requestNote').textContent = device.decision==='pending'
      ? 'Demandez à la personne devant le poste de choisir ses options, de cliquer sur Partager puis de vous dicter le code.'
      : unlock ? 'Saisissez les six caractères communiqués par la personne devant le poste. Une seule tentative.'
      : active ? 'Session active · Arrêt possible des deux côtés.' : 'Pour vous reconnecter, lancez une nouvelle demande.';
    if (!active) tracked.viewer?.close();
    if (device.decision === 'approved' && !tracked.viewer) {
      tracked.viewer = openViewer(tracked, key, () => cancelRequest(device));
    }
  }
  $('cancelRequest').textContent = active ? 'Annuler' : 'Fermer';
  $('requestTime').textContent = active && !(tracked.ticket && device.decision==='approved') ? 'Échéance à ' + new Date(device.until).toLocaleTimeString('fr-FR') : '';
}
let passwordTarget;
function passwordPrompt(d) {
  passwordTarget=d;
  $('accessName').textContent=d.name+' · '+$('org').textContent;
  $('password').value='';
  $('access').showModal();
}
$('cancelAccess').onclick=()=>$('access').close();
$('access').onclose=()=>{ $('password').value=''; passwordTarget=null; };
$('passwordForm').onsubmit=e=>{
  e.preventDefault();
  const target=passwordTarget;
  const secret=$('password').value;
  $('password').value='';
  $('access').close();
  if (target && secret) requestConsent(target, e.submitter, true, secret);
};
async function requestConsent(d, button, control=false, secret=undefined) {
  if (requesting || tracked?.active) return;
  fleet.hideMobile();
  requesting = true;
  if (button) button.disabled = true;
  const started = performance.now();
  const path = secret!==undefined ? '/password' : control ? '/control' : '/requests';
  const result = await api('devices/' + d.id + path,'POST',{},secret);
  secret=undefined;
  if (button) button.disabled = false;
  requesting = false;
  if (!result) return;
  clearRequest();
  tracked = {device:d.id, id:result.id, pin:result.pin, ticket:result.ticket,active:true,quality:$('quality').value};
  // Hide the code even if the SSH tunnel drops during the request.
  pinTimer = setTimeout(() => {
    if (tracked?.id === result.id && tracked.pin) {
      tracked.pin = '';
      displayRequest();
      render();
    }
  }, 60000 - (performance.now() - started));
  // Ignore any list response issued before the successful request.
  version++;
  await refresh();
  if (tracked) $('consent').scrollIntoView({block:'nearest'});
}
$('unlock').onsubmit=async e=>{
  e.preventDefault();
  const request=tracked;
  const code=$('passcode').value.toUpperCase().replace(/[\s-]/g,'').replace(/O/g,'0').replace(/[IL]/g,'1');
  if(!/^[0-9A-HJKMNP-TV-Z]{6}$/.test(code)){
    $('passcode').setCustomValidity('Saisissez les six caractères du poste.');
    $('passcode').reportValidity();
    return;
  }
  if (!request?.ticket || request.checking) return;
  request.checking=true;
  $('passcode').value='';
  const result=await api('devices/'+request.device+'/control/'+request.id+'/unlock','POST',{
    'X-WeRemote-Viewer':request.ticket,'X-WeRemote-Code':code
  });
  request.checking=false;
  if(request===tracked && result) await refresh();
};
$('passcode').oninput=()=>$('passcode').setCustomValidity('');
async function cancelRequest(d) {
  if (tracked?.id === d.request) tracked.viewer?.close();
  if (await api('devices/' + d.id + '/requests/' + d.request + '/cancel', 'POST')) await refresh();
}
$('cancelRequest').onclick = () => {
  const d = devices.find(row => row.request === tracked?.id);
  if (d && ['pending','confirming','approved'].includes(d.decision)) cancelRequest(d);
  else clearRequest();
};
function abandon() {
  if (!tracked?.ticket) return;
  tracked.viewer?.close();
  fetch('/api/devices/' + tracked.device + '/requests/' + tracked.id + '/cancel', {
    method:'POST', headers:{Authorization:'Bearer ' + key}, keepalive:true, redirect:'error'
  }).catch(() => {});
}
window.addEventListener('pagehide', abandon);
function logout() {
  abandon();
  clearRequest();
  generation++;
  key = '';
  devices = [];
  fleet.reset();
  $('access').close();
  $('invitation').close();
  $('code').textContent = $('org').textContent = $('target').textContent = $('tenant').textContent = '';
  $('key').value = $('search').value = '';
  document.querySelector('tbody').replaceChildren();
  $('directory').hidden = $('logout').hidden = true;
  $('login').hidden = false;
  error();
}
$('logout').onclick = logout;
async function api(path, method='GET', extra={}, body=undefined) {
  const request = generation;
  try {
    const res = await fetch('/api/' + path, {method, body, headers:{Authorization:'Bearer ' + key,...extra}, redirect:'error', signal:AbortSignal.timeout(8000)});
    if (generation !== request) return;
    if (res.status === 401) {
      logout();
      error('Clé inconnue ou remplacée.');
      return;
    }
    if (path.endsWith('/password') && [400,403,409].includes(res.status)) {
      error('Connexion refusée. Vérifiez le mot de passe et la disponibilité du poste puis attendez cinq secondes.');
      return;
    }
    if (res.status === 409) {
      error('Demande indisponible. Vérifiez que la disponibilité est activée dans WeRemote sur le poste.');
      return;
    }
    if (!res.ok) throw Error();
    const data = path==='windows' ? await res.blob() : res.status === 204 ? true : await res.json();
    if (generation === request) return data;
  } catch {
    if (generation === request) error('Mise à jour impossible. Vérifiez le tunnel SSH et le contrôleur.');
  }
}
function format(time) {
  return time ? new Date(time).toLocaleString('fr-FR',{dateStyle:'short',timeStyle:'short'}) : 'Jamais';
}
const fleet=inventory({
  api,refresh,format,connect:(d,button)=>requestConsent(d,button,true),
  request:requestConsent,password:passwordPrompt,cancel:cancelRequest,busy:()=>!!tracked?.active
});
function render() {fleet.render(devices);}

for(const button of document.querySelectorAll('.download')) button.onclick=async()=>{
  button.disabled=true;
  const file=await api('windows');
  button.disabled=false;
  if(!file) {
    button.textContent='Échec du téléchargement. Réessayer';
    return;
  }
  if(!window.crypto?.subtle) {
    button.textContent='Ouvrez la console via HTTPS ou 127.0.0.1';
    return;
  }
  const digest=await crypto.subtle.digest('SHA-256',await file.arrayBuffer());
  const actual=Array.from(new Uint8Array(digest),n=>n.toString(16).padStart(2,'0')).join('');
  if(actual!==$('digest').textContent){
    button.textContent='Version modifiée. Actualisez la console.';
    return;
  }
  const link=document.createElement('a');
  link.href=URL.createObjectURL(file);
  link.download='TailRemote.exe';
  link.click();
  setTimeout(()=>URL.revokeObjectURL(link.href),30000);
};
async function refresh() {
  const n = ++version;
  const data = await api('devices');
  if (!data || n !== version) return;
  error();
  devices = data.devices;
  displayRequest();
  $('org').textContent = $('tenant').textContent = data.tenant;
  $('login').hidden = true;
  $('directory').hidden = $('logout').hidden = false;
  $('digest').textContent=data.windows.sha256;
  $('source').href='https://github.com/weaccess/tailremote/tree/'+data.windows.revision;
  $('updated').textContent = 'Actualisé à ' + new Date().toLocaleTimeString('fr-FR');
  render();
}
$('login').onsubmit = e => {
  e.preventDefault();
  generation++;
  key = $('key').value.trim();
  $('key').value = '';
  refresh();
};
$('invite').onclick = async () => {
  $('invite').disabled = true;
  const data = await api('invitations','POST');
  $('invite').disabled = false;
  if (!data) return;
  $('target').textContent = $('org').textContent;
  $('code').textContent = data.code;
  $('expiry').textContent = 'Usage unique · valable jusqu’au ' + format(data.expires);
  $('copy').textContent = 'Copier le code';
  $('invitation').showModal();
  timer = setTimeout(() => $('invitation').close(), 600000);
};
$('copy').onclick = async () => {
  try { await navigator.clipboard.writeText($('code').textContent); $('copy').textContent = 'Copié'; }
  catch { $('copy').textContent = 'Sélectionnez le code'; }
};
$('close').onclick = () => $('invitation').close();
$('invitation').onclose = () => { clearTimeout(timer); $('code').textContent = ''; };
let ticks = 0, polling = false;
setInterval(async () => {
  ticks++;
  if (!key || $('directory').hidden || polling || requesting || $('access').open) return;
  if (tracked || ticks % 5 === 0) {
    polling = true;
    try { await refresh(); } finally { polling = false; }
  }
}, 2000);
