package pro.weaccess.assist;

// Keep the phone's aspect ratio, with whole macroblocks and a bounded pixel
// count for tablets. Older and software codecs retain the HD fallback.
record VideoSize(int width,int height) {
    static VideoSize fit(int width,int height,int edge) {
        double scale=Math.min(1.0,(double)edge/Math.max(width,height));
        double pixels=edge==1920?1920.0*1080:1280.0*720;
        scale=Math.min(scale,Math.sqrt(pixels/width/height));
        int w=align(width,scale),h=align(height,scale);
        if (w*h>pixels) {
            if (w>h) h-=16; else w-=16;
        }
        return new VideoSize(w,h);
    }
    private static int align(int original,double scale) {
        return 16*Math.max(1,Math.min(original/16,(int)Math.round(original*scale/16)));
    }
}
