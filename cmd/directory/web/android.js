import {t} from './language.js';

const $=id=>document.getElementById(id);
const alphabet='ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
const bytes=value=>new TextEncoder().encode(value);
const label='WeRemote Android v1 ';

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

// The Android encoder produces baseline JPEG. Check its dimensions before
// asking the browser to allocate the decoded bitmap for an untrusted peer.
function validFrame(data){
  if(data[1]!==255 || data[2]!==216) return false;
  const view=new DataView(data.buffer,data.byteOffset,data.byteLength);
  for(let i=3;i+8<data.length;){
    if(data[i]!==255) return false;
    const type=data[i+1], length=view.getUint16(i+2);
    if(length<2 || i+2+length>data.length) return false;
    if(type===192){
      const h=view.getUint16(i+5),w=view.getUint16(i+7);
      return w>0 && w<=1280 && h>0 && h<=1280;
    }
    if(type!==219 && type!==196 && type!==254 && (type<224 || type>239)) return false;
    i+=length+2;
  }
  return false;
}

export function androidAssistance(){
  const dialog=$('androidDialog'),canvas=$('androidScreen'),copy=$('androidCopy');
  const status=message=>{$('androidStatus').textContent=t(message);};
  let active;
  function hideCode(){
    $('androidInvite').hidden=true;
    $('androidCode').textContent='';
    copy.textContent=t('Copier le code');
  }
  function finish(message='Le client choisit le partage seul ou les gestes avec confirmation sur son téléphone. Durée maximale de 20 minutes.'){
    const ws=active;
    active=null;
    ws?.close();
    canvas.onpointerdown=canvas.onpointerup=canvas.onpointercancel=null;
    canvas.width=canvas.height=0;
    canvas.classList.remove('touch');
    dialog.classList.remove('live');
    $('androidEnd').hidden=canvas.hidden=true;
    $('androidCreate').hidden=$('androidIntro').hidden=false;
    hideCode();
    status(message);
  }
  finish();
  dialog.addEventListener('close',()=>finish());
  $('androidEnd').onclick=()=>finish('Assistance terminée.');
  copy.onclick=async()=>{
    try {await navigator.clipboard.writeText($('androidCode').textContent);copy.textContent=t('Copié');}
    catch {copy.textContent=t('Sélectionnez le code');}
  };
  $('androidCreate').onclick=()=>{
    if(active) return;
    if(!crypto.subtle || location.protocol!=='https:') return status('Ouvrez la console via HTTPS ou localhost');
    const ws=new WebSocket('wss://'+location.host+'/android/assist');
    active=ws;
    ws.binaryType='arraybuffer';
    $('androidEnd').hidden=false;
    $('androidCreate').hidden=$('androidIntro').hidden=true;
    status('Création de l’invitation…');
    const fail=()=>{if(active===ws) finish('Session interrompue. Créez un nouveau code pour réessayer.');};
    ws.onerror=ws.onclose=fail;
    let code=Array.from(crypto.getRandomValues(new Uint8Array(24)),v=>alphabet[v&31]).join('');
    ws.onopen=async()=>{
      try {
        const hash=await crypto.subtle.digest('SHA-256',bytes(label+code));
        if(active===ws) ws.send(Array.from(new Uint8Array(hash),v=>v.toString(16).padStart(2,'0')).join(''));
      } catch { fail(); }
    };

    let decrypt,encrypt,mode,frame=0,down,sending=false;
    const point=e=>{
      const r=canvas.getBoundingClientRect();
      const x=Math.round(10000*(e.clientX-r.left)/r.width),y=Math.round(10000*(e.clientY-r.top)/r.height);
      return x>=0 && x<=10000 && y>=0 && y<=10000?[x,y]:null;
    };
    canvas.onpointerdown=e=>{
      if(!canvas.classList.contains('touch') || !e.isPrimary || e.button!==0 || sending || !point(e)) return;
      down={id:e.pointerId,frame,start:point(e)};
      canvas.setPointerCapture(e.pointerId);
    };
    canvas.onpointercancel=()=>{down=null;};
    canvas.onpointerup=async e=>{
      if(!down || down.id!==e.pointerId) return;
      const action=down,end=point(e);
      down=null;
      if(!end || active!==ws || sending || frame-action.frame>8) return;
      const packet=new DataView(new ArrayBuffer(24));
      packet.setUint32(4,action.frame);
      [...action.start,...end].forEach((value,i)=>packet.setInt32(8+4*i,value));
      sending=true;
      try {
        const encrypted=await encrypt(packet.buffer);
        if(active===ws) ws.send(encrypted);
      } catch {fail();}
      finally {sending=false;}
    };

    async function receive(data){
      if(active!==ws) return;
      if(typeof data==='string'){
        const {state,id}=JSON.parse(data);
        if(state==='busy') return finish('Une assistance est déjà en cours. Réessayez plus tard.');
        if(state==='expired') return finish('Délai expiré. Créez un nouveau code.');
        if(state==='waiting' && code && /^[0-9a-f]{32}$/.test(id)){
          const base=await crypto.subtle.importKey('raw',bytes(code),'HKDF',false,['deriveKey']);
          decrypt=await channel(base,id,'frames','decrypt');
          encrypt=await channel(base,id,'gestures','encrypt');
          if(active!==ws) return;
          $('androidCode').textContent=code.match(/.{4}/g).join('-');
          code='';
          $('androidInvite').hidden=false;
          return status('Transmettez ce code au client par un canal de confiance. Il est valable 5 minutes et utilisable une seule fois.');
        }
        if(state==='connected' && decrypt){
          hideCode();
          return status('Téléphone connecté. Le client dispose de 2 minutes pour autoriser le partage.');
        }
        if((state==='touch'||state==='view') && decrypt && !mode){
          mode=state;
          return status('En attente de la première image…');
        }
        throw new Error();
      }
      if(!mode || data.byteLength>520017) throw new Error();
      const plain=new Uint8Array(await decrypt(data));
      if(plain[0]!==Number(mode==='touch') || !validFrame(plain)) throw new Error();
      const image=await createImageBitmap(new Blob([plain.subarray(1)],{type:'image/jpeg'}));
      try {
        if(active!==ws) return;
        if(Math.max(image.width,image.height)>1280) throw new Error();
        if(canvas.width!==image.width || canvas.height!==image.height){
          canvas.width=image.width;
          canvas.height=image.height;
        }
        canvas.getContext('2d').drawImage(image,0,0);
        if(++frame===1){
          canvas.hidden=false;
          dialog.classList.add('live');
          canvas.classList.toggle('touch',mode==='touch');
          status(mode==='touch'?'Cliquez ou faites glisser. Le client valide chaque geste sur son téléphone.':'Lecture seule · Le client garde la main.');
        }
      } finally {image.close();}
    }
    let queue=Promise.resolve(),pending=0;
    ws.onmessage=({data})=>{
      if(++pending>8) return fail();
      queue=queue.then(()=>receive(data)).catch(fail).finally(()=>pending--);
    };
  };
  return {close(){finish();dialog.close();}};
}
