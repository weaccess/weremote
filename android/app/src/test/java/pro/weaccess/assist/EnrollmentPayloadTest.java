package pro.weaccess.assist;

import org.junit.Test;
import static org.junit.Assert.*;

public class EnrollmentPayloadTest {
    @Test public void compareBeforeEnrollment() {
        String code="WR-ABCD-EFGH-JKLM-NPQR";
        String host="directory.client.test:8443";
        String prefix="WR2|android|"+host+"|";
        Enrollment qr=new Enrollment(prefix+"weaccess|"+code,"ignored.test");
        assertEquals(host,qr.server);
        assertEquals("weaccess",qr.organization);
        assertTrue(qr.matchesOrganization("weaccess"));
        assertFalse(qr.matchesOrganization("another"));
        assertThrows(IllegalArgumentException.class,()->qr.reference("another"));
        assertEquals("DB41-B3D6-6976",qr.reference("weaccess"));
        assertTrue(qr.review().contains("weaccess"));
        assertTrue(qr.review().contains(qr.reference("weaccess")));
        assertFalse(qr.review().contains(code));
        Enrollment manual=new Enrollment(code,host);
        assertNull(manual.organization);
        assertEquals(qr.reference("weaccess"),manual.reference("weaccess"));
        assertNotEquals(qr.reference("weaccess"),manual.reference("another"));
        assertNotEquals(qr.reference("weaccess"),new Enrollment(code,"other.test").reference("weaccess"));
        for (String invalid:new String[]{"", "weaccess|other", "WeAccess", "-org", "a.b", "a\nb", "a\u202eb", "a".repeat(64)})
            assertThrows(IllegalArgumentException.class,()->new Enrollment(prefix+invalid+"|"+code,host));
    }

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
