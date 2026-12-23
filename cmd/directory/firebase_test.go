package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type pushTransport func(*http.Request) (*http.Response, error)

func (f pushTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testAlerts(send pushTransport) *cloudAlerts {
	return &cloudAlerts{options: firebaseOptions{Project: "example-123"}, client: &http.Client{Transport: send},
		routes: make(map[alertPhone]alertRoute), invalid: make(map[alertPhone][]byte)}
}

func firebaseResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestFirebaseConfiguration(t *testing.T) {
	if a, err := loadFirebase("", nil); a != nil || err != nil {
		t.Fatal("private installation enabled Firebase")
	}
	shared := &sharedPort{agent: cloudAgent, web: cloudWeb, port: "443"}
	folder := t.TempDir()
	write := func(name string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	data, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	private := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}))
	project := "example-123"
	account := map[string]string{"type": "service_account", "project_id": project,
		"private_key_id": "fake-secret-id", "private_key": private, "client_email": "alerts@" + project + ".iam.gserviceaccount.com"}
	write("service-account.json", account)
	mobile := func(pkg string) {
		write("google-services.json", map[string]any{
			"project_info": map[string]string{"project_id": project, "project_number": "1234567890"},
			"client": []any{map[string]any{
				"client_info": map[string]any{"mobilesdk_app_id": "1:1234567890:android:abcde01234567", "android_client_info": map[string]string{"package_name": pkg}},
				"api_key":     []any{map[string]string{"current_key": "AIza" + strings.Repeat("x", 35)}},
			}},
		})
	}
	mobile(cloudPackage)
	// Exercise the real service account token source with synthetic credentials.
	// No network call or delivery is allowed during the CLI preflight test.
	t.Setenv("DIRECTORY_FIREBASE_DIR", folder)
	t.Setenv("DIRECTORY_HOST", cloudAgent)
	t.Setenv("DIRECTORY_ORIGIN", "https://"+cloudWeb)
	t.Setenv("DIRECTORY_RELAY_HOST", "relay."+cloudWeb)
	t.Setenv("DIRECTORY_LEGACY_HOST", "")
	t.Setenv("DIRECTORY_ALLOWED_CIDRS", "127.0.0.1/32")
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	checked := false
	http.DefaultTransport = pushTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case "https://oauth2.googleapis.com/token":
			if r.FormValue("assertion") == "" {
				t.Error("missing service account assertion")
			}
			return firebaseResponse(200, `{"access_token":"fake-access","token_type":"Bearer","expires_in":3600}`), nil
		case "https://fcm.googleapis.com/v1/projects/example-123/messages:send":
			var body struct {
				Validate bool `json:"validate_only"`
				Message  struct{ Topic, Token string }
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !body.Validate ||
				body.Message.Token != "" || body.Message.Topic != "weremote-validation" || r.Header.Get("Authorization") != "Bearer fake-access" {
				t.Error("unsafe preflight")
			}
			checked = true
			return firebaseResponse(200, `{}`), nil
		}
		return nil, alertFailure
	})
	if err := checkFirebase(); err != nil || !checked {
		t.Fatal("preflight failed", err)
	}
	a, err := loadFirebase(folder, shared)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(a.options)
	var fields map[string]string
	if err := json.Unmarshal(encoded, &fields); err != nil || len(fields) != 4 || fields["projectId"] != project ||
		fields["sender"] != "1234567890" || fields["appId"] == "" || fields["apiKey"] == "" {
		t.Fatal("unexpected public parameters")
	}
	if _, err := loadFirebase(folder, &sharedPort{agent: "site.test", web: cloudWeb, port: "443"}); err == nil {
		t.Fatal("accepted private host")
	}
	mobile(cloudPackage + ".pilot")
	if _, err := loadFirebase(folder, shared); err == nil {
		t.Fatal("accepted other package")
	}
	mobile(cloudPackage)
	account["project_id"] = "other-123"
	write("service-account.json", account)
	if _, err := loadFirebase(folder, shared); err == nil {
		t.Fatal("accepted mismatched credentials")
	}
}

func TestFirebaseRouting(t *testing.T) {
	now := time.Now()
	phone := alertPhone{"org-one", "phone"}
	other := alertPhone{"org-two", "phone"}
	binding := randomHex(16)
	token := "example:" + randomHex(64)
	var sends atomic.Int32
	a := testAlerts(func(r *http.Request) (*http.Response, error) {
		sends.Add(1)
		if r.Method != "POST" || r.URL.String() != "https://fcm.googleapis.com/v1/projects/example-123/messages:send" {
			t.Error("wrong endpoint")
		}
		var request struct {
			Message struct {
				Token   string
				Data    map[string]string
				Android map[string]string
			}
		}
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			t.Error(err)
		}
		m := request.Message
		if len(m.Data) != 2 || m.Data["event"] != "support.v1" || m.Data["binding"] != binding ||
			m.Token != token || m.Android["priority"] != "HIGH" || m.Android["ttl"] != "30s" || m.Android["restricted_package_name"] != cloudPackage {
			t.Error("unexpected alert contents")
		}
		return firebaseResponse(200, `{"name":"projects/example-123/messages/ok"}`), nil
	})
	for _, malformed := range []string{"", binding + ".short", binding + "." + token + "\r\n", binding + "." + strings.Repeat("a", 1025)} {
		a.register(phone, malformed, now)
		if a.available(phone, now) {
			t.Fatal("invalid route")
		}
	}
	a.register(phone, binding+"."+token, now)
	if !a.available(phone, now) || a.available(phone, now.Add(alertLifetime)) || a.available(other, now) || a.send(t.Context(), other) != 409 {
		t.Fatal("isolation or expiry")
	}
	var calls sync.WaitGroup
	for i := 0; i < 16; i++ {
		calls.Go(func() {
			a.register(phone, binding+"."+token, now)
			status := a.send(t.Context(), phone)
			if status != 202 && status != 429 {
				t.Errorf("status %d", status)
			}
		})
	}
	calls.Wait()
	if sends.Load() != 1 {
		t.Fatal("concurrent delivery bypassed cooldown")
	}
	a.register(phone, "", now)
	if a.available(phone, now) {
		t.Fatal("disabled route still available")
	}
}

func TestFirebaseInvalidRegistration(t *testing.T) {
	phone := alertPhone{"tenant", "phone"}
	now := time.Now()
	old, current := randomHex(16)+"."+randomHex(40), randomHex(16)+"."+randomHex(40)
	a := testAlerts(func(r *http.Request) (*http.Response, error) {
		return firebaseResponse(404, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`), nil
	})
	a.register(phone, old, now)
	if a.send(context.Background(), phone) != 409 {
		t.Fatal("accepted invalid token")
	}
	a.register(phone, old, now)
	if a.available(phone, now) {
		t.Fatal("stale registration resurrected")
	}
	a.register(phone, current, now)
	if !a.available(phone, now) {
		t.Fatal("rotation failed")
	}
	a.prune(now.Add(alertLifetime))
	if len(a.routes) != 0 || len(a.invalid) != 0 {
		t.Fatal("did not prune")
	}
}
