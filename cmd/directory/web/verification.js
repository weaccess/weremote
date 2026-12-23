// The challenge runs in its own document without a sign-in or MFA form.
import {t} from './language.js';
for(const id of ['heading','detail','back']){
  const node=document.getElementById(id);
  node.textContent=t(node.textContent);
}
function unavailable(){
  document.getElementById('detail').textContent=t('Vérification indisponible.');
}
try{
  const res=await fetch('/api/options',{headers:{'X-WeRemote':'1'},redirect:'error'});
  const {siteKey}=await res.json();
  if(!res.ok || !siteKey) throw new Error();
  const script=document.createElement('script');
  script.src='https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
  script.onload=()=>window.turnstile.render('#check',{
    sitekey:siteKey, action:'login','error-callback':unavailable,
    callback:token=>{
      sessionStorage.setItem('wr-login-check',token);
      location.replace('/');
    }
  });
  script.onerror=unavailable;
  document.head.append(script);
}catch{unavailable();}
