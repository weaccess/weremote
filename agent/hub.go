package agent

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/weaccess/weremote/integrations/tailremote"
)

// Hub pairs one outbound agent connection with one authorized offer.
type Hub struct {
	ctx       context.Context
	ready     chan *waiting
	slot      chan struct{}
	available atomic.Bool
}

type waiting struct {
	c        *websocket.Conn
	response chan string
}

func NewHub(ctx context.Context) *Hub {
	return &Hub{ctx: ctx, ready: make(chan *waiting), slot: make(chan struct{}, 1)}
}

// Available indicates a mutually authenticated socket waiting for an offer.
func (h *Hub) Available() bool { return h.available.Load() }

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != path || r.Method != "GET" || r.TLS == nil || len(r.TLS.VerifiedChains) == 0 ||
		r.Header.Get("Origin") != "" || r.Header.Get("Sec-WebSocket-Protocol") != protocol {
		http.NotFound(w, r)
		return
	}
	h.accept(w, r, []string{protocol}, nil)
}

// AcceptControl is invoked only after the directory has matched the exact
// enrolled TLS certificate and consumed a locally approved control request.
func (h *Hub) AcceptControl(w http.ResponseWriter, r *http.Request, onReady func()) {
	h.accept(w, r, nil, onReady)
}

func (h *Hub) accept(w http.ResponseWriter, r *http.Request, protocols []string, onReady func()) {
	select {
	case h.slot <- struct{}{}:
	default:
		http.Error(w, "occupé", 409)
		return
	}
	defer func() { <-h.slot }()
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: protocols})
	if err != nil {
		return
	}
	idle := &waiting{c: c, response: make(chan string, 1)}
	// The reader also processes ping/pong and detects an idle disconnection.
	go func() {
		answer, _ := readSDP(h.ctx, c)
		idle.response <- answer
	}()
	h.available.Store(true)
	defer h.available.Store(false)
	if onReady != nil {
		onReady()
	}
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case h.ready <- idle:
			return // ownership passes to Remote
		case <-idle.response:
			c.CloseNow()
			return
		case <-h.ctx.Done():
			c.CloseNow()
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(h.ctx, pongTimeout)
			err := c.Ping(ctx)
			cancel()
			if err != nil {
				c.CloseNow()
				return
			}
		}
	}
}

var ErrUnavailable = errors.New("agent indisponible")

type Remote struct {
	Hub          *Hub
	IsAllocation func(*net.UDPAddr) bool
	conn         *websocket.Conn
	done         chan struct{}
}

func (r *Remote) Answer(offer string) (string, int, error) {
	ctx, cancel := context.WithTimeout(r.Hub.ctx, 7*time.Second)
	defer cancel()
	var peer *waiting
	select {
	case peer = <-r.Hub.ready:
	case <-ctx.Done():
		return "", 0, ErrUnavailable
	}
	r.conn = peer.c
	if err := write(ctx, r.conn, websocket.MessageText, []byte(offer)); err != nil {
		return "", 0, ErrUnavailable
	}
	var answer string
	select {
	case answer = <-peer.response:
	case <-ctx.Done():
		return "", 0, ErrUnavailable
	}
	if answer == "" {
		return "", 0, ErrUnavailable
	}
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return "", 0, err
	}
	port := udp.LocalAddr().(*net.UDPAddr).Port
	mapped, err := tailremote.MapAnswer(answer, port)
	if err != nil {
		udp.Close()
		return "", 0, err
	}
	r.done = make(chan struct{})
	go func() {
		defer close(r.done)
		stopWatch := watchLink(r.Hub.ctx, r.conn)
		defer stopWatch()
		pump(r.Hub.ctx, r.conn, &bridge{UDPConn: udp, allowed: r.IsAllocation})
	}()
	return mapped, port, nil
}
func (r *Remote) Done() <-chan struct{} { return r.done }
func (r *Remote) Close() {
	if r.conn != nil {
		r.conn.CloseNow()
	}
	if r.done != nil {
		<-r.done
	}
}

// Only a TURN socket allocated by this reservation can establish the return
// path. No endpoint in SDP, a WebSocket payload or an HTTP request is dialled.
type bridge struct {
	*net.UDPConn
	allowed func(*net.UDPAddr) bool
	mu      sync.Mutex
	peer    *net.UDPAddr
}

func (b *bridge) Read(p []byte) (int, error) {
	// ICE consent checks continue even on a static desktop. Release the
	// session if the browser or its tunnel vanishes without a close event.
	if err := b.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
		return 0, err
	}
	for {
		n, from, err := b.ReadFromUDP(p)
		if err != nil {
			return 0, err
		}
		if !b.allowed(from) {
			continue
		}
		b.mu.Lock()
		if b.peer == nil {
			b.peer = from
		}
		ok := b.peer.Port == from.Port
		b.mu.Unlock()
		if ok {
			return n, nil
		}
	}
}
func (b *bridge) Write(p []byte) (int, error) {
	b.mu.Lock()
	peer := b.peer
	b.mu.Unlock()
	if peer == nil || !b.allowed(peer) {
		return 0, errors.New("allocation TURN absente")
	}
	return b.WriteToUDP(p, peer)
}
