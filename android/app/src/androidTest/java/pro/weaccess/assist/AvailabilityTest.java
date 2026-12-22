package pro.weaccess.assist;

import android.Manifest;
import android.app.Instrumentation;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;
import android.os.SystemClock;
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
    private static void waitFor(BooleanSupplier condition) {
        for (int i=0;i<80;i++) {
            if (condition.getAsBoolean()) return;
            SystemClock.sleep(100);
        }
        fail("Timed out waiting for availability state");
    }
    private static boolean notification(Context app,int id) {
        for (android.service.notification.StatusBarNotification item:
                app.getSystemService(NotificationManager.class).getActiveNotifications())
            if (item.getId()==id) return true;
        return false;
    }
    private static boolean protectedForm(SupportActivity activity) {
        return (activity.getWindow().getAttributes().flags & WindowManager.LayoutParams.FLAG_SECURE)!=0;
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
                prefs.edit().putBoolean("linked",true).apply();
                PhoneDirectory.get(app).background(true);
            });
            waitFor(()->notification(app,24));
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
            assertFalse(s.sharing);
            assertTrue(protectedForm(second));
            // Exercise the post-consent view with the fake socket only.
            test.runOnMainSync(s::start);
            waitFor(()->!protectedForm(second));
            test.runOnMainSync(()->s.end("Terminé"));
            assertTrue(protectedForm(second));
            test.runOnMainSync(second::finishAndRemoveTask);
        } finally {
            test.runOnMainSync(()->{
                if (Session.active!=null) Session.active.end("Terminé");
                PhoneDirectory.get(app).background(false);
                prefs.edit().remove("linked").remove("background").apply();
            });
            waitFor(()->!notification(app,24) && !notification(app,25));
        }
    }
}
