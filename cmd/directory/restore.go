package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// Called only by the isolated PostgreSQL rehearsal. Never initialize schema,
// create a listener, send mail or print any account or secret.
func verifyRestore(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a, err := newAuth("http://localhost:28788", os.Getenv("DIRECTORY_AUTH_KEY"))
	if err != nil {
		return err
	}
	var tenants, devices, accounts, verified int
	err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tenants),(SELECT count(*) FROM devices),(SELECT count(*) FROM admins)`).Scan(&tenants, &devices, &accounts)
	if err != nil {
		return err
	}
	rows, err := db.QueryContext(ctx, "SELECT id,otp FROM admins WHERE otp IS NOT NULL")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var encrypted []byte
		if err := rows.Scan(&id, &encrypted); err != nil {
			return err
		}
		if len(encrypted) < a.box.Overhead() {
			return errors.New("invalid TOTP record")
		}
		secret, err := a.box.Open(nil, nil, encrypted, []byte(id))
		clear(secret)
		if err != nil {
			return errors.New("TOTP key mismatch")
		}
		verified++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	fmt.Printf("Restauration isolée validée · %d organisations · %d comptes · %d appareils · %d secrets TOTP vérifiés\n", tenants, accounts, devices, verified)
	return nil
}
