package pro.weaccess.assist;

final class PresenceCadence {
    private PresenceCadence() {}

    // Called only while a background listener is still active. If an ordinary
    // foreground poll just completed, switch to a waiting request immediately.
    static long delay(boolean waitingRequest,long elapsedMillis) {
        return waitingRequest ? Math.max(0,5000-elapsedMillis) : 0;
    }
}
