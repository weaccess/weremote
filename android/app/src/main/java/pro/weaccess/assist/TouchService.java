package pro.weaccess.assist;

import android.accessibilityservice.AccessibilityService;
import android.accessibilityservice.GestureDescription;
import android.app.KeyguardManager;
import android.graphics.*;
import android.os.PowerManager;
import android.view.*;
import android.view.accessibility.AccessibilityEvent;
import android.widget.*;
import java.util.Locale;

// No access to window contents, text, keys, navigation commands or storage.
// A remote message can only draw a proposal. Dispatch requires a local tap.
public final class TouchService extends AccessibilityService {
    static TouchService current;
    private View proposal;
    private String foreground="";
    private final Runnable clear=this::dismiss;
    @Override public void onServiceConnected() {
        Session s=Session.active;
        if (s==null || s.identity==null || s.sharing) { disableSelf(); return; }
        current=this;
    }
    @Override public void onAccessibilityEvent(AccessibilityEvent event) {
        if (current!=this || event.getEventType()!=AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return;
        String name=event.getPackageName()==null?"":event.getPackageName().toString();
        if (proposal!=null && name.equals(getPackageName())) return;
        foreground=name;
        dismiss();
    }
    private boolean eligible(Session s) {
        if (s!=Session.active || !s.sharing || !s.touch || current!=this ||
            getSystemService(KeyguardManager.class).isKeyguardLocked() ||
            !getSystemService(PowerManager.class).isInteractive()) return false;
        String p=foreground.toLowerCase(Locale.ROOT);
        return !p.isEmpty() && !p.equals(getPackageName()) && !p.equals("android") &&
            !p.startsWith("com.android.") && !p.contains("permissioncontroller") && !p.contains("systemui") &&
            !p.contains("settings") && !p.contains("installer") && !p.contains("launcher") && !p.contains("keyguard");
    }
    private void dismiss() {
        Session.ui.removeCallbacks(clear);
        View old=proposal;
        proposal=null;
        if (old!=null) getSystemService(WindowManager.class).removeViewImmediate(old);
    }
    void propose(Session session,int[] q) {
        if (proposal!=null || !eligible(session)) return;
        WindowManager wm=getSystemService(WindowManager.class);
        Display screen=wm.getDefaultDisplay();
        Point size=new Point();
        screen.getRealSize(size);
        final int rotation=screen.getRotation();
        float x=q[0]*size.x/10000f,y=q[1]*size.y/10000f,u=q[2]*size.x/10000f,v=q[3]*size.y/10000f;
        boolean swipe=Math.hypot(u-x,v-y)>12;
        float density=getResources().getDisplayMetrics().density;
        float edge=48*density;
        if (Math.min(y,v)<edge || Math.max(y,v)>size.y-edge || Math.min(x,u)<1 || Math.max(x,u)>=size.x) return;
        FrameLayout root=new FrameLayout(this);
        root.setBackgroundColor(0x20000000);
        root.addView(new View(this) {
            @Override protected void onDraw(Canvas c) {
                Paint paint=new Paint(Paint.ANTI_ALIAS_FLAG);
                paint.setColor(0xff1961f0);
                paint.setStyle(Paint.Style.STROKE);
                paint.setStrokeWidth(4*density);
                c.drawCircle(x,y,15*density,paint);
                if (swipe) {
                    c.drawLine(x,y,u,v,paint);
                    c.drawCircle(u,v,6*density,paint);
                }
            }
        });
        LinearLayout bar=new LinearLayout(this);
        bar.setOrientation(LinearLayout.VERTICAL);
        bar.setPadding(16,12,16,12);
        bar.setBackgroundColor(0xff15243e);
        TextView label=new TextView(this);
        label.setTextColor(Color.WHITE);
        label.setText(swipe?"WeRemote · Glisser du grand au petit cercle ?":"WeRemote · Appuyer dans le cercle bleu ?");
        bar.addView(label);
        LinearLayout row=new LinearLayout(this);
        bar.addView(row);
        Button allow=button(row,"Appliquer"),deny=button(row,"Refuser"),stop=button(row,"Arrêter");
        allow.setEnabled(false);
        allow.postDelayed(()->allow.setEnabled(true),700);
        stop.setOnClickListener(vw->session.end("Assistance arrêtée."));
        deny.setOnClickListener(vw->dismiss());
        allow.setOnClickListener(vw->{
            if (proposal!=root) return;
            dismiss();
            if (!eligible(session) || rotation!=screen.getRotation()) return;
            Path path=new Path();
            path.moveTo(x,y);
            if (swipe) path.lineTo(u,v);
            GestureDescription.StrokeDescription action=new GestureDescription.StrokeDescription(path,0,swipe?420:80);
            dispatchGesture(new GestureDescription.Builder().addStroke(action).build(),null,null);
        });
        int gravity=y<size.y/2f?Gravity.BOTTOM:Gravity.TOP;
        root.addView(bar,new FrameLayout.LayoutParams(-1,-2,gravity));
        WindowManager.LayoutParams layout=new WindowManager.LayoutParams(-1,-1,
            WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT);
        try {
            root.setClickable(true);
            wm.addView(root,layout);
            proposal=root;
            Session.ui.postDelayed(clear,6000);
        } catch(RuntimeException e) { session.end("Gestes indisponibles."); }
    }
    private Button button(LinearLayout row,String text) {
        Button b=new Button(this);
        b.setText(text);
        b.setTextSize(13);
        b.setAllCaps(false);
        b.setFilterTouchesWhenObscured(true);
        row.addView(b,new LinearLayout.LayoutParams(0,-2,1));
        return b;
    }
    void finishSession() {dismiss();disableSelf();}
    @Override public void onInterrupt() {dismiss();}
    @Override public void onDestroy() {
        dismiss();
        if (current==this) current=null;
        Session s=Session.active;
        if (s!=null && s.touch) s.end("Gestes désactivés.");
        super.onDestroy();
    }
}
