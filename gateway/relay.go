// Package gateway provides an ephemeral, local TURN relay per lab session.
package gateway

import (
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/pion/turn/v4"
)

const loopback = "127.0.0.1"
const realm = "lab.weremote.invalid"

type ICE struct {
	URLs       string `json:"urls"`
	Username   string `json:"username"`
	Credential string `json:"credential"`
}

type Relay struct {
	// Immutable after publication. Only the opposite side of this voice
	// session can supply the UDP ports for a paired TURN allocation.
	partner *Relay
	ice     ICE
	server  *turn.Server
	mu      sync.Mutex
	closed  bool
	port    int
	sockets []io.Closer
}

// Start uses an ephemeral loopback listener by default. In the Compose bridge,
// only the TCP listener is published. Both UDP endpoints stay on loopback.
func Start(publishedPort uint16) (*Relay, ICE, error) {
	listen := loopback + ":0"
	if publishedPort != 0 {
		listen = "0.0.0.0:3478"
	}
	ln, err := net.Listen("tcp4", listen)
	if err != nil {
		return nil, ICE{}, err
	}
	advertised := ln.Addr().String()
	if publishedPort != 0 {
		advertised = net.JoinHostPort(loopback, strconv.Itoa(int(publishedPort)))
	}
	return start(ln, "turn:"+advertised+"?transport=tcp")
}

// StartTLS receives already authenticated TLS transports from the shared
// listener. TURN credentials and local UDP restrictions remain per session.
func StartTLS(ln net.Listener, publicAddress string) (*Relay, ICE, error) {
	return start(ln, "turns:"+publicAddress+"?transport=tcp")
}

func start(ln net.Listener, uri string) (*Relay, ICE, error) {
	r := &Relay{}
	ice := ICE{uri, rand.Text(), rand.Text()}
	var err error
	r.server, err = turn.NewServer(turn.ServerConfig{
		Realm: realm,
		AuthHandler: func(user, domain string, _ net.Addr) ([]byte, bool) {
			if user != ice.Username || domain != realm {
				return nil, false
			}
			return turn.GenerateAuthKey(user, realm, ice.Credential), true
		},
		ListenerConfigs: []turn.ListenerConfig{{
			Listener: &listener{ln, r}, RelayAddressGenerator: r,
			PermissionHandler: func(_ net.Addr, ip net.IP) bool { return ip.String() == loopback },
		}},
	})
	if err != nil {
		ln.Close()
		return nil, ICE{}, err
	}
	return r, ice, nil
}

// Bind once, to the native answer's port. No peer can be selected by the viewer.
func (r *Relay) Bind(port int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if port < 1024 || port > 65535 || r.port != 0 || r.closed {
		return errors.New("invalid lab peer")
	}
	r.port = port
	return nil
}

func (r *Relay) allows(addr net.Addr) bool {
	peer, ok := addr.(*net.UDPAddr)
	if r.partner != nil {
		return ok && r.partner.IsAllocation(peer)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return ok && !r.closed && r.port != 0 && peer.Port == r.port && peer.IP.String() == loopback
}

// Closing the listener alone leaves existing TCP connections alive.
func (r *Relay) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	sockets := r.sockets
	r.mu.Unlock()
	if r.server != nil {
		r.server.Close()
	}
	for _, s := range sockets {
		s.Close()
	}
}

func (r *Relay) track(c io.Closer) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || len(r.sockets) >= 16 {
		c.Close()
		return false
	}
	r.sockets = append(r.sockets, c)
	return true
}

type listener struct {
	net.Listener
	relay *Relay
}

func (l *listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil && !l.relay.track(c) {
		return nil, net.ErrClosed
	}
	return c, err
}

func (*Relay) Validate() error { return nil }
func (*Relay) AllocateConn(string, int) (net.Conn, net.Addr, error) {
	return nil, nil, errors.New("TCP peers disabled")
}
func (r *Relay) AllocatePacketConn(_ string, requested int) (net.PacketConn, net.Addr, error) {
	if requested != 0 {
		return nil, nil, errors.New("port reservation disabled")
	}
	c, err := net.ListenPacket("udp4", loopback+":0")
	if err != nil {
		return nil, nil, err
	}
	socket := &filtered{PacketConn: c, relay: r}
	if !r.track(socket) {
		return nil, nil, net.ErrClosed
	}
	return socket, c.LocalAddr(), nil
}

// TURN permissions are IP-based. Filter the UDP port in both directions as well.
type filtered struct {
	net.PacketConn
	relay  *Relay
	closed atomic.Bool
}

// TURN may drop an allocation before the reservation ends. Revoke its
// source port before the kernel can reassign it to a new UDP socket.
func (f *filtered) Close() error {
	// Serialize release of a paired port with the last authorized send.
	if f.relay.partner != nil {
		f.relay.mu.Lock()
		defer f.relay.mu.Unlock()
	}
	if f.closed.Swap(true) {
		return nil
	}
	return f.PacketConn.Close()
}

func (f *filtered) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		n, addr, err := f.PacketConn.ReadFrom(p)
		if err != nil || f.relay.allows(addr) {
			return n, addr, err
		}
	}
}
func (f *filtered) WriteTo(p []byte, addr net.Addr) (int, error) {
	if target := f.relay.partner; target != nil {
		target.mu.Lock()
		defer target.mu.Unlock()
		if peer, ok := addr.(*net.UDPAddr); !ok || !target.owns(peer) {
			return 0, errors.New("unpaired voice allocation")
		}
		return f.PacketConn.WriteTo(p, addr)
	}
	if !f.relay.allows(addr) {
		return 0, errors.New("unauthorized peer")
	}
	return f.PacketConn.WriteTo(p, addr)
}

// IsAllocation checks the source of the first ICE check at the WSS bridge.
func (r *Relay) IsAllocation(from *net.UDPAddr) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.owns(from)
}

func (r *Relay) owns(from *net.UDPAddr) bool {
	if r.closed || from.IP.String() != loopback {
		return false
	}
	for _, s := range r.sockets {
		if c, ok := s.(*filtered); ok && !c.closed.Load() && c.LocalAddr().(*net.UDPAddr).Port == from.Port {
			return true
		}
	}
	return false
}
