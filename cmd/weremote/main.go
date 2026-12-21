package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/weaccess/weremote/agent"
	"github.com/weaccess/weremote/api"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Dir(exe)
	var hub *agent.Hub
	listen := "127.0.0.1:0"
	var ports publishedPorts
	if len(os.Args) > 1 {
		if len(os.Args) == 2 && (os.Args[1] == "hub" || os.Args[1] == "agent") {
			isHub := os.Args[1] == "hub"
			cfg, err := agent.Identity("/run/identity", isHub)
			if err != nil {
				log.Fatal(err)
			}
			if !isHub {
				if err = agent.Run(ctx, os.Getenv("WEREMOTE_HUB"), dir, cfg); err != nil {
					log.Fatal(err)
				}
				return
			}
			hub = agent.NewHub(ctx)
			ws := &http.Server{Addr: ":8443", Handler: hub, TLSConfig: cfg, ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8192}
			defer ws.Close()
			go func() {
				if err := ws.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
					log.Fatal(err)
				}
			}()
		} else if len(os.Args) != 2 || (os.Args[1] != "compose" && os.Args[1] != "health") {
			log.Fatal("usage: weremote [compose|health|hub|agent]")
		}
		var err error
		ports, err = composePorts()
		if err != nil {
			log.Fatal(err)
		}
		if os.Args[1] == "health" {
			if err = checkHealth(ports.httpHost); err != nil {
				log.Fatal(err)
			}
			return
		}
		listen = httpListen
	}
	for _, file := range []string{"probe", "pattern/.ready", "codec.js", "TAILREMOTE-LICENSE"} {
		if _, err := os.Stat(filepath.Join(dir, file)); err != nil {
			log.Fatal("Exécuter make build avant le démarrage. ", err)
		}
	}
	ln, err := net.Listen("tcp4", listen)
	if err != nil {
		log.Fatal(err)
	}
	token := rand.Text()
	if ports.httpHost == "" {
		ports.httpHost = ln.Addr().String()
	}
	lab := api.NewWithAgent(ports.httpHost, token, dir, ports.turnPort, hub)
	defer lab.Close()
	srv := &http.Server{Handler: lab, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	go func() { <-ctx.Done(); srv.Close() }()
	link := fmt.Sprintf("http://%s/#%s\n", ports.httpHost, token)
	if ports.turnPort != 0 {
		if err = os.WriteFile(linkPath, []byte(link), 0600); err != nil {
			log.Fatal(err)
		}
		defer os.Remove(linkPath)
		log.Print("WeRemote prêt. Lien privé via docker compose exec -T weremote cat /run/weremote/url")
	} else {
		fmt.Print("WeRemote • laboratoire local • lien privé\n", link)
	}
	if err = srv.Serve(ln); err != http.ErrServerClosed {
		log.Print(err)
	}
}
