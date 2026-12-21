// The only application messages are one SDP exchange and WebRTC datagrams.
// A fresh, mutually authenticated WebSocket is consumed by each session.
package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/coder/websocket"
	"github.com/weaccess/weremote/integrations/tailremote"
)

const path = "/v1/mire"
const protocol = "weremote.mire.v1"
const maxDatagram = 2048

// A mobile network change may lose every byte without a TCP reset. Both
// peers need an independent deadline, including while waiting for an offer.
// The normal SDP/datagram reader processes the WebSocket control frames.
const pingInterval = 5 * time.Second
const pongTimeout = 5 * time.Second

func watchLink(ctx context.Context, c *websocket.Conn) context.CancelFunc {
	ctx, stop := context.WithCancel(ctx)
	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				deadline, cancel := context.WithTimeout(ctx, pongTimeout)
				err := c.Ping(deadline)
				cancel()
				if err != nil {
					c.CloseNow()
					return
				}
			}
		}
	}()
	return stop
}

// Each side has its own self-signed leaf and the other side's public certificate.
// The fixed server name identifies the service independently of its routing address.
func Identity(dir string, server bool) (*tls.Config, error) {
	own, err := tls.LoadX509KeyPair(filepath.Join(dir, "identity.crt"), filepath.Join(dir, "identity.key"))
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "peer.crt"))
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(data) {
		return nil, errors.New("certificat du pair invalide")
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{own}, NextProtos: []string{"http/1.1"}}
	if server {
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.RequireAndVerifyClientCert
	} else {
		cfg.RootCAs = pool
		cfg.ServerName = "hub.weremote.test"
	}
	return cfg, nil
}

func readSDP(ctx context.Context, c *websocket.Conn) (string, error) {
	c.SetReadLimit(65535)
	typ, b, err := c.Read(ctx)
	if err != nil {
		return "", err
	}
	if typ != websocket.MessageText || len(b) == 0 {
		return "", errors.New("SDP attendu")
	}
	return string(b), nil
}

// Bound the lifetime of a stalled write, including a peer that stops reading.
func write(ctx context.Context, c *websocket.Conn, typ websocket.MessageType, b []byte) error {
	deadline, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return c.Write(deadline, typ, b)
}

// One message is exactly one datagram. The other end can never select an address.
func pump(ctx context.Context, c *websocket.Conn, udp net.Conn) {
	c.SetReadLimit(maxDatagram)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer c.CloseNow()
		buf := make([]byte, maxDatagram+1)
		for {
			n, err := udp.Read(buf)
			if err != nil || n < 1 || n > maxDatagram || write(ctx, c, websocket.MessageBinary, buf[:n]) != nil {
				return
			}
		}
	}()
	for {
		typ, b, err := c.Read(ctx)
		if err != nil || typ != websocket.MessageBinary || len(b) == 0 {
			break
		}
		if _, err = udp.Write(b); err != nil {
			break
		}
	}
	udp.Close()
	c.CloseNow()
	<-finished
}

func runOnce(ctx context.Context, client *http.Client, addr, dir string) error {
	dial, cancel := context.WithTimeout(ctx, 8*time.Second)
	c, _, err := websocket.Dial(dial, addr, &websocket.DialOptions{HTTPClient: client, Subprotocols: []string{protocol}})
	cancel()
	if err != nil {
		return err
	}
	defer c.CloseNow()
	if c.Subprotocol() != protocol {
		return errors.New("protocole inattendu")
	}
	stopWatch := watchLink(ctx, c)
	defer stopWatch()
	log.Print("Agent de test connecté · WSS avec authentification mutuelle")
	offer, err := readSDP(ctx, c)
	if err != nil {
		return err
	}
	if !tailremote.ValidOffer(offer) {
		return errors.New("offre refusée")
	}
	lab := &Lab{Dir: dir}
	answer, port, err := lab.Answer(offer)
	if err != nil {
		log.Print("Échec du démarrage de TailRTC. Vérifier la sonde et les fichiers de mire.")
		return err
	}
	defer lab.Close()
	udp, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		log.Printf("Échec de la liaison UDP locale avec TailRTC (%v)", err)
		return err
	}
	defer udp.Close()
	active, end := context.WithTimeout(ctx, time.Minute)
	defer end()
	go func() {
		select {
		case <-lab.Done():
			end()
		case <-active.Done():
		}
	}()
	if err = write(active, c, websocket.MessageText, []byte(answer)); err != nil {
		return err
	}
	pump(active, c, udp)
	return nil
}

// Run only initiates outbound connections. Neither credentials nor SDP go into logs.
func Run(ctx context.Context, addr, dir string, cfg *tls.Config) error {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "wss" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return fmt.Errorf("WEREMOTE_HUB doit être de la forme wss://serveur:port")
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	delay := time.Second
	for ctx.Err() == nil {
		if err := runOnce(ctx, client, addr+path, dir); err != nil {
			if ctx.Err() != nil {
				break
			}
			log.Print("Liaison indisponible. Nouvelle tentative automatique.")
			delay = min(10*time.Second, delay*2)
		} else {
			delay = 200 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}
