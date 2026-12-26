package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func windowsFixture(t *testing.T) windowsPair {
	t.Helper()
	read := func(name string) []byte {
		data, err := assets.ReadFile("web/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	return windowsPair{embeddedWindows(), read(windowsEXE), read(windowsMSI)}
}

func nextWindows(p windowsPair) windowsPair {
	v := p.Manifest.PackageVersion
	idx := strings.LastIndexByte(v, '.') + 1
	n, _ := strconv.Atoi(v[idx:])
	next := v[:idx] + strconv.Itoa(n+1)
	p.MSI = bytes.Replace(p.MSI, []byte("ProductVersion"+v), []byte("ProductVersion"+next), 1)
	p.EXE = append(bytes.Clone(p.EXE), 0)
	p.Manifest.PackageVersion = next
	p.Manifest.SHA256 = hex.EncodeToString(digest(p.EXE))
	p.Manifest.InstallerSHA256 = hex.EncodeToString(digest(p.MSI))
	return p
}

func windowsFiles(p windowsPair) map[string][]byte {
	m := p.Manifest
	index, _ := json.Marshal(m)
	base := windowsDownloads + m.PackageVersion + "/"
	return map[string][]byte{
		windowsIndex: index, base + windowsEXE: p.EXE, base + windowsMSI: p.MSI,
		base + "WeRemote-SHA256SUMS": []byte(m.SHA256 + "  " + windowsEXE + "\n" + m.InstallerSHA256 + "  " + windowsMSI + "\n"),
	}
}

func TestWindowsSyncAndReload(t *testing.T) {
	folder := t.TempDir()
	feed := &windowsFeed{}
	d := directory{windows: feed}
	installed := windowsFixture(t)
	check := func(want windowsPair) {
		t.Helper()
		raw, _ := json.Marshal(d.windowsMetadata())
		var m windowsManifest
		if len(raw) > 1024 || json.Unmarshal(raw, &m) != nil || m != want.Manifest {
			t.Fatal("wrong inventory metadata")
		}
		for name, expected := range map[string][]byte{windowsEXE: want.EXE, windowsMSI: want.MSI} {
			rec := httptest.NewRecorder()
			d.windowsPackage(name)(rec, httptest.NewRequest(http.MethodGet, "/", nil), "")
			if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), expected) || rec.Header().Get("Content-Disposition") != `attachment; filename="`+name+`"` {
				t.Fatal("wrong download", name)
			}
		}
	}
	check(installed) // Offline fallback with automatic sync enabled but no cache.
	var hits int
	files := windowsFiles(installed)
	fetch := func(url string, limit int64) ([]byte, error) {
		hits++
		b, ok := files[url]
		if !ok || int64(len(b)) > limit {
			return nil, errors.New("unavailable")
		}
		return b, nil
	}
	sync := func(success bool) {
		t.Helper()
		if _, err := syncWindows(folder, fetch); (err == nil) != success {
			t.Fatalf("expected sync success %v, got %v", success, err)
		}
		if err := feed.reload(folder); err != nil {
			t.Fatal(err)
		}
	}
	sync(true)
	if feed.current.Load() == nil || hits != 4 {
		t.Fatal("no initial publication")
	}
	hits = 0
	sync(true)
	if hits != 1 {
		t.Fatal("already cached files downloaded again")
	}
	newer := nextWindows(installed)
	base := windowsDownloads + newer.Manifest.PackageVersion + "/"
	for _, name := range []string{"WeRemote-SHA256SUMS", windowsEXE, windowsMSI} {
		files = windowsFiles(newer)
		delete(files, base+name)
		sync(false)
		check(installed)
		files[base+name] = []byte("corrupt")
		sync(false)
		check(installed)
	}
	files = windowsFiles(newer)
	sync(true)
	check(newer)
	// New sync process, same disk. Never replace a version or go backwards.
	files = windowsFiles(installed)
	sync(false)
	changed := newer
	changed.EXE = installed.EXE
	changed.Manifest.SHA256 = installed.Manifest.SHA256
	files = windowsFiles(changed)
	sync(false)
	check(newer)
	if err := installed.publish(folder); err != nil {
		t.Fatal(err)
	}
	if feed.reload(folder) == nil {
		t.Fatal("rollback accepted by console")
	}
	check(newer)
	if err := os.WriteFile(filepath.Join(folder, windowsCache), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if feed.reload(folder) == nil {
		t.Fatal("invalid cache accepted")
	}
	check(newer)
}

func TestWindowsFeedValidation(t *testing.T) {
	p := windowsFixture(t)
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	bad := p
	bad.Manifest.Revision = strings.Repeat("0", 40)
	if bad.validate() == nil {
		t.Fatal("mismatched client revision")
	}
	bad = p
	bad.Manifest.PackageVersion = "1.0.0"
	if bad.validate() == nil || bad.Manifest.check(p.Manifest) == nil {
		t.Fatal("wrong MSI version")
	}
	for _, v := range []string{"2.4.39/../x", "0.0.0", "2.4", "2.4.099", "2.4.65536", "v2.4.42"} {
		bad.Manifest.PackageVersion = v
		if bad.Manifest.check(p.Manifest) == nil {
			t.Fatal("unsafe version", v)
		}
	}
	low, _ := windowsVersion("2.4.9")
	high, _ := windowsVersion("2.4.10")
	if low >= high {
		t.Fatal("incorrect numeric version order")
	}
	index, _ := http.NewRequest(http.MethodGet, windowsIndex, nil)
	asset, _ := http.NewRequest(http.MethodGet, "https://release-assets.githubusercontent.com/asset", nil)
	if windowsRedirect(asset, []*http.Request{index}) == nil {
		t.Fatal("manifest must come directly from the protected branch")
	}
	for url, ok := range map[string]bool{
		"https://release-assets.githubusercontent.com/github-production":  true,
		"https://objects.githubusercontent.com/asset":                     true,
		"http://release-assets.githubusercontent.com/asset":               false,
		"https://release-assets.githubusercontent.com.evil.example/asset": false,
		"https://user@objects.githubusercontent.com/asset":                false,
		"https://127.0.0.1/asset":                                         false,
	} {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil || (windowsRedirect(req, nil) == nil) != ok {
			t.Fatal("unexpected redirect policy", url)
		}
	}
}
