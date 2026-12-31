package main

import (
	"archive/zip"
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestAndroidDistribution(t *testing.T) {
	var build struct {
		MinSDK                          int
		Revision, SHA256, Version, Host string
	}
	if err := json.Unmarshal(androidBuild, &build); err != nil || build.MinSDK != 26 || build.Version != "0.10.1" ||
		build.Host == "" || !revisionRE.MatchString(build.Revision) {
		t.Fatal("invalid Android manifest")
	}
	apk, err := assets.ReadFile("web/WeRemote-Assistance.apk")
	hash := sha256.Sum256(apk)
	if err != nil || build.SHA256 != hex.EncodeToString(hash[:]) {
		t.Fatal("Android download does not match the manifest")
	}
	archive, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range archive.File {
		if !strings.HasSuffix(entry.Name, ".dex") {
			continue
		}
		file, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		file.Close()
		if err != nil || bytes.Contains(data, []byte("/v1/guest/")) {
			t.Fatalf("unexpected Android code in %s", entry.Name)
		}
		found = found || bytes.Contains(data, []byte("wss://"+build.Host+"/v1/android/assist")) &&
			bytes.Contains(data, []byte("X-WeRemote-Version-Code")) && bytes.Contains(data, []byte("X-WeRemote-Package")) &&
			bytes.Contains(data, []byte("WR1|android|")) && bytes.Contains(data, []byte("WR2|android|"))
	}
	if !found {
		t.Fatal("missing Android assistance endpoint")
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

func TestAndroidShortInvite(t *testing.T) {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := x509.MarshalPKIXPublicKey(key.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	pub := base64.StdEncoding.EncodeToString(raw)
	if !validAndroidPublicKey(pub) || validAndroidPublicKey(pub+"=") || validAndroidPublicKey(base64.StdEncoding.EncodeToString(make([]byte, 91))) {
		t.Fatal("wrong public key validation")
	}
	var s controlSlot
	proof := randomHex(32)
	i := &androidInvite{admin: "a", publicKey: pub, expires: time.Now().Add(time.Minute)}
	if !s.invite(proof, i) || s.takeInvite(proof, nil, nil, false) != nil || s.takeInvite(proof, nil, nil, true) != i || s.takeInvite(proof, nil, nil, true) != nil {
		t.Fatal("short invitation must require key exchange and be single-use")
	}
	i.publicKey = ""
	if !s.invite(proof, i) || s.takeInvite(proof, nil, nil, true) != nil || s.takeInvite(proof, nil, nil, false) != i {
		t.Fatal("short invitation must not claim a legacy invitation")
	}
}

func TestAndroidControlConsent(t *testing.T) {
	for _, mode := range []string{"", "view", "guide", "touch"} {
		for _, size := range []int{24, 25, 26, 27, 28, 29, 39, 40, 41} {
			ok := mode == "guide" && size == 28 || (mode == "view" || mode == "guide") && size == 25
			if androidClientMessage(mode, websocket.MessageBinary, size) != ok || androidClientMessage(mode, websocket.MessageText, size) {
				t.Errorf("control message %q, size %d", mode, size)
			}
		}
	}
}
