package api

import (
	"crypto/rand"
	"errors"
	"sync"
	"time"

	"github.com/weaccess/weremote/agent"
	"github.com/weaccess/weremote/gateway"
)

type principal struct{ tenant, user string }
type target struct{ tenant, device string }

var (
	errBusy      = errors.New("poste réservé")
	errMissing   = errors.New("session introuvable")
	errDuplicate = errors.New("offre déjà traitée")
)

type endpoint interface {
	Answer(string) (string, int, error)
	Close()
	Done() <-chan struct{}
}
type reservation struct {
	ID      string      `json:"id"`
	ICE     gateway.ICE `json:"ice"`
	Expires time.Time   `json:"expires"`
}
type session struct {
	mu              sync.Mutex
	grant           reservation
	owner           principal
	relay           *gateway.Relay
	endpoint        endpoint
	timer           *time.Timer
	started, closed bool
}

type sessions struct {
	mu       sync.Mutex
	active   map[target]*session
	dir      string
	lifetime time.Duration
	stopped  bool
	turnPort uint16
	hub      *agent.Hub
}

func newSessions(dir string, ttl time.Duration) *sessions {
	return &sessions{active: make(map[target]*session), dir: dir, lifetime: ttl}
}

func (m *sessions) reserve(who principal, key target) (reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped || who.tenant == "" || who.user == "" || who.tenant != key.tenant {
		return reservation{}, errMissing
	}
	if m.active[key] != nil {
		return reservation{}, errBusy
	}
	r, ice, err := gateway.Start(m.turnPort)
	if err != nil {
		return reservation{}, err
	}
	s := &session{
		owner:    who,
		grant:    reservation{rand.Text(), ice, time.Now().Add(m.lifetime)},
		relay:    r,
		endpoint: &agent.Lab{Dir: m.dir},
	}
	if m.hub != nil {
		s.endpoint = &agent.Remote{Hub: m.hub, IsAllocation: r.IsAllocation}
	}
	m.active[key] = s
	// Publish the timer before an expiry callback can observe the session.
	s.mu.Lock()
	s.timer = time.AfterFunc(time.Until(s.grant.Expires), func() { m.end(key, s) })
	s.mu.Unlock()
	return s.grant, nil
}
func (m *sessions) lookup(who principal, key target, id string) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.active[key]
	if m.stopped || s == nil || s.owner != who || s.grant.ID != id || !time.Now().Before(s.grant.Expires) {
		return nil
	}
	return s
}

func (m *sessions) offer(key target, s *session, offer string) (string, error) {
	s.mu.Lock()
	if s.closed || !time.Now().Before(s.grant.Expires) {
		s.mu.Unlock()
		return "", errMissing
	}
	if s.started {
		s.mu.Unlock()
		return "", errDuplicate
	}
	s.started = true
	answer, port, err := s.endpoint.Answer(offer)
	if err == nil {
		err = s.relay.Bind(port)
	}
	if err == nil && !time.Now().Before(s.grant.Expires) {
		err = errMissing
	}
	s.mu.Unlock()
	if err != nil {
		m.end(key, s)
		return "", err
	}
	go func() { <-s.endpoint.Done(); m.end(key, s) }()
	return answer, nil
}

// A stale timer or a late disconnect must never release the next reservation.
func (m *sessions) end(key target, s *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.timer.Stop()
	s.relay.Close()
	s.endpoint.Close()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active[key] == s {
		delete(m.active, key)
	}
}

func (m *sessions) shutdown() {
	m.mu.Lock()
	m.stopped = true
	pending := make(map[target]*session)
	for k, s := range m.active {
		pending[k] = s
	}
	m.mu.Unlock()
	for k, s := range pending {
		m.end(k, s)
	}
}
