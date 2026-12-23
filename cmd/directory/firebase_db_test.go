package main

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// Optional PostgreSQL integration test. Use a disposable database without
// network access to Firebase. Only the HTTP transport is simulated.
func TestFirebaseDirectory(t *testing.T) {
	url := os.Getenv("WEREMOTE_FIREBASE_TEST_DB")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	exec := func(q string, args ...any) {
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	ns := "firebase_test_" + randomHex(8)
	exec("CREATE SCHEMA " + ns + "; SET search_path TO " + ns)
	defer exec("DROP SCHEMA " + ns + " CASCADE")
	exec(schema)
	calls := 0
	d := directory{shared: &sharedPort{agent: cloudAgent, web: cloudWeb, port: "443"}, db: db, pilot: &controlSlot{},
		limits: sessionLimits{server: 50, tenant: 10, user: 3}, accounts: &authService{},
		alerts: testAlerts(func(*http.Request) (*http.Response, error) {
			calls++
			return firebaseResponse(200, `{"name":"projects/example-123/messages/sample"}`), nil
		})}
	id := randomHex(16)
	p := principal{Tenant: "alpha", Role: "admin", Login: "admin@alpha.example", ID: "admin", VerifiedEmail: true}
	newKey := func() []byte {
		t.Helper()
		priv, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		key, err := x509.MarshalPKIXPublicKey(priv.PublicKey())
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	key := newKey()
	route := randomHex(16) + "." + randomHex(64)
	phone := func(action string) *http.Request {
		r := httptest.NewRequest("POST", "https://"+cloudAgent+"/v1/android/"+action, bytes.NewReader(key))
		r.SetPathValue("action", action)
		r.Header.Set("X-WeRemote-FCM", route)
		r.TLS = &tls.ConnectionState{ServerName: cloudAgent, PeerCertificates: []*x509.Certificate{{Raw: []byte(id), NotAfter: time.Now().Add(time.Hour)}}}
		return r
	}
	exec("INSERT INTO tenants(slug) VALUES ('alpha')")
	exec("INSERT INTO admins(id,tenant,login,password,last_step,email) VALUES('admin','alpha','admin','',0,'admin@alpha.example')")
	session := digest([]byte("session"))
	exec("INSERT INTO console_sessions(token_hash,admin_id,method) VALUES ($1,'admin','totp')", session)
	exec("INSERT INTO devices(tenant,id,fingerprint,hostname,android,control_capable,expires) VALUES('alpha',$1,$2,'test',true,true,now()+interval '1 day')", id, phoneFingerprint(phone("ready")))
	request := func(action string, expected int) {
		w := httptest.NewRecorder()
		d.phone(w, phone(action))
		if w.Code != expected {
			t.Fatalf("%s: %d", action, w.Code)
		}
		if action == "ready" && expected == 200 && !strings.Contains(w.Body.String(), `"firebase"`) {
			t.Fatal("missing Firebase parameters")
		}
	}
	status := func(state string, available, notify bool) {
		t.Helper()
		r := httptest.NewRequest("GET", "https://"+cloudWeb+"/api/devices", nil)
		r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
		w := httptest.NewRecorder()
		d.list(w, r, p.Tenant)
		var result struct{ Devices []device }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.Devices) != 1 ||
			strings.Contains(w.Body.String(), route[33:]) {
			t.Fatal("unexpected listing")
		}
		phone := result.Devices[0]
		if phone.State != state || phone.AndroidNotify != notify || phone.Available != available ||
			(len(phone.AndroidKey) > 0) != available {
			t.Fatalf("incorrect presence: state=%s available=%t key=%t notify=%t", phone.State, phone.Available, len(phone.AndroidKey) > 0, phone.AndroidNotify)
		}
	}
	notify := func(tenant, role string, want int) {
		principal := p
		principal.Tenant, principal.Role = tenant, role
		r := httptest.NewRequest("POST", "https://"+cloudWeb+"/api/devices/"+id+"/notify", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		d.notifyPhone(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)), tenant)
		if w.Code != want {
			t.Fatalf("notify got %d, want %d", w.Code, want)
		}
	}
	request("ready", 200)
	status("online", true, false)
	notify("alpha", "admin", 409)
	exec("UPDATE devices SET ready_until=now()-interval '1 second'")
	status("offline", false, true)
	notify("bravo", "admin", 409)
	notify("alpha", "technician", 403)
	notify("alpha", "admin", 202)
	notify("alpha", "admin", 429)
	status("offline", false, true)
	if calls != 1 {
		t.Fatal("wrong number of notifications")
	}
	request("push-stop", 204)
	status("offline", false, false)
	request("ready", 200)
	status("online", true, false)
	peer := base64.StdEncoding.EncodeToString(newKey())
	start := func(offer []byte) *phoneCall {
		params := id + "." + base64.StdEncoding.EncodeToString(offer) + "." + peer
		return d.startPhone(t.Context(), p, session, randomHex(16), params)
	}
	call := start(key)
	if call == nil {
		t.Fatal("phone unavailable")
	}
	d.remindPhone(t.Context(), call, p.ID, "127.0.0.1")
	if calls != 2 {
		t.Fatal("delayed reminder missing")
	}
	// End an accepted session before the phone resumes polling. Preserve
	// the original deadline, but never offer the consumed key or a push.
	if !call.transition(t.Context(), d, p.Login, false) || !call.transition(t.Context(), d, p.Login, true) {
		t.Fatal("could not accept session")
	}
	deadline := func() time.Time {
		var until time.Time
		if err := db.QueryRow("SELECT ready_until FROM devices").Scan(&until); err != nil {
			t.Fatal(err)
		}
		return until
	}
	until := deadline()
	call.end(d)
	status("online", false, false)
	if !deadline().Equal(until) || start(key) != nil {
		t.Fatal("ending assistance extended presence or reused the key")
	}
	notify("alpha", "admin", 409)
	exec("UPDATE devices SET ready_until=now()-interval '1 second'")
	status("offline", false, true)
	request("push-stop", 204)
	key = newKey()
	request("ready", 200)
	status("online", true, false)

	// A new authenticated offer may arrive before the previous call cleans up.
	call = start(key)
	if call == nil || !call.transition(t.Context(), d, p.Login, false) {
		t.Fatal("phone did not become available again")
	}
	exec("UPDATE devices SET ready_until=now()+interval '5 seconds'")
	until = deadline()
	old := key
	key = newKey()
	request("ready", 200)
	call.end(d)
	status("online", true, false)
	if !deadline().After(until) || start(old) != nil {
		t.Fatal("new presence lost or old offer still accepted")
	}
	d.remindPhone(t.Context(), call, p.ID, "127.0.0.1")
	exec("UPDATE devices SET revoked=now()")
	request("ready", 410)
	status("revoked", false, false)
	notify("alpha", "admin", 409)
	if calls != 2 {
		t.Fatal("delivery after cancellation or revocation")
	}
}
