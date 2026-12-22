package pro.weaccess.assist;

import android.app.*;
import android.content.*;
import android.content.pm.ServiceInfo;
import android.graphics.*;
import android.hardware.display.*;
import android.media.*;
import android.media.projection.*;
import android.os.*;
import android.view.*;
import java.io.ByteArrayOutputStream;

public final class ShareService extends Service {
    private static final String CHANNEL="active";
    private Session session;
    private MediaProjection projection;
    private VirtualDisplay display;
    private ImageReader reader;
    private HandlerThread capture;
    private Display screen;
    private int rotation;
    private long nextFrame;
    private Handler images;
    private boolean scheduled;
    private final Runnable flush=()->{ scheduled=false; captureFrame(reader); };
    private final BroadcastReceiver off=new BroadcastReceiver() {
        public void onReceive(Context c,Intent intent) { finish(); }
    };
    private final Runnable watchdog=new Runnable() {
        @Override public void run() {
            if (session==null || session!=Session.active) return;
            if (getSystemService(KeyguardManager.class).isKeyguardLocked() ||
                !getSystemService(PowerManager.class).isInteractive() || screen.getRotation()!=rotation ||
                (session.touch && TouchService.current==null) ||
                !getSystemService(NotificationManager.class).areNotificationsEnabled()) {finish();return;}
            Session.ui.postDelayed(this,300);
        }
    };
    private final MediaProjection.Callback callback=new MediaProjection.Callback() {
        @Override public void onStop() { finish(); }
        @Override public void onCapturedContentResize(int width,int height) {
            if (session!=null && session.touch && (Math.abs(width-original.x)>2 || Math.abs(height-original.y)>2)) finish();
        }
    };
    private final Point original=new Point();
    @Override public IBinder onBind(Intent intent) { return null; }
    @Override public int onStartCommand(Intent intent,int flags,int startId) {
        if (intent==null || "stop".equals(intent.getAction())) { finish();return START_NOT_STICKY; }
        if (session!=null) return START_NOT_STICKY;
        session=Session.active;
        if (session==null) { stopSelf(); return START_NOT_STICKY; }
        try {
            NotificationManager nm=getSystemService(NotificationManager.class);
            nm.createNotificationChannel(new NotificationChannel(CHANNEL,"Partage en cours",NotificationManager.IMPORTANCE_LOW));
            if (nm.getNotificationChannel(CHANNEL).getImportance()==NotificationManager.IMPORTANCE_NONE)
                throw new IllegalStateException();
            PendingIntent stop=PendingIntent.getService(this,1,new Intent(this,ShareService.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
            PendingIntent open=PendingIntent.getActivity(this,2,new Intent(this,SupportActivity.class),PendingIntent.FLAG_IMMUTABLE);
            Notification notification=new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.mark)
                .setContentTitle(session.touch?"Partage et gestes assistés":"Écran partagé · Affichage seul")
                .setContentText(session.identity).setOngoing(true).setVisibility(Notification.VISIBILITY_PRIVATE)
                .setContentIntent(open).addAction(new Notification.Action.Builder((android.graphics.drawable.Icon)null,"Arrêter",stop).build())
                .setDeleteIntent(stop).build();
            if (Build.VERSION.SDK_INT>=29) startForeground(23,notification,ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION);
            else startForeground(23,notification);
            Intent grant=intent.getParcelableExtra("projection");
            projection=getSystemService(MediaProjectionManager.class).getMediaProjection(Activity.RESULT_OK,grant);
            screen=getSystemService(DisplayManager.class).getDisplay(Display.DEFAULT_DISPLAY);
            rotation=screen.getRotation();
            screen.getRealSize(original);
            projection.registerCallback(callback,Session.ui);
            float scale=Math.min(1f,1280f/Math.max(original.x,original.y));
            int w=Math.round(original.x*scale), h=Math.round(original.y*scale);
            capture=new HandlerThread("WeRemote frames");
            capture.start();
            reader=ImageReader.newInstance(w,h,PixelFormat.RGBA_8888,3);
            images=new Handler(capture.getLooper());
            reader.setOnImageAvailableListener(source->{
                // Read the latest available buffer at the next allowed time.
                // Otherwise a final change on a static screen could be lost.
                if (!scheduled) {
                    scheduled=true;
                    images.postAtTime(flush,nextFrame);
                }
            },images);
            display=projection.createVirtualDisplay("WeRemote",w,h,getResources().getDisplayMetrics().densityDpi,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,reader.getSurface(),null,null);
            if (display==null || (session.touch && TouchService.current==null)) throw new IllegalStateException();
            if (Build.VERSION.SDK_INT>=33) registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF),Context.RECEIVER_NOT_EXPORTED);
            else registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF));
            session.start();
            watchdog.run();
        } catch(Exception e) { finish(); }
        return START_NOT_STICKY;
    }
    private void captureFrame(ImageReader source) {
        try (Image image=source.acquireLatestImage()) {
            long now=SystemClock.uptimeMillis();
            if (image==null || now<nextFrame || !session.writable()) return;
            if (getSystemService(KeyguardManager.class).isKeyguardLocked() || screen.getRotation()!=rotation) {
                Session.ui.post(this::finish);return;
            }
            nextFrame=now+200;
            Image.Plane plane=image.getPlanes()[0];
            int w=image.getWidth(),h=image.getHeight(),stride=plane.getRowStride();
            if (plane.getPixelStride()!=4 || stride<w*4) throw new IllegalStateException();
            java.nio.ByteBuffer pixels=plane.getBuffer();
            if (stride!=w*4) {
                java.nio.ByteBuffer tight=java.nio.ByteBuffer.allocate(w*h*4);
                for (int y=0;y<h;y++) {
                    pixels.limit(y*stride+w*4);
                    pixels.position(y*stride);
                    tight.put(pixels);
                }
                tight.flip();
                pixels=tight;
            }
            Bitmap bitmap=Bitmap.createBitmap(w,h,Bitmap.Config.ARGB_8888);
            ByteArrayOutputStream output=new ByteArrayOutputStream();
            try {
                bitmap.copyPixelsFromBuffer(pixels);
                if (!bitmap.compress(Bitmap.CompressFormat.JPEG,64,output)) throw new IllegalStateException();
            } finally { bitmap.recycle(); }
            session.send(output.toByteArray());
        } catch(Exception e) { Session.ui.post(this::finish); }
    }
    private void finish() {
        if (session!=null) session.end("Partage arrêté. Pour changer d’orientation, recommencez avec un nouveau code.");
        stopSelf();
    }
    @Override public void onTaskRemoved(Intent intent) { finish(); }
    @Override public void onDestroy() {
        Session.ui.removeCallbacks(watchdog);
        try { unregisterReceiver(off); } catch(IllegalArgumentException ignored) {}
        if (display!=null) display.release();
        if (images!=null) images.removeCallbacksAndMessages(null);
        if (reader!=null) reader.close();
        if (capture!=null) capture.quitSafely();
        if (projection!=null) {
            projection.unregisterCallback(callback);
            projection.stop();
        }
        if (session!=null) session.end("Partage terminé.");
        stopForeground(STOP_FOREGROUND_REMOVE);
        super.onDestroy();
    }
}
