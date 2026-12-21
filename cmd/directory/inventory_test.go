package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	sum := sha256.Sum256(exe)
	if len(build.Revision) != 40 || build.SHA256 != hex.EncodeToString(sum[:]) || len(exe) < 2 || string(exe[:2]) != "MZ" {
		t.Fatal("Windows metadata and download differ")
	}
}
