import {createDesktopView} from './zoom.js';
import {installDisplaySwitcher,formatDisplayTooltip} from './display-switcher.js';
import {copyTextToClipboard} from './clipboard-data.js';

const $ = id => document.getElementById(id);
const video = $('screen'), audio = $('audio'), toolbar = $('toolbar');
const desktop = createDesktopView($('stage'),video,$('desktopExtent'),()=>window.devicePixelRatio || 1);
const flyouts = ['displays','scalePanel','clipboard'];

export function attachTools(channel, signal, status) {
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
  $('scale').value='fit';
  desktop.setViewMode('fit');
  $('pinBarButton').setAttribute('aria-pressed','false');
  $('sound').setAttribute('aria-pressed','false');
  audio.muted=true;
  $('sound').disabled=$('clipboardButton').disabled=true;
  $('sound').title='Le partage du son doit être autorisé sur le poste';
  $('clipboardButton').title='Le partage du texte doit être autorisé sur le poste';
  $('clipResult').textContent='';
  $('streamInfo').textContent='Connexion…';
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
  on($('scale'),'change',()=>desktop.setViewMode($('scale').value));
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
    if (!displays.length) $('displays').textContent='Écran principal';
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
      if (!signal.aborted) {mute();send('audio:0');status('Lecture du son impossible.');}
    }
  });
  function clipResult(text) {
    clearTimeout(clipTimer);
    waiting='';
    $('clipResult').textContent=text;
    $('fromHost').disabled=$('toHost').disabled=false;
  }
  clipResult('');
  function transfer(direction,message) {
    if (!send(message)) return clipResult('Canal indisponible.');
    waiting=direction;
    $('fromHost').disabled=$('toHost').disabled=true;
    $('clipResult').textContent='Transfert…';
    clipTimer=setTimeout(()=>clipResult('Délai dépassé.'),5000);
  }
  on($('fromHost'),'click',()=>transfer('read','read'));
  on($('toHost'),'click',async ()=>{
    try {
      const text=await navigator.clipboard.readText();
      if(signal.aborted || $('clipboard').hidden || waiting) return;
      if (!text || text.includes('\0') || new TextEncoder().encode(text).length>16384)
        return clipResult('Texte vide ou trop long (16 Kio maximum).');
      transfer('write','write:'+text);
    } catch { if(!signal.aborted) clipResult('Autorisez la lecture du presse-papiers dans le navigateur.'); }
  });
  on(channel,'open',()=>send('list'));
  on(channel,'message',async ({data})=>{
    if(typeof data!=='string' || !data.startsWith('wr:')) return;
    if(data.startsWith('wr:info:')){
      const [sound,clipboard,...screens]=data.slice(8).split(',');
      displays=screens.flatMap((item,i)=>{
        const m=/^(\d{1,5})x(\d{1,5})(\*?)$/.exec(item);
        return m?[{id:String(i),name:'Écran '+(i+1),width:+m[1],height:+m[2],active:!!m[3]}]:[];
      });
      current=displays.find(d=>d.active);
      renderDisplays();
      $('sound').disabled=sound!=='1';
      $('clipboardButton').disabled=clipboard!=='1';
      if(sound==='1') $('sound').title='Son du PC distant';
      if(clipboard==='1') $('clipboardButton').title='Transférer du texte';
    } else if(data==='wr:error:audio'){
      mute();status('Son indisponible sur le poste.');
    } else if(data==='wr:error:display') status('Écran indisponible.');
    else if(waiting==='read' && data.startsWith('wr:text:') && data.length<=16392){
      waiting='';
      const ok=await copyTextToClipboard(data.slice(8));
      if(!signal.aborted) clipResult(ok?'Texte copié dans ce navigateur.':'Copie refusée par le navigateur.');
    } else if(waiting==='write' && data==='wr:written') clipResult('Texte copié sur le PC distant.');
    else if(waiting && data==='wr:error:'+waiting) clipResult('Texte vide, protégé, trop long ou indisponible.');
  });
  signal.addEventListener('abort',()=>{
    clearTimeout(hideTimer);
    clearTimeout(clipTimer);
    mute();
    audio.srcObject=null;
    $('displayMoreButton').onclick=null;
    $('displays').replaceChildren();
    $('displaySwitcherItems').replaceChildren();
  });
}
