package main

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func guestBrowser(p principal, token string) *http.Request {
	r := httptest.NewRequest("GET", "https://remote.test/api/guest", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	return r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
}

func TestGuestAuthorization(t *testing.T) {
	for _, platform := range []string{"windows", "android"} {
		var b guestBook
		g, num, grant, err := b.issue(platform)
		if err != nil || !guestNumber.MatchString(num) || !tokenRE.MatchString(grant) || tokenRE.MatchString(g.key()) {
			t.Fatal("invalid invitation")
		}
		p := principal{ID: "operator", Login: "support@example.test", Role: "technician"}
		token := randomHex(32)
		r := guestBrowser(p, token)
		if _, ok := b.client(g.id, grant, platform); ok {
			t.Fatal("unclaimed invitation connected")
		}
		if _, _, ok := b.claim(principal{}, sessionHash(r), num); ok {
			t.Fatal("anonymous claim")
		}
		if _, _, ok := b.claim(p, nil, num); ok {
			t.Fatal("sessionless claim")
		}
		claimed, ticket, ok := b.claim(p, sessionHash(r), num)
		if !ok || claimed.operator != p.Login || claimed.phase != "pending" || ticket == grant {
			t.Fatal("claim failed")
		}
		if _, _, ok := b.claim(p, sessionHash(r), num); ok {
			t.Fatal("replayed code")
		}
		if _, ok := b.client(g.id, grant, platform); ok {
			t.Fatal("connected before identity delivered")
		}
		if _, ok := b.client(g.id, ticket, "status"); ok {
			t.Fatal("exchanged grant and ticket")
		}
		if _, ok := b.browser(r, g.id, grant, "cancel"); ok {
			t.Fatal("grant is not a ticket")
		}
		if _, ok := b.browser(guestBrowser(p, randomHex(32)), g.id, ticket, "cancel"); ok {
			t.Fatal("different session")
		}
		if _, ok := b.browser(guestBrowser(principal{ID: "other"}, token), g.id, ticket, "cancel"); ok {
			t.Fatal("different account")
		}
		if platform == "android" {
			if _, ok := b.browser(r, g.id, ticket, "arm"); !ok {
				t.Fatal("cannot arm phone")
			}
			if _, ok := b.browser(r, g.id, ticket, "arm"); ok {
				t.Fatal("duplicate phone socket")
			}
		}
		if _, ok := b.client(g.id, grant, "status"); !ok {
			t.Fatal("cannot deliver operator identity")
		}
		if platform == "windows" {
			if _, ok := b.client(g.id, grant, "android"); ok {
				t.Fatal("wrong platform")
			}
		} else if _, ok := b.client(g.id, grant, "windows"); ok {
			t.Fatal("wrong platform")
		}
		if a, ok := b.client(g.id, grant, platform); !ok || a.phase != "active" {
			t.Fatal("connection refused")
		}
		if _, ok := b.client(g.id, grant, platform); ok {
			t.Fatal("socket replay")
		}
		if _, ok := b.browser(r, g.id, ticket, "cancel"); !ok || b.live(g.id) {
			t.Fatal("withdrawal failed")
		}
	}
}

func TestGuestExpiryAndRace(t *testing.T) {
	var b guestBook
	p := principal{ID: "a", Login: "operator@example.org", Tenant: "example"}
	s := digest([]byte("session"))
	g, num, token, _ := b.issue("windows")
	var winners atomic.Int32
	var batch sync.WaitGroup
	for range 24 {
		batch.Go(func() {
			if _, _, ok := b.claim(p, s, num); ok {
				winners.Add(1)
			}
		})
	}
	batch.Wait()
	if winners.Load() != 1 {
		t.Fatal("concurrent claims")
	}
	if _, ok := b.client(g.id, token, "end"); !ok || b.live(g.id) {
		t.Fatal("withdrawal failed")
	}
	for _, expired := range []bool{false, true} {
		g, num, _, _ := b.issue("android")
		if expired {
			b.entries[g.id].until = time.Now()
		} else {
			b.entries[g.id].lease = time.Now()
		}
		if _, _, ok := b.claim(p, s, num); ok {
			t.Fatal("claim after code or lease expired")
		}
	}
}

func TestGuestWebIsolation(t *testing.T) {
	o, _ := url.Parse("https://remote.test")
	s, err := sharedConfig(o, "directory.remote.test", "relay.remote.test", "legacy.test", "192.0.2.1/32")
	if err != nil {
		t.Fatal(err)
	}
	s.guests = true
	d := directory{shared: s, pilot: &controlSlot{}}
	h := s.handler(d.admin(), d.public())
	req := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://remote.test"+path, nil)
		r.TLS = &tls.ConnectionState{ServerName: s.web}
		r.RemoteAddr = "198.51.100.1:12345"
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		r.Header.Set("Accept-Language", "en-GB")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"/", "/health", "/android/guest", "/api/guest", "/api/options", "/api/devices", "/api/windows", "/assistance/", "/assistance/%2e%2e/", "/assistance?", "/assistance?code=1", "/%61ssistance", "/assistance/../app.js", "/assistance/guest.html", "/assistance/WeRemote-x64.msi"} {
		if w := req("GET", path); w.Code != 403 {
			t.Errorf("%s returned %d", path, w.Code)
		}
	}
	hint := req("GET", "/")
	if !strings.Contains(hint.Body.String(), `href="/assistance">Guest access`) || strings.Contains(hint.Body.String(), "<form") || hint.Header().Get("Set-Cookie") != "" {
		t.Fatal("expected only a public assistance link for an unlisted network")
	}
	if req("GET", "/?signup=1").Body.Len() != 0 || req("GET", "/api/devices").Body.Len() != 0 {
		t.Fatal("hint should only appear at the root")
	}
	if req("POST", "/assistance").Code != 403 {
		t.Fatal("public write")
	}
	for _, path := range []string{"/assistance", "/confidentialite", "/assistance/guest.css", "/assistance/WeRemote-Assistance.apk", "/assistance/WeRemote.exe"} {
		if w := req("HEAD", path); w.Code != 200 {
			t.Errorf("%s returned %d", path, w.Code)
		}
	}
	page := req("GET", "/assistance")
	if !strings.Contains(page.Body.String(), "Get remote support") || strings.Contains(page.Body.String(), "play.google.com") || page.Header().Get("Set-Cookie") != "" {
		t.Fatal("unexpected guest page")
	}
	if strings.Contains(page.Body.String(), "visitCreate") || strings.Contains(page.Body.String(), "technician.js") {
		t.Fatal("downloads alone exposed the technician controls")
	}
	s.play = true
	if !strings.Contains(req("GET", "/assistance").Body.String(), "play.google.com/store/apps/details?id=pro.weaccess.assist") {
		t.Fatal("store not linked")
	}
	s.guests = false
	for _, path := range []string{"/assistance", "/assistance/technicien"} {
		if req("GET", path).Code != 404 {
			t.Errorf("disabled guest access at %s", path)
		}
	}
}

func TestGuestNativeRoutes(t *testing.T) {
	d := directory{shared: &sharedPort{agent: "directory.remote.test", alias: "legacy.test", guests: true}, pilot: &controlSlot{}}
	issue := func(host, origin, mark string) int {
		r := httptest.NewRequest("POST", "https://"+host+"/v1/guest/windows", nil)
		r.TLS = &tls.ConnectionState{ServerName: host}
		r.Header.Set("Origin", origin)
		r.Header.Set("X-WeRemote-Guest", mark)
		w := httptest.NewRecorder()
		d.public().ServeHTTP(w, r)
		return w.Code
	}
	if issue(d.shared.agent, "", "1") != 204 || issue(d.shared.agent, "https://remote.test", "1") != 403 || issue(d.shared.agent, "", "") != 403 || issue(d.shared.alias, "", "1") != 401 {
		t.Fatal("guest client route")
	}
	d.shared.guests = false
	if issue(d.shared.agent, "", "1") != 401 {
		t.Fatal("disabled guest client")
	}
}
