import {t,limitMessage} from './language.js';

const $=id=>document.getElementById(id);
const alphabet='ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
const bytes=value=>new TextEncoder().encode(value);
const label='WeRemote Android v2 ';

// The invitation is sent out of band. Only its proof is sent to WeRemote.
async function channel(base,id,direction,usage) {
  const key=await crypto.subtle.deriveKey({
    name:'HKDF',hash:'SHA-256',salt:bytes(id),info:bytes(label+direction)
  },base,{name:'AES-GCM',length:256},false,[usage]);
  let sequence=0;
  return data=>{
    const iv=new Uint8Array(12);
    if (++sequence>1000000) throw new Error();
    new DataView(iv.buffer).setUint32(8,sequence);
    return crypto.subtle[usage]({name:'AES-GCM',iv},key,data);
  };
}

const configs={
  4:{codec:'avc1.42E028',optimizeForLatency:true},
  5:{codec:'hvc1.1.6.L120.B0',optimizeForLatency:true}
};
async function supported(format) {
  try {return (await VideoDecoder.isConfigSupported(configs[format])).supported;}
  catch {return false;}
}

// Each WebSocket message is a complete Annex B access unit. Timestamp links
// the displayed image to an authenticated frame, even when decoding lags.
function player(show,feedback,fail) {
  let decoder,format,seq=0,avcOnly=false,watchdog,lastReport=-Infinity;
  const meta=new Map();
  function reset(){
    clearTimeout(watchdog);
    if(decoder && decoder.state!=='closed') decoder.close();
    decoder=null;
    meta.clear();
  }
  function recover(){
    reset();
    if(format!==5 || avcOnly) return fail();
    avcOnly=true;
    feedback(seq,2);
    watchdog=setTimeout(fail,6000);
  }
  function decoded(image,source){
    try {
      if(source!==decoder) return;
      const n=image.timestamp, info=meta.get(n);
      if(!info || !image.displayWidth || !image.displayHeight ||
         Math.max(image.displayWidth,image.displayHeight)>1920 || image.displayWidth*image.displayHeight>1920*1080) throw new Error();
      meta.delete(n);
      clearTimeout(watchdog);
      show(image,n,info);
      const now=performance.now();
      if(now-lastReport>=150){
        lastReport=now;
        feedback(n,source.decodeQueueSize>3 || meta.size>5 ? 1 : 0);
      }
    } catch { fail(); }
    finally {image.close();}
  }
  function push(data,mode){
    const n=++seq,codec=data[1],flags=data[2],key=!!(flags&1);
    if(data.length<11 || data[0]!==Number(mode==='touch') ||
       (codec!==4 && codec!==5) || (flags&~15) || (mode!=='touch' && flags&4)) throw new Error();
    if(codec===5 && avcOnly) return;
    if(codec===4) avcOnly=true;
    const rate=new DataView(data.buffer,data.byteOffset).getUint32(3);
    if(rate<350000 || rate>4000000) throw new Error();
    if(codec!==format){
      reset();
      format=codec;
      if(!key) throw new Error();
      try {
        const source=new VideoDecoder({
          output:image=>decoded(image,source),
          error:()=>{if(source===decoder) recover();}
        });
        decoder=source;
        source.configure(configs[format]);
      } catch {recover();return;}
      watchdog=setTimeout(recover,3000);
    }
    if(meta.size>=48) {recover();return;}
    meta.set(n,{format,rate,hardware:!!(flags&2),allowed:!!(flags&4),fixed:!!(flags&8)});
    try {
      decoder.decode(new EncodedVideoChunk({type:key?'key':'delta',timestamp:n,data:data.subarray(7)}));
    } catch {recover();}
  }
  return {push,close:reset};
}

// A short, one-use number locates the invitation, never encrypts the session.
function temporaryCode(){
  const n=new Uint32Array(1);
  do { crypto.getRandomValues(n); } while(n[0]>=4000000000);
  return String(n[0]%1000000000).padStart(9,'0');
}

const algorithm={name:'ECDH',namedCurve:'P-256'};
async function sessionSecret(key,encoded){
  if(typeof encoded!=='string' || encoded.length!==124) throw new Error();
  const mobile=Uint8Array.from(atob(encoded),c=>c.charCodeAt(0));
  const remote=await crypto.subtle.importKey('spki',mobile,algorithm,false,[]);
  const shared=await crypto.subtle.deriveBits({name:'ECDH',public:remote},key.privateKey,256);
  const input=new Uint8Array([...bytes('WeRemote device session v1 '),...new Uint8Array(shared)]);
  const hash=new Uint8Array(await crypto.subtle.digest('SHA-256',input));
  return Array.from(hash.subarray(0,24),v=>alphabet[v&31]).join('');
}

export function androidAssistance(onEnd){
  const dialog=$('androidViewer'),canvas=$('androidScreen'),copy=$('androidCopy');
  const stage=$('androidStage'),zoom=$('androidZoom'),session=$('androidSession');
  const pan=$('androidPan');
  let active,video,target,drag,notification;
  function setPan(enabled){
    drag=null;
    pan.hidden=zoom.value==='1';
    pan.setAttribute('aria-pressed',String(enabled));
    canvas.classList.toggle('panning',enabled);
  }
  pan.onclick=()=>setPan(!canvas.classList.contains('panning'));
  canvas.onpointermove=e=>{
    if(drag?.id!==e.pointerId) return;
    stage.scrollLeft=drag.left-e.clientX;
    stage.scrollTop=drag.top-e.clientY;
  };
  function fit(){
    if(!canvas.width || !canvas.height || stage.hidden) return;
    // Keep the canvas box identical to the remote image. Letterboxing inside a
    // fixed canvas would offset the coordinates sent to the phone.
    const scale=Math.min(stage.clientWidth/canvas.width,stage.clientHeight/canvas.height)*Number(zoom.value);
    canvas.style.width=canvas.width*scale+'px';
    canvas.style.height=canvas.height*scale+'px';
  }
  new ResizeObserver(fit).observe(stage);
  zoom.onchange=()=>{
    setPan(false);
    fit();
    stage.scrollLeft=(stage.scrollWidth-stage.clientWidth)/2;
    stage.scrollTop=(stage.scrollHeight-stage.clientHeight)/2;
  };
  $('androidFull').onclick=async()=>{
    try {
      if(document.fullscreenElement===session) await document.exitFullscreen();
      else await session.requestFullscreen();
    } catch { $('androidFull').hidden=true; }
  };
  document.addEventListener('fullscreenchange',()=>{
    $('androidFull').setAttribute('aria-pressed',String(document.fullscreenElement===session));
  });
  const status=message=>{$(active || notification?'androidStatus':'androidNotice').textContent=t(message);};
  function hideCode(){
    $('androidInvite').hidden=true;
    $('androidCode').textContent='';
    copy.textContent=t('Copier le code');
  }
  $('androidNotice').textContent=t('Le client peut autoriser les gestes dans une application pour la durée de la session, limitée à 20 minutes.');
  function finish(message='Assistance terminée.',notify=true){
    if(!active && !notification) return;
    if(notification){
      clearTimeout(notification.timer);
      notification.controller.abort();
      notification=null;
      if(message==='Assistance terminée.') message='Attente annulée.';
    }
    const device=target;
    target=null;
    const ws=active;
    active=null;
    video?.close();
    video=null;
    ws?.close();
    if(document.fullscreenElement===session) document.exitFullscreen().catch(()=>{});
    dialog.close();
    stage.hidden=zoom.hidden=$('androidFull').hidden=true;
    zoom.value='1';
    setPan(false);
    $('androidStats').hidden=true;
    $('androidStats').textContent='';
    canvas.onpointerdown=canvas.onpointerup=canvas.onpointercancel=null;
    canvas.width=canvas.height=0;
    canvas.classList.remove('touch','guide');
    dialog.classList.remove('streaming');
    canvas.hidden=true;
    hideCode();
    $('androidStatus').textContent='';
    if(notify) onEnd(device,t(message));
  }
  dialog.addEventListener('cancel',e=>{e.preventDefault();finish();});
  dialog.addEventListener('close',()=>{if(!dialog.open) finish();});
  $('androidEnd').onclick=()=>finish();
  copy.onclick=async()=>{
    try {await navigator.clipboard.writeText($('androidCode').textContent);copy.textContent=t('Copié');}
    catch {copy.textContent=t('Sélectionnez le code');}
  };
  $('androidCreate').onclick=()=>start(null);
  async function notify(device){
    const request={controller:new AbortController(),deadline:Date.now()+45000};
    notification=request;
    target=device;
    dialog.showModal();
    $('androidEnd').focus();
    status('Envoi de la notification…');
    request.timer=setTimeout(()=>{
      if(notification===request) finish('Aucune réponse du téléphone dans les 45 secondes.');
    },45000);
    try {
      const response=await fetch('/api/devices/'+encodeURIComponent(device.id)+'/notify',{
        method:'POST',headers:{'X-WeRemote':'1'},redirect:'error',signal:request.controller.signal
      });
      if(notification!==request) return;
      if(response.status!==202) return finish(limitMessage(response.headers.get('X-WeRemote-Limit')) ||
        (response.status===429?'Notification limitée. Réessayez dans une minute.':'Notification indisponible. Actualisez le parc ou ouvrez WeRemote sur le téléphone.'));
      status('Notification transmise à Firebase. En attente de la réponse du téléphone…');
    }catch{if(notification===request) finish('Notification indisponible. Actualisez le parc ou ouvrez WeRemote sur le téléphone.');}
  }
  function start(device){
    if(active || notification) return;
    if(!crypto.subtle || location.protocol!=='https:') {
      const message='Ouvrez la console via HTTPS ou localhost';
      return device?onEnd(device,t(message)):status(message);
    }
    const ws=new WebSocket('wss://'+location.host+'/android/assist');
    active=ws;
    ws.binaryType='arraybuffer';
    target=device;
    $('deployment').close();
    if(!dialog.open) dialog.showModal();
    $('androidEnd').focus();
    status('Création de l’invitation…');
    const fail=()=>{if(active===ws) finish(device?'Session interrompue. Relancez la demande depuis le parc.':'Session interrompue. Créez un nouveau code pour réessayer.');};
    ws.onclose=()=>{if(active===ws) frame?finish():fail();};
    let code='',key,sessionID;
    const automatic=$('androidCodec')?.value!=='avc';
    ws.onopen=async()=>{
      try {
        const [avc,hevc]=await Promise.all([supported(4),automatic && supported(5)]);
        if(active!==ws) return;
        if(!avc) return finish('Décodage H.264 indisponible. Utilisez une version récente de Chrome ou Edge.');
        key=await crypto.subtle.generateKey(algorithm,false,['deriveBits']);
        const pub=new Uint8Array(await crypto.subtle.exportKey('spki',key.publicKey));
        const suffix=(device?'.'+device.id+'.'+device.androidKey+'.':'!')+btoa(String.fromCharCode(...pub));
        code=device?await sessionSecret(key,device.androidKey):temporaryCode();
        const hash=await crypto.subtle.digest('SHA-256',bytes((device?label:'WeRemote Android pairing v1 ')+code));
        if(active===ws) ws.send((hevc?'5':'4')+Array.from(new Uint8Array(hash),v=>v.toString(16).padStart(2,'0')).join('')+suffix);
      } catch { fail(); }
    };

    let decrypt,encrypt,report,pointers,mode,frame=0,down,sending=false;
    let reports=Promise.resolve(),previous='';
    function feedback(n,state) {
      reports=reports.then(async()=>{
        if(active!==ws) return;
        const data=new DataView(new ArrayBuffer(9));
        data.setUint32(4,n);
        data.setUint8(8,state);
        const packet=await report(data.buffer);
        if(active===ws) ws.send(packet);
      }).catch(fail);
    }
    function show(image,n,info){
      if(active!==ws || n<=frame) return;
      const resized=!frame || canvas.width!==image.displayWidth || canvas.height!==image.displayHeight;
      if(resized){
        canvas.width=image.displayWidth;
        canvas.height=image.displayHeight;
      }
      canvas.getContext('2d').drawImage(image,0,0);
      frame=n;
      if(resized){
        canvas.hidden=stage.hidden=zoom.hidden=false;
        $('androidFull').hidden=!document.fullscreenEnabled;
        dialog.classList.add('streaming');
        down=null;
        zoom.value='1';
        setPan(false);
        fit();
      }
      const control=mode==='touch' && info.allowed;
      canvas.classList.toggle('touch',control);
      canvas.classList.toggle('guide',mode==='guide');
      if(!control && mode!=='guide') down=null;
      const state=mode==='guide'?'Guidage visuel · Cliquez pour indiquer une zone. Le client effectue les gestes.':
        mode==='view'?'Lecture seule · Le client garde la main.':
        control?'Contrôle autorisé · Cliquez ou faites glisser dans l’application choisie.':
        'Gestes suspendus · Le client doit ouvrir l’application autorisée.';
      if(state!==previous) {status(state);previous=state;}
      const stats=['H.26'+info.format,info.hardware?t('Matériel'):t('Logiciel'),
        canvas.width+' × '+canvas.height,t('Cible')+' '+Math.round(info.rate/1000)+' kbit/s'];
      if(info.fixed) stats.push(t('Débit fixe'));
      const label=stats.join(' · ');
      if($('androidStats').textContent!==label) $('androidStats').textContent=label;
      $('androidStats').hidden=false;
    }
    video=player(show,feedback,fail);
    const point=e=>{
      const r=canvas.getBoundingClientRect();
      const x=Math.round(10000*(e.clientX-r.left)/r.width),y=Math.round(10000*(e.clientY-r.top)/r.height);
      return x>=0 && x<=10000 && y>=0 && y<=10000?[x,y]:null;
    };
    canvas.onpointerdown=e=>{
      if(canvas.classList.contains('panning')){
        if(!e.isPrimary || e.button!==0) return;
        down=null;
        drag={id:e.pointerId,left:stage.scrollLeft+e.clientX,top:stage.scrollTop+e.clientY};
        canvas.setPointerCapture(e.pointerId);
        return;
      }
      if((mode!=='guide' && !canvas.classList.contains('touch')) || !e.isPrimary || e.button!==0 || sending || !point(e)) return;
      down={id:e.pointerId,frame,start:point(e)};
      canvas.setPointerCapture(e.pointerId);
    };
    canvas.onpointercancel=()=>{down=drag=null;};
    canvas.onpointerup=async e=>{
      if(drag?.id===e.pointerId || canvas.classList.contains('panning')){drag=down=null;return;}
      if(!down || down.id!==e.pointerId) return;
      const action=down,end=point(e);
      down=null;
      if(!end || active!==ws || sending || frame-action.frame>60) return;
      const guide=mode==='guide';
      if(!guide && !canvas.classList.contains('touch')) return;
      const packet=new DataView(new ArrayBuffer(guide?12:24));
      packet.setUint32(4,action.frame);
      if(guide) end.forEach((value,i)=>packet.setUint16(8+2*i,value));
      else [...action.start,...end].forEach((value,i)=>packet.setInt32(8+4*i,value));
      sending=true;
      try {
        const encrypted=await (guide?pointers:encrypt)(packet.buffer);
        if(active===ws) ws.send(encrypted);
      } catch {fail();}
      finally {sending=false;}
    };

    async function receive(data){
      if(active!==ws) return;
      if(typeof data==='string'){
        const {state,id,peer}=JSON.parse(data);
        if(state==='unavailable') return finish('Téléphone indisponible. Actualisez la fiche et réessayez.');
        if(limitMessage(state)) return finish(limitMessage(state));
        if(state==='busy') return finish('Une assistance est déjà en cours. Réessayez plus tard.');
        if(state==='expired') return finish('Délai expiré. Créez un nouveau code.');
        if(state==='waiting' && code && !sessionID && /^[0-9a-f]{32}$/.test(id)){
          sessionID=id;
          if(device){
            return status('Demande envoyée. Sur le téléphone, ouvrez la notification ou WeRemote pour répondre.');
          }
          $('androidCode').textContent=code.match(/.{3}/g).join(' ');
          code='';
          $('androidInvite').hidden=false;
          return status('Transmettez ce code au client par un canal de confiance. Il est valable 5 minutes et utilisable une seule fois.');
        }
        if(state==='connected' && sessionID && id===sessionID && !decrypt){
          hideCode();
          const secret=device?code:await sessionSecret(key,peer);
          key=null;
          code='';
          const base=await crypto.subtle.importKey('raw',bytes(secret),'HKDF',false,['deriveKey']);
          decrypt=await channel(base,id,'frames','decrypt');
          encrypt=await channel(base,id,'gestures','encrypt');
          pointers=await channel(base,id,'pointers','encrypt');
          report=await channel(base,id,'feedback','encrypt');
          if(active!==ws) return;
          return status('Téléphone connecté. Le client dispose de 2 minutes pour autoriser le partage.');
        }
        if((state==='touch'||state==='view'||state==='guide') && decrypt && !mode){
          mode=state;
          return status('En attente de la première image…');
        }
        throw new Error();
      }
      if(!mode || data.byteLength>520023) throw new Error();
      const plain=new Uint8Array(await decrypt(data));
      if(active===ws) video.push(plain,mode);
    }
    let queue=Promise.resolve(),pending=0;
    ws.onmessage=({data})=>{
      if(++pending>48) return fail();
      queue=queue.then(()=>receive(data)).catch(fail).finally(()=>pending--);
    };
  }
  return {
    waiting(){return !!notification;},
    presence(devices){
      if(!notification) return;
      const device=devices.find(d=>d.id===target.id);
      if(!device || !device.control || ['revoked','expired'].includes(device.state) ||
          ['pending','confirming','approved'].includes(device.decision))
        return finish('Téléphone indisponible. Actualisez la fiche et réessayez.');
      if(Date.now()>=notification.deadline) return finish('Aucune réponse du téléphone dans les 45 secondes.');
      // FCM acceptance never starts a session. Only an authenticated heartbeat
      // restores the one-use public key required by the normal consent flow.
      if(!device.available || !device.androidKey || device.state!=='online') return;
      clearTimeout(notification.timer);
      notification.controller.abort();
      notification=null;
      start(device);
    },
    connect(device){
      if(active || notification) return;
      if(device.androidKey) start(device);
      else if(device.androidNotify && device.state==='offline') notify(device);
    },
    close(){finish('',false);$('deployment').close();}
  };
}
