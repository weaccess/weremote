package main

import (
	"crypto/tls"
	"database/sql"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

func server(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
}

func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "sync", "android-fetch", "windows-fetch":
			runClientSync(os.Args[1])
			return
		}
	}
	if len(os.Args) == 2 && os.Args[1] == "metrics" {
		readMetrics()
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "firebase-check" {
		if err := checkFirebase(); err != nil {
			log.Fatal(err)
		}
		log.Print("Firebase Cloud Messaging : configuration et envoi à blanc validés, aucune notification envoyée")
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "health" {
		c := http.Client{Timeout: 2 * time.Second}
		resp, err := c.Get("http://127.0.0.1:8080/health")
		if err != nil || resp.StatusCode != 204 {
			os.Exit(1)
		}
		resp.Body.Close()
		return
	}
	db, err := sql.Open("postgres", os.Getenv("DIRECTORY_DATABASE"))
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	defer db.Close()
	if len(os.Args) == 2 && os.Args[1] == "signup-status" {
		if err := signupStatus(db, os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "verify-restore" {
		if err := verifyRestore(db); err != nil {
			log.Fatalf("restauration refusée (%T)", err)
		}
		return
	}
	db.SetMaxOpenConns(12)
	d := directory{db: db, pilot: &controlSlot{}}
	if len(os.Args) != 1 {
		log.Fatal("usage: directory [health|firebase-check|metrics|verify-restore|signup-status]")
	}
	d.accounts, err = newAuth(os.Getenv("DIRECTORY_ORIGIN"), os.Getenv("DIRECTORY_AUTH_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	d.accounts.mail, err = configuredMailer()
	if err != nil {
		log.Fatal(err)
	}
	if err = d.accounts.configure(); err != nil {
		log.Fatal(err)
	}
	d.limits, err = loadLimits(d.accounts.origin.String())
	if err != nil {
		log.Fatal(err)
	}
	if d.accounts.mail == nil {
		log.Print("SMTP non configuré, inscriptions et invitations indisponibles")
	} else {
		d.accounts.mail.consoleHost = d.accounts.origin.Host
		d.accounts.mail.opsEnglish = os.Getenv("OPS_ALERT_LANGUAGE") == "en"
		d.accounts.opsEmail = signupRecipient()
	}
	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("initialisation PostgreSQL impossible (%T)", err)
	}
	if err := d.recordWindows(embeddedWindows()); err != nil {
		log.Fatalf("initialisation du catalogue Windows impossible (%T)", err)
	}
	// Only an existing verified owner can issue new organization invitations.
	// Resolve the identity once, before accepting requests. Never grant this
	// permission to an account registering later with a matching name.
	if address := os.Getenv("DIRECTORY_SIGNUP_INVITER"); address != "" && !d.accounts.policy.Signup {
		var retired bool
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM retired_grants WHERE grant_hash=$1)", digest([]byte("inviter:"+address))).Scan(&retired); err != nil {
			log.Fatal("Impossible de vérifier le droit d’invitation")
		}
		if retired {
			log.Print("Compte clôturé, invitations désactivées. Choisir un autre DIRECTORY_SIGNUP_INVITER.")
		} else if d.accounts.origin.Scheme != "https" || !validEmail(address) ||
			db.QueryRow("SELECT id FROM admins WHERE email=$1 AND owner AND NOT disabled", address).Scan(&d.accounts.registrar) != nil {
			log.Fatal("DIRECTORY_SIGNUP_INVITER requires HTTPS and an existing verified owner")
		}
	}
	// Detect a replaced or lost encryption key before accepting new accounts.
	var id string
	var encrypted []byte
	err = db.QueryRow("SELECT id,otp FROM admins WHERE otp IS NOT NULL AND NOT disabled LIMIT 1").Scan(&id, &encrypted)
	if err == nil {
		if len(encrypted) < d.accounts.box.Overhead() {
			log.Fatal("invalid encrypted TOTP record")
		}
		secret, e := d.accounts.box.Open(nil, nil, encrypted, []byte(id))
		clear(secret)
		if e != nil {
			log.Fatal("DIRECTORY_AUTH_KEY does not match stored TOTP data")
		}
	} else if err != sql.ErrNoRows {
		log.Fatal("unable to verify TOTP configuration")
	}
	var crt, key string
	config := &tls.Config{}
	host := os.Getenv("DIRECTORY_HOST")
	names := []string{host}
	if relay := os.Getenv("DIRECTORY_RELAY_HOST"); relay != "" {
		d.shared, err = sharedConfig(d.accounts.origin, host, relay, os.Getenv("DIRECTORY_LEGACY_HOST"), os.Getenv("DIRECTORY_ALLOWED_CIDRS"))
		if err != nil {
			log.Fatal(err)
		}
		names = d.shared.names()
	} else {
		d.privateAgent = privateAgentAuthority(host, os.Getenv("DIRECTORY_PORT"))
	}
	d.alerts, err = loadFirebase(os.Getenv("DIRECTORY_FIREBASE_DIR"), d.shared)
	if err != nil {
		log.Fatal(err)
	}
	if d.alerts != nil {
		log.Print("Firebase Cloud Messaging disponible en complément de la présence Android")
	}
	d.updates = &inventoryHub{}
	go d.updates.listen(os.Getenv("DIRECTORY_DATABASE"))
	go d.cleanupSecurity()
	if os.Getenv("DIRECTORY_WINDOWS_AUTO") == "preview" {
		d.configureWindowsFeed(windowsFolder)
	}
	if pin := os.Getenv("DIRECTORY_ANDROID_AUTO_CERT"); pin != "" {
		err = d.configureAndroidFeed("/published", pin)
	} else {
		err = d.configureAndroidRelease("/android", os.Getenv("DIRECTORY_ANDROID_SHA256"))
	}
	if err != nil {
		log.Fatal(err)
	}
	if host != "" && os.Getenv("DIRECTORY_USE_PEM") != "true" {
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(names...), Cache: autocert.DirCache("/data/acme")}
		config = m.TLSConfig()
	} else {
		crt, key = "/data/server.crt", "/data/server.key"
		if d.shared != nil {
			cert, err := tls.LoadX509KeyPair(crt, key)
			if err != nil {
				log.Fatal(err)
			}
			for _, name := range names {
				if cert.Leaf == nil || cert.Leaf.VerifyHostname(name) != nil {
					log.Fatalf("PEM certificate does not cover %s", name)
				}
			}
			config.Certificates = []tls.Certificate{cert}
		}
	}
	if err := d.retireTeamSessions(); err != nil {
		log.Fatalf("contrôle des sessions secondaires impossible (%T)", err)
	}
	go d.serveMetrics()
	if d.accounts.mail != nil {
		go sendNotices("member", d.nextNotice)
		if d.accounts.opsEmail != "" {
			log.Print("signup notices=enabled")
			go sendNotices("signup", d.nextSignupNotice)
			go sendNotices("device", d.nextDeviceNotice)
			go sendNotices("removal", d.nextRemovalNotice)
		}
	}
	// Windows routes verify a client certificate in middleware. The shared
	// listener also accepts temporary phone invitations and ACME challenges.
	config.MinVersion = tls.VersionTLS12
	config.ClientAuth = tls.RequestClientCert
	config.SessionTicketsDisabled = true
	if d.shared != nil {
		health := http.NewServeMux()
		admin := d.admin()
		health.Handle("GET /health", admin)
		go func() { log.Fatal(server("127.0.0.1:8080", health).ListenAndServe()) }()
		ln, err := net.Listen("tcp", ":8443")
		if err != nil {
			log.Fatal(err)
		}
		log.Fatal(d.shared.serve(ln, config, d.pilot, admin, d.public()))
	}
	ln, err := net.Listen("tcp4", "0.0.0.0:3478")
	if err != nil {
		log.Fatal(err)
	}
	go func() { log.Fatal(d.pilot.servePrivateTURN(ln)) }()
	go func() { log.Fatal(server(":8080", d.admin()).ListenAndServe()) }()
	public := server(":8443", d.public())
	public.TLSConfig = config
	log.Fatal(public.ListenAndServeTLS(crt, key))
}
