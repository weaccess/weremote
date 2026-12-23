package main

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPublicIsExplicit(t *testing.T) {
	u, _ := url.Parse("https://remote.test")
	for _, key := range []string{"ACCESS_MODE", "RELAY_HOST", "SIGNUP", "TRUST_BROWSER", "TURNSTILE_SITE_KEY", "TURNSTILE_SECRET", "RELAY_MBPS"} {
		t.Setenv("DIRECTORY_"+key, "")
	}
	a := authService{origin: u, mail: &mailer{}}
	config := func(allow string) (*sharedPort, error) {
		return sharedConfig(u, "directory.remote.test", "relay.remote.test", "", allow)
	}
	for _, mode := range []string{"", "restricted", "typo"} {
		t.Setenv("DIRECTORY_ACCESS_MODE", mode)
		if _, err := config(""); err == nil {
			t.Fatal(mode)
		}
	}
	t.Setenv("DIRECTORY_ACCESS_MODE", "public")
	if a.configure() == nil {
		t.Fatal("missing relay")
	}
	t.Setenv("DIRECTORY_RELAY_HOST", "relay.remote.test")
	t.Setenv("DIRECTORY_TRUST_BROWSER", "true")
	if a.configure() == nil {
		t.Fatal("trusted browser")
	}
	t.Setenv("DIRECTORY_TRUST_BROWSER", "false")
	if err := a.configure(); err != nil || a.policy.Signup {
		t.Fatal("invite default", err)
	}
	if _, err := config("192.0.2.1/32"); err == nil {
		t.Fatal("ambiguous ACL")
	}
	s, err := config("")
	if err != nil || s.guard == nil || s.relayMbps != 20 {
		t.Fatal(err)
	}
	cfg := s.tlsConfig(&tls.Config{})
	for _, tc := range []struct {
		name      string
		ok, agent bool
	}{
		{s.web, true, false}, {s.relay, true, false}, {s.agent, true, true}, {"other.test", false, false},
	} {
		c, err := cfg.GetConfigForClient(&tls.ClientHelloInfo{ServerName: tc.name, Conn: testPeer{ip: "198.51.100.27"}})
		if (err == nil) != tc.ok || (err == nil && (c.ClientAuth == tls.RequestClientCert) != tc.agent) {
			t.Fatal(tc.name)
		}
	}
	t.Setenv("DIRECTORY_RELAY_MBPS", "0")
	if _, err := config(""); err == nil {
		t.Fatal("unlimited TURN")
	}
}
func TestPublicBudgets(t *testing.T) {
	g := newPublicGuard()
	now := time.Now()
	ip := netip.MustParseAddr("2001:db8:1::1")
	b := g.source(ip, now)
	if g.source(netip.MustParseAddr("2001:db8:1::2"), now) != b {
		t.Fatal("v6 bucket")
	}
	for range 24 {
		if g.handshake(ip) == nil {
			t.Fatal("early denial")
		}
	}
	if g.handshake(ip) != nil {
		t.Fatal("too many pending handshakes")
	}
	g.negotiated(b)
	if g.handshake(ip) == nil {
		t.Fatal("slot not returned")
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	web, agent := g.protect(next, false), g.protect(next, true)
	send := func(h http.Handler, path, ip string, ws bool) int {
		r := httptest.NewRequest("POST", path, nil)
		r.RemoteAddr = ip + ":1234"
		r.Header.Set("X-Forwarded-For", "192.0.2.99")
		if ws {
			r.Header.Set("Upgrade", "WebSocket")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == 429 && w.Header().Get("Retry-After") == "" {
			t.Fatal("missing retry")
		}
		return w.Code
	}
	peer := "192.0.2.1"
	for range 6 {
		if send(web, "/api/auth/forgot", peer, false) != 204 {
			t.Fatal("early denial")
		}
	}
	if send(web, "/api/auth/reset", peer, false) != 429 || send(web, "/api/auth/forgot", "192.0.2.99", false) != 204 {
		t.Fatal("recovery budget")
	}
	for range 15 {
		if send(web, "/android/assist", peer, true) != 204 {
			t.Fatal("socket denied")
		}
	}
	if send(web, "/android/assist", peer, true) != 429 {
		t.Fatal("socket budget")
	}
	for range 120 {
		send(web, "/", peer, false)
	}
	if send(web, "/", peer, false) != 429 || send(agent, "/v1/presence", peer, false) != 204 {
		t.Fatal("shared web and agent quotas")
	}
	if g.denied.Load() == 0 {
		t.Fatal("metrics")
	}
}
func TestProgressiveLogin(t *testing.T) {
	g := newPublicGuard()
	r := httptest.NewRequest("POST", "https://console.test/api/auth/login", nil)
	ip := peerIP(r)
	now := time.Now().Add(-30 * time.Second)
	for i, want := range []int{0, 0, 1, 2, 4, 8} {
		if _, secs := g.passwordState(ip, true, now); secs != want {
			t.Fatal(i, secs)
		}
	}
	u, _ := url.Parse("https://console.test")
	a := &authService{origin: u, policy: registrationPolicy{SiteKey: "site", secret: "key"}}
	d := directory{shared: &sharedPort{guard: g}, accounts: a}
	w := httptest.NewRecorder()
	if d.allowPublicPassword(w, r, "") || w.Code != 403 || w.Header().Get("X-WeRemote-Challenge") != "login" {
		t.Fatal("missing challenge")
	}
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	for _, action := range []string{"signup", "login"} {
		http.DefaultTransport = turnstileTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"success":true,"hostname":"console.test","action":"` + action + `"}`))}, nil
		})
		if d.allowPublicPassword(httptest.NewRecorder(), r, "proof") != (action == "login") {
			t.Fatal(action)
		}
	}
	if n, _ := g.passwordState(ip, false, now.Add(16*time.Minute)); n != 0 {
		t.Fatal("penalty expiration")
	}
}

func TestOneFreeSeatAcrossAccounts(t *testing.T) {
	var seats reservations
	cfg := sessionLimits{server: 50, tenant: 10, user: 3}
	var accepted atomic.Int32
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			slot, reason := seats.reserve(cfg, principal{Tenant: "one", ID: id}, id, nil, false)
			if slot != nil {
				accepted.Add(1)
			} else if reason != "quota_tenant" {
				t.Error(reason)
			}
		})
	}
	wg.Wait()
	if accepted.Load() != 1 {
		t.Fatal("free limit")
	}
	if slot, _ := seats.reserve(cfg, principal{Tenant: "two", ID: "test"}, "second", nil, false); slot == nil {
		t.Fatal("independent org")
	}
}

func TestNewOrganizationInviter(t *testing.T) {
	a := &authService{}
	d := directory{accounts: a}
	p := principal{Owner: true, VerifiedEmail: true, ID: "selected"}
	if d.canInviteOrg(p) || a.mayCreate("") || a.mayCreate("selected") {
		t.Fatal("unconfigured inviter")
	}
	a.registrar = p.ID
	if !d.canInviteOrg(p) || !a.mayCreate(p.ID) || a.mayCreate("") || a.mayCreate("old") {
		t.Fatal("issuer mismatch")
	}
	for _, other := range []principal{
		{ID: p.ID, Owner: true},
		{ID: p.ID, VerifiedEmail: true},
		{ID: "other", Owner: true, VerifiedEmail: true},
	} {
		if d.canInviteOrg(other) {
			t.Fatal("unexpected invitation rights")
		}
	}
	a.policy.Signup = true
	if d.canInviteOrg(p) || a.mayCreate(p.ID) || !a.mayCreate("") {
		t.Fatal("self-service and private links mixed")
	}
}
