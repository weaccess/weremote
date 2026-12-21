package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

type ceremony struct {
	kind, tenant, login, secret string
	invitation, session         []byte
	web                         *wa.SessionData
	until                       time.Time
}
type authService struct {
	origin   *url.URL
	box      cipher.AEAD
	web      *wa.WebAuthn
	mu       sync.Mutex
	pending  map[string]ceremony
	counters map[string]int
	reset    time.Time
	workers  chan struct{}
	dummy    []byte
}

func newAuth(origin, key string) (*authService, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Scheme+"://"+u.Host != origin ||
		(u.Scheme != "https" && !(u.Scheme == "http" && u.Hostname() == "localhost")) || net.ParseIP(u.Hostname()) != nil {
		return nil, errors.New("DIRECTORY_ORIGIN must be an exact HTTPS origin or http://localhost:port")
	}
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("DIRECTORY_AUTH_KEY must contain a persistent 32-byte key encoded as hex")
	}
	block, err := aes.NewCipher(raw)
	clear(raw)
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	web, err := wa.New(&wa.Config{RPID: u.Hostname(), RPDisplayName: "WeRemote", RPOrigins: []string{origin},
		AuthenticatorSelection: protocol.AuthenticatorSelection{UserVerification: protocol.VerificationRequired}})
	if err != nil {
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte(randomHex(32)), 12)
	if err != nil {
		return nil, err
	}
	return &authService{origin: u, box: box, web: web, pending: make(map[string]ceremony), workers: make(chan struct{}, 4), dummy: dummy}, nil
}

// The tunnel and the dedicated TLS reverse proxy must preserve the configured
// Host. No trust in client-supplied forwarding headers.
func (a *authService) permit(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/health" && r.Method == "GET" {
		return true
	}
	if r.Method == "GET" && r.URL.Path == "/" && a.origin.Scheme == "http" && r.Host == "127.0.0.1:"+a.origin.Port() {
		http.Redirect(w, r, a.origin.String()+"/", http.StatusFound)
		return false
	}
	if r.Host != a.origin.Host || r.URL.RawPath != "" {
		w.WriteHeader(403)
		return false
	}
	if a.origin.Scheme == "https" {
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		if r.Header.Get("Origin") != a.origin.String() || r.Header.Get("X-WeRemote") != "1" {
			w.WriteHeader(403)
			return false
		}
	}
	if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-WeRemote") != "1" {
		w.WriteHeader(403)
		return false
	}
	return true
}

func (a *authService) allow(key string, max int) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if now := time.Now(); !now.Before(a.reset) {
		a.reset = now.Add(time.Minute)
		a.counters = make(map[string]int)
	}
	if a.counters[key] >= max || len(a.counters) >= 4096 {
		return false
	}
	a.counters[key]++
	return true
}
func (a *authService) begin(w http.ResponseWriter, c ceremony, data any) {
	a.mu.Lock()
	now := time.Now()
	for k, item := range a.pending {
		if !item.until.After(now) {
			delete(a.pending, k)
		}
	}
	if len(a.pending) >= 512 {
		a.mu.Unlock()
		w.WriteHeader(429)
		return
	}
	token := randomHex(32)
	c.until = now.Add(5 * time.Minute)
	a.pending[token] = c
	a.mu.Unlock()
	reply(w, map[string]any{"flow": token, "data": data})
}
func (a *authService) take(r *http.Request, kind string) (ceremony, bool) {
	token := r.Header.Get("X-WeRemote-Flow")
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.pending[token]
	delete(a.pending, token)
	return c, ok && c.kind == kind && c.until.After(time.Now()) && bytes.Equal(c.session, sessionHash(r))
}

func (a *authService) routes(mux *http.ServeMux, d directory) {
	route := func(path string, fn http.HandlerFunc) {
		mux.HandleFunc("POST /api/auth/"+path, func(w http.ResponseWriter, r *http.Request) {
			ip, _, _ := net.SplitHostPort(r.RemoteAddr)
			if !a.allow("global", 300) || !a.allow("ip:"+ip, 100) {
				w.WriteHeader(429)
				return
			}
			select {
			case a.workers <- struct{}{}:
				defer func() { <-a.workers }()
			default:
				w.WriteHeader(429)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 65536)
			fn(w, r)
		})
	}
	mux.HandleFunc("GET /api/team", d.authenticated(d.team))
	route("team/{action}", d.authenticated(d.manage))
	route("setup", d.setup)
	route("signup", d.signup)
	route("login", d.login)
	route("passkey/start", d.passkeyStart)
	route("passkey/finish", d.passkeyFinish)
	route("register/start", d.authenticated(d.registerStart))
	route("register/finish", d.authenticated(d.registerFinish))
	route("remove", d.authenticated(d.removePasskeys))
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		_, err := d.db.ExecContext(r.Context(), "DELETE FROM console_sessions WHERE token_hash=$1", sessionHash(r))
		if internal(w, err) {
			return
		}
		setCookie(w, "", -1)
		w.WriteHeader(204)
	})
}
func setCookie(w http.ResponseWriter, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (d directory) session(w http.ResponseWriter, r *http.Request, id, method string) {
	token := randomHex(32)
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec("DELETE FROM console_sessions WHERE expires<=now() OR token_hash=$1", sessionHash(r))
	if internal(w, err) {
		return
	}
	res, err := tx.Exec(`INSERT INTO console_sessions(token_hash,admin_id,method)
 SELECT $1,id,$3 FROM admins WHERE id=$2 AND NOT disabled`, digest([]byte(token)), id, method)
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(401)
		return
	}
	if internal(w, tx.Commit()) {
		return
	}
	setCookie(w, token, 4*3600)
	w.WriteHeader(204)
}

type signIn struct{ Tenant, Login, Password, Code, Invitation string }

func readSignIn(w http.ResponseWriter, r *http.Request) (s signIn, ok bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&s) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return s, false
	}
	s.Tenant = strings.ToLower(strings.TrimSpace(s.Tenant))
	s.Login = strings.ToLower(strings.TrimSpace(s.Login))
	return s, true
}
func (d directory) setup(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !loginRE.MatchString(s.Login) {
		w.WriteHeader(400)
		return
	}
	var hash []byte
	tenant := s.Tenant
	if s.Invitation == "" {
		if !slugRE.MatchString(tenant) {
			w.WriteHeader(400)
			return
		}
		var exists bool
		err := d.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM tenants WHERE slug=$1)", tenant).Scan(&exists)
		if internal(w, err) {
			return
		}
		if exists {
			w.WriteHeader(409)
			return
		}
	} else {
		if !tokenRE.MatchString(s.Invitation) {
			w.WriteHeader(400)
			return
		}
		hash = digest([]byte(s.Invitation))
		err := d.db.QueryRowContext(r.Context(), `SELECT tenant FROM admin_invites WHERE token_hash=$1 AND expires>now()
   UNION ALL SELECT slug FROM tenants WHERE admin_hash=$1 AND NOT EXISTS(SELECT 1 FROM admins WHERE tenant=slug)`, hash).Scan(&tenant)
		if err != nil {
			w.WriteHeader(403)
			return
		}
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "WeRemote", AccountName: tenant + "/" + s.Login})
	if internal(w, err) {
		return
	}
	img, err := key.Image(256, 256)
	if internal(w, err) {
		return
	}
	var buf bytes.Buffer
	if internal(w, png.Encode(&buf, img)) {
		return
	}
	d.accounts.begin(w, ceremony{kind: "signup", session: sessionHash(r), tenant: tenant, login: s.Login, invitation: hash, secret: key.Secret()},
		map[string]string{"tenant": tenant, "secret": key.Secret(), "qr": base64.StdEncoding.EncodeToString(buf.Bytes())})
}

var sixDigits = regexp.MustCompile(`^[0-9]{6}$`)

// Return the matched time step so its consumption can be made atomic in SQL.
func otpStep(secret, code string, now time.Time) int64 {
	if !sixDigits.MatchString(code) {
		return -1
	}
	for _, shift := range []int64{0, -1, 1} {
		step := now.Unix()/30 + shift
		expected, err := totp.GenerateCode(secret, time.Unix(step*30, 0))
		if err == nil && subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return step
		}
	}
	return -1
}

func (d directory) signup(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	c, ok := d.accounts.take(r, "signup")
	if !ok || utf8.RuneCountInString(s.Password) < 14 || len(s.Password) > 72 || strings.TrimSpace(s.Password) == "" {
		w.WriteHeader(400)
		return
	}
	step := otpStep(c.secret, s.Code, time.Now())
	if step < 0 {
		w.WriteHeader(403)
		return
	}
	password, err := bcrypt.GenerateFromPassword([]byte(s.Password), 12)
	if internal(w, err) {
		return
	}
	id := randomHex(16)
	encrypted := d.accounts.box.Seal(nil, nil, []byte(c.secret), []byte(id))
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	owner := len(c.invitation) == 0
	if owner {
		if !d.accounts.allow("new-tenant", 10) {
			w.WriteHeader(429)
			return
		}
		_, err = tx.Exec("INSERT INTO tenants(slug) VALUES($1)", c.tenant)
	} else {
		// Lock the tenant before consuming either the single-use team invitation
		// or the old organization key during migration. Never join just by name.
		var locked string
		err = tx.QueryRow("SELECT slug FROM tenants WHERE slug=$1 FOR UPDATE", c.tenant).Scan(&locked)
		if err != nil {
			w.WriteHeader(403)
			return
		}
		res, e := tx.Exec(`UPDATE tenants SET admin_hash=NULL WHERE slug=$1 AND admin_hash=$2
   AND NOT EXISTS(SELECT 1 FROM admins WHERE tenant=$1)`, c.tenant, c.invitation)
		if internal(w, e) {
			return
		}
		n, _ := res.RowsAffected()
		owner = n == 1
		if !owner {
			err = tx.QueryRow("DELETE FROM admin_invites WHERE tenant=$1 AND token_hash=$2 AND expires>clock_timestamp() RETURNING tenant", c.tenant, c.invitation).Scan(&locked)
			if err != nil {
				w.WriteHeader(403)
				return
			}
		} else {
			if _, err = tx.Exec("DELETE FROM invitations WHERE tenant=$1", c.tenant); internal(w, err) {
				return
			}
			if _, err = tx.Exec("UPDATE devices SET decision='cancelled',pin_hash=NULL WHERE tenant=$1 AND decision IN ('pending','confirming','approved')", c.tenant); internal(w, err) {
				return
			}
		}
	}
	if err == nil {
		_, err = tx.Exec("INSERT INTO admins(id,tenant,login,password,otp,last_step,owner) VALUES($1,$2,$3,$4,$5,$6,$7)", id, c.tenant, c.login, password, encrypted, step, owner)
	}
	if err != nil {
		w.WriteHeader(409)
		return
	}
	if internal(w, tx.Commit()) {
		return
	}
	d.session(w, r, id, "totp")
}

func (d directory) login(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !slugRE.MatchString(s.Tenant) || !loginRE.MatchString(s.Login) || len(s.Password) > 72 || !sixDigits.MatchString(s.Code) {
		w.WriteHeader(401)
		return
	}
	if !d.accounts.allow("login:"+s.Tenant+"/"+s.Login, 5) {
		w.WriteHeader(429)
		return
	}
	var id string
	var hash, encrypted []byte
	err := d.db.QueryRowContext(r.Context(), "SELECT id,password,otp FROM admins WHERE tenant=$1 AND login=$2 AND NOT disabled", s.Tenant, s.Login).Scan(&id, &hash, &encrypted)
	if errors.Is(err, sql.ErrNoRows) {
		hash = d.accounts.dummy
	} else if internal(w, err) {
		return
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(s.Password)) != nil || id == "" || len(encrypted) < d.accounts.box.Overhead() {
		w.WriteHeader(401)
		return
	}
	seed, err := d.accounts.box.Open(nil, nil, encrypted, []byte(id))
	if internal(w, err) {
		return
	}
	step := otpStep(string(seed), s.Code, time.Now())
	clear(seed)
	if step < 0 {
		w.WriteHeader(401)
		return
	}
	res, err := d.db.ExecContext(r.Context(), "UPDATE admins SET last_step=$2 WHERE id=$1 AND NOT disabled AND last_step<$2", id, step)
	if internal(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		w.WriteHeader(401)
		return
	}
	d.session(w, r, id, "totp")
}
