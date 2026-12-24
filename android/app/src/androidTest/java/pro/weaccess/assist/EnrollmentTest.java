package pro.weaccess.assist;

import android.graphics.Bitmap;
import com.google.zxing.*;
import com.google.zxing.common.BitMatrix;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;
import com.google.zxing.qrcode.QRCodeWriter;
import java.net.InetAddress;
import java.security.*;
import java.security.cert.Certificate;
import java.util.Base64;
import java.util.concurrent.*;
import javax.net.ssl.*;
import org.junit.Test;
import static org.junit.Assert.*;

public class EnrollmentTest {
    @Test public void codeAndCameraPayload() throws Exception {
        String code="WR-ABCD-EFGH-JKLM-NPQR";
        BitMatrix qr=new QRCodeWriter().encode("WR2|android|directory.local.test:8443|weaccess|"+code,BarcodeFormat.QR_CODE,320,320);
        int[] pixels=new int[320*320];
        for (int i=0;i<pixels.length;i++) pixels[i]=qr.get(i%320,i/320)?0xff000000:0xffffffff;
        String raw=new QRCodeReader().decode(new BinaryBitmap(new HybridBinarizer(
            new RGBLuminanceSource(320,320,pixels)))).getText();
        Enrollment parsed=new Enrollment(raw,BuildConfig.DIRECTORY_HOST);
        assertEquals("directory.local.test:8443",parsed.server);
        assertEquals("weaccess",parsed.organization);
        assertTrue(parsed.review().contains("Organisation annoncée · weaccess"));
        assertTrue(parsed.review().contains("https://directory.local.test:8443"));
        assertFalse(parsed.matchesOrganization("other"));
        assertTrue(DirectoryClient.enrollment(parsed.code));
        assertFalse(DirectoryClient.enrollment("https://example.test/"));
        assertFalse(DirectoryClient.enrollment("WR0000000000000000"));
        assertEquals(DirectoryClient.proof(Channel.normalize(code)),DirectoryClient.proof(parsed.code));
        KeyPair a=DirectoryClient.offer(),b=DirectoryClient.offer();
        String left=DirectoryClient.sessionCode(a,Base64.getEncoder().encodeToString(b.getPublic().getEncoded()));
        assertEquals(left,DirectoryClient.sessionCode(b,Base64.getEncoder().encodeToString(a.getPublic().getEncoded())));
        assertTrue(Channel.valid(left));
    }

    @Test public void persistentCertificateAndMutualTLS() throws Exception {
        KeyManager[] managers=DirectoryClient.identity(true);
        KeyStore android=DirectoryClient.store();
        String alias=android.aliases().nextElement();
        assertNull(android.getKey(alias,null).getEncoded());
        Certificate leaf=android.getCertificate(alias);
        assertEquals(253402300799000L,((java.security.cert.X509Certificate)leaf).getNotAfter().getTime());
        KeyStore trust=KeyStore.getInstance(KeyStore.getDefaultType());
        trust.load(null,null);
        trust.setCertificateEntry("test",leaf);
        TrustManagerFactory tm=TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());
        tm.init(trust);
        SSLContext server=SSLContext.getInstance("TLS"),client=SSLContext.getInstance("TLS");
        server.init(managers,tm.getTrustManagers(),null);
        client.init(DirectoryClient.identity(false),tm.getTrustManagers(),null);
        InetAddress local=InetAddress.getLoopbackAddress();
        try(SSLServerSocket listener=(SSLServerSocket)server.getServerSocketFactory().createServerSocket(0,1,local)) {
            listener.setNeedClientAuth(true);
            FutureTask<Certificate> check=new FutureTask<>(()->{
                try(SSLSocket peer=(SSLSocket)listener.accept()) {
                    peer.setSoTimeout(5000);
                    peer.startHandshake();
                    return peer.getSession().getPeerCertificates()[0];
                }
            });
            new Thread(check).start();
            try(SSLSocket socket=(SSLSocket)client.getSocketFactory().createSocket(local,listener.getLocalPort())) {
                socket.setSoTimeout(5000);
                socket.startHandshake();
                assertEquals(leaf,check.get(7,TimeUnit.SECONDS));
            }
        } finally {DirectoryClient.forget();}
        assertFalse(DirectoryClient.store().containsAlias(alias));
    }
}
