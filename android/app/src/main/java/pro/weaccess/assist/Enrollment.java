package pro.weaccess.assist;

// An invitation is data, never a URL to open. Only DNS authorities are
// configurable. The protocol and all paths stay under client control.
final class Enrollment {
    static final String PREFIX="WR1|android|";
    static final String NAMED_PREFIX="WR2|android|";
    static final int MAX_LENGTH=360;
    final String server, code, organization;

    private static boolean validOrganization(String name) {
        return name!=null && name.matches("[a-z0-9][a-z0-9-]{0,62}");
    }
    boolean matchesOrganization(String name) {
        return validOrganization(name) && (organization==null || organization.equals(name));
    }
    // A public comparison value, not an enrollment credential or identity proof.
    String reference(String name) {
        if (!matchesOrganization(name)) throw new IllegalArgumentException();
        String data="WeRemote Android compare v1\n"+server+"\n"+name+"\n"+DirectoryClient.proof(code);
        String hex=okio.ByteString.encodeUtf8(data).sha256().hex().substring(0,12).toUpperCase(java.util.Locale.ROOT);
        return hex.substring(0,4)+"-"+hex.substring(4,8)+"-"+hex.substring(8);
    }
    String review() {
        String identity=organization==null?"Organisation disponible après vérification.":
            "Organisation annoncée · "+organization+"\nRéférence · "+reference(organization);
        return identity+"\nServeur HTTPS\nhttps://"+server+
            "\n\nCes informations ne prouvent pas l’identité du support. Comparez-les avec votre contact habituel avant de continuer. Aucun écran ne sera partagé.";
    }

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
        if (raw==null || raw.length()>MAX_LENGTH) throw new IllegalArgumentException();
        boolean named=raw.startsWith(NAMED_PREFIX);
        if (named || raw.startsWith(PREFIX)) {
            String[] fields=raw.split("[|]",-1);
            if (fields.length!=(named?5:4)) throw new IllegalArgumentException();
            server=fields[2];
            organization=named?fields[3]:null;
            if (named && !validOrganization(organization)) throw new IllegalArgumentException();
            raw=fields[fields.length-1];
            if (!raw.matches("WR(?:-[A-HJ-NP-Z2-9]{4}){4}")) throw new IllegalArgumentException();
        } else {
            organization=null;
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
