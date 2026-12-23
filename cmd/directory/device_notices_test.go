package main

import (
	"strings"
	"testing"
	"time"
)

func TestDeviceNotice(t *testing.T) {
	created := time.Date(2026, 1, 1, 10, 30, 0, 0, time.FixedZone("Test", 3600))
	for _, platform := range []string{"Windows", "Android"} {
		subject, body := deviceNoticeText("atelier", "Téléphone\r\n\u202eNord", platform == "Android", created)
		if subject != "WeRemote · Nouvel appareil enregistré" || strings.Contains(body, "\u202e") || strings.Count(body, "\n") != 5 {
			t.Fatal("untrusted device label altered message structure")
		}
		for _, value := range []string{"Organisation : atelier", "Appareil : Téléphone   Nord", "Plateforme : " + platform, "2026-01-01 09:30:00 UTC"} {
			if !strings.Contains(body, value) {
				t.Fatalf("missing %s", value)
			}
		}
	}
	if err := (directory{accounts: &authService{}}).queueDeviceNotice(nil, nil); err != nil {
		t.Fatal("an installation without OPS_ALERT_EMAIL must not queue notices")
	}
}
