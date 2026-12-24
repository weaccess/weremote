package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/weaccess/weremote/internal/license"
)

type sessionLimits struct {
	server, tenant, user int
	public               ed25519.PublicKey
	required             bool
	origin               string
}

func loadLimits(origin string) (sessionLimits, error) {
	cfg := sessionLimits{server: 50, tenant: 10, user: 3, origin: origin}
	for name, field := range map[string]*int{"DIRECTORY_MAX_SESSIONS": &cfg.server, "DIRECTORY_MAX_ORG_SESSIONS": &cfg.tenant, "DIRECTORY_MAX_USER_SESSIONS": &cfg.user} {
		if s := os.Getenv(name); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n <= 0 || n > license.MaxSessions {
				return cfg, fmt.Errorf("invalid %s", name)
			}
			*field = n
		}
	}
	if s := os.Getenv("DIRECTORY_LICENSE_PUBLIC_KEY"); s != "" {
		key, err := license.PublicKey(s)
		if err != nil {
			return cfg, errors.New("invalid DIRECTORY_LICENSE_PUBLIC_KEY")
		}
		cfg.public = key
	}
	switch os.Getenv("DIRECTORY_LICENSE_REQUIRED") {
	case "", "false":
	case "true":
		if len(cfg.public) == 0 {
			return cfg, errors.New("DIRECTORY_LICENSE_REQUIRED needs a public key")
		}
		cfg.required = true
	default:
		return cfg, errors.New("invalid DIRECTORY_LICENSE_REQUIRED")
	}
	return cfg, nil
}

const freeDeviceLimit = 10

type usage struct {
	UserLimit   int    `json:"userLimit,omitempty"`
	Users       int    `json:"users,omitempty"`
	DeviceLimit int    `json:"deviceLimit,omitempty"`
	Devices     int    `json:"devices"`
	Used        int    `json:"used"`
	Limit       int    `json:"limit"`
	Mine        int    `json:"mine"`
	PerUser     int    `json:"perUser"`
	Status      string `json:"status"`
	Revision    int64  `json:"revision"`
	Expires     int64  `json:"expires,omitempty"`
	CanImport   bool   `json:"canImport,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

func (cfg sessionLimits) entitlement(p principal, now time.Time) usage {
	u := usage{UserLimit: 1, DeviceLimit: freeDeviceLimit, Limit: min(cfg.tenant, cfg.server), Status: "default", Revision: p.LicenseRevision, CanImport: len(cfg.public) > 0 && p.Role == "admin"}
	u.PerUser = min(cfg.user, u.Limit)
	if p.License == "" && p.LicenseRevision == 0 && !cfg.required {
		// One shared free seat, irrespective of operator, site or platform.
		u.Limit, u.PerUser = 1, 1
		return u
	}
	t, err := license.Verify(cfg.public, p.License, p.Tenant, cfg.origin, now)
	if err == nil && t.Revision == p.LicenseRevision {
		u.Status = "licensed"
		u.UserLimit, u.DeviceLimit = t.Users, t.Devices
		u.Limit = min(t.Sessions, u.Limit)
		u.PerUser = min(t.PerUser, u.PerUser, u.Limit)
		u.Expires = t.Expires
		return u
	}
	u.Status = "invalid"
	if p.License == "" && p.LicenseRevision == 0 {
		u.Status = "required"
	}
	if errors.Is(err, license.ErrExpired) && t.Revision == p.LicenseRevision {
		u.Status = "expired"
		if t.Devices > 0 {
			u.DeviceLimit = min(t.Devices, freeDeviceLimit)
		}
		u.Expires = t.Expires
	}
	u.Reason = "quota_license"
	u.Limit, u.PerUser = 0, 0
	return u
}

// Only a valid license for this particular organization and origin unlocks
// additional users. The owner keeps access to renew a license.
func (cfg sessionLimits) teamEnabled(p principal) bool {
	return cfg.entitlement(p, time.Now()).Status == "licensed"
}

const countUsers = "SELECT count(*) FROM admins WHERE tenant=$1 AND NOT disabled"
const countDevices = `SELECT count(*) FROM devices
 WHERE tenant=$1 AND NOT locked_access AND revoked IS NULL AND expires>statement_timestamp()`

var errUserLimit = errors.New("user limit reached")

// Take the same tenant lock as license import and read the terms again.
// Under READ COMMITTED, a subsequent count sees the last successful signup.
func (d directory) lockedEntitlement(tx *sql.Tx, tenant string) (usage, error) {
	var p principal
	err := tx.QueryRow("SELECT slug,session_license,license_revision FROM tenants WHERE slug=$1 FOR UPDATE", tenant).Scan(&p.Tenant, &p.License, &p.LicenseRevision)
	if err != nil {
		return usage{}, err
	}
	return d.limits.entitlement(p, time.Now()), nil
}

// Invitations don't reserve accounts. Check here both before sending the
// invitation and before consuming the link and inserting the new account.
func (d directory) teamInTransaction(tx *sql.Tx, tenant string) error {
	u, err := d.lockedEntitlement(tx, tenant)
	if err != nil {
		return err
	}
	if u.Status != "licensed" {
		return sql.ErrNoRows
	}
	if u.UserLimit != 0 {
		var count int
		if err := tx.QueryRow(countUsers, tenant).Scan(&count); err != nil {
			return err
		}
		if count >= u.UserLimit {
			return errUserLimit
		}
	}
	return nil
}

func (d directory) inviteDeviceSlot(w http.ResponseWriter, r *http.Request, tx *sql.Tx, tenant string) bool {
	u, err := d.lockedEntitlement(tx, tenant)
	return !internal(w, err) && deviceSlot(w, r, tx, tenant, u.DeviceLimit)
}

// A pending code never reserves a device. Check both at issuance and again
// at redemption, always under the tenant lock. Counting in a separate
// statement after FOR UPDATE sees the preceding winner at READ COMMITTED.
func deviceSlot(w http.ResponseWriter, r *http.Request, tx *sql.Tx, tenant string, limit int) bool {
	if limit == 0 {
		return true
	}
	var count int
	err := tx.QueryRowContext(r.Context(), countDevices, tenant).Scan(&count)
	if internal(w, err) {
		return false
	}
	if count >= limit {
		rejectLimit(w, "quota_devices")
		return false
	}
	return true
}

// Both clients lock the same tenant before touching an invitation row.
// Its scope comes exclusively from the opaque code. Each client still
// revalidates and consumes that code in the same transaction as the insert.
func (d directory) claimDeviceSlot(w http.ResponseWriter, r *http.Request, tx *sql.Tx, token []byte, android bool) bool {
	const tenant = `SELECT slug,session_license,license_revision FROM tenants WHERE slug=`
	query := tenant + `(SELECT tenant FROM invitations WHERE token_hash=$1 AND NOT locked_access AND expires>clock_timestamp()) FOR UPDATE`
	if android {
		query = tenant + `(SELECT tenant FROM android_invitations WHERE token_hash=$1 AND expires>clock_timestamp()) FOR UPDATE`
	}
	var p principal
	err := tx.QueryRowContext(r.Context(), query, token).Scan(&p.Tenant, &p.License, &p.LicenseRevision)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	if internal(w, err) {
		return false
	}
	return deviceSlot(w, r, tx, p.Tenant, d.limits.entitlement(p, time.Now()).DeviceLimit)
}

// All channels share a single atomic admission decision. No IP, organization
// name, user ID or session count supplied by a client can select a budget.
type reservations struct {
	mu   sync.Mutex
	live map[string]*reservation
}
type reservation struct {
	id, tenant, account string
	token               []byte
	handover            bool
}

func (s *reservations) statusLocked(cfg sessionLimits, p principal) usage {
	u := cfg.entitlement(p, time.Now())
	for _, r := range s.live {
		if r.tenant == p.Tenant {
			u.Used++
			if r.account == p.ID {
				u.Mine++
			}
		}
	}
	switch {
	case u.Reason != "":
	case len(s.live) >= cfg.server:
		u.Reason = "quota_server"
	case u.Used >= u.Limit:
		u.Reason = "quota_tenant"
	case u.Mine >= u.PerUser:
		u.Reason = "quota_user"
	}
	return u
}

func (s *reservations) status(cfg sessionLimits, p principal) usage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked(cfg, p)
}

func (s *reservations) reserve(cfg sessionLimits, p principal, id string, token []byte, resume bool) (*reservation, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live == nil {
		s.live = make(map[string]*reservation)
	}
	if p.ID == "" || p.Tenant == "" {
		return nil, "unavailable"
	}
	if old := s.live[id]; old != nil {
		// Lock screen and desktop are two transports for the same intervention.
		if !resume || !old.handover || old.account != p.ID || old.tenant != p.Tenant || !bytes.Equal(old.token, token) {
			return nil, "unavailable"
		}
	} else if reason := s.statusLocked(cfg, p).Reason; reason != "" {
		return nil, reason
	}
	slot := &reservation{id: id, tenant: p.Tenant, account: p.ID, token: token}
	s.live[id] = slot
	return slot, ""
}

func (s *reservations) release(r *reservation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.live[r.id] == r {
		delete(s.live, r.id)
	}
}

func (s *reservations) transfer(r *reservation) {
	s.mu.Lock()
	r.handover = true
	s.mu.Unlock()
	// The database enforces the five-second desktop grant. Never let a timer
	// for the original relay evict its replacement.
	time.AfterFunc(6*time.Second, func() { s.release(r) })
}

// Read the authoritative session and entitlement together under a tenant
// lock. A renewal cannot race a new booking using stale terms.
func (d directory) admit(ctx context.Context, id string, token []byte, resume bool) (*reservation, string) {
	var p principal
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "unavailable"
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT a.id,a.owner,t.slug,t.session_license,t.license_revision FROM tenants t
    JOIN admins a ON a.tenant=t.slug JOIN console_sessions s ON s.admin_id=a.id
    WHERE s.token_hash=$1 AND s.expires>clock_timestamp() AND NOT a.disabled FOR SHARE OF t,s,a`, token).
		Scan(&p.ID, &p.Owner, &p.Tenant, &p.License, &p.LicenseRevision)
	if err != nil {
		return nil, "unavailable"
	}
	if !p.Owner && !d.limits.teamEnabled(p) {
		return nil, "quota_license"
	}
	return d.pilot.seats.reserve(d.limits, p, id, token, resume)
}

func rejectLimit(w http.ResponseWriter, reason string) bool {
	if reason == "" {
		return false
	}
	w.Header().Set("X-WeRemote-Limit", reason)
	w.WriteHeader(http.StatusConflict)
	return true
}

func (d directory) activateLicense(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if p.Role != "admin" || !p.Recent || len(d.limits.public) == 0 {
		w.WriteHeader(403)
		return
	}
	in, ok := readSignIn(w, r)
	if !ok {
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
	terms, err := license.Verify(d.limits.public, in.Token, tenant, d.limits.origin, time.Now())
	if err != nil {
		tx.Rollback()
		d.audit(p.ID, "license_rejected", peerIP(r))
		w.WriteHeader(400)
		return
	}
	var revision int64
	err = tx.QueryRowContext(r.Context(), `UPDATE tenants SET session_license=$1,license_revision=$2
  WHERE slug=$3 AND license_revision<$2
    AND NOT EXISTS(SELECT 1 FROM retired_grants WHERE grant_hash=$4 AND revision>=$2)
  RETURNING license_revision`, in.Token, terms.Revision, tenant, digest([]byte("license:"+tenant))).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) {
		return
	}
	// The UPDATE above is provisional. Refuse an undersized contract without
	// replacing the current revision, disabling accounts or revoking devices.
	for _, check := range []struct {
		limit         int
		query, reason string
	}{
		{terms.Users, countUsers, "quota_users"}, {terms.Devices, countDevices, "quota_devices"},
	} {
		if check.limit == 0 {
			continue
		}
		var n int
		if internal(w, tx.QueryRowContext(r.Context(), check.query, tenant).Scan(&n)) {
			return
		}
		if n > check.limit {
			tx.Rollback()
			d.audit(p.ID, "license_rejected", peerIP(r))
			rejectLimit(w, check.reason)
			return
		}
	}
	_, err = tx.ExecContext(r.Context(), "INSERT INTO security_events(admin_id,event,ip) VALUES($1,'license_activated',NULLIF($2,'')::inet)", p.ID, peerIP(r))
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	w.WriteHeader(204)
}

// A controller upgrade must not leave secondary session cookies from the
// previous free plan usable (including old Android download grants).
// Run before accepting requests. Never delete an account or revoke a device.
func (d directory) retireTeamSessions() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT slug,session_license,license_revision FROM tenants t WHERE
 EXISTS(SELECT 1 FROM admins a WHERE a.tenant=t.slug AND NOT a.owner AND NOT a.disabled) FOR SHARE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var blocked []string
	for rows.Next() {
		var p principal
		if err := rows.Scan(&p.Tenant, &p.License, &p.LicenseRevision); err != nil {
			return err
		}
		if !d.limits.teamEnabled(p) {
			blocked = append(blocked, p.Tenant)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, tenant := range blocked {
		for _, q := range []string{
			"DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1 AND NOT owner)",
			"DELETE FROM trusted_browsers WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1 AND NOT owner)",
		} {
			if _, err := tx.ExecContext(ctx, q, tenant); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
