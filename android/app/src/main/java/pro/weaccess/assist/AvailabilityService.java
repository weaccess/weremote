package pro.weaccess.assist;

import android.Manifest;
import android.app.*;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;

// This service only receives requests. It has no capture grant and cannot
// launch the projection UI. A tap opens the normal local consent screen.
public final class AvailabilityService extends Service {
    private static final String READY="availability", REQUEST="assistance_requests";
    private static final int LISTENING=24, INCOMING=25, HINT=26;
    private static final int IMMUTABLE=PendingIntent.FLAG_IMMUTABLE;
    private NotificationManager notifications;
    private PhoneDirectory directory;
    private Session ringing;

    @Override public IBinder onBind(Intent intent) {return null;}
    @Override public void onCreate() {
        super.onCreate();
        directory=PhoneDirectory.get(this);
        notifications=getSystemService(NotificationManager.class);
        notifications.createNotificationChannel(new NotificationChannel(READY,
            "Disponibilité en arrière-plan",NotificationManager.IMPORTANCE_LOW));
        notifications.createNotificationChannel(new NotificationChannel(REQUEST,
            "Demandes d’assistance",NotificationManager.IMPORTANCE_HIGH));
    }
    private static boolean enabled(NotificationChannel channel) {
        return channel!=null && channel.getImportance()!=NotificationManager.IMPORTANCE_NONE;
    }
    static boolean notificationsAllowed(Context context) {
        if (Build.VERSION.SDK_INT>=33 &&
                context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)
            return false;
        NotificationManager manager=context.getSystemService(NotificationManager.class);
        return manager.areNotificationsEnabled() && enabled(manager.getNotificationChannel(READY)) &&
            enabled(manager.getNotificationChannel(REQUEST));
    }
    boolean notificationsAllowed() {return notificationsAllowed(this);}
    private static PendingIntent open(Context context) {
        Intent show=new Intent(context,SupportActivity.class)
            .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP|Intent.FLAG_ACTIVITY_SINGLE_TOP);
        return PendingIntent.getActivity(context,LISTENING,show,IMMUTABLE);
    }
    static void hint(Context context) {
        Notification alert=new Notification.Builder(context,REQUEST)
            .setSmallIcon(R.drawable.mark).setContentTitle("WeRemote · Demande d’assistance")
            .setContentText("Ouvrez WeRemote pour vérifier la demande auprès de votre annuaire.")
            .setVisibility(Notification.VISIBILITY_PRIVATE).setContentIntent(open(context))
            .setOnlyAlertOnce(true).setAutoCancel(true).setTimeoutAfter(45000).build();
        try {context.getSystemService(NotificationManager.class).notify(HINT,alert);}
        catch(SecurityException denied) { /* permission changed */ }
    }
    static void dismissHint(Context context) {
        context.getSystemService(NotificationManager.class).cancel(HINT);
    }
    private PendingIntent action(String action,int id) {
        return PendingIntent.getService(this,id,new Intent(this,AvailabilityService.class).setAction(action),
            IMMUTABLE|PendingIntent.FLAG_CANCEL_CURRENT);
    }
    private static Notification.Action button(String label,PendingIntent intent) {
        return new Notification.Action.Builder((android.graphics.drawable.Icon)null,label,intent).build();
    }
    @Override public int onStartCommand(Intent intent,int flags,int startId) {
        String command=intent==null?null:intent.getAction();
        if (Intent.ACTION_BOOT_COMPLETED.equals(command) && !directory.resumeAfterBoot()) {
            // The user may have opted out while Android queued the start.
            if (directory.listening()) return START_STICKY;
            stopSelf(startId);
            return START_NOT_STICKY;
        }
        if ("decline".equals(command)) {
            if (ringing!=null && ringing==Session.active && !ringing.sharing)
                ringing.end("Demande refusée.");
            if (!directory.listening()) stopSelf();
            return START_NOT_STICKY;
        }
        if ("stop".equals(command) || !directory.background() || !notificationsAllowed()) {
            directory.background(false);
            stopSelf();
            return START_NOT_STICKY;
        }
        PendingIntent stop=action("stop",LISTENING);
        Notification.Builder ready=new Notification.Builder(this,READY)
            .setSmallIcon(R.drawable.mark).setContentTitle("WeRemote · Disponible")
            .setContentText("Réception des demandes active. Votre accord reste obligatoire.")
            .setContentIntent(open(this)).setOngoing(true).setOnlyAlertOnce(true)
            .addAction(button("Désactiver l’arrière-plan",stop)).setDeleteIntent(stop);
        if (Build.VERSION.SDK_INT>=31)
            ready.setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE);
        Notification notification=ready.build();
        try {
            if (Build.VERSION.SDK_INT>=34)
                startForeground(LISTENING,notification,ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE);
            else startForeground(LISTENING,notification);
            directory.started(this);
        } catch(RuntimeException denied) {
            directory.unavailable();
            stopSelf();
            return START_NOT_STICKY;
        }
        // Only restore the user's visible availability, never a sharing session.
        return START_STICKY;
    }
    void notifyRequest(Session session) {
        dismissHint(this);
        if (ringing==session) return;
        if (!notificationsAllowed()) {
            session.end("Notifications indisponibles.");
            directory.unavailable();
            return;
        }
        ringing=session;
        PendingIntent decline=action("decline",INCOMING);
        Notification request=new Notification.Builder(this,REQUEST)
            .setSmallIcon(R.drawable.mark).setContentTitle("Demande d’assistance WeRemote")
            .setStyle(new Notification.BigTextStyle().bigText(session.identity))
            .setContentText(session.identity).setVisibility(Notification.VISIBILITY_PRIVATE)
            .setCategory(Notification.CATEGORY_EVENT).setContentIntent(open(this))
            .setTimeoutAfter(120000).setDeleteIntent(decline)
            .addAction(button("Refuser",decline)).addAction(button("Examiner",open(this))).build();
        notifications.notify(INCOMING,request);
    }
    void dismissRequest() {
        ringing=null;
        notifications.cancel(INCOMING);
    }
    @Override public void onDestroy() {
        dismissRequest();
        directory.stopped(this);
        stopForeground(STOP_FOREGROUND_REMOVE);
        super.onDestroy();
    }
}
