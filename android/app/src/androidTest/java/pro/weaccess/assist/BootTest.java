package pro.weaccess.assist;

import android.Manifest;
import android.app.Instrumentation;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Build;
import android.view.View;
import android.widget.CheckBox;
import androidx.test.platform.app.InstrumentationRegistry;
import org.junit.Test;
import static org.junit.Assert.*;
import static pro.weaccess.assist.AvailabilityTest.*;

// The CI emulator cold-boots after this test. Never enroll or contact a server.
public class BootTest {
    @Test public void prepareColdBoot() throws Exception {
        org.junit.Assume.assumeTrue("true".equals(InstrumentationRegistry.getArguments().getString("prepareBoot")));
        Instrumentation test=InstrumentationRegistry.getInstrumentation();
        Context app=test.getTargetContext();
        assertEquals("pro.weaccess.assist.pilot",app.getPackageName());
        SharedPreferences prefs=app.getSharedPreferences("directory",Context.MODE_PRIVATE);
        assertFalse(prefs.getBoolean("linked",false));
        assertFalse(DirectoryClient.store().containsAlias("weremote-directory-v1"));
        if (Build.VERSION.SDK_INT>=33)
            test.getUiAutomation().grantRuntimePermission(app.getPackageName(),Manifest.permission.POST_NOTIFICATIONS);
        Intent open=new Intent(app,SupportActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        SupportActivity activity=(SupportActivity)test.startActivitySync(open);
        PhoneDirectory directory=PhoneDirectory.get(app);
        CheckBox option=activity.findViewById(R.id.resume_after_boot);
        test.runOnMainSync(()->{
            assertEquals(View.GONE,option.getVisibility());
            directory.resumeAfterBoot(true);
            prefs.edit().putString("server","directory.local.test:8443").putBoolean("linked",true).apply();
            directory.background(true);
            assertEquals(View.VISIBLE,option.getVisibility());
            assertFalse(option.isChecked());
            assertFalse(directory.resumeAfterBoot());
            option.performClick();
            assertTrue(directory.resumeAfterBoot());
            option.performClick();
            assertFalse(directory.resumeAfterBoot());
            option.performClick();
        });
        waitFor(()->notification(app,24));
        for (android.service.notification.StatusBarNotification item:
                app.getSystemService(NotificationManager.class).getActiveNotifications())
            if (item.getId()==24) item.getNotification().actions[0].actionIntent.send();
        waitFor(()->!notification(app,24));
        test.runOnMainSync(()->{
            assertFalse(directory.background());
            assertEquals(View.GONE,option.getVisibility());
            directory.background(true);
            assertFalse(directory.resumeAfterBoot());
            option.performClick();
            assertTrue(directory.resumeAfterBoot());
        });
        test.waitForIdleSync();
        test.runOnMainSync(()->assertTrue("Opt-in lost after reactivation",directory.resumeAfterBoot()));
        waitFor(()->notification(app,24));
        test.runOnMainSync(()->assertTrue("No active listener",directory.listening()));
        test.runOnMainSync(activity::finishAndRemoveTask);
        waitFor(activity::isDestroyed);
        assertNull(Session.active);
        assertTrue(notification(app,24));
        assertTrue(prefs.edit().commit()); // Flush pending apply() writes before shutdown.
    }
}
