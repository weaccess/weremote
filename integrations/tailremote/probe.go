// Package tailremote isolates the lab's native TailRTC subprocess and SDP contract.
package tailremote

import (
	"bufio"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Probe struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (p *Probe) Close() {
	// Terminate only our own synthetic endpoint. Wait for the process to be reaped.
	p.cmd.Process.Kill()
	<-p.done
}
func (p *Probe) Done() <-chan struct{} { return p.done }

func ValidOffer(s string) bool {
	// TailRTC responds to inbound ICE checks. Do not let the browser supply target addresses.
	return len(s) > 0 && len(s) < 65536 && strings.HasPrefix(s, "v=0\r\n") &&
		!strings.ContainsRune(s, 0) && !strings.Contains(strings.ToLower(s), "candidate:") &&
		strings.Contains(s, "\nm=video ") && strings.Contains(s, "\nm=application ")
}

func hostPort(s string) (int, error) {
	var port int
	invalid := errors.New("unexpected TailRTC candidate")
	for _, line := range strings.Split(s, "\n") {
		if !strings.HasPrefix(line, "a=candidate:") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 8 || f[1] != "1" || f[2] != "udp" || f[4] != "127.0.0.1" || f[6] != "typ" || f[7] != "host" {
			return 0, invalid
		}
		n, err := strconv.Atoi(f[5])
		if err != nil || n < 1024 || n > 65535 || (port != 0 && port != n) {
			return 0, invalid
		}
		port = n
	}
	if port == 0 {
		return 0, invalid
	}
	return port, nil
}

func Start(dir, offer string) (*Probe, string, int, error) {
	if !ValidOffer(offer) {
		return nil, "", 0, errors.New("invalid lab offer")
	}
	cmd := exec.Command(filepath.Join(dir, "probe"))
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	cmd.Stdin = strings.NewReader(offer)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", 0, err
	}
	if err = cmd.Start(); err != nil {
		return nil, "", 0, err
	}
	p := &Probe{cmd, make(chan struct{})}
	timer := time.AfterFunc(4*time.Second, func() { cmd.Process.Kill() })
	defer timer.Stop()
	rd := bufio.NewReader(stdout)
	line, err := rd.ReadString('\n')
	n, convErr := strconv.Atoi(strings.TrimSpace(line))
	var answer string
	if err == nil && convErr == nil && n > 0 && n < 65536 {
		buf := make([]byte, n)
		if _, err = io.ReadFull(rd, buf); err == nil {
			answer = string(buf)
		}
	}
	go func() { cmd.Wait(); close(p.done) }()
	port, err := hostPort(answer)
	if err != nil {
		p.Close()
		return nil, "", 0, err
	}
	return p, answer, port, nil
}
