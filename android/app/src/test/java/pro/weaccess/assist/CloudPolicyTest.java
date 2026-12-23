package pro.weaccess.assist;

import org.junit.Test;
import static org.junit.Assert.*;

public class CloudPolicyTest {
    private static final String BINDING="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
    @Test public void onlyOfficialCloudAndPackage() {
        assertTrue(CloudPolicy.cloud("directory.remote.weaccess.pro","pro.weaccess.assist"));
        assertFalse(CloudPolicy.cloud("directory.remote.weaccess.pro.other","pro.weaccess.assist"));
        assertFalse(CloudPolicy.cloud("directory.local","pro.weaccess.assist"));
        assertFalse(CloudPolicy.cloud("directory.remote.weaccess.pro","pro.weaccess.assist.pilot"));
    }
    @Test public void hintsExpireAndCannotChangeBindingOrSender() {
        assertTrue(CloudPolicy.signal(BINDING,"123","123",BINDING,"support.v1",99999,100000));
        assertFalse(CloudPolicy.signal(BINDING,"123","123",BINDING,"support.v1",100,100000));
        assertFalse(CloudPolicy.signal(BINDING,"123","123",BINDING,"other",99999,100000));
        assertFalse(CloudPolicy.signal(BINDING,"123","234",BINDING,"support.v1",99999,100000));
        assertFalse(CloudPolicy.signal(BINDING,"123","123","wrong","support.v1",99999,100000));
        assertFalse(CloudPolicy.signal(null,"123","123",null,"support.v1",99999,100000));
        assertNull(CloudPolicy.route(BINDING,"short"));
        assertNull(CloudPolicy.route(BINDING,BINDING+"\r\n"));
        assertEquals(BINDING+"."+BINDING+":_-",CloudPolicy.route(BINDING,BINDING+":_-"));
    }
}
