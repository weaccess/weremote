package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestReleasePin(t *testing.T) {
	dir := t.TempDir()
	d := directory{shared: &sharedPort{agent: "directory.remote.weaccess.pro", port: "443"}}
	if d.configureAndroidRelease(dir, "") != nil || d.androidManifest != nil {
		t.Fatal("unexpected override")
	}
	var build struct {
		Version, SHA256 string
		ReleaseDex      map[string]string
	}
	if json.Unmarshal(androidBuild, &build) != nil || !tokenRE.MatchString(build.ReleaseDex["classes.dex"]) {
		t.Fatal("missing dex hash")
	}
	name := filepath.Join(dir, "WeRemote-Assistance-"+build.Version+".apk")
	pilot, _ := assets.ReadFile("web/WeRemote-Assistance.apk")
	if err := os.WriteFile(name, pilot, 0600); err != nil {
		t.Fatal(err)
	}
	for _, pin := range []string{"bad", randomHex(32), build.SHA256} {
		if d.configureAndroidRelease(dir, pin) == nil {
			t.Fatal("untrusted package accepted")
		}
	}
	bad := append(pilot, 1)
	if err := os.WriteFile(name, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if d.configureAndroidRelease(dir, hex.EncodeToString(digest(bad))) == nil {
		t.Fatal("wrong build pinned")
	}
}

func TestOfflineSignedRelease(t *testing.T) {
	dir := os.Getenv("WEREMOTE_TEST_SIGNED_DIR")
	if dir == "" {
		t.Skip("requires a locally signed release")
	}
	var build struct {
		Version, Host string
		VersionCode   int
	}
	if err := json.Unmarshal(androidBuild, &build); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "WeRemote-Assistance-"+build.Version+".apk")
	apk, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	pin := hex.EncodeToString(digest(apk))
	d := directory{shared: &sharedPort{agent: "other.example", port: "443"}}
	if err := d.configureAndroidRelease(dir, pin); err != nil {
		t.Fatal(err)
	}
	var selected struct{ Host string }
	if json.Unmarshal(d.androidMetadata(), &selected) != nil || selected.Host != "other.example" {
		t.Fatal("incorrect target directory")
	}
	d.shared.agent = build.Host
	if err := d.configureAndroidRelease(dir, pin); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Release     bool
		VersionCode int
		SHA256      string
	}
	if json.Unmarshal(d.androidManifest, &result) != nil || !result.Release || result.SHA256 != pin || result.VersionCode <= 0 || result.VersionCode != build.VersionCode {
		t.Fatal("wrong published manifest")
	}
	rec := httptest.NewRecorder()
	d.androidPackage(rec, httptest.NewRequest("GET", "/api/android-package", nil), "")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), apk) {
		t.Fatal("wrong download")
	}
}

func TestAndroidReleaseDexSet(t *testing.T) {
	expected := map[string]string{}
	for _, name := range []string{"classes.dex", "classes2.dex"} {
		expected[name] = hex.EncodeToString(digest([]byte(name)))
	}
	for _, tc := range []struct {
		entries []string
		ok      bool
	}{
		{[]string{"classes.dex", "classes2.dex"}, true},
		{[]string{"classes.dex"}, false},
		{[]string{"classes.dex", "classes2.dex", "extra.dex"}, false},
		{[]string{"classes.dex", "classes2.dex", "lib/x86/extra.so"}, false},
		{[]string{"classes.dex", "classes2.dex", "classes2.dex"}, false},
	} {
		var data bytes.Buffer
		writer := zip.NewWriter(&data)
		for _, name := range tc.entries {
			entry, err := writer.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := entry.Write([]byte(name)); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		reader, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
		if err != nil {
			t.Fatal(err)
		}
		if (verifyAndroidCode(reader, expected, 100, 17) == nil) != tc.ok {
			t.Errorf("unexpected result for %v", tc.entries)
		}
		if verifyAndroidCode(reader, expected, 13, 17) == nil {
			t.Error("accepted over-limit bytecode")
		}
	}
}
