package pro.weaccess.assist;

import android.accessibilityservice.AccessibilityService;
import android.accessibilityservice.GestureDescription;
import android.app.KeyguardManager;
import android.graphics.Path;
import android.graphics.Point;
import android.os.PowerManager;
import android.os.SystemClock;
import android.view.Display;
import android.view.WindowManager;
import android.view.accessibility.AccessibilityEvent;
import java.util.Locale;

// Only the foreground package name is consulted. No window contents, text,
// keyboard events, global actions, persistent target or background approval.
public final class TouchService extends AccessibilityService {
    static TouchService current;
    private String foreground="";
    private boolean executing;
    private long lastGesture;

    static boolean ordinary(String name) {
        String p=name.toLowerCase(Locale.ROOT);
        return !p.isEmpty() && !p.equals("android") && !p.startsWith("com.android.") &&
            !p.contains("permissioncontroller") && !p.contains("systemui") &&
            !p.contains("settings") && !p.contains("installer") && !p.contains("launcher") &&
            !p.contains("keyguard") && !p.contains("inputmethod") && !p.contains("keyboard");
    }
    @Override public void onServiceConnected() {
        Session s=Session.active;
        if (s==null || s.identity==null || s.sharing) { disableSelf(); return; }
        current=this;
    }
    @Override public void onAccessibilityEvent(AccessibilityEvent event) {
        if (current!=this || event.getEventType()!=AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED) return;
        Session s=Session.active;
        if (s==null || !s.sharing || !s.touch) return;
        foreground=event.getPackageName()==null?"":event.getPackageName().toString();
        // After a window change, wait for a fresh frame from the approved app.
        s.controllableAfter=foreground.equals(s.target) && ordinary(foreground)
            ? SystemClock.elapsedRealtime()+250 : Long.MAX_VALUE;
    }
    private final GestureResultCallback result=new GestureResultCallback() {
        @Override public void onCompleted(GestureDescription gesture) {executing=false;}
        @Override public void onCancelled(GestureDescription gesture) {executing=false;}
    };
    void apply(Session s,int[] q) {
        long now=SystemClock.elapsedRealtime();
        if (current!=this || s!=Session.active || !s.controllable() || executing || now-lastGesture<180 ||
            !ordinary(foreground) || !foreground.equals(s.target) || foreground.equals(getPackageName()) ||
            getSystemService(KeyguardManager.class).isKeyguardLocked() ||
            !getSystemService(PowerManager.class).isInteractive()) return;
        Display screen=getSystemService(WindowManager.class).getDefaultDisplay();
        Point size=new Point();
        screen.getRealSize(size);
        if (screen.getRotation()!=s.rotation || size.x!=s.width || size.y!=s.height) return;
        float x=q[0]*size.x/10000f,y=q[1]*size.y/10000f,u=q[2]*size.x/10000f,v=q[3]*size.y/10000f;
        float density=getResources().getDisplayMetrics().density;
        if (Math.min(y,v)<48*density || Math.max(y,v)>size.y-48*density ||
            Math.min(x,u)<16*density || Math.max(x,u)>size.x-16*density) return;
        boolean swipe=Math.hypot(u-x,v-y)>12;
        Path path=new Path();
        path.moveTo(x,y);
        if (swipe) path.lineTo(u,v);
        GestureDescription.StrokeDescription action=new GestureDescription.StrokeDescription(path,0,swipe?380:70);
        lastGesture=now;
        executing=dispatchGesture(new GestureDescription.Builder().addStroke(action).build(),result,Session.ui);
    }
    void finishSession() {foreground="";disableSelf();}
    @Override public void onInterrupt() {
        foreground="";
        Session s=Session.active;
        if (s!=null) s.controllableAfter=Long.MAX_VALUE;
    }
    @Override public void onDestroy() {
        if (current==this) {
            current=null;
            Session s=Session.active;
            if (s!=null && s.touch) s.end("Gestes désactivés.");
        }
        super.onDestroy();
    }
}
