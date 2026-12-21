import {openViewer} from './viewer.js';
const $ = id => document.getElementById(id);
let key = '', devices = [], filter = 'all', generation = 0, version = 0, timer;
const labels = {online:'En ligne', offline:'Hors ligne', revoked:'Révoqué', expired:'Expiré'};
function theme(dark) {
  document.documentElement.classList.toggle('dark', dark);
  $('theme').textContent = dark ? 'Mode clair' : 'Mode sombre';
}
theme(matchMedia('(prefers-color-scheme: dark)').matches);
$('theme').onclick = () => theme(!document.documentElement.classList.contains('dark'));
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
  requesting = true;
  button.disabled = true;
  const started = performance.now();
  const path = secret!==undefined ? '/password' : control ? '/control' : '/requests';
  const result = await api('devices/' + d.id + path,'POST',{},secret);
  secret=undefined;
  button.disabled = false;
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
  filter = 'all';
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
    const data = res.status === 204 ? true : await res.json();
    if (generation === request) return data;
  } catch {
    if (generation === request) error('Mise à jour impossible. Vérifiez le tunnel SSH et le contrôleur.');
  }
}
function format(time) {
  return time ? new Date(time).toLocaleString('fr-FR',{dateStyle:'short',timeStyle:'short'}) : 'Jamais';
}
function cell(row, value) {
  const td = row.insertCell();
  td.textContent = value;
  return td;
}
function render() {
  const rows = document.querySelector('tbody');
  rows.replaceChildren();
  const search = $('search').value.toLowerCase().trim();
  for (const tab of $('tabs').children) tab.setAttribute('aria-pressed', tab.dataset.state === filter);
  for (const d of devices) {
    const inactive = ['expired','revoked'].includes(d.state);
    if (filter !== 'all' && filter !== (inactive ? 'inactive' : d.state)) continue;
    if (!(d.name + ' ' + d.id).toLowerCase().includes(search)) continue;
    const row = rows.insertRow();
    const id = document.createElement('code');
    id.textContent = d.id;
    cell(row,d.name).append(id);
    const badge = document.createElement('span');
    badge.className = 'badge ' + d.state;
    badge.textContent = labels[d.state];
    row.insertCell().append(badge);
    cell(row,format(d.lastSeen));
    cell(row,format(d.expires));
    const action = row.insertCell();
    const active = ['pending','confirming','approved'].includes(d.decision);
    if (!inactive && d.available) {
      const button = document.createElement('button');
      button.className = 'request';
      button.textContent = active ? 'Annuler' : 'Demander un accord';
      button.disabled = !active && !!(tracked?.active);
      if (!active && d.control) {
        const connect = document.createElement('button');
        connect.className = 'request connect';
        connect.textContent = 'Connecter';
        connect.disabled = button.disabled;
        connect.onclick = () => requestConsent(d, connect, true);
        action.append(connect);
        if (d.password) {
          const fixed=document.createElement('button');
          fixed.className='request password';
          fixed.textContent='Mot de passe';
          fixed.disabled=button.disabled;
          fixed.onclick=()=>passwordPrompt(d);
          action.append(fixed);
          connect.textContent='Code unique';
        }
        button.classList.add('plain');
        button.textContent = 'Test d’accord';
      }
      button.onclick = () => active ? cancelRequest(d) : requestConsent(d, button);
      action.append(button);
    }
    if (d.decision && !inactive) {
      const state = document.createElement('div');
      state.className = 'decision';
      state.textContent = decisions[d.decision];
      badge.after(state);
    } else if (d.state === 'online' && !d.available) {
      badge.title = 'Ouvrez WeRemote dans TailRemote et activez l’interrupteur de disponibilité.';
    }
    if (!inactive) {
      const button = document.createElement('button');
      button.className = 'plain danger';
      button.textContent = 'Révoquer';
      button.onclick = async () => {
        if (!confirm('Révoquer définitivement ' + d.name + ' (' + d.id + ') dans ' + $('org').textContent + ' ?')) return;
        if (await api('devices/' + d.id + '/revoke','POST')) refresh();
      };
      action.append(button);
    }
  }
  $('empty').hidden = !!rows.children.length;
  $('empty').textContent = devices.length ? 'Aucun résultat pour cette recherche.' : 'Ajoutez un premier poste à cette organisation.';
  $('summary').textContent = devices.filter(d => d.state === 'online').length + ' en ligne sur ' + devices.length;
}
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
$('tabs').onclick = e => {
  if (e.target.dataset.state) { filter = e.target.dataset.state; render(); }
};
$('search').oninput = render;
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
