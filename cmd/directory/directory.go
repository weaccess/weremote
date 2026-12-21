// The public listener only serves authenticated device operations. The separate admin
// listener is published on loopback and accessed through an SSH tunnel.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed schema.sql
var schema string

//go:embed web/windows.json
var windowsBuild json.RawMessage

//go:embed web/*
var assets embed.FS

type directory struct {
	db    *sql.DB
	pilot *controlSlot
}

var (
	slugRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	hostnameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	tokenRE    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func digest(b []byte) []byte { h := sha256.Sum256(b); return h[:] }

func credential(r *http.Request) []byte {
	s, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !tokenRE.MatchString(s) {
		return nil
	}
	return digest([]byte(s))
}

func internal(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	// Never include submitted credentials, database rows or query parameters.
	log.Printf("directory error: %T", err)
	w.WriteHeader(http.StatusServiceUnavailable)
	return true
}

func reply(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(data)
}

// Bootstrap or rotate the sole pilot administrator. Only accessible by the
// operator of the container. Rotation cancels outstanding invitations.
func (d directory) adminKey(tenant string, rotate bool) (string, error) {
	if !slugRE.MatchString(tenant) {
		return "", errors.New("invalid tenant slug")
	}
	key := randomHex(32)
	tx, err := d.db.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if rotate {
		var slug string
		err = tx.QueryRow("UPDATE tenants SET admin_hash=$2 WHERE slug=$1 RETURNING slug", tenant, digest([]byte(key))).Scan(&slug)
		if err == nil {
			_, err = tx.Exec("DELETE FROM invitations WHERE tenant=$1", tenant)
		}
		if err == nil {
			_, err = tx.Exec("UPDATE devices SET decision='cancelled',pin_hash=NULL WHERE tenant=$1 AND decision IN ('pending','confirming','approved')", tenant)
		}
	} else {
		_, err = tx.Exec("INSERT INTO tenants(slug,admin_hash) VALUES ($1,$2)", tenant, digest([]byte(key)))
	}
	if err != nil {
		return "", err
	}
	return key, tx.Commit()
}

type device struct {
	details
	Favorite  bool       `json:"favorite"`
	Password  bool       `json:"password,omitempty"`
	Control   bool       `json:"control"`
	Available bool       `json:"available"`
	Request   string     `json:"request,omitempty"`
	Decision  string     `json:"decision,omitempty"`
	Until     *time.Time `json:"until,omitempty"`
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	State     string     `json:"state"`
	LastSeen  *time.Time `json:"lastSeen"`
	Expires   time.Time  `json:"expires"`
}

func (d directory) list(w http.ResponseWriter, r *http.Request, tenant string) {
	rows, err := d.db.QueryContext(r.Context(), `SELECT id, hostname, alias, site, team, favorite,
 CASE WHEN revoked IS NOT NULL THEN 'revoked'
      WHEN expires <= now() THEN 'expired'
      WHEN last_seen > now()-interval '45 seconds' THEN 'online'
      ELSE 'offline' END, last_seen,expires,
 coalesce(ready_until>now() AND revoked IS NULL AND expires>now(),false),
 coalesce(request_id,''),
 CASE WHEN decision IN ('pending','confirming','approved') AND (revoked IS NOT NULL OR expires<=now() OR
    decision_until<=now() OR ready_until<=now()) THEN 'expired' ELSE coalesce(decision,'') END,
 decision_until,control_capable,coalesce(password_ready AND ready_until>now() AND revoked IS NULL AND expires>now(),false)
 FROM devices WHERE tenant=$1 ORDER BY hostname,id`, tenant)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	devices := []device{}
	for rows.Next() {
		var dev device
		if internal(w, rows.Scan(&dev.ID, &dev.Name, &dev.Alias, &dev.Site, &dev.Group, &dev.Favorite, &dev.State, &dev.LastSeen, &dev.Expires, &dev.Available, &dev.Request, &dev.Decision, &dev.Until, &dev.Control, &dev.Password)) {
			return
		}
		devices = append(devices, dev)
	}
	if !internal(w, rows.Err()) {
		reply(w, map[string]any{"tenant": tenant, "devices": devices, "windows": windowsBuild})
	}
}

func (d directory) admin() http.Handler {
	mux := http.NewServeMux()
	for _, path := range []string{"index.html", "style.css", "dm-sans.ttf", "OFL.txt", "THIRD_PARTY_LICENSES.md", "icons.js", "inventory.js", "app.js", "viewer.js", "tools.js", "zoom.js", "display-switcher.js", "clipboard-data.js", "input-sender.js", "codec.js", "LICENSE"} {
		pattern := "GET /" + path
		if path == "index.html" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, assets, "web/"+path) })
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if !internal(w, d.db.PingContext(r.Context())) {
			w.WriteHeader(204)
		}
	})
	auth := func(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			token := credential(r)
			if token == nil {
				w.WriteHeader(401)
				return
			}
			var slug string
			err := d.db.QueryRowContext(r.Context(), "SELECT slug FROM tenants WHERE admin_hash=$1", token).Scan(&slug)
			if errors.Is(err, sql.ErrNoRows) {
				w.WriteHeader(401)
				return
			}
			if !internal(w, err) {
				next(w, r, slug)
			}
		}
	}
	mux.HandleFunc("GET /api/devices", auth(d.list))
	mux.HandleFunc("PATCH /api/devices/{id}", auth(d.updateDevice))
	mux.HandleFunc("GET /api/history", auth(d.history))
	mux.HandleFunc("GET /api/windows", auth(func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="TailRemote.exe"`)
		http.ServeFileFS(w, r, assets, "web/TailRemote.exe")
	}))
	mux.HandleFunc("POST /api/devices/{id}/requests", auth(d.request))
	mux.HandleFunc("POST /api/devices/{id}/password", auth(func(w http.ResponseWriter, r *http.Request, tenant string) {
		r.SetPathValue("kind", "password")
		d.request(w, r, tenant)
	}))
	mux.HandleFunc("POST /api/devices/{id}/control", auth(func(w http.ResponseWriter, r *http.Request, tenant string) {
		r.SetPathValue("kind", "control")
		d.request(w, r, tenant)
	}))
	mux.HandleFunc("GET /api/devices/{id}/control/{request}", auth(d.view))
	mux.HandleFunc("PUT /api/devices/{id}/control/{request}", auth(d.view))
	mux.HandleFunc("POST /api/devices/{id}/control/{request}/unlock", auth(d.unlock))
	mux.HandleFunc("POST /api/devices/{id}/requests/{request}/cancel", auth(d.cancel))
	mux.HandleFunc("POST /api/invitations", auth(func(w http.ResponseWriter, r *http.Request, tenant string) {
		code := randomHex(32)
		var until time.Time
		ctx := r.Context()
		tx, err := d.db.BeginTx(ctx, nil)
		if internal(w, err) {
			return
		}
		defer tx.Rollback()
		// Serialize invitations against rotation of the admin credential.
		err = tx.QueryRowContext(ctx, "SELECT slug FROM tenants WHERE slug=$1 AND admin_hash=$2 FOR UPDATE", tenant, credential(r)).Scan(&tenant)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(401)
			return
		}
		if internal(w, err) {
			return
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM invitations WHERE tenant=$1 AND expires<=now()", tenant)
		if internal(w, err) {
			return
		}
		err = tx.QueryRowContext(ctx, "INSERT INTO invitations(tenant,token_hash) VALUES ($1,$2) RETURNING expires", tenant, digest([]byte(code))).Scan(&until)
		if internal(w, err) || internal(w, tx.Commit()) {
			return
		}
		reply(w, map[string]any{"code": code, "expires": until})
	}))
	mux.HandleFunc("POST /api/devices/{id}/revoke", auth(func(w http.ResponseWriter, r *http.Request, tenant string) {
		res, err := d.db.ExecContext(r.Context(), "UPDATE devices SET revoked=now(), ready_until=NULL,password_hash=NULL,password_grant=NULL,password_ready=false, pin_hash=NULL, decision='cancelled' WHERE tenant=$1 AND id=$2 AND revoked IS NULL", tenant, r.PathValue("id"))
		if internal(w, err) {
			return
		}
		if n, _ := res.RowsAffected(); n != 1 {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(204)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func (d directory) public() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/enroll", d.enroll)
	mux.HandleFunc("POST /v1/presence", d.presence)
	mux.HandleFunc("GET /v1/control/{request}", d.attach)
	mux.HandleFunc("POST /v1/password", d.configurePassword)
	mux.HandleFunc("POST /v1/availability", d.availability)
	mux.HandleFunc("POST /v1/unavailable", d.unavailable)
	mux.HandleFunc("POST /v1/approve", d.decide)
	mux.HandleFunc("POST /v1/share", d.share)
	mux.HandleFunc("POST /v1/decline", d.decide)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// TLS proves possession. Trust is established only by enrollment or the
		// exact previously enrolled DER fingerprint, never by a subject or issuer.
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			w.WriteHeader(401)
			return
		}
		cert := r.TLS.PeerCertificates[0]
		now := time.Now()
		if now.Before(cert.NotBefore) || !now.Before(cert.NotAfter) {
			w.WriteHeader(403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (d directory) enroll(w http.ResponseWriter, r *http.Request) {
	token := credential(r)
	if token == nil {
		w.WriteHeader(403)
		return
	}
	name, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 63))
	if err != nil || !hostnameRE.Match(name) {
		w.WriteHeader(400)
		return
	}
	cert := r.TLS.PeerCertificates[0]
	// A unique fingerprint and single DELETE ... RETURNING ensure a single
	// winner even across concurrent requests. Errors roll back the invitation.
	res, err := d.db.ExecContext(r.Context(), `
 WITH claimed AS (
  DELETE FROM invitations WHERE token_hash=$1 AND expires>clock_timestamp() RETURNING tenant
 )
 INSERT INTO devices(tenant,id,fingerprint,hostname,expires)
 SELECT tenant,$2,$3,$4,LEAST($5::timestamptz,now()+interval '1 year') FROM claimed`,
		token, randomHex(16), digest(cert.Raw), string(name), cert.NotAfter)
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23505" {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(403)
		return
	}
	w.WriteHeader(201)
}

func (d directory) presence(w http.ResponseWriter, r *http.Request) {
	res, err := d.db.ExecContext(r.Context(), `UPDATE devices SET last_seen=now()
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
