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
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := sessionLimits{server: 15, tenant: 10, user: 2, public: public, origin: "https://console.test"}
	paid := func(tenant, id string) principal {
		token, e := license.Sign(private, license.Terms{Origin: cfg.origin, Tenant: tenant, Revision: 1, Sessions: 10, PerUser: 2, Expires: time.Now().Unix() + 3600})
		if e != nil {
			t.Fatal(e)
		}
		return principal{Tenant: tenant, ID: id, License: token, LicenseRevision: 1}
	}
	alpha := paid("alpha", "")
	other := paid("other", "other")
	const n = 96
	var slots [n]*reservation
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			p := alpha
			p.ID = strconv.Itoa(i % 8)
			slot, reason := s.reserve(cfg, p, strconv.Itoa(i), nil, false)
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
	p := paid("bravo", "one")
	if u := s.status(cfg, p); u.Used != 0 || u.Reason != "" {
		t.Fatal(u)
	}
	for i := range 2 {
		if _, reason := s.reserve(cfg, p, fmt.Sprintf("b%d", i), nil, false); reason != "" {
			t.Fatal(reason)
		}
		if _, reason := s.reserve(cfg, other, fmt.Sprintf("v%d", i), nil, false); reason != "" {
			t.Fatal(reason)
		}
	}
	if _, reason := s.reserve(cfg, p, "user", nil, false); reason != "quota_user" {
		t.Fatal(reason)
	}
	p.ID = "two"
	if _, reason := s.reserve(cfg, p, "two", nil, false); reason != "" {
		t.Fatal(reason)
	}
	if _, reason := s.reserve(cfg, p, "full", nil, false); reason != "quota_server" {
		t.Fatal(reason)
	}
	for _, slot := range slots {
		if slot != nil {
			s.release(slot)
			s.release(slot)
		}
	}
	if len(s.live) != 5 || s.status(cfg, p).Mine != 1 {
		t.Fatal("released another operator's session")
	}
	if _, reason := s.reserve(cfg, principal{}, "missing", nil, false); reason != "unavailable" {
		t.Fatal("empty principal admitted")
	}
}

func TestHandoverRetainsOneSeat(t *testing.T) {
	cfg := sessionLimits{server: 1, tenant: 1, user: 1}
	var s reservations
	p := principal{Tenant: "alpha", ID: "me"}
	session := []byte("browser")
	first, reason := s.reserve(cfg, p, "r", session, false)
	if reason != "" {
		t.Fatal(reason)
	}
	if _, why := s.reserve(cfg, p, "r", session, true); why == "" {
		t.Fatal("premature handover")
	}
	s.transfer(first)
	if _, why := s.reserve(cfg, p, "r", []byte("other"), true); why == "" {
		t.Fatal("incorrect browser")
	}
	if _, why := s.reserve(cfg, principal{ID: "me", Tenant: "other"}, "r", session, true); why == "" {
		t.Fatal("incorrect tenant")
	}
	if _, why := s.reserve(cfg, p, "other", session, false); why != "quota_server" {
		t.Fatal("seat lost in transition")
	}
	second, reason := s.reserve(cfg, p, "r", session, true)
	if reason != "" {
		t.Fatal(reason)
	}
	s.release(first)
	if u := s.status(cfg, p); u.Mine != 1 || u.Used != 1 {
		t.Fatal(u)
	}
	s.release(second)
	if u := s.status(cfg, p); u.Used != 0 || u.Reason != "" {
		t.Fatal(u)
	}
}

func TestLicensePolicy(t *testing.T) {
	for _, key := range []string{"DIRECTORY_MAX_SESSIONS", "DIRECTORY_MAX_ORG_SESSIONS", "DIRECTORY_MAX_USER_SESSIONS", "DIRECTORY_LICENSE_PUBLIC_KEY", "DIRECTORY_LICENSE_REQUIRED"} {
		t.Setenv(key, "")
	}
	const origin = "https://remote.test"
	cfg, err := loadLimits(origin)
	if err != nil || cfg.server != 50 || cfg.tenant != 10 || cfg.user != 3 {
		t.Fatal(cfg, err)
	}
	for k, v := range map[string]string{"DIRECTORY_MAX_SESSIONS": "0", "DIRECTORY_MAX_ORG_SESSIONS": "-1", "DIRECTORY_MAX_USER_SESSIONS": "10001", "DIRECTORY_LICENSE_PUBLIC_KEY": "bad", "DIRECTORY_LICENSE_REQUIRED": "true"} {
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
	free := cfg
	free.required = false
	if u := free.entitlement(p, now); u.Status != "default" || u.UserLimit != 1 || u.DeviceLimit != 10 {
		t.Fatal(u)
	}
	if u := cfg.entitlement(p, now); u.DeviceLimit != 10 || u.Status != "required" || u.Reason != "quota_license" || !u.CanImport {
		t.Fatal(u)
	}
	var s reservations
	if _, reason := s.reserve(cfg, p, "r", nil, false); reason != "quota_license" {
		t.Fatal("license not enforced")
	}
	p.LicenseRevision = 7
	p.License, err = license.Sign(private, license.Terms{Origin: origin, Tenant: p.Tenant, Revision: 7, Sessions: 12, PerUser: 2, Expires: now.Unix() + 3600})
	if err != nil {
		t.Fatal(err)
	}
	if u := cfg.entitlement(p, now); u.Status != "licensed" || u.UserLimit != 0 || u.DeviceLimit != 0 || u.Limit != 10 || u.PerUser != 2 {
		t.Fatal(u)
	}
	if _, reason := s.reserve(cfg, p, "r", nil, false); reason != "" {
		t.Fatal(reason)
	}
	cfg.required = false
	if u := cfg.entitlement(p, now.Add(time.Hour)); u.Status != "expired" || u.DeviceLimit != 10 || u.Limit != 0 || u.Reason != "quota_license" {
		t.Fatal(u)
	}
	p.LicenseRevision++
	if u := s.status(cfg, p); u.Status != "invalid" || u.DeviceLimit != 10 || u.Limit != 0 || u.Used != 1 {
		t.Fatal(u)
	}
	p.LicenseRevision--
	cfg.public = nil
	if u := s.status(cfg, p); u.Status != "invalid" || u.CanImport || u.Limit != 0 || u.Used != 1 {
		t.Fatal(u)
	}
}

func TestConcurrentRelayScope(t *testing.T) {
	origin, _ := url.Parse("https://remote.test")
	s, err := sharedConfig(origin, "directory.remote.test", "relay.remote.test", "", "192.0.2.1/32")
	if err != nil {
		t.Fatal(err)
	}
	r := &relayRegistry{}
	first := &control{id: "a"}
	managed := &control{id: "b"}
	for _, c := range []*control{first, managed} {
		c.relay, c.ice = gateway.NewChannel("turns:relay.remote.test:443")
		defer c.relay.Close()
		if !r.publish(c) || r.publish(c) {
			t.Fatal("duplicate id")
		}
	}
	inside := &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 1122}
	outside := &net.TCPAddr{IP: net.ParseIP("198.51.100.1"), Port: 1122}
	if !s.permits(inside) || s.permits(outside) {
		t.Fatal("authorized TLS peer rejected")
	}
	if r.lookup(first.ice.Username, outside, s) != nil || r.lookup(managed.ice.Username, outside, s) != nil || r.lookup("unknown", inside, s) != nil {
		t.Fatal("incorrect TURN source accepted")
	}
	if r.lookup(first.ice.Username, inside, s) != first.relay || r.lookup(managed.ice.Username, inside, s) != managed.relay {
		t.Fatal("wrong session")
	}
	r.remove(first)
	if s.permits(outside) || r.find(first.id) != nil || r.find(managed.id) != managed {
		t.Fatal("removal affected another channel")
	}
}

func TestSignedInventoryLimits(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := sessionLimits{server: 15, tenant: 10, user: 2, public: public, origin: "https://console.test"}
	now := time.Now()
	for _, devices := range []int{4, 10, 20} {
		p := principal{Tenant: "alpha", ID: "one", LicenseRevision: 3}
		p.License, err = license.Sign(private, license.Terms{Origin: cfg.origin, Tenant: p.Tenant, Revision: 3, Sessions: 5, PerUser: 1, Users: 2, Devices: devices, Expires: now.Unix() + 60})
		if err != nil {
			t.Fatal(err)
		}
		if u := cfg.entitlement(p, now); u.Status != "licensed" || u.UserLimit != 2 || u.DeviceLimit != devices || u.Limit != 5 || u.PerUser != 1 {
			t.Fatal(u)
		}
		if u := cfg.entitlement(p, now.Add(time.Minute)); u.Status != "expired" || u.UserLimit != 1 || u.DeviceLimit != min(devices, 10) || u.Limit != 0 {
			t.Fatal(u)
		}
	}
}
