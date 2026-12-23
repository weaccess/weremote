package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// Private, read-only diagnostic for operators. Read from stdin so the command
// line and shell history contain neither the address nor the organization.
func signupStatus(db *sql.DB, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	read := func(prompt string) string {
		fmt.Fprint(out, prompt)
		if !scanner.Scan() {
			return ""
		}
		return strings.ToLower(strings.TrimSpace(scanner.Text()))
	}
	email := read("Adresse e-mail utilisée pour l’inscription ? ")
	tenant := read("Identifiant de l’organisation ? ")
	if !validEmail(email) || !slugRE.MatchString(tenant) {
		return errors.New("adresse ou identifiant invalide")
	}
	if disposableEmail(email) {
		fmt.Fprintln(out, "Domaine de messagerie jetable bloqué.")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var emailTaken, tenantTaken bool
	var expires sql.NullTime
	var attempts, wait int
	err := db.QueryRowContext(ctx, `
 SELECT EXISTS(SELECT 1 FROM admins WHERE email=$1),
        EXISTS(SELECT 1 FROM tenants WHERE slug=$2),
        (SELECT max(expires) FROM email_links WHERE purpose='create' AND admin_id IS NULL
          AND email=$1 AND tenant=$2 AND expires>now()),
        coalesce(m.attempts,0),
        greatest(0,ceil(extract(epoch FROM (
          CASE WHEN m.attempts>=3 THEN m.started+interval '1 hour'
               ELSE least(m.last_sent+interval '1 minute',m.started+interval '1 hour') END - now()))))::int
 FROM (SELECT 1) AS one LEFT JOIN mail_limits m ON m.address_hash=$3 AND m.started>now()-interval '1 hour'`,
		email, tenant, digest([]byte("create:"+email))).Scan(&emailTaken, &tenantTaken, &expires, &attempts, &wait)
	if err != nil {
		return errors.New("lecture de l’état des inscriptions impossible")
	}
	if emailTaken {
		fmt.Fprintln(out, "Adresse déjà rattachée à un compte. Aucun nouveau lien pour cette adresse.")
	}
	if tenantTaken {
		fmt.Fprintln(out, "Identifiant d’organisation déjà utilisé. Aucun nouveau lien pour cette organisation.")
	}
	if !emailTaken && !tenantTaken {
		if expires.Valid {
			fmt.Fprintf(out, "Lien en attente jusqu’au %s. Vérifier la file du relais et les indésirables.\n", expires.Time.UTC().Format("2006-01-02 15:04:05 UTC"))
		} else {
			fmt.Fprintln(out, "Aucun lien actif pour cette demande. Vérifier les journaux du contrôleur.")
		}
	}
	fmt.Fprintf(out, "Demandes comptabilisées pour cette adresse sur la période en cours · %d/3\n", attempts)
	if wait > 0 {
		fmt.Fprintf(out, "Délai avant un nouvel envoi possible · %d s\n", wait)
	}
	return nil
}
