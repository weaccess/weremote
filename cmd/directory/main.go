package main

import (
	"crypto/tls"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

func server(addr string, h http.Handler) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
}

func main() {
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
	db.SetMaxOpenConns(12)
	d := directory{db: db, pilot: &controlSlot{}}
	if len(os.Args) != 1 {
		log.Fatal("usage: directory [health]")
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
	if d.accounts.mail == nil {
		log.Print("SMTP non configuré, inscriptions et invitations indisponibles")
	}
	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("initialisation PostgreSQL impossible (%T)", err)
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
	if host := os.Getenv("DIRECTORY_HOST"); host != "" {
		m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(host), Cache: autocert.DirCache("/data/acme")}
		config = m.TLSConfig()
	} else {
		crt, key = "/data/server.crt", "/data/server.key"
	}
	// The ACME TLS-ALPN challenge has no client certificate. Device endpoints
	// require one in middleware, including on resumed connections.
	config.MinVersion = tls.VersionTLS12
	config.ClientAuth = tls.RequestClientCert
	config.SessionTicketsDisabled = true
	go func() { log.Fatal(server(":8080", d.admin()).ListenAndServe()) }()
	public := server(":8443", d.public())
	public.TLSConfig = config
	log.Fatal(public.ListenAndServeTLS(crt, key))
}
