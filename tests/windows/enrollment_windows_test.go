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

	"github.com/coder/websocket"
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
	revision, err := os.ReadFile("../../integrations/tailremote/windows-revision")
	if err != nil {
		t.Fatal(err)
	}
	code := strings.Repeat("a", 64)
	var mu sync.Mutex
	var device *x509.Certificate
	seen := 0
	upgraded := false
	proofFile := filepath.Join(t.TempDir(), "proof")
	var proof string
	gui := ""
	requestID := strings.Repeat("b", 32)
	guestClosed, guestJoined := false, false
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/v1/guest/") {
			if len(r.TLS.PeerCertificates) != 0 || r.Header.Get("X-WeRemote-Guest") != "1" || r.Method != "POST" || r.Header.Get("X-WeRemote-Organization") != "" || device != nil {
				t.Error("guest must not use a device credential")
				w.WriteHeader(403)
				return
			}
			switch r.URL.Path {
			case "/v1/guest/join/windows":
				if r.Header.Get("X-WeRemote-Code") != "05432109" {
					t.Error("wrong technician code")
				}
				guestJoined = true
				w.Header().Set("X-WeRemote-Grant", strings.Repeat("a", 64))
				w.Header().Set("X-WeRemote-Request", requestID)
				w.Header().Set("X-WeRemote-State", "pending")
			case "/v1/guest/windows":
				if !guestJoined || !guestClosed {
					t.Error("missing guest refusal")
				}
				w.Header().Set("X-WeRemote-Grant", strings.Repeat("a", 64))
				w.Header().Set("X-WeRemote-Code", "045678901")
				w.Header().Set("X-WeRemote-Request", requestID)
			case "/v1/guest/status", "/v1/guest/end":
				if r.Header.Get("X-WeRemote-Grant") != strings.Repeat("a", 64) || r.Header.Get("X-WeRemote-Request") != requestID {
					t.Error("guest request not bound")
				}
				guestClosed = r.URL.Path == "/v1/guest/end"
				w.Header().Set("X-WeRemote-State", "pending")
				w.Header().Set("X-WeRemote-Operator", "support@example.org")
			default:
				t.Error("guest started sharing without approval")
				w.WriteHeader(403)
				return
			}
			w.WriteHeader(204)
			return
		}
		if len(r.TLS.PeerCertificates) == 0 {
			w.WriteHeader(401)
			return
		}
		cert := r.TLS.PeerCertificates[0]
		body, _ := io.ReadAll(r.Body)
		t.Log(r.Method, r.URL.Path, len(body))
		if r.URL.Path == "/v1/enroll" || r.URL.Path == "/v1/availability" || r.URL.Path == "/v1/presence" {
			if r.Header.Get("X-WeRemote-Revision") != strings.TrimSpace(string(revision)) {
				t.Error("unexpected client revision")
			}
		}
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
		if r.Method == "GET" && r.URL.Path == "/v1/control/"+requestID && gui == "approved" && device.Equal(cert) {
			if !strings.Contains(r.Header.Get("X-WeRemote-Display"), "x") {
				t.Error("missing display dimensions")
			}
			conn, e := websocket.Accept(w, r, nil)
			if e == nil {
				upgraded = true
				// Hold the socket through minimize/restore without sending an SDP
				// offer. CI must never capture a desktop.
				go func() {
					defer conn.CloseNow()
					ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
					defer cancel()
					conn.Read(ctx)
				}()
			}
			return
		}
		if r.Method == "POST" && device != nil && device.Equal(cert) && gui != "" {
			idOK := r.Header.Get("X-WeRemote-Request") == requestID
			switch {
			case r.URL.Path == "/v1/password" && gui == "configure" && string(body) == "Disposable-test-719!":
				w.Header().Set("X-WeRemote-Grant", strings.Repeat("c", 32))
				gui = "enabled"
			case r.URL.Path == "/v1/availability" && (gui == "enabled" || gui == "restart"):
				if r.Header.Get("X-WeRemote-Grant") != strings.Repeat("c", 32) {
					t.Error("missing saved password grant")
				}
			case r.URL.Path == "/v1/unavailable" && gui == "enabled":
				gui = "restart"
			case r.URL.Path == "/v1/unavailable" && gui == "restart":
				gui = "remove"
			case r.URL.Path == "/v1/password" && gui == "remove" && len(body) == 0:
				gui = "waiting"
			case r.URL.Path == "/v1/availability":
				if gui == "waiting" {
					gui = "ready"
				} else if gui == "ready" {
					gui = "pending"
				} else if gui == "confirming" {
					observed, e := os.ReadFile(proofFile)
					if e == nil && string(observed) == proof {
						gui = "approved"
					}
				}
			case r.URL.Path == "/v1/share" && gui == "pending" && idOK && r.Header.Get("X-WeRemote-Capability") == "control-v2":
				proof = r.Header.Get("X-WeRemote-Code-Hash")
				if len(proof) != 64 || r.Header.Get("X-WeRemote-Code") != "" {
					t.Error("invalid code proof")
				}
				gui = "confirming"
			case r.URL.Path == "/v1/decline" && gui == "approved" && idOK:
				gui = "withdrawn"
			case r.URL.Path == "/v1/unavailable" && gui == "withdrawn":
				gui = "closed"
			default:
				w.WriteHeader(409)
				return
			}
			w.Header().Set("X-WeRemote-Organization", "test")
			if gui == "pending" || gui == "confirming" || gui == "approved" {
				w.Header().Set("X-WeRemote-Mode", "control")
				w.Header().Set("X-WeRemote-Request", requestID)
				w.Header().Set("X-WeRemote-State", gui)
			}
			w.WriteHeader(204)
			return
		}
		w.WriteHeader(403)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, ClientAuth: tls.RequestClientCert}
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
	run(false, "online")
	run(true, "forget")
	mu.Lock()
	device = nil
	gui = "configure"
	mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "python", "dialog.py", exe, server.Listener.Addr().String(), proofFile, requestID).CombinedOutput(); err != nil {
		t.Fatalf("Windows dialog: %v %s", err, out)
	}
	run(true, "forget")
	mu.Lock()
	defer mu.Unlock()
	if !guestClosed {
		t.Fatal("guest offer not withdrawn")
	}
	if !upgraded {
		t.Fatal("no approved WebSocket connection")
	}
	if gui != "closed" {
		t.Fatalf("dialog state %q", gui)
	}
	if seen != 2 {
		t.Fatalf("expected presence then revocation, got %d", seen)
	}
}
