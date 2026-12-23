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
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.content.res.ColorStateList;
import android.view.Gravity;
import android.view.inputmethod.InputMethodManager;
import android.media.projection.MediaProjectionConfig;
import android.media.projection.MediaProjectionManager;
import android.os.Build;
import android.os.Bundle;
import android.os.PowerManager;
import android.provider.Settings;
import android.text.InputFilter;
import android.text.InputType;
import android.view.View;
import android.view.WindowManager;
import android.widget.*;
import java.lang.ref.WeakReference;

public final class SupportActivity extends Activity {
    private static final int CAPTURE=41, CAMERA_PERMISSION=42, NOTIFICATIONS_PERMISSION=43, BACKGROUND_PERMISSION=44;
    private ScrollView page, livePage;
    private LinearLayout onAir;
    private boolean manualExpanded;
    private TextView serverLabel,batteryTip;
    private Button batterySettings,batteryLater;
    private boolean batteryVisible,batteryExempt,batteryExpanded;
    static final String BATTERY_ADVICE_SEEN="batteryAdviceSeen";
    private Button scan,manual,unlink,availability,guideButton,learn;
    private AlertDialog operatorDialog;
    private LinearLayout body;
    private TextView status, help;
    private EditText code,server;
    private Button verify,share,stop,settings;
    private CheckBox touch,resumeAfterBoot,cloudAlerts;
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
    private void styleAction(Button b,int background,int foreground) {
        GradientDrawable shape=new GradientDrawable();
        shape.setColor(background);
        shape.setCornerRadius(dp(16));
        b.setBackgroundTintList(null);
        b.setBackground(new RippleDrawable(ColorStateList.valueOf(0x27000000),shape,null));
        b.setTextColor(foreground);
        b.setStateListAnimator(null);
        b.setElevation(0);
        b.setMinHeight(dp(52));
        b.setPadding(dp(16),dp(12),dp(16),dp(12));
    }
    private void showManual(boolean show) {
        manualExpanded=show;
        if (!show) {
            body.requestFocus();
            getSystemService(InputMethodManager.class).hideSoftInputFromWindow(body.getWindowToken(),0);
        }
        directory.render();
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
        Button who=new Button(this);
        who.setText("Qui voit mon écran ?");
        who.setAllCaps(false);
        who.setOnClickListener(v->{
            Session current=Session.active;
            if (current==null || !current.sharing || current.identity==null) return;
            operatorDialog=new AlertDialog.Builder(this).setTitle("Partage en cours")
                .setMessage(current.identity).setPositiveButton("Fermer",null).create();
            // The account belongs on the local phone, outside the projection.
            operatorDialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
            operatorDialog.show();
        });
        onAir.addView(who);
        livePage=new ScrollView(this);
        livePage.addView(onAir);
        livePage.setVisibility(View.GONE);
        root.addView(livePage);
        setContentView(root);
        int blue=0xff2455cc;
        TextView brand=text("WeRemote",19,true);
        brand.setTextColor(blue);
        brand.setGravity(Gravity.CENTER_VERTICAL);
        brand.setCompoundDrawablesWithIntrinsicBounds(R.drawable.mark,0,0,0);
        brand.setCompoundDrawablePadding(dp(10));
        text("Assistance Android",28,true);
        text("Continuez uniquement si vous avez demandé de l’aide. Votre écran reste privé jusqu’à votre accord.",16,false)
            .setTextColor(0xff415572);
        directory=PhoneDirectory.get(this);
        scan=button("Scanner un QR code",blue,this::scan);
        styleAction(scan,blue,Color.WHITE);
        scan.setTextSize(20);
        scan.setTypeface(Typeface.DEFAULT_BOLD);
        scan.setCompoundDrawablesWithIntrinsicBounds(0,R.drawable.scan_qr,0,0);
        scan.setCompoundDrawablePadding(dp(10));
        scan.setMinHeight(dp(122));
        status=text("",16,true);
        status.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        batteryTip=text("",16,false);
        batteryTip.setId(R.id.battery_tip);
        batteryTip.setTextColor(0xff415572);
        batterySettings=button("",blue,this::batteryAction);
        batterySettings.setId(R.id.battery_settings);
        styleAction(batterySettings,0xffe5edff,0xff1a45a1);
        batteryLater=button("Plus tard",blue,()->displayBattery(false));
        batteryLater.setId(R.id.battery_later);
        styleAction(batteryLater,Color.TRANSPARENT,0xff415572);
        displayBattery(false);
        manual=button("Saisie manuelle",blue,()->showManual(!manualExpanded));
        styleAction(manual,0xffe5edff,0xff1a45a1);
        manual.setTextSize(16);
        serverLabel=text("Adresse du serveur HTTPS",14,true);
        server=add(new EditText(this));
        server.setId(View.generateViewId());
        serverLabel.setLabelFor(server.getId());
        server.setHint("Serveur HTTPS · nom DNS");
        server.setSingleLine();
        server.setTextSize(15);
        server.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_URI|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        server.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        server.setSaveEnabled(false);
        server.setText(directory.server());
        code=add(new EditText(this));
        code.setHint("Code WR-… ou 9 chiffres du support");
        code.setSaveEnabled(false);
        code.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        code.setSingleLine();
        code.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_FLAG_CAP_CHARACTERS|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        code.setFilters(new InputFilter[]{new InputFilter.LengthFilter(Enrollment.MAX_LENGTH+1)});
        verify=button("Vérifier le code",blue,this::join);
        styleAction(verify,blue,Color.WHITE);
        learn=button("Fonctionnement et confidentialité",blue,()->startActivity(new Intent(this,AboutActivity.class)));
        styleAction(learn,Color.TRANSPARENT,0xff415572);
        availability=button("Activer les demandes en arrière-plan",blue,()->{
            if (directory.background()) directory.background(false);
            else enableBackground();
        });
        cloudAlerts=add(new CheckBox(this));
        cloudAlerts.setSaveEnabled(false);
        cloudAlerts.setFilterTouchesWhenObscured(true);
        cloudAlerts.setMinHeight(dp(48));
        cloudAlerts.setOnClickListener(v->{
            if (!cloudAlerts.isChecked()) {directory.cloud(false);return;}
            cloudAlerts.setChecked(false);
            new AlertDialog.Builder(this).setTitle("Activer les alertes Firebase ?")
                .setMessage("En cas de retard de l’annuaire, Google pourra transmettre une alerte à ce téléphone. "+
                    "Google traite un identifiant d’installation et les métadonnées de livraison. "+
                    "Les images, les codes et l’identité du support restent hors de Firebase. "+
                    "Vous pouvez désactiver ces alertes ici. Chaque partage nécessite votre accord.")
                .setNegativeButton("Annuler",null)
                .setPositiveButton("Activer",(d,w)->directory.cloud(true)).show();
        });
        resumeAfterBoot=add(new CheckBox(this));
        resumeAfterBoot.setId(R.id.resume_after_boot);
        resumeAfterBoot.setSaveEnabled(false);
        resumeAfterBoot.setText("Reprendre les demandes après redémarrage");
        resumeAfterBoot.setTextSize(16);
        resumeAfterBoot.setMinHeight(dp(48));
        resumeAfterBoot.setFilterTouchesWhenObscured(true);
        resumeAfterBoot.setOnClickListener(v->directory.resumeAfterBoot(resumeAfterBoot.isChecked()));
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
            if (Session.active!=null) Session.active.end("Assistance terminée.");
        });
        Session s=Session.active;
        if (s==null) ended(directory.linked()?"Connexion à l’annuaire…":"Utilisez le QR code d’inscription fourni par votre support.");
        else attach(s);
    }
    void directoryStatus(String message) {status.setText(message);}
    void directoryState(boolean linked,boolean busy,boolean background) {
        boolean idle=Session.active==null;
        boolean showBattery=idle && linked && background && directory.listening();
        if (showBattery!=batteryVisible) {
            batteryVisible=showBattery;
            if (showBattery) refreshBattery();
            else displayBattery(false);
        }
        if (linked && !server.getText().toString().equals(directory.server())) server.setText(directory.server());
        boolean enrolling=idle && !linked;
        if (!enrolling) manualExpanded=false;
        scan.setVisibility(enrolling?View.VISIBLE:View.GONE);
        manual.setVisibility(scan.getVisibility());
        scan.setEnabled(!busy);
        manual.setEnabled(!busy);
        scan.setAlpha(busy?0.6f:1f);
        manual.setText(manualExpanded?"Masquer la saisie manuelle":"Saisie manuelle");
        // Preserve the read-only server address for phones already enrolled.
        server.setVisibility(idle && (linked || manualExpanded)?View.VISIBLE:View.GONE);
        serverLabel.setVisibility(server.getVisibility());
        server.setEnabled(enrolling && !busy);
        learn.setVisibility(idle?View.VISIBLE:View.GONE);
        unlink.setVisibility(idle && linked?View.VISIBLE:View.GONE);
        unlink.setEnabled(!busy);
        availability.setVisibility(idle && linked?View.VISIBLE:View.GONE);
        cloudAlerts.setVisibility(showBattery && directory.alerts.offered()?View.VISIBLE:View.GONE);
        cloudAlerts.setChecked(directory.alerts.enabled());
        cloudAlerts.setText(directory.alerts.enabled() && !directory.alerts.ready()?
            "Alertes Firebase en attente · liaison directe active":"Alertes Firebase en complément de l’annuaire");
        resumeAfterBoot.setVisibility(idle && linked && background?View.VISIBLE:View.GONE);
        resumeAfterBoot.setChecked(directory.resumeAfterBoot());
        availability.setText(background?"Désactiver les demandes en arrière-plan":"Activer les demandes en arrière-plan");
        for (View input:new View[]{code,verify}) {
            input.setVisibility(manualExpanded?View.VISIBLE:View.GONE);
            input.setEnabled(!busy);
        }
    }
    // Inline advice is only shown while the user is looking at the idle phone.
    // Polls, boot broadcasts and incoming sessions must never launch Settings.
    private void refreshBattery() {
        batteryState(getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(getPackageName()));
    }
    void batteryState(boolean exempt) {
        batteryExempt=exempt;
        boolean offer=!batteryExempt && !getPreferences(MODE_PRIVATE).getBoolean(BATTERY_ADVICE_SEEN,false);
        if (offer) getPreferences(MODE_PRIVATE).edit().putBoolean(BATTERY_ADVICE_SEEN,true).apply();
        displayBattery(!batteryExempt && (offer || batteryExpanded));
    }
    private boolean canRequestBatteryExemption() {
        return checkSelfPermission(Manifest.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS)
            ==PackageManager.PERMISSION_GRANTED;
    }
    private void displayBattery(boolean expand) {
        batteryExpanded=batteryVisible && expand;
        batteryTip.setVisibility(batteryExpanded?View.VISIBLE:View.GONE);
        batteryLater.setVisibility(batteryTip.getVisibility());
        batterySettings.setVisibility(batteryVisible?View.VISIBLE:View.GONE);
        if (batteryExpanded) {
            boolean direct=canRequestBatteryExemption();
            batteryTip.setText(direct?R.string.battery_tip:R.string.battery_manual);
            batterySettings.setText(direct?R.string.battery_request:R.string.battery_open);
        } else {
            batterySettings.setText(batteryExempt?R.string.battery_exempt:R.string.battery_optimized);
        }
    }
    private void batteryAction() {
        if (Session.active!=null || !directory.listening()) return;
        if (!batteryExpanded && !batteryExempt) {
            displayBattery(true);
            return;
        }
        displayBattery(false);
        android.net.Uri app=android.net.Uri.fromParts("package",getPackageName(),null);
        // Only a local tap can open the system confirmation. A refusal just
        // returns to onResume(), which reads the actual policy from Android.
        if (!batteryExempt && canRequestBatteryExemption() &&
                !getSystemService(PowerManager.class).isIgnoringBatteryOptimizations(getPackageName())) {
            try {
                startActivity(new Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,app));
                return;
            } catch (android.content.ActivityNotFoundException | SecurityException unavailable) {
                // Some manufacturers expose only the application's settings page.
            }
        }
        try {
            startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,app));
        } catch (android.content.ActivityNotFoundException | SecurityException unavailable) {
            Toast.makeText(this,"Ouvrez Paramètres → Applications → WeRemote Assistance → Batterie.",Toast.LENGTH_LONG).show();
        }
    }
    void offerBackground() {
        new AlertDialog.Builder(this).setTitle("Recevoir les demandes en arrière-plan ?")
            .setMessage("Vous pourrez recevoir les demandes après fermeture de la fenêtre et les désactiver depuis la notification. La reprise après redémarrage est facultative. Chaque partage exige votre accord.")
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
        if (Session.active!=null || directory.linked() || isFinishing()) return;
        if (!getPackageManager().hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY)) {
            showManual(true);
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
            showManual(true);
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
                showManual(true);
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
        if (Session.active!=null || directory.linked()) return;
        String raw=code.getText().toString();
        String token=Channel.normalize(raw);
        if (raw.contains("|") || DirectoryClient.enrollment(token)) {
            confirmServer(raw);
            return;
        }
        String host=manualServer();
        if (!Enrollment.validServer(host)) {server.setError("Serveur HTTPS invalide");return;}
        if (!Channel.valid(token) && !Channel.shortCode(token)) {code.setError("Entrez les 9 chiffres reçus ou le code WR-…"); return;}
        try {
            new Session(this,token,host);
            joining();
        } catch(Exception e) { ended("Connexion impossible."); }
    }
    private String manualServer() {
        return server.getText().toString().trim().toLowerCase(java.util.Locale.ROOT);
    }
    private void confirmServer(String raw) {
        if (Session.active!=null || directory.linked() || isFinishing()) return;
        final Enrollment invitation;
        try { invitation=new Enrollment(raw,manualServer()); }
        catch(IllegalArgumentException invalid) {
            status.setText("Invitation WeRemote ou serveur invalide.");
            return;
        }
        code.setText("");
        AlertDialog confirm=new AlertDialog.Builder(this)
            .setTitle("Vérifiez l’invitation")
            .setMessage(invitation.review())
            .setNegativeButton("Annuler",null)
            .setPositiveButton("Vérifier",(d,w)->{
                if (Session.active!=null || directory.linked() || isFinishing()) return;
                server.setText(invitation.server);
                directory.preview(invitation);
            }).create();
        confirm.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        confirm.show();
        confirm.getButton(AlertDialog.BUTTON_POSITIVE).setFilterTouchesWhenObscured(true);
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
        if (batteryVisible && directory.listening() && Session.active==null) refreshBattery();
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
        status.setText("Vérifiez votre interlocuteur\n"+s.identity+"\nRefusez toute demande inattendue.");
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
        new AlertDialog.Builder(this).setTitle("Autoriser ce partage ?")
            .setMessage(s.identity+"\n\nVotre écran sera visible pendant 20 minutes au maximum. Fermez les applications sensibles et masquez les notifications privées. Ne saisissez aucun mot de passe. "+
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
                confirmServer(raw);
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
        livePage.setVisibility(View.VISIBLE);
        onAir.setVisibility(View.VISIBLE);
        onAir.postOnAnimation(()->onAir.postOnAnimation(()->{
            if (Session.active==active && active!=null && active.sharing && !isDestroyed() && !isFinishing())
                getWindow().clearFlags(WindowManager.LayoutParams.FLAG_SECURE);
        }));
        share.setVisibility(View.GONE);
        touch.setVisibility(View.GONE);
        stop.setVisibility(View.VISIBLE);
        options();
    }
    void ended(String message) {
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        closeOperatorDialog();
        livePage.setVisibility(View.GONE);
        onAir.setVisibility(View.GONE);
        page.setVisibility(View.VISIBLE);
        pending=null;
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
    private void closeOperatorDialog() {
        if (operatorDialog!=null) operatorDialog.dismiss();
        operatorDialog=null;
    }
    @Override protected void onDestroy() {
        closeOperatorDialog();
        Session s=Session.active;
        if (s!=null && s.screen.get()==this) {
            s.screen.clear();
            if (!s.sharing && !(s.registered() && directory.listening())) s.end("Annulé");
            else if (!s.sharing && s.identity!=null) directory.incoming(s);
        }
        super.onDestroy();
    }
}
