package main

import (
	"encoding/base64"
	"github.com/coder/websocket"
	"net"
	"strings"
	"testing"
)

func TestVoiceExchange(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(make([]byte, 150))
	offer := androidMessage{false, websocket.MessageText, []byte("voice.offer." + payload)}
	answer := androidMessage{true, websocket.MessageText, []byte("voice.answer." + payload)}
	var v voiceExchange
	for _, bad := range []androidMessage{
		answer, {true, websocket.MessageText, offer.data}, {false, websocket.MessageBinary, offer.data},
		{false, websocket.MessageText, []byte("voice.offer." + strings.Repeat("x", maxVoiceSignal))},
		{false, websocket.MessageText, []byte("voice.offer." + strings.Repeat("!", 100))},
	} {
		if v.accept(bad) {
			t.Fatalf("invalid signal %v", bad.kind)
		}
	}
	if !v.accept(offer) || v.accept(offer) || !v.accept(answer) || v.accept(answer) {
		t.Fatal("invalid voice negotiation")
	}
}

func TestVoiceCredentials(t *testing.T) {
	var r relayRegistry
	s := &sharedPort{relay: "relay.remote.test", port: "443", guard: newPublicGuard()}
	addr := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1)}
	a, b, stop := r.voicePair(s)
	c, _, done := r.voicePair(s)
	defer done()
	if a.URLs != "turns:relay.remote.test:443?transport=tcp" || a.URLs != b.URLs ||
		r.lookup(a.Username, addr, s) == nil || r.lookup(b.Username, addr, s) == nil || len(r.requests) != 0 {
		t.Fatal("incorrect TURN configuration")
	}
	stop()
	stop()
	if r.lookup(a.Username, addr, s) != nil || r.lookup(b.Username, addr, s) != nil || r.lookup(c.Username, addr, s) == nil {
		t.Fatal("wrong session ended")
	}
}
