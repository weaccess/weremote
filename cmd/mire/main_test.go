package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIdentityIsLocalSingleUseAndClientOnly(t *testing.T) {
	dir := t.TempDir()
	if err := createIdentity(dir); err != nil {
		t.Fatal(err)
	}
	crt, key := filepath.Join(dir, "identity.crt"), filepath.Join(dir, "identity.key")
	pair, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if leaf.IsCA || time.Until(leaf.NotAfter) > 7*24*time.Hour || time.Until(leaf.NotAfter) < 6*24*time.Hour {
		t.Fatal("invalid test identity scope")
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots}); err == nil {
		t.Fatal("server authentication accepted")
	}
	if err := createIdentity(dir); err == nil {
		t.Fatal("overwrote an existing pairing")
	}
	after, err := tls.LoadX509KeyPair(crt, key)
	if err != nil || !bytes.Equal(pair.Certificate[0], after.Certificate[0]) {
		t.Fatal("pair changed")
	}
	public, err := os.ReadFile(crt)
	if err != nil || bytes.Contains(public, []byte("PRIVATE")) {
		t.Fatal("invalid public file")
	}
}

func TestAddress(t *testing.T) {
	for host, want := range map[string]string{
		"example.test":   "wss://example.test:443",
		"127.0.0.1:8443": "wss://127.0.0.1:8443",
		"::1":            "wss://[::1]:443",
	} {
		if got, err := address(host); err != nil || got != want {
			t.Fatalf("%s: %s %v", host, got, err)
		}
	}
	for _, input := range []string{"", "host:0", "host:65536", "user@host", "host/path", "host?key=value", "http://host", "host\\path", "host:", "host#x"} {
		if _, err := address(input); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
}
