package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"image/png"
	"testing"
)

func TestEnrollmentTarget(t *testing.T) {
	for _, test := range []struct{ host, port, authority string }{
		{"directory.remote.weaccess.pro", "443", "directory.remote.weaccess.pro"},
		{"directory.example.test", "8443", "directory.example.test:8443"},
	} {
		s := &sharedPort{agent: test.host, port: test.port}
		if s.agentAuthority() != test.authority {
			t.Fatal("agent authority")
		}
		d := directory{shared: s}
		if d.windowsServer() != test.authority {
			t.Fatal("wrong HTTPS URL in Windows invitation")
		}
		code := "WR-ABCD-EFGH-JKLM-NPQR"
		payload, image, err := s.enrollmentQR(code)
		if err != nil || payload != "WR1|android|"+test.authority+"|"+code {
			t.Fatal("invalid phone invitation")
		}
		if _, err := png.Decode(bytes.NewReader(image)); err != nil {
			t.Fatal(err)
		}
		named, pngData, err := s.namedEnrollmentQR("weaccess", code)
		if err != nil || named != "WR2|android|"+test.authority+"|weaccess|"+code {
			t.Fatal("wrong organization or host in enrollment QR")
		}
		if _, err := png.Decode(bytes.NewReader(pngData)); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.namedEnrollmentQR("incorrect|tenant", code); err == nil {
			t.Fatal("ambiguous organization accepted")
		}
		if !s.acceptsAndroid("directory.remote.weaccess.pro", 9) || s.acceptsAndroid("directory.remote.weaccess.pro", 8) != (test.port == "443") {
			t.Fatal("incompatible APK for the selected directory")
		}
		var meta struct{ Host, SHA256 string }
		if json.Unmarshal(d.androidMetadata(), &meta) != nil || meta.Host != test.authority || !tokenRE.MatchString(meta.SHA256) {
			t.Fatal("incorrect APK metadata")
		}
	}
}

func TestAndroidInvitationReference(t *testing.T) {
	// Shared with EnrollmentPayloadTest on Android.
	host := "directory.client.test:8443"
	proof := hex.EncodeToString(digest([]byte("WeRemote Android enroll v1 WRABCDEFGHJKLMNPQR")))
	want := "DB41-B3D6-6976"
	if phoneReference(host, "weaccess", proof) != want ||
		phoneReference(host, "other", proof) == want ||
		phoneReference("other.test", "weaccess", proof) == want ||
		phoneReference(host, "weaccess", "other") == want {
		t.Fatal("invitation reference must match only the same domain, tenant and invitation")
	}
}

func TestWindowsPrivateAgent(t *testing.T) {
	for _, item := range []struct{ host, port, want string }{
		{"directory.client.test", "9443", "directory.client.test:9443"},
		{"directory.client.test", "443", "directory.client.test"},
		{"directory.client.test", "", "directory.client.test"},
		{"", "443", ""}, {"127.0.0.1", "443", ""}, {"wrong.test@domain.test", "443", ""},
		{"directory.client.test", "0", ""}, {"directory.client.test", "65536", ""},
	} {
		d := directory{privateAgent: privateAgentAuthority(item.host, item.port)}
		if d.windowsServer() != item.want {
			t.Fatal("incorrect private agent")
		}
	}
}

func TestWindowsInvitationEncoding(t *testing.T) {
	var token [32]byte
	for i := range token {
		token[i] = byte(i)
	}
	// Shared vector with the native Windows test. No visible URL or raw token.
	const expected = "WR2-aHR0cHM6Ly9kaXJlY3RvcnkuY2xpZW50LnRlc3Q6ODQ0MwAAAQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHw"
	if windowsInvitation("directory.client.test:8443", token) != expected {
		t.Fatal("Windows invitation format changed")
	}
	d := directory{shared: &sharedPort{agent: "invalid@host.test", port: "443"}}
	if d.windowsServer() != "" {
		t.Fatal("invalid agent")
	}
}
