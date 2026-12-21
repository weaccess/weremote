package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"time"
)

// A test approval never authorizes control. Only a separate control request
// returns a one-time browser credential.
var requestID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var confirmation = regexp.MustCompile(`^[0-9]{6}$`)

func (d directory) request(w http.ResponseWriter, r *http.Request, tenant string) {
	ctx := r.Context()
	tx, err := d.db.BeginTx(ctx, nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	// Key rotation cancels old decisions. Don't let an in-flight request
	// authenticated with a retired key create a decision after rotation.
	var slug string
	err = tx.QueryRowContext(ctx, "SELECT slug FROM tenants WHERE slug=$1 AND admin_hash=$2 FOR SHARE", tenant, credential(r)).Scan(&slug)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(401)
		return
	}
	if internal(w, err) {
		return
	}
	id := randomHex(16)
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if internal(w, err) {
		return
	}
	pin := fmt.Sprintf("%06d", n)
	var ticket string
	var hash []byte
	if r.PathValue("kind") == "control" {
		ticket = randomHex(32)
		hash = digest([]byte(ticket))
	}
	var until time.Time
	err = tx.QueryRowContext(ctx, `
 UPDATE devices SET request_id=$3,decision='pending',pin_hash=$4,viewer_hash=$5,control_used=false,
 decision_until=clock_timestamp()+interval '60 seconds'
 WHERE tenant=$1 AND id=$2 AND revoked IS NULL AND expires>clock_timestamp()
 AND ready_until>clock_timestamp() AND ($5::bytea IS NULL OR control_capable)
 AND (decision IS NULL OR decision NOT IN ('approved','pending') OR decision_until<=clock_timestamp())
 RETURNING decision_until`, tenant, r.PathValue("id"), id, digest([]byte(id+pin)), hash).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	reply(w, map[string]any{"id": id, "pin": pin, "until": until, "ticket": ticket})
}

func (d directory) cancel(w http.ResponseWriter, r *http.Request, tenant string) {
	res, err := d.db.ExecContext(r.Context(), `UPDATE devices SET decision='cancelled',pin_hash=NULL
 WHERE tenant=$1 AND id=$2 AND request_id=$3 AND decision IN ('pending','approved')
 AND decision_until>now() AND revoked IS NULL`, tenant, r.PathValue("id"), r.PathValue("request"))
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(404)
		return
	}
	w.WriteHeader(204)
}

// A readiness lease can only be renewed by the certificate holder. A gap
// beyond 20 seconds permanently ends the current decision, even on reconnect.
func (d directory) availability(w http.ResponseWriter, r *http.Request) {
	var org, id, state string
	var control bool
	err := d.db.QueryRowContext(r.Context(), `UPDATE devices SET
 last_seen=now(),control_capable=$2,ready_until=now()+interval '20 seconds',
 decision=CASE WHEN decision IN ('approved','pending') AND
 (ready_until<=now() OR decision_until<=now()) THEN 'expired' ELSE decision END,
 pin_hash=CASE WHEN ready_until>now() AND decision_until>now() THEN pin_hash END
 WHERE fingerprint=$1 AND revoked IS NULL AND expires>now()
 RETURNING tenant,coalesce(request_id,''),coalesce(decision,''),viewer_hash IS NOT NULL`, digest(r.TLS.PeerCertificates[0].Raw), r.Header.Get("X-WeRemote-Capability") == "control-v1").Scan(&org, &id, &state, &control)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	deviceReply(w, org, id, state, control)
}

func deviceReply(w http.ResponseWriter, org, id, state string, control bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-WeRemote-Organization", org)
	if state == "pending" || state == "approved" {
		if control {
			w.Header().Set("X-WeRemote-Mode", "control")
		}
		w.Header().Set("X-WeRemote-Request", id)
		w.Header().Set("X-WeRemote-State", state)
	}
	w.WriteHeader(204)
}

func (d directory) unavailable(w http.ResponseWriter, r *http.Request) {
	res, err := d.db.ExecContext(r.Context(), `UPDATE devices SET ready_until=NULL,last_seen=NULL,pin_hash=NULL,
 decision=CASE WHEN decision IN ('pending','approved') THEN 'cancelled' ELSE decision END
 WHERE fingerprint=$1 AND revoked IS NULL AND expires>now()`, digest(r.TLS.PeerCertificates[0].Raw))
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(403)
		return
	}
	w.WriteHeader(204)
}

func (d directory) decide(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("X-WeRemote-Request")
	pin := r.Header.Get("X-WeRemote-Code")
	approve := r.URL.Path == "/v1/approve"
	if !requestID.MatchString(id) || (approve && !confirmation.MatchString(pin)) {
		w.WriteHeader(400)
		return
	}
	var org, state string
	var control bool
	// Consume the code even on a wrong guess. No approval can survive
	// cancellation, revocation, lease expiry, or a previous decision.
	err := d.db.QueryRowContext(r.Context(), `UPDATE devices SET
 decision=CASE WHEN NOT $3 AND decision='approved' THEN 'withdrawn'
               WHEN $3 AND pin_hash=$4 THEN 'approved' ELSE 'declined' END,
 pin_hash=NULL,decision_until=clock_timestamp()+interval '60 seconds'
 WHERE fingerprint=$1 AND request_id=$2 AND revoked IS NULL
 AND expires>clock_timestamp() AND ready_until>clock_timestamp() AND decision_until>clock_timestamp()
 AND (decision='pending' OR (NOT $3 AND decision='approved'))
 AND (viewer_hash IS NULL OR $5 OR NOT $3) RETURNING tenant,decision,viewer_hash IS NOT NULL`, digest(r.TLS.PeerCertificates[0].Raw), id, approve, digest([]byte(id+pin)), r.Header.Get("X-WeRemote-Capability") == "control-v1").Scan(&org, &state, &control)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) {
		return
	}
	if approve && state != "approved" {
		w.WriteHeader(409)
		return
	}
	deviceReply(w, org, id, state, control)
}
