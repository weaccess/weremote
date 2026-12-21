package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReservationIsolation(t *testing.T) {
	m := newSessions("", time.Minute)
	defer m.shutdown()
	who, key := principal{"A", "alice"}, target{"A", "PC-1"}
	g, err := m.reserve(who, key)
	if err != nil {
		t.Fatal(err)
	}
	s := m.lookup(who, key, g.ID)
	if s == nil {
		t.Fatal("missing reservation")
	}
	for _, other := range []principal{{"A", "bob"}, {"B", "alice"}, {}} {
		if m.lookup(other, key, g.ID) != nil {
			t.Fatal("foreign grant accepted")
		}
	}
	if _, err = m.reserve(principal{"B", "alice"}, key); err != errMissing {
		t.Fatal("tenant mismatch")
	}
	if _, err = m.reserve(principal{"B", "alice"}, target{"B", "PC-1"}); err != nil {
		t.Fatal("independent organization blocked")
	}
	m.end(key, s)
	next, err := m.reserve(who, key)
	if err != nil {
		t.Fatal(err)
	}
	m.end(key, s)
	if m.lookup(who, key, g.ID) != nil || m.lookup(who, key, next.ID) == nil || next.ICE.Credential == g.ICE.Credential {
		t.Fatal("stale grant or reused credentials")
	}
}

func TestExclusive(t *testing.T) {
	m := newSessions("", time.Minute)
	defer m.shutdown()
	var group sync.WaitGroup
	var won atomic.Int32
	for i := 0; i < 32; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			_, err := m.reserve(principal{"A", "alice"}, target{"A", "pc"})
			if err == nil {
				won.Add(1)
			} else if err != errBusy {
				t.Error(err)
			}
		}()
	}
	group.Wait()
	if won.Load() != 1 {
		t.Fatalf("winners: %d", won.Load())
	}
}

func TestExpiration(t *testing.T) {
	m := newSessions("", 50*time.Millisecond)
	defer m.shutdown()
	who, key := principal{"A", "alice"}, target{"A", "pc"}
	g, err := m.reserve(who, key)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		m.mu.Lock()
		active := len(m.active)
		m.mu.Unlock()
		if active == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("reservation not released")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if time.Now().Before(g.Expires) || m.lookup(who, key, g.ID) != nil {
		t.Fatal("incorrect expiry")
	}
}

func TestLocalAPI(t *testing.T) {
	const host = "127.0.0.1:7900"
	const origin = "http://" + host
	l := NewLab(host, "test-token", t.TempDir(), 0)
	defer l.Close()
	call := func(method, site, auth, id, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, origin+"/api/session", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth)
		req.Header.Set("X-WeRemote-Session", id)
		req.Header.Set("Origin", site)
		req.Header.Set("Content-Type", "application/sdp")
		rec := httptest.NewRecorder()
		l.ServeHTTP(rec, req)
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected status/headers: %d", rec.Code)
		}
		return rec.Body.String()
	}
	call("POST", origin, "", "", "", 403)
	call("POST", "http://foreign.invalid", "test-token", "", "", 403)
	var g reservation
	if err := json.Unmarshal([]byte(call("POST", origin, "test-token", "", "", 201)), &g); err != nil {
		t.Fatal(err)
	}
	call("POST", origin, "test-token", "", "", 409)
	call("PUT", origin, "test-token", g.ID, "bad", 400)
	call("PUT", origin, "test-token", g.ID, strings.Repeat("x", 65536), 413)
	call("DELETE", origin, "test-token", "wrong", "", 404)
	call("DELETE", origin, "test-token", g.ID, "", 204)
	call("DELETE", origin, "test-token", g.ID, "", 404)
}

func TestAgentPresenceRequiresLabAccess(t *testing.T) {
	const host = "127.0.0.1:7900"
	const origin = "http://" + host
	lab := NewLab(host, "test-token", t.TempDir(), 0)
	defer lab.Close()
	for _, tc := range []struct {
		host, origin, token string
		want                int
	}{
		{host, "", "", 403},
		{host, origin, "invalid", 403},
		{host, "http://other.invalid", "test-token", 403},
		{"other.invalid", "", "test-token", 403},
		{host, "", "test-token", 200},
		{host, origin, "test-token", 200},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+"/api/agent", nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		req.Header.Set("Origin", tc.origin)
		rec := httptest.NewRecorder()
		lab.ServeHTTP(rec, req)
		if rec.Code != tc.want || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected status/headers: %d", rec.Code)
		}
		if rec.Code == 200 && strings.TrimSpace(rec.Body.String()) != "{\"ready\":false}" {
			t.Fatal("only the availability flag should be public to the operator")
		}
	}
}
