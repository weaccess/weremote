package pro.weaccess.assist;

// An invitation is data, never a URL to open. Only DNS authorities are
// configurable. The protocol and all paths stay under client control.
final class Enrollment {
    static final String PREFIX="WR1|android|";
    final String server, code;

    static boolean validServer(String value) {
        if (value==null || value.length()>259) return false;
        int colon=value.indexOf(':');
        String dns=colon<0?value:value.substring(0,colon);
        if (colon>=0) {
            String port=value.substring(colon+1);
            if (!port.matches("[1-9][0-9]{0,4}") || Integer.parseInt(port)>65535) return false;
        }
        if (dns.length()>253 || !dns.contains(".") || !dns.matches(".*\\.[a-z][a-z0-9-]*")) return false;
        for (String label:dns.split("\\.",-1)) {
            if (!label.matches("[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?")) return false;
        }
        return true;
    }

    Enrollment(String raw,String manualHost) {
        if (raw==null || raw.length()>300) throw new IllegalArgumentException();
        if (raw.startsWith(PREFIX)) {
            int split=raw.indexOf('|',PREFIX.length());
            if (split<0) throw new IllegalArgumentException();
            server=raw.substring(PREFIX.length(),split);
            raw=raw.substring(split+1);
            if (!raw.matches("WR(?:-[A-HJ-NP-Z2-9]{4}){4}")) throw new IllegalArgumentException();
        } else {
            // Previous consoles issued just the enrollment code.
            server=manualHost;
            if (raw.length()>42 || !raw.matches("[A-Za-z2-9 -]+")) throw new IllegalArgumentException();
        }
        code=Channel.normalize(raw);
        if (!validServer(server) || !DirectoryClient.enrollment(code)) throw new IllegalArgumentException();
    }

    static String socket(String server) {
        if (!validServer(server)) throw new IllegalArgumentException();
        // Keep the default URL readable by existing release validators.
        if (server.equals(BuildConfig.DIRECTORY_HOST))
            return "wss://"+BuildConfig.DIRECTORY_HOST+"/v1/android/assist";
        return "wss://"+server+"/v1/android/assist";
    }
}
