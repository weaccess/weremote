package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"
)

// WeRemote treats mailboxes as case insensitive. Do not merge aliases across
// providers (dots and plus tags are significant). Accept bare ASCII addresses.
func validEmail(s string) bool {
	if len(s) > 254 || strings.ContainsAny(s, " \t\r\n<>\"()[]\\") {
		return false
	}
	for _, r := range s {
		if r > 126 || r < 33 {
			return false
		}
	}
	local, domain, ok := strings.Cut(s, "@")
	if !ok || len(local) > 64 || !strings.Contains(domain, ".") {
		return false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return false
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

type mailer struct {
	host, addr, from, user, password, mode, consoleHost string
	opsEnglish                                          bool
}

func configuredMailer() (*mailer, error) {
	m := &mailer{addr: os.Getenv("DIRECTORY_SMTP_ADDR"), from: strings.ToLower(os.Getenv("DIRECTORY_SMTP_FROM")), user: os.Getenv("DIRECTORY_SMTP_USER"), password: os.Getenv("DIRECTORY_SMTP_PASSWORD"), mode: os.Getenv("DIRECTORY_SMTP_TLS")}
	if m.addr == "" && m.user == "" && m.password == "" {
		return nil, nil
	}
	host, port, err := net.SplitHostPort(m.addr)
	if m.mode == "" {
		m.mode = "starttls"
	}
	if err != nil || host == "" || port == "" || !validEmail(m.from) || (m.user == "") != (m.password == "") || (m.mode != "starttls" && m.mode != "implicit") {
		return nil, errors.New("invalid DIRECTORY_SMTP_* settings")
	}
	m.host = host
	return m, nil
}

// Do not log raw SMTP replies. Relays can echo addresses, credentials or message content.
func smtpReason(err error) string {
	var reply *textproto.Error
	var certificate *tls.CertificateVerificationError
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.As(err, &reply):
		return fmt.Sprintf("smtp_%d", reply.Code)
	case errors.As(err, &certificate):
		return "tls_certificate"
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &network):
		if network.Timeout() {
			return "timeout"
		}
		return "network"
	}
	return "protocol"
}

func (m *mailer) deliver(to string, content mailContent) (failure error) {
	defer func() {
		if failure != nil {
			serviceCounters.smtp.Add(1)
		}
	}()
	msg, err := m.message(to, content)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(9 * time.Second)
	conn, err := net.DialTimeout("tcp", m.addr, 4*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = conn.SetDeadline(deadline); err != nil {
		return err
	}
	config := &tls.Config{ServerName: m.host, MinVersion: tls.VersionTLS12}
	if m.mode == "implicit" {
		conn = tls.Client(conn, config)
	}
	c, err := smtp.NewClient(conn, m.host)
	if err != nil {
		return err
	}
	defer c.Close()
	if m.mode == "starttls" {
		if err = c.StartTLS(config); err != nil {
			return err
		}
	}
	if m.user != "" {
		if err = c.Auth(smtp.PlainAuth("", m.user, m.password, m.host)); err != nil {
			return err
		}
	}
	if err = c.Mail(m.from); err != nil {
		return err
	}
	if err = c.Rcpt(to); err != nil {
		return err
	}
	data, err := c.Data()
	if err != nil {
		return err
	}
	if _, err = data.Write(msg); err != nil {
		return err
	}
	if err = data.Close(); err != nil {
		return err
	}
	_ = c.Quit()
	return nil
}
