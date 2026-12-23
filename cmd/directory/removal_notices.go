package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

// Capture the result in the same transaction. The worker only sees committed
// events and never needs to look up a deleted device or a reused tenant slug.
func (d directory) queueRemovalNotice(tx *sql.Tx, kind, tenant, label string, android bool) error {
	if d.accounts == nil || d.accounts.opsEmail == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO removal_notices(kind,tenant,label,android,recipient_hash)
	 VALUES ($1,$2,$3,$4,$5)`, kind, tenant, label, android, digest([]byte(d.accounts.opsEmail)))
	return err
}

func (d directory) nextRemovalNotice() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var id int64
	var kind, tenant, label string
	var android bool
	var created time.Time
	var attempts int
	recipient := d.accounts.opsEmail
	err := d.db.QueryRowContext(ctx, `
 WITH ready AS (
  SELECT id FROM removal_notices
  WHERE recipient_hash=$1 AND due<=now() AND attempts<6 AND created>now()-interval '24 hours'
  ORDER BY due,id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE removal_notices n SET attempts=n.attempts+1,
 due=now()+interval '1 minute'*power(3,n.attempts)
 FROM ready r WHERE n.id=r.id
 RETURNING n.id,n.kind,n.tenant,n.label,n.android,n.created,n.attempts`, digest([]byte(recipient))).Scan(&id, &kind, &tenant, &label, &android, &created, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var subject, body string
	if kind == "closed" {
		subject = "WeRemote · Organisation clôturée"
		body = fmt.Sprintf("L’organisation a été clôturée définitivement.\r\n\r\nOrganisation : %s\r\nDate : %s",
			tenant, created.UTC().Format("2006-01-02 15:04:05 UTC"))
	} else {
		subject, body = deviceNoticeText(kind, tenant, label, android, created)
	}
	if err = d.accounts.mail.deliver(recipient, subject, body); err != nil {
		log.Printf("removal notice=%s status=smtp_failed attempt=%d reason=%s", kind, attempts, smtpReason(err))
		return true, nil
	}
	log.Printf("removal notice=%s status=smtp_accepted", kind)
	_, err = d.db.ExecContext(ctx, "DELETE FROM removal_notices WHERE id=$1", id)
	return true, err
}
