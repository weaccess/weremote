// Test-only SMTP sink for the isolated directory Compose project.
// It accepts messages over authenticated STARTTLS and has no forwarding code.
package main

import (
	"crypto/tls"
	"net"
	"net/textproto"
	"os"
	"strings"
	"time"
)

func main() {
	cert, err := tls.LoadX509KeyPair("/data/server.crt", "/data/server.key")
	if err != nil {
		panic(err)
	}
	ln, err := net.Listen("tcp", ":2525")
	if err != nil {
		panic(err)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go handle(c, cert)
	}
}
func handle(c net.Conn, cert tls.Certificate) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(10 * time.Second))
	p := textproto.NewConn(c)
	p.PrintfLine("220 smtp")
	secure, auth := false, false
	for {
		line, err := p.ReadLine()
		if err != nil {
			return
		}
		switch {
		case strings.HasPrefix(line, "EHLO"):
			if secure {
				p.PrintfLine("250-smtp\r\n250 AUTH PLAIN")
			} else {
				p.PrintfLine("250-smtp\r\n250 STARTTLS")
			}
		case line == "STARTTLS" && !secure:
			p.PrintfLine("220 Ready")
			p = textproto.NewConn(tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}))
			secure = true
		case secure && strings.HasPrefix(line, "AUTH PLAIN "):
			auth = true
			p.PrintfLine("235 OK")
		case auth && strings.HasPrefix(line, "MAIL FROM:<weremote@weaccess.fr>"), auth && strings.HasPrefix(line, "RCPT TO:"):
			p.PrintfLine("250 OK")
		case auth && line == "DATA":
			p.PrintfLine("354 send message")
			data, err := p.ReadDotBytes()
			if err != nil {
				return
			}
			if _, err := os.Stat("/data/reject-mail"); err == nil {
				p.PrintfLine("451 Temporary delivery failure")
				return
			}
			f, err := os.CreateTemp("/mail", "msg-")
			if err != nil {
				panic(err)
			}
			f.Write(data)
			f.Close()
			p.PrintfLine("250 OK")
		case line == "QUIT":
			p.PrintfLine("221 Bye")
			return
		default:
			p.PrintfLine("550 Rejected")
			return
		}
	}
}
