package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

func validPassword(s string) bool {
	return utf8.RuneCountInString(s) >= 14 && len(s) <= 72 && strings.TrimSpace(s) != ""
}

// Called in the same bounded asynchronous delivery pool as registration.
// No change to a password, factor or session until the user submits a new password.
func (d directory) sendReset(ctx context.Context, tx *sql.Tx, l emailLink, english bool) int {
	var id string
	err := tx.QueryRowContext(ctx, "SELECT id FROM admins WHERE email=$1 AND NOT disabled FOR UPDATE", l.Email).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if tx.Commit() != nil {
			return 503
		}
		return 204
	}
	if err != nil {
		return 503
	}
	token := randomHex(32)
	hash := digest([]byte(token))
	_, err = tx.ExecContext(ctx, `INSERT INTO password_resets(admin_id,token_hash) VALUES($1,$2)
 ON CONFLICT(admin_id) DO UPDATE SET token_hash=excluded.token_hash,expires=excluded.expires`, id, hash)
	if err != nil || tx.Commit() != nil {
		return 503
	}
	url := d.accounts.origin.String() + "/#reset=" + token
	if d.accounts.mail.deliver(l.Email, linkContent(l, url, english)) != nil {
		_, _ = d.db.ExecContext(ctx, "DELETE FROM password_resets WHERE token_hash=$1", hash)
		d.audit(id, "reset_mail_failed", l.IP)
		return 503
	}
	d.audit(id, "reset_requested", l.IP)
	return 204
}

func (d directory) resetPassword(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !tokenRE.MatchString(s.Token) || !validPassword(s.Password) {
		w.WriteHeader(400)
		return
	}
	hash := digest([]byte(s.Token))
	// Do not spend a bcrypt operation on an unknown, expired or used token.
	var id string
	err := d.db.QueryRowContext(r.Context(), "SELECT admin_id FROM password_resets WHERE token_hash=$1 AND expires>now()", hash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		d.audit("", "reset_rejected", peerIP(r))
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	password, err := bcrypt.GenerateFromPassword([]byte(s.Password), 12)
	if internal(w, err) {
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if !d.networkCheck(w, r, tx, "", id) {
		return
	}
	// With the tenant locked, lock the account and consume the latest link once.
	var active string
	err = tx.QueryRow("SELECT id FROM admins WHERE id=$1 AND NOT disabled FOR UPDATE", id).Scan(&active)
	if err == nil {
		err = tx.QueryRow("DELETE FROM password_resets WHERE admin_id=$1 AND token_hash=$2 AND expires>clock_timestamp() RETURNING admin_id", id, hash).Scan(&active)
	}
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	if _, err = tx.Exec("UPDATE admins SET password=$2,email_fallback_since=NULL WHERE id=$1", id, password); internal(w, err) {
		return
	}
	for _, q := range []string{"DELETE FROM console_sessions WHERE admin_id=$1", "DELETE FROM trusted_browsers WHERE admin_id=$1"} {
		if _, err = tx.Exec(q, id); internal(w, err) {
			return
		}
	}
	if internal(w, tx.Commit()) {
		return
	}
	d.audit(id, "password_reset", peerIP(r))
	w.WriteHeader(204)
}

// Codes contain 128 random bits each. Retain only account-bound digests.
func backupDigest(id, code string) []byte {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
	return digest([]byte("backup:" + id + ":" + normalized))
}

func (d directory) backupCodes(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if !p.Recent {
		w.WriteHeader(403)
		return
	}
	if !d.accounts.allow("backup:"+p.ID, 3) {
		w.WriteHeader(429)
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
	if _, err = tx.Exec("DELETE FROM backup_codes WHERE admin_id=$1", p.ID); internal(w, err) {
		return
	}
	codes := make([]string, 10)
	for i := range codes {
		raw := rand.Text()
		codes[i] = strings.Join([]string{raw[:5], raw[5:10], raw[10:15], raw[15:20], raw[20:]}, "-")
		if _, err = tx.Exec("INSERT INTO backup_codes(admin_id,code_hash) VALUES($1,$2)", p.ID, backupDigest(p.ID, raw)); internal(w, err) {
			return
		}
	}
	if internal(w, tx.Commit()) {
		return
	}
	d.audit(p.ID, "backup_generated", peerIP(r))
	reply(w, codes)
}

// A mailbox cannot grant itself access as a second factor. Only a recent
// authenticator-app login may change this setting for the current account.
func (d directory) setEmailFallback(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	action := r.PathValue("action")
	enable := action == "enable"
	if !enable && action != "disable" {
		w.WriteHeader(404)
		return
	}
	if !p.CanSetEmailFallback || (enable && d.accounts.mail == nil) {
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
	res, err := tx.Exec(`UPDATE admins SET email_fallback_since=CASE WHEN $1 THEN clock_timestamp() END
 WHERE id=$2 AND tenant=$3 AND NOT disabled AND email IS NOT NULL AND otp IS NOT NULL
 AND (email_fallback_since IS NULL)=$1 AND EXISTS(
 SELECT 1 FROM console_sessions WHERE token_hash=$4 AND admin_id=$2 AND method='totp'
 AND created>clock_timestamp()-interval '5 minutes' AND expires>clock_timestamp())`,
		enable, p.ID, tenant, sessionHash(r))
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(403)
		return
	}
	if !enable {
		_, err = tx.Exec("DELETE FROM console_sessions WHERE admin_id=$1 AND method='email_fallback'", p.ID)
	}
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	d.audit(p.ID, "email_fallback_"+action+"d", peerIP(r))
	w.WriteHeader(204)
}
