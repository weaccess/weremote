package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestAndroidDistribution(t *testing.T) {
	var build struct {
		MinSDK           int
		Revision, SHA256 string
	}
	if err := json.Unmarshal(androidBuild, &build); err != nil || build.MinSDK != 26 || !revisionRE.MatchString(build.Revision) {
		t.Fatal("invalid Android manifest")
	}
	apk, err := assets.ReadFile("web/WeRemote-Assistance.apk")
	hash := sha256.Sum256(apk)
	if err != nil || build.SHA256 != hex.EncodeToString(hash[:]) {
		t.Fatal("Android download does not match the manifest")
	}
}

func TestAndroidInvitation(t *testing.T) {
	var s controlSlot
	proof := randomHex(32)
	a := &androidInvite{admin: "a", expires: time.Now().Add(time.Minute)}
	b := &androidInvite{admin: "b", expires: a.expires}
	if !s.invite(proof, a) || s.invite(proof, b) || s.invite(randomHex(32), a) {
		t.Fatal("overwrote a pending invitation")
	}
	var winners atomic.Int32
	var claims sync.WaitGroup
	for range 24 {
		claims.Go(func() {
			if i := s.removeInvite(proof, nil); i == a {
				winners.Add(1)
			}
		})
	}
	claims.Wait()
	if winners.Load() != 1 {
		t.Fatal("invitation must be single-use")
	}
	if !s.invite(proof, b) || s.removeInvite(proof, a) != nil || s.removeInvite(proof, nil) != b {
		t.Fatal("stale cleanup removed a new invitation")
	}
	a.expires = time.Now().Add(-time.Second)
	if !s.invite(proof, a) || s.removeInvite(proof, nil) != nil {
		t.Fatal("accepted expired invitation")
	}
}
