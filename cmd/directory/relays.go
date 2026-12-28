package main

import (
	"net"
	"sync"

	"github.com/weaccess/weremote/gateway"
)

// Register only fully initialized channels. Requests and TURN usernames are
// independent random identifiers, not addresses or browser cookies.
type relayRegistry struct {
	mu       sync.RWMutex
	requests map[string]*control
	users    map[string]*gateway.Relay
}

func (r *relayRegistry) publish(c *control) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.requests == nil {
		r.requests = map[string]*control{}
	}
	if r.users == nil {
		r.users = map[string]*gateway.Relay{}
	}
	if r.requests[c.id] != nil || r.users[c.ice.Username] != nil {
		return false
	}
	r.requests[c.id] = c
	r.users[c.ice.Username] = c.relay
	return true
}

// Voice credentials are never registered as desktop control requests.
func (r *relayRegistry) voicePair(s *sharedPort) (gateway.ICE, gateway.ICE, func()) {
	uri := "turns:" + net.JoinHostPort(s.relay, s.port) + "?transport=tcp"
	first, a, second, b := gateway.NewVoicePair(uri)
	r.mu.Lock()
	if r.users == nil {
		r.users = make(map[string]*gateway.Relay)
	}
	r.users[a.Username], r.users[b.Username] = first, second
	r.mu.Unlock()
	return a, b, sync.OnceFunc(func() {
		r.mu.Lock()
		delete(r.users, a.Username)
		delete(r.users, b.Username)
		r.mu.Unlock()
		first.Close()
		second.Close()
	})
}

func (r *relayRegistry) remove(c *control) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.requests[c.id] == c {
		delete(r.requests, c.id)
		delete(r.users, c.ice.Username)
	}
}
func (r *relayRegistry) find(id string) *control {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.requests[id]
}

func (r *relayRegistry) lookup(user string, addr net.Addr, s *sharedPort) *gateway.Relay {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c := r.users[user]
	if c == nil || (s != nil && !s.permits(addr)) {
		return nil
	}
	return c
}

func (r *relayRegistry) serve(conn net.Conn, shared *sharedPort, pending chan struct{}) {
	r.mu.RLock()
	idle := len(r.users) == 0
	r.mu.RUnlock()
	if idle {
		conn.Close()
		return
	}
	select {
	case pending <- struct{}{}:
		go func() {
			defer func() { <-pending }()
			gateway.ServeStream(conn, func(user string) *gateway.Relay { return r.lookup(user, conn.RemoteAddr(), shared) })
		}()
	default:
		conn.Close()
	}
}

// Compose publishes this listener on 127.0.0.1 only, behind the SSH tunnel.
func (s *controlSlot) servePrivateTURN(ln net.Listener) error {
	defer ln.Close()
	pending := make(chan struct{}, 64)
	for {
		c, err := ln.Accept()
		if err != nil {
			return err
		}
		s.relays.serve(c, nil, pending)
	}
}
