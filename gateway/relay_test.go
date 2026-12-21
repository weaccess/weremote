package gateway

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestOnlyOneLocalPeer(t *testing.T) {
	r, _, err := Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, port := range []int{0, 80, 65536} {
		if r.Bind(port) == nil {
			t.Fatal("invalid port accepted")
		}
	}
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}
	if r.allows(addr) {
		t.Fatal("port open before grant")
	}
	if err = r.Bind(9000); err != nil {
		t.Fatal(err)
	}
	if !r.allows(addr) || r.Bind(9001) == nil {
		t.Fatal("port binding not exclusive")
	}
	if r.allows(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: 9000}) {
		t.Fatal("other address authorized")
	}
	r.Close()
	if r.allows(addr) {
		t.Fatal("grant still active")
	}
}

func TestTrafficAndRevocation(t *testing.T) {
	r, ice, err := Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	tcp, err := net.DialTimeout("tcp", strings.TrimSuffix(strings.TrimPrefix(ice.URLs, "turn:"), "?transport=tcp"), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	udp, addr, err := r.AllocatePacketConn("udp4", 0)
	if err != nil {
		t.Fatal(err)
	}
	peer := func() net.PacketConn {
		p, err := net.ListenPacket("udp4", loopback+":0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.Close() })
		return p
	}
	a, b := peer(), peer()
	if err = r.Bind(a.LocalAddr().(*net.UDPAddr).Port); err != nil {
		t.Fatal(err)
	}
	if _, err = udp.WriteTo([]byte("reject"), b.LocalAddr()); err == nil {
		t.Fatal("foreign outbound port")
	}
	udp.SetDeadline(time.Now().Add(time.Second))
	if _, err = b.WriteTo([]byte("reject"), addr); err != nil {
		t.Fatal(err)
	}
	if _, err = a.WriteTo([]byte("ok"), addr); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, _, err := udp.ReadFrom(buf)
	if err != nil || string(buf[:n]) != "ok" {
		t.Fatalf("unexpected inbound packet (%v)", err)
	}
	r.Close()
	if _, err = udp.WriteTo([]byte("closed"), a.LocalAddr()); err == nil {
		t.Fatal("UDP connection still open")
	}
	tcp.SetReadDeadline(time.Now().Add(time.Second))
	if _, err = tcp.Read(buf); err == nil {
		t.Fatal("TCP still open")
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("TCP timed out instead of closing")
	}
}

func TestOnlyLiveAllocationCanReachBridge(t *testing.T) {
	r, _, err := Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	conn, addr, err := r.AllocatePacketConn("udp4", 0)
	if err != nil {
		t.Fatal(err)
	}
	source := addr.(*net.UDPAddr)
	if !r.IsAllocation(source) {
		t.Fatal("live allocation rejected")
	}
	if r.IsAllocation(&net.UDPAddr{IP: net.IPv4(127, 0, 0, 2), Port: source.Port}) ||
		r.IsAllocation(&net.UDPAddr{IP: source.IP, Port: 0}) {
		t.Fatal("unexpected source authorized")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if r.IsAllocation(source) {
		t.Fatal("expired allocation still authorized")
	}
}
