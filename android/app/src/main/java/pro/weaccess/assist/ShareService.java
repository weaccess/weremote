package pro.weaccess.assist;

import android.app.*;
import android.content.*;
import android.content.pm.ServiceInfo;
import android.graphics.*;
import android.hardware.display.*;
import android.media.projection.*;
import android.os.*;
import android.view.*;

public final class ShareService extends Service {
    private static final String CHANNEL="active";
    private Session session;
    private MediaProjection projection;
    private Display screen;
    private int rotation;
    private final BroadcastReceiver off=new BroadcastReceiver() {
        public void onReceive(Context c,Intent intent) { finish(); }
    };
    private final Runnable watchdog=new Runnable() {
        @Override public void run() {
            if (session==null || session!=Session.active) return;
            if (getSystemService(KeyguardManager.class).isKeyguardLocked() ||
                !getSystemService(PowerManager.class).isInteractive() || screen.getRotation()!=rotation ||
                session.feedbackLost(SystemClock.elapsedRealtime()) ||
                getSystemService(NotificationManager.class).getNotificationChannel(CHANNEL).getImportance()==NotificationManager.IMPORTANCE_NONE ||
                !getSystemService(NotificationManager.class).areNotificationsEnabled()) {finish();return;}
            Session.ui.postDelayed(this,300);
        }
    };
    private final MediaProjection.Callback callback=new MediaProjection.Callback() {
        @Override public void onStop() { finish(); }
    };
    private final Point original=new Point();
    @Override public IBinder onBind(Intent intent) { return null; }
    private Notification notification() {
        PendingIntent stop=PendingIntent.getService(this,1,new Intent(this,ShareService.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
        PendingIntent open=PendingIntent.getActivity(this,2,new Intent(this,SupportActivity.class),PendingIntent.FLAG_IMMUTABLE);
        Notification.Builder builder=new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.mark)
            .setContentTitle(session.audio?"Écran partagé · "+session.voiceStatus:"Écran partagé · Affichage seul")
            .setStyle(new Notification.BigTextStyle().bigText(session.identity))
            .setContentText(session.identity).setOngoing(true).setVisibility(Notification.VISIBILITY_PRIVATE)
            .setContentIntent(open).addAction(new Notification.Action.Builder((android.graphics.drawable.Icon)null,"Arrêter",stop).build())
            .setDeleteIntent(stop);
        if (session.audio) {
            PendingIntent hangup=PendingIntent.getService(this,3,new Intent(this,ShareService.class).setAction("hangup"),PendingIntent.FLAG_IMMUTABLE);
            builder.addAction(new Notification.Action.Builder((android.graphics.drawable.Icon)null,"Quitter l’appel",hangup).build());
        }
        return builder.build();
    }
    private void foreground() {
        if (Build.VERSION.SDK_INT>=29) {
            int types=ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION;
            if (session.audio && Build.VERSION.SDK_INT>=30) types|=ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE;
            startForeground(23,notification(),types);
        } else startForeground(23,notification());
    }
    void voiceChanged() {
        try {
            if (!session.audio) foreground();
            else getSystemService(NotificationManager.class).notify(23,notification());
        } catch(SecurityException missingPermission) { finish(); }
    }
    @Override public int onStartCommand(Intent intent,int flags,int startId) {
        if (intent==null || "stop".equals(intent.getAction())) { finish();return START_NOT_STICKY; }
        if ("hangup".equals(intent.getAction())) {
            if (session!=null) session.stopVoice(true);
            else stopSelf();
            return START_NOT_STICKY;
        }
        if (session!=null) return START_NOT_STICKY;
        session=Session.active;
        if (session==null) { stopSelf(); return START_NOT_STICKY; }
        try {
            NotificationManager nm=getSystemService(NotificationManager.class);
            nm.createNotificationChannel(new NotificationChannel(CHANNEL,"Partage en cours",NotificationManager.IMPORTANCE_LOW));
            if (nm.getNotificationChannel(CHANNEL).getImportance()==NotificationManager.IMPORTANCE_NONE)
                throw new IllegalStateException();
            session.service=this;
            if (session.audio) session.voiceStatus="En attente du technicien";
            try { foreground(); }
            catch(SecurityException denied) {
                if (!session.audio) throw denied;
                session.audio=false;
                session.voiceStatus="Microphone indisponible · Partage sans appel";
                foreground();
            }
            Intent grant=intent.getParcelableExtra("projection");
            projection=getSystemService(MediaProjectionManager.class).getMediaProjection(Activity.RESULT_OK,grant);
            screen=getSystemService(DisplayManager.class).getDisplay(Display.DEFAULT_DISPLAY);
            rotation=screen.getRotation();
            screen.getRealSize(original);
            session.width=original.x;
            session.height=original.y;
            session.rotation=rotation;
            projection.registerCallback(callback,Session.ui);
            session.stream=new VideoStream(session,projection,original.x,original.y,getResources().getDisplayMetrics().densityDpi);
            if (Build.VERSION.SDK_INT>=33) registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF),Context.RECEIVER_NOT_EXPORTED);
            else registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF));
            session.start();
            session.stream.start();
            watchdog.run();
        } catch(Exception e) { finish(); }
        return START_NOT_STICKY;
    }
    private void finish() {
        if (session!=null) session.end("Partage arrêté. Pour changer d’orientation, recommencez avec un nouveau code.");
        stopSelf();
    }
    // The local stop notification and projection callback outlive the activity.
    @Override public void onDestroy() {
        Session.ui.removeCallbacks(watchdog);
        try { unregisterReceiver(off); } catch(IllegalArgumentException ignored) {}
        if (session!=null && session.stream!=null) session.stream.close();
        if (projection!=null) {
            projection.unregisterCallback(callback);
            projection.stop();
        }
        if (session!=null) session.end("Partage terminé.");
        stopForeground(STOP_FOREGROUND_REMOVE);
        super.onDestroy();
    }
}
