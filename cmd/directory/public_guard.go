package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

// One bounded table for the public listener. Group IPv6 privacy addresses by /64.
// The TLS peer is authoritative even when a client supplies forwarding headers.
type publicGuard struct {
	mu        sync.Mutex
	peers     map[netip.Addr]*sourceBudget
	nextSweep time.Time
	webSlots  chan struct{}
	denied    atomic.Uint64
}

type sourceBudget struct {
	last                               time.Time
	tls, web, socket, recovery, agents *rate.Limiter
	strikes                            int
	retry, forget                      time.Time
	pending, active                    int
}

func newPublicGuard() *publicGuard {
	return &publicGuard{peers: make(map[netip.Addr]*sourceBudget), webSlots: make(chan struct{}, 64)}
}

func (g *publicGuard) source(ip netip.Addr, now time.Time) *sourceBudget {
	if !ip.IsValid() {
		return nil
	}
	ip = ip.Unmap()
	if ip.Is6() {
		ip = netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !now.Before(g.nextSweep) {
		for k, v := range g.peers {
			if v.active == 0 && now.Sub(v.last) >= 15*time.Minute {
				delete(g.peers, k)
			}
		}
		g.nextSweep = now.Add(time.Minute)
	}
	b := g.peers[ip]
	if b == nil {
		if len(g.peers) >= 8192 {
			return nil
		}
		b = &sourceBudget{
			tls: rate.NewLimiter(25, 200), web: rate.NewLimiter(20, 120),
			socket:   rate.NewLimiter(rate.Every(2*time.Second), 15),
			recovery: rate.NewLimiter(rate.Every(10*time.Second), 6),
			agents:   rate.NewLimiter(150, 600),
		}
		g.peers[ip] = b
	}
	b.last = now
	return b
}

func (g *publicGuard) handshake(ip netip.Addr) *sourceBudget {
	b := g.source(ip, time.Now())
	g.mu.Lock()
	defer g.mu.Unlock()
	if b == nil || b.pending >= 24 || b.active >= 512 || !b.tls.Allow() {
		g.denied.Add(1)
		return nil
	}
	b.pending++
	b.active++
	return b
}
func (g *publicGuard) negotiated(b *sourceBudget) {
	g.mu.Lock()
	b.pending--
	g.mu.Unlock()
}

type countedPeer struct {
	net.Conn
	guard  *publicGuard
	source *sourceBudget
	once   sync.Once
}

func (p *countedPeer) Close() error {
	p.once.Do(func() { p.guard.mu.Lock(); p.source.active--; p.guard.mu.Unlock() })
	return p.Conn.Close()
}

func (g *publicGuard) reject(w http.ResponseWriter, seconds int) {
	g.denied.Add(1)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	w.WriteHeader(http.StatusTooManyRequests)
}

func (g *publicGuard) protect(next http.Handler, agent bool) http.Handler {
	if g == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _ := netip.ParseAddr(peerIP(r))
		b := g.source(ip, time.Now())
		if b == nil {
			g.reject(w, 60)
			return
		}
		if agent {
			// Long polls from agents behind one NAT have a separate, larger budget.
			if !b.agents.Allow() {
				g.reject(w, 1)
				return
			}
		} else {
			if !b.web.Allow() {
				g.reject(w, 1)
				return
			}
			if len(r.Header.Values("Upgrade")) > 0 && !b.socket.Allow() {
				g.reject(w, 2)
				return
			}
			switch r.URL.Path {
			case "/api/auth/forgot", "/api/auth/reset", "/api/auth/request":
				if !b.recovery.Allow() {
					g.reject(w, 10)
					return
				}
			case "/api/auth/bootstrap", "/api/auth/migrate", "/api/auth/confirm", "/health":
				w.WriteHeader(http.StatusNotFound)
				return
			}
			select {
			case g.webSlots <- struct{}{}:
				defer func() { <-g.webSlots }()
			default:
				g.reject(w, 1)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Back off before bcrypt. No sleep in a worker and no global lockout for a
// victim account from an unrelated network. Keep the existing persistent caps.
func (g *publicGuard) passwordState(ip string, failed bool, now time.Time) (int, int) {
	addr, _ := netip.ParseAddr(ip)
	b := g.source(addr, now)
	if b == nil {
		return 0, 60
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !now.Before(b.forget) {
		b.strikes = 0
		b.retry = time.Time{}
	}
	if failed {
		b.strikes++
		b.forget = now.Add(15 * time.Minute)
		if b.strikes >= 3 {
			b.retry = now.Add(time.Second << min(6, b.strikes-3))
		}
	}
	if b.retry.After(now) {
		return b.strikes, int((b.retry.Sub(now) + time.Second - 1) / time.Second)
	}
	return b.strikes, 0
}

func (d directory) allowPublicPassword(w http.ResponseWriter, r *http.Request, proof string) bool {
	if d.shared == nil || d.shared.guard == nil {
		return true
	}
	g := d.shared.guard
	strikes, retry := g.passwordState(peerIP(r), false, time.Now())
	if retry > 0 {
		g.reject(w, retry)
		return false
	}
	if strikes >= 3 && d.accounts.policy.SiteKey != "" && !d.accounts.verifyChallenge(r.Context(), proof, "login") {
		g.denied.Add(1)
		w.Header().Set("X-WeRemote-Challenge", "login")
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	return true
}

// Limit both directions independently per TURN/TLS connection. Bound wait
// time even if a slow recipient stalls. TURN authentication is still mandatory.
type pacedRelay struct {
	net.Conn
	in, out *rate.Limiter
}

func paceRelay(conn net.Conn, mbps int) *pacedRelay {
	newLimit := func() *rate.Limiter { return rate.NewLimiter(rate.Limit(mbps*125000), 256*1024) }
	return &pacedRelay{conn, newLimit(), newLimit()}
}
func pace(l *rate.Limiter, n int) error {
	if l.AllowN(time.Now(), n) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := l.WaitN(ctx, n); err != nil {
		return errors.New("TURN rate exceeded")
	}
	return nil
}
func (c *pacedRelay) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 && pace(c.in, n) != nil {
		c.Close()
		return 0, errors.New("TURN read rate exceeded")
	}
	return n, err
}
func (c *pacedRelay) Write(p []byte) (int, error) {
	if err := pace(c.out, len(p)); err != nil {
		c.Close()
		return 0, err
	}
	return c.Conn.Write(p)
}
