package pro.weaccess.assist;

// One writer on the encoder thread. Round trips include the browser decoder.
final class AdaptiveRate {
    static final int FLOOR=350_000, CEILING=4_000_000;
    int target=3_200_000;
    private long checked,goodSince;
    private boolean congested;

    int update(long now,long queued,long delay,boolean slow) {
        congested |= slow || queued>96_000 || delay>400;
        if (now-checked<1000) return target;
        checked=now;
        if (congested) {
            target=Math.max(FLOOR,target*7/10);
            goodSince=0;
        } else if (delay>=0 && delay<180 && queued<32_000) {
            if (goodSince==0) goodSince=now;
            if (now-goodSince>=2000) {
                target=Math.min(CEILING,target+200_000);
                goodSince=now;
            }
        } else goodSince=0;
        congested=false;
        return target;
    }
}
