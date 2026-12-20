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
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	token := rand.Text()
	lab := api.NewLab(ln.Addr().String(), token, dir)
	defer lab.Close()
	srv := &http.Server{Handler: lab, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 12 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() { <-ctx.Done(); srv.Close() }()
	fmt.Printf("WeRemote • laboratoire local • lien privé\nhttp://%s/#%s\n", ln.Addr(), token)
	if err = srv.Serve(ln); err != http.ErrServerClosed {
		log.Print(err)
	}
}
