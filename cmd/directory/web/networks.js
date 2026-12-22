import {t} from './language.js';

const $=id=>document.getElementById(id);
const path='/api/console-networks';
const unavailable='Accès réseau indisponible. Rouvrez cette fenêtre.';
const fresh='Reconnectez-vous avec votre mot de passe et un code temporaire pour modifier ce réglage.';
export const denied='Ce réseau n’est pas autorisé par votre organisation. Reconnectez-vous depuis un réseau autorisé.';

export function networkAccess(){
  const dialog=$('networks'),form=$('networkForm'),enabled=$('networkEnabled');
  const input=$('networkList'),add=$('addNetworkIP'),save=$('networkSave');
  let policy,revision=0,saving=false;
  const notice=text=>{$('networkStatus').textContent=t(text);};
  function render(){
    const editable=policy?.recent && !saving;
    enabled.disabled=!editable;
    $('networkRules').hidden=!enabled.checked;
    input.disabled=add.disabled=!enabled.checked || !editable;
    save.disabled=!editable;
  }
  function clear(){
    revision++;
    policy=null;
    form.reset();
    $('networkIP').textContent='';
    notice('');
    render();
  }
  dialog.onclose=clear;
  enabled.onchange=()=>{notice('');render();if(enabled.checked)input.focus();};
  input.oninput=()=>notice('');
  add.onclick=()=>{
    if(!policy)return;
    const entries=input.value.split('\n').map(s=>s.trim()).filter(Boolean);
    if(!entries.includes(policy.ip))entries.push(policy.ip);
    input.value=entries.join('\n');
    notice('');
    input.focus();
  };
  $('networkAccess').onclick=async()=>{
    document.body.classList.remove('menu');
    clear();
    const rev=revision;
    dialog.showModal();
    notice('Chargement…');
    try{
      const res=await fetch(path,{headers:{'X-WeRemote':'1'},redirect:'error',signal:AbortSignal.timeout(8000)});
      if(!res.ok)throw Error();
      const data=await res.json();
      if(revision!==rev || !dialog.open)return;
      policy=data;
      $('networkIP').textContent=policy.ip;
      enabled.checked=policy.entries.length>0;
      input.value=policy.entries.join('\n');
      notice(policy.recent?'':fresh);
      render();
    }catch{if(rev===revision)notice(unavailable);}
  };
  form.onsubmit=async event=>{
    event.preventDefault();
    if(!policy?.recent || saving)return;
    const entries=enabled.checked?input.value.split(/[\n,;]+/).map(s=>s.trim()).filter(Boolean):[];
    if(enabled.checked && (entries.length===0 || entries.length>64)){
      notice('Saisissez entre 1 et 64 adresses ou plages.');input.focus();return;
    }
    const rev=revision;
    const body=JSON.stringify({entries,enabled:enabled.checked,version:policy.version});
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
      if(dialog.open && policy?.recent && !account.recent){
        policy.recent=false;
        notice(fresh);
        render();
      }
    },
    reset(){dialog.close();clear();}
  };
}
