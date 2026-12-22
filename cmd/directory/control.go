package main

import (
	"context"
	"crypto/subtle"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/weaccess/weremote/agent"
	"github.com/weaccess/weremote/gateway"
	"github.com/weaccess/weremote/integrations/tailremote"
)

// All transports share the same admission policy. Each intervention has a
// separate hub, TURN allocation filter and credentials.
type controlSlot struct {
	seats   reservations
	relays  relayRegistry
	invites map[string]*androidInvite
	guests  guestBook
	mu      sync.Mutex
	ready   chan struct{}
}

func (s *controlSlot) nextReady() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready == nil {
		s.ready = make(chan struct{})
	}
	return s.ready
}

func (s *controlSlot) notifyReady() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready != nil {
		close(s.ready)
		s.ready = nil
	}
}

type control struct {
	visitorIP          string
	relay              *gateway.Relay
	tenant, device, id string
	viewer, session    []byte
	hub                *agent.Hub
	ice                gateway.ICE
	display            displaySize
	offers             chan string
	answer             chan string
	done               <-chan struct{}
	used               atomic.Bool
}

const permitted = ` request_id=$1 AND NOT locked_access AND viewer_hash IS NOT NULL
 AND ((lock_phase='screen' AND screen_locked AND lock_until>clock_timestamp() AND service_fp=$2)
   OR (lock_phase IN ('','desktop') AND NOT screen_locked AND fingerprint=$2))
 AND EXISTS (SELECT 1 FROM console_sessions s JOIN admins a ON a.id=s.admin_id
 WHERE s.token_hash=devices.console_session AND NOT a.disabled AND a.tenant=devices.tenant
 AND (devices.lock_phase='' OR (a.owner AND devices.password_session AND devices.password_ready))
 AND (a.role<>'technician' OR (devices.site=a.scope_site AND devices.site<>'' AND (a.scope_team='' OR devices.team=a.scope_team))) AND s.expires>clock_timestamp())
 AND revoked IS NULL AND expires>clock_timestamp() AND decision='approved'
 AND decision_until>clock_timestamp() AND ready_until>clock_timestamp()`

type displaySize struct {
	Width  int `json:"pixelWidth"`
	Height int `json:"pixelHeight"`
}

func displayFromHeader(s string) displaySize {
	w, h, ok := strings.Cut(s, "x")
	width, e1 := strconv.Atoi(w)
	height, e2 := strconv.Atoi(h)
	if !ok || e1 != nil || e2 != nil || width < 320 || height < 320 || width > 16384 || height > 16384 {
		return displaySize{}
	}
	return displaySize{width, height}
}

func (d directory) attach(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("request")
	if !requestID.MatchString(id) || r.Header.Get("Origin") != "" || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		w.WriteHeader(400)
		return
	}
	fp := digest(r.TLS.PeerCertificates[0].Raw)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	c := &control{id: id, hub: agent.NewHub(ctx), offers: make(chan string, 1), answer: make(chan string, 1), done: ctx.Done()}
	var phase string
	var negotiated atomic.Bool
	err := d.db.QueryRowContext(ctx, `UPDATE devices SET control_used=true WHERE `+permitted+`
 AND NOT control_used RETURNING tenant,id,viewer_hash,console_session,lock_phase`, id, fp).Scan(&c.tenant, &c.device, &c.viewer, &c.session, &phase)
	if err != nil {
		w.WriteHeader(403)
		return
	}
	seat, reason := d.admit(ctx, id, c.session, false, phase == "desktop")
	defer func() {
		end, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		// This defer runs after the old relay and history entry have closed.
		// An abrupt disconnect alone can never authorize the user desktop.
		if seat != nil {
			if phase == "screen" && negotiated.Load() {
				d.pilot.seats.transfer(seat)
			} else {
				defer d.pilot.seats.release(seat)
			}
		}
		if phase == "screen" && negotiated.Load() {
			updated, err := d.db.ExecContext(end, `UPDATE devices SET lock_phase='switching',decision_until=least(decision_until,now()+interval '5 seconds')
             WHERE request_id=$1 AND service_fp=$2 AND lock_phase='screen' AND decision='approved'
             AND password_ready AND password_session AND control_used AND ready_until>now()
             AND decision_until>now() AND revoked IS NULL AND expires>now()`, id, fp)
			if err != nil {
				d.pilot.seats.release(seat)
			} else if n, _ := updated.RowsAffected(); n != 1 {
				d.pilot.seats.release(seat)
			}
			return
		}
		d.db.ExecContext(end, `UPDATE devices SET decision='cancelled' WHERE request_id=$1 AND lock_phase=$3
          AND CASE WHEN lock_phase='screen' THEN service_fp ELSE fingerprint END=$2 AND decision='approved'`, id, fp, phase)
	}()
	if rejectLimit(w, reason) {
		return
	}
	valid := func(check context.Context) bool {
		var one int
		return d.db.QueryRowContext(check, `SELECT 1 FROM devices WHERE `+permitted, id, fp).Scan(&one) == nil
	}
	d.relayControl(w, r, c, ctx, cancel, &negotiated, valid)
}

func (d directory) relayControl(w http.ResponseWriter, r *http.Request, c *control, ctx context.Context, cancel context.CancelFunc, negotiated *atomic.Bool, valid func(context.Context) bool) {
	id := c.id
	uri := "turn:127.0.0.1:28789?transport=tcp"
	if d.shared != nil {
		uri = "turns:" + net.JoinHostPort(d.shared.relay, d.shared.port) + "?transport=tcp"
	}
	relay, ice := gateway.NewChannel(uri)
	defer relay.Close()
	c.relay, c.ice = relay, ice
	c.display = displayFromHeader(r.Header.Get("X-WeRemote-Display"))
	if !d.pilot.relays.publish(c) {
		w.WriteHeader(409)
		return
	}
	defer d.pilot.relays.remove(c)
	if c.device != "" {
		if _, err := d.db.ExecContext(ctx, `INSERT INTO connections(tenant,device,request,operator_name)
 SELECT d.tenant,d.id,d.request_id,coalesce(a.email,a.login) FROM devices d JOIN console_sessions s ON d.console_session=s.token_hash
 JOIN admins a ON s.admin_id=a.id WHERE d.tenant=$1 AND d.id=$2 AND d.request_id=$3
 ON CONFLICT(tenant,device,request) DO UPDATE SET ended=NULL`, c.tenant, c.device, id); err != nil {
			w.WriteHeader(500)
			return
		}
		defer func() {
			end, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			d.db.ExecContext(end, `UPDATE connections SET ended=now() WHERE tenant=$1 AND device=$2 AND request=$3`, c.tenant, c.device, id)
		}()
	}
	// Revocation, logout, local withdrawal or loss of the lease
	// also close a live relay, independently of the browser.
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				check, stop := context.WithTimeout(ctx, time.Second)
				ok := valid(check)
				stop()
				if !ok {
					cancel()
					return
				}
			}
		}
	}()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(18 * time.Second):
			return
		case offer := <-c.offers:
			remote := &agent.Remote{Hub: c.hub, IsAllocation: relay.IsAllocation}
			defer remote.Close()
			answer, port, err := remote.Answer(offer)
			if err != nil || relay.Bind(port) != nil {
				return
			}
			negotiated.Store(true)
			c.answer <- answer
			select {
			case <-ctx.Done():
			case <-remote.Done():
			}
		}
	}()
	c.hub.AcceptControl(w, r, d.pilot.notifyReady)
	// AcceptControl returns on disconnect or hand-off to Remote.
	if !c.used.Load() {
		cancel()
	}
	<-finished
}

func (d directory) view(w http.ResponseWriter, r *http.Request, tenant string) {
	c := d.pilot.relays.find(r.PathValue("request"))
	// The agent may still be opening its mTLS socket. Subscribe before checking
	// readiness to avoid missing the transition. Always re-check the full grant.
	if r.Method == "GET" && r.Header.Get("X-WeRemote-Wait") == "1" {
		deadline := time.NewTimer(time.Second)
		defer deadline.Stop()
	wait:
		for {
			ready := d.pilot.nextReady()
			c = d.pilot.relays.find(r.PathValue("request"))
			if c != nil && c.hub.Available() {
				break
			}
			select {
			case <-r.Context().Done():
				return
			case <-deadline.C:
				c = d.pilot.relays.find(r.PathValue("request"))
				break wait
			case <-ready:
				// Another intervention may have become ready first.
			}
		}
	}
	session := sessionHash(r)
	if isVisitorRoute(r) {
		session = visitorHash(r)
	}
	if c == nil || (c.visitorIP != "") != isVisitorRoute(r) || subtle.ConstantTimeCompare(c.session, session) != 1 || tenant != c.tenant || r.PathValue("id") != c.device || r.PathValue("request") != c.id ||
		subtle.ConstantTimeCompare(digest([]byte(r.Header.Get("X-WeRemote-Viewer"))), c.viewer) != 1 {
		w.WriteHeader(404)
		return
	}
	if r.Method == "GET" {
		if !c.hub.Available() || c.used.Load() {
			w.WriteHeader(409)
			return
		}
		reply(w, struct {
			gateway.ICE
			Display displaySize `json:"display"`
		}{c.ice, c.display})
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65535))
	if err != nil || !tailremote.ValidOffer(string(data)) {
		w.WriteHeader(400)
		return
	}
	if !c.hub.Available() || !c.used.CompareAndSwap(false, true) {
		w.WriteHeader(409)
		return
	}
	c.offers <- string(data)
	select {
	case answer := <-c.answer:
		reply(w, map[string]string{"sdp": answer})
	case <-c.done:
		w.WriteHeader(502)
	case <-r.Context().Done():
	}
}
