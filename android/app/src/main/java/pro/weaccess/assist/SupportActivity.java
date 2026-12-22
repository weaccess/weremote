package pro.weaccess.assist;

import android.Manifest;
import com.google.zxing.integration.android.IntentIntegrator;
import com.google.zxing.integration.android.IntentResult;
import android.app.Activity;
import android.app.AlertDialog;
import android.app.NotificationManager;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.content.pm.ApplicationInfo;
import java.util.ArrayList;
import java.util.List;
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
    private Spinner target;
    private final ArrayList<String> packages=new ArrayList<>();
    private Session pending;
    private PhoneDirectory directory;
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
        text("Assistance Android",28,true);
        text("Uniquement si vous avez demandé de l’aide. Fermez vos applications sensibles et masquez les notifications privées.",16,false);
        text(BuildConfig.DIRECTORY_HOST,13,false);
        status=text("",17,true);
        code=add(new EditText(this));
        code.setHint("Code d’inscription ou d’assistance");
        code.setSaveEnabled(false);
        code.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        code.setSingleLine();
        code.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        code.setFilters(new InputFilter[]{new InputFilter.LengthFilter(42)});
        verify=button("Vérifier le code",blue,this::join);
        Button scan=button("Scanner un QR code",0xff405577,this::scan);
        Button unlink=button("Retirer ce téléphone",0xffb62940,()->{});
        directory=new PhoneDirectory(this,unlink,status,code,verify,scan);
        touch=add(new CheckBox(this));
        touch.setFilterTouchesWhenObscured(true);
        touch.setText("Autoriser les gestes dans une application pour cette session");
        target=add(new Spinner(this));
        target.setFilterTouchesWhenObscured(true);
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
        if (s==null) ended("Scannez le QR code de la console ou saisissez le code du support.");
        else {
            s.screen=new WeakReference<>(this);
            if (s.sharing) running();
            else s.end("Session annulée. Demandez un nouveau code.");
        }
    }
    private void scan() {
        new IntentIntegrator(this).setCaptureActivity(ScanActivity.class)
            .setDesiredBarcodeFormats(IntentIntegrator.QR_CODE).setBeepEnabled(false)
            .setOrientationLocked(false).setBarcodeImageEnabled(false)
            .setPrompt("Scannez le QR code d’inscription WeRemote").initiateScan();
    }
    void joining() {
        code.setText("");
        directory.render();
        stop.setVisibility(View.VISIBLE);
        status.setText("Vérification en cours…");
    }
    private void join() {
        if (Session.active!=null) return;
        String token=Channel.normalize(code.getText().toString());
        if (DirectoryClient.enrollment(token)) {
            code.setText("");
            directory.preview(token);
            return;
        }
        if (!Channel.valid(token)) {code.setError("Code d’inscription ou d’assistance incorrect."); return;}
        try {
            new Session(this,token);
            joining();
        } catch(Exception e) { ended("Connexion impossible."); }
    }
    private void loadTargets() {
        PackageManager pm=getPackageManager();
        List<ResolveInfo> apps=new ArrayList<>(pm.queryIntentActivities(
            new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER),0));
        apps.sort(new ResolveInfo.DisplayNameComparator(pm));
        packages.clear();
        packages.add("");
        List<String> names=new ArrayList<>();
        names.add("Choisir une application à dépanner");
        for (ResolveInfo app:apps) {
            String name=app.activityInfo.packageName;
            if (packages.contains(name) || name.equals(getPackageName()) || !TouchService.ordinary(name) ||
                    (app.activityInfo.applicationInfo.flags & ApplicationInfo.FLAG_SYSTEM)!=0) continue;
            packages.add(name);
            names.add(app.loadLabel(pm)+" · "+name);
        }
        if (packages.size()==1) names.set(0,"Aucune application compatible · Décochez les gestes");
        ArrayAdapter<String> adapter=new ArrayAdapter<>(this,android.R.layout.simple_spinner_item,names);
        adapter.setDropDownViewResource(android.R.layout.simple_spinner_dropdown_item);
        target.setAdapter(adapter);
    }
    private void options() {
        boolean on=touch.isChecked() && touch.getVisibility()==View.VISIBLE;
        if (on && target.getAdapter()==null) loadTargets();
        target.setVisibility(on?View.VISIBLE:View.GONE);
        help.setVisibility(on?View.VISIBLE:View.GONE);
        settings.setVisibility(on && TouchService.current==null?View.VISIBLE:View.GONE);
    }
    @Override protected void onResume() {super.onResume();options();directory.resumed();}
    @Override protected void onPause() {directory.paused();super.onPause();}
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
        if (allow && target.getSelectedItemPosition()<=0) {
            Toast.makeText(this,"Choisissez une application ou décochez les gestes.",Toast.LENGTH_LONG).show();
            return;
        }
        String choice=allow?packages.get(target.getSelectedItemPosition()):"";
        String label=allow?target.getSelectedItem().toString():"";
        new AlertDialog.Builder(this).setTitle("Autoriser "+s.identity+" ?")
            .setMessage("Votre écran sera visible pendant 20 minutes au maximum. Ne saisissez aucun mot de passe. "+
                (allow?"Le support pourra appuyer et faire glisser sans nouvelle confirmation dans "+label+". Les autres applications resteront visibles. Arrêtez à tout moment depuis la notification.":"Affichage seul, sans gestes."))
            .setNegativeButton("Annuler",null).setPositiveButton("Continuer",(dialog,which)->{
                if (s!=Session.active || s.sharing) return;
                pending=s;
                s.target=choice;
                s.targetLabel=label;
                s.touch=allow;
                if (!allow && TouchService.current!=null) TouchService.current.finishSession();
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
        IntentResult scanned=IntentIntegrator.parseActivityResult(request,result,data);
        if (scanned!=null) {
            String raw=scanned.getContents();
            if (raw!=null) {
                String value=raw.length()<=42?Channel.normalize(raw):"";
                if (DirectoryClient.enrollment(value)) {
                    code.setText(value);
                    join();
                } else status.setText("QR code WeRemote invalide.");
            }
            return;
        }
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
        directory.render();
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
        target.setAdapter(null);
        packages.clear();
        touch.setVisibility(View.GONE);
        share.setVisibility(View.GONE);
        stop.setVisibility(View.GONE);
        status.setText(message);
        options();
        directory.schedule(1500);
    }
    @Override protected void onDestroy() {
        Session s=Session.active;
        if (s!=null && s.screen.get()==this && !s.sharing) s.end("Annulé");
        super.onDestroy();
    }
}
