package main

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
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
	web, relay, agent, alias, port string
	allowed                        []netip.Prefix
	guard                          *publicGuard
	relayMbps                      int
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
	switch os.Getenv("DIRECTORY_ACCESS_MODE") {
	case "public":
		if allow != "" {
			return nil, errors.New("public mode requires empty DIRECTORY_ALLOWED_CIDRS, retain the previous list for rollback")
		}
		s.guard = newPublicGuard()
		s.relayMbps = 20
		if raw := os.Getenv("DIRECTORY_RELAY_MBPS"); raw != "" {
			n, e := strconv.Atoi(raw)
			if e != nil || n < 1 || n > 1000 {
				return nil, errors.New("invalid DIRECTORY_RELAY_MBPS")
			}
			s.relayMbps = n
		}
		return s, nil
	case "", "restricted":
	default:
		return nil, errors.New("invalid DIRECTORY_ACCESS_MODE")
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

func (s *sharedPort) agentAuthority() string {
	if s.port == "443" {
		return s.agent
	}
	return net.JoinHostPort(s.agent, s.port)
}

// A private web console can still have a public agent listener. Without an
// configured DNS name, the server cannot safely issue a Windows invitation.
func privateAgentAuthority(host, port string) string {
	labels := strings.Split(host, ".")
	if len(host) > 253 || len(labels) < 2 || net.ParseIP(host) != nil {
		return ""
	}
	for _, label := range labels {
		if !dnsLabel.MatchString(label) {
			return ""
		}
	}
	if labels[len(labels)-1][0] < 'a' {
		return ""
	}
	if port == "" || port == "443" {
		return host
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
		return ""
	}
	return net.JoinHostPort(host, port)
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
	if s.guard != nil {
		return ip.IsValid()
	}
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
		if !s.permits(h.Conn.RemoteAddr()) {
			return nil, errors.New("network not allowed")
		}
		if name == s.relay {
			return relay, nil
		}
		return normal, nil
	}
	return outer
}

// Each HTTP request must agree with the TLS endpoint, even over keep-alive.
func (s *sharedPort) handler(web, agent http.Handler) http.Handler {
	web = s.guard.protect(web, false)
	agent = s.guard.protect(agent, true)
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
			web.ServeHTTP(w, r)
		case s.agent, s.alias:
			agent.ServeHTTP(w, r)
		default:
			w.WriteHeader(421)
		}
	})
}

// Hand HTTPS connections to the HTTP server after TLS and SNI validation.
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
	pendingTURN := make(chan struct{}, 64)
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
			if s.guard != nil {
				ip, ok := raw.RemoteAddr().(*net.TCPAddr)
				if !ok {
					raw.Close()
					return
				}
				budget := s.guard.handshake(ip.AddrPort().Addr())
				if budget == nil {
					raw.Close()
					return
				}
				defer s.guard.negotiated(budget)
				raw = &countedPeer{Conn: raw, guard: s.guard, source: budget}
			}
			conn := tls.Server(wireConn{raw}, cfg)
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
				var stream net.Conn = conn
				if s.guard != nil {
					stream = paceRelay(conn, s.relayMbps)
				}
				slot.relays.serve(stream, s, pendingTURN)
				return
			}
			https.offer(conn)
		}()
	}
}
