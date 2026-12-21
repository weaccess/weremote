package windows

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // Windows certificate store thumbprint for cleanup only.
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Run only on a fresh, disposable GitHub-hosted Windows runner.
func TestNativeEnrollment(t *testing.T) {
	exe := os.Getenv("TAILREMOTE_EXE")
	if exe == "" || os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Skip("requires disposable Windows runner")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "WeRemote ephemeral CI"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(10 * time.Minute), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "server.cer")
	if err := os.WriteFile(file, der, 0600); err != nil {
		t.Fatal(err)
	}
	store := func(action, arg string) {
		// CurrentUser Root triggers a confirmation dialog on headless runners.
		// The disposable runner trusts this short-lived server leaf only.
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "certutil.exe", "-f", action, "Root", arg).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	store("-addstore", file)
	defer store("-delstore", fmt.Sprintf("%x", sha1.Sum(der)))
	code := strings.Repeat("a", 64)
	var mu sync.Mutex
	var device *x509.Certificate
	seen := 0
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		cert := r.TLS.PeerCertificates[0]
		body, _ := io.ReadAll(r.Body)
		t.Log(r.Method, r.URL.Path, len(body))
		if r.Method == "POST" && r.URL.Path == "/v1/enroll" && device == nil && len(body) > 0 && r.Header.Get("Authorization") == "Bearer "+code {
			device = cert
			w.WriteHeader(201)
			return
		}
		if r.Method == "POST" && r.URL.Path == "/v1/presence" && device != nil && device.Equal(cert) && r.Header.Get("Authorization") == "" {
			seen++
			if seen == 1 {
				w.WriteHeader(204)
				return
			}
		}
		w.WriteHeader(403)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, ClientAuth: tls.RequireAnyClientCert}
	server.StartTLS()
	defer server.Close()
	run := func(success bool, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "tailremote.com"), append([]string{"weremote"}, args...)...)
		cmd.Stdin = strings.NewReader(" " + code + "  \r\n")
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		if ctx.Err() != nil || (err == nil) != success {
			t.Fatalf("%v: %v %v", args, err, ctx.Err())
		}
	}
	run(false, "enroll", "http://localhost")
	run(true, "enroll", server.Listener.Addr().String())
	defer run(true, "forget")
	run(false, "online")
	mu.Lock()
	defer mu.Unlock()
	if seen != 2 {
		t.Fatalf("expected presence then revocation, got %d", seen)
	}
}
