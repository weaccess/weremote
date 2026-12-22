package main

import (
	"bytes"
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
		token := randomHex(32)
		d := directory{shared: s}
		if d.windowsInvitation(token)["invitation"] != "WR1|windows|"+token+"|https://"+test.authority {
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
		if !s.acceptsAndroid("directory.remote.weaccess.pro", 9) || s.acceptsAndroid("directory.remote.weaccess.pro", 8) != (test.port == "443") {
			t.Fatal("incompatible APK for the selected directory")
		}
		var meta struct{ Host, SHA256 string }
		if json.Unmarshal(d.androidMetadata(), &meta) != nil || meta.Host != test.authority || !tokenRE.MatchString(meta.SHA256) {
			t.Fatal("incorrect APK metadata")
		}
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
		result := d.windowsInvitation("secret")
		if result["code"] != "secret" || d.privateAgent != item.want {
			t.Fatal("incorrect private agent")
		}
		if item.want == "" {
			if len(result) != 1 {
				t.Fatal("derived a server without a configured DNS name")
			}
		} else if result["invitation"] != "WR1|windows|secret|https://"+item.want {
			t.Fatal("wrong private invitation")
		}
	}
}
