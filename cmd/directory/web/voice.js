import {t} from './language.js';

const $=id=>document.getElementById(id);
const validSDP=sdp=>{
  const lines=sdp.split(/\r?\n/), candidates=lines.filter(line=>line.startsWith('a=candidate:'));
  return sdp.length<=16000 && sdp.startsWith('v=0\r\n') && !sdp.includes('\0') &&
    lines.filter(line=>line.startsWith('m=')).length===1 && lines.some(line=>line.startsWith('m=audio ')) &&
    sdp.includes(' opus/48000/2') && sdp.includes('a=fingerprint:sha-256 ') &&
    candidates.length>0 && candidates.every(line=>line.includes(' typ relay') && line.includes(' 127.0.0.1 '));
};

// No microphone or peer connection before the operator accepts. Closing the
// viewer also invalidates a delayed browser permission result.
export function voiceCall(ws,ice,seal,open){
  const panel=$('androidVoice'),join=$('voiceJoin'),mute=$('voiceMute'),end=$('voiceEnd');
  const volume=$('voiceVolume'),play=$('voicePlay'),remote=$('voiceRemote'),status=$('voiceState');
  let pc,stream,closed=false,sent=false,timer;
  const say=message=>{status.textContent=t(message);};
  function stop(message,notify=true){
    if(closed) return;
    closed=true;
    clearTimeout(timer);
    if(notify && ws.readyState===WebSocket.OPEN) ws.send('voice.off');
    stream?.getTracks().forEach(track=>track.stop());
    pc?.close();
    remote.pause();
    remote.srcObject=null;
    join.onclick=mute.onclick=end.onclick=play.onclick=volume.oninput=null;
    join.hidden=mute.hidden=volume.hidden=end.hidden=play.hidden=true;
    say(message);
  }
  const fail=()=>stop('Appel indisponible · Écran partagé');
  async function sendOffer(){
    if(closed || sent || pc.iceGatheringState!=='complete') return;
    sent=true;
    try {
      const offer=pc.localDescription.sdp;
      if(!validSDP(offer)) return fail();
      const packet=await seal(new TextEncoder().encode(offer));
      if(!closed) ws.send('voice.offer.'+btoa(String.fromCharCode(...new Uint8Array(packet))));
    }catch{fail();}
  }
  async function listen(){
    try {
      await remote.play();
      if(!closed) play.hidden=true;
    } catch {if(!closed) play.hidden=false;}
  }
  async function start(){
    if(closed || join.hidden) return;
    join.hidden=true;
    end.hidden=false;
    say('Autorisez le micro');
    try {
      const input=await navigator.mediaDevices.getUserMedia({video:false,audio:{
        echoCancellation:true,noiseSuppression:true,autoGainControl:true,channelCount:1
      }});
      if(closed) {input.getTracks().forEach(track=>track.stop());return;}
      stream=input;
      const mic=input.getAudioTracks()[0];
      mic.onended=fail;
      say('Connexion audio…');
      timer=setTimeout(fail,35000);
      mute.hidden=volume.hidden=false;
      mute.onclick=()=>{
        mic.enabled=!mic.enabled;
        mute.setAttribute('aria-pressed',String(!mic.enabled));
        mute.textContent=t(mic.enabled?'Couper mon micro':'Réactiver mon micro');
      };
      pc=new RTCPeerConnection({iceServers:[ice],iceTransportPolicy:'relay'});
      pc.onconnectionstatechange=()=>{
        if(closed) return;
        if(pc.connectionState==='connected') {clearTimeout(timer);say('En ligne');}
        if(['failed','disconnected','closed'].includes(pc.connectionState)) fail();
      };
      pc.ontrack=({track})=>{
        if(closed || track.kind!=='audio') return;
        remote.srcObject=new MediaStream([track]);
        listen();
      };
      pc.onicegatheringstatechange=sendOffer;
      const tx=pc.addTransceiver(mic,{direction:'sendrecv',streams:[input],sendEncodings:[{maxBitrate:48000}]});
      const opus=RTCRtpSender.getCapabilities('audio').codecs.filter(c=>c.mimeType.toLowerCase()==='audio/opus');
      if(!opus.length) return fail();
      tx.setCodecPreferences(opus);
      const offer=await pc.createOffer();
      if(!closed) await pc.setLocalDescription(offer);
      if(!closed) await sendOffer();
    }catch(error){
      if(error.name==='NotAllowedError') stop('Micro refusé · Écran partagé');
      else fail();
    }
  }
  mute.setAttribute('aria-pressed','false');
  mute.textContent=t('Couper mon micro');
  volume.value='1';
  remote.volume=1;
  volume.oninput=()=>{remote.volume=Number(volume.value);};
  join.onclick=start;
  play.onclick=listen;
  end.onclick=()=>stop('Appel terminé');
  status.textContent='';
  panel.hidden=join.hidden=false;
  return {
    async receive(data){
      if(closed) return;
      if(data==='voice.off') return stop('Appel terminé',false);
      try {
        if(!sent || !data.startsWith('voice.answer.')) return fail();
        const box=Uint8Array.from(atob(data.slice('voice.answer.'.length)),c=>c.charCodeAt(0));
        const sdp=new TextDecoder().decode(await open(box));
        if(!closed && validSDP(sdp)) await pc.setRemoteDescription({type:'answer',sdp});
        else fail();
      }catch{fail();}
    },
    close(){stop('',false);panel.hidden=true;status.textContent='';}
  };
}
