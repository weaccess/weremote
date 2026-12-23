import {t,setLabel} from './language.js';
import {icon} from './icons.js';

const $=id=>document.getElementById(id);
const path='/api/console-networks';
const unavailable='Accès réseau indisponible. Rouvrez cette fenêtre.';
const fresh='Reconnectez-vous avec votre mot de passe et un code temporaire pour modifier ce réglage.';
export const denied='Ce réseau n’est pas autorisé par votre organisation. Reconnectez-vous depuis un réseau autorisé.';

export function networkAccess(){
  const panel=$('networks'),form=$('networkForm'),enabled=$('networkEnabled');
  const input=$('networkList'),add=$('addNetworkIP'),save=$('networkSave');
  let policy,revision=0,saving=false,draft=[];
  const notice=text=>setLabel($('networkStatus'),text);
  window.addEventListener('weremote-language',()=>{if(policy) render();});
  function render(){
    const editable=policy?.recent && !saving;
    enabled.disabled=!editable;
    $('networkRules').hidden=!enabled.checked;
    input.disabled=add.disabled=!enabled.checked || !editable;
    $('appendNetwork').disabled=add.disabled;
    const dirty=!!policy && (enabled.checked!==(policy.entries.length>0) ||
      enabled.checked && (input.value.trim()!=='' || draft.join('\n')!==policy.entries.join('\n')));
    $('resetNetwork').hidden=!dirty;
    $('networkAllowed').hidden=!policy || dirty;
    save.disabled=!editable || !dirty;
    $('networkCount').textContent=draft.length+' / 64';
    $('networkEntries').replaceChildren(...draft.map((entry,i)=>{
      const row=document.createElement('div'),code=document.createElement('code'),remove=document.createElement('button');
      row.className='spread attribute';
      code.textContent=entry;
      remove.className='icoBtn';
      remove.type='button';
      remove.setAttribute('aria-label',t('Supprimer')+' '+entry);
      remove.innerHTML=icon('bin');
      remove.disabled=!editable;
      remove.onclick=()=>{draft.splice(i,1);notice('');render();};
      row.append(code,remove);
      return row;
    }));
  }
  function clear(){
    revision++;
    policy=null;draft=[];
    form.reset();
    $('networkIP').textContent='';
    notice('');
    render();
  }
  function restore(){
    enabled.checked=policy.entries.length>0;
    draft=[...policy.entries];
    input.value='';
    notice(policy.recent?'':fresh);
    render();
  }
  $('resetNetwork').onclick=restore;
  enabled.onchange=()=>{notice('');render();if(enabled.checked)input.focus();};
  input.oninput=()=>{notice('');render();};
  const entries=()=>[...new Set([...draft,...input.value.split(/[\n,;]+/).map(s=>s.trim()).filter(Boolean)])];
  $('appendNetwork').onclick=()=>{
    if(!input.value.trim()) return input.focus();
    if(entries().length>64) return notice('Saisissez entre 1 et 64 adresses ou plages.');
    draft=entries();input.value='';notice('');render();input.focus();
  };
  add.onclick=()=>{
    if(!policy) return;
    if(!draft.includes(policy.ip)){
      if(draft.length>=64) return notice('Saisissez entre 1 et 64 adresses ou plages.');
      draft.push(policy.ip);
    }
    notice('');render();
  };
  async function load(){
    clear();
    const rev=revision;
    notice('Chargement…');
    try{
      const res=await fetch(path,{headers:{'X-WeRemote':'1'},redirect:'error',signal:AbortSignal.timeout(8000)});
      if(!res.ok)throw Error();
      const data=await res.json();
      if(revision!==rev || panel.hidden)return;
      policy=data;
      $('networkIP').textContent=policy.ip;
      restore();
    }catch{if(rev===revision)notice(unavailable);}
  };
  form.onsubmit=async event=>{
    event.preventDefault();
    if(!policy?.recent || saving)return;
    const rules=enabled.checked?entries():[];
    if(enabled.checked && (rules.length===0 || rules.length>64)){
      notice('Saisissez entre 1 et 64 adresses ou plages.');input.focus();return;
    }
    const rev=revision;
    const body=JSON.stringify({entries:rules,enabled:enabled.checked,version:policy.version});
    if(!confirm(t('Appliquer ces règles à toute l’organisation ? Les sessions connectées, y compris la vôtre, seront fermées et les navigateurs de confiance oubliés.')))return;
    saving=true;
    render();
    notice('Enregistrement…');
    try{
      const res=await fetch(path,{method:'PUT',body,headers:{'X-WeRemote':'1','Content-Type':'application/json'},
        redirect:'error',signal:AbortSignal.timeout(12000)});
      if(res.ok){
        const result=await res.json();
        if(result.changed)location.replace('/');
        else if(rev===revision)notice('Les règles sont déjà à jour.');
        return;
      }
      if(rev!==revision)return;
      if(res.status===422)notice('La liste exclut votre adresse actuelle. Ajoutez-la ou indiquez le réseau qui la contient.');
      else if(res.status===400)notice('Vérifiez les adresses, les bornes et les préfixes réseau. Une plage par ligne.');
      else if(res.status===409)notice('Ces règles ont changé. Rouvrez la fenêtre avant de réessayer.');
      else if(res.status===401 || res.status===403)notice(fresh);
      else notice(unavailable);
    }catch{if(rev===revision)notice(unavailable);}
    finally{saving=false;render();}
  };
  return {
    show(account){
      $('networkAccess').hidden=account.role!=='admin';
      if(!panel.hidden && policy?.recent && !account.recent){
        policy.recent=false;
        notice(fresh);
        render();
      }
    },
    load,reset:clear
  };
}
