package pro.weaccess.assist;

import android.content.Context;
import android.content.SharedPreferences;
import android.os.SystemClock;
import com.google.android.gms.common.ConnectionResult;
import com.google.android.gms.common.GoogleApiAvailabilityLight;
import com.google.firebase.FirebaseApp;
import com.google.firebase.FirebaseOptions;
import com.google.firebase.messaging.FirebaseMessaging;
import java.util.UUID;
import org.json.JSONObject;

// Main thread only. Token acquisition never blocks the mTLS listener.
final class CloudAlerts {
    private final Context app;
    private final SharedPreferences prefs;
    private final Runnable render;
    private FirebaseOptions options;
    private FirebaseMessaging messaging;
    private String token;
    private boolean fetching;
    private long next;
    private int generation;

    CloudAlerts(Context app,Runnable render) {
        this.app=app;
        this.render=render;
        prefs=app.getSharedPreferences("directory",Context.MODE_PRIVATE);
    }
    boolean offered() {return options!=null;}
    boolean enabled() {return prefs.contains("cloudBinding");}
    boolean ready() {return route()!=null;}
    String route() {return CloudPolicy.route(prefs.getString("cloudBinding",null),token);}

    void configure(String server,JSONObject config) {
        if (config==null || !CloudPolicy.cloud(server,BuildConfig.APPLICATION_ID)) {
            options=null;
            disable();
            return;
        }
        try {
            if (options==null || !options.getApplicationId().equals(config.getString("appId"))) {
                if (GoogleApiAvailabilityLight.getInstance().isGooglePlayServicesAvailable(app)!=ConnectionResult.SUCCESS) {
                    options=null;
                    disable();
                    return;
                }
                options=new FirebaseOptions.Builder()
                    .setApplicationId(config.getString("appId"))
                    .setProjectId(config.getString("projectId"))
                    .setApiKey(config.getString("apiKey"))
                    .setGcmSenderId(config.getString("sender")).build();
            }
            if (enabled() && !options.getApplicationId().equals(prefs.getString("cloudApp",""))) disable();
            fetch();
        } catch(Exception unavailable) {
            options=null;
            disable();
        }
    }
    void enable() {
        if (!offered() || enabled()) return;
        prefs.edit().putString("cloudBinding",UUID.randomUUID().toString().replace("-",""))
            .putString("cloudApp",options.getApplicationId())
            .putString("cloudSender",options.getGcmSenderId()).apply();
        next=0;
        fetch();
        render.run();
    }
    void disable() {
        if (!enabled()) return;
        generation++;
        fetching=false;
        prefs.edit().remove("cloudBinding").remove("cloudApp").remove("cloudSender").apply();
        token=null;
        if (messaging!=null) {
            try {messaging.deleteToken();} catch(RuntimeException ignored) {}
        }
        render.run();
    }
    void renewed() {
        if (enabled()) {token=null;next=0;fetch();}
    }
    private void fetch() {
        if (!enabled() || options==null || fetching || SystemClock.elapsedRealtime()<next) return;
        next=SystemClock.elapsedRealtime()+60000;
        int epoch=generation;
        try {
            if (messaging==null) {
                FirebaseApp firebase;
                try {firebase=FirebaseApp.getInstance();}
                catch(IllegalStateException absent) {firebase=FirebaseApp.initializeApp(app,options);}
                if (!firebase.getOptions().equals(options)) return;
                messaging=FirebaseMessaging.getInstance();
            }
            fetching=true;
            messaging.getToken().addOnCompleteListener(result->{
                if (epoch!=generation) return;
                fetching=false;
                if (result.isSuccessful()) {
                    token=result.getResult();
                    next=SystemClock.elapsedRealtime()+3600000;
                }
                render.run();
            });
        } catch(RuntimeException unavailable) {fetching=false;}
    }
}
