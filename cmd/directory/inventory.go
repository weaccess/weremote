package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type details struct {
	Alias string `json:"alias"`
	Site  string `json:"site"`
	Group string `json:"group"`
}

func (row *details) normalize() bool {
	for _, field := range []*string{&row.Alias, &row.Site, &row.Group} {
		*field = strings.TrimSpace(*field)
		if utf8.RuneCountInString(*field) > 64 || strings.IndexFunc(*field, unicode.IsControl) != -1 {
			return false
		}
	}
	return true
}

// Older consoles request an unassigned code with an empty POST.
func invitationDetails(w http.ResponseWriter, r *http.Request) (*details, bool) {
	input := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	input.DisallowUnknownFields()
	var row *details
	if err := input.Decode(&row); err == io.EOF {
		return &details{}, true
	} else if err != nil || row == nil || input.Decode(new(any)) != io.EOF || !row.normalize() {
		return nil, false
	}
	return row, true
}

// Only the requested fields are changed. A favorite toggle cannot overwrite
// another administrator's site edit, and vice versa.
func (d directory) updateDevice(w http.ResponseWriter, r *http.Request, tenant string) {
	var patch struct {
		Details  *details `json:"details"`
		Favorite *bool    `json:"favorite"`
	}
	input := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	input.DisallowUnknownFields()
	if input.Decode(&patch) != nil || input.Decode(new(any)) != io.EOF || (patch.Details == nil && patch.Favorite == nil) {
		w.WriteHeader(400)
		return
	}
	var alias, site, group *string
	if row := patch.Details; row != nil {
		alias, site, group = &row.Alias, &row.Site, &row.Group
		if !row.normalize() {
			w.WriteHeader(400)
			return
		}
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(r.Context(), `UPDATE devices SET alias=coalesce($3,alias), site=coalesce($4,site),
        team=coalesce($5,team),favorite=coalesce($6,favorite) WHERE tenant=$1 AND id=$2 AND revoked IS NULL AND (NOT locked_access OR $7)`,
		tenant, r.PathValue("id"), alias, site, group, patch.Favorite, current(r).Owner)
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(404)
		return
	}
	// A move out of scope ends the request in the same commit, even if the
	// device moves back before the next relay check or desktop handoff.
	if patch.Details != nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE devices SET decision='cancelled',pin_hash=NULL
          WHERE tenant=$1 AND id=$2 AND NOT android AND decision IN ('pending','confirming','approved')
          AND NOT EXISTS (SELECT 1`+deviceSession+`)`, tenant, r.PathValue("id"))
		if internal(w, err) {
			return
		}
	}
	if internal(w, tx.Commit()) {
		return
	}
	w.WriteHeader(204)
}

// A connection records the relay opening, not an assurance of a decoded frame.
// Never include grant or session identifiers, codes, clipboard or media here.
func (d directory) history(w http.ResponseWriter, r *http.Request, tenant string) {
	type entry struct {
		Operator string     `json:"operator"`
		Name     string     `json:"name"`
		Started  time.Time  `json:"started"`
		Ended    *time.Time `json:"ended"`
		Active   bool       `json:"active"`
	}
	rows, err := d.db.QueryContext(r.Context(), `SELECT coalesce(operator_name,''),hostname,started,ended,
        coalesce(ended IS NULL AND request_id=request AND decision='approved' AND ready_until>now()
        AND decision_until>now() AND revoked IS NULL AND expires>now(),false)
        FROM connections c JOIN devices d ON d.tenant=c.tenant AND d.id=c.device
        WHERE c.tenant=$1 AND (NOT d.locked_access OR $6) AND ($3<>'technician' OR (d.site=$4 AND d.site<>'' AND ($5='' OR d.team=$5))) AND ($2='' OR c.device=$2) ORDER BY started DESC LIMIT 100`, tenant, r.URL.Query().Get("device"), current(r).Role, current(r).Site, current(r).Group, current(r).Owner)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	records := []entry{}
	for rows.Next() {
		var e entry
		if internal(w, rows.Scan(&e.Operator, &e.Name, &e.Started, &e.Ended, &e.Active)) {
			return
		}
		records = append(records, e)
	}
	if !internal(w, rows.Err()) {
		reply(w, records)
	}
}

// Both callers supply a fixed predicate and bound parameters. Only a
// transition from active to revoked produces an event, including on Android.
func (d directory) revokeDevice(ctx context.Context, predicate string, args ...any) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var tenant, label string
	var android bool
	err = tx.QueryRowContext(ctx, `UPDATE devices SET revoked=now(),android_key=NULL,android_peer=NULL,
        service_fp=NULL,lock_until=NULL,ready_until=NULL,password_hash=NULL,password_grant=NULL,
        password_ready=false,pin_hash=NULL,decision='cancelled'
        WHERE revoked IS NULL AND `+predicate+`
        RETURNING tenant,coalesce(nullif(alias,''),hostname),android`, args...).Scan(&tenant, &label, &android)
	if err != nil {
		return err
	}
	if err = d.queueRemovalNotice(tx, "revoked", tenant, label, android); err != nil {
		return err
	}
	return tx.Commit()
}

// A separate operation after revocation. Lock the exact tenant/device pair
// before deleting its intervention history and enrollment in one transaction.
func (d directory) deleteDevice(w http.ResponseWriter, r *http.Request, tenant string) {
	ctx := r.Context()
	tx, err := d.db.BeginTx(ctx, nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if err = authorizeTx(tx, r, tenant); errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if internal(w, err) {
		return
	}
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM devices
		WHERE tenant=$1 AND id=$2 AND revoked IS NOT NULL AND NOT locked_access FOR UPDATE`,
		tenant, r.PathValue("id")).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if internal(w, err) {
		return
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM connections WHERE tenant=$1 AND device=$2", tenant, id)
	if internal(w, err) {
		return
	}
	var label string
	var android bool
	err = tx.QueryRowContext(ctx, `DELETE FROM devices WHERE tenant=$1 AND id=$2 AND revoked IS NOT NULL
        RETURNING coalesce(nullif(alias,''),hostname),android`, tenant, id).Scan(&label, &android)
	if err == nil {
		err = d.queueRemovalNotice(tx, "deleted", tenant, label, android)
	}
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	d.audit(current(r).ID, "device_deleted", peerIP(r))
	w.WriteHeader(http.StatusNoContent)
}
