import {t,locale,limitMessage} from './language.js';

const $=id=>document.getElementById(id);
const labels={
  default:'Limites du serveur',licensed:'Licence active',required:'Licence requise',
  expired:'Licence expirée',invalid:'Licence invalide'
};

export function licensePanel(refresh){
  const panel=$('licenseDialog'),form=$('licenseForm'),input=$('licenseToken');
  const result=$('licenseResult'),button=$('licenseSubmit');
  let saving=false;
  let generation=0;
  $('activateLicense').onclick=()=>{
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
    close(){panel.close();form.reset();},
    reset(){
      this.close();
      $('licenseButton').hidden=true;
      for(const id of ['licenseState','licenseTenant','licenseTotal','licenseMine','licenseExpires','licenseReason','licensePerUser','licenseRevision','totalRemaining','myRemaining']) $(id).textContent='';
    },
    show(usage,account,tenant){
      $('licenseButton').hidden=!usage;
      if(!usage) return;
      const total=usage.used+' / '+usage.limit;
      for(const [id,n,max] of [['total',usage.used,usage.limit],['my',usage.mine,usage.perUser]]){
        const free=Math.max(0,max-n);
        $(id+'Usage').max=Math.max(1,max);
        $(id+'Usage').value=n;
        $(id+'Remaining').textContent=free+t(free>1?' places disponibles':' place disponible');
      }
      $('licenseTotal').textContent=total;
      $('licenseMine').textContent=usage.mine+' / '+usage.perUser;
      const dates=usage.expires?new Date((usage.expires-1)*1000).toLocaleDateString(locale,{timeZone:'UTC',dateStyle:'long'}):'';
      $('licenseState').textContent=t(labels[usage.status]);
      $('licenseState').className='status '+(usage.status==='licensed'?'s0':usage.status==='default'?'s1':'s2');
      $('licenseTenant').textContent=tenant;
      $('licensePerUser').textContent=usage.perUser;
      $('licenseRevision').textContent=usage.revision?'v'+usage.revision:'—';
      $('licenseExpires').textContent=dates?dates+' UTC':'—';
      $('licenseReason').textContent=limitMessage(usage.reason);
      form.hidden=!usage.canImport;
      if(form.hidden) this.close();
      input.disabled=!account.recent;
      button.disabled=input.disabled || saving;
      $('licenseFresh').hidden=account.recent;
    }
  };
}
