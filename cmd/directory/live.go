package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/lib/pq"
)

// One LISTEN connection per controller. A subscription holds neither a DB
// connection nor a remote assistance seat. Only the authenticated list API
// returns device data, never this socket.
type inventoryHub struct {
	mu       sync.Mutex
	watchers map[*inventoryWatch]struct{}
}

type inventoryWatch struct {
	account, tenant, role, site, group string
	dirty                              chan struct{}
}

func (h *inventoryHub) subscribe(p principal) *inventoryWatch {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.watchers) >= 256 {
		return nil
	}
	var tenant, account int
	for w := range h.watchers {
		if w.tenant == p.Tenant {
			tenant++
		}
		if w.account == p.ID {
			account++
		}
	}
	if tenant >= 64 || account >= 8 {
		return nil
	}
	if h.watchers == nil {
		h.watchers = make(map[*inventoryWatch]struct{})
	}
	w := &inventoryWatch{p.ID, p.Tenant, p.Role, p.Site, p.Group, make(chan struct{}, 1)}
	h.watchers[w] = struct{}{}
	return w
}

func (h *inventoryHub) remove(w *inventoryWatch) {
	h.mu.Lock()
	delete(h.watchers, w)
	h.mu.Unlock()
}

func (h *inventoryHub) notify(n *pq.Notification) {
	// lib/pq sends nil after reconnect. Reconcile all open consoles once in
	// case a transaction committed during the gap.
	var scope []string
	if n != nil && (json.Unmarshal([]byte(n.Extra), &scope) != nil || len(scope) != 3) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for w := range h.watchers {
		if n != nil {
			if scope[0] != w.tenant {
				continue
			}
			if w.role == "technician" && (scope[1] == "" || scope[1] != w.site || w.group != "" && scope[2] != w.group) {
				continue
			}
		}
		select {
		case w.dirty <- struct{}{}:
		default:
		}
	}
}

func (h *inventoryHub) listen(dsn string) {
	l := pq.NewListener(dsn, time.Second, 30*time.Second, func(event pq.ListenerEventType, _ error) {
		if event == pq.ListenerEventDisconnected {
			log.Print("Notifications du parc interrompues, reconnexion automatique")
		}
	})
	defer l.Close()
	if err := l.Listen("weremote_inventory"); err != nil {
		log.Print("Notifications du parc indisponibles, actualisation périodique maintenue")
		return
	}
	h.notify(nil)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case n, ok := <-l.Notify:
			if !ok {
				return
			}
			h.notify(n)
		case <-ticker.C:
			_ = l.Ping()
		}
	}
}

func (d directory) watchInventory(w http.ResponseWriter, r *http.Request, _ string) {
	// Browsers cannot set X-WeRemote on a WebSocket handshake. Require the
	// exact configured Origin in addition to the session and normal Host checks.
	if r.Method != "GET" || r.URL.RawQuery != "" || len(r.Header.Values("Origin")) != 1 ||
		r.Header.Get("Origin") != d.accounts.origin.String() || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if d.updates == nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	sub := d.updates.subscribe(current(r))
	if sub == nil {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		d.updates.remove(sub)
		return
	}
	// The connection is hijacked. Release the public HTTP request slot now;
	// lifetime and cleanup of the socket are covered by the separate quotas.
	go d.sendInventory(ws, sub, sessionHash(r), peerIP(r))
}

func (d directory) sendInventory(ws *websocket.Conn, sub *inventoryWatch, token []byte, ip string) {
	defer d.updates.remove(sub)
	defer ws.CloseNow()
	ctx := ws.CloseRead(context.Background())
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	var next time.Time
	var pending <-chan time.Time
	for {
		ping := false
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ping = true
		case <-sub.dirty:
			// Fixed window, not a trailing debounce: continuous changes cannot
			// postpone the update forever or cause a read per device.
			if pending == nil {
				pending = time.After(max(100*time.Millisecond, time.Until(next)))
			}
			continue
		case <-pending:
			pending = nil
			next = time.Now().Add(500 * time.Millisecond)
		}
		check, cancel := context.WithTimeout(ctx, 4*time.Second)
		p, err := d.sessionPrincipal(check, token)
		if err != nil || p.ID != sub.account || p.Tenant != sub.tenant || p.Role != sub.role ||
			p.Site != sub.site || p.Group != sub.group || !networkAllows(p.Networks, ip) || (!p.Owner && !d.limits.teamEnabled(p)) {
			cancel()
			return
		}
		if ping {
			err = ws.Ping(check)
		} else {
			err = ws.Write(check, websocket.MessageText, []byte("refresh"))
		}
		cancel()
		if err != nil {
			return
		}
	}
}
