package main

import (
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPanelServiceBinding(t *testing.T) {
	fp := strings.Repeat("cd", 32)
	for _, tc := range []struct {
		name, link, desktop, logon, instance, grant string
		capable, want                               bool
	}{
		{"active", fp, "open", "1-234", "5-67", "grant", true, true},
		{"locked", fp, "locked", "1-234", "5-67", "grant", true, true},
		{"no grant", fp, "locked", "1-234", "5-67", "", true, false},
		{"no capability", fp, "locked", "1-234", "5-67", "grant", false, false},
		{"no panel", fp, "locked", "1-234", "", "grant", true, false},
		{"changed format", fp, "locked", "1-234", "5-67-extra", "grant", true, false},
		{"no logon", fp, "locked", "", "5-67", "grant", true, false},
		{"no state", fp, "", "1-234", "5-67", "grant", true, false},
		{"invalid fingerprint", strings.Repeat("xx", 32), "locked", "1-234", "5-67", "grant", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/v1/availability", nil)
			r.Header.Set("X-WeRemote-Link", tc.link)
			r.Header.Set("X-WeRemote-Desktop", tc.desktop)
			r.Header.Set("X-WeRemote-Logon", tc.logon)
			r.Header.Set("X-WeRemote-Instance", tc.instance)
			link, logon, instance := serviceLink(r, tc.capable, tc.grant)
			if tc.want {
				if hex.EncodeToString(link) != fp || logon != tc.logon || instance != tc.instance {
					t.Fatal("lost service binding")
				}
			} else if link != nil || logon != "" || instance != "" {
				t.Fatal("accepted incomplete service binding")
			}
		})
	}
}
