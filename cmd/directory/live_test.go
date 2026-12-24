package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/lib/pq"
)

func TestInventoryScope(t *testing.T) {
	var h inventoryHub
	admin := h.subscribe(principal{ID: "a", Tenant: "alpha", Role: "admin"})
	tech := func(id, tenant, site, group string) *inventoryWatch {
		return h.subscribe(principal{ID: id, Tenant: tenant, Role: "technician", Site: site, Group: group})
	}
	site := tech("b", "alpha", "Lyon", "")
	group := tech("c", "alpha", "Lyon", "Accueil")
	otherGroup := tech("d", "alpha", "Lyon", "Support")
	otherSite := tech("e", "alpha", "Paris", "Accueil")
	otherTenant := tech("f", "bravo", "Lyon", "Accueil")
	unassigned := tech("g", "alpha", "", "")
	all := []*inventoryWatch{admin, site, group, otherGroup, otherSite, otherTenant, unassigned}
	for _, tc := range []struct {
		data string
		want string
	}{
		{`["alpha","Lyon","Accueil"]`, "abc"},
		{`["alpha","Lyon",""]`, "ab"},
		{`["alpha","",""]`, "a"},
		{`["bravo","Lyon","Accueil"]`, "f"},
		{`["alpha","Lyon"]`, ""},
		{"null", ""},
	} {
		for range 100 {
			h.notify(&pq.Notification{Extra: tc.data})
		}
		for _, w := range all {
			if len(w.dirty) != 0 {
				<-w.dirty
				if !strings.Contains(tc.want, w.account) || len(w.dirty) != 0 {
					t.Fatalf("unexpected signal for %s (%s)", w.account, tc.data)
				}
			} else if strings.Contains(tc.want, w.account) {
				t.Fatalf("missing signal for %s (%s)", w.account, tc.data)
			}
		}
	}
	h.remove(otherTenant)
	h.notify(nil)
	if len(otherTenant.dirty) != 0 || len(group.dirty) != 1 {
		t.Fatal("incorrect reconciliation after PostgreSQL reconnect")
	}
}

func TestInventoryLimits(t *testing.T) {
	var h inventoryHub
	for tenant := range 4 {
		p := principal{Tenant: fmt.Sprint(tenant)}
		for user := range 8 {
			p.ID = fmt.Sprintf("%d-%d", tenant, user)
			for range 8 {
				if h.subscribe(p) == nil {
					t.Fatal("early denial")
				}
			}
			if h.subscribe(p) != nil {
				t.Fatal("account quota")
			}
		}
		p.ID = "extra"
		if h.subscribe(p) != nil {
			t.Fatal("organization quota")
		}
	}
	if h.subscribe(principal{Tenant: "extra", ID: "extra"}) != nil {
		t.Fatal("global quota")
	}
	for w := range h.watchers {
		h.remove(w)
	}
	if h.subscribe(principal{Tenant: "extra", ID: "extra"}) == nil {
		t.Fatal("quota not released")
	}
}

// As in TestFirebaseDirectory, run against a disposable PostgreSQL instance.
func TestInventorySession(t *testing.T) {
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
	ns := "watch_test_" + randomHex(8)
	exec("CREATE SCHEMA " + ns + "; SET search_path TO " + ns)
	defer exec("DROP SCHEMA " + ns + " CASCADE")
	exec(schema)
	exec("INSERT INTO tenants(slug) VALUES ('alpha')")
	// PostgreSQL folds duplicate notifications in the same commit. A marker
	// lets the test assert *absence* of a signal without relying on sleeps.
	t.Run("transitions", func(t *testing.T) {
		l := pq.NewListener(dsn, time.Second, time.Second, nil)
		defer l.Close()
		if err := l.Listen("weremote_inventory"); err != nil {
			t.Fatal(err)
		}
		check := func(sql string, want ...string) {
			t.Helper()
			if _, err := db.Exec(sql + "; SELECT pg_notify('weremote_inventory','done')"); err != nil {
				t.Fatal(err)
			}
			for _, scope := range append(want, "done") {
				select {
				case n := <-l.Notify:
					if n == nil || strings.ReplaceAll(n.Extra, " ", "") != scope {
						t.Fatalf("%s: expected %s, got %v", sql, scope, n)
					}
				case <-time.After(2 * time.Second):
					t.Fatal("missing inventory signal", sql)
				}
			}
		}
		const lyon = `["alpha","Lyon","Accueil"]`
		const lille = `["alpha","Lille","Support"]`
		check("INSERT INTO devices(tenant,id,fingerprint,hostname,site,team,expires) VALUES ('alpha','1','fp','PC','Lyon','Accueil',now()+interval '1 day')", lyon)
		// Presence-only clients have no ready_until transition to trigger a refresh.
		check("UPDATE devices SET last_seen=now()", lyon)
		check("UPDATE devices SET disconnected=true", lyon)
		check("UPDATE devices SET disconnected=true")
		check("UPDATE devices SET last_seen=now(),disconnected=false", lyon)
		const heartbeat = "UPDATE devices SET last_seen=now(),ready_until=now()+interval '20 seconds'"
		check(heartbeat, lyon)
		check(heartbeat)
		check("UPDATE devices SET screen_locked=true", lyon)
		check("UPDATE devices SET lock_until=now()+interval '5 seconds'", lyon)
		check("UPDATE devices SET lock_until=now()+interval '5 seconds'")
		check("UPDATE devices SET screen_locked=false,lock_until=NULL", lyon)
		check("UPDATE devices SET site='Lille',team='Support'", lyon, lille)
		check("UPDATE devices SET decision='approved'", lille)
		check("UPDATE devices SET decision='withdrawn'", lille)
		check("UPDATE devices SET last_seen=now()-interval '46 seconds',ready_until=NULL", lille)
		check(heartbeat, lille)
		check("UPDATE devices SET revoked=now()", lille)
		check("DELETE FROM devices", lille)
	})
	exec("INSERT INTO admins(id,tenant,owner,login,password,last_step) VALUES ('a','alpha',true,'test','',0)")
	token := randomHex(32)
	exec("INSERT INTO console_sessions(token_hash,admin_id,method) VALUES ($1,'a','totp')", digest([]byte(token)))
	mux := http.NewServeMux()
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	origin, _ := url.Parse(srv.URL)
	d := directory{db: db, accounts: &authService{origin: origin}, updates: &inventoryHub{}}
	guard := newPublicGuard()
	mux.Handle("/", guard.protect(d.admin(), false))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "wss://"+origin.Host+"/inventory/watch", &websocket.DialOptions{
		HTTPClient: srv.Client(),
		HTTPHeader: http.Header{"Origin": {srv.URL}, "Cookie": {sessionCookie + "=" + token}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	signal := func() { d.updates.notify(&pq.Notification{Extra: `["alpha","Lyon",""]`}) }
	signal()
	kind, data, err := ws.Read(ctx)
	if err != nil || kind != websocket.MessageText || string(data) != "refresh" {
		t.Fatalf("unexpected signal (%v)", err)
	}
	if len(guard.webSlots) != 0 {
		t.Fatal("watch retained an HTTP worker")
	}
	exec("DELETE FROM console_sessions")
	signal()
	if _, _, err = ws.Read(ctx); err == nil || ctx.Err() != nil {
		t.Fatal("watch did not close on revoked session")
	}
}
