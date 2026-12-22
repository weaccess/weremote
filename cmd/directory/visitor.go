package main

import (
	"bytes"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

// The public operator has no directory principal. Neither an admin cookie nor
// a short code grants access to the viewer. Bind the independent HttpOnly
// cookie and per-tab ticket to the browser's TCP source for this one session.
const visitorCookie = "__Host-weremote-support"
const visitorRoot = "/assistance/support"

var visitorDigits = regexp.MustCompile("^[0-9]{8}$")
var consoles = template.Must(template.ParseFS(assets, "web/index.html", "web/technician.html", "web/viewer.html", "web/android-session.html"))

func renderConsole(w http.ResponseWriter, name string, data any) {
	var page bytes.Buffer
	if err := consoles.ExecuteTemplate(&page, name, data); err != nil {
		log.Printf("render console %s: %T", name, err)
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(page.Bytes())
}

func visitorHash(r *http.Request) []byte {
	cookie, err := r.Cookie(visitorCookie)
	if err != nil || !tokenRE.MatchString(cookie.Value) {
		return nil
	}
	return digest([]byte(cookie.Value))
}

func isVisitorRoute(r *http.Request) bool {
	switch r.URL.Path {
	case visitorRoot + "/phone", visitorRoot + "/state", visitorRoot + "/control":
		return true
	}
	return false
}

// Only the named viewer modules and the dedicated, method-specific API cross
// the console network boundary. Never route a public path to the general mux.
func visitorPath(r *http.Request) bool {
	if r.URL.RawPath != "" || r.URL.RawQuery != "" || r.URL.ForceQuery {
		return false
	}
	switch r.URL.Path {
	case visitorRoot:
		return r.Method == "POST"
	case visitorRoot + "/state":
		return r.Method == "GET" || r.Method == "DELETE"
	case visitorRoot + "/phone":
		return r.Method == "GET"
	case visitorRoot + "/control":
		return r.Method == "GET" || r.Method == "PUT"
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		return false
	}
	if r.URL.Path == "/assistance/technicien" {
		return true
	}
	name, ok := strings.CutPrefix(r.URL.Path, "/assistance/viewer/")
	if !ok {
		return false
	}
	switch name {
	case "technician.js", "technician.css", "style.css", "dm-sans.ttf", "android.js", "viewer.js", "tools.js", "language.js", "codec.js", "zoom.js", "clipboard-data.js", "input-sender.js", "display-switcher.js":
		return true
	}
	return false
}

func (s *sharedPort) currentControl() *control {
	if s.slot == nil {
		return nil
	}
	return s.slot.active.Load()
}

// Check again at the actual TURN handoff. A different session may have
// replaced the one seen at the start of the TLS handshake.
func (s *sharedPort) relayPermitted(addr net.Addr, c *control) bool {
	if c == nil || c.visitorIP == "" {
		return s.permits(addr)
	}
	remote, ok := addr.(*net.TCPAddr)
	ip, err := netip.ParseAddr(c.visitorIP)
	return ok && err == nil && s.guests && s.visitors && remote.AddrPort().Addr().Unmap() == ip.Unmap()
}

func (b *guestBook) join(code, platform string) (guest, string, bool) {
	if !visitorDigits.MatchString(code) || (platform != "windows" && platform != "android") {
		return guest{}, "", false
	}
	proof := guestProof(code)
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	b.prune(now)
	for _, g := range b.entries {
		if g.visitorIP == "" || g.phase != "offered" || !bytes.Equal(g.number, proof) {
			continue
		}
		secret := randomHex(32)
		g.number = nil
		g.grant = digest([]byte(secret))
		g.platform, g.phase = platform, "pending"
		g.until, g.lease = now.Add(2*time.Minute), now.Add(20*time.Second)
		return *g, secret, true
	}
	return guest{}, "", false
}

func (d directory) joinVisitor(w http.ResponseWriter, r *http.Request, platform string) {
	b := &d.pilot.guests
	ip := peerIP(r)
	if ip == "" || !b.limits.allow("visitor-join:"+ip, 6) || !b.limits.allow("visitor-joins", 60) {
		w.WriteHeader(429)
		return
	}
	g, token, ok := b.join(r.Header.Get("X-WeRemote-Code"), platform)
	if !ok {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("X-WeRemote-Grant", token)
	w.Header().Set("X-WeRemote-Request", g.id)
	if platform == "windows" {
		w.Header().Set("X-WeRemote-State", "pending")
	} else {
		w.Header().Set("X-WeRemote-State", "waiting")
	}
	w.WriteHeader(204)
}

func (d directory) visitor(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	if r.URL.Path == "/assistance/technicien" {
		if d.accounts.policy.SiteKey != "" {
			w.Header().Set("Content-Security-Policy", w.Header().Get("Content-Security-Policy")+"; script-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com")
		}
		renderConsole(w, "technician.html", d.accounts.policy.SiteKey)
		return
	}
	if asset, ok := strings.CutPrefix(r.URL.Path, "/assistance/viewer/"); ok {
		http.ServeFileFS(w, r, assets, "web/"+asset)
		return
	}
	if r.TLS == nil || (r.Header.Get("Sec-Fetch-Site") != "" && r.Header.Get("Sec-Fetch-Site") != "same-origin") {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == visitorRoot+"/phone" {
		d.androidOperator(w, r, "")
		return
	}
	ip := peerIP(r)
	if ip == "" || r.Header.Get("X-WeRemote") != "1" {
		w.WriteHeader(403)
		return
	}
	b := &d.pilot.guests
	if r.URL.Path == visitorRoot {
		if r.ContentLength != 0 || !b.limits.allow("visitor-start:"+ip, 4) || !b.limits.allow("visitor-starts", 40) {
			w.WriteHeader(429)
			return
		}
		if !d.accounts.acceptChallenge(r.Context(), r.Header.Get("X-WeRemote-Challenge"), "assistance") {
			w.WriteHeader(403)
			return
		}
		session := visitorHash(r)
		fresh := ""
		if session == nil {
			fresh = randomHex(32)
			session = digest([]byte(fresh))
		}
		g, code, ticket, err := b.create("", ip, session)
		if err != nil {
			w.WriteHeader(429)
			return
		}
		if fresh != "" {
			http.SetCookie(w, &http.Cookie{Name: visitorCookie, Value: fresh, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		}
		d.audit("", "visitor_code", ip)
		reply(w, map[string]string{"id": g.id, "ticket": ticket, "code": code})
		return
	}
	id := r.Header.Get("X-WeRemote-Request")
	action := "status"
	if r.Method == "DELETE" {
		action = "cancel"
	}
	g, ok := b.browser(r, id, r.Header.Get("X-WeRemote-Viewer"), action)
	if !ok {
		w.WriteHeader(404)
		return
	}
	if action == "cancel" {
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == visitorRoot+"/control" {
		if g.platform != "windows" || g.phase != "active" {
			w.WriteHeader(404)
			return
		}
		r.SetPathValue("request", id)
		d.view(w, r, "")
		return
	}
	reply(w, map[string]string{"state": g.phase, "platform": g.platform})
}
