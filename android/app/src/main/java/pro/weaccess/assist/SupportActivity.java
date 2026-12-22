package pro.weaccess.assist;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.NotificationManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.graphics.Typeface;
import android.media.projection.MediaProjectionConfig;
import android.media.projection.MediaProjectionManager;
import android.os.Build;
import android.os.Bundle;
import android.provider.Settings;
import android.text.InputFilter;
import android.text.InputType;
import android.view.View;
import android.view.WindowManager;
import android.widget.*;
import java.lang.ref.WeakReference;

public final class SupportActivity extends Activity {
    private final static int CAPTURE=41;
    private LinearLayout body;
    private TextView status, help;
    private EditText code;
    private Button verify,share,stop,settings;
    private CheckBox touch;
    private Session pending;
    int dp(int n) { return Math.round(n*getResources().getDisplayMetrics().density); }
    private <T extends View> T add(T v) {
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);
        lp.bottomMargin=dp(12);
        body.addView(v,lp);
        return v;
    }
    private TextView text(String value,int size,boolean bold) {
        TextView t=add(new TextView(this));
        t.setText(value);
        t.setTextSize(size);
        t.setTextColor(Color.rgb(25,41,70));
        t.setLineSpacing(dp(2),1);
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        return t;
    }
    private Button button(String label, int color, Runnable action) {
        Button b=add(new Button(this));
        b.setText(label);
        b.setAllCaps(false);
        b.setBackgroundTintList(android.content.res.ColorStateList.valueOf(color));
        b.setTextColor(Color.WHITE);
        b.setFilterTouchesWhenObscured(true);
        b.setOnClickListener(v->action.run());
        return b;
    }
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        ScrollView page=new ScrollView(this);
        page.setFitsSystemWindows(true);
        body=new LinearLayout(this);
        body.setPadding(dp(22),dp(34),dp(22),dp(24));
        body.setOrientation(LinearLayout.VERTICAL);
        page.addView(body);
        setContentView(page);
        int blue=Color.rgb(30,83,194);
        text("WeRemote",18,true).setTextColor(blue);
        text("Assistance ponctuelle",28,true);
        text("Uniquement si vous avez demandé de l’aide. Fermez vos applications sensibles et masquez les notifications privées.",16,false);
        text(BuildConfig.DIRECTORY_HOST,13,false);
        status=text("",17,true);
        code=add(new EditText(this));
        code.setHint("Code d’assistance");
        code.setSaveEnabled(false);
        code.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        code.setSingleLine();
        code.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        code.setFilters(new InputFilter[]{new InputFilter.LengthFilter(42)});
        verify=button("Vérifier le code",blue,this::join);
        touch=add(new CheckBox(this));
        touch.setFilterTouchesWhenObscured(true);
        touch.setText("Autoriser les gestes avec confirmation à chaque fois");
        touch.setOnCheckedChangeListener((b,on)->options());
        help=text(getString(R.string.disclosure),14,false);
        settings=button("Ouvrir les réglages d’accessibilité",0xff405577,()->{
            try { startActivity(new Intent(Settings.ACTION_ACCESSIBILITY_SETTINGS)); }
            catch(Exception e) { touch.setChecked(false); }
        });
        share=button("Partager mon écran",blue,this::confirm);
        stop=button("Arrêter",0xffb62940,()->{
            if (Session.active!=null) Session.active.end("Assistance terminée.");
        });
        Session s=Session.active;
        if (s==null) ended("Entrez le code fourni par votre support.");
        else {
            s.screen=new WeakReference<>(this);
            if (s.sharing) running();
            else s.end("Session annulée. Demandez un nouveau code.");
        }
    }
    private void join() {
        if (Session.active!=null) return;
        String token=Channel.normalize(code.getText().toString());
        if (!Channel.valid(token)) {code.setError("Code de 24 caractères requis."); return;}
        try {
            new Session(this,token);
            code.setText("");
            code.setVisibility(View.GONE);
            verify.setVisibility(View.GONE);
            stop.setVisibility(View.VISIBLE);
            status.setText("Vérification en cours…");
        } catch(Exception e) { ended("Connexion impossible."); }
    }
    private void options() {
        boolean on=touch.isChecked() && touch.getVisibility()==View.VISIBLE;
        help.setVisibility(on?View.VISIBLE:View.GONE);
        settings.setVisibility(on && TouchService.current==null?View.VISIBLE:View.GONE);
    }
    @Override protected void onResume() {super.onResume();options();}
    void showPeer(Session s) {
        status.setText("Vérifiez votre interlocuteur\n"+s.identity);
        touch.setVisibility(View.VISIBLE);
        share.setVisibility(View.VISIBLE);
        if (Build.VERSION.SDK_INT>=33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS},7);
    }
    private void confirm() {
        Session s=Session.active;
        if (s==null || s.sharing || s.identity==null) return;
        if (!getSystemService(NotificationManager.class).areNotificationsEnabled()) {
            Toast.makeText(this,"Autorisez les notifications pour pouvoir arrêter le partage.",Toast.LENGTH_LONG).show();
            return;
        }
        if (touch.isChecked() && TouchService.current==null) {
            options();
            Toast.makeText(this,"Gestes indisponibles. Décochez cette option pour afficher seulement.",Toast.LENGTH_LONG).show();
            return;
        }
        boolean allow=touch.isChecked();
        new AlertDialog.Builder(this).setTitle("Autoriser "+s.identity+" ?")
            .setMessage("Votre écran sera visible pendant 20 minutes au maximum. Ne saisissez aucun mot de passe. "+
                (allow?"Le support pourra proposer des gestes. Validez chacun sur ce téléphone.":"Affichage seul, sans gestes."))
            .setNegativeButton("Annuler",null).setPositiveButton("Continuer",(dialog,which)->{
                if (s!=Session.active || s.sharing) return;
                pending=s;
                s.touch=allow;
                MediaProjectionManager manager=getSystemService(MediaProjectionManager.class);
                try {
                    Intent request=Build.VERSION.SDK_INT>=34 && allow ?
                        manager.createScreenCaptureIntent(MediaProjectionConfig.createConfigForDefaultDisplay()):
                        manager.createScreenCaptureIntent();
                    startActivityForResult(request,CAPTURE);
                } catch(Exception e) { s.end("Capture indisponible sur cet appareil."); }
            }).show();
    }
    @Override protected void onActivityResult(int request,int result,Intent data) {
        super.onActivityResult(request,result,data);
        Session s=pending;
        pending=null;
        if (request!=CAPTURE || s==null || s!=Session.active) return;
        if (result!=RESULT_OK || data==null) {s.end("Partage refusé.");return;}
        try {
            share.setVisibility(View.GONE);
            touch.setVisibility(View.GONE);
            options();
            startForegroundService(new Intent(this,ShareService.class).putExtra("projection",data));
        } catch(Exception e) { s.end("Partage indisponible."); }
    }
    void running() {
        status.setText("Partage en cours\n"+Session.active.identity+"\nRevenez à l’application à dépanner. Pour arrêter, utilisez la notification WeRemote.");
        code.setVisibility(View.GONE);
        verify.setVisibility(View.GONE);
        share.setVisibility(View.GONE);
        touch.setVisibility(View.GONE);
        stop.setVisibility(View.VISIBLE);
        options();
    }
    void ended(String message) {
        pending=null;
        code.setVisibility(View.VISIBLE);
        verify.setVisibility(View.VISIBLE);
        touch.setChecked(false);
        touch.setVisibility(View.GONE);
        share.setVisibility(View.GONE);
        stop.setVisibility(View.GONE);
        status.setText(message);
        options();
    }
    @Override protected void onDestroy() {
        Session s=Session.active;
        if (s!=null && s.screen.get()==this && !s.sharing) s.end("Annulé");
        super.onDestroy();
    }
}
