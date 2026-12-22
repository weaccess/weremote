package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type androidPeer struct {
	conn      *websocket.Conn
	publicKey string
}

func validAndroidPublicKey(encoded string) bool {
	if len(encoded) != 124 {
		return false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	return err == nil && validPhoneKey(raw)
}

// The short code locates an invitation. The endpoints exchange ephemeral
// public keys independently of the code used to find it. An invitation
// belongs to one open administrator socket and can be claimed exactly once.
type androidInvite struct {
	call      *phoneCall
	admin     string
	expires   time.Time
	publicKey string
	joined    chan androidPeer
	done      <-chan struct{}
}

func (s *controlSlot) invite(proof string, i *androidInvite) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invites == nil {
		s.invites = make(map[string]*androidInvite)
	}
	if len(s.invites) >= 32 || s.invites[proof] != nil {
		return false
	}
	for _, other := range s.invites {
		if other.admin == i.admin {
			return false
		}
	}
	s.invites[proof] = i
	return true
}

func (s *controlSlot) removeInvite(proof string, expected *androidInvite) *androidInvite {
	return s.takeInvite(proof, expected, nil, false)
}

func (s *controlSlot) takeInvite(proof string, expected *androidInvite, fp []byte, pairing bool) *androidInvite {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.invites[proof]
	if i == nil || (expected != nil && i != expected) {
		return nil
	}
	if expected == nil && ((i.publicKey != "") != pairing || (i.call != nil && !bytes.Equal(i.call.fingerprint, fp))) {
		return nil
	}
	delete(s.invites, proof)
	if !time.Now().Before(i.expires) {
		return nil
	}
	return i
}

func (d directory) androidJoin(w http.ResponseWriter, r *http.Request) {
	proof, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !tokenRE.MatchString(proof) || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		w.WriteHeader(403)
		return
	}
	limits := d.accounts
	guestJoin := r.URL.Path == "/v1/guest/android/assist"
	if guestJoin {
		limits = &d.pilot.guests.limits
	}
	if !limits.allow("android-ip:"+peerIP(r), 20) {
		w.WriteHeader(429)
		return
	}
	key := r.Header.Get("X-WeRemote-Key")
	if key != "" {
		if !limits.allow("android-pair", 120) {
			w.WriteHeader(429)
			return
		}
		if !validAndroidPublicKey(key) {
			w.WriteHeader(403)
			return
		}
	}
	if guestJoin {
		if key == "" || r.Header.Get("X-WeRemote-Guest") != "1" {
			w.WriteHeader(403)
			return
		}
		g, ok := d.pilot.guests.client(r.Header.Get("X-WeRemote-Request"), proof, "android")
		if !ok {
			w.WriteHeader(403)
			return
		}
		defer d.pilot.guests.drop(g.id)
		proof = g.key()
	}
	i := d.pilot.takeInvite(proof, nil, phoneFingerprint(r), key != "")
	if i == nil {
		w.WriteHeader(403)
		return
	}
	phone, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer phone.CloseNow()
	phone.SetReadLimit(520023)
	select {
	case i.joined <- androidPeer{conn: phone, publicKey: key}:
		<-i.done
	case <-i.done:
	case <-time.After(5 * time.Second):
	}
}

type androidMessage struct {
	phone bool
	kind  websocket.MessageType
	data  []byte
}

// No buffering or dropping individual ciphertexts. A missing message would
// desynchronise the authenticated counters, so end the entire pair on error.
func androidRead(ctx context.Context, cancel context.CancelFunc, ws *websocket.Conn, phone bool, messages chan<- androidMessage) {
	defer cancel()
	until := time.Now().Add(time.Second)
	count, size := 0, 0
	limit := 30 // decoder feedback and pointer gestures
	if phone {
		limit = 100 // includes brief encoder/network bursts
	}
	for {
		kind, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		if time.Now().After(until) {
			count, size = 0, 0
			until = time.Now().Add(time.Second)
		}
		count++
		size += len(data)
		if count > limit || size > 2_000_000 {
			return
		}
		select {
		case messages <- androidMessage{phone, kind, data}:
		case <-ctx.Done():
			return
		}
	}
}

func androidWrite(ctx context.Context, ws *websocket.Conn, kind websocket.MessageType, data []byte) bool {
	deadline, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	return ws.Write(deadline, kind, data) == nil
}

func (d directory) androidOperator(w http.ResponseWriter, r *http.Request, _ string) {
	if d.shared == nil || r.Method != "GET" || r.TLS == nil || r.URL.RawQuery != "" || r.Header.Get("Origin") != d.accounts.origin.String() {
		w.WriteHeader(403)
		return
	}
	p := current(r)
	visitor := isVisitorRoute(r)
	if visitor {
		if !d.shared.visitors || len(visitorHash(r)) != 32 || !d.pilot.guests.limits.allow("visitor-phone:"+peerIP(r), 8) {
			w.WriteHeader(403)
			return
		}
	} else if !d.accounts.allow("android:"+p.ID, 6) {
		w.WriteHeader(429)
		return
	}
	browser, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer browser.CloseNow()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	browser.SetReadLimit(512)
	deadline, stop := context.WithTimeout(ctx, 5*time.Second)
	kind, data, err := browser.Read(deadline)
	stop()
	if err != nil || kind != websocket.MessageText || len(data) < 65 || (data[0] != '4' && data[0] != '5') || !tokenRE.Match(data[1:65]) {
		return
	}
	hevc := data[0] == '5'
	proof := string(data[1:65])
	id := randomHex(16)
	var peerKey string
	state := func(name string) bool {
		m := map[string]string{"state": name, "id": id}
		if name == "connected" && peerKey != "" {
			m["peer"] = peerKey
		}
		msg, _ := json.Marshal(m)
		return androidWrite(ctx, browser, websocket.MessageText, msg)
	}
	token := sessionHash(r)
	if reason := d.pilot.seats.status(d.limits, p, visitor).Reason; reason != "" {
		state(reason)
		return
	}
	i := &androidInvite{admin: p.ID, expires: time.Now().Add(5 * time.Minute), joined: make(chan androidPeer), done: ctx.Done()}
	var guestID, ticket string
	if visitor || r.URL.Path == "/android/guest" {
		if len(data) != 98+124 || data[65] != '?' {
			return
		}
		guestID, ticket = string(data[66:98]), proof
		i.publicKey = string(data[98:])
		g, ok := d.pilot.guests.browser(r, guestID, ticket, "status")
		if !ok || g.phase != "pending" || g.platform != "android" || !validAndroidPublicKey(i.publicKey) {
			return
		}
		if visitor {
			i.admin = "visitor:" + guestID
		}
		i.expires = g.until
		proof = g.key()
	} else if len(data) > 65 && data[65] == '!' {
		i.publicKey = string(data[66:])
		if !validAndroidPublicKey(i.publicKey) {
			return
		}
	} else if len(data) > 65 {
		if data[65] != '.' {
			return
		}
		i.call = d.startPhone(ctx, p, token, id, string(data[66:]))
		if i.call == nil {
			state("unavailable")
			return
		}
		defer i.call.end(d)
		i.expires = time.Now().Add(45 * time.Second)
	}
	if !d.pilot.invite(proof, i) {
		state("busy")
		return
	}
	defer d.pilot.removeInvite(proof, i)
	if guestID != "" {
		if _, ok := d.pilot.guests.browser(r, guestID, ticket, "arm"); !ok {
			return
		}
		defer d.pilot.guests.drop(guestID)
	} else {
		d.audit(p.ID, "android_invite", peerIP(r))
	}
	if !state("waiting") {
		return
	}
	valid := func() bool {
		check, end := context.WithTimeout(ctx, 3*time.Second)
		defer end()
		var ok bool
		if visitor {
			return d.pilot.guests.live(guestID)
		}
		if guestID != "" {
			return d.pilot.guests.live(guestID) && d.db.QueryRowContext(check, `SELECT EXISTS(SELECT 1`+validSession+` AND a.id=$2)`, token, p.ID).Scan(&ok) == nil && ok
		}
		if i.call != nil && !i.call.valid(check, d) {
			return false
		}
		return d.db.QueryRowContext(check, `SELECT EXISTS(SELECT 1`+validSession+` AND a.id=$2 AND a.tenant=$3 AND a.role<>'technician')`, token, p.ID, p.Tenant).Scan(&ok) == nil && ok
	}
	messages := make(chan androidMessage)
	go androidRead(ctx, cancel, browser, false, messages)
	go func() {
		defer cancel()
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !valid() {
					return
				}
				ping, end := context.WithTimeout(ctx, 5*time.Second)
				err := browser.Ping(ping)
				end()
				if err != nil {
					return
				}
			}
		}
	}()
	var phone *websocket.Conn
	var mode string
	timer := time.NewTimer(time.Until(i.expires))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			state("expired")
			return
		case incoming := <-i.joined:
			phone, peerKey = incoming.conn, incoming.publicKey
			if !valid() {
				return
			}
			if i.call != nil && !i.call.transition(ctx, d, p.Login, false) {
				return
			}
			details := map[string]any{"id": id, "operator": p.Login, "guide": true, "hevc": hevc}
			if guestID != "" {
				details["guest"] = true
				if visitor {
					details["anonymous"] = true
					delete(details, "operator")
				}
			} else {
				details["organization"] = p.Tenant
			}
			if i.publicKey != "" {
				details["peer"] = i.publicKey
			}
			identity, _ := json.Marshal(details)
			if !androidWrite(ctx, phone, websocket.MessageText, identity) || !state("connected") {
				return
			}
			timer.Reset(2 * time.Minute)
			go androidRead(ctx, cancel, phone, true, messages)
		case m := <-messages:
			switch {
			case m.phone && mode == "":
				mode = string(m.data)
				if m.kind != websocket.MessageText || (mode != "view" && mode != "touch" && mode != "guide") || !valid() {
					return
				}
				seat, reason := d.admit(ctx, id, token, visitor, false)
				if reason != "" {
					state(reason)
					return
				}
				defer d.pilot.seats.release(seat)
				if i.call != nil && !i.call.transition(ctx, d, p.Login, true) {
					return
				}
				d.audit(p.ID, "android_"+mode, peerIP(r))
				defer d.audit(p.ID, "android_end", peerIP(r))
				defer cancel() // Disconnect both peers before recording the end of the session.
				timer.Reset(20 * time.Minute)
				if !state(mode) {
					return
				}
			case m.phone:
				if m.kind != websocket.MessageBinary || len(m.data) < 27 || !androidWrite(ctx, browser, m.kind, m.data) {
					return
				}
			default:
				// Feedback, visual pointers and gestures have disjoint sizes and keys.
				if !androidClientMessage(mode, m.kind, len(m.data)) || !androidWrite(ctx, phone, m.kind, m.data) {
					return
				}
			}
		}
	}
}

func androidClientMessage(mode string, kind websocket.MessageType, size int) bool {
	if kind != websocket.MessageBinary {
		return false
	}
	return (size == 25 && (mode == "view" || mode == "touch" || mode == "guide")) ||
		(size == 28 && mode == "guide") || (size == 40 && mode == "touch")
}
