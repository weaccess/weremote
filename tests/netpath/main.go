// Fixed TCP-only test path between two isolated Compose networks. It has
// no credentials and never parses or logs TLS traffic. No host ports.
package main

import (
	"log"
	"net"
	"os"
	"time"
)

func offline() bool {
	_, err := os.Stat("/simulation/offline")
	return !os.IsNotExist(err)
}

func serve(client net.Conn) {
	defer client.Close()
	if offline() {
		return
	}
	server, err := net.DialTimeout("tcp4", "weremote:8443", 3*time.Second)
	if err != nil {
		return
	}
	defer server.Close()
	done := make(chan string, 2)
	transfer := func(source, dest net.Conn, name string) {
		defer func() { done <- name }()
		buffer := make([]byte, 32768)
		for {
			n, err := source.Read(buffer)
			if n > 0 && !offline() {
				if _, writeErr := dest.Write(buffer[:n]); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	go transfer(client, server, "agent")
	go transfer(server, client, "hub")
	first := <-done
	if !offline() {
		return
	}
	// A FIN from the first peer must not help the second one detect
	// the outage. Wait for two independent disconnects or fail the test.
	log.Print(first + " disconnected independently")
	select {
	case second := <-done:
		log.Print(second + " disconnected independently")
	case <-time.After(16 * time.Second):
		log.Print("disconnect timeout")
	}
}

func main() {
	ln, err := net.Listen("tcp4", ":443")
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go serve(c)
	}
}
