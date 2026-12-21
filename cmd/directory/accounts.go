package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

var loginRE = regexp.MustCompile(`^[a-z0-9][a-z0-9._@+-]{2,63}$`)

const sessionCookie = "__Host-weremote"

type principal struct {
	ID, Tenant, Login string
	Recent, Owner     bool
	Passkeys          int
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

func (d directory) authenticated(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := sessionHash(r)
		if token == nil {
			w.WriteHeader(401)
			return
		}
		var p principal
		err := d.db.QueryRowContext(r.Context(), `SELECT a.id,a.tenant,a.login,a.owner,
    s.method='totp' AND s.created>now()-interval '5 minutes',
    (SELECT count(*) FROM passkeys WHERE admin_id=a.id)`+validSession, token).Scan(&p.ID, &p.Tenant, &p.Login, &p.Owner, &p.Recent, &p.Passkeys)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(401)
			return
		}
		if internal(w, err) {
			return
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
	rows, err := d.db.QueryContext(r.Context(), "SELECT login FROM admins WHERE tenant=$1 AND NOT disabled AND NOT owner ORDER BY login", tenant)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	members := []string{}
	for rows.Next() {
		var login string
		if internal(w, rows.Scan(&login)) {
			return
		}
		members = append(members, login)
	}
	if !internal(w, rows.Err()) {
		reply(w, members)
	}
}

func (d directory) manage(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if !p.Owner || !p.Recent {
		w.WriteHeader(403)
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
	case "invite":
		code := randomHex(32)
		if _, err = tx.Exec("DELETE FROM admin_invites WHERE tenant=$1", tenant); internal(w, err) {
			return
		}
		_, err = tx.Exec("INSERT INTO admin_invites(tenant,token_hash) VALUES($1,$2)", tenant, digest([]byte(code)))
		if internal(w, err) || internal(w, tx.Commit()) {
			return
		}
		reply(w, map[string]string{"code": code})
		return
	case "disable":
		s, ok := readSignIn(w, r)
		if !ok {
			return
		}
		var id string
		err = tx.QueryRow("UPDATE admins SET disabled=true WHERE tenant=$1 AND login=$2 AND NOT owner AND NOT disabled RETURNING id", tenant, strings.ToLower(s.Login)).Scan(&id)
		if err != nil {
			w.WriteHeader(404)
			return
		}
		if _, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1", id); internal(w, err) {
			return
		}
	case "reset":
		_, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1) AND token_hash<>$2", tenant, sessionHash(r))
		if internal(w, err) {
			return
		}
	default:
		w.WriteHeader(404)
		return
	}
	for _, table := range []string{"invitations", "admin_invites"} {
		if _, err = tx.Exec("DELETE FROM "+table+" WHERE tenant=$1", tenant); internal(w, err) {
			return
		}
	}
	if !internal(w, tx.Commit()) {
		w.WriteHeader(204)
	}
}
