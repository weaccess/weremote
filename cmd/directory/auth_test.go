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

func TestEmailValidation(t *testing.T) {
	for _, address := range []string{"alice@weaccess.fr", "prenom.nom+test@sub.example.org"} {
		if !validEmail(address) {
			t.Errorf("valid mailbox rejected %q", address)
		}
	}
	for _, address := range []string{"admin", "test@localhost", "a@.example", "x@-bad.example", "foo@example.org\r\nTo: a@example.org", "Nom <a@example.org>", "foo@x..com", strings.Repeat("x", 65) + "@example.org"} {
		if validEmail(address) {
			t.Errorf("invalid mailbox accepted %q", address)
		}
	}
}
func TestPublicRegistrationPolicy(t *testing.T) {
	for _, key := range []string{"SIGNUP", "TURNSTILE_SITE_KEY", "TURNSTILE_SECRET", "TRUST_BROWSER"} {
		t.Setenv("DIRECTORY_"+key, "")
	}
	u, _ := url.Parse("https://console.example")
	a := authService{origin: u}
	if a.configure() == nil {
		t.Fatal("HTTPS without mail delivery")
	}
	a.mail = &mailer{}
	if a.configure() != nil || a.policy.Signup || a.policy.Trust {
		t.Fatal("public defaults must deny signup and browser trust")
	}
	t.Setenv("DIRECTORY_SIGNUP", "open")
	if a.configure() == nil {
		t.Fatal("missing captcha")
	}
	t.Setenv("DIRECTORY_TURNSTILE_SITE_KEY", "public")
	t.Setenv("DIRECTORY_TURNSTILE_SECRET", "secret")
	if err := a.configure(); err != nil {
		t.Fatal(err)
	}
	if a.acceptSignup(t.Context(), "") {
		t.Fatal("missing proof accepted")
	}
}
func TestSmtpRequiresTLS(t *testing.T) {
	t.Setenv("DIRECTORY_SMTP_ADDR", "smtp.example.org:587")
	t.Setenv("DIRECTORY_SMTP_FROM", "weremote@example.org")
	t.Setenv("DIRECTORY_SMTP_USER", "test")
	t.Setenv("DIRECTORY_SMTP_PASSWORD", "")
	if _, err := configuredMailer(); err == nil {
		t.Fatal("partial authentication settings")
	}
	t.Setenv("DIRECTORY_SMTP_PASSWORD", "test")
	for _, mode := range []string{"none", "plain", "opportunistic"} {
		t.Setenv("DIRECTORY_SMTP_TLS", mode)
		if _, err := configuredMailer(); err == nil {
			t.Errorf("insecure transport %s allowed", mode)
		}
	}
}
