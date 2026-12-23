package main

import (
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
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
	host, addr, from, user, password, mode string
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

// SMTP is never allowed to downgrade to an unencrypted connection. Neither
// the link nor the SMTP error (which may contain private data) is logged.
func (m *mailer) send(to, tenant, purpose, link string, english bool) error {
	subject := "WeRemote · Confirmez votre adresse"
	action := "Création de l’organisation " + tenant
	if purpose == "invite" {
		action = "Invitation à administrer l’organisation " + tenant
	}
	if purpose == "migrate" || purpose == "bootstrap" {
		action = "Rattachement de votre adresse à l’organisation " + tenant
	}
	body := action + "\r\n\r\nOuvrez ce lien à usage unique dans les 30 minutes pour continuer.\r\n\r\n" + link + "\r\n\r\nSi vous ne connaissez pas cette organisation ou si vous n’avez rien demandé, ignorez ce message."
	if english {
		subject = "WeRemote · Confirm your email"
		action = "Create the organization " + tenant
		if purpose == "invite" {
			action = "Invitation to administer the organization " + tenant
		}
		if purpose == "migrate" || purpose == "bootstrap" {
			action = "Link your email to the organization " + tenant
		}
		body = action + "\r\n\r\nOpen this single-use link within 30 minutes to continue.\r\n\r\n" + link + "\r\n\r\nIf you do not recognize this organization or were not expecting this email, ignore this message."
	}
	if purpose == "reset" {
		subject = "WeRemote · Réinitialiser votre mot de passe"
		body = "Ouvrez ce lien personnel à usage unique dans les 15 minutes pour choisir un nouveau mot de passe. La double authentification reste active.\r\n\r\n" + link + "\r\n\r\nSi vous n’avez pas demandé ce changement, ignorez ce message et ne communiquez ce lien à personne."
		if english {
			subject = "WeRemote · Reset your password"
			body = "Use this private, one-time link within 15 minutes to set a new password. Two-factor authentication stays active.\r\n\r\n" + link + "\r\n\r\nIf you did not request this change, ignore this message. Never share this link."
		}
	}
	if purpose == "closure" {
		subject = "WeRemote · Confirmation de suppression définitive"
		body = "Code de suppression de l’organisation " + tenant + " et de tous ses comptes et appareils enregistrés : " + link + ". Il expire dans 5 minutes. Ne le communiquez à personne. Si vous n’avez pas demandé cette suppression, changez votre mot de passe immédiatement."
		if english {
			subject = "WeRemote · Confirm permanent deletion"
			body = "The code to permanently delete the organization " + tenant + ", all its accounts and device registrations is " + link + ". It expires in 5 minutes. Never share it. If you did not request deletion, change your password immediately."
		}
	}
	if purpose == "factor" {
		subject = "WeRemote · Code de connexion"
		body = "Votre code de connexion WeRemote est " + link + ". Il est valable 5 minutes, pour une seule tentative. Ne le communiquez à personne."
		if english {
			subject = "WeRemote · Sign-in code"
			body = "Your WeRemote sign-in code is " + link + ". It expires in 5 minutes and can be used once. Never share this code."
		}
	}
	return m.deliver(to, subject, body)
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

func (m *mailer) deliver(to, subject, body string) (failure error) {
	defer func() {
		if failure != nil {
			serviceCounters.smtp.Add(1)
		}
	}()
	if !validEmail(to) {
		return errors.New("invalid recipient")
	}
	var msg strings.Builder
	_, domain, _ := strings.Cut(m.from, "@")
	fmt.Fprintf(&msg, "Message-ID: <%s@%s>\r\n", randomHex(16), domain)
	fmt.Fprintf(&msg, "From: WeRemote <%s>\r\nTo: %s\r\nDate: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", m.from, to, time.Now().Format(time.RFC1123Z), mime.QEncoding.Encode("UTF-8", subject))
	enc := quotedprintable.NewWriter(&msg)
	if _, err := enc.Write([]byte(body)); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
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
	if _, err = data.Write([]byte(msg.String())); err != nil {
		return err
	}
	if err = data.Close(); err != nil {
		return err
	}
	_ = c.Quit()
	return nil
}
