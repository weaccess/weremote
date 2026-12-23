package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
)

func TestSignupRecipient(t *testing.T) {
	for input, want := range map[string]string{
		"":                                "",
		" Ops+Signup@EXAMPLE.TEST ":       "Ops+Signup@example.test",
		"secret":                          "",
		"bad@x.test\r\nBcc: other@x.test": "",
		"bad@x.test,more@x.test":          "",
	} {
		t.Setenv("OPS_ALERT_EMAIL", input)
		if got := signupRecipient(); got != want {
			t.Errorf("recipient %q got %q", input, got)
		}
	}
	d := directory{accounts: &authService{}}
	if err := d.queueSignupNotice(nil, "requested", "example", "new@example.test"); err != nil {
		t.Fatal(err)
	}
}

func TestSMTPReasonDoesNotExposeRelayDetails(t *testing.T) {
	for err, want := range map[error]string{
		fmt.Errorf("relay detail: %w", &textproto.Error{Code: 550, Msg: "private address"}): "smtp_550",
		&tls.CertificateVerificationError{Err: errors.New("private certificate")}:           "tls_certificate",
		&net.DNSError{Name: "private host"}:                                                 "dns",
		&net.OpError{Op: "dial", Err: errors.New("private host")}:                           "network",
		errors.New("secret"): "protocol",
	} {
		if got := smtpReason(err); got != want {
			t.Errorf("got %s, expected %s", got, want)
		}
	}
}

func TestSignupRequestTraceBeforeValidation(t *testing.T) {
	var logs strings.Builder
	original := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(original)
	d := directory{accounts: &authService{}}
	for _, tc := range []struct {
		input  string
		status int
	}{
		{`{"email":"invalid-private"}`, 400},
		{`{"email":"private@example.test","tenant":"test","captcha":"private-proof"}`, 403},
	} {
		logs.Reset()
		r := httptest.NewRequest(http.MethodPost, "/api/auth/request", strings.NewReader(tc.input))
		w := httptest.NewRecorder()
		d.requestLink(w, r)
		if w.Code != tc.status || !strings.Contains(logs.String(), "signup request=received") || strings.Contains(logs.String(), "private") {
			t.Fatal("missing or unsafe request trace")
		}
	}
}
