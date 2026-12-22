import {t,limitMessage} from './language.js';
import {openViewer} from './viewer.js';
import {androidAssistance} from './android.js';

const $=id=>document.getElementById(id);
const root='/assistance/support';
const create=$('visitCreate'),cancel=$('visitCancel'),challenge=$('visitChallenge');
const siteKey=challenge.dataset.sitekey;
let current,widget,token='',leaving=false;
const phone=androidAssistance(message=>{if(current?.phone) finish(message);});
const status=text=>{$('visitStatus').textContent=t(text);};
const headers=s=>({'X-WeRemote':'1','X-WeRemote-Request':s.id,'X-WeRemote-Viewer':s.ticket});
const link=$('customerURL'),copy=$('copyURL');
link.textContent=link.href;
let restoreCopy;
copy.onclick=async()=>{
  clearTimeout(restoreCopy);
  try{
    // Only the public URL is copied. The one-time code stays in this tab.
    await navigator.clipboard.writeText(link.href);
    copy.textContent=t('Lien copié');
  }catch{
    const range=document.createRange();
    range.selectNodeContents(link);
    const selection=getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    copy.textContent=t('Lien sélectionné');
  }
  restoreCopy=setTimeout(()=>{copy.textContent=t('Copier le lien');},2500);
};
document.documentElement.dataset.theme=matchMedia('(prefers-color-scheme: dark)').matches?'dark':'light';

function resetChallenge(){
  token='';
  create.disabled=!!siteKey;
  if(!siteKey || leaving) return;
  challenge.hidden=false;
  if(widget!==undefined) window.turnstile.reset(widget);
}
if(siteKey){
  const script=document.createElement('script');
  script.src='https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
  script.onload=()=>{
    widget=window.turnstile.render(challenge,{sitekey:siteKey,action:'assistance',size:'flexible',
      callback:value=>{token=value;if(!current) create.disabled=false;},
      'expired-callback':()=>{token='';create.disabled=true;},
      'error-callback':()=>{token='';create.disabled=true;status('Vérification indisponible.');}});
  };
  script.onerror=()=>status('Vérification indisponible.');
  document.head.append(script);
}
resetChallenge();

function clearDigits(){
  $('visitCode').textContent='';
  $('visitCode').hidden=true;
}
function release(s){
  fetch(root+'/state',{method:'DELETE',headers:headers(s),redirect:'error',keepalive:true}).catch(()=>{});
}
function finish(message){
  const s=current;
  if(!s) return;
  current=null;
  clearTimeout(s.timer);
  clearDigits();
  s.viewer?.close();
  if(s.phone && $('deployment').open) phone.close();
  release(s);
  $('consent').hidden=true;
  $('visitorHome').hidden=false;
  $('visitTitle').textContent=t('Code d’assistance');
  cancel.hidden=true;
  create.hidden=false;
  status(message);
  resetChallenge();
}

async function watch(s){
  if(current!==s) return;
  try {
    const res=await fetch(root+'/state',{headers:headers(s),redirect:'error',signal:AbortSignal.timeout(6000)});
    if(!res.ok) throw Error();
    const data=await res.json();
    if(current!==s) return;
    if(data.state==='offered'){
      if(Date.now()>=s.expires) return finish('Code expiré. Créez un nouveau code.');
    } else {
      clearDigits();
      $('visitTitle').textContent=data.platform==='android'?'Android':'Windows';
      status('En attente de confirmation locale');
      if(data.platform==='android' && !s.phone){
        s.phone=true;
        phone.connectGuest(s,()=>{});
      }
      if(data.platform==='windows' && data.state==='active' && !s.viewer){
        $('visitorHome').hidden=true;
        $('consent').hidden=false;
        s.viewer=openViewer(s,()=>finish('Assistance terminée.'));
      }
    }
    if(current===s) s.timer=setTimeout(()=>watch(s),s.viewer || s.phone?2000:900);
  } catch {
    if(current===s) finish('Assistance terminée ou demande expirée.');
  }
}
create.onclick=async()=>{
  if(current || create.disabled || leaving) return;
  create.disabled=true;
  const start=Date.now();
  status('Création de l’invitation…');
  try{
    const res=await fetch(root,{method:'POST',headers:{'X-WeRemote':'1','X-WeRemote-Challenge':token},
      redirect:'error',signal:AbortSignal.timeout(10000)});
    if(!res.ok){
      status(limitMessage(res.headers.get('X-WeRemote-Limit')) || (res.status===429?'Trop de tentatives. Patientez une minute.':res.status===403?'Vérification indisponible.':'Service indisponible.'));
      return resetChallenge();
    }
    const {id,ticket,code}=await res.json();
    if(!/^[a-f0-9]{32}$/.test(id) || !/^[a-f0-9]{64}$/.test(ticket) || !/^[0-9]{8}$/.test(code)) throw Error();
    const session={id,ticket,guest:true,anonymous:true,quality:'auto',expires:start+300000};
    if(leaving) return release(session);
    current=session;
    token='';
    create.hidden=challenge.hidden=true;
    cancel.hidden=false;
    $('visitTitle').textContent=t('Code à communiquer');
    $('visitCode').textContent=code.slice(0,4)+' '+code.slice(4);
    $('visitCode').hidden=false;
    status('Dictez ces huit chiffres et gardez cet onglet ouvert. Le code expire dans cinq minutes.');
    watch(session);
  } catch {
    status('Service indisponible.');
    resetChallenge();
  }
};
cancel.onclick=()=>finish('Demande annulée');
window.addEventListener('pagehide',()=>{
  leaving=true;
  finish('Assistance terminée.');
});
window.addEventListener('pageshow',event=>{if(event.persisted){leaving=false;resetChallenge();}});
