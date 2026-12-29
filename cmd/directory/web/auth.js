import {t,locale,setLabel} from './language.js';
import {denied} from './networks.js';
import {memberTable} from './settings.js';

const $=id=>document.getElementById(id);
async function submit(path,body={},flow=''){
  const res=await fetch('/api/auth/'+path,{method:'POST',redirect:'error',signal:AbortSignal.timeout(14000),
    headers:{'X-WeRemote':'1','Content-Type':'application/json','X-WeRemote-Flow':flow},
    body:JSON.stringify({...body,language:document.documentElement.lang})});
  if(path==='login' && res.headers.get('X-WeRemote-Challenge')==='login'){
    location.replace('/verification');
    throw new Error('challenge');
  }
  if(res.headers.get('X-WeRemote-Limit')==='quota_users') throw new Error('quota_users');
  if(res.headers.get('X-WeRemote-Denied')==='license'||res.headers.get('X-WeRemote-Limit')==='quota_members') throw new Error('license');
  if(!res.ok) throw new Error(res.headers.get('X-WeRemote-Denied')==='network'?'network':String(res.status));
  return res.status===204?null:res.json();
}
const titles={
  forgotForm:'Mot de passe oublié ?',resetPasswordForm:'Nouveau mot de passe',recoverySent:'Consultez votre messagerie',
  signin:'Connexion',signup:'Créer un compte',factorForm:'Double authentification',verify:'Activer mon compte',
  checkMail:'Consultez votre messagerie',migrate:'Migrer mon compte',confirmMigration:'Confirmer mon adresse',bootstrap:'Reprendre mon organisation'
};
const fresh='Action refusée. Reconnectez-vous avec un code temporaire.';
const invalid='Connexion refusée. Vérifiez vos informations et utilisez un nouveau code.';
const linkError='Lien invalide, expiré ou déjà utilisé. Rouvrez le dernier lien reçu ou demandez un nouvel envoi.';
export function authentication(signedIn,refresh,devices,logout){
  const table=memberTable(edit);
  let teamVersion=0;
  let pending,account,qr,timeout,options={},editing='',captcha='',version=0;
  const signupPage=location.search==='?signup=1';
  window.addEventListener('hashchange',()=>{if(location.hash.startsWith('#activate=')||location.hash.startsWith('#reset=')||['#migration','#reprise-pilote'].includes(location.hash))location.reload();});
  const fragment=location.hash;
  if(fragment)history.replaceState(null,'',location.pathname);
  function message(text=''){
    let output=$('loginError');
    if($('team').open) output=$('teamStatus');
    else if($('security').open) output=$('securityStatus');
    else if(!$('teamPanel').hidden) {
      const org=$('orgInvitation');
      output=org.open && !org.hidden ? $('orgInviteStatus') : $('memberStatus');
    }
    setLabel(output,text);
  }
  function stage(mode){
    $('closureDone').hidden=true;
    version++;
    clearTimeout(timeout);
    pending=null;
    $('otpSeed').textContent=$('enrolling').textContent=$('migrationTarget').textContent='';
    $('otpQR').removeAttribute('src');
    if(qr) URL.revokeObjectURL(qr);
    qr=null;
    for(const id of Object.keys(titles)){
      $(id).hidden=mode!==id;
      if(mode!==id) $(id).reset?.();
    }
    $('emailCode').hidden=true;
    $('passkeyLogin').hidden=mode!=='signin';
    $('forgotLink').hidden=mode!=='signin'||!options.mail;
    setLabel($('authTitle'),titles[mode]);
    setLabel($('switchAuth'),mode==='signin'?'Créer un compte':'Retour à la connexion');
    $('switchAuth').hidden=mode==='signin' && !options.signup;
    message();
  }
  $('switchAuth').onclick=()=>{
    if(signupPage){location.replace('/');return;}
    if(!$('signin').hidden && options.siteKey){location.assign('/?signup=1');return;}
    stage($('signin').hidden?'signin':'signup');
  };
  function action(id,fn){
    const form=$(id).tagName==='FORM';
    $(id)[form?'onsubmit':'onclick']=async e=>{
      e.preventDefault();
      const button=form?$(id).querySelector('button'):$(id);
      button.disabled=true;message();
      try {await fn();}
      catch(err){
        if(err.message==='challenge')return;
        if(['resetPasswordForm','verify','factorForm','emailCode','confirmMigration'].includes(id))stage('signin');
        if(id==='signup' && window.turnstile)window.turnstile.reset();
        if(err.message==='quota_users'){
          message(id==='inviteForm'?'Limite d’utilisateurs atteinte. Désactivez un compte inutilisé ou augmentez le plafond de la licence.':
            'Limite d’utilisateurs atteinte. Contactez le propriétaire de votre organisation.');
          return;
        }
        message(err.message==='license'?'Licence nécessaire pour ce compte. Contactez le propriétaire de votre organisation.':err.message==='network'?denied:err.message==='429'?'Trop de tentatives. Réessayez plus tard.':
          err.message==='422'?'Les adresses e-mail jetables ne sont pas acceptées. Utilisez une adresse durable.':
          err.message==='503'?'Service indisponible. Demandez à l’exploitant de vérifier l’envoi des e-mails.':
          id==='signin'||id==='factorForm'||id==='emailCode'||id==='migrate'?invalid:
          id==='resetPasswordForm'||id==='verify'||id==='confirmMigration'?linkError:
          id==='signup'||id==='bootstrap'?'Inscription refusée. Vérifiez les informations saisies.':
          id==='passkeyLogin'||id==='registerKey'?'Clé d’accès indisponible ou opération annulée.':
          ['orgInviteForm','inviteForm'].includes(id)&&err.message==='409'?'Cette invitation ne peut pas être envoyée.':fresh);
      }finally{button.disabled=id==='toggleFallback'?!account?.canSetEmailFallback:['orgInviteForm','inviteForm'].includes(id) && !account?.recent;}
    };
  }
  async function enter(){
    stage('signin');$('signin').reset();
    await signedIn();
  }
  $('forgotLink').onclick=()=>{
    const email=$('loginName').value;
    stage('forgotForm');$('resetEmail').value=email;$('resetEmail').focus();
  };
  action('forgotForm',async()=>{
    const v=version;
    await submit('forgot',{email:$('resetEmail').value});
    if(v===version)stage('recoverySent');
  });
  action('resetPasswordForm',async()=>{
    const password=$('resetPassword').value;
    if(password!==$('resetConfirm').value||[...password].length<14||!password.trim()||new TextEncoder().encode(password).length>72){
      message('Vérifiez la longueur et la confirmation du mot de passe.');return;
    }
    await submit('reset',{token:pending,password});
    stage('signin');message('Mot de passe modifié. Reconnectez-vous avec votre second facteur.');
  });
  action('signin',async()=>{
    const v=version,password=$('loginPassword').value;
    $('loginPassword').value='';
    let proof='';
    try{
      proof=sessionStorage.getItem('wr-login-check')||'';
      sessionStorage.removeItem('wr-login-check');
    }catch{}
    const res=await submit('login',{captcha:proof,email:$('loginName').value,password,force:$('forceMFA').checked,factor:$('useBackup').checked?'backup':''});
    if(!res)return enter();
    if(v!==version)return;
    showFactor(res);
  });
  function showFactor(res){
    stage('factorForm');
    pending=res.flow;
    const backup=res.data.factor==='backup', fallback=res.data.factor==='email_fallback';
    $('emailCode').hidden=!res.data.emailFallback;
    $('trustLabel').hidden=backup||fallback||!options.trust;
    $('trustBrowser').checked=false;
    $('loginCode').value='';
    setLabel($('factorLabel'),backup?'Code de secours':'Code à six chiffres');
    const field=$('loginCode');
    field.inputMode=backup?'text':'numeric';field.maxLength=backup?40:6;
    field.pattern=backup?'[A-Za-z2-7\\-]{26,40}':'[0-9]{6}';
    field.placeholder=backup?'XXXXX-XXXXX-XXXXX-XXXXX-XXXXXX':'000 000';
    field.spellcheck=false;
    setLabel($('factorText'),backup?'Saisissez un code de secours inutilisé.':fallback||res.data.factor==='email'?'Saisissez le code envoyé par e-mail. Il expire dans 5 minutes.':'Saisissez le code de votre application d’authentification.');
    $('loginCode').focus();
    timeout=setTimeout(()=>{stage('signin');message(invalid);},300000);
  }
  action('emailCode',async()=>{
    const v=version,verify=$('factorForm').querySelector('button');
    verify.disabled=true;
    try{
      const res=await submit('factor/email',{},pending);
      if(v===version)showFactor(res);
    }catch(error){
      if(v===version)throw error;
    }finally{verify.disabled=false;}
  });
  action('factorForm',async()=>{
    $('emailCode').disabled=true;
    try{
      await submit('factor',{code:$('loginCode').value,trust:$('trustBrowser').checked},pending);
      await enter();
    }finally{$('emailCode').disabled=false;}
  });
  action('signup',async()=>{
    await submit('request',{email:$('newLogin').value,tenant:$('newOrg').value,captcha});
    $('signupHelp').hidden=false;
    stage('checkMail');
  });
  action('migrate',async()=>{
    await submit('migrate',{email:$('oldEmail').value,tenant:$('oldOrg').value,login:$('oldLogin').value,password:$('oldPassword').value,code:$('oldCode').value});
    $('signupHelp').hidden=true;
    stage('checkMail');
  });
  action('bootstrap',async()=>{
    await submit('bootstrap',{email:$('pilotEmail').value,token:$('pilotKey').value.trim()});
    $('signupHelp').hidden=true;
    stage('checkMail');
  });
  action('confirmMigration',async()=>{
    await submit('confirm',{token:pending});
    stage('signin');message('Adresse confirmée. Connectez-vous avec votre e-mail.');
  });
  $('factorChoice').onchange=()=>{
    const mail=$('factorChoice').value==='email';
    $('totpChoice').hidden=$('confirmCode').disabled=mail;
    $('emailChoice').hidden=!mail;
  };
  async function activate(token){
    const response=await submit('setup',{token});
    if(response.purpose==='migrate'){
      stage('confirmMigration');pending=token;
      $('migrationTarget').textContent=response.tenant+' / '+response.email;
      return;
    }
    stage('verify');
    pending=response.flow;
    $('factorChoice').onchange();
    $('enrolling').textContent=response.data.tenant+' / '+response.data.email;
    $('otpSeed').textContent=response.data.secret;
    const png=Uint8Array.from(atob(response.data.qr),c=>c.charCodeAt(0));
    qr=URL.createObjectURL(new Blob([png],{type:'image/png'}));
    $('otpQR').src=qr;
    const timedOut=response.data.purpose==='invite'
      ?'Le formulaire a expiré. Rouvrez votre invitation par e-mail pour poursuivre la création du compte.'
      :linkError;
    timeout=setTimeout(()=>{stage('signin');message(timedOut);},300000);
  }
  action('verify',async()=>{
    const password=$('newPassword').value;
    if(password!==$('repeatPassword').value || [...password].length<14 || new TextEncoder().encode(password).length>72){
      message('Vérifiez la longueur et la confirmation du mot de passe.');return;
    }
    await submit('signup',{name:$('fullName').value.trim(),password,code:$('confirmCode').value,factor:$('factorChoice').value},pending);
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
  action('toggleFallback',async()=>{
    if(!account?.canSetEmailFallback)return;
    const enable=!account.emailFallback;
    if(!enable && !confirm(t('Désactiver ce secours et fermer les sessions ouvertes avec ce mode ?')))return;
    await submit('email-fallback/'+(enable?'enable':'disable'));
    await refresh();
    message(enable?'Secours par e-mail activé.':'Secours par e-mail désactivé.');
  });
  action('forget',async()=>{
    await submit('forget');
    message('Navigateurs de confiance oubliés.');
  });
  action('resetTeam',async()=>{
    if(!confirm(t('Déconnecter les autres administrateurs et annuler toutes les invitations ?')))return;
    await submit('team/reset');await refresh();message('Autres sessions fermées et invitations annulées.');
  });
  $('inviteRole').onchange=()=>{
    const admin=$('inviteRole').value==='admin';
    $('scope').hidden=$('scopeSite').disabled=$('scopeGroup').disabled=admin;
    $('adminHint').hidden=!admin;
  };
  function edit(member){
    if(!account?.owner || !account.recent || $('teamPanel').hidden) return;
    const names=(id,key)=>$(id).replaceChildren(...Array.from(new Set(devices().map(d=>d[key]).filter(Boolean)),value=>new Option(value,value)));
    names('knownSites','site');names('knownGroups','group');
    $('inviteForm').reset();
    $('inviteForm').hidden=!!member?.pending;
    $('pendingEmail').hidden=!member?.pending;
    $('pendingEmail').textContent=member?.pending?member.email:'';
    $('memberTitle').textContent=t(!member?'Inviter un utilisateur':member.pending?'Invitation en attente':'Modifier les droits');
    $('teamStatus').textContent='';
    $('removeMember').hidden=!member;
    $('removeMember').textContent=t(member?.pending?'Annuler l’invitation':'Désactiver');
    $('removeMember').onclick=()=>remove(member);
    editing=member?.id||'';
    $('inviteEmail').disabled=!!editing;
    $('stopEdit').hidden=!editing;
    if(member){
      $('inviteEmail').value=member.email;
      $('inviteRole').value=member.role;
      $('scopeSite').value=member.site;
      $('scopeGroup').value=member.group;
    }
    $('inviteAdmin').textContent=t(editing?'Enregistrer les droits':'Envoyer l’invitation');
    $('inviteRole').onchange();
    $('team').showModal();
  }
  $('inviteUser').onclick=()=>edit();
  $('stopEdit').onclick=()=>$('team').close();
  let saving=false;
  async function remove(member){
    if(!account?.recent || saving || !member) return;
    if(!confirm(t(member.pending?'Annuler cette invitation ?':'Désactiver définitivement ce compte ?')+' '+member.email))return;
    const n=teamVersion;
    try{
      saving=true;
      if(member.pending) await submit('team/cancel',{email:member.email});
      else await submit('team/disable',{id:member.id});
      if(n!==teamVersion) return;
      $('team').close();
      await Promise.all([members(),refresh()]);
    }catch{if(n===teamVersion) message(fresh);}
    finally{saving=false;}
  }
  action('orgInviteForm',async()=>{
    if(!account?.canInviteOrg || !account.recent) return;
    const n=teamVersion;
    await submit('team/organization',{tenant:$('inviteOrgSlug').value,email:$('inviteOrgEmail').value});
    if(n===teamVersion) {
      $('orgInviteForm').reset();
      setLabel($('orgInviteStatus'),'Invitation envoyée. Le lien est valable 30 minutes.');
    }
  });
  action('inviteForm',async()=>{
    const role=$('inviteRole').value,update=!!editing;
    const body={role,site:role==='admin'?'':$('scopeSite').value.trim(),group:role==='admin'?'':$('scopeGroup').value.trim()};
    if(saving || !account?.recent || $('inviteForm').hidden) return;
    const n=teamVersion;
    try {
      saving=true;
      if(update)await submit('team/access',{...body,id:editing});
      else await submit('team/invite',{...body,email:$('inviteEmail').value});
      if(n!==teamVersion) return;
      $('team').close();
      await members();
      if(n===teamVersion) setLabel($('memberStatus'),update?'Droits modifiés. Les sessions du membre ont été fermées.':'Invitation envoyée. Le lien à usage unique n’expire pas. Vous pouvez annuler l’invitation à tout moment.');
    } finally {saving=false;}
  });
  async function members(){
    const n=teamVersion;
    const res=await fetch('/api/team',{headers:{'X-WeRemote':'1'},redirect:'error',signal:AbortSignal.timeout(8000)});
    if(!res.ok)throw new Error();
    const rows=await res.json();
    if(n===teamVersion && !$('teamPanel').hidden && account?.owner) table.show(rows,account);
  }
  function clearTeam(){
    teamVersion++;
    $('orgInviteForm').reset();
    $('orgInvitation').open=false;
    $('orgInviteStatus').textContent='';
    $('team').close();
    table.clear();
  }
  async function loadTeam(){
    const n=++teamVersion;
    setLabel($('memberStatus'),'Chargement…');
    try{
      await members();
      if(n===teamVersion) setLabel($('memberStatus'),account.recent?'':fresh);
    }catch{if(n===teamVersion) setLabel($('memberStatus'),'Service indisponible.');}
  }
  const eventLabels={
    license_activated:'Licence activée',license_rejected:'Licence refusée',
    network_updated:'Règles d’accès réseau modifiées',network_disabled:'Filtre réseau de l’organisation désactivé',
    network_denied:'Accès refusé par le filtre réseau',
    device_deleted:'Fiche révoquée supprimée',apk_download:'Téléchargement de l’APK par QR code',
    phone_invite:'Invitation Android à l’inscription',phone_registered:'Téléphone Android inscrit',
    android_notify:'Notification Android transmise',android_invite:'Invitation Android créée',android_view:'Partage Android en lecture seule',
    android_guide:'Guidage visuel Android',android_touch:'Assistance Android avec gestes',android_end:'Assistance Android terminée',
    email_fallback_enabled:'Secours par e-mail activé.',email_fallback_disabled:'Secours par e-mail désactivé.',
    email_fallback_sent:'Code de secours envoyé par e-mail',signin_email_fallback:'Connexion de secours par e-mail',
    signin_totp:'Connexion par application',signin_email:'Connexion par e-mail',signin_backup:'Connexion par code de secours',
    signin_trusted:'Connexion depuis un navigateur de confiance',signin_passkey:'Connexion par clé d’accès',
    signin_failed:'Connexion refusée',mfa_failed:'Second facteur refusé',backup_failed:'Code de secours refusé',
    backup_generated:'Codes de secours renouvelés',logout:'Déconnexion',activated:'Compte activé',
    reset_requested:'Lien de réinitialisation envoyé',reset_mail_failed:'Échec de l’envoi du lien',password_reset:'Mot de passe modifié',
    organization_invite:'Invitation à créer une organisation',team_invite:'Invitation envoyée',invite_failed:'Invitation refusée',team_access:'Droits modifiés',team_disable:'Compte désactivé',
    team_cancel:'Invitation annulée',team_reset:'Sessions et invitations révoquées',passkey_added:'Clé d’accès ajoutée.',passkeys_removed:'Clés retirées.'
  };
  function hideSecrets(){
    $('backupList').textContent='';
    $('eventList').replaceChildren();
    $('backupPanel').hidden=$('eventPanel').hidden=true;
  }
  $('security').addEventListener('close',hideSecrets);
  window.addEventListener('pagehide',hideSecrets);
  action('generateBackup',async()=>{
    if(!confirm(t('Générer de nouveaux codes ? Les codes précédents ne fonctionneront plus.')))return;
    hideSecrets();
    const codes=await submit('backup');
    if(!$('security').open)return;
    $('backupList').textContent=codes.join('\n');
    $('backupPanel').hidden=false;
    $('saveBackup').scrollIntoView({block:'nearest'});
  });
  $('saveBackup').onclick=()=>{
    const link=document.createElement('a');
    link.download='WeRemote-codes.txt';
    link.href=URL.createObjectURL(new Blob([$('backupList').textContent],{type:'text/plain'}));
    link.click();setTimeout(()=>URL.revokeObjectURL(link.href),3000);
  };
  action('showEvents',async()=>{
    if(!$('eventPanel').hidden){$('eventPanel').hidden=true;return;}
    const res=await fetch('/api/security',{headers:{'X-WeRemote':'1'},redirect:'error'});
    if(!res.ok)throw new Error();
    const rows=await res.json();
    if(!$('security').open||!account)return;
    $('eventScope').textContent=t(account.owner?'Organisation · 50 derniers événements sur 30 jours':'Mon compte · 50 derniers événements sur 30 jours');
    $('eventList').replaceChildren(...rows.map(item=>{
      const li=document.createElement('li'),detail=document.createElement('small');
      detail.textContent=[new Date(item.at).toLocaleString(locale),item.account,item.ip].filter(Boolean).join(' · ');
      li.append(t(eventLabels[item.event]||item.event),detail);return li;
    }));
    $('eventPanel').hidden=false;
    $('eventPanel').scrollIntoView({block:'nearest'});
  });
  action('account',async()=>{
    $('securityStatus').textContent='';
    $('security').showModal();
  });
  const closure=$('closure');
  let org='',closeFlow='',closureVersion=0,closing=false;
  function resetClosure(){
    closureVersion++;
    closeFlow='';
    closing=false;
    $('closureStart').reset();
    $('closureFinish').reset();
    $('closureStart').hidden=false;
    $('closureFinish').hidden=true;
    $('closureStart').querySelector('button').disabled=false;
    $('deleteOrganization').disabled=true;
    for(const button of closure.querySelectorAll('[data-close]')) button.disabled=false;
    $('closureError').textContent=$('closureName').textContent='';
  }
  $('openClosure').onclick=()=>{
    if(!account?.owner || !org)return;
    $('security').close();
    resetClosure();
    $('closureName').textContent=org;
    closure.showModal();
    $('closurePassword').focus();
  };
  closure.onclose=()=>{if(!closure.open)resetClosure();};
  closure.oncancel=e=>{if(closing)e.preventDefault();};
  function closureFailure(err,finish){
    resetClosure();
    $('closureName').textContent=org;
    setLabel($('closureError'),err.message==='429'?'Trop de tentatives. Réessayez plus tard.':
      !finish && err.message==='503'?'Service indisponible. Demandez à l’exploitant de vérifier l’envoi des e-mails.':
      !['400','401','403'].includes(err.message)?'Impossible de confirmer le résultat. Vérifiez votre connexion avant de réessayer.':
      finish?'Confirmation refusée ou expirée. Recommencez avec un nouveau code.':'Vérification refusée. Vérifiez votre mot de passe ou reconnectez-vous.');
    $('closurePassword').focus();
  }
  $('closureStart').onsubmit=async e=>{
    e.preventDefault();
    const version=closureVersion,button=e.currentTarget.querySelector('button');
    if(button.disabled || !account?.owner)return;
    button.disabled=true;
    $('closureError').textContent='';
    const password=$('closurePassword').value;
    $('closurePassword').value='';
    try{
      const result=await submit('closure/start',{tenant:org,password});
      if(!closure.open || closureVersion!==version || result.data.tenant!==org)return;
      closeFlow=result.flow;
      $('closureStart').hidden=true;
      $('closureFinish').hidden=false;
      setLabel($('closureHint'),result.data.factor==='email'?'Utilisez le code de suppression reçu par e-mail. Il expire dans cinq minutes.':
        'Utilisez un nouveau code de votre application d’authentification. Un code déjà utilisé sera refusé.');
      $('closureConfirm').focus();
    }catch(err){
      if(closure.open && closureVersion===version)closureFailure(err,false);
    }
  };
  function canDelete(){
    return !closing && account?.owner && closeFlow && $('closureConfirm').value===org && /^[0-9]{6}$/.test($('closureCode').value);
  }
  $('closureFinish').oninput=()=>{$('deleteOrganization').disabled=!canDelete();};
  $('closureFinish').onsubmit=async e=>{
    e.preventDefault();
    if(!canDelete())return;
    const version=closureVersion;
    closing=true;
    for(const button of closure.querySelectorAll('button'))button.disabled=true;
    const code=$('closureCode').value;
    $('closureCode').value='';
    try{
      await submit('closure/finish',{tenant:$('closureConfirm').value,code},closeFlow);
      if(closureVersion!==version)return;
      logout();
      $('closureDone').hidden=false;
    }catch(err){
      if(closure.open && closureVersion===version)closureFailure(err,true);
    }
  };
  $('team').onclose=()=>{
    if($('team').open) return;
    $('inviteForm').reset();
    $('pendingEmail').textContent=$('teamStatus').textContent='';
    $('removeMember').onclick=null;
    editing='';
  };
  async function start(){
    $('switchAuth').hidden=true;
    try{
      const res=await fetch('/api/options',{headers:{'X-WeRemote':'1'},redirect:'error'});
      if(!res.ok)throw new Error();
      options=await res.json();
      $('forget').hidden=$('trustLabel').hidden=$('forceLabel').hidden=!options.trust;
      if(fragment.startsWith('#reset=')){
        if(!/^#reset=[a-f0-9]{64}$/.test(fragment))throw new Error();
        stage('resetPasswordForm');pending=fragment.slice(7);return;
      }
      if(fragment.startsWith('#activate=')){await activate(fragment.slice(10));return;}
      if(fragment==='#migration'){stage('migrate');return;}
      if(fragment==='#reprise-pilote' && location.hostname==='localhost'){stage('bootstrap');return;}
      if(signupPage && options.signup){
        stage('signup');
        if(options.siteKey){
          const script=document.createElement('script');
          script.src='https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
          script.onload=()=>window.turnstile.render('#captcha',{sitekey:options.siteKey,action:'signup',callback:key=>{captcha=key;},'expired-callback':()=>{captcha='';}});
          script.onerror=()=>message('Vérification indisponible.');
          document.head.append(script);
        }
        return;
      }
      stage('signin');
      if(!options.mail)message('Envoi des e-mails non configuré.');
      await refresh();
    }catch(err){stage('signin');message(err.message==='network'?denied:fragment?linkError:'Service indisponible.');}
  }
  return {
    start,loadTeam,clearTeam,
    show(data,tenant,capacity){
      if(org!==tenant || !data.owner){
        if(closure.open)closure.close();
      }
      org=tenant;
      $('openClosure').hidden=!data.owner;
      account=data;
      table.access(data.recent,capacity?.status==='licensed');
      if(!data.recent && !$('teamPanel').hidden) setLabel($('memberStatus'),fresh);
      document.body.classList.toggle('technician',data.role==='technician');
      setLabel($('account'),'Mon compte');
      $('profileName').textContent=tenant+' / '+data.login;
      $('keyCount').textContent=data.passkeys;
      $('fallbackPanel').hidden=data.factor!=='totp'||(!options.mail && !data.emailFallback);
      $('fallbackFresh').hidden=data.canSetEmailFallback;
      $('toggleFallback').disabled=!data.canSetEmailFallback;
      setLabel($('toggleFallback'),data.emailFallback?'Désactiver le secours par e-mail':'Activer le secours par e-mail');
      $('resetTeam').hidden=!data.owner;
      $('orgInvitation').hidden=!data.canInviteOrg;
      $('sendOrgInvite').disabled=!data.recent;
      $('freshRequired').hidden=data.recent;
      for(const id of ['registerKey','removeKeys','inviteUser','inviteAdmin','removeMember','resetTeam','generateBackup'])$(id).disabled=!data.recent;
      $('removeKeys').hidden=!data.passkeys;
      if(data.passkeys>=8)$('registerKey').disabled=true;
    },
    reset(){
      clearTeam();hideSecrets();$('security').close();
      account=null;
      org='';
      closure.close();
      resetClosure();
      document.body.classList.remove('technician');
      stage('signin');
      $('profileName').textContent='';
    }
  };
}
