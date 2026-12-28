package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Limit the compressed universal APK separately from its extracted DEX
// and native libraries. Starting with v17, verify every ABI of WebRTC.
const maxAPK = 32_000_000
const maxAndroidCode = 72_000_000

// From Android 0.8 the build host is a default only. Older APKs cannot
// select a directory and must never be offered to an unrelated installation.
const androidSelectableServer = 9

func (s *sharedPort) acceptsAndroid(host string, code int) bool {
	return s != nil && (code >= androidSelectableServer || s.agentAuthority() == host)
}

// apksigner verifies the signature offline. The controller pins that exact
// signed file and checks that its executable matches the reviewed release.
func (d *directory) configureAndroidRelease(dir, pin string) error {
	if pin == "" {
		return nil
	}
	var build struct {
		Version, Host, SHA256, Revision string
		ReleaseDex                      map[string]string
		MinSDK, VersionCode             int
		Run                             int64
	}
	if err := json.Unmarshal(androidBuild, &build); err != nil {
		return err
	}
	if !tokenRE.MatchString(pin) || pin == build.SHA256 || !d.shared.acceptsAndroid(build.Host, build.VersionCode) {
		return errors.New("invalid DIRECTORY_ANDROID_SHA256 or incompatible Android host")
	}
	name := "WeRemote-Assistance-" + build.Version + ".apk"
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	apk, err := io.ReadAll(io.LimitReader(f, maxAPK+1))
	if err != nil || len(apk) > maxAPK || hex.EncodeToString(digest(apk)) != pin {
		return errors.New("signed Android download does not match DIRECTORY_ANDROID_SHA256")
	}
	z, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil || !bytes.Contains(apk, []byte("APK Sig Block 42")) {
		return errors.New("expected an APK signed using apksigner")
	}
	if err := verifyAndroidCode(z, build.ReleaseDex, maxAndroidCode, build.VersionCode); err != nil {
		return err
	}
	d.androidManifest, err = json.Marshal(map[string]any{
		"version": build.Version, "versionCode": build.VersionCode, "minSdk": build.MinSDK, "revision": build.Revision,
		"run": build.Run, "host": build.Host, "sha256": pin, "release": true,
	})
	if err != nil {
		return err
	}
	d.androidAPK = apk
	return nil
}

func (d directory) androidMetadata() json.RawMessage {
	d = d.androidSnapshot()
	raw := d.androidManifest
	if raw == nil {
		raw = androidBuild
	}
	if d.shared == nil {
		return raw
	}
	var build map[string]json.RawMessage
	if json.Unmarshal(raw, &build) != nil {
		return nil
	}
	build["host"], _ = json.Marshal(d.shared.agentAuthority())
	result, _ := json.Marshal(build)
	return result
}

func (d directory) androidPackage(w http.ResponseWriter, r *http.Request, _ string) {
	if d.shared == nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="WeRemote-Assistance.apk"`)
	d = d.androidSnapshot()
	if d.androidAPK != nil {
		http.ServeContent(w, r, "WeRemote-Assistance.apk", time.Time{}, bytes.NewReader(d.androidAPK))
		return
	}
	http.ServeFileFS(w, r, assets, "web/WeRemote-Assistance.apk")
}

// Verify the complete set of executable files before serving a locally signed APK.
func verifyAndroidCode(z *zip.Reader, expected map[string]string, remaining int64, versionCode int) error {
	invalid := errors.New("APK does not match the Android release for this controller")
	seen := make(map[string]bool)
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ".dex") && !(versionCode >= 17 && strings.HasSuffix(f.Name, ".so")) {
			continue
		}
		want, ok := expected[f.Name]
		if !ok || seen[f.Name] || f.UncompressedSize64 > uint64(remaining) {
			return invalid
		}
		seen[f.Name] = true
		file, err := f.Open()
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(file, remaining+1))
		file.Close()
		if err != nil || n > remaining || hex.EncodeToString(hash.Sum(nil)) != want {
			return invalid
		}
		remaining -= n
	}
	if !seen["classes.dex"] || len(expected) != len(seen) {
		return invalid
	}
	return nil
}
