package pro.weaccess.assist;

import android.os.Build;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import java.math.BigInteger;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.X509EncodedKeySpec;
import java.util.Base64;
import java.util.Date;
import java.util.concurrent.TimeUnit;
import javax.crypto.KeyAgreement;
import javax.net.ssl.*;
import javax.security.auth.x500.X500Principal;
import okhttp3.*;
import org.json.JSONObject;

// The certificate proves the installation's identity. A different, temporary
// key pair is used for each period of availability.
final class DirectoryClient {
    private static final String ALIAS="weremote-directory-v1";
    private static final String ALPHABET="ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
    final String server;
    final OkHttpClient http;

    static boolean enrollment(String normalized) {
        return normalized.matches("WR[A-HJ-NP-Z2-9]{16}");
    }
    static String proof(String code) {
        if (!enrollment(code)) throw new IllegalArgumentException();
        return okio.ByteString.encodeUtf8("WeRemote Android enroll v1 "+code).sha256().hex();
    }
    static KeyPair offer() throws Exception {
        KeyPairGenerator gen=KeyPairGenerator.getInstance("EC");
        gen.initialize(new ECGenParameterSpec("secp256r1"));
        return gen.generateKeyPair();
    }
    static String sessionCode(KeyPair key,String encoded) throws Exception {
        byte[] der=Base64.getDecoder().decode(encoded);
        if (der.length!=91) throw new IllegalArgumentException();
        PublicKey peer=KeyFactory.getInstance("EC").generatePublic(new X509EncodedKeySpec(der));
        KeyAgreement ka=KeyAgreement.getInstance("ECDH");
        ka.init(key.getPrivate());
        ka.doPhase(peer,true);
        MessageDigest kdf=MessageDigest.getInstance("SHA-256");
        kdf.update("WeRemote device session v1 ".getBytes(StandardCharsets.US_ASCII));
        byte[] hash=kdf.digest(ka.generateSecret());
        StringBuilder code=new StringBuilder();
        for(int i=0;i<24;i++) code.append(ALPHABET.charAt(hash[i]&31));
        return code.toString();
    }
    static KeyStore store() throws Exception {
        KeyStore keys=KeyStore.getInstance("AndroidKeyStore");
        keys.load(null);
        return keys;
    }
    static void forget() throws Exception {store().deleteEntry(ALIAS);}
    static KeyManager[] identity(boolean create) throws Exception {
        KeyStore keys=store();
        if (!keys.containsAlias(ALIAS)) {
            if (!create) throw new KeyStoreException("Missing identity");
            KeyPairGenerator gen=KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC,"AndroidKeyStore");
            gen.initialize(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY)
                .setAlgorithmParameterSpec(new ECGenParameterSpec("secp256r1"))
                .setDigests(KeyProperties.DIGEST_NONE,KeyProperties.DIGEST_SHA256,KeyProperties.DIGEST_SHA384,KeyProperties.DIGEST_SHA512)
                .setCertificateSubject(new X500Principal("CN=WeRemote Android"))
                .setCertificateSerialNumber(new BigInteger(128,new SecureRandom()).add(BigInteger.ONE))
                // RFC 5280 §4.1.2.5: 99991231235959Z, no scheduled expiry.
                .setCertificateNotAfter(new Date(253402300799000L))
                .build());
            gen.generateKeyPair();
        }
        KeyManagerFactory managers=KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
        managers.init(keys,null);
        return managers.getKeyManagers();
    }
    DirectoryClient(String server,boolean create) throws Exception {
        if (!Enrollment.validServer(server)) throw new IllegalArgumentException();
        this.server=server;
        TrustManagerFactory tm=TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm());
        tm.init((KeyStore)null);
        X509TrustManager trust=(X509TrustManager)tm.getTrustManagers()[0];
        SSLContext ssl=SSLContext.getInstance("TLS");
        ssl.init(identity(create),new TrustManager[]{trust},null);
        http=new OkHttpClient.Builder().sslSocketFactory(ssl.getSocketFactory(),trust)
            .followRedirects(false).followSslRedirects(false).retryOnConnectionFailure(false)
            .connectTimeout(8,TimeUnit.SECONDS).readTimeout(8,TimeUnit.SECONDS)
            .pingInterval(5,TimeUnit.SECONDS).build();
    }
    static final class Refused extends Exception {
        final int status;
        Refused(int status) {this.status=status;}
    }
    private JSONObject post(String path,String token,byte[] data) throws Exception {
        return post(path,token,data,false,null);
    }
    private JSONObject post(String path,String token,byte[] data,boolean waitForHeartbeat,String alerts) throws Exception {
        Request.Builder request=new Request.Builder().url("https://"+server+"/v1/android/"+path)
            .post(RequestBody.create(data,MediaType.get("application/octet-stream")));
        if ("ready".equals(path) || "enroll".equals(path)) {
            request.header("X-WeRemote-Version",BuildConfig.VERSION_NAME)
                .header("X-WeRemote-Version-Code",Integer.toString(BuildConfig.VERSION_CODE))
                .header("X-WeRemote-Package",BuildConfig.APPLICATION_ID);
        }
        if (waitForHeartbeat) request.header("Prefer","wait=5");
        if (alerts!=null && CloudPolicy.cloud(server,BuildConfig.APPLICATION_ID))
            request.header("X-WeRemote-FCM",alerts);
        if (token!=null) request.header("Authorization","Bearer "+token);
        try(Response r=http.newCall(request.build()).execute()) {
            if (!r.isSuccessful()) throw new Refused(r.code());
            if (r.code()==204) return new JSONObject();
            return new JSONObject(r.peekBody(4096).string());
        }
    }
    JSONObject preview(String token) throws Exception {return post("preview",token,new byte[0]);}
    JSONObject enroll(String token) throws Exception {
        String model=Build.MODEL.replaceAll("[^A-Za-z0-9._-]+","-");
        if (model.length()>48) model=model.substring(0,48);
        return post("enroll",token,("Android-"+model).getBytes(StandardCharsets.US_ASCII));
    }
    JSONObject ready(KeyPair key,boolean background,String alerts) throws Exception {
        return post("ready",null,key.getPublic().getEncoded(),background,alerts);
    }
    void stopAlerts() throws Exception {post("push-stop",null,new byte[0]);}
    void unlink() throws Exception {post("unlink",null,new byte[0]);}
}
