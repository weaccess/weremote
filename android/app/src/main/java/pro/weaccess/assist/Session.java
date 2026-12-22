package pro.weaccess.assist;

import android.content.Context;
import android.content.Intent;
import android.os.Handler;
import android.os.Looper;
import java.lang.ref.WeakReference;
import java.nio.ByteBuffer;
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
    private final WebSocket ws;
    private Channel frames, gestures;
    volatile long latest;
    volatile boolean sharing, touch;
    String identity;
    private final Runnable timeout=()->end("Délai expiré. Demandez un nouveau code.");
    private static final OkHttpClient client=new OkHttpClient.Builder()
        .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
        .connectTimeout(10,TimeUnit.SECONDS).pingInterval(5,TimeUnit.SECONDS).build();

    Session(SupportActivity owner,String code) throws Exception {
        app=owner.getApplicationContext();
        screen=new WeakReference<>(owner);
        secret=code;
        Request request=new Request.Builder().url("wss://"+BuildConfig.DIRECTORY_HOST+"/v1/android/assist")
            .header("Authorization","Bearer "+Channel.proof(code)).build();
        ws=client.newWebSocket(request,this);
        active=this;
        ui.postDelayed(timeout,120000);
    }
    @Override public void onMessage(WebSocket socket,String text) {
        ui.post(()->{
            if (active!=this) return;
            try {
                if (identity!=null || text.length()>1024) throw new IllegalStateException();
                JSONObject peer=new JSONObject(text);
                String id=peer.getString("id");
                frames=new Channel(secret,id,"frames");
                gestures=new Channel(secret,id,"gestures");
                secret=null;
                identity=peer.getString("organization")+" · "+peer.getString("operator");
                SupportActivity owner=screen.get();
                if (owner==null) end("Assistance annulée.");
                else owner.showPeer(this);
            } catch(Exception e) { end("Invitation non valide."); }
        });
    }
    @Override public void onMessage(WebSocket socket,ByteString data) {
        try {
            if (active!=this || !sharing || !touch || data.size()!=40) throw new IllegalStateException();
            ByteBuffer input=ByteBuffer.wrap(gestures.next(Cipher.DECRYPT_MODE,data.toByteArray()));
            long frame=input.getLong();
            int[] points={input.getInt(),input.getInt(),input.getInt(),input.getInt()};
            for (int p:points) if (p<0 || p>10000) throw new IllegalArgumentException();
            ui.post(()->{
                if (active==this && touch && frame>0 && frame<=latest && latest-frame<=8 && TouchService.current!=null)
                    TouchService.current.propose(this,points);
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
        sharing=true;
        if (!ws.send(touch?"touch":"view")) { end("Connexion indisponible."); return; }
        SupportActivity owner=screen.get();
        if (owner!=null) owner.running();
    }
    boolean writable() { return active==this && sharing && ws.queueSize()<256*1024; }
    void send(byte[] jpeg) throws Exception {
        if (!writable() || jpeg.length>520000) return;
        byte[] bytes=ByteBuffer.allocate(1+jpeg.length).put((byte)(touch?1:0)).put(jpeg).array();
        byte[] sealed=frames.next(Cipher.ENCRYPT_MODE,bytes);
        latest=frames.count();
        if (!ws.send(ByteString.of(sealed))) ui.post(()->end("Envoi interrompu."));
    }
    void end(String message) {
        if (active!=this) return;
        active=null;
        secret=null;
        sharing=false;
        ui.removeCallbacks(timeout);
        ws.cancel();
        if (TouchService.current!=null) TouchService.current.finishSession();
        app.stopService(new Intent(app,ShareService.class));
        SupportActivity owner=screen.get();
        if (owner!=null) owner.ended(message);
        screen.clear();
    }
}
