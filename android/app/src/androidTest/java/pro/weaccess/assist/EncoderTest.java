package pro.weaccess.assist;

import android.media.MediaCodec;
import android.media.MediaFormat;
import android.opengl.*;
import android.view.Surface;
import org.junit.Test;
import static org.junit.Assert.*;

// Render a synthetic red surface. No capture, account or accessibility grant.
public class EncoderTest {
    @Test public void avcSurface() throws Exception {
        String mime=MediaFormat.MIMETYPE_VIDEO_AVC;
        MediaCodec codec=MediaCodec.createEncoderByType(mime);
        EGLDisplay display=EGL14.eglGetDisplay(EGL14.EGL_DEFAULT_DISPLAY);
        Surface surface=null;
        try {
            codec.configure(VideoStream.format(mime,codec.getCodecInfo().getCapabilitiesForType(mime),
                640,368,1_600_000),null,null,MediaCodec.CONFIGURE_FLAG_ENCODE);
            surface=codec.createInputSurface();
            codec.start();
            assertTrue(EGL14.eglInitialize(display,new int[2],0,new int[2],0));
            int[] attrs={EGL14.EGL_RED_SIZE,8,EGL14.EGL_GREEN_SIZE,8,EGL14.EGL_BLUE_SIZE,8,
                EGL14.EGL_RENDERABLE_TYPE,EGL14.EGL_OPENGL_ES2_BIT,0x3142,1,EGL14.EGL_NONE};
            EGLConfig[] configs=new EGLConfig[1];
            assertTrue(EGL14.eglChooseConfig(display,attrs,0,configs,0,1,new int[1],0));
            EGLContext context=EGL14.eglCreateContext(display,configs[0],EGL14.EGL_NO_CONTEXT,
                new int[]{EGL14.EGL_CONTEXT_CLIENT_VERSION,2,EGL14.EGL_NONE},0);
            EGLSurface window=EGL14.eglCreateWindowSurface(display,configs[0],surface,new int[]{EGL14.EGL_NONE},0);
            assertTrue(EGL14.eglMakeCurrent(display,window,window,context));
            for (int i=0;i<3;i++) {
                GLES20.glClearColor(1,0,0,1);
                GLES20.glClear(GLES20.GL_COLOR_BUFFER_BIT);
                assertTrue(EGL14.eglSwapBuffers(display,window));
            }
            MediaCodec.BufferInfo info=new MediaCodec.BufferInfo();
            for(int i=0;i<30;i++) {
                int n=codec.dequeueOutputBuffer(info,200000);
                if (n<0) continue;
                boolean key=(info.flags & MediaCodec.BUFFER_FLAG_KEY_FRAME)!=0;
                if (key) assertTrue(AnnexB.read(codec.getOutputBuffer(n)).length>4);
                codec.releaseOutputBuffer(n,false);
                if (key) return;
            }
            fail("Missing AVC keyframe");
        } finally {
            EGL14.eglMakeCurrent(display,EGL14.EGL_NO_SURFACE,EGL14.EGL_NO_SURFACE,EGL14.EGL_NO_CONTEXT);
            EGL14.eglTerminate(display);
            if (surface!=null) surface.release();
            codec.release();
        }
    }
}
