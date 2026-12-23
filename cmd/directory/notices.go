package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"
)

// Claim without holding a database connection open during SMTP delivery.
// A worker restart after a claim leaves a retry scheduled in PostgreSQL.
func (d directory) nextNotice() (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var id, tenant, member, owner, role string
	var activated time.Time
	var english bool
	var attempts int
	err := d.db.QueryRowContext(ctx, `
 WITH ready AS (
  SELECT n.member_id, a.tenant, a.email AS member, o.email AS recipient,o.locale='en' AS english
  FROM member_notices n JOIN admins a ON a.id=n.member_id
  JOIN admins o ON o.tenant=a.tenant AND o.owner AND NOT o.disabled AND o.email IS NOT NULL
  WHERE n.due<=now() AND n.attempts<6 AND n.activated>now()-interval '24 hours'
  ORDER BY n.due LIMIT 1 FOR UPDATE OF n SKIP LOCKED
 )
 UPDATE member_notices n SET attempts=n.attempts+1,
 due=now()+interval '1 minute'*power(3,n.attempts)
 FROM ready r WHERE n.member_id=r.member_id
 RETURNING n.member_id,r.tenant,r.member,r.recipient,n.role,n.activated,r.english,n.attempts`).Scan(&id, &tenant, &member, &owner, &role, &activated, &english, &attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	subject, body := noticeText(tenant, member, role, activated, english)
	if err = d.accounts.mail.deliver(owner, subject, body); err != nil {
		log.Printf("security event=member_notice_failed attempt=%d", attempts)
		return true, nil
	}
	_, err = d.db.ExecContext(ctx, "DELETE FROM member_notices WHERE member_id=$1", id)
	return true, err
}

func sendNotices(kind string, next func() (bool, error)) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		for {
			more, err := next()
			if err != nil {
				log.Printf("%s notice worker error (%T)", kind, err)
				break
			}
			if !more {
				break
			}
		}
	}
}

func noticeText(tenant, member, role string, activated time.Time, english bool) (string, string) {
	stamp := activated.UTC().Format("2006-01-02 15:04 UTC")
	if english {
		label := "Administrator"
		if role == "technician" {
			label = "Technician"
		}
		return "WeRemote · New account activated", fmt.Sprintf("The account %s was activated in %s on %s.\r\nRole: %s.\r\n\r\nIf this was unexpected, disable the account in Users and review recent sessions.", member, tenant, stamp, label)
	}
	label := "Administrateur"
	if role == "technician" {
		label = "Technicien"
	}
	return "WeRemote · Nouveau compte activé", fmt.Sprintf("Le compte %s a été activé dans l’organisation %s le %s.\r\nRôle attribué : %s.\r\n\r\nSi cette activation est inattendue, désactivez le compte dans Utilisateurs et vérifiez les sessions récentes.", member, tenant, stamp, label)
}
