package main

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"regexp"

	"golang.org/x/crypto/bcrypt"
)

var (
	passwordForm = regexp.MustCompile("^[!-~]{14,64}$")
	letter       = regexp.MustCompile("[A-Za-z]")
	digit        = regexp.MustCompile("[0-9]")
)

// This route exists only on the mTLS listener. An empty body removes access.
// Never accept the device password in URLs or include it in errors.
func (d directory) configurePassword(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	secret, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64))
	defer clear(secret)
	if err != nil || len(secret) != 0 && (!passwordForm.Match(secret) || !letter.Match(secret) || !digit.Match(secret)) {
		w.WriteHeader(400)
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	// Authenticate before spending CPU on hashing, then serialize against availability.
	var id string
	fp := digest(r.TLS.PeerCertificates[0].Raw)
	err = tx.QueryRowContext(r.Context(), `SELECT id FROM devices WHERE fingerprint=$1 AND NOT locked_access
      AND revoked IS NULL AND expires>now() AND (ready_until IS NULL OR ready_until<=now()) FOR UPDATE`, fp).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) {
		return
	}
	var hash []byte
	var grant string
	if len(secret) > 0 {
		hash, err = bcrypt.GenerateFromPassword(secret, 12)
		if internal(w, err) {
			return
		}
		grant = randomHex(16)
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE devices SET password_hash=$2,password_grant=nullif($3,''),
      service_fp=NULL,lock_until=NULL,password_ready=false,password_session=false,password_next=NULL WHERE fingerprint=$1`, fp, hash, grant)
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	if grant != "" {
		w.Header().Set("X-WeRemote-Grant", grant)
	}
	w.WriteHeader(204)
}

// Reserve an attempt before checking the password, including across simultaneous
// requests and controller restarts. The subsequent session update checks that
// the same grant, admin session and presence lease are still valid.
func (d directory) checkPassword(w http.ResponseWriter, r *http.Request, tenant string) string {
	secret, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64))
	defer clear(secret)
	if err != nil || !passwordForm.Match(secret) {
		w.WriteHeader(400)
		return ""
	}
	var hash []byte
	var grant string
	err = d.db.QueryRowContext(r.Context(), `UPDATE devices SET password_next=clock_timestamp()+interval '5 seconds'
      WHERE tenant=$1 AND id=$2 AND NOT locked_access AND screen_locked=$4
      AND (NOT screen_locked OR (service_fp IS NOT NULL AND lock_until>now()))
      AND EXISTS (SELECT 1 FROM admins a WHERE a.id=$3 AND `+deviceScope+`)
      AND password_ready AND control_capable AND password_hash IS NOT NULL
      AND password_grant IS NOT NULL AND revoked IS NULL AND expires>now() AND ready_until>now()
      AND (password_next IS NULL OR password_next<=clock_timestamp())
      RETURNING password_hash,password_grant`, tenant, r.PathValue("id"), current(r).ID, r.Header.Get("X-WeRemote-Desktop") == "locked").Scan(&hash, &grant)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return ""
	}
	if internal(w, err) {
		return ""
	}
	if bcrypt.CompareHashAndPassword(hash, secret) != nil {
		w.WriteHeader(403)
		return ""
	}
	return grant
}
