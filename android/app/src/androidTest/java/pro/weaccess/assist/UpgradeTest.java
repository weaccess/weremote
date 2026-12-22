package pro.weaccess.assist;

import android.content.Context;
import android.content.SharedPreferences;
import androidx.test.platform.app.InstrumentationRegistry;
import java.security.KeyStore;
import java.security.PrivateKey;
import java.security.Signature;
import java.security.cert.Certificate;
import java.util.Base64;
import org.junit.Test;
import static org.junit.Assert.*;

// Two separate instrumentation runs, on either side of adb install -r.
// No real registration or network connection is needed.
public class UpgradeTest {
    @Test public void keepEnrollment() throws Exception {
        String stage=InstrumentationRegistry.getArguments().getString("upgrade");
        org.junit.Assume.assumeNotNull(stage);
        Context app=InstrumentationRegistry.getInstrumentation().getTargetContext();
        SharedPreferences prefs=app.getSharedPreferences("directory",Context.MODE_PRIVATE);
        int version=app.getPackageManager().getPackageInfo(app.getPackageName(),0).versionCode;
        boolean before="before".equals(stage);
        DirectoryClient.identity(before);
        KeyStore keys=DirectoryClient.store();
        String alias=keys.aliases().nextElement();
        Certificate cert=keys.getCertificate(alias);
        String encoded=Base64.getEncoder().encodeToString(cert.getEncoded());
        if (before) {
            assertFalse(PhoneDirectory.get(app).linked());
            assertEquals(BuildConfig.DIRECTORY_HOST,PhoneDirectory.get(app).server());
            assertTrue(prefs.edit().putString("server","directory.local.test:8443").putBoolean("linked",true).putBoolean("background",true)
                .putInt("testVersion",version).putString("testCertificate",encoded).commit());
            return;
        }
        try {
            assertEquals("after",stage);
            assertTrue(PhoneDirectory.get(app).linked());
            assertEquals("directory.local.test:8443",PhoneDirectory.get(app).server());
            assertTrue(PhoneDirectory.get(app).background());
            assertTrue(version>prefs.getInt("testVersion",Integer.MAX_VALUE));
            assertEquals(prefs.getString("testCertificate",null),encoded);
            Signature proof=Signature.getInstance("SHA256withECDSA");
            proof.initSign((PrivateKey)keys.getKey(alias,null));
            proof.update(cert.getEncoded());
            byte[] signed=proof.sign();
            proof.initVerify(cert);
            proof.update(cert.getEncoded());
            assertTrue(proof.verify(signed));
        } finally {
            DirectoryClient.forget();
            assertTrue(prefs.edit().clear().commit());
        }
    }
}
