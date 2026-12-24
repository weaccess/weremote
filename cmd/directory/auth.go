package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

type ceremony struct {
	fallbackSince                                 sql.NullTime
	kind, tenant, login, secret, purpose, adminID string
	role, site, group                             string
	codeHash, passwordHash, backupHash            []byte
	invitation, session                           []byte
	web                                           *wa.SessionData
	until                                         time.Time
}
type authService struct {
	policy     registrationPolicy
	registrar  string // existing verified owner ID, never returned by /api/options
	opsEmail   string // private to the controller, never part of registrationPolicy
	origin     *url.URL
	box        cipher.AEAD
	web        *wa.WebAuthn
	mu         sync.Mutex
	pending    map[string]ceremony
	counters   map[string]int
	reset      time.Time
	workers    chan struct{}
	dummy      []byte
	mail       *mailer
	deliveries chan struct{}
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
	return &authService{deliveries: make(chan struct{}, 4), origin: u, box: box, web: web, pending: make(map[string]ceremony), workers: make(chan struct{}, 4), dummy: dummy}, nil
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
		if !item.until.After(now) || ((c.kind == "factor" || c.kind == "closure") && item.kind == c.kind && item.adminID == c.adminID) {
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
			ip := peerIP(r)
			if !a.allow("global", 300) || !a.allow("ip:"+ip, 100) {
				d.audit("", "auth_limited", ip)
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
	mux.HandleFunc("GET /api/options", func(w http.ResponseWriter, r *http.Request) { reply(w, a.policy) })
	mux.HandleFunc("GET /api/team", d.authenticated(d.team))
	route("team/{action}", d.authenticated(d.manage))
	route("request", d.requestLink)
	route("forgot", d.requestLink)
	route("reset", d.resetPassword)
	route("backup", d.authenticated(d.backupCodes))
	mux.HandleFunc("GET /api/security", d.authenticated(d.events))
	mux.HandleFunc("GET /api/console-networks", d.authenticated(d.networks))
	mux.HandleFunc("PUT /api/console-networks", d.authenticated(d.networks))
	route("migrate", d.requestLink)
	route("bootstrap", d.requestLink)
	route("confirm", d.confirmMigration)
	route("factor", d.factor)
	route("factor/email", d.emailFactor)
	route("email-fallback/{action}", d.authenticated(d.setEmailFallback))
	route("setup", d.setup)
	route("signup", d.signup)
	route("closure/start", d.authenticated(d.startClosure))
	route("closure/finish", d.authenticated(d.finishClosure))
	route("login", d.login)
	route("passkey/start", d.passkeyStart)
	route("passkey/finish", d.passkeyFinish)
	route("register/start", d.authenticated(d.registerStart))
	route("register/finish", d.authenticated(d.registerFinish))
	route("remove", d.authenticated(d.removePasskeys))
	route("forget", d.authenticated(func(w http.ResponseWriter, r *http.Request, _ string) {
		if _, err := d.db.ExecContext(r.Context(), "DELETE FROM trusted_browsers WHERE admin_id=$1", current(r).ID); internal(w, err) {
			return
		}
		http.SetCookie(w, &http.Cookie{Name: trustCookie, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		var id string
		err := d.db.QueryRowContext(r.Context(), "DELETE FROM console_sessions WHERE token_hash=$1 RETURNING admin_id", sessionHash(r)).Scan(&id)
		if err == nil {
			d.audit(id, "logout", peerIP(r))
		} else if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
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

func (d directory) session(w http.ResponseWriter, r *http.Request, c ceremony, remember bool) {
	id, method := c.adminID, c.purpose
	token := randomHex(32)
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if !d.networkCheck(w, r, tx, "", id) {
		return
	}
	// Do not accept a password verified before a concurrent password reset.
	var active string
	err = tx.QueryRow(`SELECT id FROM admins WHERE id=$1 AND NOT disabled AND ($2::bytea IS NULL OR password=$2)
        AND ($3 <> 'email_fallback' OR (otp IS NOT NULL AND email=$4 AND email_fallback_since=$5))
        FOR UPDATE`, id, c.passwordHash, method, c.login, c.fallbackSince).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(401)
		return
	}
	if internal(w, err) {
		return
	}
	if method == "backup" {
		err = tx.QueryRow("DELETE FROM backup_codes WHERE admin_id=$1 AND code_hash=$2 RETURNING admin_id", id, c.backupHash).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) {
			tx.Rollback()
			d.audit(id, "backup_failed", peerIP(r))
			w.WriteHeader(401)
			return
		}
		if internal(w, err) {
			return
		}
	}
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
	if _, err = tx.Exec("DELETE FROM trusted_browsers WHERE expires<=now()"); internal(w, err) {
		return
	}
	if remember && d.accounts.policy.Trust && (method == "email" || method == "totp") {
		key := randomHex(32)
		if _, err = tx.Exec("INSERT INTO trusted_browsers(token_hash,admin_id) VALUES($1,$2)", digest([]byte(key)), id); internal(w, err) {
			return
		}
		http.SetCookie(w, &http.Cookie{Name: trustCookie, Value: key, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: 7 * 86400})
	}
	if internal(w, tx.Commit()) {
		return
	}
	d.audit(id, "signin_"+method, peerIP(r))
	setCookie(w, token, 4*3600)
	w.WriteHeader(204)
}

type signIn struct {
	Tenant, Login, Password, Code, Email, Token, Language, Factor, ID, Role, Site, Group, Name, Captcha string
	Trust, Force                                                                                        bool
}

func validLabel(s string) bool {
	return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= 64 && strings.IndexFunc(s, unicode.IsControl) == -1
}
func readSignIn(w http.ResponseWriter, r *http.Request) (s signIn, ok bool) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 6144))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&s) != nil || decoder.Decode(new(any)) != io.EOF {
		w.WriteHeader(400)
		return s, false
	}
	s.Tenant = strings.ToLower(strings.TrimSpace(s.Tenant))
	s.Email = strings.ToLower(strings.TrimSpace(s.Email))
	s.Login = strings.ToLower(strings.TrimSpace(s.Login))
	return s, true
}
func (d directory) setup(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !tokenRE.MatchString(s.Token) {
		w.WriteHeader(400)
		return
	}
	hash := digest([]byte(s.Token))
	l, err := d.getLink(r.Context(), hash)
	if err != nil {
		w.WriteHeader(403)
		return
	}
	if l.Purpose != "create" && !d.networkCheck(w, r, nil, l.Tenant, "") {
		return
	}
	if l.Purpose == "migrate" {
		reply(w, map[string]string{"purpose": l.Purpose, "email": l.Email, "tenant": l.Tenant})
		return
	}
	tenant := l.Tenant
	s.Login = l.Email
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
	d.accounts.begin(w, ceremony{kind: "signup", purpose: l.Purpose, session: sessionHash(r), tenant: tenant, login: s.Login, invitation: hash, secret: key.Secret()},
		map[string]string{"tenant": tenant, "email": l.Email, "purpose": l.Purpose, "secret": key.Secret(), "qr": base64.StdEncoding.EncodeToString(buf.Bytes())})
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
	if !ok || !validLabel(s.Name) || !validPassword(s.Password) {
		w.WriteHeader(400)
		return
	}
	if s.Factor != "totp" && s.Factor != "email" {
		w.WriteHeader(400)
		return
	}
	var encrypted []byte
	id := randomHex(16)
	var step int64
	if s.Factor == "totp" {
		step = otpStep(c.secret, s.Code, time.Now())
		if step < 0 {
			w.WriteHeader(403)
			return
		}
		encrypted = d.accounts.box.Seal(nil, nil, []byte(c.secret), []byte(id))
	}
	password, err := bcrypt.GenerateFromPassword([]byte(s.Password), 12)
	if internal(w, err) {
		return
	}
	tx, err := d.db.BeginTx(r.Context(), nil)
	if internal(w, err) {
		return
	}
	defer tx.Rollback()
	if c.purpose == "create" && !d.accounts.allow("new-tenant", 10) {
		w.WriteHeader(429)
		return
	}
	owner, err := d.consumeSignup(tx, &c)
	if errors.Is(err, errUserLimit) {
		rejectLimit(w, "quota_users")
		return
	}
	if err == nil && c.purpose != "create" && !d.networkCheck(w, r, tx, c.tenant, "") {
		return
	}
	if err == nil {
		_, err = tx.Exec("INSERT INTO admins(id,tenant,login,password,otp,last_step,owner,email,full_name,role,scope_site,scope_team,locale) VALUES($1,$2,$3,$4,$5,$6,$7,$3,$8,$9,$10,$11,CASE WHEN $12='en' THEN 'en' ELSE 'fr' END)", id, c.tenant, c.login, password, encrypted, step, owner, s.Name, c.role, c.site, c.group, s.Language)
	}
	if err == nil && c.purpose == "invite" {
		_, err = tx.Exec("INSERT INTO member_notices(member_id,role) VALUES($1,$2)", id, c.role)
	}
	if err == nil && c.purpose == "create" {
		err = d.queueSignupNotice(tx, "activated", c.tenant, c.login)
	}
	if err != nil {
		w.WriteHeader(409)
		return
	}
	if internal(w, tx.Commit()) {
		return
	}
	// The single-use link has just verified control of the mailbox.
	d.audit(id, "activated", peerIP(r))
	d.session(w, r, ceremony{adminID: id, purpose: s.Factor, passwordHash: password}, false)
}

func (d directory) verifyPassword(w http.ResponseWriter, r *http.Request, s signIn, legacy bool) (string, []byte, bool) {
	key := s.Email
	if legacy {
		key = s.Tenant + "/" + s.Login
	}
	if len(s.Password) > 72 || s.Password == "" {
		w.WriteHeader(401)
		return "", nil, false
	}
	if !d.allowPublicPassword(w, r, s.Captcha) || !d.allowPassword(w, r, key) {
		return "", nil, false
	}
	var id string
	var hash []byte
	var err error
	if legacy {
		err = d.db.QueryRowContext(r.Context(), "SELECT id,password FROM admins WHERE email IS NULL AND tenant=$1 AND login=$2 AND NOT disabled", s.Tenant, s.Login).Scan(&id, &hash)
	} else {
		err = d.db.QueryRowContext(r.Context(), "SELECT id,password FROM admins WHERE email=$1 AND NOT disabled", s.Email).Scan(&id, &hash)
	}
	if errors.Is(err, sql.ErrNoRows) {
		hash = d.accounts.dummy
	} else if internal(w, err) {
		return "", nil, false
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(s.Password)) != nil || id == "" {
		d.audit(id, "signin_failed", peerIP(r))
		w.WriteHeader(401)
		return "", nil, false
	}
	if !d.networkCheck(w, r, nil, "", id) {
		return "", nil, false
	}
	if legacy && !d.consumeOTP(r, id, s.Code) {
		w.WriteHeader(401)
		return "", nil, false
	}
	return id, hash, true
}

func (d directory) consumeOTP(r *http.Request, id, code string) bool {
	var encrypted []byte
	err := d.db.QueryRowContext(r.Context(), "SELECT otp FROM admins WHERE id=$1 AND NOT disabled", id).Scan(&encrypted)
	if err != nil || len(encrypted) < d.accounts.box.Overhead() {
		return false
	}
	seed, err := d.accounts.box.Open(nil, nil, encrypted, []byte(id))
	if err != nil {
		return false
	}
	step := otpStep(string(seed), code, time.Now())
	clear(seed)
	if step < 0 {
		return false
	}
	res, err := d.db.ExecContext(r.Context(), "UPDATE admins SET last_step=$2 WHERE id=$1 AND NOT disabled AND last_step<$2", id, step)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (d directory) login(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	if !validEmail(s.Email) || s.Tenant != "" || s.Login != "" {
		w.WriteHeader(400)
		return
	}
	id, hash, ok := d.verifyPassword(w, r, s, false)
	if !ok {
		return
	}
	c := ceremony{kind: "factor", adminID: id, session: sessionHash(r), purpose: "totp", passwordHash: hash}
	if s.Factor == "backup" {
		c.purpose = "backup"
		d.accounts.begin(w, c, map[string]string{"factor": c.purpose})
		return
	}
	if !s.Force && d.trusted(r, id) {
		c.purpose = "trusted"
		d.session(w, r, c, false)
		return
	}
	var byMail bool
	if err := d.db.QueryRowContext(r.Context(), `SELECT otp IS NULL,email_fallback_since FROM admins
        WHERE id=$1 AND email=$2 AND NOT disabled`, id, s.Email).Scan(&byMail, &c.fallbackSince); err != nil {
		w.WriteHeader(401)
		return
	}
	c.login = s.Email
	if byMail {
		c.purpose = "email"
		d.sendLoginCode(w, r, c, s.Language)
		return
	}
	d.accounts.begin(w, c, map[string]any{"factor": c.purpose, "emailFallback": c.fallbackSince.Valid && d.accounts.mail != nil})
}

// Exchange a live password-verified TOTP challenge for a single email attempt.
// The only possible recipient is the account's verified address.
func (d directory) emailFactor(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	c, ok := d.accounts.take(r, "factor")
	if !ok || c.purpose != "totp" || !c.fallbackSince.Valid || s.Email != "" {
		w.WriteHeader(401)
		return
	}
	if !d.networkCheck(w, r, nil, "", c.adminID) {
		return
	}
	var allowed bool
	err := d.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM admins
        WHERE id=$1 AND NOT disabled AND password=$2 AND email=$3 AND otp IS NOT NULL AND email_fallback_since=$4)`,
		c.adminID, c.passwordHash, c.login, c.fallbackSince).Scan(&allowed)
	if internal(w, err) {
		return
	}
	if !allowed {
		w.WriteHeader(401)
		return
	}
	c.purpose = "email_fallback"
	d.sendLoginCode(w, r, c, s.Language)
}

func (d directory) sendLoginCode(w http.ResponseWriter, r *http.Request, c ceremony, language string) {
	if d.accounts.mail == nil {
		w.WriteHeader(503)
		return
	}
	if !d.accounts.allow("mfa:"+c.adminID, 3) {
		w.WriteHeader(429)
		return
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if internal(w, err) {
		return
	}
	code := fmt.Sprintf("%06d", n)
	c.codeHash = digest([]byte(code))
	if d.accounts.mail.deliver(c.login, factorContent(code, language == "en")) != nil {
		w.WriteHeader(503)
		return
	}
	if c.purpose == "email_fallback" {
		d.audit(c.adminID, "email_fallback_sent", peerIP(r))
	}
	d.accounts.begin(w, c, map[string]string{"factor": c.purpose})
}

func (d directory) factor(w http.ResponseWriter, r *http.Request) {
	s, ok := readSignIn(w, r)
	if !ok {
		return
	}
	c, ok := d.accounts.take(r, "factor")
	if !ok {
		w.WriteHeader(401)
		return
	}
	if c.purpose == "backup" || len(s.Code) >= 26 {
		c.purpose = "backup"
		c.backupHash = backupDigest(c.adminID, s.Code)
		d.session(w, r, c, false)
		return
	}
	switch c.purpose {
	case "totp":
		ok = d.consumeOTP(r, c.adminID, s.Code)
	case "email", "email_fallback":
		ok = sixDigits.MatchString(s.Code) && subtle.ConstantTimeCompare(c.codeHash, digest([]byte(s.Code))) == 1
	default:
		ok = false
	}
	if !ok {
		d.audit(c.adminID, "mfa_failed", peerIP(r))
		w.WriteHeader(401)
		return
	}
	d.session(w, r, c, s.Trust)
}
