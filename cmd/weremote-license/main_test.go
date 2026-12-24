package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIssuerKeySafety(t *testing.T) {
	path := filepath.Join(t.TempDir(), "issuer.wrkey")
	generate := []string{"keygen", "-key", path}
	if err := run(generate); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(path)
	if err != nil || len(seed) != 32 {
		t.Fatal("missing seed")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm()&0077 != 0 {
			t.Fatal("key is not private")
		}
	}
	if err := run(generate); err == nil {
		t.Fatal("overwrote the issuer key")
	}
	same, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(seed, same) {
		t.Fatal("key changed")
	}
	issue := []string{"issue", "-key", path, "-origin", "https://console.test", "-tenant", "alpha", "-revision", "1", "-sessions", "2", "-per-user", "1", "-until"}
	for _, bad := range []string{"", "2024-02-31", "2000-01-01"} {
		if err := run(append(issue, bad)); err == nil {
			t.Fatalf("invalid expiry %q accepted", bad)
		}
	}
	if err := run(append(issue, "2099-12-31")); err != nil {
		t.Fatal(err)
	}

	for _, flag := range []string{"-users", "-devices"} {
		for _, bad := range []string{"", "0", "-1", "1.5", "2147483648"} {
			if err := run(append(issue, "2099-12-31", flag, bad)); err == nil {
				t.Fatalf("accepted %s %q", flag, bad)
			}
		}
		if err := run(append(issue, "2099-12-31", flag, "1")); err != nil {
			t.Fatal(err)
		}
	}
	if err := run(append(issue, "2099-12-31", "-users", "5", "-devices", "100")); err != nil {
		t.Fatal(err)
	}
}
