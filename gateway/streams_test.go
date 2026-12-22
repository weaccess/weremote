package gateway

import (
	"net"
	"testing"
	"time"

	"github.com/pion/turn/v4"
)

// Both clients use the same address and TCP listener. The TURN allocation
// must belong to the authenticated channel even when another one closes.
func TestConcurrentStreamAllocations(t *testing.T) {
	ln, err := net.Listen("tcp4", loopback+":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	a, first := NewChannel("turn:" + ln.Addr().String())
	b, second := NewChannel(first.URLs)
	defer a.Close()
	defer b.Close()
	directory := map[string]*Relay{first.Username: a, second.Username: b}
	allocate := func(credentials ICE) *net.UDPAddr {
		t.Helper()
		clientConn, err := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { clientConn.Close() })
		conn, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		done := make(chan struct{})
		go func() { defer close(done); ServeStream(conn, func(user string) *Relay { return directory[user] }) }()
		client, err := turn.NewClient(&turn.ClientConfig{
			TURNServerAddr: ln.Addr().String(), Conn: turn.NewSTUNConn(clientConn),
			Username: credentials.Username, Password: credentials.Credential, Realm: realm, RTO: 20 * time.Millisecond,
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		if err := client.Listen(); err != nil {
			t.Fatal(err)
		}
		relay, err := client.Allocate()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { relay.Close() })
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("handshake capacity not released")
		}
		return relay.LocalAddr().(*net.UDPAddr)
	}
	y := allocate(second)
	x := allocate(first)
	if !a.IsAllocation(x) || !b.IsAllocation(y) || a.IsAllocation(y) || b.IsAllocation(x) {
		t.Fatal("mixed channels")
	}
	a.Close()
	if a.IsAllocation(x) || !b.IsAllocation(y) {
		t.Fatal("allocation lifetime not tied to its own channel")
	}
}
