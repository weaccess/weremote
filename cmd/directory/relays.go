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
	users    map[string]*control
}

func (r *relayRegistry) publish(c *control) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.requests == nil {
		r.requests = map[string]*control{}
		r.users = map[string]*control{}
	}
	if r.requests[c.id] != nil || r.users[c.ice.Username] != nil {
		return false
	}
	r.requests[c.id] = c
	r.users[c.ice.Username] = c
	return true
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

// TLS cannot identify the session yet. Keep the existing source filter,
// then enforce the exact session's policy again at authenticated allocation.
func (s *sharedPort) mayRelay(addr net.Addr) bool {
	if s.slot == nil {
		return s.permits(addr)
	}
	registry := &s.slot.relays
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	if len(registry.users) == 0 {
		return s.permits(addr)
	}
	for _, c := range registry.users {
		if s.relayPermitted(addr, c) {
			return true
		}
	}
	return false
}

func (r *relayRegistry) lookup(user string, addr net.Addr, s *sharedPort) *gateway.Relay {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c := r.users[user]
	if c == nil || (s != nil && !s.relayPermitted(addr, c)) {
		return nil
	}
	return c.relay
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
