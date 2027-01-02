import {t} from './language.js';
// The codec and input-sender modules are unmodified TailRemote (AGPL).
import {setViewerOffer, sortVideoCodecs, codecName} from './codec.js';
import {attachTools} from './tools.js';
import {inputSender} from './input-sender.js';

const $ = id => document.getElementById(id);
const video = document.querySelector('#viewer video');

function attachInput(input, mouse, signal, clipboard) {
  const send = inputSender(input, mouse);
  const keys = new Set(), buttons = new Set();
  const mods = e => +e.shiftKey | e.ctrlKey << 1 | e.altKey << 2 | e.metaKey << 3;
  let point = {x:0.5,y:0.5};
  function locate(e) {
    if (!video.videoWidth || !video.videoHeight) return false;
    const rect = video.getBoundingClientRect();
    const scale = Math.min(rect.width/video.videoWidth,rect.height/video.videoHeight);
    const w = video.videoWidth*scale, h = video.videoHeight*scale;
    const x = (e.clientX-rect.left-(rect.width-w)/2)/w;
    const y = (e.clientY-rect.top-(rect.height-h)/2)/h;
    if (!buttons.size && (x<0 || y<0 || x>1 || y>1)) return false;
    point = {x:Math.min(1,Math.max(0,x)),y:Math.min(1,Math.max(0,y))};
    return true;
  }
  function release() {
    send.cancelPending();
    for (const code of keys) send({type:'key',action:'up',code});
    for (const button of buttons) send({type:'pointer',action:'up',button,...point});
    buttons.clear();
    keys.clear();
  }
  signal.addEventListener('abort',release);
  window.addEventListener('blur',release,{signal});
  video.addEventListener('blur',release,{signal});
  video.addEventListener('pointercancel',release,{signal});
  video.addEventListener('contextmenu', e=>e.preventDefault(),{signal});
  for (const action of ['down','move','up']) {
    video.addEventListener('pointer'+action,e=>{
      if (!locate(e) || input.readyState!=='open') return;
      e.preventDefault();
      if (action==='down') {
        video.focus({preventScroll:true});
        video.setPointerCapture(e.pointerId);
        buttons.add(e.button);
      }
      if (action==='up' && !buttons.delete(e.button)) return;
      send({type:'pointer',action,...point,button:e.button,buttons:e.buttons,modifiers:mods(e)});
    },{signal});
  }
  video.addEventListener('wheel',e=>{
    if (!locate(e) || document.activeElement!==video) return;
    e.preventDefault();
    const unit = e.deltaMode===1 ? 16 : e.deltaMode===2 ? video.clientHeight : 1;
    send({type:'wheel',...point,dx:e.deltaX*unit,dy:e.deltaY*unit,modifiers:mods(e)});
  },{passive:false,signal});
  // Paste only after Windows confirms it has committed the new text. A blur
  // or another input while waiting must not paste into a different target.
  let interaction=0;
  for (const name of ['pointerdown','blur']) video.addEventListener(name,()=>interaction++,{signal});
  function pasteShortcut() {
    if (document.activeElement!==video || !document.hasFocus() || signal.aborted ||
        input.readyState!=='open' || keys.size || buttons.size) return;
    for (const [action,code] of [['down','ControlLeft'],['down','KeyV'],['up','KeyV'],['up','ControlLeft']])
      send({type:'key',action,code,modifiers:code==='ControlLeft' && action==='up'?0:2});
  }
  for (const action of ['down','up']) {
    video.addEventListener('key'+action,e=>{
      if (e.code==='Escape') { video.blur(); return; }
      if (!video.videoWidth || input.readyState!=='open' || !e.code) return;
      if (action==='down') interaction++;
      if (action==='down' && e.ctrlKey && !e.shiftKey && !e.altKey && !e.metaKey && clipboard.permitted()) {
        if (e.code==='KeyV') {
          // Focusing the paste target releases the remote Ctrl key synchronously.
          let token;
          if (e.repeat || !clipboard.paste(()=>{ if (token===interaction) pasteShortcut(); })) e.preventDefault();
          token=interaction;
          return;
        }
        if (e.code==='KeyC' && !e.repeat) clipboard.copy();
      }
      e.preventDefault();
      if (action==='down') keys.add(e.code);
      else if (!keys.delete(e.code)) return;
      send({type:'key',action,code:e.code,repeat:e.repeat,modifiers:mods(e)});
    },{signal});
  }
}

export function openViewer(request, stop) {
  const life = new AbortController();
  const {signal} = life;
  const panel = $('viewer');
  const status = text => { if (!signal.aborted) $('viewerStatus').textContent=text; };
  const path = '/api/devices/'+request.device+'/control/'+request.id;
  const headers = {'X-WeRemote':'1','X-WeRemote-Viewer':request.ticket};
  let pc, timer, statsTimer, noticeTimer;
  function notice(message) {
    status(message);
    clearTimeout(noticeTimer);
    noticeTimer=setTimeout(()=>status(''),3200);
  }
  const started=request.started ?? performance.now();
  let firstFrame, previous;
  function displayed() {
    if(signal.aborted || firstFrame!==undefined) return;
    const end=performance.now();
    firstFrame=Math.round(end-started);
    performance.measure('weremote-first-frame',{start:started,end});
    stats();
  }
  async function stats() {
    if(signal.aborted || !video.videoWidth) return;
    try {
      const report=await pc.getStats();
      const stream=[...report.values()].find(s=>s.type==='inbound-rtp' && s.kind==='video');
      if(!stream || signal.aborted) return;
      const codec=codecName(report.get(stream.codecId)?.mimeType || '');
      const lines=[video.videoWidth+' × '+video.videoHeight+' · '+codec];
      if(previous && stream.timestamp>previous.timestamp) {
        const rate=(stream.bytesReceived-previous.bytesReceived)*8/(stream.timestamp-previous.timestamp)/1000;
        lines.push(rate.toFixed(1)+' Mbit/s · '+Math.round(stream.framesPerSecond || 0)+t(' i/s'));
      }
      if(firstFrame!==undefined) lines.push(t('Première image')+' · '+firstFrame+' ms');
      previous=stream;
      $('streamInfo').textContent=lines.join('\n');
    } catch { /* Stats can disappear while closing a session. */ }
  }
  function close(keepPanel=false) {
    if (signal.aborted) return;
    life.abort();
    clearTimeout(timer);
    clearTimeout(noticeTimer);
    clearInterval(statsTimer);
    pc?.close();
    video.srcObject=null;
    if (keepPanel) return;
    if (document.fullscreenElement===panel) document.exitFullscreen().catch(()=>{});
    panel.hidden=true;
  }
  panel.hidden=false;
  panel.scrollIntoView({block:'nearest'});
  $('leave').addEventListener('click',stop,{signal});
  document.addEventListener('fullscreenchange',()=>{
    $('expand').querySelector('.btnLabel').textContent=document.fullscreenElement===panel?t('Quitter'):t('Plein écran');
    video.focus({preventScroll:true});
  },{signal});
  $('expand').querySelector('.btnLabel').textContent=document.fullscreenElement===panel?t('Quitter'):t('Plein écran');
  $('expand').addEventListener('click',()=>{
    (document.fullscreenElement ? document.exitFullscreen() : panel.requestFullscreen()).catch(()=>{});
  },{signal});
  status(t('Connexion au poste…'));
  async function connect() {
    let ice;
    const deadline=performance.now()+8500;
    while(performance.now()<deadline && !signal.aborted){
      const res=await fetch(path,{headers:{...headers,'X-WeRemote-Wait':'1'},signal,redirect:'error'});
      if(res.ok) { ice=await res.json(); break; }
      if(![409,404].includes(res.status)) break;
      await new Promise(resolve=>setTimeout(resolve,100));
    }
    if (!ice || signal.aborted) throw Error();
    const {display,...turn}=ice;
    pc=new RTCPeerConnection({iceServers:[turn],iceTransportPolicy:'relay',iceCandidatePoolSize:1});
    const input=pc.createDataChannel('input');
    const mouse=pc.createDataChannel('mouse',{ordered:false,maxRetransmits:0});
    const clipboard=attachTools(input,signal,notice,request.quality);
    attachInput(input,mouse,signal,clipboard);
    pc.ontrack=e=>{
      if(!signal.aborted) (e.track.kind==='audio'?$('audio'):video).srcObject=new MediaStream([e.track]);
    };
    pc.onconnectionstatechange=()=>{
      if(pc.connectionState==='failed') status(t('Connexion interrompue. Vérifiez la connexion au relais.'));
    };
    if(video.requestVideoFrameCallback) {
      const frame=video.requestVideoFrameCallback(displayed);
      signal.addEventListener('abort',()=>video.cancelVideoFrameCallback(frame),{once:true});
    }
    video.addEventListener('playing',()=>{
      if(!video.requestVideoFrameCallback) displayed();
      clearTimeout(timer);
      notice(t('Bureau distant · Cliquez dans l’image pour agir'));
      stats();
      if (!statsTimer) statsTimer=setInterval(stats,1500);
    },{signal});
    const tr=pc.addTransceiver('video',{direction:'recvonly'});
    const codecs=RTCRtpReceiver.getCapabilities('video').codecs;
    const hevc=codecs.some(c=>['H265','HEVC'].includes(codecName(c.mimeType)));
    const preferred=hevc?'H265':'H264';
    tr.setCodecPreferences(sortVideoCodecs(codecs,preferred,hevc));
    pc.addTransceiver('audio',{direction:'recvonly'});
    const physical=n=>Math.min(16384,Math.max(320,2*Math.floor(n*window.devicePixelRatio/2)));
    let width=physical(window.screen.width), height=physical(window.screen.height);
    if (request.quality==='auto') {
      // Capture bounds are negotiated only once. Keep enough source pixels for
      // zoom on a small viewer. The host still caps at the source and codec.
      const portrait=display?.pixelHeight>display?.pixelWidth;
      width=Math.max(width,portrait?1440:2560);
      height=Math.max(height,portrait?2560:1440);
    }
    const geometry=display?.pixelWidth && display.pixelHeight ? display : {pixelWidth:width,pixelHeight:height};
    // Probe both decoders, including AVC when HEVC was offered but unavailable on the host.
    const {hevcLevel}=await setViewerOffer(pc,geometry,30,'auto');
    let body=pc.localDescription.sdp.replace(/^a=candidate:.*\r\n/gm,'');
    if (['auto','native'].includes(request.quality)) {
      const profile='a=x-weremote-video:'+request.quality+' '+width+' '+height+' '+(hevcLevel || 0);
      body=body.replace(/\r\nm=/,'\r\n'+profile+'\r\nm=');
    }
    const res=await fetch(path,{method:'PUT',headers,body,signal,redirect:'error'});
    if(!res.ok) throw Error();
    const {sdp}=await res.json();
    status(t('Ouverture du flux vidéo…'));
    timer=setTimeout(()=>status(t('Aucune image. Vérifiez le relais et le poste Windows.')),9000);
    await pc.setRemoteDescription({type:'answer',sdp});
  }
  connect().catch(()=>{
    pc?.close();
    status(t('Connexion impossible. Arrêtez la session et vérifiez le poste et le relais.'));
  });
  return {close,get active(){return !signal.aborted;}};
}
