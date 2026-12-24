package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"

	"github.com/lib/pq"
)

var loginRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{2,63}$`)

const sessionCookie = "__Host-weremote"

type principal struct {
	EmailFallback, CanSetEmailFallback   bool
	ID, Tenant, Login, Role, Site, Group string
	Name, Factor                         string
	Recent, Owner, VerifiedEmail         bool
	Passkeys                             int
	Networks                             pq.StringArray
	NetworkVersion                       int64
	License                              string
	LicenseRevision                      int64
}
type principalKey struct{}

func current(r *http.Request) principal {
	p, _ := r.Context().Value(principalKey{}).(principal)
	return p
}
func sessionHash(r *http.Request) []byte {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || !tokenRE.MatchString(cookie.Value) {
		return nil
	}
	return digest([]byte(cookie.Value))
}

const validSession = ` FROM console_sessions s JOIN admins a ON s.admin_id=a.id
 WHERE s.token_hash=$1 AND s.expires>clock_timestamp() AND NOT a.disabled`

func (d directory) sessionPrincipal(ctx context.Context, token []byte) (principal, error) {
	var p principal
	err := d.db.QueryRowContext(ctx, `SELECT a.id,a.tenant,coalesce(a.email,a.login),a.email IS NOT NULL,a.owner,a.role,a.scope_site,a.scope_team,
    s.method IN ('totp','email','backup') AND s.created>now()-interval '5 minutes',
    (SELECT count(*) FROM passkeys WHERE admin_id=a.id),
    t.console_networks,t.network_version,t.session_license,t.license_revision,
    a.full_name, CASE WHEN a.otp IS NULL THEN 'email' ELSE 'totp' END,
    a.email_fallback_since IS NOT NULL, s.method='totp'
    FROM console_sessions s JOIN admins a ON s.admin_id=a.id JOIN tenants t ON t.slug=a.tenant
    WHERE s.token_hash=$1 AND s.expires>clock_timestamp() AND NOT a.disabled`, token).Scan(&p.ID, &p.Tenant, &p.Login, &p.VerifiedEmail, &p.Owner, &p.Role, &p.Site, &p.Group, &p.Recent, &p.Passkeys, &p.Networks, &p.NetworkVersion, &p.License, &p.LicenseRevision, &p.Name, &p.Factor, &p.EmailFallback, &p.CanSetEmailFallback)
	return p, err
}

func (d directory) authenticated(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := sessionHash(r)
		if token == nil {
			w.WriteHeader(401)
			return
		}
		p, err := d.sessionPrincipal(r.Context(), token)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(401)
			return
		}
		if internal(w, err) {
			return
		}
		p.CanSetEmailFallback = p.CanSetEmailFallback && p.Recent && p.VerifiedEmail && p.Factor == "totp"
		if !p.Owner && !d.limits.teamEnabled(p) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !networkAllows(p.Networks, peerIP(r)) {
			d.networkRejected(w, r, p.ID, 401)
			return
		}
		if p.Role == "technician" {
			switch r.Pattern {
			case "POST /api/auth/email-fallback/{action}", "GET /api/security", "POST /api/auth/backup", "GET /api/devices", "GET /inventory/watch", "GET /api/history", "POST /api/auth/register/start", "POST /api/auth/register/finish", "POST /api/auth/remove", "POST /api/auth/forget":
			case "POST /api/devices/{id}/requests", "POST /api/devices/{id}/control", "POST /api/devices/{id}/password",
				"GET /api/devices/{id}/control/{request}", "PUT /api/devices/{id}/control/{request}", "POST /api/devices/{id}/control/{request}/unlock", "POST /api/devices/{id}/requests/{request}/cancel":
				var allowed bool
				err := d.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM devices WHERE tenant=$1 AND id=$2 AND NOT locked_access AND site=$3 AND site<>'' AND ($4='' OR team=$4))`, p.Tenant, r.PathValue("id"), p.Site, p.Group).Scan(&allowed)
				if internal(w, err) {
					return
				}
				if !allowed {
					w.WriteHeader(404)
					return
				}
			default:
				w.WriteHeader(403)
				return
			}
		}
		next(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)), p.Tenant)
	}
}

// Lock the tenant first (the same lock order as team management) then re-check
// the current session inside the transaction that creates the authorization.
func authorizeTx(tx *sql.Tx, r *http.Request, tenant string) error {
	var slug string
	if err := tx.QueryRowContext(r.Context(), "SELECT slug FROM tenants WHERE slug=$1 FOR UPDATE", tenant).Scan(&slug); err != nil {
		return err
	}
	return tx.QueryRowContext(r.Context(), "SELECT a.tenant"+validSession+" AND a.tenant=$2 FOR SHARE", sessionHash(r), tenant).Scan(&slug)
}

func (d directory) team(w http.ResponseWriter, r *http.Request, tenant string) {
	if !current(r).Owner {
		w.WriteHeader(403)
		return
	}
	rows, err := d.db.QueryContext(r.Context(), `SELECT id,coalesce(email,login),false,role,scope_site,scope_team,full_name,
  CASE WHEN otp IS NULL THEN 'email' ELSE 'totp' END FROM admins
 WHERE tenant=$1 AND NOT disabled AND NOT owner
 UNION ALL SELECT '',email,true,role,scope_site,scope_team,'','' FROM email_links WHERE tenant=$1 AND purpose='invite' AND expires>now()
 ORDER BY 2`, tenant)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	type member struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Pending bool   `json:"pending"`
		Role    string `json:"role"`
		Site    string `json:"site"`
		Group   string `json:"group"`
		Name    string `json:"name"`
		Factor  string `json:"factor"`
	}
	members := []member{}
	for rows.Next() {
		var m member
		if internal(w, rows.Scan(&m.ID, &m.Email, &m.Pending, &m.Role, &m.Site, &m.Group, &m.Name, &m.Factor)) {
			return
		}
		members = append(members, m)
	}
	if !internal(w, rows.Err()) {
		reply(w, members)
	}
}

func (d directory) canInviteOrg(p principal) bool {
	return p.Owner && p.VerifiedEmail && p.ID != "" && p.ID == d.accounts.registrar && !d.accounts.policy.Signup
}

func (d directory) manage(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if !p.Owner || !p.Recent {
		w.WriteHeader(403)
		return
	}
	if r.PathValue("action") == "organization" {
		if !d.canInviteOrg(p) {
			w.WriteHeader(403)
			return
		}
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		if !validEmail(s.Email) || !slugRE.MatchString(s.Tenant) {
			w.WriteHeader(400)
			return
		}
		if !d.accounts.allow("organization-invites:"+p.ID, 10) {
			w.WriteHeader(429)
			return
		}
		d.issueLink(w, r, emailLink{Email: s.Email, Tenant: s.Tenant, Purpose: "create", Role: "admin", AdminID: p.ID}, s.Language == "en")
		return
	}
	if r.PathValue("action") == "invite" {
		if !d.limits.teamEnabled(p) {
			rejectLimit(w, "quota_members")
			return
		}
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		if !validEmail(s.Email) || !s.validRole() {
			w.WriteHeader(400)
			return
		}
		if !d.accounts.allow("invites:"+tenant, 10) {
			w.WriteHeader(429)
			return
		}
		d.issueLink(w, r, emailLink{Email: s.Email, Tenant: tenant, Purpose: "invite", Role: s.Role, Site: s.Site, Group: s.Group}, s.Language == "en")
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if authorizeTx(tx, r, tenant) != nil {
		w.WriteHeader(401)
		return
	}
	switch r.PathValue("action") {
	case "cancel":
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		_, err = tx.Exec("DELETE FROM email_links WHERE tenant=$1 AND email=$2 AND purpose='invite'", tenant, s.Email)
		if !internal(w, err) && !internal(w, tx.Commit()) {
			d.audit(p.ID, "team_cancel", peerIP(r))
			w.WriteHeader(204)
		}
		return
	case "access":
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		if !s.validRole() {
			w.WriteHeader(400)
			return
		}
		res, err := tx.Exec("UPDATE admins SET role=$3,scope_site=$4,scope_team=$5 WHERE tenant=$1 AND id=$2 AND NOT owner AND NOT disabled", tenant, s.ID, s.Role, s.Site, s.Group)
		if internal(w, err) {
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			w.WriteHeader(404)
			return
		}
		if _, err = tx.Exec("DELETE FROM trusted_browsers WHERE admin_id=$1", s.ID); internal(w, err) {
			return
		}
		if _, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1", s.ID); internal(w, err) {
			return
		}
		if !internal(w, tx.Commit()) {
			d.audit(p.ID, "team_"+r.PathValue("action"), peerIP(r))
			w.WriteHeader(204)
		}
		return
	case "disable":
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		var id string
		err = tx.QueryRow("UPDATE admins SET disabled=true WHERE tenant=$1 AND id=$2 AND NOT owner AND NOT disabled RETURNING id", tenant, s.ID).Scan(&id)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		if _, err = tx.Exec("DELETE FROM trusted_browsers WHERE admin_id=$1", id); internal(w, err) {
			return
		}
		if _, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1", id); internal(w, err) {
			return
		}
	case "reset":
		if _, err = tx.Exec("DELETE FROM email_links WHERE purpose='create' AND admin_id=$1", p.ID); internal(w, err) {
			return
		}
		if _, err = tx.Exec("DELETE FROM trusted_browsers WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)", tenant); internal(w, err) {
			return
		}
		_, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1) AND token_hash<>$2", tenant, sessionHash(r))
		if internal(w, err) {
			return
		}
	default:
		w.WriteHeader(404)
		return
	}
	for _, query := range []string{"DELETE FROM invitations WHERE tenant=$1", "DELETE FROM email_links WHERE tenant=$1 AND purpose='invite'"} {
		if _, err = tx.Exec(query, tenant); internal(w, err) {
			return
		}
	}
	if !internal(w, tx.Commit()) {
		d.audit(p.ID, "team_"+r.PathValue("action"), peerIP(r))
		w.WriteHeader(204)
	}
}

func (s signIn) validRole() bool {
	if s.Role == "admin" {
		return s.Site == "" && s.Group == ""
	}
	return s.Role == "technician" && validLabel(s.Site) && (s.Group == "" || validLabel(s.Group))
}
