package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"
)

type passkeyUser struct {
	principal
	keys []wa.Credential
}

func (u passkeyUser) WebAuthnID() []byte                   { return []byte(u.ID) }
func (u passkeyUser) WebAuthnName() string                 { return u.Tenant + "/" + u.Login }
func (u passkeyUser) WebAuthnDisplayName() string          { return u.WebAuthnName() }
func (u passkeyUser) WebAuthnCredentials() []wa.Credential { return u.keys }

func (d directory) registerStart(w http.ResponseWriter, r *http.Request, _ string) {
	p := current(r)
	if !p.Recent || p.Passkeys >= 8 {
		w.WriteHeader(403)
		return
	}
	u := passkeyUser{principal: p}
	rows, err := d.db.QueryContext(r.Context(), "SELECT credential FROM passkeys WHERE admin_id=$1", p.ID)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	var exclude []protocol.CredentialDescriptor
	for rows.Next() {
		var raw []byte
		var key wa.Credential
		if internal(w, rows.Scan(&raw)) || internal(w, json.Unmarshal(raw, &key)) {
			return
		}
		exclude = append(exclude, key.Descriptor())
	}
	if internal(w, rows.Err()) {
		return
	}
	opts, session, err := d.accounts.web.BeginRegistration(u, wa.WithResidentKeyRequirement(protocol.ResidentKeyRequirementRequired), wa.WithExclusions(exclude))
	if internal(w, err) {
		return
	}
	d.accounts.begin(w, ceremony{kind: "register", session: sessionHash(r), web: session}, opts)
}

func (d directory) registerFinish(w http.ResponseWriter, r *http.Request, _ string) {
	p := current(r)
	c, ok := d.accounts.take(r, "register")
	if !ok || !p.Recent || p.Passkeys >= 8 {
		w.WriteHeader(403)
		return
	}
	key, err := d.accounts.web.FinishRegistration(passkeyUser{principal: p}, *c.web, r)
	if err != nil || !key.Flags.UserVerified {
		w.WriteHeader(403)
		return
	}
	raw, err := json.Marshal(key)
	if internal(w, err) {
		return
	}
	res, err := d.db.ExecContext(r.Context(), `INSERT INTO passkeys(id,admin_id,credential)
 SELECT $2,a.id,$3`+validSession+` AND a.id=$4 ON CONFLICT DO NOTHING`, sessionHash(r), key.ID, raw, p.ID)
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(409)
		return
	}
	d.audit(p.ID, "passkey_added", peerIP(r))
	w.WriteHeader(204)
}

func (d directory) passkeyStart(w http.ResponseWriter, r *http.Request) {
	opts, session, err := d.accounts.web.BeginDiscoverableLogin(wa.WithUserVerification(protocol.VerificationRequired))
	if internal(w, err) {
		return
	}
	d.accounts.begin(w, ceremony{kind: "login", session: sessionHash(r), web: session}, opts)
}
func (d directory) passkeyFinish(w http.ResponseWriter, r *http.Request) {
	c, ok := d.accounts.take(r, "login")
	if !ok {
		w.WriteHeader(401)
		return
	}
	var u passkeyUser
	var stored []byte
	lookup := func(rawID, handle []byte) (wa.User, error) {
		if len(handle) != 32 {
			return nil, errors.New("invalid handle")
		}
		var key wa.Credential
		err := d.db.QueryRowContext(r.Context(), `SELECT a.id,coalesce(a.email,a.login),a.tenant,p.credential
    FROM admins a JOIN passkeys p ON p.admin_id=a.id WHERE a.id=$1 AND p.id=$2 AND NOT a.disabled`, string(handle), rawID).Scan(&u.ID, &u.Login, &u.Tenant, &stored)
		if err != nil || json.Unmarshal(stored, &key) != nil || !bytes.Equal(rawID, key.ID) {
			return nil, errors.New("unknown credential")
		}
		u.keys = []wa.Credential{key}
		return u, nil
	}
	_, key, err := d.accounts.web.FinishPasskeyLogin(lookup, *c.web, r)
	if err != nil || key.Authenticator.CloneWarning || !key.Flags.UserVerified {
		w.WriteHeader(401)
		return
	}
	raw, err := json.Marshal(key)
	if internal(w, err) {
		return
	}
	// Compare-and-swap also rejects a key removed during the ceremony.
	res, err := d.db.ExecContext(r.Context(), "UPDATE passkeys SET credential=$1 WHERE id=$2 AND admin_id=$3 AND credential=$4", raw, key.ID, u.ID, stored)
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(401)
		return
	}
	d.session(w, r, ceremony{adminID: u.ID, purpose: "passkey"}, false)
}

func (d directory) removePasskeys(w http.ResponseWriter, r *http.Request, _ string) {
	p := current(r)
	if !p.Recent {
		w.WriteHeader(403)
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM trusted_browsers WHERE admin_id=$1", p.ID); internal(w, err) {
		return
	}
	if _, err = tx.Exec("DELETE FROM passkeys WHERE admin_id=$1", p.ID); internal(w, err) {
		return
	}
	if _, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1 AND token_hash<>$2", p.ID, sessionHash(r)); internal(w, err) {
		return
	}
	if internal(w, tx.Commit()) {
		return
	}
	d.audit(p.ID, "passkeys_removed", peerIP(r))
	w.WriteHeader(204)
}
