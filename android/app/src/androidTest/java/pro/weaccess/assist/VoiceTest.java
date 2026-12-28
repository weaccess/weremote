package pro.weaccess.assist;

import android.content.Context;
import android.content.pm.PackageManager;
import androidx.test.platform.app.InstrumentationRegistry;
import org.junit.Test;
import org.webrtc.PeerConnectionFactory;
import static org.junit.Assert.*;

// Exercise the real WebRTC binary on both emulator ABIs without using a microphone.
public class VoiceTest {
    @Test public void optionalAudio() throws Exception {
        Context context=InstrumentationRegistry.getInstrumentation().getTargetContext();
        assertEquals(PackageManager.PERMISSION_DENIED,context.checkSelfPermission(android.Manifest.permission.RECORD_AUDIO));
        for (android.content.pm.ServiceInfo service:context.getPackageManager()
                .getPackageInfo(context.getPackageName(),PackageManager.GET_SERVICES).services)
            assertFalse(android.Manifest.permission.BIND_ACCESSIBILITY_SERVICE.equals(service.permission));
        PeerConnectionFactory.initialize(PeerConnectionFactory.InitializationOptions.builder(context)
            .createInitializationOptions());
        PeerConnectionFactory factory=PeerConnectionFactory.builder().createPeerConnectionFactory();
        factory.dispose();
        assertEquals(PackageManager.PERMISSION_DENIED,context.checkSelfPermission(android.Manifest.permission.RECORD_AUDIO));
        String offer="v=0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\na=rtpmap:111 opus/48000/2\r\n"+
            "a=fingerprint:sha-256 00\r\na=candidate:1 1 udp 200 127.0.0.1 5555 typ relay\r\n";
        assertTrue(VoiceCall.validOffer(offer));
        assertFalse(VoiceCall.validOffer(offer.replace("typ relay","typ host")));
        assertFalse(VoiceCall.validOffer(offer+"m=video 9 UDP/TLS/RTP/SAVPF 96\r\n"));
    }
}
