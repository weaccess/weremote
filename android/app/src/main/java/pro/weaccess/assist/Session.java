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
    private Channel frames, gestures, feedback, pointers;
    boolean guide;
    GuideActivity guideWindow;
    private long lastPoint;
    private final boolean guest;
    final boolean anonymous;
    private final long[] sent=new long[256];
    private volatile long latest, ackAt, roundTrip=-1;
    volatile boolean slow;
    volatile VideoStream stream;
    boolean hevc;
    int width,height,rotation;
    String target="", targetLabel="";
    volatile long controllableAfter=Long.MAX_VALUE;
    volatile boolean sharing, touch;
    String identity;
    private final Runnable timeout=()->end("Délai expiré. Demandez un nouveau code.");
    private static final OkHttpClient client=new OkHttpClient.Builder()
        .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
        .connectTimeout(10,TimeUnit.SECONDS).pingInterval(5,TimeUnit.SECONDS).build();

    Session(SupportActivity owner,String code) throws Exception {
        this(owner,code,client,null);
    }
    boolean registered() {return expectedTenant!=null;}
    Session(Context owner,String code,WebSocket.Factory transport,String tenant) throws Exception {
        this(owner,code,transport,tenant,null,false);
    }
    static void guest(SupportActivity owner,String id,String grant,boolean anonymous) throws Exception {
        if (active!=null) throw new IllegalStateException();
        new Session(owner,grant,client,null,id,anonymous);
    }
    private Session(Context owner,String code,WebSocket.Factory transport,String tenant,String guestID,boolean anonymous) throws Exception {
        this.anonymous=anonymous;
        expectedTenant=tenant;
        guest=guestID!=null;
        app=owner.getApplicationContext();
        screen=new WeakReference<>(owner instanceof SupportActivity?(SupportActivity)owner:null);
        Request.Builder request=new Request.Builder().url("wss://"+BuildConfig.DIRECTORY_HOST+
            (guestID==null?"/v1/android/assist":"/v1/guest/android/assist"))
            .header("Authorization","Bearer "+(guestID==null?Channel.proof(code):code));
        if (guestID!=null) request.header("X-WeRemote-Request",guestID).header("X-WeRemote-Guest","1");
        if (guestID!=null || Channel.shortCode(code)) {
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
            try {
                if (identity!=null || text.length()>1024) throw new IllegalStateException();
                JSONObject peer=new JSONObject(text);
                if (guest!=peer.optBoolean("guest") || anonymous!=peer.optBoolean("anonymous") ||
                        (expectedTenant!=null && !expectedTenant.equals(peer.getString("organization"))))
                    throw new IllegalStateException();
                String id=peer.getString("id");
                if (pairing!=null) {
                    secret=DirectoryClient.sessionCode(pairing,peer.getString("peer"));
                    pairing=null;
                }
                frames=new Channel(secret,id,"frames");
                gestures=new Channel(secret,id,"gestures");
                feedback=new Channel(secret,id,"feedback");
                guide=peer.optBoolean("guide");
                if (guide) pointers=new Channel(secret,id,"pointers");
                hevc=peer.getBoolean("hevc");
                secret=null;
                identity=anonymous?"Technicien invité · identité non vérifiée":
                    (guest?"Assistance ponctuelle":peer.getString("organization"))+" · "+peer.getString("operator");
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
            if (guide && !touch && data.size()==28) {
                ByteBuffer b=ByteBuffer.wrap(pointers.next(Cipher.DECRYPT_MODE,data.toByteArray()));
                long frame=b.getLong();
                int x=b.getShort()&65535,y=b.getShort()&65535;
                if (x>10000 || y>10000 || frame<1 || frame>latest) throw new IllegalArgumentException();
                ui.post(()->{
                    long now=SystemClock.elapsedRealtime();
                    if (active!=this || !sharing || touch || now-lastPoint<400 || latest-frame>=sent.length ||
                            now-sent[(int)frame&255]>5000) return;
                    lastPoint=now;
                    if (guideWindow!=null) guideWindow.point(x,y);
                    else android.widget.Toast.makeText(app,"WeRemote · "+GuideActivity.region(x,y),
                        android.widget.Toast.LENGTH_SHORT).show();
                });
                return;
            }
            if (!touch || data.size()!=40) throw new IllegalStateException();
            ByteBuffer input=ByteBuffer.wrap(gestures.next(Cipher.DECRYPT_MODE,data.toByteArray()));
            long frame=input.getLong();
            int[] points={input.getInt(),input.getInt(),input.getInt(),input.getInt()};
            for (int p:points) if (p<0 || p>10000) throw new IllegalArgumentException();
            ui.post(()->{
                if (active!=this || !sharing || !touch || frame<=0 || frame>latest || latest-frame>=sent.length) return;
                long stamp=sent[(int)frame&255];
                if (TouchService.current!=null && stamp>=controllableAfter && SystemClock.elapsedRealtime()-stamp<1500)
                    TouchService.current.apply(this,points);
            });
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
        if (!ws.send(touch?"touch":guide?"guide":"view")) { end("Connexion indisponible."); return; }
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
    boolean controllable() {
        return touch && sharing && SystemClock.elapsedRealtime()>=controllableAfter;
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
        if (TouchService.current!=null) TouchService.current.finishSession();
        app.stopService(new Intent(app,ShareService.class));
        SupportActivity owner=screen.get();
        if (owner!=null && !owner.isDestroyed()) owner.ended(message);
        screen.clear();
        PhoneDirectory.get(app).sessionEnded();
    }
}
