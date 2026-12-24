package main

import (
	"context"
	"log"
	"os"
	"os/exec"
	"time"
)

func updateAndroid() error {
	// Limit the lifetime of the APK verifier independently of Windows.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "/app/integrations/android/sync_release.py")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

func updateWindows() error {
	version, err := syncWindows(windowsFolder, windowsFetch)
	if err == nil {
		log.Printf("Windows %s · EXE et MSI non signés vérifiés avec les empreintes de main", version)
	}
	return err
}

type syncJob struct {
	platform string
	update   func() error
}

func (j syncJob) check() bool {
	if err := j.update(); err != nil {
		log.Printf("%s, synchronisation refusée, fichiers précédents conservés (%v)", j.platform, err)
		return false
	}
	return true
}

// One serial loop per platform. Slow downloads and retries on one platform
// must never delay the other. The two publishers use separate volumes.
func (j syncJob) poll() {
	for {
		if j.check() {
			time.Sleep(15 * time.Minute)
		} else {
			time.Sleep(2 * time.Minute)
		}
	}
}

func runClientSync(command string) {
	android := syncJob{"Android", updateAndroid}
	windows := syncJob{"Windows", updateWindows}
	switch command {
	case "android-fetch":
		if !android.check() {
			os.Exit(1)
		}
		return
	case "windows-fetch":
		if !windows.check() {
			os.Exit(1)
		}
		return
	}
	if os.Getenv("ANDROID_CERT_SHA256") != "" {
		if os.Getenv("DIRECTORY_WINDOWS_AUTO") == "preview" {
			go windows.poll()
		}
		android.poll()
	} else if os.Getenv("DIRECTORY_WINDOWS_AUTO") == "preview" {
		windows.poll()
	} else {
		log.Fatal("aucune plateforme à synchroniser")
	}
}
