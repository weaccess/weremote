import {t} from './language.js';
import {createDesktopView} from './zoom.js';
import {installDisplaySwitcher,formatDisplayTooltip} from './display-switcher.js';
import {copyTextToClipboard} from './clipboard-data.js';

const $ = id => document.getElementById(id);
const video = $('screen'), audio = $('audio'), toolbar = $('toolbar');
const desktop = createDesktopView($('stage'),video,$('desktopExtent'),()=>window.devicePixelRatio || 1);
const flyouts = ['displays','scalePanel','clipboard'];

export function attachTools(channel, signal, status, request) {
  let displays = [], current, hideTimer, clipTimer, waiting = '', pinned = false;
  const on = (el,event,handler) => el.addEventListener(event,handler,{signal});
  const send = msg => {
    if (signal.aborted || channel.readyState !== 'open') return false;
    channel.send('wr:'+msg);
    return true;
  };
  function reveal() {
    clearTimeout(hideTimer);
    toolbar.classList.remove('collapsed');
    $('revealBar').hidden=true;
    hideTimer=setTimeout(()=>{
      if (pinned || flyouts.some(id=>!$(id).hidden) || toolbar.matches(':hover,:focus-within')) return;
      toolbar.classList.add('collapsed');
      $('revealBar').hidden=false;
    },2600);
  }
  function show(id) {
    for(const name of flyouts) $(name).hidden=name!==id;
    for(const [button,panel] of Object.entries({qualityButton:'scalePanel',displayButton:'displays',
      displayMoreButton:'displays',clipboardButton:'clipboard'})) {
      $(button).setAttribute('aria-expanded',String(id===panel));
    }
    reveal();
  }
  function toggle(id) { show($(id).hidden?id:null); }
  const panel=$('viewer');
  const quality=$('quality'), qualityStatus=$('qualityStatus');
  let liveQuality=false, pendingQuality, qualityTimer, legacyTimer;
  quality.value=request.quality;
  quality.disabled=true;
  qualityStatus.textContent='';
  function resolutionHint() {
    // Ignore small differences from codec alignment. A display switch can
    // update the monitor list and the video dimensions in either order.
    const reduced=current && video.videoWidth && video.videoHeight &&
      (video.videoWidth<current.width*0.98 || video.videoHeight<current.height*0.98);
    $('resolutionHint').hidden=!liveQuality || !reduced || request.quality==='native' || ['auto','fit'].includes($('scale').value);
  }
  // The host advertises the current preset on wr:list and acknowledges a
  // change on the same ordered channel. Only carry confirmed choices across
  // the lock-screen handoff. A stale monitor list cannot acknowledge a change.
  function confirmQuality(value) {
    if(!['auto','native','eco'].includes(value) || (pendingQuality && value!==pendingQuality)) return;
    clearTimeout(legacyTimer);
    clearTimeout(qualityTimer);
    liveQuality=true;
    pendingQuality=null;
    request.quality=quality.value=value;
    quality.disabled=false;
    qualityStatus.textContent='';
    resolutionHint();
  }
  function qualityFailed() {
    clearTimeout(qualityTimer);
    pendingQuality=null;
    quality.value=request.quality;
    quality.disabled=false;
    qualityStatus.textContent=t('Le poste n’a pas confirmé le changement de qualité.');
  }
  on(quality,'change',()=>{
    if(!liveQuality || pendingQuality || !['auto','native','eco'].includes(quality.value)) return;
    pendingQuality=quality.value;
    quality.disabled=true;
    qualityStatus.textContent=t('Changement de qualité en cours…');
    if(!send('quality:'+pendingQuality)) return qualityFailed();
    qualityTimer=setTimeout(()=>{
      qualityFailed();
      send('list');
    },5000);
  });
  function sizeViewer() {
    if (!video.videoWidth || !video.videoHeight || document.fullscreenElement===panel) return;
    const cssWidth=video.videoWidth/(window.devicePixelRatio || 1);
    const cssHeight=video.videoHeight/(window.devicePixelRatio || 1);
    const ratio=Math.min(document.documentElement.clientWidth/cssWidth,innerHeight/cssHeight);
    const mode=$('scale').value;
    const scale=mode==='auto' ? Math.min(1,ratio) : mode==='fit' ? ratio : mode==='actual' ? 1 : Number(mode)/100;
    panel.style.setProperty('--desktop-width',Math.max(520,Math.ceil(cssWidth*scale))+'px');
    panel.style.setProperty('--desktop-height',Math.max(320,Math.ceil(cssHeight*scale))+'px');
    panel.scrollIntoView({block:'nearest'});
  }
  $('scale').value='auto';
  desktop.setViewMode('auto');
  resolutionHint();
  on(video,'resize',resolutionHint);
  on(video,'resize',sizeViewer);
  on(window,'resize',sizeViewer);
  on(document,'fullscreenchange',sizeViewer);
  $('pinBarButton').setAttribute('aria-pressed','false');
  $('sound').setAttribute('aria-pressed','false');
  audio.muted=true;
  $('sound').disabled=$('clipboardButton').disabled=true;
  $('sound').title=t('Le partage du son doit être autorisé sur le poste');
  $('clipboardButton').title=t('Le partage du texte doit être autorisé sur le poste');
  $('clipResult').textContent='';
  $('streamInfo').textContent=t('Connexion…');
  show(null);
  on(toolbar,'pointerleave',reveal);
  on(toolbar,'focusin',reveal);
  on(toolbar,'focusout',reveal);
  on($('revealBar'),'click',reveal);
  on($('revealBar'),'pointerenter',reveal);
  on($('viewer'),'pointermove',e=>{
    if(e.clientY-$('viewer').getBoundingClientRect().top<18) reveal();
  });
  on(video,'pointerdown',()=>{
    if (flyouts.some(id=>!$(id).hidden)) show(null);
  });
  on($('pinBarButton'),'click',()=>{
    pinned=!pinned;
    $('pinBarButton').setAttribute('aria-pressed',String(pinned));
    reveal();
  });
  on($('qualityButton'),'click',()=>toggle('scalePanel'));
  on($('scale'),'change',()=>{
    sizeViewer();
    desktop.setViewMode($('scale').value);
    resolutionHint();
  });
  // Older clients never advertise this session-local control. Only a reply
  // from the agent confirms a mode change, including after a display switch.
  const mode=$('tailVision');
  let confirmed, modeTimer;
  function showMode(value) {
    clearTimeout(modeTimer);
    confirmed=value;
    mode.disabled=$('tailVisionRow').hidden=!value;
    $('tailVisionHint').hidden=value!=='saver';
    mode.value=value || 'normal';
  }
  function notConfirmed() {
    showMode(confirmed);
    status(t('Réglage TailVision non confirmé par le poste.'));
  }
  showMode(null);
  on(mode,'change',()=>{
    if(!confirmed || mode.disabled || !['normal','saver'].includes(mode.value)) return;
    if(!send('tailvision:'+mode.value)) return notConfirmed();
    mode.disabled=true;
    modeTimer=setTimeout(()=>{
      notConfirmed();
      send('list');
    },5000);
  });
  on($('displayButton'),'click',()=>toggle('displays'));
  on($('clipboardButton'),'click',()=>toggle('clipboard'));
  const select = d => {
    if (d.id!==current?.id) send('display:'+d.id);
    show(null);
    video.focus({preventScroll:true});
  };
  const switcher=installDisplaySwitcher({
    toolbar,container:$('displaySwitcher'),items:$('displaySwitcherItems'),moreButton:$('displayMoreButton'),
    getHost:()=>({displays}),getDisplay:()=>current,onSelectDisplay:select,
    onOpenPanel:()=>toggle('displays'),onClosePanel:()=>show(null)
  });
  function renderDisplays() {
    switcher.refresh();
    $('displays').replaceChildren();
    if (!displays.length) $('displays').textContent=t('Écran principal');
    for (const display of displays) {
      const button=document.createElement('button');
      button.textContent=formatDisplayTooltip(display);
      button.setAttribute('aria-pressed',String(current?.id===display.id));
      button.onclick=()=>select(display);
      $('displays').append(button);
    }
  }
  renderDisplays();
  function mute() {
    audio.muted=true;
    $('sound').setAttribute('aria-pressed','false');
  }
  on($('sound'),'click',async ()=>{
    if (!audio.muted) { mute(); send('audio:0'); return; }
    audio.muted=false;
    $('sound').setAttribute('aria-pressed','true');
    send('audio:1');
    try { await audio.play(); }
    catch {
      if (!signal.aborted) {mute();send('audio:0');status(t('Lecture du son impossible.'));}
    }
  });
  let shortcuts=false, pasteDone, pasteTimer, listTimer;
  const target=$('pasteTarget');
  const permitted=()=>!signal.aborted && !$('clipboardButton').disabled && channel.readyState==='open';
  function clipResult(text) {
    clearTimeout(clipTimer);
    waiting='';
    pasteDone=null;
    $('clipResult').textContent=text;
    $('fromHost').disabled=$('toHost').disabled=false;
    if (text && $('clipboard').hidden) status(text);
  }
  clipResult('');
  function transfer(direction,message) {
    if (waiting || !permitted()) return;
    if (!send(message)) return clipResult(t('Canal indisponible.'));
    waiting=direction;
    $('fromHost').disabled=$('toHost').disabled=true;
    $('clipResult').textContent=t('Transfert…');
    clipTimer=setTimeout(()=>clipResult(t('Délai dépassé. Vérifiez le poste distant.')),5000);
  }
  function validText(text) {
    return text && !text.includes('\0') && new TextEncoder().encode(text).length<=16384;
  }
  function writeText(text) {
    if (!validText(text)) return clipResult(t('Texte vide ou trop long (16 Kio maximum).'));
    transfer('write','write:'+text);
  }
  on($('fromHost'),'click',()=>transfer('read','read'));
  on($('toHost'),'click',async ()=>{
    try {
      const text=await navigator.clipboard.readText();
      if(permitted() && !$('clipboard').hidden && !waiting) writeText(text);
    } catch {
      if(!signal.aborted) clipResult(t('Lecture refusée. Cliquez dans le bureau, puis utilisez Ctrl+V.'));
    }
  });
  // Only accept a real paste initiated inside the focused desktop. The browser
  // provides its payload with the event, even without clipboard-read permission.
  on(target,'paste',e=>{
    e.preventDefault();
    if (!e.isTrusted || !pasteDone || !permitted() || waiting) return;
    clearTimeout(pasteTimer);
    const text=e.clipboardData?.getData('text/plain');
    video.focus({preventScroll:true});
    writeText(text);
  });
  on(target,'input',()=>{ target.value=''; });
  function paste(done) {
    if (!permitted()) return false;
    if (waiting || pasteDone) { status(t('Transfert en cours.')); return false; }
    pasteDone=done;
    target.focus({preventScroll:true});
    pasteTimer=setTimeout(()=>{
      if (!pasteDone || waiting) return;
      if (document.activeElement===target) video.focus({preventScroll:true});
      clipResult(t('Collage indisponible. Utilisez le menu Texte.'));
    },1500);
    return true;
  }
  function requestInfo() {
    // Older clients can still use the selection on the next connection.
    legacyTimer=setTimeout(()=>{
      if(liveQuality) return;
      quality.disabled=false;
      qualityStatus.textContent=t('Ce choix s’appliquera à la prochaine connexion. Mettez à jour le client Windows pour changer la qualité en direct.');
    },2500);
    let tries=0;
    const poll=()=>{
      if (!send('list') || ++tries>=4) return;
      listTimer=setTimeout(poll,1000);
    };
    poll();
  }
  if(channel.readyState==='open') requestInfo();
  else on(channel,'open',requestInfo);
  on(channel,'message',async ({data})=>{
    if(typeof data!=='string' || !data.startsWith('wr:')) return;
    if(data.startsWith('wr:quality:')) return confirmQuality(data.slice('wr:quality:'.length));
    if(data==='wr:error:quality' && pendingQuality) return qualityFailed();
    if(data==='wr:shortcuts') {shortcuts=true;return;}
    if(data==='wr:tailvision:normal') return showMode('normal');
    if(data==='wr:tailvision:saver') return showMode('saver');
    if(data==='wr:error:tailvision' && confirmed) return notConfirmed();
    if(data.startsWith('wr:info:')){
      clearTimeout(listTimer);
      const [sound,clipboard,...screens]=data.slice(8).split(',');
      displays=screens.flatMap((item,i)=>{
        const m=/^(\d{1,5})x(\d{1,5})(\*?)$/.exec(item);
        return m?[{id:String(i),name:t('Écran ')+(i+1),width:+m[1],height:+m[2],active:!!m[3]}]:[];
      });
      current=displays.find(d=>d.active);
      resolutionHint();
      renderDisplays();
      $('sound').disabled=sound!=='1';
      $('clipboardButton').disabled=clipboard!=='1';
      if(sound==='1') $('sound').title=t('Son du PC distant');
      if(clipboard==='1') $('clipboardButton').title=t('Transférer du texte');
    } else if(data==='wr:error:audio'){
      mute();status(t('Son indisponible sur le poste.'));
    } else if(data==='wr:error:display') status(t('Écran indisponible.'));
    else if(permitted() && ((waiting==='read' && data.startsWith('wr:text:')) ||
                           (waiting==='copy' && data.startsWith('wr:copied:')))){
      const text=data.slice(waiting==='copy'?10:8);
      if(!validText(text)) return clipResult(t('Texte reçu incorrect ou trop long.'));
      clearTimeout(clipTimer);
      waiting='saving';
      const ok=await copyTextToClipboard(text);
      if(!signal.aborted) clipResult(ok?t('Texte copié sur ce poste.'):t('Copie refusée par le navigateur. Réessayez depuis Texte.'));
    } else if(waiting==='write' && data==='wr:written') {
      const done=pasteDone;
      clipResult(done?'':t('Texte copié sur le PC distant.'));
      if (done && permitted()) done();
    } else if(waiting && data==='wr:error:'+waiting) {
      clipResult(waiting==='copy'?t('Aucune nouvelle sélection copiée.'):t('Texte vide, protégé, trop long ou indisponible.'));
    }
  });
  signal.addEventListener('abort',()=>{
    clearTimeout(qualityTimer);
    clearTimeout(legacyTimer);
    if(pendingQuality) quality.value=request.quality;
    quality.disabled=true;
    qualityStatus.textContent='';
    clearTimeout(hideTimer);
    clearTimeout(clipTimer);
    clearTimeout(pasteTimer);
    clearTimeout(listTimer);
    showMode(null);
    pasteDone=null;
    target.value='';
    panel.style.removeProperty('--desktop-width');
    panel.style.removeProperty('--desktop-height');
    mute();
    audio.srcObject=null;
    $('displayMoreButton').onclick=null;
    $('displays').replaceChildren();
    $('displaySwitcherItems').replaceChildren();
  });
  return {permitted,paste,copy(){
    if (shortcuts && permitted()) transfer('copy','copy');
  }};

}
