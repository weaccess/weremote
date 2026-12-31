package main

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// Read through the MIME envelope, just as a receiving application does.
func mailParts(t *testing.T, data []byte, contentType string) *multipart.Reader {
	t.Helper()
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil || params["boundary"] == "" {
		t.Fatal("missing MIME boundary", err)
	}
	return multipart.NewReader(bytes.NewReader(data), params["boundary"])
}

func readPart(t *testing.T, r *multipart.Reader, want string) ([]byte, string) {
	t.Helper()
	p, err := r.NextPart()
	if err != nil {
		t.Fatal(err)
	}
	typ := p.Header.Get("Content-Type")
	if !strings.HasPrefix(typ, want) {
		t.Fatalf("expected %s, got %s", want, typ)
	}
	data, err := io.ReadAll(p)
	if err != nil {
		t.Fatal(err)
	}
	return data, typ
}

func TestEmailAlternatives(t *testing.T) {
	m := &mailer{from: "sender@example.org", consoleHost: "console.example.org"}
	now := time.Now()
	for _, en := range []bool{false, true} {
		cases := []mailContent{factorContent("012345", en), closureContent("acme", "167894", en), memberContent("acme", "tech@example.org", "technician", now, en)}
		for _, l := range []emailLink{{Purpose: "invite", Role: "admin"}, {Purpose: "invite", Role: "technician"}, {Purpose: "create"}, {Purpose: "create", AdminID: "operator"}, {Purpose: "reset"}, {Purpose: "migrate"}, {Purpose: "bootstrap"}} {
			l.Tenant = "acme"
			fragment := "activate"
			if l.Purpose == "reset" {
				fragment = "reset"
			}
			c := linkContent(l, "https://console.example.org/#"+fragment+"="+strings.Repeat("a", 64), en)
			switch l.Purpose {
			case "invite":
				if !strings.Contains(c.Expiry, c.tr("sans date d’expiration", "no expiration date")) || strings.Contains(c.Expiry, "30 minutes") {
					t.Fatal("unexpected team invitation lifetime", c.Expiry)
				}
			case "create", "migrate", "bootstrap":
				if !strings.Contains(c.Expiry, "30 minutes") {
					t.Fatal("missing temporary link lifetime", l.Purpose)
				}
			}
			if l.Role != "" && !strings.Contains(strings.ToLower(c.plain()), strings.ToLower(c.role(l.Role))) {
				t.Fatal("wrong role")
			}
			cases = append(cases, c)
		}
		for _, kind := range []string{"registered", "revoked", "deleted", "closed", "requested", "activated"} {
			cases = append(cases, opsContent(kind, "acme", "<strong>unsafe</strong>\r\n\u202e", true, now, en))
		}
		for _, c := range cases {
			raw, err := m.message("recipient@example.org", c)
			if err != nil {
				t.Fatal(err)
			}
			msg, err := mail.ReadMessage(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
			if err != nil || subject != c.Subject || c.Lang == "en" != en {
				t.Fatal("wrong language or subject", subject)
			}
			data, err := io.ReadAll(msg.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/alternative;") {
				t.Fatal("missing alternatives")
			}
			alt := mailParts(t, data, msg.Header.Get("Content-Type"))
			txt, _ := readPart(t, alt, "text/plain")
			sub, typ := readPart(t, alt, "multipart/related")
			if _, err = alt.NextPart(); err != io.EOF {
				t.Fatal("unexpected alternative")
			}
			r := mailParts(t, sub, typ)
			markup, _ := readPart(t, r, "text/html")
			html := string(markup)
			if string(txt) != c.plain() || !strings.Contains(html, `lang="`+c.Lang+`"`) || !strings.Contains(html, "console.example.org") || strings.Contains(html, "ZgotmplZ") || strings.Contains(html, "<strong>unsafe") || strings.Contains(html, "\u202e") {
				t.Fatal("unexpected representation", c.Title)
			}
			if c.Expiry != "" && (!strings.Contains(html, c.Expiry) || !bytes.Contains(txt, []byte(c.Expiry))) {
				t.Fatal("missing lifetime in email", c.Title)
			}
			if c.Link != "" {
				if !strings.Contains(html, `href="`+c.Link+`"`) || !strings.Contains(string(txt), c.Link) {
					t.Fatal("action link differs")
				}
			} else if strings.Contains(html, "href=") {
				t.Fatal("unexpected action")
			}
			if c.Code != "" && (!strings.Contains(html, c.Code) || !strings.Contains(string(txt), c.Code) || strings.Contains(subject, c.Code)) {
				t.Fatal("invalid code placement")
			}
			count := 0
			for {
				img, err := r.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				cid := strings.Trim(img.Header.Get("Content-ID"), "<>")
				if img.Header.Get("Content-Type") != "image/png" || img.Header.Get("Content-Disposition") != "inline" || !strings.Contains(html, `src="cid:`+cid+`"`) {
					t.Fatal("invalid inline image")
				}
				count++
			}
			if count < 2 || count != strings.Count(html, "src=") {
				t.Fatal("missing image or external request")
			}
		}
	}
	c := factorContent("123456", false)
	c.Subject += "\r\nBcc: other@example.org"
	if _, err := m.message("recipient@example.org", c); err == nil {
		t.Fatal("invalid header accepted")
	}
}
