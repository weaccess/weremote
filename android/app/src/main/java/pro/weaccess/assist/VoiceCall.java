package pro.weaccess.assist;

import android.content.Context;
import android.media.AudioDeviceInfo;
import android.media.AudioManager;
import android.media.MediaRecorder;
import android.os.Build;
import java.util.Collections;
import org.json.JSONObject;
import org.webrtc.*;
import org.webrtc.audio.JavaAudioDeviceModule;
import static org.webrtc.PeerConnection.*;

// One voice offer per approved screen share. SDP travels in authenticated
// channels. Media travels only over the two session-scoped TURN allocations.
final class VoiceCall implements PeerConnection.Observer {
    private static boolean initialized;
    private final Session session;
    private PeerConnectionFactory factory;
    private JavaAudioDeviceModule module;
    private PeerConnection pc;
    private AudioSource source;
    private AudioTrack mic;
    private AudioManager audio;
    private boolean routed, speaker, connected, answered;
    boolean muted;
    private final Runnable timeout=()->fail();

    VoiceCall(Session session) {this.session=session;}

    private void post(Runnable action) {
        Session.ui.post(()->{
            if (session.call!=this || Session.active!=session) return;
            try {action.run();}
            catch(RuntimeException | LinkageError failure) {session.stopVoice(true);}
        });
    }
    private void fail() {post(()->session.stopVoice(true));}

    static boolean validOffer(String sdp) {
        int media=0, relays=0;
        if (!sdp.startsWith("v=0\r\n") || sdp.length()>16000 || sdp.indexOf('\0')>=0) return false;
        for (String line:sdp.split("\n")) {
            if (line.startsWith("m=")) {
                if (!line.startsWith("m=audio ")) return false;
                media++;
            }
            if (line.startsWith("a=candidate:")) {
                if (!line.contains(" typ relay") || !line.contains(" 127.0.0.1 ")) return false;
                relays++;
            }
        }
        return media==1 && relays>0 && sdp.contains(" opus/48000/2") && sdp.contains("a=fingerprint:sha-256 ");
    }

    void start(Context context,JSONObject ice,String offer) throws Exception {
        String uri=ice.getString("urls");
        if (!validOffer(offer) || !uri.matches("turns:[A-Za-z0-9.-]+:[0-9]{1,5}\\?transport=tcp"))
            throw new IllegalArgumentException();
        if (!initialized) {
            PeerConnectionFactory.initialize(PeerConnectionFactory.InitializationOptions.builder(context)
                .setEnableInternalTracer(false).createInitializationOptions());
            initialized=true;
        }
        session.voiceChanged("Connexion audio · Micro autorisé");
        Session.ui.postDelayed(timeout,25000);
        module=JavaAudioDeviceModule.builder(context)
            .setAudioSource(MediaRecorder.AudioSource.VOICE_COMMUNICATION)
            .setUseHardwareAcousticEchoCanceler(JavaAudioDeviceModule.isBuiltInAcousticEchoCancelerSupported())
            .setUseHardwareNoiseSuppressor(JavaAudioDeviceModule.isBuiltInNoiseSuppressorSupported())
            .setAudioRecordErrorCallback(new JavaAudioDeviceModule.AudioRecordErrorCallback() {
                public void onWebRtcAudioRecordInitError(String message) {fail();}
                public void onWebRtcAudioRecordStartError(JavaAudioDeviceModule.AudioRecordStartErrorCode code,String message) {fail();}
                public void onWebRtcAudioRecordError(String message) {fail();}
            }).createAudioDeviceModule();
        factory=PeerConnectionFactory.builder().setAudioDeviceModule(module).createPeerConnectionFactory();
        IceServer server=IceServer.builder(uri).setUsername(ice.getString("username"))
            .setPassword(ice.getString("credential")).createIceServer();
        RTCConfiguration config=new RTCConfiguration(Collections.singletonList(server));
        config.iceTransportsType=IceTransportsType.RELAY;
        config.sdpSemantics=SdpSemantics.UNIFIED_PLAN;
        pc=factory.createPeerConnection(config,this);
        if (pc==null) throw new IllegalStateException();
        source=factory.createAudioSource(new MediaConstraints());
        mic=factory.createAudioTrack("voice",source);
        pc.addTrack(mic,Collections.singletonList("call"));
        route(context.getSystemService(AudioManager.class));
        pc.setRemoteDescription(new Step(){
            @Override public void onSetSuccess() {
                post(()->pc.createAnswer(new Step(){
                    @Override public void onCreateSuccess(SessionDescription result) {
                        post(()->pc.setLocalDescription(new Step(),result));
                    }
                },new MediaConstraints()));
            }
        },new SessionDescription(SessionDescription.Type.OFFER,offer));
    }
    // Leave headsets and existing speaker choices alone.
    private void route(AudioManager manager) {
        if (manager.getMode()!=AudioManager.MODE_NORMAL) return;
        audio=manager;
        audio.setMode(AudioManager.MODE_IN_COMMUNICATION);
        if (Build.VERSION.SDK_INT>=31) {
            AudioDeviceInfo current=audio.getCommunicationDevice();
            if (current!=null && current.getType()==AudioDeviceInfo.TYPE_BUILTIN_EARPIECE) {
                for (AudioDeviceInfo device:audio.getAvailableCommunicationDevices())
                    if (device.getType()==AudioDeviceInfo.TYPE_BUILTIN_SPEAKER)
                        routed=audio.setCommunicationDevice(device);
            }
        } else if (!audio.isSpeakerphoneOn() && !audio.isWiredHeadsetOn() && !audio.isBluetoothScoOn()) {
            audio.setSpeakerphoneOn(true);
            speaker=true;
        }
    }
    private class Step implements SdpObserver {
        public void onCreateSuccess(SessionDescription result) {}
        public void onSetSuccess() {}
        public void onCreateFailure(String error) {fail();}
        public void onSetFailure(String error) {fail();}
    }
    public void onIceGatheringChange(IceGatheringState state) {
        if (state!=IceGatheringState.COMPLETE) return;
        post(()->{
            if (answered) return;
            String answer=pc.getLocalDescription().description;
            if (!validOffer(answer)) {fail();return;}
            answered=true;
            pc.setBitrate(null,32000,48000);
            session.answer(answer);
        });
    }
    public void onConnectionChange(PeerConnectionState state) {
        post(()->{
            if (state==PeerConnectionState.CONNECTED) {
                connected=true;
                Session.ui.removeCallbacks(timeout);
                update();
            } else if (state==PeerConnectionState.FAILED || state==PeerConnectionState.CLOSED ||
                       state==PeerConnectionState.DISCONNECTED) session.stopVoice(true);
        });
    }
    private void update() {
        session.voiceChanged(muted?"Micro coupé":connected?"Appel en cours · Micro actif":"Connexion audio · Micro autorisé");
    }
    void toggleMute() {
        if (mic==null) return;
        muted=!muted;
        mic.setEnabled(!muted);
        pc.setAudioRecording(!muted);
        update();
    }
    void close() {
        Session.ui.removeCallbacks(timeout);
        if (pc!=null) pc.dispose();
        if (mic!=null) mic.dispose();
        if (source!=null) source.dispose();
        if (factory!=null) factory.dispose();
        if (module!=null) module.release();
        if (audio!=null) {
            if (Build.VERSION.SDK_INT>=31 && routed) audio.clearCommunicationDevice();
            if (speaker) audio.setSpeakerphoneOn(false);
            if (audio.getMode()==AudioManager.MODE_IN_COMMUNICATION) audio.setMode(AudioManager.MODE_NORMAL);
        }
    }
    public void onSignalingChange(SignalingState state) {}
    public void onIceConnectionChange(IceConnectionState state) {}
    public void onIceConnectionReceivingChange(boolean receiving) {}
    public void onIceCandidate(IceCandidate candidate) {}
    public void onIceCandidatesRemoved(IceCandidate[] candidates) {}
    public void onAddStream(MediaStream stream) {}
    public void onRemoveStream(MediaStream stream) {}
    public void onDataChannel(DataChannel data) {fail();}
    public void onRenegotiationNeeded() {}
}
