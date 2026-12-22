package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDisposableEmail(t *testing.T) {
	for _, email := range []string{"a@yopmail.fr", "t+tag@YopMail.COM", "b@aa.bb.mailinator.com", "x@guerrillamail.com", "x@10minutemail.com", "a@temp-mail.org"} {
		if !disposableEmail(email) {
			t.Errorf("accepted %q", email)
		}
	}
	for _, email := range []string{"user@notyopmail.com", "user@mailinator.com.example.org", "user+yopmail.com@gmail.com", "admin@weaccess.fr", "user@outlook.com", "a@proton.me"} {
		if disposableEmail(email) {
			t.Errorf("blocked %q", email)
		}
	}
	for domain := range blockedDomains {
		if !validEmail("test@" + domain) {
			t.Errorf("invalid domain %q", domain)
		}
	}
}

func TestDisposableEmailBeforeDelivery(t *testing.T) {
	for _, purpose := range []string{"create", "invite", "bootstrap", "migrate", "reset"} {
		w := httptest.NewRecorder()
		// With no mailer, only the existing user's recovery reaches the mailer check.
		d := directory{accounts: &authService{}}
		d.issueLink(w, httptest.NewRequest("POST", "/", nil), emailLink{Purpose: purpose, Email: "owner@a.mailinator.com"}, false)
		want := http.StatusUnprocessableEntity
		if purpose == "reset" {
			want = http.StatusServiceUnavailable
		}
		if w.Code != want {
			t.Errorf("%s returned %d", purpose, w.Code)
		}
	}
}
