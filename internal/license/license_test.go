package license

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBoundLicense(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	terms := Terms{Tenant: "alpha", Origin: "https://console.test:4443", Revision: 2, Sessions: 7, PerUser: 2, Expires: now.Unix() + 60}
	token, err := Sign(private, terms)
	if err != nil {
		t.Fatal(err)
	}
	key, err := PublicKey(encoding.EncodeToString(public))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Verify(key, token, terms.Tenant, terms.Origin, now)
	if err != nil || got != terms {
		t.Fatal("valid token", got, err)
	}
	if _, err = Verify(key, token, terms.Tenant, terms.Origin, time.Unix(terms.Expires, 0)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expiry: %v", err)
	}
	for _, bad := range []struct {
		key                   ed25519.PublicKey
		token, tenant, origin string
	}{
		{public, token, "bravo", terms.Origin}, {public, token, terms.Tenant, "https://console.test"},
		{other, token, terms.Tenant, terms.Origin}, {nil, token, terms.Tenant, terms.Origin},
		{public, token[:15] + "x" + token[15:], terms.Tenant, terms.Origin},
		{public, token + "\n", terms.Tenant, terms.Origin}, {public, strings.Repeat("x", 4097), terms.Tenant, terms.Origin},
		{public, "wr1.bad", terms.Tenant, terms.Origin},
	} {
		if _, err = Verify(bad.key, bad.token, bad.tenant, bad.origin, now); !errors.Is(err, ErrInvalid) {
			t.Fatalf("unexpected error %v", err)
		}
	}
	for _, invalidate := range []func(*Terms){
		func(x *Terms) { x.Sessions = 0 }, func(x *Terms) { x.PerUser = x.Sessions + 1 }, func(x *Terms) { x.PerUser = 0 },
		func(x *Terms) { x.Revision = 0 }, func(x *Terms) { x.Sessions = MaxSessions + 1 },
		func(x *Terms) { x.Origin = "http://console.test" }, func(x *Terms) { x.Origin += "/" },
		func(x *Terms) { x.Tenant = "*" },
		func(x *Terms) { x.Users = -1 }, func(x *Terms) { x.Devices = -1 },
	} {
		bad := terms
		invalidate(&bad)
		if _, err = Sign(private, bad); err == nil {
			t.Fatalf("signed invalid terms %+v", bad)
		}
	}
}

func TestInventoryTerms(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, tc := range []struct {
		users, devices int
		prefix         string
	}{{0, 0, "wr1."}, {1, 0, "wr2."}, {0, 100, "wr2."}, {5, 100, "wr2."}, {MaxCount, MaxCount, "wr2."}} {
		terms := Terms{Tenant: "alpha", Origin: "https://console.test", Revision: 1, Sessions: 4, PerUser: 2, Expires: now.Unix() + 60, Users: tc.users, Devices: tc.devices}
		token, err := Sign(private, terms)
		if err != nil || !strings.HasPrefix(token, tc.prefix) {
			t.Fatalf("sign %+v: %v", tc, err)
		}
		got, err := Verify(public, token, terms.Tenant, terms.Origin, now)
		if err != nil || got != terms {
			t.Fatalf("verify %+v: %+v %v", tc, got, err)
		}
		other := "wr2."
		if tc.prefix == other {
			other = "wr1."
		}
		if _, err = Verify(public, other+strings.TrimPrefix(token, tc.prefix), terms.Tenant, terms.Origin, now); !errors.Is(err, ErrInvalid) {
			t.Fatal("accepted a changed license prefix")
		}
	}
}
