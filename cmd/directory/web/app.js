import {licensePanel} from './license.js';
import {t,locale,limitMessage} from './language.js';
import {denied} from './networks.js';
import {androidAssistance} from './android.js';
import {authentication} from './auth.js';
import {inventory} from './inventory.js';
import {openViewer} from './viewer.js';
const $ = id => document.getElementById(id);
let devices = [], generation = 0, version = 0, timer;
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
  confirming: t('Code à saisir'), invalid: t('Code incorrect · Demande annulée'),
  pending: t('En attente de confirmation locale'), approved: t('Accord temporaire donné'),
  declined: t('Demande refusée'), cancelled: t('Demande annulée'), withdrawn: t('Accord retiré'), expired: t('Demande expirée')
};
function clearRequest() {
  tracked?.viewer?.close();
  clearTimeout(pinTimer);
  clearTimeout(tracked?.poll);
  tracked = null;
  $('unlock').hidden=true;
  $('passcode').value='';
  $('passcode').setCustomValidity('');
  $('pin').textContent = $('requestTitle').textContent = '';
  $('consent').hidden = true;
}
function displayRequest() {
  if (!tracked || tracked.guest) return;
  const device = devices.find(d => d.id === tracked.device && d.request === tracked.id);
  if (!device) return clearRequest();
  const active = ['pending','confirming','approved'].includes(device.decision);
  if (device.decision !== 'pending') tracked.pin = '';
  $('consent').hidden = false;
  $('requestTitle').textContent = device.name + ' · ' + decisions[device.decision];
  $('pin').textContent = tracked.pin;
  $('pin').hidden = !tracked.pin;
  $('requestNote').textContent = tracked.pin
    ? t('Communiquez ce code à la personne devant le poste par un canal de confiance. Aucun écran ne sera partagé.')
    : t('Test de consentement uniquement. Aucun accès au bureau.');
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
      ? t('Demandez à la personne devant le poste de choisir ses options, de cliquer sur Partager puis de vous dicter le code.')
      : unlock ? t('Saisissez les six caractères communiqués par la personne devant le poste. Une seule tentative.')
      : active ? t('Session active · Arrêt possible des deux côtés.') : t('Pour vous reconnecter, lancez une nouvelle demande.');
    if (!active) tracked.viewer?.close();
    if (device.decision === 'approved' && !tracked.stopping) {
      if (device.lockPhase==='switching') {
        $('viewerStatus').textContent=t('Déverrouillage · Reprise du bureau…');
        return;
      }
      // Only a controller-authorized transfer can replace the existing
      // transport. A normal network error never restarts a session.
      if (device.lockPhase==='desktop' && tracked.phase==='screen') {
        tracked.viewer?.close(true);
        tracked.viewer=null;
        tracked.started=performance.now();
      }
      if (!tracked.viewer) {
        tracked.phase=device.lockPhase;
        tracked.viewer=openViewer(tracked,()=>cancelRequest(device));
      }
    }
  }
  $('cancelRequest').textContent = active ? t('Annuler') : t('Fermer');
  $('requestTime').textContent = active && !(tracked.ticket && device.decision==='approved') ? t('Échéance à ') + new Date(device.until).toLocaleTimeString(locale) : '';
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
  const headers=d.lockedAccess?{'X-WeRemote-Desktop':'locked'}:{};
  const result = await api('devices/' + d.id + path,'POST',headers,secret);
  secret=undefined;
  if (button) button.disabled = false;
  requesting = false;
  if (!result) return;
  clearRequest();
  tracked = {started:path==='/password'?started:undefined,device:d.id, id:result.id, pin:result.pin, ticket:result.ticket,active:true,quality:$('quality').value};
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
    $('passcode').setCustomValidity(t('Saisissez les six caractères du poste.'));
    $('passcode').reportValidity();
    return;
  }
  if (!request?.ticket || request.checking) return;
  request.checking=true;
  $('passcode').value='';
  request.started=performance.now();
  const result=await api('devices/'+request.device+'/control/'+request.id+'/unlock','POST',{
    'X-WeRemote-Viewer':request.ticket,'X-WeRemote-Code':code
  });
  request.checking=false;
  if(request===tracked && result) await refresh();
};
$('passcode').oninput=()=>$('passcode').setCustomValidity('');
async function cancelRequest(d) {
  if (tracked?.id === d.request) {tracked.stopping=true;tracked.viewer?.close();}
  if (await api('devices/' + d.id + '/requests/' + d.request + '/cancel', 'POST')) await refresh();
}
$('cancelRequest').onclick = () => {
  if (tracked?.guest) return cancelGuest(tracked);
  const d = devices.find(row => row.request === tracked?.id);
  if (d && ['pending','confirming','approved'].includes(d.decision)) cancelRequest(d);
  else clearRequest();
};
const android=androidAssistance();
const deployment=$('deployment');
const guestDialog=$('guestDialog');
const guestStatus=message=>{$('guestError').textContent=t(message);};
$('guestURL').textContent=$('guestURL').href;
$('guestStart').onclick=()=>{
  $('closeLeft').click();
  guestStatus('');
  guestDialog.showModal();
};
guestDialog.onclose=()=>{$('guestCode').value='';};
function cancelGuest(g) {
  if(tracked===g) clearRequest();
  fetch('/api/guest/'+g.id,{method:'DELETE',keepalive:true,redirect:'error',
    headers:{'X-WeRemote':'1','X-WeRemote-Viewer':g.ticket}}).catch(()=>{});
}
async function pollGuest(g) {
  if(tracked!==g) return;
  const result=await api('guest/'+g.id,'GET',{'X-WeRemote-Viewer':g.ticket});
  if(tracked!==g) return;
  if(!result || result.error){
    cancelGuest(g);
    error(t('Assistance terminée ou demande expirée.'));
    return;
  }
  if(result.state==='active' && !g.viewer){
    $('requestNote').textContent=t('Session active · Arrêt possible des deux côtés.');
    g.viewer=openViewer(g,()=>cancelGuest(g));
  }
  g.poll=setTimeout(()=>pollGuest(g),g.viewer?1800:800);
}
$('guestForm').onsubmit=async e=>{
  e.preventDefault();
  if(requesting || tracked?.active) return guestStatus('Une assistance est déjà en cours. Réessayez plus tard.');
  const input=$('guestCode'),code=input.value.replace(/[\s-]/g,'');
  if(!/^[0-9]{9}$/.test(code)) return guestStatus('Saisissez les neuf chiffres communiqués par le client.');
  requesting=$('guestSubmit').disabled=true;
  guestStatus('');
  input.value='';
  const g=await api('guest','POST',{'X-WeRemote-Code':code});
  requesting=$('guestSubmit').disabled=false;
  if(!g || g.error) {
    guestStatus(g?.limit || (g?.error===429?'Trop de tentatives. Patientez une minute.':
      g?.error===404?'Code incorrect, expiré ou déjà utilisé.':'Service indisponible.'));
    input.focus();
    return;
  }
  if(!guestDialog.open) return cancelGuest(g);
  guestDialog.close();
  clearRequest();
  if(g.platform==='android') {
    android.connectGuest(g,()=>cancelGuest(g));
    return;
  }
  tracked=Object.assign(g,{guest:true,active:true,quality:$('quality').value});
  $('pin').hidden=true;
  $('requestTitle').textContent=t('Assistance ponctuelle')+' · Windows';
  $('requestTime').textContent='';
  $('requestNote').textContent=t('En attente de confirmation locale');
  $('cancelRequest').textContent=t('Annuler');
  $('consent').hidden=false;
  $('consent').scrollIntoView({block:'nearest'});
  pollGuest(g);
};
function removeQR(image) {
  if (image.hasAttribute('src')) URL.revokeObjectURL(image.src);
  image.removeAttribute('src');
}
function setQR(image,encoded) {
  removeQR(image);
  const png=Uint8Array.from(atob(encoded),c=>c.charCodeAt(0));
  image.src=URL.createObjectURL(new Blob([png],{type:'image/png'}));
}

// Generate the APK link only when its tile is visible. Opening a registered
// phone directly in the viewer must not issue a download link.
let apkRequest;
function clearApkQR(message='') {
  clearInterval(apkRequest?.timer);
  removeQR($('apkQR'));
  $('apkQR').hidden=$('apkCountdown').hidden=true;
  $('apkQRStatus').textContent=t(message);
}
async function loadApkQR() {
  clearApkQR('Création du QR code…');
  $('renewApkQR').disabled=true;
  const request=apkRequest={};
  const start=Date.now();
  const data=await api('android-package/qr','POST');
  if (request!==apkRequest || !deployment.open) return;
  $('renewApkQR').disabled=false;
  if (!data) return clearApkQR('QR code indisponible. Réessayez.');
  setQR($('apkQR'),data.qr);
  $('apkQRStatus').textContent='';
  $('apkQR').hidden=$('apkCountdown').hidden=false;
  const expires=start+data.validFor*1000;
  function tick() {
    const seconds=Math.ceil((expires-Date.now())/1000);
    if (seconds<=0) return clearApkQR('QR code expiré');
    $('apkCountdown').textContent=t('Expire dans ')+Math.floor(seconds/60)+':'+String(seconds%60).padStart(2,'0');
  }
  request.timer=setInterval(tick,1000);
  tick();
}
$('renewApkQR').onclick=loadApkQR;
new IntersectionObserver(entries=>{
  if (entries.at(-1).isIntersecting && deployment.open && !apkRequest) loadApkQR();
}).observe($('apkTile'));
const deployTabs=[...$('deployTabs').querySelectorAll('[role=tab]')];
function selectDeployTab(selected) {
  for (const tab of deployTabs) {
    const current=tab===selected;
    tab.setAttribute('aria-selected',String(current));
    tab.tabIndex=current?0:-1;
    $(tab.getAttribute('aria-controls')).hidden=!current;
  }
}
for (const tab of deployTabs) tab.onclick=()=>selectDeployTab(tab);
$('deployTabs').onkeydown=e=>{
  const index=deployTabs.indexOf(e.target);
  const next={ArrowLeft:(index-1+deployTabs.length)%deployTabs.length,
    ArrowRight:(index+1)%deployTabs.length,Home:0,End:deployTabs.length-1}[e.key];
  if (next===undefined) return;
  e.preventDefault();
  selectDeployTab(deployTabs[next]);
  deployTabs[next].focus();
};
deployment.addEventListener('close',()=>{
  if (deployment.open) return;
  clearApkQR();
  apkRequest=null;
  selectDeployTab($('deployWindows'));
  for (const section of deployment.querySelectorAll('details')) section.open=false;
  for (const message of deployment.querySelectorAll('.downloadError')) message.textContent='';
});
function connectPhone(device) {
  if ($('deployTabs').hidden || !device.androidKey) return;
  selectDeployTab($('deployAndroid'));
  android.connect(device);
}
function abandon() {
  android.close();
  if (tracked?.guest) return cancelGuest(tracked);
  if (!tracked?.ticket) return;
  tracked.viewer?.close();
  fetch('/api/devices/' + tracked.device + '/requests/' + tracked.id + '/cancel', {
    method:'POST', headers:{'X-WeRemote':'1'}, keepalive:true, redirect:'error'
  }).catch(() => {});
}
window.addEventListener('pagehide', abandon);
function logout() {
  abandon();
  clearRequest();
  generation++;
  account.reset();
  licenses.reset();
  devices = [];
  fleet.reset();
  $('access').close();
  guestDialog.close();
  $('invitation').close();
  $('code').textContent = $('org').textContent = $('target').textContent = $('tenant').textContent = '';
  $('search').value = '';
  document.querySelector('tbody').replaceChildren();
  $('directory').hidden = $('logout').hidden = true;
  $('login').hidden = false;
  error();
}
$('logout').onclick = async () => {
  if(await api('auth/logout','POST')) logout();
};
async function api(path, method='GET', extra={}, body=undefined) {
  const request = generation;
  try {
    const res = await fetch('/api/' + path, {method, body, headers:{'X-WeRemote':'1',...extra}, redirect:'error', signal:AbortSignal.timeout(8000)});
    if (generation !== request) return;
    if (res.status === 401) {
      const blocked=res.headers.get('X-WeRemote-Denied')==='network';
      if (!$('directory').hidden) {logout();error(t(blocked?denied:'Session expirée. Reconnectez-vous.'));}
      if(blocked) $('loginError').textContent=t(denied);
      return;
    }
    const limit=limitMessage(res.headers.get('X-WeRemote-Limit'));
    if(limit){
      if(path==='guest') return {error:res.status,limit};
      error(limit);
      return;
    }
    if (!res.ok && (path==='guest'||path.startsWith('guest/'))) return {error:res.status};
    if (path.endsWith('/password') && [400,403,409].includes(res.status)) {
      error(t('Connexion refusée. Vérifiez le mot de passe et la disponibilité du poste puis attendez cinq secondes.'));
      return;
    }
    if (res.status === 409) {
      error(t('Demande indisponible. Vérifiez que la disponibilité est activée dans WeRemote sur le poste.'));
      return;
    }
    if (!res.ok) throw Error();
    const data = ['windows','installer','android-package'].includes(path) ? await res.blob() : res.status === 204 ? true : await res.json();
    if (generation === request) return data;
  } catch {
    if (generation === request) error(t('Mise à jour impossible. Vérifiez la connexion au contrôleur.'));
  }
}
function format(time) {
  return time ? new Date(time).toLocaleString(locale,{dateStyle:'short',timeStyle:'short'}) : t('Jamais');
}
const fleet=inventory({
  api,refresh,format,connect:(d,button)=>d.android?connectPhone(d):requestConsent(d,button,true),
  request:requestConsent,password:passwordPrompt,cancel:cancelRequest,busy:()=>!!tracked?.active
});
function render() {fleet.render(devices);}

for(const button of document.querySelectorAll('.download,#installer,#apk')) button.onclick=async()=>{
  const message=button.closest('[role=tabpanel],#windowsInstructions').querySelector('.downloadError');
  message.textContent='';
  button.disabled=true;
  const installer=button.id==='installer', apk=button.id==='apk';
  const file=await api(apk?'android-package':installer?'installer':'windows');
  button.disabled=false;
  if(!file) {
    message.textContent=t('Échec du téléchargement. Réessayer');
    return;
  }
  if(!window.crypto?.subtle) {
    message.textContent=t('Ouvrez la console via HTTPS ou localhost');
    return;
  }
  const digest=await crypto.subtle.digest('SHA-256',await file.arrayBuffer());
  const actual=Array.from(new Uint8Array(digest),n=>n.toString(16).padStart(2,'0')).join('');
  if(actual!==$(apk?'apkDigest':installer?'installerDigest':'digest').textContent){
    message.textContent=t('Version modifiée. Actualisez la console.');
    return;
  }
  const link=document.createElement('a');
  link.href=URL.createObjectURL(file);
  link.download=apk?'WeRemote-Assistance.apk':installer?'WeRemote-x64.msi':'TailRemote.exe';
  link.click();
  setTimeout(()=>URL.revokeObjectURL(link.href),30000);
};
async function refresh() {
  const n = ++version;
  const data = await api('devices');
  if (!data || n !== version) return;
  error();
  devices = data.devices;
  if (pendingPhone && $('invitation').open) {
    const phone=devices.find(d=>d.id===pendingPhone && d.android);
    if (phone) {
      if ($('phoneComplete').hidden) {
        clearInvitation();
        $('deviceCode').hidden=true;
        $('phoneComplete').hidden=false;
        $('phoneComplete').querySelector('[data-close]').focus();
      }
      $('registeredName').textContent=[phone.alias || phone.name,phone.site,phone.group].filter(Boolean).join(' · ');
      $('registeredHint').hidden=phone.available;
      $('callPhone').disabled=!phone.available || !phone.androidKey || !phone.control || !!tracked ||
        ['pending','confirming','approved'].includes(phone.decision);
      $('callPhone').onclick=()=>{
        $('invitation').close();
        connectPhone(phone);
      };
    }
  }
  for (const d of devices) {
    d.clientStatus = d.android?'android':!d.clientRevision ? 'unknown' : d.clientRevision===data.windows.revision ? 'same' : 'different';
  }
  $('clientVersion').textContent='TailRemote '+data.windows.version+' · WeRemote '+data.windows.revision.slice(0,8);
  displayRequest();
  $('org').textContent = $('tenant').textContent = data.tenant;
  account.show(data.account,data.tenant);
  licenses.show(data.capacity,data.account,data.tenant);
  $('login').hidden = true;
  $('directory').hidden = $('logout').hidden = false;
  $('guestStart').hidden=!data.guests;
  if (deployment.open && !android.guest && (data.account.role==='technician' || (!data.android && !$('androidPanel').hidden))) android.close();
  $('deployTabs').hidden=!data.android;
  $('platformField').hidden=!data.android;
  $('pilotWarning').hidden=!!data.android?.release;
  $('apkUpdate').hidden=!data.android?.release;
  $('apkVersion').textContent=data.android?.version || '';
  $('apkHost').textContent=data.android?.host || '';
  $('apkDigest').textContent=data.android?.sha256 || '';
  $('digest').textContent=data.windows.sha256;
  $('installerDigest').textContent=data.windows.installerSha256;
  for (const d of devices) Object.assign(d,{lockAllowed:data.account.owner && data.account.recent,owner:data.account.owner});
  $('source').href='https://github.com/weaccess/tailremote/tree/'+data.windows.revision;
  $('updated').textContent = t('Actualisé à ') + new Date().toLocaleTimeString(locale);
  render();
}
const licenses=licensePanel(refresh);
const account=authentication(async()=>{generation++;await refresh();},refresh,()=>devices);
account.start();
let invitationNumber=0,pendingPhone;
$('platform').onchange=()=>{
  $('invitePlatform').textContent=$('platform').value==='android'?'ANDROID':'WINDOWS X64';
};
$('invite').onclick=$('registerWindows').onclick=()=>openInvitation('windows');
$('registerPhone').onclick=()=>openInvitation('android');
function openInvitation(platform) {
  deployment.close();
  invitationNumber++;
  pendingPhone=null;
  $('phoneComplete').hidden=true;
  $('deviceForm').reset();
  $('windowsInstructions').querySelector('.downloadError').textContent='';
  $('platform').value=platform;
  $('platform').onchange();
  $('deviceForm').hidden = false;
  $('deviceCode').hidden = $('inviteError').hidden = true;
  $('generateCode').disabled = false;
  fleet.prepareInvitation();
  $('invitation').showModal();
}
$('deviceForm').onsubmit = async e => {
  e.preventDefault();
  if ($('generateCode').disabled) return;
  const n=invitationNumber;
  const fields={alias:$('newAlias').value.trim(),site:$('newSite').value.trim(),group:$('newGroup').value.trim()};
  $('generateCode').disabled = true;
  $('inviteError').hidden = true;
  const phone=$('platform').value==='android';
  const data = await api(phone?'android-invitations':'invitations','POST',{'Content-Type':'application/json'},JSON.stringify(fields));
  if (n!==invitationNumber || !$('invitation').open) return;
  $('generateCode').disabled = false;
  if (!data) { $('inviteError').hidden=false; return; }
  $('windowsInstructions').hidden=phone;
  $('phoneInstructions').hidden=!phone;
  if(phone) {
    pendingPhone=data.device;
    setQR($('phoneQR'),data.qr);
    $('phoneTenant').textContent=$('org').textContent;
  }
  $('target').textContent = $('org').textContent;
  $('assigned').textContent = Object.values(fields).filter(Boolean).join(' · ');
  $('assigned').hidden = !$('assigned').textContent;
  $('code').textContent = data.code;
  $('expiry').textContent = t('Usage unique · valable jusqu’au ') + format(data.expires);
  $('copy').textContent = t('Copier le code');
  $('deviceForm').hidden = true;
  $('deviceCode').hidden = false;
  $('copy').focus();
  timer = setTimeout(() => $('invitation').close(), 600000);
};
$('copy').onclick = async () => {
  try { await navigator.clipboard.writeText($('code').textContent); $('copy').textContent = t('Copié'); }
  catch { $('copy').textContent = t('Sélectionnez le code'); }
};
$('close').onclick = () => $('invitation').close();
function clearInvitation() {
  clearTimeout(timer);
  removeQR($('phoneQR'));
  $('phoneTenant').textContent='';
  $('code').textContent = $('assigned').textContent = '';
}
$('invitation').onclose = () => {
  if ($('invitation').open) return;
  clearInvitation();
  pendingPhone=null;
  $('callPhone').onclick=null;
  $('registeredName').textContent='';
  $('deviceForm').reset();
  $('newSites').replaceChildren();
  $('newGroups').replaceChildren();
};
let ticks = 0, polling = false;
setInterval(async () => {
  ticks++;
  if ($('directory').hidden || polling || requesting || $('access').open) return;
  if (tracked ? (tracked.active && (!tracked.viewer || tracked.phase==='screen') || ticks%4===0) : ticks%(pendingPhone?4:20)===0) {
    polling = true;
    try { await refresh(); } finally { polling = false; }
  }
}, 500);
