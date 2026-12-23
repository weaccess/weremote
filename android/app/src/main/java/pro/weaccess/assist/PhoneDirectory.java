package pro.weaccess.assist;

import android.app.AlertDialog;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.view.WindowManager;
import android.os.SystemClock;
import java.time.Instant;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.security.KeyPair;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;

// One poller and one ephemeral offer per installation. The activity and the
// optional, visible availability service take turns keeping it alive.
final class PhoneDirectory {
    private static PhoneDirectory instance;
    static PhoneDirectory get(Context context) {
        if (instance==null) instance=new PhoneDirectory(context.getApplicationContext());
        return instance;
    }
    private final ExecutorService io=Executors.newSingleThreadExecutor();
    private final Context app;
    private final SharedPreferences prefs;
    private SupportActivity owner;
    private AvailabilityService service;
    private DirectoryClient client;
    final CloudAlerts alerts;
    private KeyPair key;
    private boolean busy, enrolling;
    private int generation;
    private long retryNotBefore;
    private final Runnable tick=this::poll;

    private PhoneDirectory(Context app) {
        this.app=app;
        prefs=app.getSharedPreferences("directory",Context.MODE_PRIVATE);
        alerts=new CloudAlerts(app,this::render);
    }
    boolean linked() {return prefs.getBoolean("linked",false);}
    // A linked 0.7 installation predates the server field. Never apply the
    // currently scanned host to an existing identity.
    String server() {return prefs.getString("server",BuildConfig.DIRECTORY_HOST);}
    boolean background() {return linked() && prefs.getBoolean("background",false);}
    boolean listening() {return service!=null && background();}
    boolean resumeAfterBoot() {return background() && prefs.getBoolean("resumeAfterBoot",false);}
    void resumeAfterBoot(boolean enable) {
        prefs.edit().putBoolean("resumeAfterBoot",enable && background()).apply();
        render();
    }
    void render() {
        if (owner!=null) owner.directoryState(linked(),busy,background());
    }
    private void status(String message) {
        if (owner!=null && Session.active==null) owner.directoryStatus(message);
    }
    void resumed(SupportActivity activity) {
        owner=activity;
        AvailabilityService.dismissHint(app);
        if (background() && service==null) background(true);
        if (service!=null) service.dismissRequest();
        schedule(0);
    }
    void paused(SupportActivity activity) {
        if (owner!=activity) return;
        owner=null;
        if (!listening()) suspend();
        else schedule(0); // Start a network-paced request before the CPU sleeps.
    }
    void background(boolean enable) {
        enable=enable && linked();
        SharedPreferences.Editor change=prefs.edit().putBoolean("background",enable);
        // Disabling availability or removing the profile also revokes boot consent.
        if (!enable) change.remove("resumeAfterBoot");
        change.apply();
        if (!enable) cloud(false);
        // The user can re-enable requests before onDestroy() of the old
        // listener. Ask Android to start the service even in that window.
        if (enable && owner!=null) {
            try {owner.startForegroundService(new Intent(app,AvailabilityService.class));}
            catch(RuntimeException denied) {unavailable();}
        } else if (!enable && service!=null) {
            service.stopSelf();
        }
        render();
    }
    void unavailable() {
        background(false);
        status("Notifications indisponibles. Gardez WeRemote ouvert pour recevoir les demandes.");
    }
    void cloud(boolean enable) {
        if (enable) {
            if (listening() && owner!=null && Session.active==null) alerts.enable();
            return;
        }
        if (!alerts.enabled()) return;
        alerts.disable();
        AvailabilityService.dismissHint(app);
        DirectoryClient previous=client;
        if (previous!=null && CloudPolicy.cloud(previous.server,BuildConfig.APPLICATION_ID))
            io.execute(()->{
                try {previous.stopAlerts();} catch(Exception ignored) { /* opt-out is already local */ }
            });
    }
    void signal(String sender,String binding,String kind,long sent) {
        if (!background() || !CloudPolicy.cloud(server(),BuildConfig.APPLICATION_ID) ||
            Session.active!=null || !AvailabilityService.notificationsAllowed(app) ||
            !CloudPolicy.signal(prefs.getString("cloudBinding",null),prefs.getString("cloudSender",null),
                sender,binding,kind,sent,System.currentTimeMillis())) return;
        if (owner==null) AvailabilityService.hint(app);
        // Do not start a service or open an activity. Only an existing listener
        // may check for an authenticated request, subject to the HTTP backoff.
        schedule(0);
    }
    void started(AvailabilityService listener) {
        service=listener;
        schedule(0);
    }
    void stopped(AvailabilityService listener) {
        if (service!=listener) return;
        service=null;
        if (owner==null) {
            suspend();
            Session s=Session.active;
            if (s!=null && s.registered() && !s.sharing) s.end("Demande annulée.");
        }
        render();
    }
    void incoming(Session s) {
        if (owner!=null) {
            owner.attach(s);
        } else if (listening()) {
            service.notifyRequest(s);
        } else s.end("Demande annulée.");
    }
    void sessionEnded() {
        if (service!=null) service.dismissRequest();
        schedule(1500);
    }
    private void suspend() {
        generation++;
        Session.ui.removeCallbacks(tick);
        key=null;
    }
    private void schedule(long ms) {
        render();
        Session.ui.removeCallbacks(tick);
        if ((owner!=null || listening()) && linked() && Session.active==null && !busy)
            Session.ui.postDelayed(tick,Math.max(ms,retryNotBefore-SystemClock.elapsedRealtime()));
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
                render();
                if (polling && (epoch!=generation || (owner==null && !listening()))) {schedule(0);return;}
                boolean wasEnrolling=enrolling;
                enrolling=false;
                if (wasEnrolling && failure>=400 && failure<500) {reset("Inscription refusée. Demandez une nouvelle invitation.");return;}
                if (failure==410 && linked()) {reset("Téléphone retiré ou inscription expirée.");return;}
                if (failure!=0) {
                    status(failure==429?"Trop de tentatives. Patientez une minute.":
                        !linked() && failure==403?"Code incorrect, utilisé ou expiré.":
                        "Annuaire indisponible. Vérifiez la connexion et la version du serveur.");
                    if (failure==429) retryNotBefore=SystemClock.elapsedRealtime()+60000;
                    schedule(12000);
                    return;
                }
                try {result.accept(data);}
                catch(Exception invalid) {status("Réponse incorrecte de l’annuaire.");schedule(10000);}
            });
        });
    }
    private DirectoryClient transport(String host,boolean create) throws Exception {
        if (client!=null && !client.server.equals(host)) {
            if (!create || linked()) throw new IllegalStateException();
            client.http.connectionPool().evictAll();
            client=null;
        }
        if (client==null) {
            // A cancelled preview must not share a client identity with a different directory.
            if (create && !linked()) DirectoryClient.forget();
            client=new DirectoryClient(host,create);
        }
        return client;
    }
    void preview(Enrollment invitation) {
        if (linked() || busy || owner==null || Session.active!=null) return;
        status("Vérification de l’organisation…");
        execute(()->transport(invitation.server,true).preview(DirectoryClient.proof(invitation.code)),data->{
            if (owner==null) return;
            String organization=data.getString("organization");
            if (!invitation.matchesOrganization(organization)) {
                status("Inscription bloquée. L’organisation de l’annuaire ne correspond pas à l’invitation. Contactez votre support habituel.");
                return;
            }
            String operator=data.getString("operator");
            if (!operator.matches("[!-~]{1,254}")) throw new IllegalArgumentException();
            String alias=data.optString("alias","");
            if (alias.length()>128 || alias.matches("(?s).*[\\p{Cc}\\p{Cf}\\p{Zl}\\p{Zp}].*")) alias="";
            String expires="";
            if (data.has("expires")) {
                expires="\nExpiration · "+DateTimeFormatter.ofPattern("dd/MM/yyyy HH:mm",java.util.Locale.FRANCE)
                    .withZone(ZoneId.systemDefault()).format(Instant.parse(data.getString("expires")));
            }
            status("Vérifiez votre interlocuteur avant de confirmer.");
            AlertDialog confirm=new AlertDialog.Builder(owner)
                .setTitle("Inscrire ce téléphone ?")
                .setMessage("Organisation · "+organization+"\nServeur · "+invitation.server+
                    "\nInvitation de · "+operator+expires+
                    "\nRéférence · "+invitation.reference(organization)+
                    (alias.isEmpty()?"":"\nAlias · "+alias)+
                    "\n\nEn cas de doute, annulez et rappelez votre support au numéro habituel. "+
                    "L’organisation verra le modèle et la disponibilité de ce téléphone. Chaque partage exigera votre accord.")
                .setNegativeButton("Annuler",null)
                .setPositiveButton("Inscrire",(d,w)->enroll(invitation)).create();
            confirm.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
            confirm.show();
            confirm.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
        },false);
    }
    private void enroll(Enrollment invitation) {
        if (busy || linked() || owner==null || Session.active!=null || client==null || !client.server.equals(invitation.server)) return;
        status("Inscription en cours…");
        // Recover via the certificate if the server commits but the response is lost.
        enrolling=true;
        prefs.edit().putString("server",invitation.server).putBoolean("linked",true).apply();
        execute(()->transport(invitation.server,false).enroll(DirectoryClient.proof(invitation.code)),data->{
            status("Inscrit dans "+data.getString("organization"));
            schedule(0);
        },false);
    }
    private void poll() {
        if ((owner==null && !listening()) || !linked() || Session.active!=null) return;
        if (listening() && !service.notificationsAllowed()) {
            unavailable();
            if (owner==null) return;
        }
        // Handler delays stop counting in suspend. Let an authenticated HTTPS
        // reply pace the visible background listener instead. No wake lock.
        final boolean wait=owner==null && listening();
        final String route=listening()?alerts.route():null;
        final long started=SystemClock.elapsedRealtime();
        final KeyPair[] offer={key};
        execute(()->{
            if (offer[0]==null) offer[0]=DirectoryClient.offer();
            return transport(server(),false).ready(offer[0],wait,route);
        },data->{
            String tenant=data.getString("organization");
            key=offer[0];
            alerts.configure(server(),listening()?data.optJSONObject("firebase"):null);
            String peer=data.optString("peer","");
            if (!peer.isEmpty()) {
                String token=DirectoryClient.sessionCode(key,peer);
                key=null;
                Session s=new Session(app,token,client.http,tenant,client.server);
                if (owner!=null) owner.attach(s);
                return;
            }
            status("En ligne · "+tenant+(listening()?"\nDemandes reçues même en arrière-plan.":
                "\nGardez WeRemote ouvert pour recevoir les demandes."));
            if (owner!=null && !prefs.contains("background")) {
                prefs.edit().putBoolean("background",false).apply();
                owner.offerBackground();
            }
            // Older controllers may ignore Prefer. Never poll them in a tight loop.
            schedule(owner==null && listening() ?
                PresenceCadence.delay(wait,SystemClock.elapsedRealtime()-started) : 5000);
        },true);
    }
    void remove() {
        if (!linked() || busy || Session.active!=null) return;
        suspend();
        execute(()->{transport(server(),false).unlink();return new JSONObject();},
            data->reset("Téléphone retiré."),false);
    }
    private void reset(String message) {
        suspend();
        background(false);
        alerts.configure(server(),null);
        prefs.edit().remove("linked").remove("background").remove("server").apply();
        DirectoryClient previous=client;
        client=null;
        io.execute(()->{
            if (previous!=null) previous.http.connectionPool().evictAll();
            try {DirectoryClient.forget();} catch(Exception ignored) { /* revoked by controller */ }
        });
        status(message);
        render();
    }
}
