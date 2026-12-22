package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestBackupAndPasswordValidation(t *testing.T) {
	const code = "ABCDE-FGHIJ-KLMNO-PQRST-UVWXYZ"
	if !bytes.Equal(backupDigest("first", code), backupDigest("first", " abcdefghijklmnopqrstuvwxyz ")) ||
		bytes.Equal(backupDigest("first", code), backupDigest("other", code)) {
		t.Fatal("incorrect account binding or normalization")
	}
	if !validPassword(strings.Repeat("x", 14)) || validPassword(strings.Repeat(" ", 15)) ||
		validPassword(strings.Repeat("é", 13)) || validPassword(strings.Repeat("é", 37)) {
		t.Fatal("password bounds")
	}
	r := httptest.NewRequest("GET", "https://console.example/", nil)
	r.RemoteAddr = "192.0.2.15:5432"
	r.Header.Set("X-Forwarded-For", "192.0.2.1")
	if peerIP(r) != "192.0.2.15" {
		t.Fatal("untrusted client address")
	}
}

type turnstileTransport func(*http.Request) (*http.Response, error)

func (f turnstileTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Intercept only this serial test's outbound provider request. No real secrets.
func TestTurnstileRequiresSignupOnExpectedHost(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	u, _ := url.Parse("https://console.weaccess.pro")
	a := authService{origin: u, policy: registrationPolicy{Signup: true, SiteKey: "public", secret: "synthetic"}}
	for _, tc := range []struct {
		status int
		body   string
		valid  bool
	}{
		{200, `{"success":true,"hostname":"console.weaccess.pro","action":"signup"}`, true},
		{200, `{"success":true,"hostname":"elsewhere.example","action":"signup"}`, false},
		{200, `{"success":true,"hostname":"console.weaccess.pro","action":"login"}`, false},
		{200, `{"success":false,"hostname":"console.weaccess.pro","action":"signup"}`, false},
		{503, `{"success":true,"hostname":"console.weaccess.pro","action":"signup"}`, false},
		{200, "invalid", false},
	} {
		http.DefaultTransport = turnstileTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.String() != "https://challenges.cloudflare.com/turnstile/v0/siteverify" || r.FormValue("secret") != "synthetic" || r.FormValue("response") != "proof" {
				t.Fatal("invalid provider request")
			}
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
		})
		if got := a.acceptSignup(t.Context(), "proof"); got != tc.valid {
			t.Errorf("unexpected result for %v", tc)
		}
	}
}
