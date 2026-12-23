package pro.weaccess.assist;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.os.UserManager;

// BOOT_COMPLETED runs after the first unlock. Use only the enrolled profile's
// credential-protected preferences. Never restore an intervention or open UI.
public final class BootReceiver extends BroadcastReceiver {
    @Override public void onReceive(Context context,Intent intent) {
        if (intent==null || !Intent.ACTION_BOOT_COMPLETED.equals(intent.getAction()) ||
                !context.getSystemService(UserManager.class).isUserUnlocked()) return;
        PhoneDirectory directory=PhoneDirectory.get(context);
        if (!directory.resumeAfterBoot() || directory.listening() ||
                !AvailabilityService.notificationsAllowed(context)) return;
        try {
            context.startForegroundService(new Intent(context,AvailabilityService.class)
                .setAction(Intent.ACTION_BOOT_COMPLETED));
        } catch (IllegalStateException | SecurityException restricted) {
            // Respect Android's background restrictions. Opening the app can resume availability.
        }
    }
}
