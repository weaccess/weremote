// Package license implements offline WeRemote entitlements. Only the issuer
// uses the private key. The controller checks the signed bytes before parsing.
package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Prefix = "wr1."

// Controllers that only understand wr1 must reject capped licenses rather
// than silently ignore the additional signed limits.
const cappedPrefix = "wr2."
const MaxSessions = 10000
const MaxCount = 1<<31 - 1

var slug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")
var encoding = base64.RawURLEncoding.Strict()
var ErrInvalid = errors.New("invalid WeRemote license")
var ErrExpired = errors.New("expired WeRemote license")

type Terms struct {
	Tenant   string `json:"tenant"`
	Origin   string `json:"origin"`
	Revision int64  `json:"revision"`
	Sessions int    `json:"sessions"`
	PerUser  int    `json:"perUser"`
	Expires  int64  `json:"expires"`
	Users    int    `json:"users,omitempty"`
	Devices  int    `json:"devices,omitempty"`
}

func (t Terms) prefix() string {
	if t.Users != 0 || t.Devices != 0 {
		return cappedPrefix
	}
	return Prefix
}

func (t Terms) valid() bool {
	u, err := url.Parse(t.Origin)
	return err == nil && u.Hostname() != "" && u.User == nil && t.Origin == u.Scheme+"://"+u.Host &&
		(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "localhost") && slug.MatchString(t.Tenant) &&
		t.Revision > 0 && t.Revision <= 2147483647 && t.Sessions > 0 && t.Sessions <= MaxSessions &&
		t.Users >= 0 && t.Users <= MaxCount && t.Devices >= 0 && t.Devices <= MaxCount &&
		t.PerUser > 0 && t.PerUser <= t.Sessions && t.Expires > 0 && t.Expires < 253402300800
}

func Sign(key ed25519.PrivateKey, t Terms) (string, error) {
	if !t.valid() || len(key) != ed25519.PrivateKeySize {
		return "", ErrInvalid
	}
	b, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	data := t.prefix() + encoding.EncodeToString(b)
	return data + "." + encoding.EncodeToString(ed25519.Sign(key, []byte(data))), nil
}

func PublicKey(s string) (ed25519.PublicKey, error) {
	b, err := encoding.DecodeString(s)
	if err != nil || len(b) != ed25519.PublicKeySize || encoding.EncodeToString(b) != s {
		return nil, ErrInvalid
	}
	return ed25519.PublicKey(b), nil
}

func Verify(key ed25519.PublicKey, token, tenant, origin string, now time.Time) (Terms, error) {
	prefix := Prefix
	if strings.HasPrefix(token, cappedPrefix) {
		prefix = cappedPrefix
	}
	if len(key) != ed25519.PublicKeySize || len(token) > 4096 || !strings.HasPrefix(token, prefix) || strings.ContainsAny(token, "\n\r") {
		return Terms{}, ErrInvalid
	}
	payload, sig, ok := strings.Cut(strings.TrimPrefix(token, prefix), ".")
	signature, err := encoding.DecodeString(sig)
	if !ok || err != nil || !ed25519.Verify(key, []byte(prefix+payload), signature) {
		return Terms{}, ErrInvalid
	}
	b, err := encoding.DecodeString(payload)
	var t Terms
	if err != nil || json.Unmarshal(b, &t) != nil || !t.valid() || t.prefix() != prefix || t.Tenant != tenant || t.Origin != origin {
		return Terms{}, ErrInvalid
	}
	if now.Unix() >= t.Expires {
		return t, ErrExpired
	}
	return t, nil
}
