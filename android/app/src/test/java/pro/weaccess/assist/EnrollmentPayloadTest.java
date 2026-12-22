package pro.weaccess.assist;

import org.junit.Test;
import static org.junit.Assert.*;

public class EnrollmentPayloadTest {
    @Test public void restrictAuthorityAndPurpose() {
        String code="WR-ABCD-EFGH-JKLM-NPQR";
        String host="directory.client.test:8443";
        Enrollment qr=new Enrollment("WR1|android|"+host+"|"+code, "ignored.test");
        assertEquals(host,qr.server);
        assertEquals("wss://"+host+"/v1/android/assist",Enrollment.socket(qr.server));
        assertEquals(qr.code,new Enrollment(code,host).code);
        assertEquals(host,new Enrollment(code,host).server);
        assertEquals("wss://"+BuildConfig.DIRECTORY_HOST+"/v1/android/assist",Enrollment.socket(BuildConfig.DIRECTORY_HOST));
        for (String bad:new String[]{"", "example", "example.com.", "a.b:65536","a.b:0","a.b:01",
                "a.b:","bad..test","a.b@evil.test","a.b.evil.test/path","http://a.b","a.b#z","a.b?x",
                "a.b\\test","a.b\n","a.b\u202e","127.0.0.1","[::1]","bad-.test","-bad.test","a.b|ok.test"}) {
            assertThrows(IllegalArgumentException.class,()->new Enrollment("WR1|android|"+bad+"|"+code,host));
        }
        for (String bad:new String[]{"WR1|windows|a.b|"+code,"WR2|android|a.b|"+code,
                "WR1|android|a.b|123456789","https://a.b/"+code,"WR1|android|a.b|"+code+"|more"})
            assertThrows(IllegalArgumentException.class,()->new Enrollment(bad,host));
    }
}
