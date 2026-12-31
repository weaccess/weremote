package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	windowsFolder  = "/windows"
	windowsCache   = "current.json"
	maxWindowsFile = 8 << 20
	windowsEXE     = "WeRemote.exe"
	windowsMSI     = "WeRemote-x64.msi"
)

type windowsManifest struct {
	Version         string `json:"version"`
	PackageVersion  string `json:"packageVersion"`
	Revision        string `json:"revision"`
	SHA256          string `json:"sha256"`
	InstallerSHA256 string `json:"installerSha256"`
	Artifact        string `json:"artifact"`
}

// One atomic rename publishes both files and their metadata. Only Manifest
// is exposed in the inventory. No path or URL comes from the manifest.
type windowsPair struct {
	Manifest windowsManifest
	EXE, MSI []byte
}

func windowsVersion(v string) (uint64, error) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, errors.New("invalid Windows version")
	}
	var n uint64
	for _, part := range parts {
		num, err := strconv.ParseUint(part, 10, 16)
		if err != nil || strconv.FormatUint(num, 10) != part {
			return 0, errors.New("invalid Windows version")
		}
		n = n<<16 | num
	}
	return n, nil
}

func (m windowsManifest) check(floor windowsManifest) error {
	v, err := windowsVersion(m.PackageVersion)
	minimum, floorErr := windowsVersion(floor.PackageVersion)
	_, sourceErr := windowsVersion(m.Version)
	if err != nil || floorErr != nil || sourceErr != nil || v == 0 ||
		!revisionRE.MatchString(m.Revision) || !tokenRE.MatchString(m.SHA256) ||
		!tokenRE.MatchString(m.InstallerSHA256) || !strings.HasPrefix(m.Artifact, "sha256:") ||
		!tokenRE.MatchString(strings.TrimPrefix(m.Artifact, "sha256:")) {
		return errors.New("invalid Windows manifest")
	}
	if v < minimum || (v == minimum && m != floor) {
		return errors.New("Windows downgrade or version replacement refused")
	}
	return nil
}

func (p *windowsPair) validate() error {
	m := p.Manifest
	var header []byte
	for _, b := range []byte("X-WeRemote-Revision: " + m.Revision + "\r\n") {
		header = append(header, b, 0)
	}
	if len(p.EXE) > maxWindowsFile || len(p.MSI) > maxWindowsFile ||
		hex.EncodeToString(digest(p.EXE)) != m.SHA256 || hex.EncodeToString(digest(p.MSI)) != m.InstallerSHA256 ||
		!bytes.HasPrefix(p.EXE, []byte("MZ")) || !bytes.Contains(p.EXE, header) ||
		!bytes.HasPrefix(p.MSI, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")) ||
		!bytes.Contains(p.MSI, []byte("ProductVersion"+m.PackageVersion+"UpgradeCode")) {
		return errors.New("invalid Windows package or digest")
	}
	return nil
}

func embeddedWindows() windowsManifest {
	var m windowsManifest
	if json.Unmarshal(windowsBuild, &m) != nil || m.check(m) != nil {
		panic("invalid embedded Windows manifest")
	}
	return m
}

type windowsFeed struct {
	current atomic.Pointer[windowsPair]
	last    os.FileInfo // only accessed by the single reader loop
}

func readWindowsPair(folder string, last os.FileInfo) (*windowsPair, os.FileInfo, error) {
	file, err := os.Open(filepath.Join(folder, windowsCache))
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if last != nil && os.SameFile(last, info) && last.ModTime() == info.ModTime() && last.Size() == info.Size() {
		return nil, info, nil
	}
	// The two binaries are encoded as base64 by encoding/json.
	const maxCache = 3 * maxWindowsFile
	raw, err := io.ReadAll(io.LimitReader(file, maxCache+1))
	var p windowsPair
	if err != nil || len(raw) > maxCache || json.Unmarshal(raw, &p) != nil {
		return nil, nil, errors.New("invalid Windows cache")
	}
	if err = p.Manifest.check(p.Manifest); err != nil {
		return nil, nil, err
	}
	if err = p.validate(); err != nil {
		return nil, nil, err
	}
	return &p, info, nil
}

func (f *windowsFeed) reload(folder string) error {
	floor := embeddedWindows()
	if prev := f.current.Load(); prev != nil {
		floor = prev.Manifest
	}
	next, info, err := readWindowsPair(folder, f.last)
	if err != nil || next == nil {
		return err
	}
	if err = next.Manifest.check(floor); err != nil {
		return err
	}
	f.current.Store(next)
	f.last = info
	log.Printf("Windows %s disponible dans la console", next.Manifest.PackageVersion)
	return nil
}

// Keep the mapping after sync replaces a download, even across restarts.
// Only record verified packages, never a version asserted by a device.
// Different builds of the same source revision are indistinguishable.
func (d directory) recordWindows(m windowsManifest) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := d.db.ExecContext(ctx, `INSERT INTO windows_releases(revision,package_version) VALUES ($1,$2)
		ON CONFLICT (revision) DO UPDATE SET package_version=''
		WHERE windows_releases.package_version<>excluded.package_version AND windows_releases.package_version<>''`, m.Revision, m.PackageVersion)
	return err
}

func (d *directory) configureWindowsFeed(folder string) {
	f := &windowsFeed{}
	d.windows = f
	// An unavailable GitHub or cache must never prevent console startup.
	var recorded *windowsPair
	reload := func() {
		if err := f.reload(folder); err != nil {
			log.Printf("Windows, conservation de la dernière version validée (%T)", err)
		}
		if current := f.current.Load(); current != nil && current != recorded {
			if err := d.recordWindows(current.Manifest); err != nil {
				log.Printf("catalogue Windows indisponible (%T)", err)
				return
			}
			recorded = current
		}
	}
	reload()
	go func() {
		for range time.Tick(15 * time.Second) {
			reload()
		}
	}()
}

func (d directory) windowsMetadata() windowsManifest {
	if d.windows != nil {
		if p := d.windows.current.Load(); p != nil {
			return p.Manifest
		}
	}
	return embeddedWindows()
}

func (d directory) windowsPackage(name string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		if d.windows != nil {
			if p := d.windows.current.Load(); p != nil {
				data := p.EXE
				if name == windowsMSI {
					data = p.MSI
				}
				http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
				return
			}
		}
		http.ServeFileFS(w, r, assets, "web/"+name)
	}
}
