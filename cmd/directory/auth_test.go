package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConsoleOrigin(t *testing.T) {
	for _, origin := range []string{"http://console.example", "https://127.0.0.1", "https://console.example/path", "https://user@console.example", "http://localhost.example"} {
		if _, err := newAuth(origin, randomHex(32)); err == nil {
			t.Errorf("accepted origin %q", origin)
		}
	}
	const host = "https://console.example"
	if _, err := newAuth(host, ""); err == nil {
		t.Error("accepted a missing encryption key")
	}
	u, _ := url.Parse(host)
	a := authService{origin: u}
	for _, c := range []struct {
		target, origin, header string
		accepted               bool
	}{
		{host, host, "1", true},
		{host, "", "1", false},
		{host, "null", "1", false},
		{host, "https://other.example", "1", false},
		{host, host, "", false},
		{"https://other.example", host, "1", false},
	} {
		r := httptest.NewRequest(http.MethodPost, c.target+"/api/auth/logout", nil)
		r.Header.Set("Origin", c.origin)
		r.Header.Set("X-WeRemote", c.header)
		r.Header.Set("X-Forwarded-Host", u.Host)
		w := httptest.NewRecorder()
		if a.permit(w, r) != c.accepted || (!c.accepted && w.Code != 403) {
			t.Errorf("unexpected origin policy for %+v", c)
		}
	}
}

func TestAuthChallengeIsBoundAndSingleUse(t *testing.T) {
	token := strings.Repeat("a", 64)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/register/finish", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	r.Header.Set("X-WeRemote-Flow", "challenge")
	challenge := ceremony{kind: "register", session: sessionHash(r), until: time.Now().Add(time.Minute)}
	if len(challenge.session) == 0 {
		t.Fatal("missing test session")
	}
	a := authService{pending: map[string]ceremony{"challenge": challenge}}
	var accepted, allowed atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, ok := a.take(r, "register"); ok {
				accepted.Add(1)
			}
			if a.allow("login:tenant/alex", 5) {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 || allowed.Load() != 5 {
		t.Fatalf("challenge accepted %d times, allowed %d attempts", accepted.Load(), allowed.Load())
	}
	a.pending["challenge"] = challenge
	if _, ok := a.take(r, "login"); ok {
		t.Error("wrong ceremony kind accepted")
	}
	a.pending["challenge"] = challenge
	other := r.Clone(r.Context())
	other.Header.Del("Cookie")
	if _, ok := a.take(other, "register"); ok {
		t.Error("different session accepted")
	}
	challenge.until = time.Now().Add(-time.Minute)
	a.pending["challenge"] = challenge
	if _, ok := a.take(r, "register"); ok {
		t.Error("expired ceremony accepted")
	}
}
