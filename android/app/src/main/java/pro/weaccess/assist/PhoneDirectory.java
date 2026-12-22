package pro.weaccess.assist;

import android.app.AlertDialog;
import android.content.Context;
import android.content.SharedPreferences;
import android.view.View;
import android.widget.Button;
import android.widget.TextView;
import java.security.KeyPair;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;

// Presence is sent only while the support screen is in the foreground.
// No background worker, boot receiver or permission to resume sharing.
final class PhoneDirectory {
    private static final ExecutorService io=Executors.newSingleThreadExecutor();
    private final SupportActivity owner;
    private final SharedPreferences prefs;
    private final Button unlink;
    private final TextView status;
    private final View[] inputs;
    private DirectoryClient client;
    private KeyPair key;
    private boolean foreground,busy;
    private int generation;
    private final Runnable tick=this::poll;

    PhoneDirectory(SupportActivity owner,Button unlink,TextView status,View... inputs) {
        this.owner=owner;
        this.unlink=unlink;
        this.status=status;
        this.inputs=inputs;
        this.prefs=owner.getSharedPreferences("directory",Context.MODE_PRIVATE);
        unlink.setOnClickListener(v->new AlertDialog.Builder(owner)
            .setTitle("Retirer ce téléphone de l’annuaire ?")
            .setMessage("La connexion sera révoquée. Une nouvelle invitation sera nécessaire.")
            .setNegativeButton("Annuler",null)
            .setPositiveButton("Retirer",(d,w)->remove()).show());
    }
    private boolean linked() {return prefs.getBoolean("linked",false);}
    private void linked(boolean value) {
        prefs.edit().putBoolean("linked",value).apply();
    }
    void render() {
        boolean idle=Session.active==null;
        unlink.setVisibility(idle && linked()?View.VISIBLE:View.GONE);
        unlink.setEnabled(!busy);
        for (View input:inputs) {
            input.setVisibility(idle && !linked()?View.VISIBLE:View.GONE);
            input.setEnabled(!busy);
        }
    }
    void resumed() {foreground=true;schedule(0);}
    void paused() {
        foreground=false;
        generation++;
        Session.ui.removeCallbacks(tick);
        key=null;
    }
    void schedule(long ms) {
        render();
        Session.ui.removeCallbacks(tick);
        if (foreground && linked() && Session.active==null && !busy) Session.ui.postDelayed(tick,ms);
    }
    private interface Job {JSONObject run() throws Exception;}
    private interface Result {void accept(JSONObject result) throws Exception;}
    private void execute(Job job,Result result,boolean polling) {
        if (busy || Session.active!=null) return;
        busy=true;
        render();
        int epoch=generation;
        io.execute(()->{
            JSONObject response=null;
            int error=0;
            try { response=job.run(); }
            catch(DirectoryClient.Refused e) {error=e.status;}
            catch(Exception e) {error=-1;}
            final int failure=error;
            final JSONObject data=response;
            Session.ui.post(()->{
                busy=false;
                if (owner.isDestroyed() || owner.isFinishing()) return;
                render();
                if (polling && (epoch!=generation || !foreground)) {schedule(0);return;}
                if (failure==410 && linked()) {reset("Téléphone retiré ou inscription expirée.");return;}
                if (failure!=0) {
                    status.setText(failure==429?"Trop de tentatives. Patientez une minute.":
                        !linked() && failure==403?"Code incorrect, utilisé ou expiré.":
                        "Annuaire indisponible. Vérifiez la connexion et la version du serveur.");
                    schedule(failure==429?60000:12000);
                    return;
                }
                try {result.accept(data);}
                catch(Exception invalid) {status.setText("Réponse incorrecte de l’annuaire.");schedule(10000);}
            });
        });
    }
    private DirectoryClient transport(boolean create) throws Exception {
        if (client==null) client=new DirectoryClient(create);
        return client;
    }
    void preview(String code) {
        if (linked()) return;
        status.setText("Vérification de l’organisation…");
        execute(()->transport(true).preview(DirectoryClient.proof(code)),data->{
            if (!foreground) return;
            String organization=data.getString("organization");
            String operator=data.getString("operator");
            status.setText("Vérifiez votre interlocuteur avant de confirmer.");
            new AlertDialog.Builder(owner)
                .setTitle("Inscrire ce téléphone dans "+organization+" ?")
                .setMessage("Invitation de "+operator+"\n"+data.optString("alias")+
                    "\n\nL’organisation verra le modèle et la disponibilité de ce téléphone. "+
                    "Chaque partage exigera votre accord. Vous pouvez retirer le téléphone à tout moment.")
                .setNegativeButton("Annuler",null)
                .setPositiveButton("Inscrire",(d,w)->enroll(code)).show();
        },false);
    }
    private void enroll(String code) {
        status.setText("Inscription en cours…");
        // Recover via the certificate if the server commits but the response is lost.
        linked(true);
        execute(()->transport(true).enroll(DirectoryClient.proof(code)),data->{
            status.setText("Inscrit dans "+data.getString("organization"));
            schedule(0);
        },false);
    }
    private void poll() {
        if (!foreground || !linked() || Session.active!=null) return;
        KeyPair current=key;
        final KeyPair[] offer={current};
        execute(()->{
            if (offer[0]==null) offer[0]=DirectoryClient.offer();
            return transport(false).ready(offer[0]);
        },data->{
            String tenant=data.getString("organization");
            key=offer[0];
            String peer=data.optString("peer","");
            if (!peer.isEmpty()) {
                String token=DirectoryClient.sessionCode(key,peer);
                key=null;
                new Session(owner,token,client.http,tenant);
                owner.joining();
                return;
            }
            status.setText("En ligne · "+tenant+"\nGardez WeRemote ouvert pour recevoir une demande d’assistance.");
            schedule(5000);
        },true);
    }
    private void remove() {
        Session.ui.removeCallbacks(tick);
        execute(()->{transport(false).unlink();return new JSONObject();},
            data->reset("Téléphone retiré."),false);
    }
    private void reset(String message) {
        linked(false);
        key=null;
        DirectoryClient previous=client;
        client=null;
        io.execute(()->{
            if (previous!=null) previous.http.connectionPool().evictAll();
            try {DirectoryClient.forget();} catch(Exception ignored) { /* revoked by controller */ }
        });
        status.setText(message);
        render();
    }
}
