package main

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"
)

const (
	cloudAgent    = "directory.remote.weaccess.pro"
	cloudWeb      = "remote.weaccess.pro"
	cloudPackage  = "pro.weaccess.assist"
	alertLifetime = 24 * time.Hour
)

// This is the entire public configuration sent over the enrolled mTLS channel.
// Never serialize either Google file or the service account into the console.
type firebaseOptions struct {
	Project string `json:"projectId"`
	Sender  string `json:"sender"`
	App     string `json:"appId"`
	Key     string `json:"apiKey"`
}

type alertPhone struct{ tenant, device string }
type alertRoute struct {
	binding, token string
	expires, next  time.Time
}
type cloudAlerts struct {
	options firebaseOptions
	client  *http.Client
	mu      sync.Mutex
	routes  map[alertPhone]alertRoute
	// Invalid tokens must not be re-registered by the next presence poll.
	invalid map[alertPhone][]byte
}

var (
	invalidFirebase     = errors.New("configuration Firebase invalide, vérifier les deux fichiers JSON et le projet")
	routePattern        = regexp.MustCompile(`^([a-f0-9]{32})\.([A-Za-z0-9_:-]{20,})$`)
	invalidRegistration = errors.New("enregistrement FCM expiré")
	alertFailure        = errors.New("notification Firebase indisponible")
)

func loadFirebase(folder string, shared *sharedPort) (*cloudAlerts, error) {
	if folder == "" {
		return nil, nil
	}
	if shared == nil || shared.web != cloudWeb || shared.agent != cloudAgent || shared.port != "443" {
		return nil, errors.New("Firebase réservé au domaine cloud WeRemote sur le port 443")
	}
	var mobile struct {
		Project struct {
			ID     string `json:"project_id"`
			Number string `json:"project_number"`
		} `json:"project_info"`
		Clients []struct {
			Info struct {
				App     string `json:"mobilesdk_app_id"`
				Android struct {
					Package string `json:"package_name"`
				} `json:"android_client_info"`
			} `json:"client_info"`
			Keys []struct {
				Key string `json:"current_key"`
			} `json:"api_key"`
		} `json:"client"`
	}
	var account struct {
		Type    string `json:"type"`
		Project string `json:"project_id"`
		Email   string `json:"client_email"`
		Key     string `json:"private_key"`
		ID      string `json:"private_key_id"`
	}
	for file, target := range map[string]any{"google-services.json": &mobile, "service-account.json": &account} {
		data, err := os.ReadFile(filepath.Join(folder, file))
		if err != nil {
			return nil, errors.New("fichier Firebase absent ou illisible : " + file)
		}
		if len(data) > 1024*1024 || json.Unmarshal(data, target) != nil {
			return nil, invalidFirebase
		}
	}
	options := firebaseOptions{Project: mobile.Project.ID, Sender: mobile.Project.Number}
	for _, client := range mobile.Clients {
		if client.Info.Android.Package != cloudPackage {
			continue
		}
		if options.App != "" || len(client.Keys) == 0 {
			return nil, invalidFirebase
		}
		options.App, options.Key = client.Info.App, client.Keys[0].Key
	}
	if !regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`).MatchString(options.Project) ||
		!regexp.MustCompile(`^[0-9]{5,20}$`).MatchString(options.Sender) ||
		!regexp.MustCompile(`^1:`+options.Sender+`:android:[a-f0-9]{8,64}$`).MatchString(options.App) ||
		!regexp.MustCompile(`^AIza[A-Za-z0-9_-]{35}$`).MatchString(options.Key) ||
		account.Type != "service_account" || account.Project != options.Project ||
		!strings.HasSuffix(account.Email, "@"+options.Project+".iam.gserviceaccount.com") || account.ID == "" {
		return nil, invalidFirebase
	}
	block, _ := pem.Decode([]byte(account.Key))
	if block == nil {
		return nil, invalidFirebase
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if _, ok := parsed.(*rsa.PrivateKey); err != nil || !ok {
		return nil, invalidFirebase
	}
	// Endpoints and scope are fixed, including for OAuth. Never follow a redirect
	// with an assertion, a bearer token, or a registration identifier.
	auth := jwt.Config{Email: account.Email, PrivateKey: []byte(account.Key), PrivateKeyID: account.ID,
		TokenURL: "https://oauth2.googleapis.com/token", Scopes: []string{"https://www.googleapis.com/auth/firebase.messaging"}}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	api := &http.Client{Timeout: 6 * time.Second, CheckRedirect: client.CheckRedirect, Transport: &oauth2.Transport{Source: auth.TokenSource(ctx)}}
	return &cloudAlerts{options: options, client: api, routes: make(map[alertPhone]alertRoute), invalid: make(map[alertPhone][]byte)}, nil
}

// In-memory only. The client renews the route on authenticated presence. A
// restart deliberately forgets offline phones until they check in again.
func (a *cloudAlerts) register(phone alertPhone, header string, now time.Time) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	fields := routePattern.FindStringSubmatch(header)
	if fields == nil || len(header) > 32+1+1024 {
		delete(a.routes, phone)
		delete(a.invalid, phone)
		return
	}
	r := a.routes[phone]
	if invalid := a.invalid[phone]; invalid != nil {
		if bytes.Equal(invalid, digest([]byte(fields[2]))) {
			return
		}
		delete(a.invalid, phone)
	}
	r.binding, r.token, r.expires = fields[1], fields[2], now.Add(alertLifetime)
	a.routes[phone] = r
}

func (a *cloudAlerts) prune(now time.Time) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for phone, r := range a.routes {
		if !r.expires.After(now) {
			delete(a.routes, phone)
			delete(a.invalid, phone)
		}
	}
}

func (a *cloudAlerts) available(phone alertPhone, now time.Time) bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	r := a.routes[phone]
	return r.expires.After(now) && r.token != ""
}

func (a *cloudAlerts) send(ctx context.Context, phone alertPhone) int {
	now := time.Now()
	a.mu.Lock()
	r, ok := a.routes[phone]
	if !ok || !r.expires.After(now) || r.token == "" {
		a.mu.Unlock()
		return http.StatusConflict
	}
	if r.next.After(now) {
		a.mu.Unlock()
		return http.StatusTooManyRequests
	}
	r.next = now.Add(time.Minute)
	a.routes[phone] = r
	a.mu.Unlock()
	err := a.deliver(ctx, r)
	if err == nil {
		return http.StatusAccepted
	}
	if errors.Is(err, invalidRegistration) {
		a.mu.Lock()
		// An older HTTP response must not invalidate a newly rotated token.
		if current := a.routes[phone]; current.token == r.token {
			a.invalid[phone] = digest([]byte(r.token))
			current.token = ""
			a.routes[phone] = current
		}
		a.mu.Unlock()
		return http.StatusConflict
	}
	return http.StatusServiceUnavailable
}

func checkFirebase() error {
	origin, err := url.Parse(os.Getenv("DIRECTORY_ORIGIN"))
	if err != nil {
		return invalidFirebase
	}
	shared, err := sharedConfig(origin, os.Getenv("DIRECTORY_HOST"), os.Getenv("DIRECTORY_RELAY_HOST"), os.Getenv("DIRECTORY_LEGACY_HOST"), os.Getenv("DIRECTORY_ALLOWED_CIDRS"))
	if err != nil {
		return err
	}
	a, err := loadFirebase(os.Getenv("DIRECTORY_FIREBASE_DIR"), shared)
	if err != nil {
		return err
	}
	if a == nil {
		return errors.New("DIRECTORY_FIREBASE_DIR absent ou vide")
	}
	return a.post(context.Background(), map[string]any{"validate_only": true,
		"message": map[string]any{"topic": "weremote-validation", "data": map[string]string{"event": "test"}}}, true)
}

func (a *cloudAlerts) deliver(ctx context.Context, r alertRoute) error {
	// Only a user-visible support alert. No device name, session proof, URL,
	// tenant or operator is carried by Firebase. The binding is not a credential.
	return a.post(ctx, map[string]any{"message": map[string]any{
		"token": r.token, "data": map[string]string{"event": "support.v1", "binding": r.binding},
		"android": map[string]string{"priority": "HIGH", "ttl": "30s", "collapse_key": "assistance", "restricted_package_name": cloudPackage},
	}}, false)
}

func (a *cloudAlerts) post(ctx context.Context, payload map[string]any, validate bool) (failure error) {
	defer func() {
		if failure != nil && !validate {
			serviceCounters.firebase.Add(1)
		}
	}()
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", "https://fcm.googleapis.com/v1/projects/"+a.options.Project+"/messages:send", bytes.NewReader(body))
	if err != nil {
		return alertFailure
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return alertFailure
	}
	defer resp.Body.Close()
	response := io.LimitReader(resp.Body, 16384)
	if resp.StatusCode == 200 {
		if validate {
			return nil
		}
		var result struct{ Name string }
		if json.NewDecoder(response).Decode(&result) == nil && result.Name != "" {
			return nil
		}
		return alertFailure
	}
	if resp.StatusCode == 404 {
		var failure struct {
			Error struct {
				Details []struct {
					Code string `json:"errorCode"`
				}
			}
		}
		if json.NewDecoder(response).Decode(&failure) == nil {
			for _, detail := range failure.Error.Details {
				if detail.Code == "UNREGISTERED" {
					return invalidRegistration
				}
			}
		}
	}
	log.Printf("Firebase : alerte refusée (HTTP %d)", resp.StatusCode)
	return alertFailure
}

// A hint alone can neither grant a session nor write last_seen/ready_until.
// Only the phone's authenticated ready request can republish its ephemeral key.
func (d directory) notifyPhone(w http.ResponseWriter, r *http.Request, tenant string) {
	p := current(r)
	if d.alerts == nil || d.shared == nil {
		w.WriteHeader(404)
		return
	}
	if r.TLS == nil || p.Role != "admin" || !p.VerifiedEmail || !validEmail(p.Login) {
		w.WriteHeader(403)
		return
	}
	if rejectLimit(w, d.pilot.seats.status(d.limits, p).Reason) {
		return
	}
	if !d.accounts.allow("phone-notify:"+p.ID, 6) {
		w.WriteHeader(429)
		return
	}
	phone := alertPhone{tenant, r.PathValue("id")}
	if !requestID.MatchString(phone.device) {
		w.WriteHeader(404)
		return
	}
	var offline bool
	err := d.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM devices
        WHERE tenant=$1 AND id=$2 AND android AND control_capable AND revoked IS NULL AND expires>now()
        AND (ready_until IS NULL OR ready_until<=now()))`, tenant, phone.device).Scan(&offline)
	if internal(w, err) {
		return
	}
	if !offline || !d.alerts.available(phone, time.Now()) {
		w.WriteHeader(409)
		return
	}
	status := d.alerts.send(r.Context(), phone)
	if status == http.StatusAccepted {
		d.audit(p.ID, "android_notify", peerIP(r))
	}
	w.WriteHeader(status)
}

func (d directory) remindPhone(parent context.Context, c *phoneCall, admin, ip string) {
	ctx, cancel := context.WithTimeout(parent, 7*time.Second)
	defer cancel()
	var waiting bool
	err := d.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM devices
        WHERE tenant=$1 AND id=$2 AND request_id=$3 AND console_session=$4
        AND android AND revoked IS NULL AND expires>now() AND ready_until>now()
        AND decision='pending' AND decision_until>now()
        AND EXISTS(SELECT 1`+validSessionForPhone+`))`, c.tenant, c.device, c.id, c.token).Scan(&waiting)
	if err != nil || !waiting || ctx.Err() != nil {
		return
	}
	if d.alerts.send(ctx, alertPhone{c.tenant, c.device}) == http.StatusAccepted {
		d.audit(admin, "android_notify", ip)
	}
}
