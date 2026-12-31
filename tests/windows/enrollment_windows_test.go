package windows

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" // Windows certificate store thumbprint for cleanup only.
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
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
	// Only on this disposable runner, resolve a reserved test name to the
	// loopback listener without relaxing the real client's DNS or TLS checks.
	const host = "directory.weremote.test"
	hosts := filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc", "hosts")
	original, err := os.ReadFile(hosts)
	if err != nil {
		t.Fatal(err)
	}
	mapping := "\r\n127.0.0.1 " + host + "\r\n"
	if err := os.WriteFile(hosts, append(original, mapping...), 0644); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.WriteFile(hosts, original, 0644); err != nil {
			t.Error(err)
		}
	}()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: "WeRemote ephemeral CI"}, DNSNames: []string{host}, NotBefore: now.Add(-time.Minute), NotAfter: now.Add(10 * time.Minute), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment}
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
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		cert := r.TLS.PeerCertificates[0]
		body, _ := io.ReadAll(r.Body)
		t.Log(r.Method, r.URL.Path, len(body))
		if r.URL.Path == "/v1/enroll" || r.URL.Path == "/v1/availability" || r.URL.Path == "/v1/presence" {
			if r.Header.Get("X-WeRemote-Revision") != strings.TrimSpace(string(revision)) {
				t.Error("unexpected client revision")
			}
		}
		if r.Method == "POST" && r.URL.Path == "/v1/enroll" && device == nil && len(body) > 0 && r.Header.Get("Authorization") == "Bearer "+code {
			if !cert.NotAfter.Equal(time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)) {
				t.Errorf("unexpected device expiry %v", cert.NotAfter)
			}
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
		if r.Method == "GET" && r.URL.Path == "/v1/control/"+requestID && (gui == "approved" || gui == "automatic") && device.Equal(cert) {
			if !strings.Contains(r.Header.Get("X-WeRemote-Display"), "x") {
				t.Error("missing display dimensions")
			}
			conn, e := websocket.Accept(w, r, nil)
			if e == nil {
				if gui == "automatic" {
					if err := os.WriteFile(proofFile+".automatic", nil, 0600); err != nil {
						t.Error(err)
					}
				} else {
					upgraded = true
				}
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
			case r.URL.Path == "/v1/availability" && (gui == "enabled" || gui == "restart" || gui == "automatic" || gui == "resumed" || gui == "stable"):
				if r.Header.Get("X-WeRemote-Grant") != strings.Repeat("c", 32) {
					t.Error("missing saved password grant")
				}
				switch gui {
				case "restart", "automatic":
					gui = "automatic"
					w.Header().Set("X-WeRemote-Grant", strings.Repeat("c", 32))
					w.Header().Set("X-WeRemote-Mode", "control")
					w.Header().Set("X-WeRemote-Request", requestID)
					w.Header().Set("X-WeRemote-Operator", "support@example.org")
					w.Header().Set("X-WeRemote-State", "approved")
				case "resumed":
					gui = "stable" // One unchanged renewal before the delayed one.
				case "stable":
					// Hold this renewal until the GUI has toggled availability off.
					// A pending request in the late reply must not undo the stop.
					marker := proofFile + ".poll"
					if err := os.WriteFile(marker, nil, 0600); err != nil {
						t.Error(err)
						return
					}
					deadline := time.Now().Add(4 * time.Second)
					for {
						if _, err := os.Stat(marker); os.IsNotExist(err) {
							break
						}
						if time.Now().After(deadline) {
							t.Error("no toggle during delayed renewal")
							return
						}
						time.Sleep(20 * time.Millisecond)
					}
					w.Header().Set("X-WeRemote-Mode", "control")
					w.Header().Set("X-WeRemote-Request", requestID)
					w.Header().Set("X-WeRemote-State", "pending")
					gui = "stopping"
				}
			case r.URL.Path == "/v1/decline" && gui == "automatic" && idOK:
				gui = "resumed"
			case r.URL.Path == "/v1/unavailable" && gui == "enabled":
				gui = "restart"
			case r.URL.Path == "/v1/unavailable" && gui == "stopping":
				gui = "remove"
			case r.URL.Path == "/v1/password" && gui == "remove" && len(body) == 0:
				gui = "waiting"
			case r.URL.Path == "/v1/availability":
				if r.Header.Get("X-WeRemote-Grant") != "" {
					t.Error("passwordless availability sent a password grant")
				}
				if gui == "reopen" {
					gui = "retry"
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				if gui == "retry" {
					gui = "attended"
				} else if gui == "closed" {
					t.Error("explicit stop was not kept across restart")
				}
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
				gui = "reopen"
			case r.URL.Path == "/v1/unavailable" && gui == "attended":
				gui = "closed"
			default:
				w.WriteHeader(409)
				return
			}
			w.Header().Set("X-WeRemote-Organization", "test")
			if gui == "pending" || gui == "confirming" || gui == "approved" {
				w.Header().Set("X-WeRemote-Mode", "control")
				w.Header().Set("X-WeRemote-Request", requestID)
				w.Header().Set("X-WeRemote-Operator", "support@example.org")
				w.Header().Set("X-WeRemote-State", gui)
			}
			w.WriteHeader(204)
			return
		}
		w.WriteHeader(403)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, ClientAuth: tls.RequireAnyClientCert}
	server.StartTLS()
	defer server.Close()
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	authority := net.JoinHostPort(host, port)
	token, err := hex.DecodeString(code)
	if err != nil {
		t.Fatal(err)
	}
	invitation := "WR2-" + base64.RawURLEncoding.EncodeToString(append([]byte("https://"+authority+"\x00"), token...))
	run := func(success bool, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, filepath.Join(filepath.Dir(exe), "tailremote.com"), append([]string{"weremote"}, args...)...)
		cmd.Stdin = strings.NewReader(" " + invitation + "  \r\nOUI\r\n")
		out, err := cmd.CombinedOutput()
		t.Log(string(out))
		if ctx.Err() != nil || (err == nil) != success {
			t.Fatalf("%v: %v %v", args, err, ctx.Err())
		}
	}
	run(false, "enroll", "http://localhost")
	run(false, "enroll", authority)
	run(true, "enroll")
	run(false, "online")
	run(true, "forget")
	mu.Lock()
	device = nil
	gui = "configure"
	mu.Unlock()
	// Match the standalone file shipped by the directory and the MSI.
	portable := filepath.Join(t.TempDir(), "WeRemote.exe")
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(portable, program, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "python", "dialog.py", portable, authority, proofFile, requestID).CombinedOutput(); err != nil {
		t.Fatalf("Windows dialog: %v %s", err, out)
	}
	run(true, "forget")
	mu.Lock()
	defer mu.Unlock()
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
