package main

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/acme"
)

// The private pilot remains the default. Shared mode accepts only explicit
// DNS names and checks the TCP peer, never an address from forwarded headers.
type sharedPort struct {
	guestQR                        []byte
	web, relay, agent, alias, port string
	allowed                        []netip.Prefix
	guests, play, visitors         bool
	slot                           *controlSlot
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func sharedConfig(origin *url.URL, agent, relay, alias, allow string) (*sharedPort, error) {
	if origin.Scheme != "https" {
		return nil, errors.New("shared listener requires an HTTPS origin")
	}
	s := &sharedPort{web: origin.Hostname(), agent: agent, relay: relay, alias: alias, port: origin.Port()}
	if s.port == "" {
		s.port = "443"
	}
	if port, err := strconv.ParseUint(s.port, 10, 16); err != nil || port == 0 {
		return nil, errors.New("invalid public port")
	}
	seen := map[string]bool{}
	for _, host := range s.names() {
		if len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil || seen[host] {
			return nil, errors.New("shared listener needs distinct DNS names")
		}
		for _, label := range strings.Split(host, ".") {
			if !dnsLabel.MatchString(label) {
				return nil, errors.New("invalid shared DNS name")
			}
		}
		seen[host] = true
	}
	for _, raw := range strings.Split(allow, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
		if err != nil || prefix.Bits() == 0 || prefix != prefix.Masked() {
			return nil, errors.New("set DIRECTORY_ALLOWED_CIDRS to the administrator networks, e.g. 192.0.2.15/32")
		}
		s.allowed = append(s.allowed, prefix)
	}
	return s, nil
}

func (s *sharedPort) names() []string {
	names := []string{s.web, s.relay, s.agent}
	if s.alias != "" {
		names = append(names, s.alias)
	}
	return names
}

func (s *sharedPort) permits(addr net.Addr) bool {
	a, ok := addr.(*net.TCPAddr)
	if !ok {
		return false
	}
	ip := a.AddrPort().Addr().Unmap()
	for _, p := range s.allowed {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// Only the agent listener requests a Windows client certificate. TLS-ALPN-01
// is handled independently and never reaches the web or TURN handlers.
func (s *sharedPort) tlsConfig(base *tls.Config) *tls.Config {
	normal := base.Clone()
	normal.NextProtos = []string{"http/1.1"}
	normal.ClientAuth = tls.NoClientCert
	normal.SessionTicketsDisabled = true
	agent := normal.Clone()
	agent.ClientAuth = tls.RequestClientCert
	relay := normal.Clone()
	relay.NextProtos = nil
	challenge := normal.Clone()
	challenge.NextProtos = []string{acme.ALPNProto}
	outer := normal.Clone()
	outer.GetConfigForClient = func(h *tls.ClientHelloInfo) (*tls.Config, error) {
		name := strings.ToLower(h.ServerName)
		isAgent := name == s.agent || (s.alias != "" && name == s.alias)
		if !isAgent && name != s.web && name != s.relay {
			return nil, errors.New("unknown server name")
		}
		if len(h.SupportedProtos) == 1 && h.SupportedProtos[0] == acme.ALPNProto {
			return challenge, nil
		}
		if isAgent {
			return agent, nil
		}
		if name == s.relay {
			if !s.relayPermitted(h.Conn.RemoteAddr(), s.currentControl()) {
				return nil, errors.New("network not allowed")
			}
			return relay, nil
		}
		if !s.guests && !s.permits(h.Conn.RemoteAddr()) {
			return nil, errors.New("network not allowed")
		}
		return normal, nil
	}
	return outer
}

// Each HTTP request must agree with the TLS endpoint, even over keep-alive.
func (s *sharedPort) handler(web, agent http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			w.WriteHeader(421)
			return
		}
		host := strings.ToLower(r.TLS.ServerName)
		if host == "" || (r.Host != host && r.Host != net.JoinHostPort(host, s.port)) {
			w.WriteHeader(421)
			return
		}
		switch host {
		case s.web:
			// A public download must never make the administration router
			// accessible, even on a reused TLS connection or an encoded path.
			if s.guests && !guestWebPath(r) && !(s.visitors && visitorPath(r)) {
				remote, err := netip.ParseAddrPort(r.RemoteAddr)
				if err != nil || !s.permits(net.TCPAddrFromAddrPort(remote)) {
					w.WriteHeader(http.StatusForbidden)
					return
				}
			}
			web.ServeHTTP(w, r)
		case s.agent, s.alias:
			agent.ServeHTTP(w, r)
		default:
			w.WriteHeader(421)
		}
	})
}

// An unbuffered handoff ties the lifetime of an incoming connection to
// exactly one running server. The TURN listener exists only during a grant.
type handoff struct {
	addr  net.Addr
	ready chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func newHandoff(addr net.Addr) *handoff {
	return &handoff{addr: addr, ready: make(chan net.Conn), done: make(chan struct{})}
}
func (h *handoff) Addr() net.Addr { return h.addr }
func (h *handoff) Close() error   { h.once.Do(func() { close(h.done) }); return nil }
func (h *handoff) Accept() (net.Conn, error) {
	select {
	case c := <-h.ready:
		return c, nil
	case <-h.done:
		return nil, net.ErrClosed
	}
}
func (h *handoff) offer(c net.Conn) {
	select {
	case h.ready <- c:
		return
	case <-h.done:
	case <-time.After(time.Second):
	}
	c.Close()
}

func (s *sharedPort) serve(ln net.Listener, base *tls.Config, slot *controlSlot, web, agent http.Handler) error {
	defer ln.Close()
	cfg := s.tlsConfig(base)
	https := newHandoff(ln.Addr())
	defer https.Close()
	srv := server("", s.handler(web, agent))
	defer srv.Close()
	go func() { _ = srv.Serve(https); ln.Close() }()
	workers := make(chan struct{}, 64)
	for {
		raw, err := ln.Accept()
		if err != nil {
			return err
		}
		select {
		case workers <- struct{}{}:
		default:
			raw.Close()
			continue
		}
		go func() {
			defer func() { <-workers }()
			conn := tls.Server(raw, cfg)
			conn.SetDeadline(time.Now().Add(10 * time.Second))
			if err := conn.Handshake(); err != nil {
				raw.Close()
				return
			}
			state := conn.ConnectionState()
			if state.NegotiatedProtocol == acme.ALPNProto {
				conn.Close()
				return
			}
			conn.SetDeadline(time.Time{})
			if strings.EqualFold(state.ServerName, s.relay) {
				active := slot.active.Load()
				if active == nil || active.turn == nil || !s.relayPermitted(raw.RemoteAddr(), active) {
					conn.Close()
					return
				}
				active.turn.offer(conn)
				return
			}
			https.offer(conn)
		}()
	}
}
