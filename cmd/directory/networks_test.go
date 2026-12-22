package main

import (
	"net/netip"
	"reflect"
	"testing"
)

func TestNetworkRules(t *testing.T) {
	rules := []string{"203.0.113.1", "192.0.2.0/25", "198.51.100.10 - 198.51.100.50", "2001:db8:20::/48", "2001:db8:40::1-2001:db8:40::ff", "::1"}
	for _, ip := range []string{"203.0.113.1", "::ffff:203.0.113.1", "192.0.2.0", "192.0.2.127", "198.51.100.10", "198.51.100.50", "2001:db8:20::1", "2001:db8:40::10", "::1"} {
		if !networkAllows(rules, ip) {
			t.Error("wrongly denied", ip)
		}
	}
	for _, ip := range []string{"", "bad", "203.0.113.0", "192.0.2.128", "198.51.100.9", "198.51.100.51", "2001:db8:21::", "2001:db8:40::100", "::1%lo"} {
		if networkAllows(rules, ip) {
			t.Error("allowed", ip)
		}
	}
	for _, entry := range []string{"", "0.0.0.0/0", "::/0", "10.0.0.1/8", "10.0.0.0/33", "127.0.0.1:8080", "host.invalid", "::ffff:127.0.0.1", "::ffff:0:0/96", "::1%lo", "192.0.2.2-192.0.2.1", "0.0.0.0-255.255.255.255", "::-ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff", "10.0.0.1-::1", "192.0.2.3-", "123.012.4.3", "*"} {
		if networkAllows([]string{"127.0.0.1", entry}, "127.0.0.1") {
			t.Errorf("accepted invalid rule %q", entry)
		}
	}
	if !networkAllows(nil, "198.51.100.200") {
		t.Error("default should preserve existing access")
	}
}

func TestNetworkChange(t *testing.T) {
	enabled, disabled, version := true, false, int64(0)
	ip := netip.MustParseAddr("203.0.113.1")
	change := networkChange{&enabled, []string{" 203.0.113.1 ", "203.0.113.1", "2001:0db8::1 - 2001:db8::2"}, &version}
	entries, ok := change.normalize(ip)
	if !ok || !reflect.DeepEqual(entries, []string{"2001:db8::1-2001:db8::2", "203.0.113.1"}) {
		t.Fatal(entries)
	}
	for _, bad := range []networkChange{{}, {&disabled, nil, &version}, {&enabled, []string{}, &version}, {&disabled, []string{"192.0.2.1"}, &version}, {&enabled, []string{"127.0.0.1"}, nil}, {&enabled, make([]string, 65), &version}} {
		if _, ok := bad.normalize(ip); ok {
			t.Errorf("unexpected update %#v", bad)
		}
	}
	if entries, ok := (networkChange{&disabled, []string{}, &version}).normalize(ip); !ok || entries == nil || len(entries) != 0 {
		t.Fatal("explicit deactivation")
	}
}
