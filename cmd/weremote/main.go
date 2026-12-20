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

	"github.com/weaccess/weremote/api"
)

func main() {
	listen := "127.0.0.1:0"
	var ports publishedPorts
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || (os.Args[1] != "compose" && os.Args[1] != "health") {
			log.Fatal("usage: weremote [compose|health]")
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
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Dir(exe)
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
	lab := api.NewLab(ports.httpHost, token, dir, ports.turnPort)
	defer lab.Close()
	srv := &http.Server{Handler: lab, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
