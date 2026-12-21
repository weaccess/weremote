import {t} from './language.js';

const $=id=>document.getElementById(id);
async function submit(path,body={},flow=''){
  const res=await fetch('/api/auth/'+path,{method:'POST',redirect:'error',signal:AbortSignal.timeout(12000),
    headers:{'X-WeRemote':'1','Content-Type':'application/json','X-WeRemote-Flow':flow},
    body:JSON.stringify(body)});
  if(!res.ok) throw new Error(String(res.status));
  return res.status===204?null:res.json();
}
export function authentication(signedIn,refresh){
  let pending,account,qr,timeout;
  function message(text=''){
    const output=$('security').open?$('securityStatus'):$('loginError');
    output.textContent=t(text);
  }
  function stage(mode){
    for(const id of ['signin','signup','verify']){
      $(id).hidden=mode!==id;
      if(mode!==id) $(id).reset();
    }
    $('passkeyLogin').hidden=mode!=='signin';
    $('authTitle').textContent=t(mode==='signin'?'Connexion':mode==='signup'?'Créer un compte':'Double authentification');
    $('switchAuth').textContent=t(mode==='signin'?'Créer un compte':'Retour à la connexion');
    if(mode!=='verify'){
      pending=null;
      clearTimeout(timeout);
      $('otpSeed').textContent=$('enrolling').textContent='';
      $('otpQR').removeAttribute('src');
      if(qr) URL.revokeObjectURL(qr);
      qr=null;
    }
    $('joinMode').onchange();
    message();
  }
  $('switchAuth').onclick=()=>stage($('signin').hidden?'signin':'signup');
  $('joinMode').onchange=()=>{
    const join=$('joinMode').value==='join';
    $('newOrgLabel').hidden=$('newOrg').disabled=join;
    $('tokenLabel').hidden=$('adminInvite').disabled=!join;
    $('adminInvite').required=join;
  };
  function action(id,fn){
    const form=$(id).tagName==='FORM';
    $(id)[form?'onsubmit':'onclick']=async e=>{
      e.preventDefault();
      const button=form?$(id).querySelector('button'):$(id);
      button.disabled=true;message();
      try {await fn();}
      catch(err){
        if(id==='verify')stage('signup');
        if(id==='signin')$('loginCode').value='';
        message(err.message==='429'?'Trop de tentatives. Patientez une minute.':
          err.message==='409'?'Organisation ou identifiant indisponible.':
          id==='signin'?'Connexion refusée. Vérifiez vos informations et utilisez un nouveau code.':
          id==='signup'||id==='verify'?'Inscription refusée. Vérifiez le nom, l’invitation et le code. Recommencez la configuration.':
          id==='passkeyLogin'||id==='registerKey'?'Clé d’accès indisponible ou opération annulée.':
          'Action refusée. Reconnectez-vous avec un code temporaire.');
      }finally{button.disabled=false;}
    };
  }
  async function enter(){
    stage('signin');
    $('signin').reset();
    await signedIn();
  }
  action('signin',async()=>{
    const password=$('loginPassword').value;
    $('loginPassword').value='';
    await submit('login',{tenant:$('loginOrg').value,login:$('loginName').value,password,code:$('loginCode').value});
    await enter();
  });
  action('signup',async()=>{
    const login=$('newLogin').value;
    const join=$('joinMode').value==='join';
    const response=await submit('setup',{login,tenant:join?'':$('newOrg').value,invitation:join?$('adminInvite').value.trim():''});
    if($('signup').hidden)return;
    pending=response.flow;
    stage('verify');
    $('enrolling').textContent=response.data.tenant+' / '+login;
    $('otpSeed').textContent=response.data.secret;
    const png=Uint8Array.from(atob(response.data.qr),c=>c.charCodeAt(0));
    qr=URL.createObjectURL(new Blob([png],{type:'image/png'}));
    $('otpQR').src=qr;
    timeout=setTimeout(()=>{stage('signup');message('Configuration expirée. Recommencez.');},300000);
  });
  action('verify',async()=>{
    const password=$('newPassword').value;
    if(password!==$('repeatPassword').value || [...password].length<14 || new TextEncoder().encode(password).length>72){
      message('Vérifiez la longueur et la confirmation du mot de passe.');return;
    }
    await submit('signup',{password,code:$('confirmCode').value},pending);
    await enter();
  });
  async function passkey(register){
    const path=register?'register':'passkey';
    const {flow,data}=await submit(path+'/start');
    const publicKey=register?
      PublicKeyCredential.parseCreationOptionsFromJSON(data.publicKey):
      PublicKeyCredential.parseRequestOptionsFromJSON(data.publicKey);
    const credential=register?await navigator.credentials.create({publicKey}):await navigator.credentials.get({publicKey});
    await submit(path+'/finish',credential.toJSON(),flow);
  }
  action('passkeyLogin',async()=>{await passkey(false);await enter();});
  action('registerKey',async()=>{
    await passkey(true);await refresh();
    message('Clé d’accès ajoutée.');
  });
  action('removeKeys',async()=>{
    if(!confirm(t('Supprimer vos clés d’accès et fermer vos autres sessions ?')))return;
    await submit('remove');await refresh();message('Clés retirées.');
  });
  action('inviteAdmin',async()=>{
    const data=await submit('team/invite');
    if(!$('security').open)return;
    $('teamCode').textContent=data.code;
    $('inviteResult').hidden=false;
  });
  action('resetTeam',async()=>{
    if(!confirm(t('Déconnecter les autres administrateurs et annuler toutes les invitations ?')))return;
    await submit('team/reset');clearInvite();message('Autres sessions fermées et invitations annulées.');
  });
  function clearInvite(){
    $('teamCode').textContent='';
    $('inviteResult').hidden=true;
  }
  async function members(){
    const res=await fetch('/api/team',{headers:{'X-WeRemote':'1'},redirect:'error'});
    if(!res.ok)throw new Error();
    const names=await res.json();
    if(!$('security').open || !account?.owner)return;
    $('members').replaceChildren(...names.map(login=>{
      const row=document.createElement('div'),button=document.createElement('button');
      row.className='spread';
      button.textContent=t('Désactiver');
      button.disabled=!account.recent;
      button.onclick=async()=>{
        if(!confirm(t('Désactiver définitivement ce compte ?')+' '+login))return;
        try{await submit('team/disable',{login});clearInvite();await members();}
        catch{message('Action refusée. Reconnectez-vous avec un code temporaire.');}
      };
      row.append(login,button);
      return row;
    }));
  }
  action('account',async()=>{
    $('securityStatus').textContent='';
    $('security').showModal();
    if(account.owner)await members();
  });
  $('security').onclose=()=>{clearInvite();$('members').replaceChildren();};
  return {
    show(data,tenant){
      account=data;
      $('account').textContent=t('Mon compte');
      $('profileName').textContent=tenant+' / '+data.login;
      $('keyCount').textContent=data.passkeys;
      $('team').hidden=!data.owner;
      $('freshRequired').hidden=data.recent;
      for(const id of ['registerKey','removeKeys','inviteAdmin','resetTeam'])$(id).disabled=!data.recent;
      $('removeKeys').hidden=!data.passkeys;
      if(data.passkeys>=8)$('registerKey').disabled=true;
    },
    reset(){
      account=null;
      clearInvite();stage('signin');
      $('profileName').textContent='';
    }
  };
}
