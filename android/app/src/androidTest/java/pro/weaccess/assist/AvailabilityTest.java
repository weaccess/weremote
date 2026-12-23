package pro.weaccess.assist;

import android.Manifest;
import android.app.Instrumentation;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.os.Build;
import android.os.PatternMatcher;
import android.os.PowerManager;
import android.os.SystemClock;
import android.provider.Settings;
import android.view.View;
import android.widget.Button;
import android.view.WindowManager;
import androidx.test.platform.app.InstrumentationRegistry;
import java.util.function.BooleanSupplier;
import okhttp3.Request;
import okhttp3.WebSocket;
import okio.ByteString;
import org.junit.Test;
import static org.junit.Assert.*;

// No registered key, network, screen capture, or gesture capability in this test.
public class AvailabilityTest {
    static void waitFor(BooleanSupplier condition) {
        for (int i=0;i<80;i++) {
            if (condition.getAsBoolean()) return;
            SystemClock.sleep(100);
        }
        fail("Timed out waiting for availability state");
    }
    static boolean notification(Context app,int id) {
        for (android.service.notification.StatusBarNotification item:
                app.getSystemService(NotificationManager.class).getActiveNotifications())
            if (item.getId()==id) return true;
        return false;
    }
    private static boolean protectedForm(SupportActivity activity) {
        return (activity.getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)!=0;
    }
    private static IntentFilter batteryIntent(String action,String packageName) {
        IntentFilter filter=new IntentFilter(action);
        filter.addDataScheme("package");
        filter.addDataSchemeSpecificPart(packageName,PatternMatcher.PATTERN_LITERAL);
        return filter;
    }
    // Intercept both package-specific intents. Never change system battery policy.
    private void checkBatteryAdvice(Instrumentation test,SupportActivity activity) {
        String pkg=activity.getPackageName();
        Instrumentation.ActivityMonitor direct=test.addMonitor(
            batteryIntent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS,pkg),null,true);
        Instrumentation.ActivityMonitor details=test.addMonitor(
            batteryIntent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,pkg),null,true);
        try {
            test.runOnMainSync(()->{
                View tip=activity.findViewById(R.id.battery_tip);
                View later=activity.findViewById(R.id.battery_later);
                Button action=activity.findViewById(R.id.battery_settings);
                assertEquals(View.VISIBLE,action.getVisibility());
                assertEquals(android.content.pm.PackageManager.PERMISSION_GRANTED,
                    activity.checkSelfPermission(Manifest.permission.REQUEST_IGNORE_BATTERY_OPTIMIZATIONS));
                boolean exempt=activity.getSystemService(PowerManager.class)
                    .isIgnoringBatteryOptimizations(activity.getPackageName());
                if (exempt) {
                    assertEquals(View.GONE,tip.getVisibility());
                    assertEquals(activity.getString(R.string.battery_exempt),action.getText().toString());
                } else {
                    assertEquals(View.VISIBLE,tip.getVisibility());
                    later.performClick();
                    PhoneDirectory.get(activity).render();
                    assertEquals(View.GONE,tip.getVisibility());
                    assertEquals(View.GONE,later.getVisibility());
                    assertEquals(activity.getString(R.string.battery_optimized),action.getText().toString());
                    assertTrue(PhoneDirectory.get(activity).listening());
                    action.performClick();
                    assertEquals(View.VISIBLE,tip.getVisibility());
                    assertEquals(activity.getString(R.string.battery_request),action.getText().toString());
                }
                assertEquals(0,direct.getHits());
                assertEquals(0,details.getHits());
                action.performClick();
                assertEquals(exempt?0:1,direct.getHits());
                assertEquals(exempt?1:0,details.getHits());
                // Declining the confirmation must not launch another settings screen.
                activity.batteryState(exempt);
                PhoneDirectory.get(activity).render();
                assertEquals(View.GONE,tip.getVisibility());
                assertEquals(exempt?0:1,direct.getHits());
                assertEquals(exempt?1:0,details.getHits());
                // Simulate the two possible results when returning from Settings.
                activity.batteryState(true);
                assertEquals(activity.getString(R.string.battery_exempt),action.getText().toString());
                assertEquals(View.GONE,tip.getVisibility());
                action.performClick();
                assertEquals(exempt?0:1,direct.getHits());
                assertEquals(exempt?2:1,details.getHits());
                activity.batteryState(false);
                assertEquals(activity.getString(exempt?R.string.battery_request:R.string.battery_optimized),action.getText().toString());
                assertEquals(exempt?View.VISIBLE:View.GONE,tip.getVisibility());
                activity.batteryState(exempt);
                assertTrue(PhoneDirectory.get(activity).listening());
                assertFalse(PhoneDirectory.get(activity).resumeAfterBoot());
            });
        } finally {
            test.removeMonitor(direct);
            test.removeMonitor(details);
        }
    }
    @Test public void visibleListenerAndLocalConsent() throws Exception {
        Instrumentation test=InstrumentationRegistry.getInstrumentation();
        Context app=test.getTargetContext();
        SharedPreferences prefs=app.getSharedPreferences("directory",Context.MODE_PRIVATE);
        assertFalse(prefs.getBoolean("linked",false));
        assertFalse(DirectoryClient.store().containsAlias("weremote-directory-v1"));
        if (Build.VERSION.SDK_INT>=33)
            test.getUiAutomation().grantRuntimePermission(app.getPackageName(),Manifest.permission.POST_NOTIFICATIONS);
        Intent open=new Intent(app,SupportActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        SupportActivity first=(SupportActivity)test.startActivitySync(open);
        try {
            test.runOnMainSync(()->{
                assertEquals(View.GONE,first.findViewById(R.id.battery_settings).getVisibility());
                first.getPreferences(Context.MODE_PRIVATE).edit().remove(SupportActivity.BATTERY_ADVICE_SEEN).apply();
                prefs.edit().putBoolean("linked",true).apply();
                PhoneDirectory.get(app).background(true);
            });
            waitFor(()->notification(app,24));
            checkBatteryAdvice(test,first);
            test.runOnMainSync(first::finishAndRemoveTask);
            waitFor(first::isDestroyed);
            assertTrue(notification(app,24));
            WebSocket.Factory fake=(request,listener)->new WebSocket() {
                {assertEquals("https://directory.local.test:8443/v1/android/assist",request.url().toString());}
                public Request request(){return request;}
                public long queueSize(){return 0;}
                public boolean send(String data){return true;}
                public boolean send(ByteString data){return true;}
                public boolean close(int code,String reason){return true;}
                public void cancel(){}
            };
            Session s=new Session(app,"ABCDEFGHJKLMNPQRSTUVWXYZ",fake,"Demo","directory.local.test:8443");
            s.onMessage(null,"{\"id\":\"00000000000000000000000000000000\",\"operator\":\"sophie@support.example\",\"organization\":\"Demo\",\"hevc\":false}");
            waitFor(()->notification(app,25));
            org.junit.Assert.assertEquals("Technicien · sophie@support.example\nOrganisation · Demo",s.identity);
            for (android.service.notification.StatusBarNotification item:
                    app.getSystemService(NotificationManager.class).getActiveNotifications()) {
                if (item.getId()==25) {
                    org.junit.Assert.assertEquals(s.identity,item.getNotification().extras.getCharSequence(
                        android.app.Notification.EXTRA_BIG_TEXT).toString());
                }
            }
            assertFalse(s.sharing);
            SupportActivity second=(SupportActivity)test.startActivitySync(open);
            waitFor(()->!notification(app,25));
            assertSame(second,s.screen.get());
            assertEquals(View.GONE,second.findViewById(R.id.battery_settings).getVisibility());
            assertFalse(s.sharing);
            assertTrue(protectedForm(second));
            // Exercise the post-consent view with the fake socket only.
            test.runOnMainSync(s::start);
            waitFor(()->!protectedForm(second));
            test.runOnMainSync(()->s.end("Terminé"));
            assertTrue(protectedForm(second));
            test.runOnMainSync(()->{
                assertEquals(View.VISIBLE,second.findViewById(R.id.battery_settings).getVisibility());
                assertEquals(View.GONE,second.findViewById(R.id.battery_tip).getVisibility());
                second.finishAndRemoveTask();
            });
        } finally {
            test.runOnMainSync(()->{
                if (Session.active!=null) Session.active.end("Terminé");
                PhoneDirectory.get(app).background(false);
                prefs.edit().remove("linked").remove("background").apply();
                first.getPreferences(Context.MODE_PRIVATE).edit().remove(SupportActivity.BATTERY_ADVICE_SEEN).apply();
            });
            waitFor(()->!notification(app,24) && !notification(app,25));
        }
    }
}
