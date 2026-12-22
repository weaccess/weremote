import {t,locale,limitMessage} from './language.js';

const $=id=>document.getElementById(id);
const labels={
  default:'Limites du serveur',licensed:'Licence active',required:'Licence requise',
  expired:'Licence expirée',invalid:'Licence invalide'
};

export function licensePanel(refresh){
  const panel=$('licensePanel'),form=$('licenseForm'),input=$('licenseToken');
  const result=$('licenseResult'),button=$('licenseSubmit');
  let saving=false;
  let generation=0;
  $('licenseButton').onclick=()=>{
    document.body.classList.remove('menu');
    panel.showModal();
    refresh();
  };
  panel.onclose=()=>{generation++;form.reset();result.textContent='';};
  input.oninput=()=>{result.textContent='';};
  form.onsubmit=async e=>{
    e.preventDefault();
    if(saving || form.hidden || input.disabled || !input.value.trim()) return;
    const request=generation;
    saving=button.disabled=true;
    input.readOnly=true;
    result.textContent='';
    try{
      const res=await fetch('/api/license',{
        method:'POST',redirect:'error',headers:{'X-WeRemote':'1','Content-Type':'application/json'},
        body:JSON.stringify({token:input.value.trim()}),signal:AbortSignal.timeout(8000)
      });
      if(request!==generation || !panel.open) return;
      if(res.ok) form.reset();
      result.textContent=t(res.ok?'Licence activée.':res.status===409?'Utilisez une révision plus récente.':
        res.status===400?'Licence refusée. Vérifiez la signature, le domaine, l’organisation et la date.':
        [401,403].includes(res.status)?'Action refusée. Reconnectez-vous avec un code temporaire.':'Service indisponible.');
      await refresh();
    }catch{if(request===generation) result.textContent=t('Service indisponible.');}
    finally{saving=input.readOnly=false;button.disabled=input.disabled;}
  };
  return {
    reset(){panel.close();form.reset();$('licenseButton').hidden=true;},
    show(usage,account,tenant){
      $('licenseButton').hidden=!usage;
      if(!usage) return;
      const total=usage.used+' / '+usage.limit;
      $('sessionCount').textContent=total;
      $('licenseTotal').textContent=total;
      $('licenseMine').textContent=usage.mine+' / '+usage.perUser;
      const dates=usage.expires?new Date((usage.expires-1)*1000).toLocaleDateString(locale,{timeZone:'UTC',dateStyle:'long'}):'';
      $('licenseState').textContent=[tenant,t(labels[usage.status]),usage.revision?'v'+usage.revision:'',
        dates?t('Valable jusqu’au')+' '+dates+' UTC':''].filter(Boolean).join(' · ');
      $('licenseReason').textContent=limitMessage(usage.reason);
      form.hidden=!usage.canImport;
      if(form.hidden) form.reset();
      input.disabled=!account.recent;
      button.disabled=input.disabled || saving;
      $('licenseFresh').hidden=account.recent;
    }
  };
}
