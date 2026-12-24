package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// Private to the container's network namespace. The public HTTP routers never
// mount this handler. No tenant names, identifiers, IPs, e-mails or credentials.
const opsAddr = "127.0.0.1:8898"

var serviceCounters struct{ signins, limited, smtp, firebase, rx, tx atomic.Uint64 }
var boot = time.Now().Unix()

// Count encrypted bytes for the shared port, including TURN and agent traffic.
type wireConn struct{ net.Conn }

func (c wireConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	serviceCounters.rx.Add(uint64(n))
	return n, err
}
func (c wireConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	serviceCounters.tx.Add(uint64(n))
	return n, err
}

func (d directory) metrics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	var tenants, users, logged, online, devices, lackingOwner int
	err := d.db.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM tenants),
 (SELECT count(*) FROM tenants t WHERE (SELECT count(*) FROM admins a WHERE a.tenant=t.slug AND NOT a.disabled AND a.owner)<>1),
 (SELECT count(*) FROM admins WHERE NOT disabled),
 (SELECT count(DISTINCT admin_id) FROM console_sessions WHERE expires>now()),
 count(*) FILTER(WHERE CASE WHEN android THEN ready_until>now() ELSE NOT disconnected AND last_seen>now()-interval '45 seconds' END),
 count(*) FROM devices WHERE revoked IS NULL AND expires>now() AND NOT locked_access`).Scan(&tenants, &lackingOwner, &users, &logged, &online, &devices)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	d.pilot.seats.mu.Lock()
	live := len(d.pilot.seats.live)
	d.pilot.seats.mu.Unlock()
	var refused uint64
	mode := "private"
	if d.shared != nil {
		mode = "restricted"
		if d.shared.guard != nil {
			mode = "public"
			refused = d.shared.guard.denied.Load()
		}
	}
	reply(w, map[string]any{
		"rx_bytes": serviceCounters.rx.Load(), "tx_bytes": serviceCounters.tx.Load(),
		"boot": boot, "access": mode, "signup": d.accounts.policy.Signup,
		"tenants": tenants, "owner_anomalies": lackingOwner,
		"users": users, "logged_in": logged, "devices": devices, "online": online,
		"sessions": live, "capacity": d.limits.server,
		"denied":          refused + serviceCounters.limited.Load(),
		"failed_login":    serviceCounters.signins.Load(),
		"smtp_errors":     serviceCounters.smtp.Load(),
		"firebase_errors": serviceCounters.firebase.Load(),
	})
}
func (d directory) serveMetrics() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /metrics", d.metrics)
	if err := server(opsAddr, mux).ListenAndServe(); err != nil {
		log.Printf("local supervision unavailable (%T)", err)
	}
}
func readMetrics() {
	c := http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := c.Get("http://" + opsAddr + "/metrics")
	if err != nil || res.StatusCode != 200 {
		log.Fatal("supervision indisponible")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 16384))
	if err != nil || !json.Valid(data) {
		log.Fatal("réponse de supervision invalide")
	}
	if _, err = os.Stdout.Write(data); err != nil {
		log.Fatal(err)
	}
}
