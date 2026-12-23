package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode"
)

// Both enrollment paths call this once inside the transaction that consumes
// the invitation. Snapshot the label then, before any inventory edit.
func (d directory) queueDeviceNotice(tx *sql.Tx, fingerprint []byte) error {
	if d.accounts == nil || d.accounts.opsEmail == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO device_notices(tenant,device,label,recipient_hash)
 SELECT tenant,id,coalesce(nullif(alias,''),hostname),$2 FROM devices WHERE fingerprint=$1`,
		fingerprint, digest([]byte(d.accounts.opsEmail)))
	return err
}

func deviceNoticeText(kind, tenant, label string, android bool, created time.Time) (string, string) {
	subject, action := "WeRemote · Nouvel appareil enregistré", "Un nouvel appareil a rejoint le parc."
	switch kind {
	case "revoked":
		subject, action = "WeRemote · Appareil révoqué", "L’accès de cet appareil a été révoqué."
	case "deleted":
		subject, action = "WeRemote · Appareil supprimé", "La fiche de cet appareil a été supprimée définitivement."
	}
	platform := "Windows"
	if android {
		platform = "Android"
	}
	// Untrusted inventory text must not add lines, change reading direction,
	// or be interpolated into a message header.
	label = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, label)
	return subject, fmt.Sprintf("%s\r\n\r\nOrganisation : %s\r\nAppareil : %s\r\nPlateforme : %s\r\nDate : %s",
		action, tenant, label, platform, created.UTC().Format("2006-01-02 15:04:05 UTC"))
}

func (d directory) nextDeviceNotice() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var tenant, id, label string
	var android bool
	var created time.Time
	var attempts int
	recipient := d.accounts.opsEmail
	err := d.db.QueryRowContext(ctx, `
 WITH ready AS (
  SELECT n.tenant,n.device,d.android FROM device_notices n
  JOIN devices d ON (d.tenant,d.id)=(n.tenant,n.device)
  WHERE n.recipient_hash=$1 AND n.due<=now() AND n.attempts<6 AND n.created>now()-interval '24 hours'
  ORDER BY n.due LIMIT 1 FOR UPDATE OF n SKIP LOCKED
 )
 UPDATE device_notices n SET attempts=n.attempts+1,
 due=now()+interval '1 minute'*power(3,n.attempts)
 FROM ready r WHERE (n.tenant,n.device)=(r.tenant,r.device)
 RETURNING n.tenant,n.device,n.label,r.android,n.created,n.attempts`, digest([]byte(recipient))).Scan(&tenant, &id, &label, &android, &created, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	subject, body := deviceNoticeText("registered", tenant, label, android, created)
	if err = d.accounts.mail.deliver(recipient, subject, body); err != nil {
		log.Printf("device notice=registered status=smtp_failed attempt=%d reason=%s", attempts, smtpReason(err))
		return true, nil
	}
	log.Print("device notice=registered status=smtp_accepted")
	_, err = d.db.ExecContext(ctx, "DELETE FROM device_notices WHERE tenant=$1 AND device=$2", tenant, id)
	return true, err
}
