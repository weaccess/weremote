package main

import (
	"cmp"
	"net/http"
	"strconv"
)

// This is an inventory hint, never a proof of identity or file integrity.
// Older Android apps send no version. Invalid metadata must not break presence.
type phoneVersion struct {
	Name  string
	Code  int
	Pilot bool
}

func reportedAndroid(r *http.Request) phoneVersion {
	name := r.Header.Get("X-WeRemote-Version")
	code := r.Header.Get("X-WeRemote-Version-Code")
	pkg := r.Header.Get("X-WeRemote-Package")
	n, err := strconv.ParseUint(code, 10, 31)
	if !androidVersion.MatchString(name) || err != nil || n == 0 || strconv.FormatUint(n, 10) != code ||
		(pkg != "pro.weaccess.assist" && pkg != "pro.weaccess.assist.pilot") {
		return phoneVersion{}
	}
	return phoneVersion{name, int(n), pkg == "pro.weaccess.assist.pilot"}
}

type androidTarget struct {
	Version     string
	VersionCode int
	Release     bool
}

func (dev device) updateStatus(windows windowsManifest, android androidTarget, phone phoneVersion) string {
	if dev.State == "revoked" || dev.State == "expired" || dev.ClientVersion == "" {
		return ""
	}
	var order int
	if dev.Android {
		// Different package IDs cannot upgrade each other.
		if android.VersionCode <= 0 || phone.Code <= 0 || android.Release == phone.Pilot ||
			(android.VersionCode == phone.Code && android.Version != phone.Name) {
			return ""
		}
		order = cmp.Compare(phone.Code, android.VersionCode)
	} else {
		installed, err := windowsVersion(dev.ClientVersion)
		available, targetErr := windowsVersion(windows.PackageVersion)
		if err != nil || targetErr != nil || installed == 0 || available == 0 {
			return ""
		}
		order = cmp.Compare(installed, available)
	}
	switch order {
	case -1:
		return "available"
	case 1:
		return "newer"
	default:
		return "current"
	}
}
