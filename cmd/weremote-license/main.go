// Offline issuer. Do not copy the signing key to a controller or web server.
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/weaccess/weremote/internal/license"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// Omission preserves the unlimited entitlement of legacy licenses.
// Require an explicit positive decimal value whenever a limit is supplied.
func countFlag(dst *int) func(string) error {
	return func(value string) error {
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil || n == 0 {
			return fmt.Errorf("expected a count between 1 and %d, or omit for unlimited", license.MaxCount)
		}
		*dst = int(n)
		return nil
	}
}

func run(args []string) error {
	if len(args) == 0 || (args[0] != "keygen" && args[0] != "issue") {
		return errors.New("usage: weremote-license keygen -key FILE | issue -key FILE -origin URL -tenant SLUG -revision N -sessions N -per-user N [-users N] [-devices N] -until YYYY-MM-DD")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	file := f.String("key", "", "path to the offline Ed25519 seed file")
	var t license.Terms
	var until string
	if args[0] == "issue" {
		f.StringVar(&t.Origin, "origin", "", "exact console origin, without trailing slash")
		f.StringVar(&t.Tenant, "tenant", "", "organization identifier")
		f.Int64Var(&t.Revision, "revision", 0, "increasing revision per organization")
		f.IntVar(&t.Sessions, "sessions", 0, "simultaneous sessions for the organization")
		f.IntVar(&t.PerUser, "per-user", 0, "simultaneous sessions per account")
		f.Func("users", "maximum active accounts including the owner (omit for unlimited)", countFlag(&t.Users))
		f.Func("devices", "maximum registered Windows and Android devices (omit for unlimited)", countFlag(&t.Devices))
		f.StringVar(&until, "until", "", "last valid UTC day (YYYY-MM-DD)")
	}
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if *file == "" || f.NArg() != 0 {
		return errors.New("specify -key and check arguments")
	}
	if args[0] == "keygen" {
		public, private, err := ed25519.GenerateKey(nil)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(*file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = out.Write(private.Seed())
		closed := out.Close()
		if err != nil {
			return err
		}
		if closed != nil {
			return closed
		}
		fmt.Println("DIRECTORY_LICENSE_PUBLIC_KEY=" + base64.RawURLEncoding.EncodeToString(public))
		return nil
	}
	last, err := time.Parse(time.DateOnly, until)
	if err != nil || !last.AddDate(0, 0, 1).After(time.Now()) {
		return errors.New("expected a valid non-expired -until YYYY-MM-DD")
	}
	t.Expires = last.AddDate(0, 0, 1).Unix()
	seed, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	if len(seed) != ed25519.SeedSize {
		return errors.New("unexpected signing key format")
	}
	token, err := license.Sign(ed25519.NewKeyFromSeed(seed), t)
	if err != nil {
		return err
	}
	fmt.Println(token)
	return nil
}
