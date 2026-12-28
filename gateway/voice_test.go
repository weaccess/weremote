package gateway

import (
	"net"
	"testing"
	"time"
)

func TestVoicePairIsolation(t *testing.T) {
	a, web, b, phone := NewVoicePair("turns:relay.test:443?transport=tcp")
	defer a.Close()
	defer b.Close()
	if web.Username == phone.Username || web.Credential == phone.Credential {
		t.Fatal("shared credentials")
	}
	other, _, third, _ := NewVoicePair(web.URLs)
	defer other.Close()
	defer third.Close()
	allocate := func(r *Relay) net.PacketConn {
		conn, _, err := r.AllocatePacketConn("udp4", 0)
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	x, y, z := allocate(a), allocate(b), allocate(other)
	for _, peer := range []net.Addr{x.LocalAddr(), z.LocalAddr(), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 443}} {
		if _, err := x.WriteTo([]byte("forbidden"), peer); err == nil {
			t.Fatal("not paired", peer)
		}
	}
	send := func(sender, receiver net.PacketConn) {
		t.Helper()
		if _, err := sender.WriteTo([]byte("hello"), receiver.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		receiver.SetReadDeadline(time.Now().Add(time.Second))
		var buf [8]byte
		n, addr, err := receiver.ReadFrom(buf[:])
		if err != nil || addr.String() != sender.LocalAddr().String() || string(buf[:n]) != "hello" {
			t.Fatal(addr, err)
		}
	}
	send(x, y)
	send(y, x)
	b.Close()
	if _, err := x.WriteTo([]byte("old"), y.LocalAddr()); err == nil {
		t.Fatal("stale allocation")
	}
}
