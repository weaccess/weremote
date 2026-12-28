package gateway

import (
	"crypto/rand"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/pion/turn/v4"
)

// NewChannel creates an isolated set of credentials, sockets and a peer filter.
// The controller owns the common TCP listener. Neither IP nor connection order
// identifies a channel: multiple browsers can be behind the same NAT.
func NewChannel(uri string) (*Relay, ICE) {
	ice := ICE{uri, rand.Text(), rand.Text()}
	return &Relay{ice: ice}, ice
}

// NewVoicePair returns separate one-session TURN credentials. Neither client
// can reach the host, a desktop bridge, or another call's allocations.
func NewVoicePair(uri string) (*Relay, ICE, *Relay, ICE) {
	first, a := NewChannel(uri)
	second, b := NewChannel(uri)
	first.partner, second.partner = second, first
	return first, a, second, b
}

// Each stream has its own TURN authentication and allocation context. Pion
// reads a PacketConn serially. Pin the stream only after Pion has validated
// the Allocate request, before it asks for a local UDP socket.
type stream struct {
	*turn.STUNConn
	conn   net.Conn
	lookup func(string) *Relay
	owner  *Relay
	ready  chan struct{}
	once   sync.Once
}

func (s *stream) finishHandshake() { s.once.Do(func() { close(s.ready) }) }

func (s *stream) ReadFrom(buf []byte) (int, net.Addr, error) {
	n, addr, err := s.STUNConn.ReadFrom(buf)
	if err == nil && n >= len(buf) {
		err = errors.New("oversize TURN frame")
	}
	if err != nil {
		s.Close()
		return 0, nil, err
	}
	return n, addr, nil
}
func (s *stream) Close() error {
	s.finishHandshake()
	return s.STUNConn.Close()
}

func (s *stream) auth(user, domain string, _ net.Addr) ([]byte, bool) {
	if domain != realm {
		return nil, false
	}
	r := s.lookup(user)
	if r == nil || r.ice.Username != user || (s.owner != nil && r != s.owner) {
		return nil, false
	}
	return turn.GenerateAuthKey(user, realm, r.ice.Credential), true
}
func (s *stream) bind(user, domain string, _ net.Addr) bool {
	if domain != realm {
		return false
	}
	r := s.lookup(user)
	if r == nil || r.ice.Username != user {
		return false
	}
	if s.owner != nil {
		return r == s.owner
	}
	if !r.track(s) {
		return false
	}
	s.owner = r
	s.conn.SetDeadline(time.Time{})
	s.finishHandshake()
	return true
}
func (*stream) Validate() error { return nil }
func (*stream) AllocateConn(string, int) (net.Conn, net.Addr, error) {
	return nil, nil, errors.New("TCP peers disabled")
}
func (s *stream) AllocatePacketConn(network string, port int) (net.PacketConn, net.Addr, error) {
	if s.owner == nil {
		return nil, nil, errors.New("no authorized TURN allocation")
	}
	return s.owner.AllocatePacketConn(network, port)
}

// ServeStream takes ownership of an accepted connection and returns once
// authenticated or closed. The caller budgets outstanding handshakes.
// All subsequent traffic stays on this allocation and its channel's sockets.
func ServeStream(conn net.Conn, lookup func(string) *Relay) {
	s := &stream{STUNConn: turn.NewSTUNConn(conn), conn: conn, lookup: lookup, ready: make(chan struct{})}
	if err := conn.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		conn.Close()
		return
	}
	_, err := turn.NewServer(turn.ServerConfig{
		Realm: realm, AuthHandler: s.auth, QuotaHandler: s.bind,
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn: s, RelayAddressGenerator: s,
			PermissionHandler: func(_ net.Addr, ip net.IP) bool { return ip.String() == loopback },
		}},
	})
	if err != nil {
		s.Close()
		return
	}
	<-s.ready
}
