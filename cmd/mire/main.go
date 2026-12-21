// Foreground-only remote synthetic endpoint. The only possible data source
// is the bundled TailRTC test pattern. No service or installer is involved.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/weaccess/weremote/agent"
)

func createIdentity(dir string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return err
	}
	now := time.Now()
	cert := x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "WeRemote Mire"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(7 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return err
	}
	raw, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	for _, file := range []struct {
		name, kind string
		bytes      []byte
	}{
		{"identity.key", "PRIVATE KEY", raw},
		{"identity.crt", "CERTIFICATE", der},
	} {
		f, err := os.OpenFile(filepath.Join(dir, file.name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		err = pem.Encode(f, &pem.Block{Type: file.kind, Bytes: file.bytes})
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
	}
	return nil
}

func address(host string) (string, error) {
	// No URL, path, credentials or proxy settings accepted.
	if strings.ContainsAny(host, "/?#@%\\ \r\n\t") {
		return "", errors.New("adresse invalide")
	}
	port := "443"
	if strings.Contains(host, ":") && net.ParseIP(host) == nil {
		var err error
		host, port, err = net.SplitHostPort(host)
		if err != nil {
			return "", err
		}
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || host == "" {
		return "", errors.New("adresse ou port invalide")
	}
	return "wss://" + net.JoinHostPort(host, port), nil
}

func execute() error {
	if len(os.Args) != 2 {
		return errors.New("usage WeRemote-Mire.exe init | adresse-du-serveur[:port]")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	if os.Args[1] == "init" {
		if err := createIdentity(dir); err != nil {
			return err
		}
		fmt.Println("Identité créée pour 7 jours. Transférer uniquement identity.crt au serveur. Garder identity.key sur ce poste.")
		return nil
	}
	addr, err := address(os.Args[1])
	if err != nil {
		return err
	}
	cfg, err := agent.Identity(dir, false)
	if err != nil {
		return err
	}
	if leaf := cfg.Certificates[0].Leaf; leaf != nil && time.Now().After(leaf.NotAfter) {
		return errors.New("certificat du poste expiré")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	log.Printf("Mire synthétique uniquement · %s · arrêt par Ctrl+C ou après 15 minutes", addr)
	return agent.Run(ctx, addr, dir, cfg)
}

func main() {
	if err := execute(); err != nil {
		log.Fatal(err)
	}
}
