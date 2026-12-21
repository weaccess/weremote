package main

import (
	"crypto/tls"
	"database/sql"
	"fmt"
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
	d := directory{db, &controlSlot{}}
	if len(os.Args) == 3 && (os.Args[1] == "create" || os.Args[1] == "rotate") {
		key, err := d.adminKey(os.Args[2], os.Args[1] == "rotate")
		if err != nil {
			log.Fatal("Organisation incorrecte, déjà créée ou introuvable. Vérifier également PostgreSQL.")
		}
		fmt.Println(key)
		return
	}
	if len(os.Args) != 1 {
		log.Fatal("usage: directory [create|rotate nom-organisation]")
	}
	if _, err := db.Exec(schema); err != nil {
		log.Fatalf("initialisation PostgreSQL impossible (%T)", err)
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
