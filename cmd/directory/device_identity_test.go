package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// Exercise the actual TLS proof with an old leaf. Never move the machine clock
// or relax the client's check of the HTTPS server.
func TestPermanentDeviceIdentity(t *testing.T) {
	dsn := os.Getenv("WEREMOTE_FIREBASE_TEST_DB")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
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
	ns := "identity_test_" + randomHex(8)
	exec("CREATE SCHEMA " + ns + "; SET search_path TO " + ns)
	defer exec("DROP SCHEMA " + ns + " CASCADE")
	exec(schema)
	exec("INSERT INTO tenants(slug) VALUES ('alpha')")
	d := directory{db: db, accounts: &authService{}, shared: &sharedPort{agent: "example.com"}}
	server := httptest.NewUnstartedServer(d.public())
	server.TLS = &tls.Config{ClientAuth: tls.RequestClientCert, MinVersion: tls.VersionTLS13}
	server.StartTLS()
	defer server.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	body, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	leaf := func(serial int64) []byte {
		cert := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(-time.Hour)}
		raw, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	raw := leaf(1)
	post := func(cert []byte, path string, want int) {
		t.Helper()
		tr := server.Client().Transport.(*http.Transport).Clone()
		defer tr.CloseIdleConnections()
		tr.TLSClientConfig.ServerName = "example.com"
		tr.TLSClientConfig.Certificates = []tls.Certificate{{Certificate: [][]byte{cert}, PrivateKey: key}}
		client := http.Client{Transport: tr, Timeout: 5 * time.Second}
		req, err := http.NewRequest(http.MethodPost, server.URL+"/v1/"+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		if path == "lock-availability" {
			req.Header.Set("X-WeRemote-Parent", hex.EncodeToString(digest(raw)))
			req.Header.Set("X-WeRemote-Logon", "1-12")
			req.Header.Set("X-WeRemote-Access", "paired-v2")
			req.Header.Set("X-WeRemote-Capability", "control-v2")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("%s: got %d, want %d", path, res.StatusCode, want)
		}
	}
	post(raw, "presence", 403)
	exec("INSERT INTO devices(tenant,id,hostname,fingerprint,expires) VALUES ('alpha','pc','PC',$1,now()+interval '1 day')", digest(raw))
	post(raw, "presence", 403) // finite enrollment before migration
	exec(schema)
	exec(schema) // repeated startup
	post(raw, "presence", 204)
	post(leaf(2), "presence", 403) // same public key, different certificate
	post(raw, "android/ready", 403)
	post(raw, "enroll", 403)
	// A paired service can signal a locked screen, never a desktop heartbeat.
	service := leaf(3)
	exec(`UPDATE devices SET service_fp=$1,lock_logon='1-12',screen_locked=true,
      password_ready=true,control_capable=true,ready_until=now()+interval '1 minute'`, digest(service))
	post(service, "lock-availability", 204)
	post(service, "presence", 403)
	post(raw, "lock-availability", 403)
	exec("UPDATE devices SET revoked=now()")
	post(raw, "presence", 403)
	post(service, "lock-availability", 403)

	// Domain separation also applies after the old certificate's end date.
	exec("INSERT INTO devices(tenant,id,hostname,fingerprint,android) VALUES ('alpha','phone','Phone',$1,true)", digest(append([]byte("WeRemote phone v1:"), raw...)))
	post(raw, "android/ready", 200)
	post(raw, "presence", 403)
	post(raw, "android/preview", 403)
	exec("UPDATE devices SET expires=now()-interval '1 day' WHERE android")
	exec(schema)
	post(raw, "android/ready", 403)
	post(raw, "presence", 403)
}
