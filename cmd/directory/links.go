package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

// A link has a single server-side purpose. The confirmation form cannot
// choose the recipient, tenant or role.
type emailLink struct {
	Purpose, IP       string
	Tenant            string
	Email             string
	AdminID           string
	Role, Site, Group string
}

func (d directory) requestLink(w http.ResponseWriter, r *http.Request) {
	// After the global/IP guards but before form and Turnstile validation.
	if r.URL.Path == "/api/auth/request" {
		log.Print("signup request=received")
	}
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !validEmail(s.Email) {
		w.WriteHeader(400)
		return
	}
	link := emailLink{Email: s.Email, Tenant: s.Tenant, Purpose: "create", Role: "admin"}
	switch r.URL.Path {
	case "/api/auth/forgot":
		link.Purpose, link.IP = "reset", peerIP(r)
	case "/api/auth/migrate":
		if !slugRE.MatchString(s.Tenant) || !loginRE.MatchString(s.Login) {
			w.WriteHeader(400)
			return
		}
		id, _, ok := d.verifyPassword(w, r, s, true)
		if !ok {
			return
		}
		link.Purpose, link.AdminID = "migrate", id
	case "/api/auth/bootstrap":
		// Only for the original private pilot, never the public HTTPS UI.
		if d.accounts.origin.Scheme != "http" || !tokenRE.MatchString(s.Token) {
			w.WriteHeader(403)
			return
		}
		err := d.db.QueryRowContext(r.Context(), `SELECT slug FROM tenants WHERE admin_hash=$1
      AND NOT EXISTS(SELECT 1 FROM admins WHERE tenant=slug)`, digest([]byte(s.Token))).Scan(&link.Tenant)
		if err != nil {
			w.WriteHeader(403)
			return
		}
		link.Purpose = "bootstrap"
	default:
		if !d.accounts.acceptSignup(r.Context(), s.Captcha) {
			log.Print("signup link=policy_or_challenge_denied")
			w.WriteHeader(403)
			return
		}
		if !slugRE.MatchString(s.Tenant) {
			w.WriteHeader(400)
			return
		}
	}
	d.issueLink(w, r, link, s.Language == "en")
}

func (d directory) issueLink(w http.ResponseWriter, r *http.Request, l emailLink, english bool) {
	if l.Purpose != "reset" && disposableEmail(l.Email) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	a := d.accounts
	if a.mail == nil {
		w.WriteHeader(503)
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !a.allow("mail:ip:"+ip, 20) || !a.allow("mail:total", 60) {
		w.WriteHeader(429)
		return
	}
	public := (l.Purpose == "create" && l.AdminID == "") || l.Purpose == "reset"
	if public {
		select {
		case a.deliveries <- struct{}{}:
		default:
			w.WriteHeader(429)
			return
		}
		// Keep the response independent of account existence and SMTP latency.
		go func() {
			defer func() { <-a.deliveries }()
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			status := d.deliver(ctx, nil, nil, l, english)
			if l.Purpose == "create" && status == 429 {
				log.Print("signup link=rate_limited")
			} else if status >= 500 {
				log.Printf("Erreur de distribution du lien de compte purpose=%s", l.Purpose)
			}
		}()
		w.WriteHeader(204)
		return
	}
	status := d.deliver(r.Context(), r, w.Header(), l, english)
	if l.Purpose == "create" && status == 204 {
		d.audit(current(r).ID, "organization_invite", peerIP(r))
	} else if l.Purpose == "invite" || l.Purpose == "create" {
		if status == 204 {
			d.audit(current(r).ID, "team_invite", peerIP(r))
		} else {
			d.audit(current(r).ID, "invite_failed", peerIP(r))
		}
	}
	w.WriteHeader(status)
}

func (d directory) deliver(ctx context.Context, r *http.Request, header http.Header, l emailLink, english bool) int {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return 503
	}
	defer tx.Rollback()
	if l.Purpose == "create" && l.AdminID != "" {
		if r == nil || !d.canInviteOrg(current(r)) || !current(r).Recent || current(r).ID != l.AdminID ||
			authorizeTx(tx, r, current(r).Tenant) != nil {
			return 403
		}
	}
	if l.Purpose == "invite" {
		if authorizeTx(tx, r, l.Tenant) != nil {
			return 401
		}
		if err := d.teamInTransaction(tx, l.Tenant); err != nil {
			if errors.Is(err, errUserLimit) {
				header.Set("X-WeRemote-Limit", "quota_users")
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 503
			}
			return 409
		}
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM email_links WHERE expires<=now()"); err != nil {
		return 503
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM mail_limits WHERE started<=now()-interval '1 hour'"); err != nil {
		return 503
	}
	// Throttle across reboots. Public requests cannot exhaust the private
	// invitation quota for a mailbox by requesting a new organization.
	res, err := tx.ExecContext(ctx, `INSERT INTO mail_limits(address_hash) VALUES ($1)
  ON CONFLICT(address_hash) DO UPDATE SET attempts=mail_limits.attempts+1,last_sent=now()
  WHERE mail_limits.attempts<3 AND mail_limits.last_sent<=now()-interval '1 minute'`, digest([]byte(l.Purpose+":"+l.Email)))
	if err != nil {
		return 503
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 429
	}
	if l.Purpose == "reset" {
		return d.sendReset(ctx, tx, l, english)
	}
	selfSignup := l.Purpose == "create" && l.AdminID == ""
	var emailTaken, tenantTaken bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM admins WHERE email=$1),
    ($2='create' AND EXISTS(SELECT 1 FROM tenants WHERE slug=$3))`, l.Email, l.Purpose, l.Tenant).Scan(&emailTaken, &tenantTaken)
	if err != nil {
		return 503
	}
	if emailTaken || tenantTaken {
		if selfSignup {
			if tx.Commit() != nil {
				return 503
			}
			log.Printf("signup link=unavailable email_taken=%t organization_taken=%t", emailTaken, tenantTaken)
			return 204
		}
		return 409
	}
	if l.Purpose == "invite" {
		if _, err = tx.ExecContext(ctx, "DELETE FROM email_links WHERE purpose='invite' AND tenant=$1 AND email=$2", l.Tenant, l.Email); err != nil {
			return 503
		}
	}
	token := randomHex(32)
	hash := digest([]byte(token))
	_, err = tx.ExecContext(ctx, `INSERT INTO email_links(token_hash,purpose,tenant,email,admin_id,role,scope_site,scope_team,expires)
 VALUES($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,
        CASE WHEN $2='invite' THEN 'infinity'::timestamptz ELSE now()+interval '30 minutes' END)`, hash, l.Purpose, l.Tenant, l.Email, l.AdminID, l.Role, l.Site, l.Group)
	if err == nil && selfSignup {
		err = d.queueSignupNotice(tx, "requested", l.Tenant, l.Email)
	}
	if err != nil || tx.Commit() != nil {
		return 503
	}
	if err = d.accounts.mail.deliver(l.Email, linkContent(l, d.accounts.origin.String()+"/#activate="+token, english)); err != nil {
		clean, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = d.db.ExecContext(clean, "DELETE FROM email_links WHERE token_hash=$1", hash)
		if selfSignup {
			log.Printf("signup link=smtp_failed reason=%s", smtpReason(err))
		} else {
			log.Printf("Envoi SMTP impossible purpose=%s reason=%s", l.Purpose, smtpReason(err))
		}
		return 503
	}
	if selfSignup {
		log.Print("signup link=smtp_accepted")
	}
	return 204
}

func (d directory) confirmMigration(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !tokenRE.MatchString(s.Token) {
		w.WriteHeader(400)
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	var tenant, email string
	err = tx.QueryRow("SELECT tenant,email FROM email_links WHERE token_hash=$1 AND purpose='migrate' AND expires>clock_timestamp()", digest([]byte(s.Token))).Scan(&tenant, &email)
	if err != nil || disposableEmail(email) {
		w.WriteHeader(409)
		return
	}
	if !d.networkCheck(w, r, tx, tenant, "") {
		return
	}
	var id string
	err = tx.QueryRow(`WITH link AS (DELETE FROM email_links WHERE token_hash=$1 AND purpose='migrate'
   AND expires>clock_timestamp() RETURNING admin_id,email,tenant)
 UPDATE admins a SET email=link.email FROM link WHERE a.id=link.admin_id AND a.tenant=link.tenant
 AND a.email IS NULL AND NOT a.disabled RETURNING a.id`, digest([]byte(s.Token))).Scan(&id)
	if err != nil {
		w.WriteHeader(409)
		return
	}
	if _, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1", id); internal(w, err) {
		return
	}
	if !internal(w, tx.Commit()) {
		w.WriteHeader(204)
	}
}

// Self-service links and operator invitations are deliberately distinct.
// A mode change or removal of the inviter must invalidate earlier links.
func (a *authService) mayCreate(issuer string) bool {
	if issuer == "" {
		return a.policy.Signup
	}
	return !a.policy.Signup && issuer == a.registrar
}

func (d directory) getLink(ctx context.Context, hash []byte) (emailLink, error) {
	var l emailLink
	var p principal
	err := d.db.QueryRowContext(ctx, `SELECT e.purpose,e.tenant,e.email,coalesce(e.admin_id,''),coalesce(t.session_license,''),coalesce(t.license_revision,0)
 FROM email_links e LEFT JOIN tenants t ON t.slug=e.tenant
 WHERE e.token_hash=$1 AND e.expires>now()`, hash).Scan(&l.Purpose, &l.Tenant, &l.Email, &l.AdminID, &p.License, &p.LicenseRevision)
	p.Tenant = l.Tenant
	if l.Purpose == "invite" && !d.limits.teamEnabled(p) {
		return l, sql.ErrNoRows
	}
	if (l.Purpose != "reset" && disposableEmail(l.Email)) || (l.Purpose == "create" && !d.accounts.mayCreate(l.AdminID)) || (l.Purpose == "bootstrap" && d.accounts.origin.Scheme != "http") {
		return l, sql.ErrNoRows
	}
	return l, err
}

// All final checks and link consumption are in the same transaction. An
// invitation can be withdrawn even after a recipient has scanned the QR.
func (d directory) consumeSignup(tx *sql.Tx, c *ceremony) (bool, error) {
	if disposableEmail(c.login) {
		return false, sql.ErrNoRows
	}
	if c.purpose == "invite" {
		if err := d.teamInTransaction(tx, c.tenant); err != nil {
			return false, err
		}
	} else if c.purpose != "create" {
		var tenant string
		if err := tx.QueryRow("SELECT slug FROM tenants WHERE slug=$1 FOR UPDATE", c.tenant).Scan(&tenant); err != nil {
			return false, err
		}
	}
	var purpose, issuer string
	err := tx.QueryRow(`DELETE FROM email_links WHERE token_hash=$1 AND tenant=$2 AND email=$3
 AND purpose=$4 AND expires>clock_timestamp() RETURNING purpose,role,scope_site,scope_team,coalesce(admin_id,'')`, c.invitation, c.tenant, c.login, c.purpose).Scan(&purpose, &c.role, &c.site, &c.group, &issuer)
	if err != nil {
		return false, err
	}
	switch purpose {
	case "create":
		if !d.accounts.mayCreate(issuer) {
			return false, sql.ErrNoRows
		}
		_, err = tx.Exec("INSERT INTO tenants(slug) VALUES($1)", c.tenant)
		return true, err
	case "invite":
		return false, nil
	case "bootstrap":
		var tenant string
		err = tx.QueryRow(`UPDATE tenants SET admin_hash=NULL WHERE slug=$1 AND admin_hash IS NOT NULL
   AND NOT EXISTS(SELECT 1 FROM admins WHERE tenant=$1) RETURNING slug`, c.tenant).Scan(&tenant)
		if err != nil {
			return false, err
		}
		if _, err = tx.Exec("DELETE FROM invitations WHERE tenant=$1", c.tenant); err != nil {
			return false, err
		}
		_, err = tx.Exec("UPDATE devices SET decision='cancelled',pin_hash=NULL WHERE tenant=$1 AND decision IN ('pending','confirming','approved')", c.tenant)
		return true, err
	}
	return false, errors.New("invalid link purpose")
}
