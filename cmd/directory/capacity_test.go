package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/weaccess/weremote/gateway"
	"github.com/weaccess/weremote/internal/license"
)

func TestReservationRace(t *testing.T) {
	var s reservations
	cfg := sessionLimits{server: 15, tenant: 10, user: 2, visitors: 2}
	const n = 96
	var slots [n]*reservation
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			p := principal{Tenant: "alpha", ID: strconv.Itoa(i % 8)}
			slot, reason := s.reserve(cfg, p, false, strconv.Itoa(i), nil, false)
			if slot == nil && reason != "quota_tenant" && reason != "quota_user" {
				t.Errorf("reason: %s", reason)
			}
			slots[i] = slot
		})
	}
	close(start)
	wg.Wait()
	users := map[string]int{}
	count := 0
	for _, slot := range slots {
		if slot != nil {
			count++
			users[slot.account]++
			if users[slot.account] > cfg.user {
				t.Fatal("user quota exceeded")
			}
		}
	}
	if count != cfg.tenant {
		t.Fatalf("reserved %d", count)
	}
	p := principal{Tenant: "bravo", ID: "one"}
	if u := s.status(cfg, p, false); u.Used != 0 || u.Reason != "" {
		t.Fatal(u)
	}
	for i := range 2 {
		if _, reason := s.reserve(cfg, p, false, fmt.Sprintf("b%d", i), nil, false); reason != "" {
			t.Fatal(reason)
		}
		if _, reason := s.reserve(cfg, principal{}, true, fmt.Sprintf("v%d", i), nil, false); reason != "" {
			t.Fatal(reason)
		}
	}
	if _, reason := s.reserve(cfg, p, false, "user", nil, false); reason != "quota_user" {
		t.Fatal(reason)
	}
	if _, reason := s.reserve(cfg, principal{}, true, "guest", nil, false); reason != "quota_guest" {
		t.Fatal(reason)
	}
	p.ID = "two"
	if _, reason := s.reserve(cfg, p, false, "two", nil, false); reason != "" {
		t.Fatal(reason)
	}
	if _, reason := s.reserve(cfg, p, false, "full", nil, false); reason != "quota_server" {
		t.Fatal(reason)
	}
	for _, slot := range slots {
		if slot != nil {
			s.release(slot)
			s.release(slot)
		}
	}
	if len(s.live) != 5 || s.status(cfg, p, false).Mine != 1 {
		t.Fatal("released another operator's session")
	}
	cfg.visitors = 0
	var empty reservations
	if _, reason := empty.reserve(cfg, principal{}, true, "guest", nil, false); reason != "quota_guest" {
		t.Fatal(reason)
	}
}

func TestHandoverRetainsOneSeat(t *testing.T) {
	cfg := sessionLimits{server: 1, tenant: 1, user: 1}
	var s reservations
	p := principal{Tenant: "alpha", ID: "me"}
	session := []byte("browser")
	first, reason := s.reserve(cfg, p, false, "r", session, false)
	if reason != "" {
		t.Fatal(reason)
	}
	if _, why := s.reserve(cfg, p, false, "r", session, true); why == "" {
		t.Fatal("premature handover")
	}
	s.transfer(first)
	if _, why := s.reserve(cfg, p, false, "r", []byte("other"), true); why == "" {
		t.Fatal("incorrect browser")
	}
	if _, why := s.reserve(cfg, principal{ID: "me", Tenant: "other"}, false, "r", session, true); why == "" {
		t.Fatal("incorrect tenant")
	}
	if _, why := s.reserve(cfg, p, false, "other", session, false); why != "quota_server" {
		t.Fatal("seat lost in transition")
	}
	second, reason := s.reserve(cfg, p, false, "r", session, true)
	if reason != "" {
		t.Fatal(reason)
	}
	s.release(first)
	if u := s.status(cfg, p, false); u.Mine != 1 || u.Used != 1 {
		t.Fatal(u)
	}
	s.release(second)
	if u := s.status(cfg, p, false); u.Used != 0 || u.Reason != "" {
		t.Fatal(u)
	}
}

func TestLicensePolicy(t *testing.T) {
	for _, key := range []string{"DIRECTORY_MAX_SESSIONS", "DIRECTORY_MAX_ORG_SESSIONS", "DIRECTORY_MAX_USER_SESSIONS", "DIRECTORY_MAX_GUEST_SESSIONS", "DIRECTORY_LICENSE_PUBLIC_KEY", "DIRECTORY_LICENSE_REQUIRED"} {
		t.Setenv(key, "")
	}
	const origin = "https://remote.test"
	cfg, err := loadLimits(origin)
	if err != nil || cfg.server != 50 || cfg.tenant != 10 || cfg.user != 3 || cfg.visitors != 5 {
		t.Fatal(cfg, err)
	}
	for k, v := range map[string]string{"DIRECTORY_MAX_SESSIONS": "0", "DIRECTORY_MAX_ORG_SESSIONS": "-1", "DIRECTORY_MAX_USER_SESSIONS": "10001", "DIRECTORY_MAX_GUEST_SESSIONS": "1.0", "DIRECTORY_LICENSE_PUBLIC_KEY": "bad", "DIRECTORY_LICENSE_REQUIRED": "true"} {
		t.Setenv(k, v)
		if _, err := loadLimits(origin); err == nil {
			t.Errorf("%s unexpectedly accepted", k)
		}
		t.Setenv(k, "")
	}
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DIRECTORY_LICENSE_PUBLIC_KEY", base64.RawURLEncoding.EncodeToString(public))
	t.Setenv("DIRECTORY_LICENSE_REQUIRED", "true")
	cfg, err = loadLimits(origin)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p := principal{ID: "me", Role: "admin", Tenant: "alpha"}
	if u := cfg.entitlement(p, now); u.Status != "required" || u.Reason != "quota_license" || !u.CanImport {
		t.Fatal(u)
	}
	var s reservations
	if _, reason := s.reserve(cfg, p, false, "r", nil, false); reason != "quota_license" {
		t.Fatal("license not enforced")
	}
	if _, reason := s.reserve(cfg, principal{}, true, "visitor", nil, false); reason != "" {
		t.Fatal(reason)
	}
	p.LicenseRevision = 7
	p.License, err = license.Sign(private, license.Terms{Origin: origin, Tenant: p.Tenant, Revision: 7, Sessions: 12, PerUser: 2, Expires: now.Unix() + 3600})
	if err != nil {
		t.Fatal(err)
	}
	if u := cfg.entitlement(p, now); u.Status != "licensed" || u.Limit != 10 || u.PerUser != 2 {
		t.Fatal(u)
	}
	if _, reason := s.reserve(cfg, p, false, "r", nil, false); reason != "" {
		t.Fatal(reason)
	}
	cfg.required = false
	if u := cfg.entitlement(p, now.Add(time.Hour)); u.Status != "expired" || u.Limit != 0 || u.Reason != "quota_license" {
		t.Fatal(u)
	}
	p.LicenseRevision++
	if u := s.status(cfg, p, false); u.Status != "invalid" || u.Limit != 0 || u.Used != 1 {
		t.Fatal(u)
	}
	p.LicenseRevision--
	cfg.public = nil
	if u := s.status(cfg, p, false); u.Status != "invalid" || u.CanImport || u.Limit != 0 || u.Used != 1 {
		t.Fatal(u)
	}
}

func TestConcurrentRelayScope(t *testing.T) {
	origin, _ := url.Parse("https://remote.test")
	s, err := sharedConfig(origin, "directory.remote.test", "relay.remote.test", "", "192.0.2.1/32")
	if err != nil {
		t.Fatal(err)
	}
	s.guests, s.visitors, s.slot = true, true, &controlSlot{}
	r := &s.slot.relays
	guest := &control{id: "a", visitorIP: "198.51.100.1"}
	managed := &control{id: "b"}
	for _, c := range []*control{guest, managed} {
		c.relay, c.ice = gateway.NewChannel("turns:relay.remote.test:443")
		defer c.relay.Close()
		if !r.publish(c) || r.publish(c) {
			t.Fatal("duplicate id")
		}
	}
	inside := &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1122}
	outside := &net.TCPAddr{IP: net.ParseIP(guest.visitorIP), Port: 1122}
	if !s.mayRelay(inside) || !s.mayRelay(outside) {
		t.Fatal("authorized TLS peer rejected")
	}
	if r.lookup(guest.ice.Username, inside, s) != nil || r.lookup(managed.ice.Username, outside, s) != nil || r.lookup("unknown", inside, s) != nil {
		t.Fatal("incorrect TURN source accepted")
	}
	if r.lookup(guest.ice.Username, outside, s) != guest.relay || r.lookup(managed.ice.Username, inside, s) != managed.relay {
		t.Fatal("wrong session")
	}
	r.remove(guest)
	if s.mayRelay(outside) || r.find(guest.id) != nil || r.find(managed.id) != managed {
		t.Fatal("removal affected another channel")
	}
}
