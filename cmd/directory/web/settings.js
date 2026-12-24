import {t,locale,setLabel} from './language.js';
import {icon} from './icons.js';
import {networkAccess} from './networks.js';
import {licensePanel} from './license.js';

const $=id=>document.getElementById(id);

export function settingsPage(account,refresh){
  const page=$('settingsPage'),tabs=[...$('settingsTabs').querySelectorAll('[role=tab]')];
  const networks=networkAccess(),licenses=licensePanel(refresh);
  const available=()=>tabs.filter(b=>!b.hidden);
  let current,last,teamEnabled=false,userLimitReached=false;
  function leave(){
    if(current===$('users')) account.clearTeam();
    if(current===$('networkAccess')) networks.reset();
    if(current===$('licenseButton')) licenses.close();
    if(current) $(current.getAttribute('aria-controls')).hidden=true;
    current=null;
  }
  function back(){
    if(page.hidden) return;
    leave();
    page.hidden=true;
    $('fleetHome').hidden=false;
    $('settings').classList.remove('active');
    setLabel($('sectionName'),'Parc informatique');
    document.body.classList.remove('settingsOpen');
  }
  function actions(){
    $('inviteUser').hidden=current!==$('users') || !teamEnabled;
    $('memberLimit').hidden=teamEnabled;
    $('userQuota').hidden=!userLimitReached;
    if(userLimitReached) $('inviteUser').disabled=true;
  }
  function open(tab){
    if(!tab || tab.hidden) return;
    document.body.classList.remove('menu');
    if(tab===current) return;
    leave();
    current=last=tab;
    page.hidden=false;
    $('fleetHome').hidden=true;
    $('settings').classList.add('active');
    document.body.classList.add('settingsOpen');
    setLabel($('sectionName'),'Administration');
    for(const button of tabs){
      button.setAttribute('aria-selected',String(button===tab));
      button.tabIndex=button===tab?0:-1;
    }
    $(tab.getAttribute('aria-controls')).hidden=false;
    actions();
    if(tab===$('users')) account.loadTeam();
    if(tab===$('networkAccess')) networks.load();
    if(tab===$('licenseButton')) refresh();
    tab.focus({preventScroll:true});
    window.scrollTo(0,0);
  }
  $('settings').onclick=()=>open(last && !last.hidden?last:available()[0]);
  for(const tab of tabs) tab.onclick=()=>open(tab);
  $('settingsTabs').onkeydown=e=>{
    const list=available(),index=list.indexOf(e.target);
    const next={ArrowLeft:(index-1+list.length)%list.length,ArrowRight:(index+1)%list.length,
      Home:0,End:list.length-1}[e.key];
    if(next===undefined) return;
    e.preventDefault();
    open(list[next]);
  };
  $('showSessions').onclick=()=>document.querySelector('[data-scope=sessions]').click();
  return {
    back,
    show(data){
      const user=data.account;
      teamEnabled=data.capacity?.status==='licensed';
      userLimitReached=teamEnabled && !!data.capacity.userLimit && data.capacity.users>=data.capacity.userLimit;
      networks.show(user);
      licenses.show(data.capacity,user,data.tenant);
      $('users').hidden=!user.owner;
      $('settings').hidden=!available().length;
      setLabel($('settingsIntro'),user.role==='technician'?'Consultez les limites de vos sessions.':'Gérez les accès et les licences de votre organisation.');
      if(current?.hidden) back();
      actions();
    },
    reset(){
      back();
      last=null;
      networks.reset();
      licenses.reset();
      $('settings').hidden=true;
      $('memberCount').textContent='';
    }
  };
}

// Server-supplied names, scopes and addresses are always text, including
// the two-letter avatar and the names of pending invitees.
export function memberTable(edit){
  let rows=[],recent=false,teamEnabled=false;
  const search=$('memberQuery'),filter=$('roleFilter');
  function label(tag,value,cls=''){
    const el=document.createElement(tag);
    el.className=cls;
    el.textContent=value;
    return el;
  }
  function entry(member,index){
    const row=label('div','','urow'),identity=label('div','','userIdentity');
    const name=member.name || member.email.split('@')[0];
    const initials=name.split(/[ ._-]+/).filter(Boolean).map(s=>s[0]).join('').slice(0,2).toUpperCase();
    const info=label('div','');
    info.append(label('strong',name));
    if(member.role==='owner') info.append(label('span',t('Vous'),'selfTag'));
    info.append(label('small',member.email));
    identity.append(label('span',initials,'portrait tone'+index%5),info);
    const role=label('span',t({owner:'Propriétaire',admin:'Administrateur',technician:'Technicien'}[member.role]),'userRole '+member.role);
    const scope=label('div',member.site||t('Tous les sites'),'userScope');
    if(member.site) scope.append(label('small',member.group||t('Tous les groupes')));
    const factor=label('span','—','mfa flex');
    if(member.factor){
      const email=member.factor==='email';
      factor.innerHTML=icon(email?'mail':'phone');
      factor.append(t(email?'E-mail':'Application'));
    }
    const blocked=!teamEnabled && member.role!=='owner';
    const status=label('span',t(blocked?'Accès suspendu':member.pending?'En attente':'Actif'),'status '+(blocked||member.pending?'s2':'s0'));
    const button=label('button','','icoBtn');
    button.innerHTML=icon('more');
    button.setAttribute('aria-label',t('Options de ')+member.email);
    button.disabled=member.role!=='owner' && !recent;
    button.onclick=()=>member.role==='owner'?$('account').click():edit(member);
    row.append(identity,role,scope,factor,status,button);
    return row;
  }
  function render(){
    const q=search.value.trim().toLocaleLowerCase(locale);
    const result=rows.filter(m=>(!filter.value || filter.value===m.role) &&
      (m.name+' '+m.email).toLocaleLowerCase(locale).includes(q));
    const pending=teamEnabled?result.filter(m=>m.pending).length:0;
    const n=teamEnabled?result.length-pending:result.filter(m=>m.role==='owner').length;
    $('members').replaceChildren(...result.map(entry));
    if(!result.length) $('members').append(label('p',t('Aucun utilisateur ne correspond à ces critères.'),'empty'));
    $('memberCount').textContent=teamEnabled?rows.length:1;
    $('memberSummary').textContent=n+t(n>1?' comptes actifs':' compte actif')+
      (pending?' · '+pending+t(pending>1?' invitations en attente':' invitation en attente'):'');
  }
  search.oninput=filter.onchange=render;
  window.addEventListener('weremote-language',()=>{if(rows.length) render();});
  return {
    show(list,user){
      rows=[{name:user.name,email:user.login,role:'owner',factor:user.factor},...list];
      recent=user.recent;
      render();
    },
    access(allowed,licensed){
      if(recent===allowed && teamEnabled===licensed) return;
      teamEnabled=licensed;
      recent=allowed;
      if(rows.length) render();
    },
    clear(){
      rows=[];
      search.value=filter.value='';
      $('members').replaceChildren();
      $('memberSummary').textContent=$('memberStatus').textContent='';
    }
  };
}
