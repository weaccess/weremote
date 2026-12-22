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

func TestAndroidFeedSnapshot(t *testing.T) {
	dir := t.TempDir()
	pin := randomHex(64)
	feed := &androidFeed{folder: dir, certificate: pin}
	d := directory{feed: feed, shared: &sharedPort{agent: "directory.remote.weaccess.pro", port: "443"}}
	feed.target = d.shared
	if feed.reload() == nil {
		t.Fatal("enabled automatic channel without a publication")
	}
	store := func(code int, cert string) []byte {
		data := []byte{byte(code)}
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		z.SetComment("APK Sig Block 42") // Signature verification belongs to the publisher, tested with apksigner.
		entry, err := z.Create("classes.dex")
		if err != nil {
			t.Fatal(err)
		}
		entry.Write(data)
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		sum := hex.EncodeToString(digest(b.Bytes()))
		meta, _ := json.Marshal(map[string]any{
			"version": "0.7.0", "versionCode": code, "sha256": sum, "certificate": cert,
			"release": true, "minSdk": 26, "host": d.shared.agent,
			"releaseDex": map[string]string{"classes.dex": hex.EncodeToString(digest(data))},
		})
		if err := os.WriteFile(filepath.Join(dir, sum+".apk"), b.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "current.json"), meta, 0600); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	first := store(8, pin)
	other := &androidFeed{folder: dir, certificate: pin, target: &sharedPort{agent: "directory.customer.test", port: "8443"}}
	if other.reload() == nil {
		t.Fatal("fixed server APK accepted on site")
	}
	if err := feed.reload(); err != nil {
		t.Fatal(err)
	}
	snapshot := d.androidSnapshot()
	key := d.androidDownloadHash("link")
	store(9, randomHex(64))
	if feed.reload() == nil {
		t.Fatal("accepted a different signer")
	}
	second := store(9, pin)
	if err := other.reload(); err != nil {
		t.Fatal(err)
	}
	onSite := directory{shared: other.target, feed: other}
	var display struct{ Host string }
	if json.Unmarshal(onSite.androidMetadata(), &display) != nil || display.Host != "directory.customer.test:8443" ||
		!bytes.Equal(onSite.androidSnapshot().androidAPK, second) {
		t.Fatal("on-site APK or authority differs")
	}
	if err := feed.reload(); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(key, d.androidDownloadHash("link")) || !bytes.Equal(key, snapshot.androidDownloadHash("link")) {
		t.Fatal("old download link works with a new update")
	}
	store(8, pin)
	if feed.reload() == nil {
		t.Fatal("accepted rollback")
	}
	store(10, pin)
	if err := os.WriteFile(filepath.Join(dir, "current.json"), []byte("{"), 0600); err != nil || feed.reload() == nil {
		t.Fatal("invalid reload")
	}
	check := func(server directory, expected []byte) {
		t.Helper()
		w := httptest.NewRecorder()
		server.androidPackage(w, httptest.NewRequest("GET", "/api/android-package", nil), "")
		if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), expected) {
			t.Fatal("incorrect APK after reload")
		}
	}
	check(snapshot, first)
	check(d, second)
}
