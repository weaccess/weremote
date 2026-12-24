package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// The release owner can edit assets. Only accept the pair also approved in
// the protected main branch. Neither source may select an arbitrary URL.
const windowsIndex = "https://raw.githubusercontent.com/weaccess/weremote/refs/heads/main/cmd/directory/web/windows.json"
const windowsDownloads = "https://github.com/weaccess/weremote/releases/download/windows-v"

func windowsRedirect(r *http.Request, via []*http.Request) error {
	if len(via) > 0 && via[0].URL.String() == windowsIndex {
		return errors.New("unexpected manifest redirect")
	}
	if len(via) < 4 && r.URL.Scheme == "https" && r.URL.User == nil {
		switch r.URL.Host {
		case "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
	}
	return errors.New("unexpected GitHub redirect")
}

func windowsFetch(url string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: windowsRedirect}
	resp, err := client.Get(url)
	if err != nil {
		return nil, errors.New("échec de connexion HTTPS à GitHub")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > limit {
		return nil, errors.New("taille ou transfert GitHub incorrect")
	}
	return raw, nil
}

func (p *windowsPair) publish(folder string) error {
	f, err := os.CreateTemp(folder, ".windows-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(p); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(folder, windowsCache))
}

func syncWindows(folder string, fetch func(string, int64) ([]byte, error)) (string, error) {
	raw, err := fetch(windowsIndex, 4096)
	if err != nil {
		return "", err
	}
	var m windowsManifest
	if json.Unmarshal(raw, &m) != nil {
		return "", errors.New("manifeste Windows invalide")
	}
	if err = m.check(embeddedWindows()); err != nil {
		return "", err
	}
	old, _, err := readWindowsPair(folder, nil)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if old != nil {
		if err = m.check(old.Manifest); err != nil {
			return "", err
		}
		if m == old.Manifest {
			return m.PackageVersion, nil
		}
	}
	base := windowsDownloads + m.PackageVersion + "/"
	sums, err := fetch(base+"SHA256SUMS", 512)
	if err != nil {
		return "", err
	}
	if string(sums) != m.SHA256+"  "+windowsEXE+"\n"+m.InstallerSHA256+"  "+windowsMSI+"\n" {
		return "", errors.New("empreintes de la publication différentes de main")
	}
	next := windowsPair{Manifest: m}
	if next.EXE, err = fetch(base+windowsEXE, maxWindowsFile); err != nil {
		return "", err
	}
	if next.MSI, err = fetch(base+windowsMSI, maxWindowsFile); err != nil {
		return "", err
	}
	if err = next.validate(); err != nil {
		return "", err
	}
	if err = next.publish(folder); err != nil {
		return "", err
	}
	return m.PackageVersion, nil
}

func runWindowsSync(once bool) {
	for {
		v, err := syncWindows(windowsFolder, windowsFetch)
		if err != nil {
			log.Printf("Windows, synchronisation refusée, fichiers précédents conservés (%v)", err)
			if once {
				os.Exit(1)
			}
			time.Sleep(2 * time.Minute)
			continue
		}
		log.Printf("Windows %s · EXE et MSI non signés vérifiés avec les empreintes de main", v)
		if once {
			return
		}
		time.Sleep(15 * time.Minute)
	}
}
