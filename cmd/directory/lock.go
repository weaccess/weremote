package main

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
)

var logonID = regexp.MustCompile(`^[0-9]{1,10}-[0-9]{1,20}$`)

// Only the enrolled panel can advertise a local service. A hostname is
// never used to bind credentials, even within the same tenant.
func serviceLink(r *http.Request, capable bool, grant string) ([]byte, string, string) {
	fp, err := hex.DecodeString(r.Header.Get("X-WeRemote-Link"))
	logon, instance := r.Header.Get("X-WeRemote-Logon"), r.Header.Get("X-WeRemote-Instance")
	desktop := r.Header.Get("X-WeRemote-Desktop")
	if err != nil || len(fp) != 32 || !capable || grant == "" || !logonID.MatchString(logon) ||
		!logonID.MatchString(instance) || (desktop != "open" && desktop != "locked") {
		return nil, "", ""
	}
	return fp, logon, instance
}

// A machine certificate may only claim its own panel's currently locked
// console. It never receives the panel's password grant or browser ticket.
func (d directory) lockAvailability(w http.ResponseWriter, r *http.Request) {
	parent, err := hex.DecodeString(r.Header.Get("X-WeRemote-Parent"))
	logon := r.Header.Get("X-WeRemote-Logon")
	if err != nil || len(parent) != 32 || !logonID.MatchString(logon) ||
		r.Header.Get("X-WeRemote-Access") != "paired-v2" || r.Header.Get("X-WeRemote-Capability") != "control-v2" {
		w.WriteHeader(403)
		return
	}
	fp := digest(r.TLS.PeerCertificates[0].Raw)
	var org, id string
	err = d.db.QueryRowContext(r.Context(), `UPDATE devices SET lock_until=now()+interval '5 seconds'
 WHERE fingerprint=$1 AND service_fp=$2 AND lock_logon=$3 AND NOT locked_access
 AND screen_locked AND password_ready AND control_capable AND ready_until>now()
 AND revoked IS NULL AND expires>now()
 RETURNING tenant,CASE WHEN lock_phase='screen' AND decision='approved' AND password_session
 AND decision_until>now() AND EXISTS (SELECT 1`+deviceSession+`) THEN request_id ELSE '' END`, parent, fp, logon).Scan(&org, &id)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	w.Header().Set("X-WeRemote-Access", "paired-v2")
	if id == "" {
		deviceReply(w, org, "", "", false)
		return
	}
	w.Header().Set("X-WeRemote-Grant", hex.EncodeToString(fp))
	deviceReply(w, org, id, "approved", true)
}
