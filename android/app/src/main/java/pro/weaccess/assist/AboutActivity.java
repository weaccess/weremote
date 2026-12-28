package pro.weaccess.assist;

import android.app.Activity;
import android.content.Intent;
import android.content.res.ColorStateList;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.net.Uri;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

// Public help only. Never display a code, an account, a frame or a device identifier here.
public final class AboutActivity extends Activity {
    private static final int BLUE=0xff2455cc, INK=0xff142e54, BODY=0xff415572;
    private LinearLayout column;
    private int dp(int n) {return Math.round(n*getResources().getDisplayMetrics().density);}
    private TextView line(String value,int size,int color,boolean bold) {
        TextView t=new TextView(this);
        t.setText(value);
        t.setTextSize(size);
        t.setTextColor(color);
        t.setLineSpacing(dp(2),1);
        t.setPadding(0,0,0,dp(9));
        if (bold) t.setTypeface(Typeface.DEFAULT_BOLD);
        column.addView(t);
        return t;
    }
    private void card(String title,String copy) {
        LinearLayout parent=column;
        column=new LinearLayout(this);
        column.setOrientation(LinearLayout.VERTICAL);
        GradientDrawable bg=new GradientDrawable();
        bg.setColor(Color.WHITE);
        bg.setCornerRadius(dp(15));
        column.setBackground(bg);
        column.setPadding(dp(18),dp(15),dp(18),dp(6));
        LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);
        lp.bottomMargin=dp(12);
        parent.addView(column,lp);
        line(title,17,BLUE,true);
        line(copy,15,BODY,false);
        column=parent;
    }
    private void button(String text,Runnable action) {
        Button b=new Button(this);
        b.setText(text);b.setAllCaps(false);
        b.setTextColor(Color.WHITE);b.setBackgroundTintList(ColorStateList.valueOf(BLUE));
        b.setOnClickListener(v->action.run());
        column.addView(b);
    }
    @Override public void onCreate(Bundle state) {
        super.onCreate(state);
        boolean privacy=getIntent().getBooleanExtra("privacy",false);
        ScrollView scroll=new ScrollView(this);
        scroll.setFitsSystemWindows(true);
        scroll.setBackgroundColor(0xfff0f5ff);
        column=new LinearLayout(this);
        column.setPadding(dp(22),dp(28),dp(22),dp(28));
        column.setOrientation(LinearLayout.VERTICAL);
        scroll.addView(column);
        setContentView(scroll);
        TextView brand=line("WeRemote",19,BLUE,true);
        brand.setGravity(Gravity.CENTER_VERTICAL);
        brand.setCompoundDrawablesWithIntrinsicBounds(R.drawable.mark,0,0,0);
        brand.setCompoundDrawablePadding(dp(10));
        if (!privacy) {
            line("Demander de l’aide",27,INK,true);
            line("Seul un technicien connecté à la console de votre organisation peut lancer une demande.",16,BODY,false);
            card("1   Connectez votre téléphone","Scannez le QR code d’inscription. Sans QR code, ouvrez « Saisie manuelle » pour entrer le serveur et le code WR ou les neuf chiffres du support.");
            card("2   Vérifiez la demande","Vérifiez l’adresse e-mail du technicien et son organisation. Refusez toute demande inattendue.");
            card("3   Gardez la main","Le support indique où appuyer. Vous seul manipulez le téléphone. La voix est facultative. Arrêtez la session depuis la notification.");
            button("Mes données et mes choix",()->startActivity(new Intent(this,AboutActivity.class).putExtra("privacy",true)));
        } else {
            line("Vos choix de partage",27,INK,true);
            card("Alertes Firebase facultatives","Sur le cloud WeRemote, vous pouvez autoriser Google à transmettre une alerte en cas de retard. Google traite un identifiant d’installation et les métadonnées de livraison. Aucune image, identité du support ou clé de session ne passe par Firebase. Décochez l’option pour arrêter ces alertes.");
            card("Écran et notifications","Avec votre accord, le support voit l’écran partagé pendant 20 minutes au maximum. Masquez vos notifications privées. Ne saisissez aucun mot de passe.");
            card("Conversation facultative","Si vous l’acceptez pour cette session, le micro transmet votre voix au technicien. Coupez-le ou quittez l’appel à tout moment. WeRemote ne conserve ni le son ni la vidéo.");
            card("Inscription facultative","Si vous inscrivez le téléphone, votre organisation voit son modèle et sa disponibilité. Pour le dissocier, utilisez « Retirer ce téléphone ».");
            button("Politique de confidentialité",()->{
                try {startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse("https://"+BuildConfig.WEB_HOST+"/confidentialite")));}
                catch(android.content.ActivityNotFoundException missing) {
                    android.widget.Toast.makeText(this,BuildConfig.WEB_HOST+"/confidentialite",android.widget.Toast.LENGTH_LONG).show();
                }
            });
        }
        TextView back=line("Retour",16,BLUE,true);
        back.setPadding(0,dp(14),0,dp(14));
        back.setGravity(Gravity.CENTER);back.setOnClickListener(v->finish());
    }
}
