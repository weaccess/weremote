import {t,locale} from './language.js';
import {icon} from './icons.js';

const $ = id => document.getElementById(id);
const esc = value => String(value ?? '').replaceAll('&','&amp;').replaceAll('<','&lt;')
  .replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#39;');
const states = {all:'Tous',online:'En ligne',busy:'En intervention',offline:'Hors ligne',revoked:'Révoqués',expired:'Expirés'};
const live = d => ['pending','confirming','approved'].includes(d.decision);
const inactive = d => ['revoked','expired'].includes(d.state);
const canNotify = d => d.android && d.androidNotify && d.control && !d.available && d.state==='offline' && !live(d);
const state = d => !inactive(d) && live(d) && d.control ? 'busy' : d.state;
const title = d => (d.alias || d.name)+(d.lockedAccess?' · '+t('Écran verrouillé'):'');
const values = (rows,field) => [...new Set(rows.map(d=>d[field]).filter(Boolean))].sort(compare);
const compare = (a,b) => a.localeCompare(b,locale,{numeric:true,sensitivity:'base'});
const options = list => list.map(s=>'<option>'+esc(s)+'</option>').join('');
const clientLabels = {same:'Même révision',different:'Révision différente',unknown:'Révision inconnue'};
const mobile = matchMedia('(max-width:960px)');
function badge(d) {
  const name=state(d);
  const label=t({revoked:'Révoqué',expired:'Expiré'}[d.state] || states[name]);
  return '<span class="status '+d.state+' '+({online:'s0',offline:'s1',busy:'s2',revoked:'s3',expired:'s3'}[name])+'">'+label+'</span>';
}
// The directory measures elapsed time. The operator's clock and time zone
// cannot change which devices appear in this filter.
const longAbsent = d => d.state==='offline' && Number.isInteger(d.inactiveDays) && d.inactiveDays>=90;
function inactivity(d,full=false) {
  if(!longAbsent(d)) return '';
  const label=t('Sans contact depuis {n} jours').replace('{n}',d.inactiveDays);
  const duration=full?label:d.inactiveDays+t(' j');
  return '<span class="idleFlag '+(full?'detailFlag':'smallFlag')+'" title="'+label+'" role="img" aria-label="'+label+'">'+icon('clock')+duration+'</span>';
}
function versionCell(d) {
  if(!d.clientVersion) return '<small>'+t('Inconnue')+'</small>';
  const version='<strong>'+esc(d.clientVersion)+'</strong>';
  const label={current:'À jour',available:'À mettre à jour',newer:'Plus récente'}[d.updateStatus];
  if(!label) return version;
  const hint=d.targetVersion?' title="'+t('Version disponible')+' · '+esc(d.targetVersion)+'"':'';
  const mark=d.updateStatus==='current'?icon('check'):d.updateStatus==='available'?icon('up'):'';
  return version+'<small class="'+esc(d.updateStatus)+'"'+hint+'>'+mark+t(label)+'</small>';
}
function favorite(d) {
  return '<button class="icoBtn fav '+(d.favorite?'on':'')+'" aria-pressed="'+d.favorite+'" aria-label="'+t('Favori · ')+esc(title(d))+'" '+(d.state==='revoked'?'disabled':'')+'>'+icon('star')+'</button>';
}

export function inventory({api,refresh,format,back,connect,password,request,cancel,busy}) {
  let devices=[], selected, scope='all', filter='all', site='', group='', access='', client='', update='', absent=false, direction=1;
  let previous='', revision=0;
  const panel=$('panel');
  let showDetails=true;
  document.querySelectorAll('[data-i]').forEach(el=>el.innerHTML=icon(el.dataset.i));
  mobile.addEventListener('change',()=>{previous='';render();});
  const closeMenu=()=>document.body.classList.remove('menu');
  $('menu').onclick=()=>document.body.classList.add('menu');
  $('closeLeft').onclick=closeMenu;
  $('veil').onclick=()=>document.body.classList.contains('menu')?closeMenu():select(null);
  for(const button of document.querySelectorAll('[data-close]')) button.onclick=()=>button.closest('dialog').close();
  $('refresh').onclick=refresh;
  $('search').oninput=()=>render();
  $('sort').onclick=()=>{direction*=-1;render();};
  $('site').onchange=()=>{site=$('site').value;render();};
  $('tabs').onclick=e=>{
    const tab=e.target.closest('button');
    if(tab){filter=tab.dataset.state;render();}
  };
  document.addEventListener('keydown',e=>{
    if($('directory').hidden || document.querySelector('dialog[open]') || !$('consent').hidden) return;
    if(e.key==='Escape'){
      if(document.body.classList.contains('menu')) return closeMenu();
      if(!$('settingsPage').hidden) return back();
      select(null);
    }
    if(e.key==='/' && !/INPUT|SELECT|TEXTAREA/.test(e.target.tagName) && !e.ctrlKey && !e.metaKey && !e.altKey){
      e.preventDefault();($('settingsPage').hidden?$('search'):$('memberQuery')).focus();
    }
  });
  const resetFilters=()=>{
    filter='all';absent=false;site=group=access=client=update=$('search').value='';
  };
  document.querySelectorAll('[data-scope]').forEach(button=>button.onclick=()=>{
    back();scope=button.dataset.scope;
    resetFilters();closeMenu();render();
  });
  $('filters').onclick=()=>{
    $('group').innerHTML='<option value="">'+t('Tous les groupes')+'</option>'+options(values(devices,'group'));
    $('group').value=group;
    $('availability').value=access;
    $('clientFilter').value=client;
    $('updateFilter').value=update;
    $('inactiveFilter').checked=absent;
    $('filterDialog').showModal();
  };
  $('filterDialog').querySelector('form').onsubmit=()=>{
    group=$('group').value;client=$('clientFilter').value;access=$('availability').value;
    update=$('updateFilter').value;
    absent=$('inactiveFilter').checked;
    if(absent && filter!=='offline') filter='all';
    render();
  };
  $('resetFilters').onclick=()=>{resetFilters();$('filterDialog').close();render();};

  function prepareInvitation() {
    $('newSites').innerHTML=options(values(devices,'site'));
    $('newSite').value=site;
    $('newSite').oninput=()=>{
      $('newGroup').value='';
      const selectedSite=$('newSite').value.trim();
      $('newGroups').innerHTML=options(values(devices.filter(d=>d.site===selectedSite),'group'));
    };
    $('newSite').oninput();
  }
  function populate() {
    const d=devices.find(row=>row.id===$('editDevice').value);
    if(!d) return;
    $('alias').value=d.alias;
    $('editSite').value=d.site;
    $('editGroup').value=d.group;
  }
  function edit(id) {
    closeMenu();
    const editable=devices.filter(d=>d.state!=='revoked');
    $('editDevice').replaceChildren(...editable.map(d=>new Option(d.name+' · '+d.id.slice(0,8),d.id)));
    if(editable.some(d=>d.id===id)) $('editDevice').value=id;
    $('knownSites').innerHTML=options(values(devices,'site'));
    $('knownGroups').innerHTML=options(values(devices,'group'));
    populate();
    $('edit').showModal();
  }
  $('organize').onclick=()=>edit(selected);
  $('editDevice').onchange=populate;
  async function save(id,patch){
    const ok=await api('devices/'+id,'PATCH',{'Content-Type':'application/json'},JSON.stringify(patch));
    if(ok) await refresh();
    return ok;
  }
  $('editForm').onsubmit=async e=>{
    e.preventDefault();
    const id=$('editDevice').value;
    const details={alias:$('alias').value,site:$('editSite').value,group:$('editGroup').value};
    e.submitter.disabled=true;
    if(await save(id,{details})) $('edit').close();
    e.submitter.disabled=false;
  };

  function bindFavorite(root,d){
    root.querySelector('.fav').onclick=async e=>{
      e.stopPropagation();
      const button=e.currentTarget;
      button.disabled=true;
      await save(d.id,{favorite:!d.favorite});
      button.disabled=false;
    };
  }
  function select(id){
    selected=id;showDetails=true;render();
  }
  function action(d){
    if(canNotify(d)) return '<button class="action btn subtle connect" '+(busy()?'disabled':'')+' title="'+t('Notifier et demander une assistance')+'">'+t('Notifier')+icon('bell')+'</button>';
    if(!d.lockedAccess && d.available && !live(d) && d.control && !inactive(d))
      return '<button class="action btn subtle connect" '+(busy()?'disabled':'')+'><span class="long">'+(d.password?t('Code unique'):t('Se connecter'))+'</span><span class="tiny">'+(d.android?t('Ouvrir'):'Code')+'</span>'+icon('up')+'</button>';
    return '<button class="action view">'+(live(d)?t('Voir le statut'):t('Voir la fiche'))+'</button>';
  }
  function bindConnect(root,d){
    const button=root.querySelector('.connect');
    if(button) button.onclick=e=>{e.stopPropagation();closeMenu();if(mobile.matches) select(null);connect(d,button);};
  }
  async function history(d) {
    closeMenu();
    const n=++revision;
    const logs=await api('history'+(d?'?device='+encodeURIComponent(d.id):''));
    if(!logs || n!==revision) return;
    $('logTitle').textContent=d?t('Historique · ')+title(d):t('Historique du parc');
    $('entries').innerHTML=logs.map(entry=>{
      const duration=entry.ended?Math.max(1,Math.round((Date.parse(entry.ended)-Date.parse(entry.started))/1000))+' s':
        entry.active?t('En cours'):t('Fin inconnue');
      return '<div class="activity"><span><strong>'+esc(entry.name)+(entry.operator?' · '+esc(entry.operator):'')+'</strong><small>'+format(entry.started)+'</small></span>'+duration+'</div>';
    }).join('') || '<p class="empty">'+t('Aucune connexion enregistrée.')+'</p>';
    $('log').showModal();
  }
  $('history').onclick=()=>history();
  $('deploy').onclick=()=>{closeMenu();$('deployment').showModal();};

  function details(d){
    panel.hidden=!d || mobile.matches && !showDetails;
    if(!d){panel.replaceChildren();return;}
    const join=d.available && !inactive(d) && !live(d);
    const primary=join && d.control && !d.lockedAccess;
    const awaitingKey=d.android && d.control && d.state==='online' && !d.available && !live(d);
    const disabled=busy()?'disabled':'';
    const line=(k,v)=>'<div class="spread"><dt>'+k+'</dt><dd>'+v+'</dd></div>';
    const path=[$('org').textContent,d.site,d.group].filter(Boolean).map(esc).join(' <b>/</b> ');
    panel.innerHTML=`
      <div class="toprow"><h2 class="section">${t('Détail du poste')}</h2><div class="flex">${favorite(d)}
      <button id="dismiss" class="icoBtn" aria-label="${t('Fermer la fiche')}">${icon('close')}</button></div></div>
      ${d.android?'<div class="phoneIllustration">'+icon('phone')+'</div>':$('monitor').innerHTML}
      <h2>${esc(title(d))}</h2><div class="summary">${path}</div>${inactivity(d,true)}
      ${d.linked && !d.lockedAccess?'<div class="info">'+icon('shield')+t('Déverrouillage activé')+'</div>':''}
      ${primary?'<button class="btn primary wide connect" '+disabled+'>'+(d.password?t('Code unique'):t('Se connecter'))+' '+icon('up')+'</button>':''}
      ${primary?'<div class="info">'+icon('shield')+t('Accord local demandé')+'</div>':''}
      ${d.lockedAccess?'<div class="info">'+icon('shield')+(!d.linked?t('Déverrouillage indisponible sur ce poste.'):!d.owner?t('Accès réservé au propriétaire.'):d.lockAllowed?t('Identifiants Windows requis après connexion.'):t('Reconnectez-vous avec un second facteur depuis moins de cinq minutes pour activer cet accès.'))+'</div>':''}
      ${join && d.control && d.password && (!d.lockedAccess || d.lockAllowed)?'<button class="btn wide password" '+disabled+'>'+t('Mot de passe')+'</button>':''}
      ${canNotify(d)?'<button class="btn primary wide connect" '+disabled+'>'+icon('bell')+t('Notifier et demander une assistance')+'</button><div class="info">'+t('Le téléphone reste hors ligne tant qu’il ne répond pas à l’annuaire.')+'</div>':''}
      ${d.android && d.state==='offline' && !canNotify(d)?'<div class="info">'+t('Ouvrez WeRemote Assistance sur le téléphone pour le rendre disponible.')+'</div>':''}
      ${live(d)?'<button class="btn wide cancel">'+t('Arrêter la demande')+'</button>':''}
      <dl>${line(t('État'),badge(d))}${line(t('Nom du poste'),esc(d.name))}
      ${line(t('Version du client'),esc(d.clientVersion || t('Inconnue')))}
      ${d.targetVersion?line(t('Version disponible'),esc(d.targetVersion)):''}
      ${d.android?line(t('Type d’appareil'),'Android'):line(t('Client Windows'),t(clientLabels[d.clientStatus])+(d.clientRevision?' · '+esc(d.clientRevision.slice(0,8)):''))}
      ${line(t('Accès'),d.lockedAccess?t('Écran verrouillé'):d.password?t('Code ou mot de passe'):d.android && primary?t('Accord local demandé'):primary?t('Code unique'):live(d)?t('Demande en cours'):join?t('Accord uniquement'):awaitingKey?t('En attente du téléphone'):t('Indisponible'))}
      ${line(t('Dernière présence'),format(d.lastSeen))}
      ${line(t('Identifiant du poste'),'<code>'+esc(d.id)+'</code>')}</dl>
      <button class="side-button history">${icon('clock')}${t('Dernières interventions')} ${icon('right')}</button>
      ${d.state!=='revoked'?'<button class="side-button edit">'+icon('folder')+t('Modifier la fiche')+'</button>':''}
      ${join && !d.android && !d.lockedAccess?'<button class="side-button request" '+disabled+'>'+icon('shield')+t('Test d’accord')+'</button>':''}
      ${d.state==='revoked'?'<button class="side-button danger removeDevice">'+t('Supprimer définitivement')+'</button>':
        '<button class="side-button danger revoke">'+t('Révoquer le poste')+'</button>'}`;
    bindFavorite(panel,d);
    bindConnect(panel,d);
    $('dismiss').onclick=()=>select(null);
    const bind=(name,fn)=>{const el=panel.querySelector('.'+name);if(el) el.onclick=()=>fn(el);};
    bind('history',()=>history(d));
    bind('edit',()=>edit(d.id));
    bind('password',()=>password(d));
    bind('cancel',()=>cancel(d));
    bind('request',el=>{if(mobile.matches) select(null);request(d,el);});
    bind('removeDevice',async el=>{
      if(!confirm(t('Supprimer définitivement la fiche de ')+title(d)+' ('+d.id+')'+t(' dans ')+$('org').textContent+
          t(' ?')+'\n\n'+t('Son historique d’interventions sera également effacé. Cette action est irréversible.'))) return;
      el.disabled=true;
      if(await api('devices/'+d.id,'DELETE')) {
        select(null);
        await refresh();
      } else el.disabled=false;
    });
    bind('revoke',async()=>{
      if(!confirm(t('Révoquer définitivement ')+d.name+' ('+d.id+')'+t(' dans ')+$('org').textContent+t(' ?'))) return;
      if(await api('devices/'+d.id+'/revoke','POST')) await refresh();
    });
  }

  function render(rows=devices){
    devices=rows;
    const sites=values(rows,'site');
    if(!sites.includes(site)) site='';
    if(!values(rows,'group').includes(group)) group='';
    const hasExpired=rows.some(d=>d.state==='expired');
    if(filter==='expired' && !hasExpired) filter='all';
    const scopes={all:rows,favorites:rows.filter(d=>d.favorite),sessions:rows.filter(live)};
    const query=$('search').value.trim().toLocaleLowerCase(locale);
    const base=scopes[scope].filter(d=>(!site || d.site===site) && (!group || d.group===group)
      && (!client || d.clientStatus===client)
      && (!update || (update==='unknown' ? !d.clientVersion : d.updateStatus===update))
      && (!absent || longAbsent(d))
      && (!access || (d.available && d[access]))
      && [d.name,d.alias,d.site,d.group,d.id,d.clientVersion,d.android?'Android':'Windows'].join(' ').toLocaleLowerCase(locale).includes(query));
    const visible=base.filter(d=>filter==='all'||state(d)===filter).sort((a,b)=>direction*compare(title(a),title(b)));
    if(!visible.some(d=>d.id===selected) && selected!==null) selected=mobile.matches?null:visible[0]?.id;
    const current=visible.find(d=>d.id===selected);
    const signature=JSON.stringify([locale,rows,scope,filter,site,group,access,client,update,absent,query,direction,selected,showDetails,busy()]);
    if(signature===previous) return;
    previous=signature;
    $('organize').disabled=!rows.some(d=>d.state!=='revoked');
    document.querySelector('.letter').textContent=$('org').textContent[0]?.toUpperCase() || '';
    $('pageTitle').textContent={all:t('Tous les postes'),favorites:t('Favoris'),sessions:t('Sessions actives')}[scope];
    const count=rows.filter(d=>d.available && d.control && !live(d)).length;
    $('subtitle').textContent=count+(count===1?t(' poste disponible'):t(' postes disponibles'))+' · '+sites.length+' site'+(sites.length===1?'':'s');
    document.querySelectorAll('[data-scope]').forEach(button=>{
      button.classList.toggle('active',scope===button.dataset.scope && !site);
      button.querySelector('.count').textContent=scopes[button.dataset.scope].length;
    });
    $('sites').replaceChildren(...sites.map(name=>{
      const b=document.createElement('button');
      b.className='side-button'+(site===name?' active':'');
      b.innerHTML=icon('pin')+'<span class="truncate">'+esc(name)+'</span><span class="count">'+rows.filter(d=>d.site===name).length+'</span>';
      b.onclick=()=>{back();scope='all';resetFilters();site=name;closeMenu();render();};
      return b;
    }));
    if(!sites.length) $('sites').innerHTML='<small>'+t('Aucun site attribué')+'</small>';
    $('site').innerHTML='<option value="">'+t('Tous les sites')+'</option>'+options(sites);
    $('site').value=site;
    $('siteLabel').textContent=site||t('Tous les sites');
    $('filterLabel').textContent=group||access||client||update||absent?t('Filtres •'):t('Filtres');
    $('tabs').innerHTML=Object.entries(states).map(([k,label])=>{
      if(k==='expired' && !hasExpired) return '';
      const n=k==='all'?base.length:base.filter(d=>state(d)===k).length;
      return '<button data-state="'+k+'" aria-pressed="'+(k===filter)+'">'+t(label)+' <span class="tag">'+n+'</span></button>';
    }).join('');
    const body=document.querySelector('tbody');
    body.replaceChildren(...visible.map(d=>{
      const tr=document.createElement('tr');
      tr.className='row'+(d===current?' selected':'');
      tr.innerHTML=`<td>${favorite(d)}</td>
        <td><button class="machine"><span class="os">${icon(d.android?'phone':'win')}</span><span class="name"><strong>${esc(title(d))}</strong><small>${esc(d.alias?d.name:d.android?'Android':'Windows')}</small></span></button></td>
        <td class="place"><strong>${esc(d.site||t('Non attribué'))}</strong><small>${esc(d.group)}</small></td>
        <td class="stateCell">${badge(d)}${inactivity(d)}</td>
        <td class="versionCell">${versionCell(d)}</td><td class="last">${format(d.lastSeen)}</td><td>${action(d)}</td>`;
      tr.onclick=()=>select(d.id);
      bindFavorite(tr,d);
      bindConnect(tr,d);
      return tr;
    }));
    $('empty').hidden=!!visible.length;
    $('empty').textContent=rows.length?t('Aucun poste ne correspond aux filtres.'):t('Ajoutez un premier poste à cette organisation.');
    $('summary').textContent=visible.length+t(' poste')+(visible.length===1?'':'s')+t(' sur ')+rows.length;
    details(current);
  }
  return {
    render,prepareInvitation,
    returnToDevice(id){
      if(id) selected=id;
      showDetails=false;
      render();
      const row=document.querySelector('#fleet .selected');
      row?.querySelector('.machine')?.focus({preventScroll:true});
      row?.scrollIntoView({block:'nearest'});
    },
    hideMobile(){if(mobile.matches) select(null);},
    reset(){
      revision++;previous='';devices=[];showDetails=true;selected=undefined;direction=1;scope='all';resetFilters();closeMenu();
      for(const dialog of document.querySelectorAll('dialog[open]')) dialog.close();
      for(const id of ['entries','sites','editDevice','knownSites','knownGroups','site','group','tabs']) $(id).replaceChildren();
      $('editForm').reset();
      for(const id of ['logTitle','summary','subtitle','siteLabel','accessName','updated','expiry']) $(id).textContent='';
      $('availability').value='';
      $('inactiveFilter').checked=false;
      details(null);
    }
  };
}
