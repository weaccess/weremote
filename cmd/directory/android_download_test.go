package main

import (
	"bytes"
	"crypto/tls"
	"net/http/httptest"
	"testing"
)

func TestAndroidDownloadScope(t *testing.T) {
	s := &sharedPort{agent: "directory.remote.example", web: "remote.example", alias: "legacy.example", port: "443"}
	d := directory{shared: s}
	token := randomHex(32)
	path := androidDownloadPath + "?t=" + token
	if u := s.androidDownloadURL(token); u != "https://directory.remote.example"+path {
		t.Fatal("wrong public host or port")
	}
	s.port = "9443"
	if u := s.androidDownloadURL(token); u != "https://directory.remote.example:9443"+path {
		t.Fatal("custom HTTPS port lost")
	}
	s.guests = true
	if u := s.androidDownloadURL(token); u != "https://remote.example:9443"+path {
		t.Fatal("public QR should use the web hostname")
	}
	s.guests = false
	key := d.androidDownloadHash(token)
	d.androidManifest = []byte(`{"release":true}`)
	if bytes.Equal(key, d.androidDownloadHash(token)) || bytes.Equal(key, digest([]byte(token))) {
		t.Fatal("download must be bound to the exact APK manifest and independent of other credentials")
	}

	// None of these requests can reach a database or read the APK.
	handler := s.handler(d.admin(), d.public())
	for _, tc := range []struct {
		host, method, path string
		want               int
	}{
		{s.alias, "GET", path, 401},
		{s.web, "GET", path, 404},
		{s.agent, "POST", path, 401},
		{s.agent, "GET", "/v1/android/%57eRemote-Assistance.apk?t=" + token, 401},
		{s.agent, "GET", androidDownloadPath, 404},
		{s.agent, "HEAD", androidDownloadPath + "?t=bad", 404},
		{s.agent, "GET", path + "&t=" + token, 404},
		{s.agent, "GET", "/v1/presence?t=" + token, 401},
	} {
		req := httptest.NewRequest(tc.method, "https://"+tc.host+tc.path, nil)
		req.TLS = &tls.ConnectionState{ServerName: tc.host}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Errorf("%s %s %s: got %d, want %d", tc.host, tc.method, req.URL.Path, w.Code, tc.want)
		}
	}
}
