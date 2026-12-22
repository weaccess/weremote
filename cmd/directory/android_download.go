package main

import (
	"database/sql"
	"errors"
	"net"
	"net/http"
	"strings"
)

const androidDownloadPath = "/v1/android/WeRemote-Assistance.apk"

// Build the link from the configured public endpoint, never a request header.
// A private console uses the agent host until public downloads are enabled.
func (s *sharedPort) androidDownloadURL(token string) string {
	host := s.agent
	if s.guests {
		host = s.web
	}
	if s.port != "443" {
		host = net.JoinHostPort(host, s.port)
	}
	return "https://" + host + androidDownloadPath + "?t=" + token
}

// Replacing the pilot or the signed release invalidates outstanding links.
func (d directory) androidDownloadHash(token string) []byte {
	return digest([]byte("WeRemote APK v1 " + token + string(d.androidMetadata())))
}

func (d directory) androidDownloadQR(w http.ResponseWriter, r *http.Request, tenant string) {
	if d.shared == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !d.accounts.allow("apk-qr:"+current(r).ID, 12) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	token := randomHex(32)
	png, err := phoneQR(d.shared.androidDownloadURL(token))
	if internal(w, err) {
		return
	}
	var seconds int
	err = d.db.QueryRowContext(r.Context(), `INSERT INTO android_downloads(session_hash,token_hash,expires)
		SELECT s.token_hash,$2,least(s.expires,now()+interval '5 minutes')`+validSession+`
		 AND a.tenant=$3 AND a.role='admin'
		ON CONFLICT (session_hash) DO UPDATE SET token_hash=excluded.token_hash,
		 expires=excluded.expires,remaining=excluded.remaining
		RETURNING floor(extract(epoch FROM expires-now()))::int`,
		sessionHash(r), d.androidDownloadHash(token), tenant).Scan(&seconds)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if !internal(w, err) {
		reply(w, map[string]any{"qr": png, "validFor": seconds})
	}
}

func (d directory) androidDownload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	token, ok := strings.CutPrefix(r.URL.RawQuery, "t=")
	if !ok || !tokenRE.MatchString(token) {
		http.NotFound(w, r)
		return
	}
	limits := d.accounts
	if d.shared.guests {
		limits = &d.pilot.guests.limits
	}
	if !limits.allow("apk-ip:"+peerIP(r), 60) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	// Some scanners preview the link and Android can hand a download to a
	// separate process. Allow a few GETs (including resume), and free HEADs.
	var admin string
	var first bool
	err := d.db.QueryRowContext(r.Context(), `UPDATE android_downloads d
		SET remaining=d.remaining-CASE WHEN $2 THEN 1 ELSE 0 END
		FROM console_sessions s JOIN admins a ON s.admin_id=a.id
		WHERE d.token_hash=$1 AND d.session_hash=s.token_hash AND d.remaining>0
		 AND d.expires>clock_timestamp() AND s.expires>clock_timestamp() AND NOT a.disabled AND a.role='admin'
		RETURNING a.id,d.remaining=3`, d.androidDownloadHash(token), r.Method == "GET").Scan(&admin, &first)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Lien expiré ou invalide. Scannez un nouveau QR code dans WeRemote.\nInvalid or expired link. Scan a new QR code in WeRemote.", http.StatusNotFound)
		return
	}
	if internal(w, err) {
		return
	}
	if first && r.Method == "GET" {
		d.audit(admin, "apk_download", peerIP(r))
	}
	d.androidPackage(w, r, "")
}
