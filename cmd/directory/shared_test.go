package main

import (
	"crypto/tls"
	"net"
	"net/url"
	"testing"

	"golang.org/x/crypto/acme"
)

type testPeer struct {
	net.Conn
	ip string
}

func (p testPeer) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.ParseIP(p.ip)} }

func TestSharedTLS(t *testing.T) {
	origin, _ := url.Parse("https://remote.test")
	const agent = "directory.remote.test"
	const relay = "relay.remote.test"
	const allow = "192.0.2.14/32, 2001:db8::/48"
	for _, input := range []struct{ host, alias, acl string }{
		{"", "", allow}, {relay, "", allow}, {agent, "remote.test", allow}, {"127.0.0.1", "", allow},
		{agent, "", ""}, {agent, "", "0.0.0.0/0"}, {agent, "", "::/0"}, {agent, "", "192.0.2.14/24"},
	} {
		if _, err := sharedConfig(origin, input.host, relay, input.alias, input.acl); err == nil {
			t.Errorf("accepted %+v", input)
		}
	}
	s, err := sharedConfig(origin, agent, relay, "legacy.test", allow)
	if err != nil || s.port != "443" {
		t.Fatal(s, err)
	}
	cfg := s.tlsConfig(&tls.Config{MinVersion: tls.VersionTLS12})
	for _, c := range []struct {
		name, ip       string
		proto          []string
		ok, clientCert bool
	}{
		{"remote.test", "192.0.2.14", nil, true, false},
		{"remote.test", "192.0.2.15", nil, false, false},
		{relay, "2001:db8::1", nil, true, false},
		{relay, "192.0.2.15", nil, false, false},
		{agent, "192.0.2.15", nil, true, true},
		{"legacy.test", "192.0.2.15", nil, true, true},
		{"", "192.0.2.14", nil, false, false},
		{"unexpected.test", "192.0.2.14", []string{acme.ALPNProto}, false, false},
		{"remote.test", "192.0.2.15", []string{acme.ALPNProto}, true, false},
		{"remote.test", "192.0.2.15", []string{acme.ALPNProto, "http/1.1"}, false, false},
	} {
		got, err := cfg.GetConfigForClient(&tls.ClientHelloInfo{ServerName: c.name, SupportedProtos: c.proto, Conn: testPeer{ip: c.ip}})
		if (err == nil) != c.ok || (err == nil && ((got.ClientAuth == tls.RequestClientCert) != c.clientCert || !got.SessionTicketsDisabled)) {
			t.Errorf("unexpected TLS policy for %+v: %v", c, err)
		}
	}
}
