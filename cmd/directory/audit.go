package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

// Record the TCP peer only. No submitted login, password, URL or headers.
func peerIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return ""
}

func (d directory) audit(id, event, ip string) {
	if event == "signin_limited" || event == "auth_limited" {
		serviceCounters.limited.Add(1)
	}
	if event == "signin_failed" || event == "mfa_failed" || event == "backup_failed" {
		serviceCounters.signins.Add(1)
		if d.shared != nil && d.shared.guard != nil {
			d.shared.guard.passwordState(ip, true, time.Now())
		}
	}
	log.Printf("security event=%s account=%s ip=%s", event, id, ip)
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := d.db.ExecContext(ctx, "INSERT INTO security_events(admin_id,event,ip) VALUES ($1,$2,NULLIF($3,'')::inet)", id, event, ip); err != nil {
		log.Printf("security journal unavailable (%T)", err)
	}
}

func (d directory) cleanupSecurity() {
	for {
		d.alerts.prune(time.Now())
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		for _, q := range []string{
			"DELETE FROM android_downloads WHERE expires<=now()",
			"DELETE FROM android_invitations WHERE expires<=now()",
			"DELETE FROM security_events WHERE occurred < now()-interval '30 days'",
			"DELETE FROM password_resets WHERE expires<=now()",
			"DELETE FROM signin_limits WHERE expires<=now()",
			"DELETE FROM mail_limits WHERE started<=now()-interval '1 hour'",
			"DELETE FROM member_notices WHERE activated < now()-interval '24 hours'",
			"DELETE FROM signup_notices WHERE created < now()-interval '24 hours'",
			"DELETE FROM device_notices WHERE created < now()-interval '24 hours'",
			"DELETE FROM removal_notices WHERE created < now()-interval '24 hours'",
		} {
			if _, err := d.db.ExecContext(ctx, q); err != nil {
				log.Printf("security cleanup error (%T)", err)
			}
		}
		cancel()
		time.Sleep(time.Hour)
	}
}

func (d directory) events(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	rows, err := d.db.QueryContext(r.Context(), `SELECT e.occurred,coalesce(a.email,a.login),e.event,coalesce(host(e.ip),'')
 FROM security_events e JOIN admins a ON a.id=e.admin_id
 WHERE a.tenant=$1 AND (a.id=$2 OR $3) AND e.occurred>now()-interval '30 days'
 ORDER BY e.id DESC LIMIT 50`, tenant, p.ID, p.Owner)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	type entry struct {
		At      time.Time `json:"at"`
		Account string    `json:"account"`
		Event   string    `json:"event"`
		IP      string    `json:"ip"`
	}
	list := []entry{}
	for rows.Next() {
		var e entry
		if internal(w, rows.Scan(&e.At, &e.Account, &e.Event, &e.IP)) {
			return
		}
		list = append(list, e)
	}
	if !internal(w, rows.Err()) {
		reply(w, list)
	}
}

// Bound sustained attempts per account and source across controller restarts.
// Use the same query for existing and unknown accounts before verifying bcrypt.
func (d directory) allowPassword(w http.ResponseWriter, r *http.Request, key string) bool {
	ip := peerIP(r)
	if d.accounts.allow("login:"+key, 5) && d.accounts.allow("password-ip:"+ip, 30) {
		var count int
		err := d.db.QueryRowContext(r.Context(), `INSERT INTO signin_limits(bucket) VALUES($1)
   ON CONFLICT(bucket) DO UPDATE SET
   attempts=CASE WHEN signin_limits.expires<=now() THEN 1 ELSE signin_limits.attempts+1 END,
   expires=CASE WHEN signin_limits.expires<=now() THEN excluded.expires ELSE signin_limits.expires END
   WHERE signin_limits.attempts<15 OR signin_limits.expires<=now() RETURNING attempts`, digest([]byte(ip+"\x00"+key))).Scan(&count)
		if err == nil {
			return true
		}
		if !errors.Is(err, sql.ErrNoRows) {
			internal(w, err)
			return false
		}
	}
	d.audit("", "signin_limited", ip)
	w.WriteHeader(429)
	return false
}
