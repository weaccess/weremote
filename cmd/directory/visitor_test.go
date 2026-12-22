package main

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestVisitorIsolation(t *testing.T) {
	origin, _ := url.Parse("https://remote.test")
	s, err := sharedConfig(origin, "directory.remote.test", "relay.remote.test", "", "192.0.2.1/32")
	if err != nil {
		t.Fatal(err)
	}
	s.guests = true
	s.slot = &controlSlot{}
	limits := sessionLimits{server: 10, visitors: 5}
	d := directory{limits: limits, shared: s, pilot: s.slot, accounts: &authService{origin: origin}}
	h := s.handler(d.admin(), d.public())
	const outsider = "198.51.100.4:4412"
	var cookie *http.Cookie
	var offer struct{ ID, Ticket, Code string }
	req := func(method, path, from, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin.String()+path, nil)
		r.RemoteAddr = from
		r.TLS = &tls.ConnectionState{ServerName: s.web}
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		r.Header.Set("Origin", site)
		r.Header.Set("X-WeRemote", "1")
		r.Header.Set("X-WeRemote-Request", offer.ID)
		r.Header.Set("X-WeRemote-Viewer", offer.Ticket)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	call := func(method, path string) int { return req(method, path, outsider, origin.String()).Code }
	if call("POST", visitorRoot) != 403 || call("GET", "/assistance/technicien") != 403 {
		t.Fatal("visitor enabled with guest downloads alone")
	}
	s.visitors = true
	for _, path := range []string{"/", "/api/devices", "/api/guest", "/assistance/viewer/auth.js", "/assistance/viewer/../index.html", visitorRoot + "/state?x", visitorRoot + "/%73tate", visitorRoot + "/control/"} {
		if call("GET", path) != 403 {
			t.Errorf("public route %s", path)
		}
	}
	if call("GET", "/assistance/technicien") != 200 || call("POST", visitorRoot+"/state") != 403 || req("POST", visitorRoot, outsider, "https://other.test").Code != 403 {
		t.Fatal("visitor method/origin")
	}
	d.accounts.policy.SiteKey = "public"
	for _, path := range []string{"/assistance", "/assistance/technicien"} {
		page := req("GET", path, outsider, "")
		body := page.Body.String()
		if page.Code != 200 || page.Header().Get("Set-Cookie") != "" || !strings.Contains(page.Header().Get("Content-Security-Policy"), "https://challenges.cloudflare.com") {
			t.Errorf("unexpected portal headers at %s", path)
		}
		for _, marker := range []string{`href="/assistance/WeRemote.exe"`, `href="/assistance/WeRemote-Assistance.apk"`, `id="visitCreate"`, `id="customerURL"`, `data-sitekey="public"`} {
			if strings.Count(body, marker) != 1 {
				t.Errorf("expected one %s at %s", marker, path)
			}
		}
		if strings.Contains(body, `href="/"`) || strings.Contains(body, `id="login"`) || strings.Contains(body, "auth.js") {
			t.Errorf("console link or login exposed at %s", path)
		}
	}
	if !strings.Contains(req("GET", "/assistance", "192.0.2.1:1234", "").Body.String(), `href="/"`) {
		t.Error("missing return link for the console network")
	}
	privacy := req("GET", "/confidentialite", outsider, "")
	if strings.Contains(privacy.Body.String(), "technician.js") || strings.Contains(privacy.Header().Get("Content-Security-Policy"), "https://challenges.cloudflare.com") {
		t.Error("privacy page unexpectedly includes the technician challenge")
	}
	if call("POST", visitorRoot) != 403 {
		t.Fatal("missing challenge accepted")
	}
	d.accounts.policy.SiteKey = ""
	w := req("POST", visitorRoot, outsider, origin.String())
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &offer) != nil || !visitorDigits.MatchString(offer.Code) || !requestID.MatchString(offer.ID) || !tokenRE.MatchString(offer.Ticket) {
		t.Fatal("invalid offer")
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != visitorCookie || cookies[0].Path != "/" || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Domain != "" {
		t.Fatal("invalid guest cookie")
	}
	state := visitorRoot + "/state"
	if call("GET", state) != 404 {
		t.Fatal("accepted ticket alone")
	}
	cookie = cookies[0]
	if req("GET", state, "198.51.100.5:4412", origin.String()).Code != 404 || call("GET", state) != 200 {
		t.Fatal("visitor address binding")
	}
	ticket := offer.Ticket
	offer.Ticket = randomHex(32)
	if call("DELETE", state) != 404 {
		t.Fatal("other tab cancelled offer")
	}
	offer.Ticket = ticket
	if call("GET", visitorRoot+"/control") != 404 || call("DELETE", state) != 204 || call("GET", state) != 404 {
		t.Fatal("early control or late access")
	}
	if _, _, ok := s.slot.guests.join(offer.Code, "windows"); ok {
		t.Fatal("cancelled offer still works")
	}
}

func TestVisitorClaim(t *testing.T) {
	for _, platform := range []string{"windows", "android"} {
		var b guestBook
		r := httptest.NewRequest("GET", "https://remote.test"+visitorRoot+"/state", nil)
		token := randomHex(32)
		r.AddCookie(&http.Cookie{Name: visitorCookie, Value: token})
		g, code, ticket, err := b.create("", peerIP(r), visitorHash(r))
		if err != nil || g.account != "" || g.operator != "" || g.platform != "" {
			t.Fatal("anonymous offer")
		}
		p := principal{ID: "operator", Tenant: "other"}
		if _, _, ok := b.claim(p, visitorHash(r), code); ok {
			t.Fatal("claimed via managed console")
		}
		if _, ok := b.browser(guestBrowser(p, token), g.id, ticket, "status"); ok {
			t.Fatal("reused visitor ticket in managed session")
		}
		var wg sync.WaitGroup
		var won atomic.Int32
		grants := make(chan string, 24)
		for range 24 {
			wg.Go(func() {
				if c, secret, ok := b.join(code, platform); ok {
					if c.id != g.id || c.phase != "pending" {
						t.Error("wrong claim")
					}
					won.Add(1)
					grants <- secret
				}
			})
		}
		wg.Wait()
		if won.Load() != 1 {
			t.Fatal("code did not have one winner")
		}
		secret := <-grants
		if _, ok := b.client(g.id, secret, platform); ok {
			t.Fatal("socket before review")
		}
		if _, ok := b.client(g.id, ticket, "status"); ok {
			t.Fatal("viewer as device")
		}
		if _, ok := b.browser(r, g.id, secret, "status"); ok {
			t.Fatal("device as viewer")
		}
		if platform == "android" {
			if _, ok := b.browser(r, g.id, ticket, "arm"); !ok {
				t.Fatal("phone not ready")
			}
		}
		if _, ok := b.client(g.id, secret, "status"); !ok {
			t.Fatal("device review")
		}
		if _, ok := b.client(g.id, secret, platform); !ok {
			t.Fatal("accepted device rejected")
		}
		if _, ok := b.client(g.id, secret, platform); ok {
			t.Fatal("replayed device socket")
		}
		b.entries[g.id].visitorUntil = time.Now()
		if b.live(g.id) {
			t.Fatal("session survived missing visitor")
		}
	}
}

func TestVisitorLimitsAndExpiry(t *testing.T) {
	var b guestBook
	session := digest([]byte("browser"))
	create := func() (guest, string, string, error) { return b.create("", "192.0.2.3", session) }
	g, code, _, _ := create()
	b.entries[g.id].until = time.Now()
	if _, _, ok := b.join(code, "windows"); ok {
		t.Fatal("expired offer")
	}
	for range 3 {
		if _, _, _, err := create(); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, _, err := create(); err == nil {
		t.Fatal("IP limit")
	}
	_, number, _, err := b.issue("android")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := b.join(number, "android"); ok {
		t.Fatal("visitor claimed signed-in offer")
	}
}

func TestVisitorRelay(t *testing.T) {
	origin, _ := url.Parse("https://remote.test")
	s, err := sharedConfig(origin, "directory.remote.test", "relay.remote.test", "", "192.0.2.1/32")
	if err != nil {
		t.Fatal(err)
	}
	s.guests, s.visitors = true, true
	s.slot = &controlSlot{}
	config := s.tlsConfig(&tls.Config{})
	permitted := func(ip string) bool {
		_, err := config.GetConfigForClient(&tls.ClientHelloInfo{ServerName: s.relay, Conn: testPeer{ip: ip}})
		return err == nil
	}
	const outside = "198.51.100.4"
	if permitted(outside) {
		t.Fatal("idle relay")
	}
	visitor := &control{id: "guest", visitorIP: outside}
	visitor.ice.Username = "guest-user"
	s.slot.relays.publish(visitor)
	if !permitted(outside) || permitted("198.51.100.5") || permitted("192.0.2.1") {
		t.Fatal("visitor relay scope")
	}
	s.slot.relays.remove(visitor)
	s.slot.relays.publish(&control{id: "managed"})
	if permitted(outside) || !permitted("192.0.2.1") {
		t.Fatal("managed relay scope")
	}
}

func TestVisitorChallenge(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	origin, _ := url.Parse("https://remote.test")
	a := authService{origin: origin, policy: registrationPolicy{SiteKey: "public", secret: "synthetic"}}
	for _, action := range []string{"signup", "assistance"} {
		http.DefaultTransport = turnstileTransport(func(*http.Request) (*http.Response, error) {
			body := "{\"success\":true,\"hostname\":\"remote.test\",\"action\":\"" + action + "\"}"
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})
		if a.acceptChallenge(t.Context(), "proof", "assistance") != (action == "assistance") {
			t.Fatal("incorrect challenge scope")
		}
	}
}
