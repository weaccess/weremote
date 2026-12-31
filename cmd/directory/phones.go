package main

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/boombuler/barcode/qr"
	"github.com/lib/pq"
)

const phoneAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// This is an offline payload. The application validates the platform and
// authority, then asks before sending the one-time proof over TLS.
func (s *sharedPort) enrollmentQR(code string) (string, []byte, error) {
	value := "WR1|android|" + s.agentAuthority() + "|" + code
	image, err := phoneQR(value)
	return value, image, err
}

// Keep WR1 for older apps. The server-confirmed tenant is checked again
// after preview. Neither the QR label nor the comparison value is a credential.
func (s *sharedPort) namedEnrollmentQR(tenant, code string) (string, []byte, error) {
	if !slugRE.MatchString(tenant) {
		return "", nil, errors.New("invalid organization")
	}
	value := "WR2|android|" + s.agentAuthority() + "|" + tenant + "|" + code
	image, err := phoneQR(value)
	return value, image, err
}

func phoneReference(server, tenant, proof string) string {
	b := digest([]byte("WeRemote Android compare v1\n" + server + "\n" + tenant + "\n" + proof))
	ref := strings.ToUpper(hex.EncodeToString(b[:6]))
	return ref[:4] + "-" + ref[4:8] + "-" + ref[8:]
}

func phoneQR(value string) ([]byte, error) {
	code, err := qr.Encode(value, qr.M, qr.Auto)
	if err != nil {
		return nil, err
	}
	// Include a four-module quiet zone, including in dark mode.
	const scale = 8
	width := (code.Bounds().Dx() + 8) * scale
	img := image.NewGray(image.Rect(0, 0, width, width))
	for y := range width {
		for x := range width {
			pt := image.Pt(x/scale-4, y/scale-4)
			if pt.In(code.Bounds()) {
				img.Set(x, y, code.At(pt.X, pt.Y))
			} else {
				img.Set(x, y, color.White)
			}
		}
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

func (d directory) phoneInvitation(w http.ResponseWriter, r *http.Request, tenant string) {
	if d.shared == nil {
		w.WriteHeader(404)
		return
	}
	p := current(r)
	if !d.accounts.allow("phone-invite:"+p.ID, 12) {
		w.WriteHeader(429)
		return
	}
	row, ok := invitationDetails(w, r)
	if !ok {
		w.WriteHeader(400)
		return
	}
	var b [16]byte
	rand.Read(b[:])
	for n := range b {
		b[n] = phoneAlphabet[b[n]&31]
	}
	raw := string(b[:])
	code := "WR-" + raw[:4] + "-" + raw[4:8] + "-" + raw[8:12] + "-" + raw[12:]
	invitation, pngData, err := d.shared.enrollmentQR(code)
	if internal(w, err) {
		return
	}
	named, namedPNG, err := d.shared.namedEnrollmentQR(tenant, code)
	if internal(w, err) {
		return
	}
	proof := hex.EncodeToString(digest([]byte("WeRemote Android enroll v1 WR" + raw)))
	ctx := r.Context()
	tx, err := d.db.BeginTx(ctx, nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if err = authorizeTx(tx, r, tenant); err != nil {
		w.WriteHeader(403)
		return
	}
	if !d.inviteDeviceSlot(w, r, tx, tenant) {
		return
	}
	var expires time.Time
	deviceID := randomHex(16)
	err = tx.QueryRowContext(ctx, `INSERT INTO android_invitations (token_hash,tenant,creator,session_hash,alias,site,team,device_id)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING expires`, digest([]byte(proof)), tenant, p.ID, sessionHash(r), row.Alias, row.Site, row.Group, deviceID).Scan(&expires)
	if internal(w, err) || internal(w, tx.Commit()) {
		return
	}
	d.audit(p.ID, "phone_invite", peerIP(r))
	reply(w, map[string]any{
		"code": code, "server": d.shared.agentAuthority(), "organization": tenant,
		"invitation": invitation, "qr": pngData, "device": deviceID, "expires": expires,
		"namedInvitation": named, "namedQR": namedPNG,
		"reference": phoneReference(d.shared.agentAuthority(), tenant, proof),
	})
}

// A domain-separated fingerprint prevents the certificate from also acting
// as a Windows agent, including after a revocation and Windows re-enrollment.
func phoneFingerprint(r *http.Request) []byte {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return nil
	}
	cert := r.TLS.PeerCertificates[0]
	// Enrollment is date-checked by public(). A registered assistance
	// socket must match the exact pin in its short-lived invitation.
	if time.Now().Before(cert.NotBefore) {
		return nil
	}
	return digest(append([]byte("WeRemote phone v1:"), cert.Raw...))
}

func (d directory) phone(w http.ResponseWriter, r *http.Request) {
	if d.shared == nil || r.TLS == nil || r.TLS.ServerName != d.shared.agent || r.URL.RawPath != "" || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
		w.WriteHeader(403)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	fp := phoneFingerprint(r)
	if fp == nil {
		w.WriteHeader(403)
		return
	}
	// Include unknown certificates in the budget. A shared NAT can serve
	// 100 foreground phones polling at twelve requests per minute each.
	if !d.accounts.allow("phone-api:"+peerIP(r), 2400) {
		w.WriteHeader(429)
		return
	}
	switch r.PathValue("action") {
	case "preview", "enroll":
		if !d.accounts.allow("phone-code:"+peerIP(r), 60) {
			w.WriteHeader(429)
			return
		}
		d.claimPhone(w, r, fp)
	case "ready":
		key, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
		if err != nil || !validPhoneKey(key) {
			w.WriteHeader(400)
			return
		}
		version := reportedAndroid(r)
		var tenant, deviceID string
		var offer []byte
		// Do not hand a pending offer to a different foreground key, nor
		// extend the fixed deadline of an already accepted session.
		err = d.db.QueryRowContext(ctx, `UPDATE devices SET last_seen=now(),
            android_version=$3,android_code=$4,android_pilot=$5,
            ready_until=CASE WHEN decision IN ('approved','confirming') AND decision_until>now() AND android_key=$2 THEN ready_until ELSE now()+interval '20 seconds' END,
            android_key=$2,decision=CASE WHEN decision IN ('pending','confirming','approved') AND (android_key IS DISTINCT FROM $2 OR ready_until<=now()) THEN 'cancelled' ELSE decision END
            WHERE android AND fingerprint=$1 AND revoked IS NULL AND expires>now()
            RETURNING tenant,id,CASE WHEN decision='pending' AND decision_until>now() THEN android_peer END`, fp, key, version.Name, version.Code, version.Pilot).Scan(&tenant, &deviceID, &offer)
		if errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(410)
			return
		}
		if internal(w, err) {
			return
		}
		response := map[string]any{"organization": tenant, "peer": base64.StdEncoding.EncodeToString(offer)}
		if d.alerts != nil {
			d.alerts.register(alertPhone{tenant, deviceID}, r.Header.Get("X-WeRemote-FCM"), time.Now())
			response["firebase"] = d.alerts.options
		}
		// With the screen off Android can suspend Handler timers. Pace the
		// next poll with network traffic instead. Only an authenticated idle
		// phone may wait. Scan has already released the DB connection. Never
		// delay delivery of an offer or extend the twenty-second lease here.
		if len(offer) == 0 && r.Header.Get("Prefer") == "wait=5" {
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				w.Header().Set("Preference-Applied", "wait=5")
			}
		}
		reply(w, response)
	case "push-stop", "unlink":
		if d.alerts != nil {
			var phone alertPhone
			err := d.db.QueryRowContext(ctx, `SELECT tenant,id FROM devices WHERE android AND fingerprint=$1`, fp).Scan(&phone.tenant, &phone.device)
			if err == nil {
				d.alerts.register(phone, "", time.Now())
			} else if err != sql.ErrNoRows && internal(w, err) {
				return
			}
		}
		if r.PathValue("action") == "push-stop" {
			w.WriteHeader(204)
			return
		}
		err := d.revokeDevice(ctx, "android AND fingerprint=$1", fp)
		if err == sql.ErrNoRows || !internal(w, err) {
			w.WriteHeader(204)
		}
	default:
		w.WriteHeader(404)
	}
}

func (d directory) claimPhone(w http.ResponseWriter, r *http.Request, fp []byte) {
	token := credential(r)
	if token == nil {
		w.WriteHeader(403)
		return
	}
	var name []byte
	if r.PathValue("action") == "enroll" {
		var err error
		name, err = io.ReadAll(http.MaxBytesReader(w, r.Body, 63))
		if err != nil || !hostnameRE.Match(name) {
			w.WriteHeader(400)
			return
		}
	}
	ctx := r.Context()
	tx, err := d.db.BeginTx(ctx, nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if r.PathValue("action") == "enroll" && !d.claimDeviceSlot(w, r, tx, token, true) {
		return
	}
	var tenant, creator, operator, deviceID string
	var expires time.Time
	var row details
	err = tx.QueryRowContext(ctx, `SELECT i.tenant,i.creator,coalesce(a.email,a.login),i.alias,i.site,i.team,i.device_id,i.expires
        FROM android_invitations i JOIN admins a ON i.creator=a.id AND i.tenant=a.tenant
        JOIN console_sessions s ON s.token_hash=i.session_hash AND s.admin_id=a.id
        WHERE i.token_hash=$1 AND i.expires>clock_timestamp() AND s.expires>clock_timestamp()
        AND NOT a.disabled AND a.role='admin' FOR UPDATE OF i FOR SHARE OF a,s`, token).
		Scan(&tenant, &creator, &operator, &row.Alias, &row.Site, &row.Group, &deviceID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(403)
		return
	}
	if internal(w, err) {
		return
	}
	if r.PathValue("action") == "preview" {
		reply(w, map[string]any{"organization": tenant, "operator": operator, "alias": row.Alias, "expires": expires.UTC()})
		return
	}
	version := reportedAndroid(r)
	_, err = tx.ExecContext(ctx, `INSERT INTO devices(tenant,id,fingerprint,hostname,alias,site,team,android,control_capable,android_version,android_code,android_pilot)
        VALUES($1,$2,$3,$4,$5,$6,$7,true,true,$8,$9,$10)`,
		tenant, deviceID, fp, string(name), row.Alias, row.Site, row.Group, version.Name, version.Code, version.Pilot)
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Code == "23505" {
		w.WriteHeader(409)
		return
	}
	if internal(w, err) {
		return
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM android_invitations WHERE token_hash=$1", token)
	if internal(w, err) || internal(w, d.queueDeviceNotice(tx, fp)) || internal(w, tx.Commit()) {
		return
	}
	d.audit(creator, "phone_registered", peerIP(r))
	reply(w, map[string]string{"organization": tenant})
}

func validPhoneKey(der []byte) bool {
	if len(der) != 91 {
		return false
	}
	key, err := x509.ParsePKIXPublicKey(der)
	pub, ok := key.(*ecdsa.PublicKey)
	if err != nil || !ok {
		return false
	}
	ec, err := pub.ECDH()
	return err == nil && ec.Curve() == ecdh.P256()
}

type phoneCall struct {
	device, tenant, id string
	fingerprint        []byte
	offerKey           []byte
	token              []byte
}

func (d directory) startPhone(ctx context.Context, p principal, token []byte, id, params string) *phoneCall {
	parts := strings.Split(params, ".")
	if len(parts) != 3 || !requestID.MatchString(parts[0]) {
		return nil
	}
	mobile, e1 := base64.StdEncoding.DecodeString(parts[1])
	peer, e2 := base64.StdEncoding.DecodeString(parts[2])
	if e1 != nil || e2 != nil || !validPhoneKey(mobile) || !validPhoneKey(peer) {
		return nil
	}
	c := &phoneCall{tenant: p.Tenant, device: parts[0], id: id, token: token, offerKey: mobile}
	err := d.db.QueryRowContext(ctx, `UPDATE devices SET request_id=$3,console_session=$4,android_peer=$5,
        decision='pending',decision_until=now()+interval '45 seconds'
        WHERE tenant=$1 AND id=$2 AND android AND android_key=$6 AND expires>now() AND revoked IS NULL AND ready_until>now()
        AND (decision IS NULL OR decision NOT IN ('pending','confirming','approved') OR decision_until<=now() OR ready_until<=now())
        AND EXISTS(SELECT 1`+validSessionForPhone+`) RETURNING fingerprint`,
		c.tenant, c.device, id, token, peer, mobile).Scan(&c.fingerprint)
	if err != nil {
		return nil
	}
	return c
}

const validSessionForPhone = ` FROM console_sessions s JOIN admins a ON s.admin_id=a.id
 WHERE s.token_hash=$4 AND s.expires>now() AND NOT a.disabled AND a.tenant=$1 AND a.role='admin'`

func (c *phoneCall) valid(ctx context.Context, d directory) bool {
	res, err := d.db.ExecContext(ctx, `UPDATE devices SET
        last_seen=CASE WHEN decision='pending' THEN last_seen ELSE now() END,
        ready_until=CASE WHEN decision='pending' THEN ready_until ELSE least(now()+interval '20 seconds',decision_until) END
        WHERE tenant=$1 AND id=$2 AND request_id=$3 AND console_session=$4
        AND android AND revoked IS NULL AND expires>now() AND decision IN ('pending','confirming','approved')
        AND decision_until>now() AND ready_until>now()`, c.tenant, c.device, c.id, c.token)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (c *phoneCall) transition(ctx context.Context, d directory, operator string, approved bool) bool {
	from, to, seconds := "pending", "confirming", 120
	if approved {
		from, to, seconds = "confirming", "approved", 1200
	}
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return false
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE devices SET decision=$6,android_peer=NULL,last_seen=now(),
        ready_until=now()+interval '20 seconds',decision_until=now()+$7::int*interval '1 second'
        WHERE tenant=$1 AND id=$2 AND request_id=$3 AND console_session=$4 AND decision=$5
        AND android AND revoked IS NULL AND expires>now() AND decision_until>now() AND ready_until>now()
        AND EXISTS(SELECT 1`+validSessionForPhone+`)`, c.tenant, c.device, c.id, c.token, from, to, seconds)
	if err != nil {
		return false
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false
	}
	if approved {
		_, err = tx.ExecContext(ctx, "INSERT INTO connections(tenant,device,request,operator_name) VALUES($1,$2,$3,$4)", c.tenant, c.device, c.id, operator)
		if err != nil {
			return false
		}
	}
	return tx.Commit() == nil
}

func (c *phoneCall) end(d directory) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// Ending a call neither cancels nor renews the phone's presence lease.
	// Retire only this offer: the next authenticated poll can race cleanup.
	d.db.ExecContext(ctx, `UPDATE devices SET decision='cancelled',android_peer=NULL,
        android_key=NULLIF(android_key,$4),console_session=NULL
        WHERE tenant=$1 AND id=$2 AND request_id=$3 AND android`, c.tenant, c.device, c.id, c.offerKey)
	d.db.ExecContext(ctx, `UPDATE connections SET ended=now() WHERE tenant=$1 AND device=$2 AND request=$3 AND ended IS NULL`, c.tenant, c.device, c.id)
}
