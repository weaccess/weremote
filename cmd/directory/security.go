package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Registration is opt-in for HTTPS deployments. Invitations never require a
// third-party widget, including on disconnected installations.
type registrationPolicy struct {
	Signup  bool   `json:"signup"`
	SiteKey string `json:"siteKey"`
	Trust   bool   `json:"trust"`
	Mail    bool   `json:"mail"`
	secret  string
}

func (a *authService) configure() error {
	mode := os.Getenv("DIRECTORY_ACCESS_MODE")
	if mode != "" && mode != "restricted" && mode != "public" {
		return errors.New("invalid DIRECTORY_ACCESS_MODE")
	}
	if mode == "public" && (a.origin.Scheme != "https" || os.Getenv("DIRECTORY_RELAY_HOST") == "" || os.Getenv("DIRECTORY_TRUST_BROWSER") == "true") {
		return errors.New("public mode requires shared HTTPS and disabled browser trust")
	}
	p := registrationPolicy{SiteKey: os.Getenv("DIRECTORY_TURNSTILE_SITE_KEY"), secret: os.Getenv("DIRECTORY_TURNSTILE_SECRET"), Trust: os.Getenv("DIRECTORY_TRUST_BROWSER") == "true", Mail: a.mail != nil}
	if (p.SiteKey == "") != (p.secret == "") {
		return errors.New("incomplete Turnstile configuration")
	}
	switch os.Getenv("DIRECTORY_SIGNUP") {
	case "":
		p.Signup = a.origin.Scheme == "http"
	case "open":
		p.Signup = true
	case "invite":
		p.Signup = false
	default:
		return errors.New("invalid DIRECTORY_SIGNUP")
	}
	if p.Signup && a.origin.Scheme == "https" && p.SiteKey == "" {
		return errors.New("public signup requires Turnstile")
	}
	if a.origin.Scheme == "https" && !p.Mail {
		return errors.New("configure SMTP before switching to HTTPS")
	}
	a.policy = p
	return nil
}
func (a *authService) acceptSignup(ctx context.Context, token string) bool {
	if !a.policy.Signup {
		return false
	}
	if a.policy.SiteKey == "" {
		return true
	}
	return a.verifyChallenge(ctx, token, "signup")
}
func (a *authService) verifyChallenge(ctx context.Context, token, action string) bool {
	if a.policy.secret == "" || token == "" || len(token) > 2048 {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	form := url.Values{"secret": {a.policy.secret}, "response": {token}}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://challenges.cloudflare.com/turnstile/v0/siteverify", strings.NewReader(form.Encode()))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var result struct {
		Success          bool
		Hostname, Action string
	}
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 16384)).Decode(&result) == nil && result.Success && result.Hostname == a.origin.Hostname() && result.Action == action
}

const trustCookie = "__Host-weremote-browser"

func (d directory) trusted(r *http.Request, id string) bool {
	if !d.accounts.policy.Trust {
		return false
	}
	cookie, err := r.Cookie(trustCookie)
	if err != nil || !tokenRE.MatchString(cookie.Value) {
		return false
	}
	var ok bool
	err = d.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM trusted_browsers WHERE admin_id=$1 AND token_hash=$2 AND expires>now())", id, digest([]byte(cookie.Value))).Scan(&ok)
	return err == nil && ok
}
