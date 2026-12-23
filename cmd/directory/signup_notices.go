package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

func signupRecipient() string {
	address := strings.TrimSpace(os.Getenv("OPS_ALERT_EMAIL"))
	if address == "" {
		return ""
	}
	local, domain, _ := strings.Cut(address, "@")
	address = local + "@" + strings.ToLower(domain)
	if !validEmail(address) {
		log.Print("signup notices=disabled reason=invalid_OPS_ALERT_EMAIL")
		return ""
	}
	return address
}

// The link insert and the single-use signup transaction each produce at
// most one event. No SMTP call is made inside either transaction.
func (d directory) queueSignupNotice(tx *sql.Tx, kind, tenant, email string) error {
	if d.accounts.opsEmail == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO signup_notices(kind,tenant,email,recipient_hash)
	 VALUES ($1,$2,$3,$4)`, kind, tenant, email, digest([]byte(d.accounts.opsEmail)))
	return err
}

func (d directory) nextSignupNotice() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var id int64
	var kind, tenant, email string
	var created time.Time
	var attempts int
	recipient := d.accounts.opsEmail
	// Never redirect an old notice to a newly configured mailbox.
	err := d.db.QueryRowContext(ctx, `
 WITH ready AS (
  SELECT id FROM signup_notices
  WHERE recipient_hash=$1 AND due<=now() AND attempts<6 AND created>now()-interval '24 hours'
  ORDER BY due,id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE signup_notices n SET attempts=n.attempts+1,
 due=now()+interval '1 minute'*power(3,n.attempts)
 FROM ready r WHERE n.id=r.id
 RETURNING n.id,n.kind,n.tenant,n.email,n.created,n.attempts`, digest([]byte(recipient))).Scan(&id, &kind, &tenant, &email, &created, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	subject := "WeRemote · Demande d’inscription"
	action := "Une demande de création d’organisation a été reçue. L’adresse indiquée reste à vérifier."
	if kind == "activated" {
		subject = "WeRemote · Inscription validée"
		action = "Le propriétaire a confirmé son adresse et terminé la création de son organisation."
	}
	body := fmt.Sprintf("%s\r\n\r\nOrganisation : %s\r\nAdresse e-mail : %s\r\nDate : %s",
		action, tenant, email, created.UTC().Format("2006-01-02 15:04:05 UTC"))
	if err = d.accounts.mail.deliver(recipient, subject, body); err != nil {
		log.Printf("signup notice=%s status=smtp_failed attempt=%d reason=%s", kind, attempts, smtpReason(err))
		return true, nil
	}
	log.Printf("signup notice=%s status=smtp_accepted", kind)
	_, err = d.db.ExecContext(ctx, "DELETE FROM signup_notices WHERE id=$1", id)
	return true, err
}
