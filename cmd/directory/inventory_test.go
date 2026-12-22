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
	var build struct{ Revision, SHA256 string }
	if err := json.Unmarshal(windowsBuild, &build); err != nil {
		t.Fatal(err)
	}
	exe, err := assets.ReadFile("web/TailRemote.exe")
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
	binary, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		t.Fatal(err)
	}
	defer binary.Close()
	if binary.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		t.Fatal("Expected a Windows x64 client")
	}
	sum := sha256.Sum256(exe)
	if build.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatal("Windows metadata and download differ")
	}
}
