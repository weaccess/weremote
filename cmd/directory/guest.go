package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/weaccess/weremote/agent"
)

// Never insert an invited computer into devices. The support number can only
// claim an offer. The two endpoints have unrelated 256-bit credentials.
type guest struct {
	// Set only for a session created by a technician without a console account.
	visitorIP                              string
	visitorUntil                           time.Time
	id, platform, operator, account, phase string
	number, grant, viewer, session         []byte
	until, lease                           time.Time
}
type guestBook struct {
	limits  authService
	mu      sync.Mutex
	entries map[string]*guest
}

var guestNumber = regexp.MustCompile("^[0-9]{9}$")

func guestProof(number string) []byte {
	return digest([]byte("WeRemote guest v1 " + number))
}

func (b *guestBook) prune(now time.Time) {
	for id, g := range b.entries {
		if (!g.visitorUntil.IsZero() && !now.Before(g.visitorUntil)) || !now.Before(g.until) || (!g.lease.IsZero() && !now.Before(g.lease)) {
			delete(b.entries, id)
		}
	}
}
func (b *guestBook) issue(platform string) (guest, string, string, error) {
	return b.create(platform, "", nil)
}

func (b *guestBook) create(platform, ip string, session []byte) (guest, string, string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.prune(now)
	if b.entries == nil {
		b.entries = map[string]*guest{}
	}
	if len(b.entries) >= 128 {
		return guest{}, "", "", fmt.Errorf("capacity")
	}
	digits, limit := 9, int64(1000000000)
	if ip != "" {
		count, fromIP := 0, 0
		for _, g := range b.entries {
			if g.visitorIP != "" {
				count++
			}
			if g.visitorIP == ip {
				fromIP++
			}
		}
		if count >= 32 || fromIP >= 3 || len(session) != 32 {
			return guest{}, "", "", fmt.Errorf("capacity")
		}
		digits, limit = 8, 100000000
	}
	for attempt := 0; attempt < 5; attempt++ {
		n, err := rand.Int(rand.Reader, big.NewInt(limit))
		if err != nil {
			return guest{}, "", "", err
		}
		code := fmt.Sprintf("%0*d", digits, n)
		proof := guestProof(code)
		collision := false
		for _, other := range b.entries {
			if bytes.Equal(other.number, proof) {
				collision = true
				break
			}
		}
		if collision {
			continue
		}
		token := randomHex(32)
		g := &guest{id: randomHex(16), platform: platform, phase: "waiting", number: proof, grant: digest([]byte(token)), until: now.Add(5 * time.Minute), lease: now.Add(20 * time.Second)}
		if ip != "" {
			// The browser receives a viewer ticket. Device credentials are
			// minted only when the customer types the short invitation.
			g.visitorIP, g.session, g.viewer, g.grant = ip, session, g.grant, nil
			g.phase = "offered"
			g.lease = time.Time{}
			g.visitorUntil = now.Add(30 * time.Second)
		}
		b.entries[g.id] = g
		return *g, code, token, nil
	}
	return guest{}, "", "", fmt.Errorf("capacity")
}

func (b *guestBook) claim(p principal, session []byte, code string) (guest, string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.prune(now)
	proof := guestProof(code)
	if p.ID == "" || len(session) != 32 || !guestNumber.MatchString(code) {
		return guest{}, "", false
	}
	for _, g := range b.entries {
		if g.phase != "waiting" || !bytes.Equal(g.number, proof) {
			continue
		}
		ticket := randomHex(32)
		g.number = nil
		g.account, g.operator, g.session, g.viewer = p.ID, p.Login, session, digest([]byte(ticket))
		g.phase, g.until = "pending", now.Add(2*time.Minute)
		return *g, ticket, true
	}
	return guest{}, "", false
}

func (b *guestBook) client(id, token, action string) (guest, bool) {
	if !requestID.MatchString(id) || !tokenRE.MatchString(token) {
		return guest{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.prune(now)
	g := b.entries[id]
	if g == nil || !bytes.Equal(g.grant, digest([]byte(token))) {
		return guest{}, false
	}
	switch action {
	case "end":
		delete(b.entries, id)
	case "status":
		if g.phase == "waiting" || (g.phase == "pending" && g.platform == "android") {
			g.lease = now.Add(20 * time.Second)
		} else if g.phase == "pending" || g.phase == "ready" {
			g.lease = time.Time{}
		} else {
			return guest{}, false
		}
	case "windows", "android":
		want := "pending"
		if action == "android" {
			want = "ready"
		}
		if g.platform != action || g.phase != want || !g.lease.IsZero() {
			return guest{}, false
		}
		g.phase = "active"
		g.until = now.Add(20 * time.Minute)
	default:
		return guest{}, false
	}
	return *g, true
}

func (b *guestBook) browser(r *http.Request, id, ticket, action string) (guest, bool) {
	if !requestID.MatchString(id) || !tokenRE.MatchString(ticket) {
		return guest{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(time.Now())
	p := current(r)
	g := b.entries[id]
	if g == nil || !bytes.Equal(g.viewer, digest([]byte(ticket))) {
		return guest{}, false
	}
	if isVisitorRoute(r) {
		if g.visitorIP == "" || g.visitorIP != peerIP(r) || !bytes.Equal(g.session, visitorHash(r)) {
			return guest{}, false
		}
		g.visitorUntil = time.Now().Add(30 * time.Second)
	} else if g.visitorIP != "" || p.ID == "" || g.account != p.ID || !bytes.Equal(g.session, sessionHash(r)) {
		return guest{}, false
	}
	switch action {
	case "cancel":
		delete(b.entries, id)
	case "arm":
		if g.platform != "android" || g.phase != "pending" {
			return guest{}, false
		}
		g.phase = "ready"
	case "status":
	default:
		return guest{}, false
	}
	return *g, true
}

func (b *guestBook) drop(id string) { b.mu.Lock(); defer b.mu.Unlock(); delete(b.entries, id) }
func (b *guestBook) live(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.prune(time.Now())
	return b.entries[id] != nil
}
func (g guest) key() string { return "guest:" + hex.EncodeToString(g.grant) }

func (d directory) guestClient(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" ||
		r.Header.Get("X-WeRemote-Guest") != "1" || r.ContentLength != 0 {
		w.WriteHeader(403)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/v1/guest/")
	var g guest
	if action == "join/windows" || action == "join/android" {
		if !d.shared.visitors {
			w.WriteHeader(404)
			return
		}
		d.joinVisitor(w, r, strings.TrimPrefix(action, "join/"))
		return
	}
	if action == "android" || action == "windows" {
		if !d.pilot.guests.limits.allow("guest-start:"+peerIP(r), 10) || !d.pilot.guests.limits.allow("guest-start", 100) {
			w.WriteHeader(429)
			return
		}
		var code, token string
		var err error
		g, code, token, err = d.pilot.guests.issue(action)
		if err != nil {
			w.WriteHeader(429)
			return
		}
		w.Header().Set("X-WeRemote-Code", code)
		w.Header().Set("X-WeRemote-Grant", token)
		w.Header().Set("X-WeRemote-Request", g.id)
	} else {
		if !d.pilot.guests.limits.allow("guest-poll:"+peerIP(r), 1200) {
			w.WriteHeader(429)
			return
		}
		var ok bool
		g, ok = d.pilot.guests.client(r.Header.Get("X-WeRemote-Request"), r.Header.Get("X-WeRemote-Grant"), action)
		if !ok {
			w.WriteHeader(404)
			return
		}
	}
	phase := g.phase
	if phase == "pending" && g.platform == "android" {
		phase = "waiting"
	}
	if phase == "pending" && g.visitorIP == "" {
		w.Header().Set("X-WeRemote-Operator", g.operator)
	}

	w.Header().Set("X-WeRemote-State", phase)
	w.WriteHeader(204)
}

func (d directory) guestOperator(w http.ResponseWriter, r *http.Request, _ string) {
	if d.shared == nil || !d.shared.guests || r.URL.RawQuery != "" {
		w.WriteHeader(404)
		return
	}
	p := current(r)
	if r.PathValue("request") == "" {
		if rejectLimit(w, d.pilot.seats.status(d.limits, p, false).Reason) {
			return
		}
		if !d.pilot.guests.limits.allow("guest-account:"+p.ID, 6) || !d.pilot.guests.limits.allow("guest-ip:"+peerIP(r), 18) ||
			!d.pilot.guests.limits.allow("guest-claims", 90) {
			w.WriteHeader(429)
			return
		}
		g, ticket, ok := d.pilot.guests.claim(p, sessionHash(r), r.Header.Get("X-WeRemote-Code"))
		if !ok {
			d.audit(p.ID, "guest_miss", peerIP(r))
			w.WriteHeader(404)
			return
		}
		d.audit(p.ID, "guest_"+g.platform+"_claim", peerIP(r))
		reply(w, map[string]string{"id": g.id, "ticket": ticket, "platform": g.platform})
		return
	}
	action := "status"
	if r.Method == "DELETE" {
		action = "cancel"
	}
	g, ok := d.pilot.guests.browser(r, r.PathValue("request"), r.Header.Get("X-WeRemote-Viewer"), action)
	if !ok {
		w.WriteHeader(404)
		return
	}
	if action == "cancel" {
		w.WriteHeader(204)
		return
	}
	reply(w, map[string]string{"state": g.phase})
}

// The Windows client opens this single-use socket only after the person at
// the desktop has reviewed the request and accepted screen/input.
func (d directory) guestWindows(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		r.Header.Get("X-WeRemote-Guest") != "1" || r.Header.Get("X-WeRemote-Consent") != "screen-input" {
		w.WriteHeader(403)
		return
	}
	g, ok := d.pilot.guests.client(strings.TrimPrefix(r.URL.Path, "/v1/guest/control/"), r.Header.Get("X-WeRemote-Grant"), "windows")
	if !ok {
		w.WriteHeader(403)
		return
	}
	defer d.pilot.guests.drop(g.id)
	ctx, cancel := context.WithDeadline(r.Context(), g.until)
	defer cancel()
	valid := func(check context.Context) bool {
		var one int
		if g.visitorIP != "" {
			return d.pilot.guests.live(g.id)
		}
		return d.pilot.guests.live(g.id) && d.db.QueryRowContext(check, `SELECT 1`+validSession+` AND a.id=$2`, g.session, g.account).Scan(&one) == nil
	}
	if !valid(ctx) {
		w.WriteHeader(403)
		return
	}
	c := &control{visitorIP: g.visitorIP, id: g.id, session: g.session, viewer: g.viewer, hub: agent.NewHub(ctx), offers: make(chan string, 1), answer: make(chan string, 1), done: ctx.Done()}
	seat, reason := d.admit(ctx, g.id, g.session, g.visitorIP != "", false)
	if rejectLimit(w, reason) {
		return
	}
	defer d.pilot.seats.release(seat)
	d.audit(g.account, "guest_windows_consent", g.visitorIP)
	defer d.audit(g.account, "guest_windows_end", "")
	d.relayControl(w, r, c, ctx, cancel, &atomic.Bool{}, valid)
}
