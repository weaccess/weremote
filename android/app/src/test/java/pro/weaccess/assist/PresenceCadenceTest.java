package pro.weaccess.assist;

import org.junit.Test;
import static org.junit.Assert.assertEquals;

public class PresenceCadenceTest {
    @Test public void switchToBackgroundWithoutSleepingOnTheHandler() {
        assertEquals(0,PresenceCadence.delay(false,120));
        assertEquals(0,PresenceCadence.delay(true,5010));
        assertEquals(0,PresenceCadence.delay(true,9000));
    }
    @Test public void oldControllerDoesNotCauseBusyLoop() {
        assertEquals(5000,PresenceCadence.delay(true,0));
        assertEquals(4800,PresenceCadence.delay(true,200));
    }
}
