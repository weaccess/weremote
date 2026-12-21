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
function logout() {
  generation++;
  key = '';
  devices = [];
  filter = 'all';
  $('invitation').close();
  $('code').textContent = $('org').textContent = $('target').textContent = $('tenant').textContent = '';
  $('key').value = $('search').value = '';
  document.querySelector('tbody').replaceChildren();
  $('directory').hidden = $('logout').hidden = true;
  $('login').hidden = false;
  error();
}
$('logout').onclick = logout;
async function api(path, method='GET') {
  const request = generation;
  try {
    const res = await fetch('/api/' + path, {method, headers:{Authorization:'Bearer ' + key}, redirect:'error', signal:AbortSignal.timeout(8000)});
    if (generation !== request) return;
    if (res.status === 401) {
      logout();
      error('Clé inconnue ou remplacée.');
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
setInterval(() => { if (key && !$('directory').hidden) refresh(); }, 10000);
