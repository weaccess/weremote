package agent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func testIdentity(t *testing.T, server bool) (string, []byte) {
	t.Helper()
	dir := t.TempDir()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if server {
		cert.DNSNames = []string{"hub.weremote.test"}
		cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	crt := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	put(t, dir, "identity.crt", crt)
	put(t, dir, "identity.key", pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw}))
	return dir, crt
}

func put(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestMutualIdentity(t *testing.T) {
	server, serverCert := testIdentity(t, true)
	client, clientCert := testIdentity(t, false)
	other, _ := testIdentity(t, false)
	_, foreignServer := testIdentity(t, true)
	put(t, server, "peer.crt", clientCert)
	cfg, err := Identity(server, true)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	h := NewHub(ctx)
	srv := httptest.NewUnstartedServer(h)
	srv.TLS = cfg
	srv.StartTLS()
	defer srv.Close()
	addr := strings.Replace(srv.URL, "https://", "wss://", 1) + path
	for _, test := range []struct {
		name, dir string
		trust     []byte
		want      bool
	}{
		{"unknown agent", other, serverCert, false},
		{"unknown server", client, foreignServer, false},
		{"no client certificate", client, serverCert, false},
		{"paired", client, serverCert, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			put(t, test.dir, "peer.crt", test.trust)
			creds, err := Identity(test.dir, false)
			if err != nil {
				t.Fatal(err)
			}
			if test.name == "no client certificate" {
				creds.Certificates = nil
			}
			transport := &http.Transport{TLSClientConfig: creds}
			defer transport.CloseIdleConnections()
			c, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{HTTPClient: &http.Client{Transport: transport}, Subprotocols: []string{protocol}})
			if c != nil {
				defer c.CloseNow()
			}
			if (err == nil) != test.want {
				t.Fatalf("unexpected pairing result: %v", err)
			}
		})
	}
}

func TestCleartextRejected(t *testing.T) {
	if Run(context.Background(), "ws://localhost:80", ".", &tls.Config{}) == nil {
		t.Fatal("cleartext accepted")
	}
}
