package main

import (
	"strings"
	"testing"
	"time"
)

func TestDeviceNotice(t *testing.T) {
	created := time.Date(2026, 1, 1, 10, 30, 0, 0, time.FixedZone("Test", 3600))
	for kind, want := range map[string]string{
		"registered": "WeRemote · Nouvel appareil enregistré",
		"revoked":    "WeRemote · Appareil révoqué",
		"deleted":    "WeRemote · Appareil supprimé",
	} {
		for _, platform := range []string{"Windows", "Android"} {
			content := opsContent(kind, "atelier", "Téléphone\r\n\u202eNord", platform == "Android", created, false)
			subject, body := content.Subject, content.plain()
			if subject != want || strings.Contains(body, "\u202e") || strings.Count(body, "\n") != 7 {
				t.Fatal("untrusted device label altered message structure")
			}
			for _, value := range []string{"Organisation : atelier", "Appareil : Téléphone   Nord", "Plateforme : " + platform, "2026-01-01 09:30:00 UTC"} {
				if !strings.Contains(body, value) {
					t.Fatalf("missing %s", value)
				}
			}
		}
	}
	d := directory{accounts: &authService{}}
	if err := d.queueDeviceNotice(nil, nil); err != nil {
		t.Fatal("an installation without OPS_ALERT_EMAIL must not queue notices")
	}
	if err := d.queueRemovalNotice(nil, "closed", "atelier", "", false); err != nil {
		t.Fatal("an installation without OPS_ALERT_EMAIL must not queue notices")
	}
}
