// Package api exposes the single-device lab only on its exact loopback origin.
package api

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/weaccess/weremote/agent"
	"github.com/weaccess/weremote/console"
	"github.com/weaccess/weremote/integrations/tailremote"
)

type Lab struct {
	sessions *sessions
	handler  http.Handler
}

func (l *Lab) Close()                                           { l.sessions.shutdown() }
func (l *Lab) ServeHTTP(w http.ResponseWriter, r *http.Request) { l.handler.ServeHTTP(w, r) }

func NewLab(host, token, dir string, turnPort uint16) *Lab {
	return NewWithAgent(host, token, dir, turnPort, nil)
}

func NewWithAgent(host, token, dir string, turnPort uint16, hub *agent.Hub) *Lab {
	m := newSessions(dir, time.Minute)
	m.hub = hub
	m.turnPort = turnPort
	mux := http.NewServeMux()
	mux.HandleFunc("GET /mode", func(w http.ResponseWriter, r *http.Request) {
		if hub != nil {
			io.WriteString(w, "wss")
		} else {
			io.WriteString(w, "local")
		}
	})
	mux.Handle("/", http.FileServer(http.FS(console.Files)))
	mux.Handle("GET /codec.js", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, filepath.Join(dir, "codec.js")) }))
	mux.Handle("GET /TAILREMOTE-LICENSE", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFile(w, r, filepath.Join(dir, "TAILREMOTE-LICENSE"))
	}))
	// Identity and device come from the lab, never from browser parameters.
	who := principal{"lab", "operator"}
	key := target{who.tenant, "tailrtc"}
	authorized := func(r *http.Request) bool {
		return token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) == 1
	}
	// Same-origin browser GETs can omit Origin. The outer handler also
	// enforces the exact loopback Host and disables caching.
	mux.HandleFunc("GET /api/agent", func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if !authorized(r) || (origin != "" && origin != "http://"+host) {
			http.Error(w, "Accès refusé", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ready": hub != nil && hub.Available()})
	})
	mux.HandleFunc("/api/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "http://"+host || !authorized(r) {
			http.Error(w, "Accès refusé", 403)
			return
		}
		switch r.Method {
		case "POST":
			g, err := m.reserve(who, key)
			if err == errBusy {
				http.Error(w, "Une session est déjà ouverte", 409)
				return
			}
			if err != nil {
				http.Error(w, "Relais indisponible", 503)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(201)
			if json.NewEncoder(w).Encode(g) != nil {
				if s := m.lookup(who, key, g.ID); s != nil {
					m.end(key, s)
				}
			}
		case "PUT", "DELETE":
			s := m.lookup(who, key, r.Header.Get("X-WeRemote-Session"))
			if s == nil {
				http.Error(w, "Session fermée ou inconnue", 404)
				return
			}
			if r.Method == "DELETE" {
				m.end(key, s)
				w.WriteHeader(204)
				return
			}
			body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 65535))
			if err != nil {
				http.Error(w, "Offre illisible ou trop grande", 413)
				return
			}
			if r.Header.Get("Content-Type") != "application/sdp" || !tailremote.ValidOffer(string(body)) {
				http.Error(w, "Offre incompatible", 400)
				return
			}
			answer, err := m.offer(key, s, string(body))
			if err == agent.ErrUnavailable {
				http.Error(w, "Agent indisponible. Vérifiez la liaison WSS et les certificats.", 503)
				return
			}
			if err == errDuplicate {
				http.Error(w, "Offre déjà traitée", 409)
				return
			}
			if err != nil {
				http.Error(w, "Échec de la négociation TailRTC", 502)
				return
			}
			w.Header().Set("Content-Type", "application/sdp")
			io.WriteString(w, answer)
		default:
			w.Header().Set("Allow", "POST, PUT, DELETE")
			http.Error(w, "Méthode inconnue", 405)
		}
	})
	return &Lab{m, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'; media-src 'self' blob:")
		if r.Host != host {
			http.Error(w, "Hôte invalide", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})}
}
