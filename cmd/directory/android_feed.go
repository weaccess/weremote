package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"time"
)

// The updater verifies Android signatures before publishing to a shared volume.
// The directory has read-only access. Each request uses one immutable snapshot.
type androidFeed struct {
	folder, certificate string
	target              *sharedPort
	current             atomic.Pointer[androidPublication]
}

type androidPublication struct {
	apk      []byte
	metadata json.RawMessage
	code     int
}

var androidVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

func (f *androidFeed) reload() error {
	file, err := os.Open(filepath.Join(f.folder, "current.json"))
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 16385))
	if err != nil || len(raw) > 16384 {
		return errors.New("invalid Android manifest")
	}
	old := f.current.Load()
	if old != nil && bytes.Equal(raw, old.metadata) {
		return nil
	}
	var info struct {
		Version, Host, SHA256, Certificate string
		MinSdk, VersionCode                int
		Release                            bool
		ReleaseDex                         map[string]string
	}
	if json.Unmarshal(raw, &info) != nil || !info.Release || info.MinSdk != 26 ||
		info.Host != "directory.remote.weaccess.pro" || !f.target.acceptsAndroid(info.Host, info.VersionCode) || info.Certificate != f.certificate ||
		!androidVersion.MatchString(info.Version) || !tokenRE.MatchString(info.SHA256) ||
		info.VersionCode <= 0 || (old != nil && info.VersionCode <= old.code) {
		return errors.New("invalid Android publication or rollback")
	}
	apkFile, err := os.Open(filepath.Join(f.folder, info.SHA256+".apk"))
	if err != nil {
		return err
	}
	defer apkFile.Close()
	const maxAPK = 16_000_000
	apk, err := io.ReadAll(io.LimitReader(apkFile, maxAPK+1))
	if err != nil || len(apk) > maxAPK || hex.EncodeToString(digest(apk)) != info.SHA256 ||
		!bytes.Contains(apk, []byte("APK Sig Block 42")) {
		return errors.New("invalid Android APK")
	}
	archive, err := zip.NewReader(bytes.NewReader(apk), int64(len(apk)))
	if err != nil {
		return err
	}
	if err = verifyAndroidCode(archive, info.ReleaseDex, maxAPK); err != nil {
		return err
	}
	f.current.Store(&androidPublication{apk, raw, info.VersionCode})
	log.Printf("Android %s disponible dans la console", info.Version)
	return nil
}

func (d *directory) configureAndroidFeed(folder, pin string) error {
	if !tokenRE.MatchString(pin) || d.shared == nil {
		return errors.New("invalid Android certificate or incompatible agent host")
	}
	feed := &androidFeed{folder: folder, certificate: pin, target: d.shared}
	if err := feed.reload(); err != nil {
		return err
	}
	d.feed = feed
	go func() {
		for range time.Tick(15 * time.Second) {
			if err := feed.reload(); err != nil {
				log.Printf("Android, conservation de la dernière version validée (%T)", err)
			}
		}
	}()
	return nil
}

func (d directory) androidSnapshot() directory {
	if d.feed != nil {
		v := d.feed.current.Load()
		d.androidManifest, d.androidAPK, d.feed = v.metadata, v.apk, nil
	}
	return d
}
