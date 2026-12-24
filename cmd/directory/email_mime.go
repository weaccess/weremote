package main

import (
	"bytes"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strings"
	"time"
)

//go:embed emails/*.html emails/*.png
var mailFiles embed.FS

var mailTemplate = template.Must(template.New("frame.html").Funcs(template.FuncMap{
	"odd": func(i int) bool { return i%2 == 1 },
}).ParseFS(mailFiles, "emails/*.html"))

func textPart(w *multipart.Writer, kind string, body []byte) error {
	part, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
	if err != nil {
		return err
	}
	enc := quotedprintable.NewWriter(part)
	if _, err = enc.Write(body); err != nil {
		return err
	}
	return enc.Close()
}

func inlinePNG(w *multipart.Writer, name, id string) error {
	data, err := mailFiles.ReadFile("emails/" + name + ".png")
	if err != nil {
		return err
	}
	part, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-ID": {"<" + id + ">"}, "Content-Disposition": {"inline"}, "Content-Transfer-Encoding": {"base64"}})
	if err != nil {
		return err
	}
	// RFC 2045 limits encoded lines to 76 characters.
	encoded := base64.StdEncoding.EncodeToString(data)
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		if _, err = fmt.Fprint(part, encoded[:n], "\r\n"); err != nil {
			return err
		}
		encoded = encoded[n:]
	}
	return nil
}

// The HTML and its CID images form a single alternative. A client without
// HTML support can read the complete first part, including the original URL.
func (m *mailer) message(to string, c mailContent) ([]byte, error) {
	if !validEmail(to) || !validEmail(m.from) || c.Title == "" || strings.ContainsAny(c.Subject, "\r\n") {
		return nil, errors.New("invalid mail headers")
	}
	_, domain, _ := strings.Cut(m.from, "@")
	id := randomHex(16) + "@" + domain
	var html, raw bytes.Buffer
	view := struct {
		mailContent
		Host, CID string
	}{c, m.consoleHost, id}
	if err := mailTemplate.Execute(&html, view); err != nil {
		return nil, err
	}
	alt := multipart.NewWriter(&raw)
	fmt.Fprintf(&raw, "Message-ID: <%s>\r\nFrom: WeRemote <%s>\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n", id, m.from, to, time.Now().Format(time.RFC1123Z), mime.QEncoding.Encode("UTF-8", c.Subject), alt.Boundary())
	if err := textPart(alt, "text/plain", []byte(c.plain())); err != nil {
		return nil, err
	}
	var images bytes.Buffer
	related := multipart.NewWriter(&images)
	if err := textPart(related, "text/html", html.Bytes()); err != nil {
		return nil, err
	}
	if err := inlinePNG(related, "logo", "logo-"+id); err != nil {
		return nil, err
	}
	if err := inlinePNG(related, c.Art, "art-"+id); err != nil {
		return nil, err
	}
	if c.Expiry != "" {
		if err := inlinePNG(related, "clock", "clock-"+id); err != nil {
			return nil, err
		}
	}
	if c.Safety != "" {
		icon := "secure"
		if c.Art == "danger" {
			icon = "caution"
		}
		if err := inlinePNG(related, icon, "tip-"+id); err != nil {
			return nil, err
		}
	}
	if err := related.Close(); err != nil {
		return nil, err
	}
	p, err := alt.CreatePart(textproto.MIMEHeader{"Content-Type": {mime.FormatMediaType("multipart/related", map[string]string{"boundary": related.Boundary(), "type": "text/html"})}})
	if err != nil {
		return nil, err
	}
	if _, err = images.WriteTo(p); err != nil {
		return nil, err
	}
	if err = alt.Close(); err != nil {
		return nil, err
	}
	return raw.Bytes(), nil
}
