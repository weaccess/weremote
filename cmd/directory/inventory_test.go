package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestWindowsDistribution(t *testing.T) {
	var build struct{ Revision, SHA256, InstallerSHA256 string }
	if err := json.Unmarshal(windowsBuild, &build); err != nil {
		t.Fatal(err)
	}
	exe, err := assets.ReadFile("web/WeRemote.exe")
	if err != nil {
		t.Fatal(err)
	}
	// Reject a stale (but internally consistent) EXE/manifest pair after a fork update.
	pin, err := os.ReadFile("../../integrations/tailremote/windows-revision")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(pin)) != build.Revision || !revisionRE.MatchString(build.Revision) {
		t.Fatal("Windows download does not match the pinned WeRemote source")
	}
	// WinHTTP paths and header names are UTF-16 literals in the native client.
	wide := func(s string) []byte {
		return []byte(strings.Join(strings.Split(s, ""), "\x00") + "\x00")
	}
	if bytes.Contains(exe, wide("/v1/guest/")) || !bytes.Contains(exe, wide("X-WeRemote-Operator")) {
		t.Fatal("unexpected Windows assistance build")
	}
	for _, mode := range []string{"normal", "saver"} {
		if !bytes.Contains(exe, []byte("wr:tailvision:"+mode)) {
			t.Fatalf("Windows client missing TailVision mode %q", mode)
		}
	}
	binary, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		t.Fatal(err)
	}
	defer binary.Close()
	if binary.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		t.Fatal("Expected a Windows x64 client")
	}
	msi, err := assets.ReadFile("web/WeRemote-x64.msi")
	if err != nil {
		t.Fatal(err)
	}
	installerSum := sha256.Sum256(msi)
	if !bytes.HasPrefix(msi, []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}) || build.InstallerSHA256 != hex.EncodeToString(installerSum[:]) {
		t.Fatal("Windows installer and manifest differ")
	}
	sum := sha256.Sum256(exe)
	if build.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("Windows metadata and download differ")
	}
}
