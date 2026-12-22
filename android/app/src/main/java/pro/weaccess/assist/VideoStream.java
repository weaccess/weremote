package pro.weaccess.assist;

import android.hardware.display.DisplayManager;
import android.hardware.display.VirtualDisplay;
import android.media.MediaCodec;
import android.media.MediaCodecInfo;
import android.media.MediaCodecList;
import android.media.MediaFormat;
import android.media.projection.MediaProjection;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.SystemClock;
import android.view.Surface;
import java.io.ByteArrayOutputStream;
import java.nio.ByteBuffer;
import java.util.Locale;

final class VideoStream extends MediaCodec.Callback {
    private final Session session;
    private final MediaProjection projection;
    private final HandlerThread thread=new HandlerThread("WeRemote video");
    private final Handler worker;
    private final int dpi;
    private final VideoSize full,hd;
    private final AdaptiveRate rate=new AdaptiveRate();
    private MediaCodec codec;
    private Surface input;
    private VirtualDisplay display;
    private boolean hevc,hardware,needKey=true;
    private byte[] config=new byte[0];
    private long syncRequested;
    private int applied;
    private boolean fixed;
    private volatile boolean closed;

    VideoStream(Session session, MediaProjection projection, int width, int height, int dpi) {
        this.session=session;
        this.projection=projection;
        full=VideoSize.fit(width,height,1920);
        hd=VideoSize.fit(width,height,1280);
        this.dpi=dpi;
        thread.start();
        worker=new Handler(thread.getLooper());
    }
    void start() { worker.post(()->select(session.hevc)); }
    void fallback() { worker.post(()->{ if (hevc) select(false); }); }
    private void fail() { Session.ui.post(()->session.end("Encodage vidéo indisponible sur cet appareil.")); }

    static boolean accelerated(MediaCodecInfo info) {
        if (Build.VERSION.SDK_INT>=29) return info.isHardwareAccelerated();
        String name=info.getName().toLowerCase(Locale.ROOT);
        return (name.startsWith("omx.") || name.startsWith("c2.")) &&
            !name.startsWith("omx.google.") && !name.startsWith("c2.android.") &&
            !name.startsWith("c2.google.") && !name.contains(".sw.") && !name.contains("software");
    }
    // Surface input avoids reading frames back to Java or compressing bitmaps.
    // Reuse the same projection and virtual display even on a decoder fallback.
    private void select(boolean offerHevc) {
        if (closed || Session.active!=session) return;
        try {
            releaseEncoder();
            MediaCodecInfo[] infos=new MediaCodecList(MediaCodecList.REGULAR_CODECS).getCodecInfos();
            for (int pass=offerHevc?0:1;pass<3;pass++) {
                hevc=pass==0;
                hardware=pass<2;
                String mime=hevc?MediaFormat.MIMETYPE_VIDEO_HEVC:MediaFormat.MIMETYPE_VIDEO_AVC;
                VideoSize[] sizes=hardware && !full.equals(hd)?new VideoSize[]{full,hd}:new VideoSize[]{hd};
                for (VideoSize size:sizes) for (MediaCodecInfo info:infos) {
                    if (!info.isEncoder() || accelerated(info)!=hardware) continue;
                    int width=size.width(),height=size.height();
                    try {
                        MediaCodecInfo.CodecCapabilities caps=info.getCapabilitiesForType(mime);
                        if (!caps.getVideoCapabilities().isSizeSupported(width,height)) continue;
                        boolean surface=false;
                        for (int color:caps.colorFormats)
                            if (color==MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface) surface=true;
                        if (!surface) continue;
                        configure(info,mime,caps,width,height);
                    } catch(Exception unsupported) {
                        releaseEncoder();
                        continue;
                    }
                    if (display==null) {
                        display=projection.createVirtualDisplay("WeRemote",width,height,dpi,
                            DisplayManager.VIRTUAL_DISPLAY_FLAG_AUTO_MIRROR,input,null,worker);
                        if (display==null) throw new IllegalStateException();
                    } else {
                        display.resize(width,height,dpi);
                        display.setSurface(input);
                    }
                    MediaCodec started=codec;
                    // Refresh text and icons once the initial transition has settled.
                    // Keep sending deltas if this encoder ignores the request.
                    worker.postDelayed(()->{
                        if (!closed && started==codec && !needKey && !session.slow &&
                            session.queued()<32_000 && session.delay(SystemClock.elapsedRealtime())<250)
                            requestKeyFrame();
                    },1200);
                    worker.postDelayed(()->{
                        if (!closed && started==codec && needKey) recover();
                    },4000);
                    return;
                }
            }
        } catch(Exception ignored) { /* Stop on projection failure. */ }
        fail();
    }
    private void configure(MediaCodecInfo info,String mime,MediaCodecInfo.CodecCapabilities caps,int width,int height) throws Exception {
        needKey=true;
        fixed=false;
        syncRequested=0;
        config=new byte[0];
        applied=rate.target;
        MediaFormat f=format(mime,caps,width,height,applied);
        codec=MediaCodec.createByCodecName(info.getName());
        codec.setCallback(this,worker);
        codec.configure(f,null,null,MediaCodec.CONFIGURE_FLAG_ENCODE);
        input=codec.createInputSurface();
        codec.start();
    }
    static MediaFormat format(String mime,MediaCodecInfo.CodecCapabilities caps,int width,int height,int applied) {
        MediaFormat f=MediaFormat.createVideoFormat(mime,width,height);
        f.setInteger(MediaFormat.KEY_COLOR_FORMAT,MediaCodecInfo.CodecCapabilities.COLOR_FormatSurface);
        f.setInteger(MediaFormat.KEY_BIT_RATE,applied);
        f.setInteger(MediaFormat.KEY_FRAME_RATE,30);
        f.setInteger(MediaFormat.KEY_I_FRAME_INTERVAL,2);
        f.setLong(MediaFormat.KEY_REPEAT_PREVIOUS_FRAME_AFTER,500_000L);
        if (Build.VERSION.SDK_INT>=29) {
            f.setFloat(MediaFormat.KEY_MAX_FPS_TO_ENCODER,30f);
            f.setInteger(MediaFormat.KEY_MAX_B_FRAMES,0);
        }
        // Some Oreo encoders reject an explicit profile without its level.
        // Leave the pair to the encoder. Surface input is ordinary 8-bit SDR.
        if (Build.VERSION.SDK_INT>=29 &&
            caps.getEncoderCapabilities().isBitrateModeSupported(MediaCodecInfo.EncoderCapabilities.BITRATE_MODE_CBR))
            f.setInteger(MediaFormat.KEY_BITRATE_MODE,MediaCodecInfo.EncoderCapabilities.BITRATE_MODE_CBR);
        return f;
    }
    private void recover() {
        if (hevc) select(false);
        else fail();
    }
    private void releaseEncoder() {
        MediaCodec old=codec;
        codec=null;
        if (display!=null) display.setSurface(null);
        if (old!=null) old.release();
        if (input!=null) {input.release();input=null;}
    }
    void close() {
        closed=true;
        worker.post(()->{
            if (display!=null) {display.release();display=null;}
            releaseEncoder();
            thread.quitSafely();
        });
    }
    @Override public void onError(MediaCodec sender,MediaCodec.CodecException e) {
        if (sender==codec && !closed) recover();
    }
    @Override public void onInputBufferAvailable(MediaCodec sender,int index) { /* Surface only */ }
    @Override public void onOutputFormatChanged(MediaCodec sender,MediaFormat format) {
        if (sender!=codec || closed) return;
        try {
            ByteArrayOutputStream bytes=new ByteArrayOutputStream();
            for(int i=0;i<3;i++) {
                ByteBuffer b=format.getByteBuffer("csd-"+i);
                if (b!=null && b.hasRemaining()) bytes.write(AnnexB.read(b));
            }
            if (bytes.size()>0) config=bytes.toByteArray();
        } catch(Exception invalid) { recover(); }
    }
    private void adapt(long now) {
        int next=rate.update(now,session.queued(),session.delay(now),session.slow);
        if (next==applied || fixed) return;
        Bundle change=new Bundle();
        change.putInt(MediaCodec.PARAMETER_KEY_VIDEO_BITRATE,next);
        try {
            codec.setParameters(change);
            applied=next;
        } catch(IllegalArgumentException | IllegalStateException unsupported) { fixed=true; }
    }
    private void sync(long now) {
        needKey=true;
        if (now-syncRequested<500) return;
        syncRequested=now;
        requestKeyFrame();
    }
    private void requestKeyFrame() {
        Bundle change=new Bundle();
        change.putInt(MediaCodec.PARAMETER_KEY_REQUEST_SYNC_FRAME,0);
        try {codec.setParameters(change);} catch(IllegalArgumentException | IllegalStateException ignored) { /* periodic key frame */ }
    }
    @Override public void onOutputBufferAvailable(MediaCodec sender,int index,MediaCodec.BufferInfo info) {
        if (sender!=codec || closed) return;
        try {
            try {
                if (info.size==0 || !session.sharing) return;
                if ((info.flags & MediaCodec.BUFFER_FLAG_PARTIAL_FRAME)!=0) throw new IllegalStateException();
                ByteBuffer b=sender.getOutputBuffer(index);
                if (b==null) throw new IllegalStateException();
                if ((info.flags & MediaCodec.BUFFER_FLAG_CODEC_CONFIG)!=0) {
                    if (config.length==0) config=AnnexB.read(b);
                    return;
                }
                long now=SystemClock.elapsedRealtime();
                adapt(now);
                boolean key=(info.flags & MediaCodec.BUFFER_FLAG_KEY_FRAME)!=0;
                if (session.queued()>192_000 || (needKey && !key)) {sync(now);return;}
                byte[] sample=AnnexB.read(b);
                int extra=key?config.length:0;
                if (sample.length+extra>520_000) {sync(now);return;}
                ByteBuffer packet=ByteBuffer.allocate(7+extra+sample.length);
                int flags=(key?1:0)|(hardware?2:0)|(session.controllable()?4:0)|(fixed?8:0);
                packet.put((byte)(session.touch?1:0)).put((byte)(hevc?5:4)).put((byte)flags).putInt(applied);
                if (extra!=0) packet.put(config);
                packet.put(sample);
                session.send(packet.array(),now);
                needKey=false;
            } finally {sender.releaseOutputBuffer(index,false);}
        } catch(Exception error) {recover();}
    }
}
