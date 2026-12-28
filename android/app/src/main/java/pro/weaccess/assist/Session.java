package pro.weaccess.assist;

import android.content.Context;
import android.content.Intent;
import android.os.Handler;
import android.os.Looper;
import android.os.SystemClock;
import java.lang.ref.WeakReference;
import java.nio.ByteBuffer;
import java.security.KeyPair;
import java.util.Base64;
import java.util.concurrent.TimeUnit;
import javax.crypto.Cipher;
import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.Response;
import okhttp3.WebSocket;
import okhttp3.WebSocketListener;
import okio.ByteString;
import org.json.JSONObject;

final class Session extends WebSocketListener {
    static final Handler ui=new Handler(Looper.getMainLooper());
    static volatile Session active;
    private final Context app;
    WeakReference<SupportActivity> screen;
    private String secret;
    private KeyPair pairing;
    private final String expectedTenant;
    private final WebSocket ws;
    private Channel frames, feedback, pointers, voiceOffer, voiceAnswer;
    boolean voiceAvailable, audio;
    String voiceStatus;
    private JSONObject relay;
    VoiceCall call;
    ShareService service;
    boolean guide;
    GuideActivity guideWindow;
    private long lastPoint;
    private final long[] sent=new long[256];
    private volatile long latest, ackAt, roundTrip=-1;
    volatile boolean slow;
    volatile VideoStream stream;
    boolean hevc;
    int width,height,rotation;
    volatile boolean sharing;
    String identity;
    private final Runnable timeout=()->end("Délai expiré. Demandez un nouveau code.");
    private static final OkHttpClient client=new OkHttpClient.Builder()
        .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
        .connectTimeout(10,TimeUnit.SECONDS).pingInterval(5,TimeUnit.SECONDS).build();

    Session(SupportActivity owner,String code,String server) throws Exception {
        this(owner,code,client,null,server);
    }
    boolean registered() {return expectedTenant!=null;}
    Session(Context owner,String code,WebSocket.Factory transport,String tenant,String server) throws Exception {
        expectedTenant=tenant;
        app=owner.getApplicationContext();
        screen=new WeakReference<>(owner instanceof SupportActivity?(SupportActivity)owner:null);
        Request.Builder request=new Request.Builder().url(Enrollment.socket(server))
            .header("Authorization","Bearer "+Channel.proof(code));
        if (Channel.shortCode(code)) {
            // A short code locates the invitation only. Never use it as a media key.
            if (tenant!=null) throw new IllegalArgumentException();
            pairing=DirectoryClient.offer();
            request.header("X-WeRemote-Key",Base64.getEncoder().encodeToString(pairing.getPublic().getEncoded()));
        } else secret=code;
        ws=transport.newWebSocket(request.build(),this);
        active=this;
        ui.postDelayed(timeout,120000);
    }
    @Override public void onMessage(WebSocket socket,String text) {
        ui.post(()->{
            if (active!=this) return;
            if (identity!=null && sharing) {
                if (audio) voiceSignal(text);
                return;
            }
            try {
                if (identity!=null || text.length()>1024) throw new IllegalStateException();
                JSONObject peer=new JSONObject(text);
                String organization=peer.getString("organization");
                String operator=peer.getString("operator");
                if (organization.isEmpty() || (expectedTenant!=null && !expectedTenant.equals(organization)) ||
                        operator.length()>254 || !operator.matches("[!-~]+@[a-zA-Z0-9.-]+"))
                    throw new IllegalStateException();
                String id=peer.getString("id");
                if (pairing!=null) {
                    secret=DirectoryClient.sessionCode(pairing,peer.getString("peer"));
                    pairing=null;
                }
                frames=new Channel(secret,id,"frames");
                voiceAvailable=peer.optBoolean("voice");
                if (voiceAvailable) {
                    voiceOffer=new Channel(secret,id,"voice-offer");
                    voiceAnswer=new Channel(secret,id,"voice-answer");
                }
                feedback=new Channel(secret,id,"feedback");
                guide=peer.optBoolean("guide");
                if (guide) pointers=new Channel(secret,id,"pointers");
                hevc=peer.getBoolean("hevc");
                secret=null;
                identity="Technicien · "+operator+"\nOrganisation · "+organization;
                SupportActivity owner=screen.get();
                if (registered()) PhoneDirectory.get(app).incoming(this);
                else if (owner==null) end("Assistance annulée.");
                else owner.showPeer(this);
            } catch(Exception e) { end("Invitation non valide."); }
        });
    }
    @Override public void onMessage(WebSocket socket,ByteString data) {
        try {
            if (active!=this || !sharing) throw new IllegalStateException();
            if (data.size()==25) {
                ByteBuffer message=ByteBuffer.wrap(feedback.next(Cipher.DECRYPT_MODE,data.toByteArray()));
                long frame=message.getLong();
                int state=message.get()&255;
                if (frame<1 || frame>latest || state>2) throw new IllegalStateException();
                if (state==2) {
                    if (hevc && stream!=null) stream.fallback();
                    return;
                }
                long now=SystemClock.elapsedRealtime();
                if (latest-frame<sent.length) {
                    roundTrip=Math.max(0,now-sent[(int)frame&255]);
                    ackAt=now;
                    slow=state==1;
                }
                return;
            }
            if (guide && data.size()==28) {
                ByteBuffer b=ByteBuffer.wrap(pointers.next(Cipher.DECRYPT_MODE,data.toByteArray()));
                long frame=b.getLong();
                int x=b.getShort()&65535,y=b.getShort()&65535;
                if (x>10000 || y>10000 || frame<1 || frame>latest) throw new IllegalArgumentException();
                ui.post(()->{
                    long now=SystemClock.elapsedRealtime();
                    if (active!=this || !sharing || now-lastPoint<400 || latest-frame>=sent.length ||
                            now-sent[(int)frame&255]>5000) return;
                    lastPoint=now;
                    if (guideWindow!=null) guideWindow.point(x,y);
                    else android.widget.Toast.makeText(app,"WeRemote · "+GuideActivity.region(x,y),
                        android.widget.Toast.LENGTH_SHORT).show();
                });
                return;
            }
            throw new IllegalStateException();
        } catch(Exception e) { ui.post(()->end("Commande refusée.")); }
    }
    @Override public void onFailure(WebSocket socket,Throwable failure,Response response) {
        ui.post(()->end("Connexion interrompue ou code invalide. Demandez une nouvelle invitation."));
    }
    @Override public void onClosing(WebSocket socket,int code,String reason) {
        ui.post(()->end("Le support a terminé la session."));
    }
    void start() {
        ui.removeCallbacks(timeout);
        ui.postDelayed(timeout,20*60*1000);
        ackAt=SystemClock.elapsedRealtime();
        sharing=true;
        if (audio) voiceStatus="Appel proposé · En attente du technicien";
        if (!ws.send(audio?"talk":guide?"guide":"view")) { end("Connexion indisponible."); return; }
        SupportActivity owner=screen.get();
        if (owner!=null) owner.running();
    }
    long queued() {return ws.queueSize();}
    boolean feedbackLost(long now) {
        // A static screen may stop producing buffers. Only treat missing
        // decoder feedback as a fault when there is video in flight.
        long n=latest;
        return now-ackAt>12_000 && (n==0 || sent[(int)n&255]-ackAt>12_000);
    }
    long delay(long now) {
        long n=latest;
        if (n==0) return -1;
        long since=now-ackAt;
        return since>600 && sent[(int)n&255]>ackAt?since:roundTrip;
    }
    private void voiceSignal(String text) {
        try {
            if (text.equals("voice.off")) {stopVoice(false);return;}
            if (text.length()>24000) throw new IllegalArgumentException();
            if (relay==null) {
                JSONObject start=new JSONObject(text);
                if (!"voice".equals(start.getString("state"))) throw new IllegalArgumentException();
                relay=start.getJSONObject("ice");
                return;
            }
            if (!text.startsWith("voice.offer.") || call!=null) throw new IllegalStateException();
            byte[] box=Base64.getDecoder().decode(text.substring("voice.offer.".length()));
            String sdp=new String(voiceOffer.next(Cipher.DECRYPT_MODE,box),java.nio.charset.StandardCharsets.UTF_8);
            call=new VoiceCall(this);
            call.start(app,relay,sdp);
        } catch(Exception | LinkageError unavailable) {stopVoice(true);}
    }
    void answer(String sdp) {
        try {
            byte[] box=voiceAnswer.next(Cipher.ENCRYPT_MODE,sdp.getBytes(java.nio.charset.StandardCharsets.UTF_8));
            if (ws.send("voice.answer."+Base64.getEncoder().encodeToString(box))) return;
        } catch(Exception unavailable) { /* video is independent */ }
        stopVoice(true);
    }
    void voiceChanged(String status) {
        voiceStatus=status;
        if (service!=null) service.voiceChanged();
        SupportActivity owner=screen.get();
        if (owner!=null) owner.voiceState();
    }
    void stopVoice(boolean notify) {
        if (!audio) return;
        audio=false;
        if (notify && sharing) ws.send("voice.off");
        VoiceCall old=call;
        call=null;
        if (old!=null) old.close();
        relay=null;
        voiceOffer=voiceAnswer=null;
        if (sharing) voiceChanged("Appel terminé · Le partage d’écran continue");
    }
    void send(byte[] packet,long now) throws Exception {
        if (active!=this || !sharing) return;
        byte[] sealed=frames.next(Cipher.ENCRYPT_MODE,packet);
        sent[(int)frames.count()&255]=now;
        latest=frames.count();
        if (!ws.send(ByteString.of(sealed))) ui.post(()->end("Envoi interrompu."));
    }
    void end(String message) {
        if (active!=this) return;
        active=null;
        secret=null;
        pairing=null;
        sharing=false;
        ui.removeCallbacks(timeout);
        ws.cancel();
        if (guideWindow!=null) {guideWindow.finish();guideWindow=null;}
        stopVoice(false);
        service=null;
        app.stopService(new Intent(app,ShareService.class));
        SupportActivity owner=screen.get();
        if (owner!=null && !owner.isDestroyed()) owner.ended(message);
        screen.clear();
        PhoneDirectory.get(app).sessionEnded();
    }
}
