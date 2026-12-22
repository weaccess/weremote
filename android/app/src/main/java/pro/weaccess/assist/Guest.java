package pro.weaccess.assist;

import android.os.SystemClock;
import java.io.IOException;
import java.util.concurrent.TimeUnit;
import okhttp3.Call;
import okhttp3.Callback;
import okhttp3.OkHttpClient;
import okhttp3.Request;
import okhttp3.RequestBody;
import okhttp3.Response;

// A short number is shown locally. Only the app keeps the separate random
// credential used for polling and pairing. Nothing enters AndroidKeyStore.
final class Guest {
    private static final OkHttpClient client=new OkHttpClient.Builder()
        .callTimeout(10,TimeUnit.SECONDS).followRedirects(false).followSslRedirects(false)
        .retryOnConnectionFailure(false).build();
    private static final String ROOT="https://"+BuildConfig.DIRECTORY_HOST+"/v1/guest/";
    private final SupportActivity owner;
    private final long deadline=SystemClock.elapsedRealtime()+300000;
    private String id="",grant="";
    private boolean closed,anonymous;
    private String invitation;
    private final Runnable tick=()->request("status");

    Guest(SupportActivity activity) {owner=activity;}
    void start() {request("android");}
    void join(String digits) {
        if (!digits.matches("[0-9]{8}")) throw new IllegalArgumentException();
        anonymous=true;
        invitation=digits;
        request("join/android");
        invitation=null;
    }
    private Request build(String action) {
        Request.Builder r=new Request.Builder().url(ROOT+action)
            .post(RequestBody.create(new byte[0],null)).header("X-WeRemote-Guest","1");
        if (invitation!=null) r.header("X-WeRemote-Code",invitation);
        if (!id.isEmpty()) r.header("X-WeRemote-Request",id).header("X-WeRemote-Grant",grant);
        return r.build();
    }
    private void request(String action) {
        if (closed) return;
        if (deadline<=SystemClock.elapsedRealtime()) {cancel("Code expiré.");return;}
        client.newCall(build(action)).enqueue(new Callback() {
            @Override public void onFailure(Call call,IOException error) {
                Session.ui.post(()->{if (!closed) cancel("Assistance indisponible. Vérifiez la connexion.");});
            }
            @Override public void onResponse(Call call,Response response) {
                try (Response r=response) {
                    Session.ui.post(()->reply(r.code(),r.headers()));
                }
            }
        });
    }
    private void reply(int status,okhttp3.Headers h) {
        if (status!=204) {
            if (!closed) cancel(status==429?"Trop de demandes. Réessayez plus tard.":
                id.isEmpty() && anonymous?"Code incorrect ou expiré. Vérifiez les huit chiffres avec le technicien.":
                id.isEmpty()?"L’assistance est indisponible sur ce serveur.":"Code expiré ou demande annulée.");
            return;
        }
        try {
            if (id.isEmpty()) {
                String ref=h.get("X-WeRemote-Request"),token=h.get("X-WeRemote-Grant"),code=h.get("X-WeRemote-Code");
                if (!ref.matches("[a-f0-9]{32}") || !token.matches("[a-f0-9]{64}") ||
                        (anonymous ? !"waiting".equals(h.get("X-WeRemote-State")) : !Channel.shortCode(code))) throw new IOException();
                id=ref;
                grant=token;
                if (closed) {withdraw();return;}
                if (!anonymous) owner.guestCode(code.substring(0,3)+" "+code.substring(3,6)+" "+code.substring(6));
            } else if (closed) return;
            else if ("ready".equals(h.get("X-WeRemote-State"))) {
                Session.guest(owner,id,grant,anonymous);
                closed=true;
                grant="";
                owner.guestJoined();
                return;
            } else if (!"waiting".equals(h.get("X-WeRemote-State"))) throw new IOException();
            Session.ui.postDelayed(tick,1600);
        } catch(Exception invalid) {if (!closed) cancel("Invitation incorrecte ou expirée.");}
    }
    private void withdraw() {
        if (grant.isEmpty()) return;
        client.newCall(build("end")).enqueue(new Callback(){
            @Override public void onResponse(Call call,Response response) {response.close();}
            @Override public void onFailure(Call call,IOException error) { /* bounded lease */ }
        });
        grant="";
    }
    void cancel(String reason) {
        if (closed) return;
        closed=true;
        Session.ui.removeCallbacks(tick);
        withdraw();
        owner.guestEnded(reason);
    }
}
