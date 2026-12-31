// The public listener serves authenticated devices and temporary Android invitations and downloads. The separate admin
// listener is private unless shared TLS is explicitly configured.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/base64"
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
	"github.com/weaccess/weremote/console"
)

//go:embed schema.sql
var schema string

//go:embed web/android.json
var androidBuild json.RawMessage

//go:embed web/windows.json
var windowsBuild json.RawMessage

//go:embed web/*
var assets embed.FS

type directory struct {
	limits          sessionLimits
	shared          *sharedPort
	privateAgent    string
	db              *sql.DB
	pilot           *controlSlot
	updates         *inventoryHub
	accounts        *authService
	feed            *androidFeed
	windows         *windowsFeed
	alerts          *cloudAlerts
	androidAPK      []byte
	androidManifest json.RawMessage
}

var (
	slugRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	hostnameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	revisionRE = regexp.MustCompile(`^[0-9a-f]{40}$`)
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

// Informational only. A reported revision never authorizes an operation.
func clientRevision(r *http.Request) string {
	value := r.Header.Get("X-WeRemote-Revision")
	if !revisionRE.MatchString(value) {
		return ""
	}
	return value
}

type device struct {
	Android        bool   `json:"android,omitempty"`
	AndroidKey     []byte `json:"androidKey,omitempty"`
	AndroidNotify  bool   `json:"androidNotify,omitempty"`
	LockedAccess   bool   `json:"lockedAccess,omitempty"`
	LockPhase      string `json:"lockPhase,omitempty"`
	Linked         bool   `json:"linked,omitempty"`
	ClientRevision string `json:"clientRevision"`
	ClientVersion  string `json:"clientVersion,omitempty"`
	UpdateStatus   string `json:"updateStatus,omitempty"`
	details
	Favorite     bool       `json:"favorite"`
	Password     bool       `json:"password,omitempty"`
	Control      bool       `json:"control"`
	Available    bool       `json:"available"`
	Request      string     `json:"request,omitempty"`
	Decision     string     `json:"decision,omitempty"`
	Until        *time.Time `json:"until,omitempty"`
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	State        string     `json:"state"`
	LastSeen     *time.Time `json:"lastSeen"`
	InactiveDays int        `json:"inactiveDays,omitempty"`
}

func (d directory) list(w http.ResponseWriter, r *http.Request, tenant string) {
	rows, err := d.db.QueryContext(r.Context(), `SELECT android, CASE WHEN android AND ready_until>now() AND revoked IS NULL AND expires>now() AND $2<>'technician' THEN android_key END,
 screen_locked,lock_phase,service_fp IS NOT NULL,client_revision,
 coalesce(windows_releases.package_version,''),android_version,android_code,android_pilot,
 id, hostname, alias, site, team, favorite,
 CASE WHEN revoked IS NOT NULL THEN 'revoked'
      WHEN expires <= now() THEN 'expired'
      WHEN android THEN CASE WHEN ready_until>now() THEN 'online' ELSE 'offline' END
      WHEN NOT disconnected AND last_seen > now()-interval '45 seconds' THEN 'online'
      ELSE 'offline' END, last_seen,
 CASE WHEN last_seen < now()-interval '2160 hours'
      THEN floor(extract(epoch FROM now()-last_seen)/86400)::int ELSE 0 END,
 coalesce(ready_until>now() AND (NOT android OR android_key IS NOT NULL)
    AND (NOT screen_locked OR ($5 AND lock_until>now() AND password_ready)) AND revoked IS NULL AND expires>now(),false),
 coalesce(request_id,''),
 CASE WHEN decision IN ('pending','confirming','approved') AND (revoked IS NOT NULL OR expires<=now() OR
    decision_until<=now() OR ready_until<=now()) THEN 'expired' ELSE coalesce(decision,'') END,
 decision_until,control_capable,coalesce(password_ready AND (NOT screen_locked OR ($5 AND lock_until>now())) AND ready_until>now() AND revoked IS NULL AND expires>now(),false)
 FROM devices LEFT JOIN windows_releases ON windows_releases.revision=devices.client_revision
 WHERE tenant=$1 AND NOT locked_access AND ($2<>'technician' OR (site=$3 AND site<>'' AND ($4='' OR team=$4))) ORDER BY hostname,id`, tenant, current(r).Role, current(r).Site, current(r).Group, current(r).Owner)
	if internal(w, err) {
		return
	}
	defer rows.Close()
	// Use the very same download snapshots for comparison and deployment.
	windows := d.windowsMetadata()
	var android json.RawMessage
	var target androidTarget
	if d.shared != nil && current(r).Role != "technician" {
		android = d.androidMetadata()
		if internal(w, json.Unmarshal(android, &target)) {
			return
		}
	}
	devices := []device{}
	registered := 0
	for rows.Next() {
		var dev device
		var phone phoneVersion
		if internal(w, rows.Scan(&dev.Android, &dev.AndroidKey, &dev.LockedAccess, &dev.LockPhase, &dev.Linked, &dev.ClientRevision,
			&dev.ClientVersion, &phone.Name, &phone.Code, &phone.Pilot, &dev.ID, &dev.Name, &dev.Alias, &dev.Site, &dev.Group, &dev.Favorite, &dev.State, &dev.LastSeen, &dev.InactiveDays, &dev.Available, &dev.Request, &dev.Decision, &dev.Until, &dev.Control, &dev.Password)) {
			return
		}
		if dev.Android {
			dev.ClientVersion = phone.Name
		}
		dev.UpdateStatus = dev.updateStatus(windows, target, phone)
		if dev.State != "offline" {
			dev.InactiveDays = 0
		}
		if dev.Android && current(r).Role == "technician" {
			dev.Control = false
			dev.Available = false
		} else if dev.Android && dev.State == "offline" && dev.Control && current(r).VerifiedEmail {
			// A notification route is not evidence that the phone is online.
			dev.AndroidNotify = d.alerts.available(alertPhone{tenant, dev.ID}, time.Now())
		}
		if dev.State == "online" || dev.State == "offline" {
			registered++
		}
		devices = append(devices, dev)
	}
	if !internal(w, rows.Err()) {
		user := current(r)
		capacity := d.pilot.seats.status(d.limits, user)
		capacity.Devices = registered
		if user.Role == "admin" && internal(w, d.db.QueryRowContext(r.Context(), countUsers, tenant).Scan(&capacity.Users)) {
			return
		}
		reply(w, map[string]any{
			"capacity": capacity, "tenant": tenant,
			"devices": devices, "android": android, "windows": windows,
			"account": map[string]any{
				"login": user.Login, "name": user.Name, "factor": user.Factor,
				"owner": user.Owner, "canInviteOrg": d.canInviteOrg(user),
				"role": user.Role, "recent": user.Recent, "passkeys": user.Passkeys,
				"emailFallback": user.EmailFallback, "canSetEmailFallback": user.CanSetEmailFallback,
			},
		})
	}
}

func (d directory) windowsServer() string {
	if d.shared != nil {
		return privateAgentAuthority(d.shared.agent, d.shared.port)
	}
	return d.privateAgent
}

// The Windows client displays the decoded HTTPS origin before contacting it.
// Base64url is reversible. The entire invitation is a one-time secret.
func windowsInvitation(server string, token [32]byte) string {
	payload := append([]byte("https://"+server+"\x00"), token[:]...)
	return "WR2-" + base64.RawURLEncoding.EncodeToString(payload)
}

func (d directory) admin() http.Handler {
	mux := http.NewServeMux()
	for _, path := range []string{"index.html", "verification.js", "style.css", "dm-sans.ttf", "OFL.txt", "THIRD_PARTY_LICENSES.md", "icons.js", "inventory.js", "settings.js", "networks.js", "license.js", "auth.js", "language.js", "app.js", "android.js", "voice.js", "viewer.js", "tools.js", "zoom.js", "display-switcher.js", "clipboard-data.js", "input-sender.js", "codec.js", "LICENSE"} {
		pattern := "GET /" + path
		if path == "index.html" {
			pattern = "GET /{$}"
		}
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, assets, "web/"+path) })
	}
	mux.HandleFunc("GET /rtc-stats.js", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, console.Files, "rtc-stats.js")
	})
	if d.shared != nil && d.shared.guard != nil && d.accounts != nil && d.accounts.policy.SiteKey != "" {
		mux.HandleFunc("GET /verification", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, assets, "web/verification.html") })
	}
	// Static disclosure linked from the Android app, behind the normal Web ACL.
	mux.HandleFunc("GET /confidentialite", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "web/privacy.html")
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if !internal(w, d.db.PingContext(r.Context())) {
			w.WriteHeader(204)
		}
	})
	auth := d.authenticated
	if d.accounts != nil {
		d.accounts.routes(mux, d)
	}
	mux.HandleFunc("POST /api/license", auth(d.activateLicense))
	mux.HandleFunc("GET /api/devices", auth(d.list))
	mux.HandleFunc("GET /inventory/watch", auth(d.watchInventory))
	mux.HandleFunc("PATCH /api/devices/{id}", auth(d.updateDevice))
	mux.HandleFunc("DELETE /api/devices/{id}", auth(d.deleteDevice))
	mux.HandleFunc("GET /api/history", auth(d.history))
	mux.HandleFunc("POST /api/android-invitations", auth(d.phoneInvitation))
	mux.HandleFunc("POST /api/devices/{id}/notify", auth(d.notifyPhone))
	mux.HandleFunc("GET /android/assist", auth(d.androidOperator))
	mux.HandleFunc("GET /api/android-package", auth(d.androidPackage))
	mux.HandleFunc("POST /api/android-package/qr", auth(d.androidDownloadQR))
	mux.HandleFunc("GET /api/installer", auth(d.windowsPackage(windowsMSI)))
	mux.HandleFunc("GET /api/windows", auth(d.windowsPackage(windowsEXE)))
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
		row, ok := invitationDetails(w, r)
		if !ok {
			w.WriteHeader(400)
			return
		}
		server := d.windowsServer()
		if server == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		var token [32]byte
		rand.Read(token[:])
		code := hex.EncodeToString(token[:])
		var until time.Time
		ctx := r.Context()
		tx, err := d.db.BeginTx(ctx, nil)
		if internal(w, err) {
			return
		}
		defer tx.Rollback()
		// Serialize device invitations with account revocation.
		err = authorizeTx(tx, r, tenant)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(401)
			return
		}
		if internal(w, err) {
			return
		}
		if !d.inviteDeviceSlot(w, r, tx, tenant) {
			return
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM invitations WHERE tenant=$1 AND expires<=now()", tenant)
		if internal(w, err) {
			return
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO invitations(tenant,token_hash,alias,site,team)
			VALUES ($1,$2,$3,$4,$5) RETURNING expires`, tenant, digest([]byte(code)), row.Alias, row.Site, row.Group).Scan(&until)
		if internal(w, err) || internal(w, tx.Commit()) {
			return
		}
		reply(w, map[string]any{"code": windowsInvitation(server, token), "server": server, "expires": until})
	}))
	mux.HandleFunc("POST /api/devices/{id}/revoke", auth(func(w http.ResponseWriter, r *http.Request, tenant string) {
		err := d.revokeDevice(r.Context(), "tenant=$1 AND id=$2 AND (NOT locked_access OR $3)", tenant, r.PathValue("id"), current(r).Owner)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(404)
			return
		}
		if internal(w, err) {
			return
		}
		d.alerts.register(alertPhone{tenant, r.PathValue("id")}, "", time.Now())
		w.WriteHeader(204)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		microphone := "()"
		if d.shared != nil && r.URL.Path == "/" && r.URL.RawQuery == "" {
			microphone = "(self)"
		}
		w.Header().Set("Permissions-Policy", "camera=(), microphone="+microphone+", geolocation=(), publickey-credentials-get=(self), publickey-credentials-create=(self)")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; media-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
		if d.accounts != nil && d.accounts.origin != nil {
			socket := "wss://"
			if d.accounts.origin.Scheme == "http" {
				socket = "ws://"
			}
			w.Header().Set("Content-Security-Policy", w.Header().Get("Content-Security-Policy")+"; connect-src 'self' "+socket+d.accounts.origin.Host)
		}
		if d.accounts != nil && d.accounts.policy.SiteKey != "" && ((r.URL.Path == "/" && r.URL.RawQuery == "signup=1" && d.accounts.policy.Signup) || r.URL.Path == "/verification") {
			w.Header().Set("Content-Security-Policy", w.Header().Get("Content-Security-Policy")+"; script-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com")
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if d.accounts != nil && !d.accounts.permit(w, r) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (d directory) public() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/android/{action}", d.phone)
	mux.HandleFunc("POST /v1/enroll", d.enroll)
	mux.HandleFunc("POST /v1/lock-availability", d.lockAvailability)
	mux.HandleFunc("POST /v1/presence", d.presence)
	mux.HandleFunc("GET /v1/control/{request}", d.attach)
	mux.HandleFunc("POST /v1/password", d.configurePassword)
	mux.HandleFunc("POST /v1/availability", d.availability)
	mux.HandleFunc("POST /v1/unavailable", d.unavailable)
	mux.HandleFunc("POST /v1/approve", d.decide)
	mux.HandleFunc("POST /v1/share", d.share)
	mux.HandleFunc("POST /v1/decline", d.decide)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// No client certificate yet. Only these exact routes on the primary
		// agent host accept their own short-lived Android credentials.
		if d.shared != nil && r.TLS != nil && r.TLS.ServerName == d.shared.agent && r.URL.RawPath == "" {
			switch {
			case r.URL.Path == androidDownloadPath && (r.Method == "GET" || r.Method == "HEAD"):
				d.androidDownload(w, r)
				return
			case r.URL.Path == "/v1/android/assist" && r.Method == "GET":
				d.androidJoin(w, r)
				return
			}
		}
		// TLS proves possession. Trust is established only by enrollment or the
		// exact previously enrolled DER fingerprint, never by a subject or issuer.
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			w.WriteHeader(401)
			return
		}
		cert := r.TLS.PeerCertificates[0]
		now := time.Now()
		if now.Before(cert.NotBefore) || (!now.Before(cert.NotAfter) && !d.legacyDevicePin(r)) {
			w.WriteHeader(403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// Old clients cannot rewrite their existing self-signed leaf without
// changing its fingerprint. After its original end date, only a pin already
// bound to a permanent, non-revoked enrollment can identify the client.
// TLS still verifies possession. Each handler rechecks its own authorization.
func (d directory) legacyDevicePin(r *http.Request) bool {
	raw := r.TLS.PeerCertificates[0].Raw
	if len(raw) == 0 || r.URL.RawPath != "" {
		return false
	}
	fp := digest(raw)
	query := `SELECT EXISTS(SELECT 1 FROM devices WHERE NOT locked_access
 AND revoked IS NULL AND expires='infinity' AND `
	switch {
	case r.URL.Path == "/v1/android/ready", r.URL.Path == "/v1/android/push-stop", r.URL.Path == "/v1/android/unlink":
		fp = phoneFingerprint(r)
		query += "android AND fingerprint=$1)"
	case r.URL.Path == "/v1/lock-availability", strings.HasPrefix(r.URL.Path, "/v1/control/"):
		query += "NOT android AND (fingerprint=$1 OR service_fp=$1))"
	case r.URL.Path == "/v1/presence", r.URL.Path == "/v1/availability", r.URL.Path == "/v1/unavailable",
		r.URL.Path == "/v1/password", r.URL.Path == "/v1/approve", r.URL.Path == "/v1/share", r.URL.Path == "/v1/decline":
		query += "NOT android AND fingerprint=$1)"
	default:
		// In particular, never accept an expired leaf for a new enrollment.
		return false
	}
	var found bool
	return d.db.QueryRowContext(r.Context(), query, fp).Scan(&found) == nil && found
}

func canOpenLock(r *http.Request) bool { return current(r).Owner && current(r).Recent }

func (d directory) enroll(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-WeRemote-Access") != "" {
		w.WriteHeader(403)
		return
	}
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
	fingerprint := digest(cert.Raw)
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if !d.claimDeviceSlot(w, r, tx, token, false) {
		return
	}
	// A unique fingerprint and single DELETE ... RETURNING ensure a single
	// winner even across concurrent requests. Errors roll back the invitation.
	res, err := tx.ExecContext(r.Context(), `
 WITH claimed AS (
  DELETE FROM invitations WHERE token_hash=$1 AND expires>clock_timestamp() AND NOT locked_access RETURNING tenant,alias,site,team
 )
 INSERT INTO devices(tenant,id,fingerprint,hostname,alias,site,team,client_revision)
 SELECT tenant,$2,$3,$4,alias,site,team,$5 FROM claimed`,
		token, randomHex(16), fingerprint, string(name), clientRevision(r))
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
	if !internal(w, d.queueDeviceNotice(tx, fingerprint)) && !internal(w, tx.Commit()) {
		w.WriteHeader(201)
	}
}

func (d directory) presence(w http.ResponseWriter, r *http.Request) {
	res, err := d.db.ExecContext(r.Context(), `UPDATE devices SET last_seen=now(),disconnected=false,client_revision=$2
 WHERE fingerprint=$1 AND revoked IS NULL AND expires>now()`, digest(r.TLS.PeerCertificates[0].Raw), clientRevision(r))
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(403)
		return
	}
	w.WriteHeader(204)
}
