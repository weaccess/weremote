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
    private static final int CAPTURE=41, CAMERA_PERMISSION=42, NOTIFICATIONS_PERMISSION=43, BACKGROUND_PERMISSION=44;
    private ScrollView page;
    private LinearLayout onAir;
    private Button scan,unlink,availability,guestButton,guideButton,learn;
    private Guest guest;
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
        page=new ScrollView(this);
        page.setFitsSystemWindows(true);
        body=new LinearLayout(this);
        body.setPadding(dp(22),dp(34),dp(22),dp(24));
        body.setOrientation(LinearLayout.VERTICAL);
        // Keep the scanner visible until the user actually chooses manual input.
        body.setFocusableInTouchMode(true);
        body.requestFocus();
        page.addView(body);
        FrameLayout root=new FrameLayout(this);
        root.addView(page);
        onAir=new LinearLayout(this);
        onAir.setFitsSystemWindows(true);
        onAir.setOrientation(LinearLayout.VERTICAL);
        onAir.setPadding(dp(24),dp(44),dp(24),dp(24));
        onAir.setVisibility(View.GONE);
        TextView live=new TextView(this);
        live.setText("WeRemote · Partage en cours");
        live.setTextColor(0xff075b4c);
        live.setTextSize(23);
        live.setTypeface(Typeface.DEFAULT_BOLD);
        onAir.addView(live);
        TextView hint=new TextView(this);
        hint.setText("Ouvrez l’application à dépanner. Vous pouvez arrêter le partage depuis la notification WeRemote.");
        hint.setTextSize(16);
        hint.setPadding(0,dp(16),0,dp(20));
        onAir.addView(hint);
        guideButton=new Button(this);
        guideButton.setText("Afficher le repère flottant");
        guideButton.setAllCaps(false);
        guideButton.setOnClickListener(v->{
            try {startActivity(new Intent(this,GuideActivity.class));}
            catch(RuntimeException denied) {Toast.makeText(this,"Repère textuel disponible",Toast.LENGTH_SHORT).show();}
        });
        onAir.addView(guideButton);
        Button end=new Button(this);
        end.setText("Arrêter le partage");
        end.setAllCaps(false);
        end.setTextColor(Color.WHITE);
        end.setBackgroundTintList(android.content.res.ColorStateList.valueOf(0xffb62940));
        end.setFilterTouchesWhenObscured(true);
        end.setOnClickListener(v->{if (Session.active!=null) Session.active.end("Assistance terminée.");});
        onAir.addView(end);
        root.addView(onAir);
        setContentView(root);
        int blue=Color.rgb(30,83,194);
        text("WeRemote",18,true).setTextColor(blue);
        text("Assistance Android",28,true);
        text("Uniquement si vous avez demandé de l’aide. Fermez vos applications sensibles et masquez les notifications privées.",16,false);
        text(BuildConfig.DIRECTORY_HOST,13,false);
        status=text("",17,true);
        guestButton=button("Obtenir mon code invité",blue,this::guestPrompt);
        code=add(new EditText(this));
        code.setHint("9 chiffres ou code WR-…");
        code.setSaveEnabled(false);
        code.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        code.setSingleLine();
        code.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        code.setFilters(new InputFilter[]{new InputFilter.LengthFilter(42)});
        verify=button("Vérifier le code",blue,this::join);
        scan=button("Scanner un QR code",0xff405577,this::scan);
        learn=button("Fonctionnement et confidentialité",0xff405577,()->startActivity(new Intent(this,AboutActivity.class)));
        directory=PhoneDirectory.get(this);
        availability=button("Activer les demandes en arrière-plan",blue,()->{
            if (directory.background()) directory.background(false);
            else enableBackground();
        });
        unlink=button("Retirer ce téléphone",0xffb62940,()->new AlertDialog.Builder(this)
            .setTitle("Retirer ce téléphone de l’annuaire ?")
            .setMessage("La connexion sera révoquée. Une nouvelle invitation sera nécessaire.")
            .setNegativeButton("Annuler",null)
            .setPositiveButton("Retirer",(d,w)->directory.remove()).show());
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
            if (guest!=null) guest.cancel("Code annulé.");
            if (Session.active!=null) Session.active.end("Assistance terminée.");
        });
        Session s=Session.active;
        if (s==null) ended("Sans compte, obtenez un code à communiquer au support ou saisissez celui que vous avez reçu.");
        else attach(s);
    }
    private void guestPrompt() {
        if (guest!=null || Session.active!=null || directory.linked()) return;
        EditText org=new EditText(this);
        org.setSingleLine();
        org.setHint("Organisation (facultatif)");
        org.setFilters(new InputFilter[]{new InputFilter.LengthFilter(63)});
        org.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        AlertDialog dialog=new AlertDialog.Builder(this).setTitle("Assistance ponctuelle")
            .setMessage("Laissez le champ vide si votre support ne précise pas d’organisation. Le code expire dans 5 minutes. Aucun partage sans votre accord.")
            .setView(org).setNegativeButton("Annuler",null).setPositiveButton("Obtenir mon code",(d,w)->{
                String slug=org.getText().toString().trim().toLowerCase(java.util.Locale.ROOT);
                if (!slug.matches("[a-z0-9-]{0,63}")) {status.setText("Organisation incorrecte.");return;}
                if (Session.active!=null || guest!=null || directory.linked()) return;
                guest=new Guest(this,slug);
                joining();
                guest.start();
            }).create();
        dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        dialog.show();
    }
    void guestCode(String tenant,String number) {
        status.setText(tenant+" · Code invité\n"+number+"\nValable 5 minutes. Communiquez-le uniquement à votre support. Gardez cette fenêtre ouverte.");
    }
    void guestEnded(String reason) {guest=null;ended(reason);}
    void guestJoined() {guest=null;joining();}
    void directoryStatus(String message) {if (guest==null) status.setText(message);}
    void directoryState(boolean linked,boolean busy,boolean background) {
        boolean idle=Session.active==null && guest==null;
        learn.setVisibility(idle?View.VISIBLE:View.GONE);
        unlink.setVisibility(idle && linked?View.VISIBLE:View.GONE);
        unlink.setEnabled(!busy);
        availability.setVisibility(idle && linked?View.VISIBLE:View.GONE);
        availability.setText(background?"Désactiver les demandes en arrière-plan":"Activer les demandes en arrière-plan");
        for (View input:new View[]{code,verify,scan,guestButton}) {
            input.setVisibility(idle && !linked?View.VISIBLE:View.GONE);
            input.setEnabled(!busy);
        }
    }
    void offerBackground() {
        new AlertDialog.Builder(this).setTitle("Recevoir les demandes en arrière-plan ?")
            .setMessage("WeRemote restera disponible après fermeture de la fenêtre. Une notification permanente permet de désactiver cette option. Aucun partage sans votre accord.")
            .setNegativeButton("Pas maintenant",null)
            .setPositiveButton("Activer",(d,w)->enableBackground()).show();
    }
    private void enableBackground() {
        if (!directory.linked()) return;
        if (Build.VERSION.SDK_INT>=33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS},BACKGROUND_PERMISSION);
            return;
        }
        if (!getSystemService(NotificationManager.class).areNotificationsEnabled()) {
            appSettings("Activez les notifications pour recevoir les demandes en arrière-plan.",true);
            return;
        }
        directory.background(true);
    }
    private void scan() {
        if (Session.active!=null || isFinishing()) return;
        if (!getPackageManager().hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)) {
            status.setText("Caméra indisponible. Saisissez le code d’inscription.");
            return;
        }
        if (checkSelfPermission(Manifest.permission.CAMERA)!=PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.CAMERA},CAMERA_PERMISSION);
            return;
        }
        try {
            new IntentIntegrator(this).setCaptureActivity(ScanActivity.class)
                .setDesiredBarcodeFormats(IntentIntegrator.QR_CODE).setBeepEnabled(false)
                .setOrientationLocked(false).setBarcodeImageEnabled(false)
                .setPrompt("Scannez le QR code d’inscription WeRemote").initiateScan();
        } catch (RuntimeException unavailable) {
            status.setText("Impossible d’ouvrir la caméra. Saisissez le code d’inscription.");
        }
    }
    private void appSettings(String message,boolean notifications) {
        new AlertDialog.Builder(this).setTitle(notifications?"Notifications désactivées":"Accès à la caméra refusé")
            .setMessage(message).setNegativeButton("Fermer",null)
            .setPositiveButton("Réglages",(dialog,which)->{
                Intent intent=notifications ?
                    new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE,getPackageName()):
                    new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,android.net.Uri.parse("package:"+getPackageName()));
                try {startActivity(intent);}
                catch(android.content.ActivityNotFoundException unavailable) {
                    Toast.makeText(this,"Ouvrez les paramètres de l’application WeRemote.",Toast.LENGTH_LONG).show();
                }
            }).show();
    }
    @Override public void onRequestPermissionsResult(int request,String[] permissions,int[] results) {
        super.onRequestPermissionsResult(request,permissions,results);
        if (isFinishing() || isDestroyed()) return;
        boolean allowed=results.length==1 && results[0]==PackageManager.PERMISSION_GRANTED;
        if (request==CAMERA_PERMISSION && Session.active==null) {
            if (allowed && checkSelfPermission(Manifest.permission.CAMERA)==PackageManager.PERMISSION_GRANTED) {
                scan();
            } else {
                status.setText("Caméra refusée. Vous pouvez saisir le code manuellement.");
                if (!shouldShowRequestPermissionRationale(Manifest.permission.CAMERA))
                    appSettings("Autorisez la caméra dans les réglages pour scanner un QR ou saisissez le code manuellement.",false);
            }
        } else if (request==BACKGROUND_PERMISSION) {
            if (allowed) enableBackground();
            else appSettings("L’arrière-plan reste désactivé. Vous pouvez recevoir les demandes tant que WeRemote reste ouvert.",true);
        } else if (request==NOTIFICATIONS_PERMISSION && !allowed && Session.active!=null) {
            status.setText("Vérifiez votre interlocuteur\n"+Session.active.identity+"\nActivez les notifications pour pouvoir arrêter le partage.");
        }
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
        if (!Channel.valid(token) && !Channel.shortCode(token)) {code.setError("Entrez les 9 chiffres de l’assistance ou le code WR-…"); return;}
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
    @Override protected void onResume() {
        super.onResume();
        directory.resumed(this);
        Session s=Session.active;
        if (s!=null && s.registered() && s.screen.get()!=this) attach(s);
        else if (s!=null && s.identity!=null && !s.sharing && pending==null && share.getVisibility()!=View.VISIBLE)
            showPeer(s);
        options();
    }
    @Override protected void onPause() {
        directory.paused(this);
        super.onPause();
    }
    @Override protected void onStop() {
        super.onStop();
        if (guest!=null) guest.cancel("Code annulé à la fermeture de la fenêtre.");
        Session s=Session.active;
        if (s!=null && s.screen.get()==this && s.registered() && directory.listening() &&
                !s.sharing && s.identity!=null && pending==null) directory.incoming(s);
    }
    void attach(Session s) {
        s.screen=new WeakReference<>(this);
        if (s.sharing) {running();return;}
        share.setVisibility(View.GONE);
        touch.setVisibility(View.GONE);
        joining();
        if (s.identity!=null) showPeer(s);
    }
    void showPeer(Session s) {
        status.setText("Vérifiez votre interlocuteur\n"+s.identity);
        touch.setVisibility(View.VISIBLE);
        share.setVisibility(View.VISIBLE);
        if (Build.VERSION.SDK_INT>=33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS},NOTIFICATIONS_PERMISSION);
    }
    private void confirm() {
        Session s=Session.active;
        if (s==null || s.sharing || s.identity==null) return;
        if (!getSystemService(NotificationManager.class).areNotificationsEnabled()) {
            appSettings("Autorisez les notifications pour pouvoir arrêter le partage à tout moment.",true);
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
                (allow?"Le support pourra appuyer et faire glisser sans nouvelle confirmation dans "+label+". Les autres applications resteront visibles. Arrêtez à tout moment depuis la notification.":"Affichage seul, sans gestes. Le support pourra indiquer une zone de votre écran."))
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
            } else status.setText("Scan interrompu. Réessayez ou saisissez le code manuellement.");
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
        // The form (codes, account and consent) is always protected. Only
        // expose a neutral screen once its first frame has been rendered.
        Session active=Session.active;
        guideButton.setVisibility(active!=null && active.guide && !active.touch &&
            getPackageManager().hasSystemFeature(PackageManager.FEATURE_PICTURE_IN_PICTURE)?View.VISIBLE:View.GONE);
        status.setText("");
        code.setText("");
        page.setVisibility(View.GONE);
        onAir.setVisibility(View.VISIBLE);
        onAir.postOnAnimation(()->onAir.postOnAnimation(()->{
            if (Session.active==active && active!=null && active.sharing && !isDestroyed() && !isFinishing())
                getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        }));
        code.setVisibility(View.GONE);
        verify.setVisibility(View.GONE);
        share.setVisibility(View.GONE);
        touch.setVisibility(View.GONE);
        stop.setVisibility(View.VISIBLE);
        options();
    }
    void ended(String message) {
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        onAir.setVisibility(View.GONE);
        page.setVisibility(View.VISIBLE);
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
        directory.render();
    }
    @Override protected void onDestroy() {
        Session s=Session.active;
        if (s!=null && s.screen.get()==this) {
            s.screen.clear();
            if (!s.sharing && !(s.registered() && directory.listening())) s.end("Annulé");
            else if (!s.sharing && s.identity!=null) directory.incoming(s);
        }
        if (guest!=null) guest.cancel("Assistance annulée.");
        super.onDestroy();
    }
}
