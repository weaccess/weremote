package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"os"
	"strings"
)

// Even a fresh login, a passkey or a trusted browser alone cannot close a
// tenant. A separate single-use challenge is bound to this owner and session.
func (d directory) startClosure(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if !p.Owner || !p.VerifiedEmail || p.Role != "admin" {
		w.WriteHeader(403)
		return
	}
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if s.Tenant != tenant {
		w.WriteHeader(400)
		return
	}
	if !d.accounts.allow("close:"+p.ID, 3) {
		w.WriteHeader(429)
		return
	}
	id, hash, ok := d.verifyPassword(w, r, signIn{Email: p.Login, Password: s.Password}, false)
	if !ok {
		return
	}
	if id != p.ID {
		w.WriteHeader(403)
		return
	}
	c := ceremony{kind: "closure", adminID: p.ID, tenant: tenant, session: sessionHash(r), passwordHash: hash, purpose: p.Factor}
	if c.purpose == "email" {
		if d.accounts.mail == nil {
			w.WriteHeader(503)
			return
		}
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if internal(w, err) {
			return
		}
		code := fmt.Sprintf("%06d", n)
		c.codeHash = digest([]byte(code))
		if d.accounts.mail.deliver(p.Login, closureContent(tenant, code, s.Language == "en")) != nil {
			w.WriteHeader(503)
			return
		}
	}
	d.accounts.begin(w, c, map[string]string{"factor": c.purpose, "tenant": tenant})
}

func (d directory) finishClosure(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if !p.Owner || !p.VerifiedEmail || p.Role != "admin" {
		w.WriteHeader(403)
		return
	}
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	c, ok := d.accounts.take(r, "closure")
	if !ok || c.adminID != p.ID || c.tenant != tenant || c.purpose != p.Factor || s.Tenant != tenant {
		w.WriteHeader(403)
		return
	}
	switch c.purpose {
	case "totp":
		ok = d.consumeOTP(r, p.ID, s.Code)
	case "email":
		ok = sixDigits.MatchString(s.Code) && subtle.ConstantTimeCompare(c.codeHash, digest([]byte(s.Code))) == 1
	default:
		ok = false
	}
	if !ok {
		d.audit(p.ID, "mfa_failed", peerIP(r))
		w.WriteHeader(403)
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	// Use the same lock order as registration, enrollment and team management.
	if authorizeTx(tx, r, tenant) != nil {
		w.WriteHeader(401)
		return
	}
	if !d.networkCheck(w, r, tx, tenant, p.ID) {
		return
	}
	var owner string
	err = tx.QueryRowContext(r.Context(), "SELECT a.id"+validSession+`
	 AND a.tenant=$2 AND a.id=$3 AND a.owner AND a.role='admin' AND a.password=$4
	 AND a.email=$5 AND (a.otp IS NULL)=$6 FOR UPDATE OF a,s`,
		sessionHash(r), tenant, p.ID, c.passwordHash, p.Login, c.purpose == "email").Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	ids, err := purgeOrganization(tx, tenant)
	if err == nil {
		// Closing the entire organization is one operation, regardless of fleet size.
		err = d.queueRemovalNotice(tx, "closed", tenant, "", false)
	}
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}

	// Do not disconnect anyone if the transaction rolled back.
	d.pilot.disconnectTenant(tenant)
	d.alerts.forgetTenant(tenant)
	d.accounts.mu.Lock()
	for key, item := range d.accounts.pending {
		if item.tenant == tenant || ids[item.adminID] {
			delete(d.accounts.pending, key)
		}
	}
	d.accounts.mu.Unlock()
	setCookie(w, "", -1)
	http.SetCookie(w, &http.Cookie{Name: trustCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	log.Print("security event=organization_closed")
	w.WriteHeader(204)
}

// Remember only the revision floor of an imported offline license and any
// operator designation that must not transfer to a re-registered address.
func purgeOrganization(tx *sql.Tx, tenant string) (map[string]bool, error) {
	rows, err := tx.Query("SELECT id,coalesce(email,'') FROM admins WHERE tenant=$1 FOR UPDATE", tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := map[string]bool{}
	inviter := strings.ToLower(os.Getenv("DIRECTORY_SIGNUP_INVITER"))
	retireInviter := false
	for rows.Next() {
		var id, email string
		if err := rows.Scan(&id, &email); err != nil {
			return nil, err
		}
		ids[id] = true
		if inviter != "" && inviter == email {
			retireInviter = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if retireInviter {
		if _, err := tx.Exec("INSERT INTO retired_grants(grant_hash,revision) VALUES($1,0) ON CONFLICT DO NOTHING", digest([]byte("inviter:"+inviter))); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(`INSERT INTO retired_grants(grant_hash,revision)
	 SELECT $2,license_revision FROM tenants WHERE slug=$1 AND license_revision>0
	 ON CONFLICT(grant_hash) DO UPDATE SET revision=greatest(retired_grants.revision,excluded.revision)`, tenant, digest([]byte("license:"+tenant))); err != nil {
		return nil, err
	}
	// Sessions cascade to Android invitations and download grants. Admins
	// cascade to password resets, recovery codes and security events.
	for _, q := range []string{
		"DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM invitations WHERE tenant=$1",
		"DELETE FROM admin_invites WHERE tenant=$1",
		"DELETE FROM email_links WHERE tenant=$1 OR admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM signup_notices WHERE tenant=$1",
		"DELETE FROM member_notices WHERE member_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM passkeys WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM trusted_browsers WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM connections WHERE tenant=$1",
		"DELETE FROM devices WHERE tenant=$1",
		"DELETE FROM admins WHERE tenant=$1",
		"DELETE FROM tenants WHERE slug=$1",
	} {
		if _, err := tx.Exec(q, tenant); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

type tenantControl struct {
	tenant string
	cancel context.CancelFunc
}

func (s *controlSlot) trackTenant(tenant string, cancel context.CancelFunc) func() {
	c := &tenantControl{tenant, cancel}
	s.mu.Lock()
	if s.controls == nil {
		s.controls = make(map[*tenantControl]struct{})
	}
	s.controls[c] = struct{}{}
	s.mu.Unlock()
	return func() { s.mu.Lock(); delete(s.controls, c); s.mu.Unlock() }
}

func (s *controlSlot) disconnectTenant(tenant string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.controls {
		if c.tenant == tenant {
			c.cancel()
		}
	}
}

func (a *cloudAlerts) forgetTenant(tenant string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for phone := range a.routes {
		if phone.tenant == tenant {
			delete(a.routes, phone)
		}
	}
	for phone := range a.invalid {
		if phone.tenant == tenant {
			delete(a.invalid, phone)
		}
	}
}
