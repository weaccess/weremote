package main

import (
	"net/http/httptest"
	"testing"
)

func TestWindowsUpdateStatus(t *testing.T) {
	// TailRemote's version is independent of the download's package version.
	target := windowsManifest{Version: "2.6.1", PackageVersion: "2.6.63"}
	for _, test := range []struct{ version, state, want string }{
		{"2.6.9", "offline", "available"},
		{"2.6.57", "online", "available"},
		{"2.6.63", "online", "current"},
		{"2.6.100", "online", "newer"},
		{"2.10.1", "offline", "newer"},
		{"", "online", ""},
		{"invalid", "online", ""},
		{"2.4.45", "expired", ""},
		{"2.4.45", "revoked", ""},
	} {
		dev := device{ClientVersion: test.version, State: test.state}
		if got := dev.updateStatus(target, androidTarget{}, phoneVersion{}); got != test.want {
			t.Errorf("%s %s: got %q, want %q", test.version, test.state, got, test.want)
		}
	}
}

func TestAndroidUpdateStatus(t *testing.T) {
	target := androidTarget{Version: "0.10.1", VersionCode: 18, Release: true}
	for _, test := range []struct {
		version string
		code    int
		pilot   bool
		want    string
	}{
		{"0.10.0", 17, false, "available"},
		{"0.10.1", 18, false, "current"},
		{"0.10.2", 19, false, "newer"},
		{"0.10.0", 18, false, ""},
		{"0.10.0", 17, true, ""},
		{"", 0, false, ""},
	} {
		dev := device{Android: true, ClientVersion: test.version, State: "online"}
		p := phoneVersion{test.version, test.code, test.pilot}
		if got := dev.updateStatus(windowsManifest{}, target, p); got != test.want {
			t.Errorf("%+v: got %q, want %q", p, got, test.want)
		}
		if got := dev.updateStatus(windowsManifest{}, androidTarget{}, p); got != "" {
			t.Errorf("no Android download: got %q", got)
		}
	}
}

func TestReportedAndroid(t *testing.T) {
	const pkg = "pro.weaccess.assist"
	for _, test := range []struct {
		name, code, pkg string
		want            phoneVersion
	}{
		{"0.10.1", "18", pkg, phoneVersion{"0.10.1", 18, false}},
		{"0.10.1", "18", pkg + ".pilot", phoneVersion{"0.10.1", 18, true}},
		{"", "", "", phoneVersion{}},
		{"<v>", "18", pkg, phoneVersion{}},
		{"0.10.1", "-1", pkg, phoneVersion{}},
		{"0.10.1", "018", pkg, phoneVersion{}},
		{"0.10.1", "2147483648", pkg, phoneVersion{}},
		{"0.10.1", "18", "other", phoneVersion{}},
	} {
		r := httptest.NewRequest("POST", "/v1/android/ready", nil)
		r.Header.Set("X-WeRemote-Version", test.name)
		r.Header.Set("X-WeRemote-Version-Code", test.code)
		r.Header.Set("X-WeRemote-Package", test.pkg)
		if got := reportedAndroid(r); got != test.want {
			t.Errorf("%+v: got %+v", test, got)
		}
	}
}
