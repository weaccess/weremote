package main

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// These requests must fail before touching a database, even if a caller
// tries to supply a tenant name or forwarded certificate via HTTP.
func TestListenerBoundaries(t *testing.T) {
	d := directory{}
	now := time.Now()
	valid := &x509.Certificate{NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	expired := &x509.Certificate{NotAfter: now.Add(-time.Minute)}
	future := &x509.Certificate{NotBefore: now.Add(time.Hour), NotAfter: now.Add(2 * time.Hour)}
	for _, c := range []struct {
		handler                   http.Handler
		method, path, body, token string
		cert                      *x509.Certificate
		status                    int
	}{
		{d.public(), "POST", "/v1/presence", "", "", nil, 401},
		{d.public(), "POST", "/v1/availability", "", "", nil, 401},
		{d.public(), "POST", "/v1/unavailable", "", "", expired, 403},
		{d.public(), "POST", "/v1/approve", "", "", valid, 400},
		{d.public(), "POST", "/v1/decline", "", "", future, 403},
		{d.public(), "POST", "/api/devices/a/requests", "", "", valid, 404},
		{d.admin(), "POST", "/api/devices/a/requests", "", "", valid, 401},
		{d.admin(), "POST", "/api/license", "{}", "", nil, 401},
		{d.public(), "POST", "/api/license", "{}", "", valid, 404},
		{d.admin(), "POST", "/api/devices/a/requests/b/cancel", "", "", nil, 401},
		{d.admin(), "POST", "/v1/approve", "", "", valid, 404},
		{d.public(), "POST", "/v1/presence", "", "", expired, 403},
		{d.public(), "POST", "/v1/presence", "", "", future, 403},
		{d.public(), "GET", "/api/devices", "", "", valid, 404},
		{d.public(), "POST", "/v1/enroll", "machine", "invalid", valid, 403},
		{d.public(), "POST", "/v1/enroll", "machine\ntenant=bravo", randomHex(32), valid, 400},
		{d.public(), "POST", "/v1/enroll", strings.Repeat("x", 64), randomHex(32), valid, 400},
		{d.admin(), "POST", "/v1/enroll", "", "", valid, 404},
		{d.public(), "POST", "/v1/enroll-lock", "machine", randomHex(32), nil, 401},
		{d.public(), "POST", "/v1/enroll-lock", "machine", randomHex(32), valid, 404},
		{d.public(), "POST", "/v1/lock-availability", "", "", valid, 403},
		{d.public(), "POST", "/v1/lock-availability", "", "", nil, 401},
		{d.admin(), "POST", "/v1/lock-availability", "", "", valid, 404},
		{d.admin(), "POST", "/v1/enroll-lock", "", "", valid, 404},
		{d.admin(), "GET", "/api/android-package", "", "", nil, 401},
		{d.admin(), "POST", "/api/android-package/qr", "", "", nil, 401},
		{d.admin(), "GET", androidDownloadPath, "", "", nil, 404},
		{d.public(), "GET", androidDownloadPath, "", "", nil, 401},
		{d.public(), "POST", "/api/android-package/qr", "", "", valid, 404},
		{d.admin(), "GET", "/android/assist", "", "", nil, 401},
		{d.admin(), "POST", "/api/devices/id/notify", "", "", nil, 401},
		{d.public(), "POST", "/api/devices/id/notify", "", "", valid, 404},
		{d.public(), "POST", "/v1/android/push-stop", "", "", nil, 401},
		{d.admin(), "GET", "/WeRemote-Assistance.apk", "", "", nil, 404},
		{d.public(), "GET", "/api/android-package", "", "", valid, 404},
		{d.public(), "GET", "/v1/android/assist", "", "", nil, 401},
		{d.admin(), "GET", "/api/installer", "", "", nil, 401},
		{d.public(), "GET", "/api/installer", "", "", valid, 404},
		{d.admin(), "GET", "/WeRemote-x64.msi", "", "", nil, 404},
		{d.admin(), "GET", "/api/windows", "", "", nil, 401},
		{d.public(), "GET", "/api/windows", "", "", valid, 404},
		{d.admin(), "GET", "/TailRemote.exe", "", "", nil, 404},
		{d.admin(), "GET", "/WeRemote.exe", "", "", nil, 404},
		{d.admin(), "GET", "/api/history", "", "", nil, 401},
		{d.admin(), "PATCH", "/api/devices/a", "{}", "", nil, 401},
		{d.admin(), "GET", "/api/devices?tenant=a", "", "", valid, 401},
		{d.admin(), "DELETE", "/api/devices/a", "", "", nil, 401},
		{d.public(), "DELETE", "/api/devices/a", "", "", valid, 404},
		{d.admin(), "POST", "/api/invitations", "", "expired", nil, 401},
		{d.admin(), "POST", "/api/devices/abc/revoke", "", "", nil, 401},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		if c.cert != nil {
			r.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{c.cert}}
		}
		r.Header.Set("X-Tenant", "a")
		r.Header.Set("X-Forwarded-Client-Cert", "test")
		if c.token != "" {
			r.Header.Set("Authorization", "Bearer "+c.token)
		}
		w := httptest.NewRecorder()
		c.handler.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s: got %d, want %d", c.method, c.path, w.Code, c.status)
		}
	}
}
