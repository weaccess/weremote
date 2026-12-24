import {t,locale,limitMessage} from './language.js';

const $=id=>document.getElementById(id);
const labels={
  default:'Licence gratuite',licensed:'Licence active',required:'Licence requise',
  expired:'Licence expirée',invalid:'Licence invalide'
};

export function licensePanel(refresh){
  const panel=$('licenseDialog'),form=$('licenseForm'),input=$('licenseToken');
  const result=$('licenseResult'),button=$('licenseSubmit');
  const file=$('licenseFile'),add=$('activateLicense'),setup=$('licenseSetup');
  let saving=false,reading=false;
  let generation=0;
  function controls(){
    file.disabled=button.disabled=input.disabled || saving || reading;
    input.readOnly=saving || reading;
  }
  add.onclick=()=>{
    if(add.hidden) return;
    document.body.classList.remove('menu');
    panel.showModal();
    refresh();
  };
  panel.onclose=()=>{generation++;form.reset();result.textContent='';};
  input.oninput=()=>{file.value='';result.textContent='';};
  file.onchange=async()=>{
    const selected=file.files[0],request=generation;
    if(!selected || file.disabled) return;
    input.value=result.textContent='';
    reading=true;
    controls();
    try{
      if(selected.size>input.maxLength+2) throw Error();
      const token=(await selected.text()).trim();
      if(request!==generation || !panel.open || input.disabled) return;
      if(token.length>input.maxLength || !/^wr[12]\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(token)) throw Error();
      input.value=token;
      result.textContent=t('Fichier chargé. Vérifiez le jeton avant de confirmer.');
    }catch{
      if(request===generation){
        file.value='';
        result.textContent=t('Fichier invalide. Choisissez une licence .wrlicense.');
      }
    }finally{reading=false;controls();}
  };
  form.onsubmit=async e=>{
    e.preventDefault();
    if(button.disabled || form.hidden || !input.value.trim()) return;
    const request=generation;
    saving=true;
    controls();
    result.textContent='';
    try{
      const res=await fetch('/api/license',{
        method:'POST',redirect:'error',headers:{'X-WeRemote':'1','Content-Type':'application/json'},
        body:JSON.stringify({token:input.value.trim()}),signal:AbortSignal.timeout(8000)
      });
      if(request!==generation || !panel.open) return;
      if(res.ok) form.reset();
      const limit=res.headers.get('X-WeRemote-Limit');
      result.textContent=t(limit==='quota_users'?'Licence refusée. Le nombre d’utilisateurs dépasse le plafond proposé.':
        limit==='quota_devices'?'Licence refusée. Le nombre d’appareils dépasse le plafond proposé.':
        res.ok?'Licence activée.':res.status===409?'Utilisez une révision plus récente.':
        res.status===400?'Licence refusée. Vérifiez la signature, le domaine, l’organisation et la date.':
        [401,403].includes(res.status)?'Action refusée. Reconnectez-vous avec un code temporaire.':'Service indisponible.');
      await refresh();
    }catch{if(request===generation) result.textContent=t('Service indisponible.');}
    finally{saving=false;controls();}
  };
  return {
    close(){panel.close();form.reset();},
    reset(){
      this.close();
      $('licenseButton').hidden=add.hidden=setup.hidden=form.hidden=true;
      for(const id of ['licenseState','licenseTenant','licenseTotal','licenseMine','licenseExpires','licenseReason','licensePerUser','licenseRevision','userUsage','deviceUsage','totalRemaining','myRemaining']) $(id).textContent='';
    },
    show(usage,account,tenant){
      $('licenseButton').hidden=!usage;
      add.hidden=!usage || account.role!=='admin';
      setup.hidden=add.hidden || !!usage?.canImport;
      form.hidden=add.hidden || !usage?.canImport;
      if(add.hidden) this.close();
      if(!usage) return;
      $('freeLimits').hidden=usage.status!=='default';
      for(const key of ['user','device']){
        const admin=account.role==='admin';
        $(key+'UsageRow').hidden=!admin;
        $(key+'Usage').textContent=admin?usage[key+'s']+' / '+(usage[key+'Limit']||t('Sans limite')):'';
      }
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
      input.disabled=form.hidden || !account.recent;
      if(input.disabled) form.reset();
      controls();
      $('licenseFresh').hidden=account.recent;
    }
  };
}
