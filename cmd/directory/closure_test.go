package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/weaccess/weremote/internal/license"
)

// Run against the same disposable PostgreSQL instance as the Firebase tests.
// The test has its own schema, and never contacts an email or device service.
func TestCloseOrganization(t *testing.T) {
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
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	ns := "closure_test_" + randomHex(8)
	exec("CREATE SCHEMA " + ns + "; SET search_path TO " + ns)
	defer exec("DROP SCHEMA " + ns + " CASCADE")
	exec(schema)
	t.Setenv("DIRECTORY_SIGNUP_INVITER", "owner@one.example")
	exec(`INSERT INTO tenants(slug,license_revision) VALUES ('one',9),('two',0);
 INSERT INTO admins(id,tenant,owner,login,email,password,last_step,disabled) VALUES
 ('first','one',true,'owner','owner@one.example','pw',0,false),
 ('member','one',false,'employee','member@one.example','pw',0,false),
 ('disabled','one',false,'old','old@one.example','pw',0,true),
 ('other','two',true,'owner','owner@two.example','pw',0,false);
 INSERT INTO devices(tenant,id,hostname,fingerprint,expires,android,revoked)
 VALUES ('one','pc','PC','pc',now()+interval '1 day',false,NULL),
 ('one','phone','Phone','phone',now()+interval '1 day',true,now()),
 ('two','pc','PC','other',now()+interval '1 day',false,NULL);
 INSERT INTO device_notices(tenant,device,label,recipient_hash) VALUES ('one','pc','Device','a'),('two','pc','Other','b');
 INSERT INTO connections(tenant,device,request) VALUES ('one','pc','open'),('two','pc','open');
 INSERT INTO email_links(token_hash,purpose,tenant,email,admin_id) VALUES
 ('a','invite','one','member@example.test',NULL),('b','create','prospect','create@example.test','first'),
 ('c','invite','two','valid@example.test',NULL);
 INSERT INTO invitations(token_hash,tenant) VALUES ('a','one'),('b','two');
 INSERT INTO admin_invites(token_hash,tenant) VALUES ('old','one');
 INSERT INTO signup_notices(kind,tenant,email,recipient_hash) VALUES ('requested','one','owner@one.example','h');
 INSERT INTO member_notices(member_id,role) VALUES ('member','admin');
 INSERT INTO password_resets(admin_id,token_hash) VALUES ('disabled','pw');
 INSERT INTO trusted_browsers(token_hash,admin_id) VALUES ('trusted','first');
 INSERT INTO passkeys(id,admin_id,credential) VALUES ('key','member','data');
 INSERT INTO security_events(admin_id,event) VALUES ('first','received');
 INSERT INTO backup_codes(admin_id,code_hash) VALUES ('first','hash');
 CREATE TABLE block_closure(tenant text REFERENCES tenants(slug));
 INSERT INTO block_closure VALUES ('one');`)
	token, other, member := randomHex(32), randomHex(32), randomHex(32)
	hash := digest([]byte(token))
	exec(`INSERT INTO console_sessions(token_hash,admin_id,method) VALUES ($1,'first','trusted'),($2,'other','totp'),($3,'member','totp')`, hash, digest([]byte(other)), digest([]byte(member)))
	exec(`INSERT INTO android_downloads(session_hash,token_hash,expires) VALUES($1,'download',now()+interval '1 day')`, hash)
	exec(`INSERT INTO android_invitations(device_id,token_hash,tenant,creator,session_hash,alias,site,team) VALUES ('phone','pending','one','first',$1,'','','')`, hash)
	const origin = "https://console.example"
	a, err := newAuth(origin, randomHex(32))
	if err != nil {
		t.Fatal(err)
	}
	a.opsEmail = "ops@example.test"
	a.pending["old"] = ceremony{adminID: "member", until: time.Now().Add(time.Minute)}
	a.pending["keep"] = ceremony{adminID: "other", until: time.Now().Add(time.Minute)}
	d := directory{accounts: a, db: db, pilot: &controlSlot{}, alerts: &cloudAlerts{routes: map[alertPhone]alertRoute{{"one", "phone"}: {}, {"two", "phone"}: {}}, invalid: map[alertPhone][]byte{{"one", "phone"}: {1}}}}
	ctx, stop := context.WithCancel(t.Context())
	otherCtx, otherStop := context.WithCancel(t.Context())
	defer d.pilot.trackTenant("one", stop)()
	defer d.pilot.trackTenant("two", otherStop)()
	defer stop()
	defer otherStop()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	d.limits = sessionLimits{server: 10, tenant: 5, user: 2, public: public, origin: origin}
	issue := func(revision int64) string {
		token, err := license.Sign(private, license.Terms{Origin: origin, Tenant: "one", Revision: revision, Sessions: 2, PerUser: 1, Expires: time.Now().Unix() + 3600})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	handler := d.admin()
	post := func(path, cookie, flow, body string, want int) {
		t.Helper()
		target := "/api/auth/closure/" + path
		if path == "license" {
			target = "/api/license"
		}
		r := httptest.NewRequest("POST", origin+target, strings.NewReader(body))
		r.Header.Set("X-WeRemote-Flow", flow)
		r.Header.Set("Origin", origin)
		r.Header.Set("X-WeRemote", "1")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d want %d", path, w.Code, want)
		}
	}
	challenge := func(password string) string {
		t.Helper()
		w := httptest.NewRecorder()
		a.begin(w, ceremony{adminID: "first", tenant: "one", session: hash, kind: "closure", purpose: "email", passwordHash: []byte(password), codeHash: digest([]byte("456789"))}, nil)
		var response struct{ Flow string }
		if json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Flow == "" {
			t.Fatal("missing challenge")
		}
		return response.Flow
	}
	const body = `{"tenant":"one","code":"456789"}`
	post("start", member, "", body, 401) // Secondary user without an active license.
	previous := issue(9)
	exec("UPDATE tenants SET session_license=$1 WHERE slug='one'", previous)
	post("start", member, "", body, 403) // A licensed administrator still does not own the organization.
	post("finish", token, challenge("stale"), body, 403)
	post("finish", token, challenge("pw"), `{"tenant":"two","code":"456789"}`, 403)
	f := challenge("pw")
	post("finish", token, f, `{"tenant":"one","code":"000000"}`, 403)
	post("finish", token, f, body, 403)
	post("finish", token, challenge("pw"), body, 503)
	count := func(table string, want int) {
		t.Helper()
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil || n != want {
			t.Fatalf("%s rows %d want %d err %v", table, n, want, err)
		}
	}
	count("admins", 4)
	count("devices", 3)
	count("device_notices", 2)
	count("removal_notices", 0)
	count("console_sessions", 3)
	count("retired_grants", 0)
	if ctx.Err() != nil {
		t.Fatal("a rollback shut down a live control")
	}
	exec("DROP TABLE block_closure")
	f = challenge("pw")
	post("finish", token, f, body, 204)
	post("finish", token, f, body, 401)
	count("removal_notices", 1)
	count("removal_notices WHERE kind='closed' AND tenant='one' AND label=''", 1)
	// Notices must never be redirected by a later configuration change.
	a.opsEmail = "other@example.test"
	if more, err := d.nextRemovalNotice(); err != nil || more {
		t.Fatalf("unexpected notice after recipient change: more=%v err=%v", more, err)
	}
	count("removal_notices WHERE attempts=0", 1)
	for _, table := range []string{"tenants", "admins", "devices", "connections", "invitations", "console_sessions", "email_links", "device_notices"} {
		count(table, 1)
	}
	for _, table := range []string{"admin_invites", "member_notices", "signup_notices", "trusted_browsers", "passkeys", "security_events", "password_resets", "backup_codes", "android_invitations", "android_downloads"} {
		count(table, 0)
	}
	count("retired_grants", 2)
	if ctx.Err() == nil || otherCtx.Err() != nil || len(d.alerts.invalid) != 0 || len(d.alerts.routes) != 1 {
		t.Fatal("tenant control or notification isolation")
	}
	if _, found := a.pending["keep"]; !found || len(a.pending) != 1 {
		t.Fatal("pending challenges not scoped")
	}
	exec("INSERT INTO tenants(slug) VALUES ('one')")
	exec("INSERT INTO admins(id,tenant,owner,login,email,password,last_step) VALUES ('new','one',true,'owner','owner@one.example','pw',0)")
	exec("INSERT INTO console_sessions(token_hash,admin_id,method) VALUES ($1,'new','email')", hash)
	post("license", token, "", `{"token":"`+previous+`"}`, 409)
	post("license", token, "", `{"token":"`+issue(10)+`"}`, 204)
	count("devices WHERE tenant='one'", 0)
	count("admins WHERE tenant='two' AND id='other'", 1)
}
