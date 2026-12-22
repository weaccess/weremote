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
	"time"
)

// apksigner verifies the signature offline. The controller pins that exact
// signed file and checks that its executable matches the reviewed release.
func (d *directory) configureAndroidRelease(dir, pin string) error {
	if pin == "" {
		return nil
	}
	var build struct {
		Version, Host, SHA256, ReleaseDex, Revision string
		MinSDK, VersionCode                         int
		Run                                         int64
	}
	if err := json.Unmarshal(androidBuild, &build); err != nil {
		return err
	}
	if !tokenRE.MatchString(pin) || pin == build.SHA256 || d.shared == nil ||
		d.shared.agent != build.Host || d.shared.port != "443" {
		return errors.New("invalid DIRECTORY_ANDROID_SHA256 or incompatible Android host")
	}
	name := "WeRemote-Assistance-" + build.Version + ".apk"
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	const maxAPK = 16_000_000
	apk, err := io.ReadAll(io.LimitReader(f, maxAPK+1))
	if err != nil || len(apk) > maxAPK || hex.EncodeToString(digest(apk)) != pin {
		return errors.New("signed Android download does not match DIRECTORY_ANDROID_SHA256")
	}
	z, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil || !bytes.Contains(apk, []byte("APK Sig Block 42")) {
		return errors.New("expected an APK signed using apksigner")
	}
	dex, err := z.Open("classes.dex")
	if err != nil {
		return err
	}
	defer dex.Close()
	hash := sha256.New()
	if n, err := io.Copy(hash, io.LimitReader(dex, maxAPK+1)); err != nil || n > maxAPK || hex.EncodeToString(hash.Sum(nil)) != build.ReleaseDex {
		return errors.New("APK does not match the Android release for this controller")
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
	if d.androidManifest != nil {
		return d.androidManifest
	}
	return androidBuild
}

func (d directory) androidPackage(w http.ResponseWriter, r *http.Request, _ string) {
	if d.shared == nil {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="WeRemote-Assistance.apk"`)
	if d.androidAPK != nil {
		http.ServeContent(w, r, "WeRemote-Assistance.apk", time.Time{}, bytes.NewReader(d.androidAPK))
		return
	}
	http.ServeFileFS(w, r, assets, "web/WeRemote-Assistance.apk")
}
