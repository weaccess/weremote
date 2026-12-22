package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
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
	var grant string
	if r.PathValue("kind") == "password" {
		grant = d.checkPassword(w, r, tenant)
		if grant == "" {
			return
		}
	}
	ctx := r.Context()
	tx, err := d.db.BeginTx(ctx, nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	// Serialize new requests with account revocation and session termination.
	err = authorizeTx(tx, r, tenant)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(401)
		return
	}
	if internal(w, err) {
		return
	}
	id := randomHex(16)
	var pin, ticket string
	var hash, pinHash []byte
	if r.PathValue("kind") == "control" || grant != "" {
		ticket = randomHex(32)
		hash = digest([]byte(ticket))
	} else {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if internal(w, err) {
			return
		}
		pin = fmt.Sprintf("%06d", n)
		pinHash = digest([]byte(id + pin))
	}
	var until time.Time
	err = tx.QueryRowContext(ctx, `
 UPDATE devices SET console_session=$7,request_id=$3,password_session=($6<>''),decision=CASE WHEN $6<>'' THEN 'approved' ELSE 'pending' END,pin_hash=$4,viewer_hash=$5,control_used=false,
 decision_until=clock_timestamp()+interval '60 seconds'
 WHERE tenant=$1 AND id=$2 AND revoked IS NULL AND expires>clock_timestamp()
 AND EXISTS (SELECT 1 FROM admins a WHERE a.id=$8 AND NOT a.disabled AND a.tenant=devices.tenant
 AND (a.role<>'technician' OR (devices.site=a.scope_site AND devices.site<>'' AND (a.scope_team='' OR devices.team=a.scope_team))))
 AND ready_until>clock_timestamp() AND ($5::bytea IS NULL OR control_capable)
 AND (NOT locked_access OR ($6<>'' AND $9))
 AND ($6='' OR (password_ready AND password_grant=$6))
 AND (decision IS NULL OR decision NOT IN ('pending','confirming','approved') OR decision_until<=clock_timestamp())
 RETURNING decision_until`, tenant, r.PathValue("id"), id, pinHash, hash, grant, sessionHash(r), current(r).ID, canOpenLock(r)).Scan(&until)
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
 WHERE tenant=$1 AND id=$2 AND request_id=$3 AND decision IN ('pending','confirming','approved')
 AND decision_until>now() AND revoked IS NULL AND ($4<>'technician' OR console_session=$5)`, tenant, r.PathValue("id"), r.PathValue("request"), current(r).Role, sessionHash(r))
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
	var authorized string
	grant := r.Header.Get("X-WeRemote-Grant")
	if !requestID.MatchString(grant) {
		grant = ""
	}
	err := d.db.QueryRowContext(r.Context(), `UPDATE devices SET
 password_ready=coalesce($2 AND password_grant=$3 AND password_hash IS NOT NULL,false),
 client_revision=$4,last_seen=now(),control_capable=$2,ready_until=now()+interval '20 seconds',
 decision=CASE WHEN decision IN ('pending','confirming','approved') AND
 (ready_until<=now() OR decision_until<=now() OR
    (password_session AND (NOT $2 OR password_grant IS DISTINCT FROM $3))) THEN 'expired' ELSE decision END,
 decision_until=CASE WHEN decision='approved' AND control_used AND ready_until>now()
    AND decision_until>now() THEN now()+interval '30 seconds' ELSE decision_until END,
 pin_hash=CASE WHEN ready_until>now() AND decision_until>now() THEN pin_hash END
 WHERE fingerprint=$1 AND locked_access=$5 AND revoked IS NULL AND expires>now()
 RETURNING tenant,coalesce(request_id,''),coalesce(decision,''),viewer_hash IS NOT NULL,
 CASE WHEN password_session AND password_ready AND decision='approved' THEN password_grant ELSE '' END`,
		digest(r.TLS.PeerCertificates[0].Raw), r.Header.Get("X-WeRemote-Capability") == "control-v2", grant, clientRevision(r), lockClient(r)).Scan(&org, &id, &state, &control, &authorized)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	if lockClient(r) {
		w.Header().Set("X-WeRemote-Access", "locked-v1")
	}
	if authorized != "" {
		w.Header().Set("X-WeRemote-Grant", authorized)
	}
	deviceReply(w, org, id, state, control)
}

func deviceReply(w http.ResponseWriter, org, id, state string, control bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-WeRemote-Organization", org)
	if state == "pending" || state == "confirming" || state == "approved" {
		if control {
			w.Header().Set("X-WeRemote-Mode", "control")
		}
		w.Header().Set("X-WeRemote-Request", id)
		w.Header().Set("X-WeRemote-State", state)
	}
	w.WriteHeader(204)
}

func (d directory) unavailable(w http.ResponseWriter, r *http.Request) {
	res, err := d.db.ExecContext(r.Context(), `UPDATE devices SET ready_until=NULL,password_ready=false,last_seen=NULL,pin_hash=NULL,
 decision=CASE WHEN decision IN ('pending','confirming','approved') THEN 'cancelled' ELSE decision END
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
 decision=CASE WHEN NOT $3 AND decision IN ('confirming','approved') THEN 'withdrawn'
               WHEN $3 AND pin_hash=$4 THEN 'approved' ELSE 'declined' END,
 pin_hash=NULL,decision_until=clock_timestamp()+interval '60 seconds'
 WHERE fingerprint=$1 AND request_id=$2 AND revoked IS NULL
 AND expires>clock_timestamp() AND ready_until>clock_timestamp() AND decision_until>clock_timestamp()
 AND (decision='pending' OR (NOT $3 AND decision IN ('confirming','approved')))
 AND (viewer_hash IS NULL OR NOT $3) RETURNING tenant,decision,viewer_hash IS NOT NULL`, digest(r.TLS.PeerCertificates[0].Raw), id, approve, digest([]byte(id+pin))).Scan(&org, &state, &control)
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

// A local click registers a fresh proof. No screen data is exchanged yet.
func (d directory) share(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("X-WeRemote-Request")
	proof, err := hex.DecodeString(r.Header.Get("X-WeRemote-Code-Hash"))
	if !requestID.MatchString(id) || err != nil || len(proof) != 32 || r.Header.Get("X-WeRemote-Capability") != "control-v2" {
		w.WriteHeader(400)
		return
	}
	var org string
	err = d.db.QueryRowContext(r.Context(), `UPDATE devices SET decision='confirming', pin_hash=$3,
 decision_until=clock_timestamp()+interval '60 seconds'
 WHERE fingerprint=$1 AND request_id=$2 AND revoked IS NULL AND expires>clock_timestamp()
 AND ready_until>clock_timestamp() AND decision_until>clock_timestamp() AND decision='pending'
 AND control_capable AND viewer_hash IS NOT NULL AND pin_hash IS NULL
 RETURNING tenant`, digest(r.TLS.PeerCertificates[0].Raw), id, proof).Scan(&org)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if !internal(w, err) {
		deviceReply(w, org, id, "confirming", true)
	}
}

var directCode = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{6}$`)

// The ticket binds the single attempt to the originating browser. An old test
// PIN, another tenant or a different device cannot unlock this session.
func (d directory) unlock(w http.ResponseWriter, r *http.Request, tenant string) {
	id := r.PathValue("request")
	code := r.Header.Get("X-WeRemote-Code")
	ticket := r.Header.Get("X-WeRemote-Viewer")
	if !requestID.MatchString(id) || !tokenRE.MatchString(ticket) || !directCode.MatchString(code) {
		w.WriteHeader(400)
		return
	}
	var state string
	err := d.db.QueryRowContext(r.Context(), `UPDATE devices SET
 decision=CASE WHEN pin_hash=$5 THEN 'approved' ELSE 'invalid' END, pin_hash=NULL,
 decision_until=clock_timestamp()+interval '60 seconds'
 WHERE tenant=$1 AND id=$2 AND request_id=$3 AND viewer_hash=$4 AND console_session=$6 AND decision='confirming'
 AND NOT control_used AND revoked IS NULL AND expires>clock_timestamp()
 AND ready_until>clock_timestamp() AND decision_until>clock_timestamp()
 RETURNING decision`, tenant, r.PathValue("id"), id, digest([]byte(ticket)), digest([]byte(id+code)), sessionHash(r)).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) {
		return
	}
	reply(w, map[string]string{"decision": state})
}
