// Package agent owns the local test endpoint. There is deliberately no command
// execution protocol, desktop capture, persistent service or real machine enrollment.
package agent

import (
	"errors"

	"github.com/weaccess/weremote/integrations/tailremote"
)

type Lab struct {
	Dir   string
	probe *tailremote.Probe
}

// Answer accepts exactly one negotiation. The caller serializes access to a Lab.
func (a *Lab) Answer(offer string) (string, int, error) {
	if a.probe != nil {
		return "", 0, errors.New("already negotiated")
	}
	p, answer, port, err := tailremote.Start(a.Dir, offer)
	if err != nil {
		return "", 0, err
	}
	a.probe = p
	return answer, port, nil
}
func (a *Lab) Done() <-chan struct{} { return a.probe.Done() }
func (a *Lab) Close() {
	if a.probe != nil {
		a.probe.Close()
	}
}
