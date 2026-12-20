package main

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"
)

const linkPath = "/run/weremote/url"
const httpListen = "0.0.0.0:8080"

type publishedPorts struct {
	httpHost string
	turnPort uint16
}

// Require both forwarded ports in the explicit container mode. Environment
// variables alone must never change the bind addresses of a native launch.
func composePorts() (publishedPorts, error) {
	web, turn := os.Getenv("WEREMOTE_HTTP_PORT"), os.Getenv("WEREMOTE_TURN_PORT")
	valid := func(s string, n int) bool {
		return n >= 1024 && n <= 65535 && strconv.Itoa(n) == s
	}
	httpPort, webErr := strconv.Atoi(web)
	turnPort, turnErr := strconv.Atoi(turn)
	if webErr != nil || turnErr != nil || !valid(web, httpPort) || !valid(turn, turnPort) {
		return publishedPorts{}, fmt.Errorf("port publié incorrect, valeur attendue entre 1024 et 65535")
	}
	if httpPort == turnPort {
		return publishedPorts{}, fmt.Errorf("les ports HTTP et TURN doivent être distincts")
	}
	return publishedPorts{httpHost: "127.0.0.1:" + web, turnPort: uint16(turnPort)}, nil
}

func checkHealth(host string) error {
	if _, err := os.Stat(linkPath); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
	if err != nil {
		return err
	}
	req.Host = host
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("console HTTP %d", res.StatusCode)
	}
	return nil
}
