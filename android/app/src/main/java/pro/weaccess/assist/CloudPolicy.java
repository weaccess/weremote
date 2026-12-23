package pro.weaccess.assist;

// A QR code or a private controller cannot redirect a Firebase registration.
final class CloudPolicy {
    static boolean cloud(String server,String app) {
        return "directory.remote.weaccess.pro".equals(server) && "pro.weaccess.assist".equals(app);
    }
    static boolean signal(String expected,String sender,String from,String binding,String kind,
                          long sent,long now) {
        return expected!=null && expected.length()==32 && expected.equals(binding) &&
            sender!=null && !sender.isEmpty() && sender.equals(from) &&
            "support.v1".equals(kind) && sent>0 && sent>=now-60000 && sent<=now+30000;
    }
    static String route(String binding,String token) {
        if (binding==null || !binding.matches("[0-9a-f]{32}") ||
            token==null || !token.matches("[A-Za-z0-9_:\\-]{20,1024}")) return null;
        return binding+"."+token;
    }
}
