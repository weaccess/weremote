package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/lib/pq"
)

const maxNetworks = 64

// Match TCP peers only. Prefixes must be canonical: silently masking host
// bits could expose a wider network than the administrator expected.
func networkRule(text string, ip netip.Addr) (canonical string, matches bool) {
	text = strings.TrimSpace(text)
	if p, err := netip.ParsePrefix(text); err == nil {
		if p.Bits() == 0 || p != p.Masked() || p.Addr().Is4In6() {
			return "", false
		}
		return p.String(), p.Contains(ip)
	}
	parse := func(s string) netip.Addr {
		addr, err := netip.ParseAddr(strings.TrimSpace(s))
		if err != nil || addr.Zone() != "" || addr.Is4In6() {
			return netip.Addr{}
		}
		return addr
	}
	start, end, interval := strings.Cut(text, "-")
	low := parse(start)
	if !low.IsValid() {
		return "", false
	}
	if !interval {
		return low.String(), low == ip
	}
	high := parse(end)
	if !high.IsValid() || low.BitLen() != high.BitLen() || low.Compare(high) > 0 || (low.IsUnspecified() && !high.Next().IsValid()) {
		return "", false
	}
	return low.String() + "-" + high.String(), low.BitLen() == ip.BitLen() && low.Compare(ip) <= 0 && ip.Compare(high) <= 0
}

func networkAllows(entries []string, peer string) bool {
	if len(entries) == 0 {
		return true
	}
	ip, err := netip.ParseAddr(peer)
	if err != nil || ip.Zone() != "" {
		return false
	}
	allowed := false
	for _, entry := range entries {
		rule, match := networkRule(entry, ip.Unmap())
		if rule == "" {
			return false
		}
		allowed = allowed || match
	}
	return allowed
}

func (d directory) networkRejected(w http.ResponseWriter, r *http.Request, id string, status int) {
	if d.accounts.allow("network-denied:"+id, 6) {
		d.audit(id, "network_denied", peerIP(r))
	}
	w.Header().Set("X-WeRemote-Denied", "network")
	w.WriteHeader(status)
}

// Check after identifying an account, before issuing a factor or showing
// invitation details. During session creation the shared tenant lock excludes
// a concurrent policy change until the session is visible for revocation.
func (d directory) networkCheck(w http.ResponseWriter, r *http.Request, tx *sql.Tx, tenant, id string) bool {
	const query = `SELECT console_networks,slug,session_license,license_revision,
 EXISTS(SELECT 1 FROM admins a WHERE a.id=$2 AND a.tenant=tenants.slug AND a.owner AND NOT a.disabled) FROM tenants
 WHERE slug=COALESCE(NULLIF($1,''),(SELECT tenant FROM admins WHERE id=$2 AND NOT disabled))`
	var row *sql.Row
	if tx == nil {
		row = d.db.QueryRowContext(r.Context(), query, tenant, id)
	} else {
		row = tx.QueryRowContext(r.Context(), query+" FOR SHARE", tenant, id)
	}
	var networks pq.StringArray
	var p principal
	err := row.Scan(&networks, &p.Tenant, &p.License, &p.LicenseRevision, &p.Owner)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(401)
		return false
	}
	if internal(w, err) {
		return false
	}
	// All password, passkey and second-factor flows pass here. Recheck
	// under the tenant lock immediately before creating a browser session.
	if id != "" && !p.Owner && !d.limits.teamEnabled(p) {
		w.Header().Set("X-WeRemote-Denied", "license")
		w.WriteHeader(http.StatusForbidden)
		return false
	}
	if networkAllows(networks, peerIP(r)) {
		return true
	}
	if tx != nil {
		tx.Rollback()
	}
	d.networkRejected(w, r, id, 403)
	return false
}

type networkChange struct {
	Enabled *bool    `json:"enabled"`
	Entries []string `json:"entries"`
	Version *int64   `json:"version"`
}

func (change networkChange) normalize(ip netip.Addr) ([]string, bool) {
	if change.Enabled == nil || change.Version == nil || *change.Version < 0 || change.Entries == nil || *change.Enabled != (len(change.Entries) > 0) || len(change.Entries) > maxNetworks {
		return nil, false
	}
	entries := make([]string, 0, len(change.Entries))
	for _, line := range change.Entries {
		rule, _ := networkRule(line, ip)
		if rule == "" {
			return nil, false
		}
		if !slices.Contains(entries, rule) {
			entries = append(entries, rule)
		}
	}
	slices.Sort(entries)
	return entries, true
}

func (d directory) networks(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	ip := peerIP(r)
	addr, err := netip.ParseAddr(ip)
	if p.Role != "admin" || err != nil {
		w.WriteHeader(403)
		return
	}
	if r.Method == "GET" {
		reply(w, map[string]any{"ip": ip, "entries": p.Networks, "version": p.NetworkVersion, "recent": p.Recent})
		return
	}
	if !p.Recent {
		w.WriteHeader(403)
		return
	}
	var change networkChange
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12288))
	dec.DisallowUnknownFields()
	if dec.Decode(&change) != nil || dec.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return
	}
	entries, ok := change.normalize(addr)
	if !ok {
		w.WriteHeader(400)
		return
	}
	if !networkAllows(entries, ip) {
		w.WriteHeader(422)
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
	var version int64
	var fresh bool
	err = tx.QueryRowContext(r.Context(), `SELECT (SELECT network_version FROM tenants WHERE slug=a.tenant),
 a.role='admin' AND s.method IN ('totp','email','backup') AND s.created>clock_timestamp()-interval '5 minutes'`+validSession+` AND a.tenant=$2`, sessionHash(r), tenant).Scan(&version, &fresh)
	if internal(w, err) {
		return
	}
	if !fresh {
		w.WriteHeader(403)
		return
	}
	if *change.Version != version || version != p.NetworkVersion {
		w.WriteHeader(409)
		return
	}
	if slices.Equal(entries, []string(p.Networks)) {
		reply(w, map[string]bool{"changed": false})
		return
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE tenants SET console_networks=$1,network_version=network_version+1 WHERE slug=$2`, pq.Array(entries), tenant)
	if internal(w, err) {
		return
	}
	// Terminate existing sessions (including the editor) so previously
	// authorized streams and remembered browsers cannot outlive this change.
	for _, q := range []string{
		"DELETE FROM trusted_browsers WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
		"DELETE FROM console_sessions WHERE admin_id IN (SELECT id FROM admins WHERE tenant=$1)",
	} {
		if _, err = tx.ExecContext(r.Context(), q, tenant); internal(w, err) {
			return
		}
	}
	event := "network_updated"
	if len(entries) == 0 {
		event = "network_disabled"
	}
	_, err = tx.ExecContext(r.Context(), "INSERT INTO security_events(admin_id,event,ip) VALUES ($1,$2,$3::inet)", p.ID, event, ip)
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	setCookie(w, "", -1)
	reply(w, map[string]bool{"changed": true})
}
