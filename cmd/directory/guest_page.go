package main

import (
	"encoding/json"
	"html/template"
	"net/http"
	"strings"

	"golang.org/x/text/language"
)

// Only exact, read-only resources can cross the administrator network boundary.
// Never route this set through the general file server or the administration mux.
func guestWebPath(r *http.Request) bool {
	if (r.Method != "GET" && r.Method != "HEAD") || r.URL.RawPath != "" || r.URL.ForceQuery {
		return false
	}
	if r.URL.Path == androidDownloadPath {
		token, ok := strings.CutPrefix(r.URL.RawQuery, "t=")
		return ok && tokenRE.MatchString(token)
	}
	if r.URL.RawQuery != "" {
		return false
	}
	switch r.URL.Path {
	case "/assistance/android.png", "/assistance", "/confidentialite", "/assistance/guest.css", "/assistance/WeRemote.exe", "/assistance/WeRemote-Assistance.apk", "/assistance/LICENSE", "/assistance/THIRD_PARTY_LICENSES.md":
		return true
	}
	return false
}

const playStoreURL = "https://play.google.com/store/apps/details?id=pro.weaccess.assist"

func (d directory) guestDownloadURL() string {
	if d.shared.play {
		return playStoreURL
	}
	return d.accounts.origin.String() + "/assistance/WeRemote-Assistance.apk"
}

var guestTemplate = template.Must(template.ParseFS(assets, "web/guest.html"))
var guestLanguages = language.NewMatcher([]language.Tag{language.French, language.English})

type guestBuild struct {
	Version, SHA256, Revision string
	Release                   bool
}

func (d directory) guestPage(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case androidDownloadPath:
		d.androidDownload(w, r)
		return
	case "/assistance/android.png":
		w.Header().Set("Content-Type", "image/png")
		w.Write(d.shared.guestQR)
		return
	case "/assistance/guest.css":
		http.ServeFileFS(w, r, assets, "web/guest.css")
		return
	case "/assistance/LICENSE", "/assistance/THIRD_PARTY_LICENSES.md":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, assets, "web/"+r.URL.Path[len("/assistance/"):])
		return
	case "/assistance/WeRemote.exe", "/assistance/WeRemote-Assistance.apk":
		limits := &d.pilot.guests.limits
		if !limits.allow("download:"+peerIP(r), 12) || !limits.allow("downloads", 120) {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(429)
			return
		}
		if r.URL.Path == "/assistance/WeRemote.exe" {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="WeRemote.exe"`)
			http.ServeFileFS(w, r, assets, "web/TailRemote.exe")
		} else {
			d.androidPackage(w, r, "")
		}
		return
	}
	_, index := language.MatchStrings(guestLanguages, r.Header.Get("Accept-Language"))
	data := struct {
		EN, Privacy, Play, Visitors bool
		PlayURL                     string
		Windows, Android            guestBuild
	}{Visitors: d.shared.visitors, PlayURL: playStoreURL, EN: index == 1, Privacy: r.URL.Path == "/confidentialite", Play: d.shared.play}
	if json.Unmarshal(windowsBuild, &data.Windows) != nil || json.Unmarshal(d.androidMetadata(), &data.Android) != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Vary", "Accept-Language")
	if err := guestTemplate.Execute(w, data); err != nil {
		return
	}
}
