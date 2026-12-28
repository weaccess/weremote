package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"

	"github.com/coder/websocket"
	"github.com/weaccess/weremote/gateway"
)

// These are the only text messages allowed after a phone opts into a call.
// One encrypted SDP per direction, no arbitrary signalling channel or trickle
// candidates. Ending audio revokes both allocations without ending the picture.
const maxVoiceSignal = 24000

type voiceExchange struct {
	offered, answered, closed bool
	close                     func()
}

func voiceStart(ctx context.Context, ws *websocket.Conn, ice gateway.ICE) bool {
	data, _ := json.Marshal(struct {
		State string      `json:"state"`
		ICE   gateway.ICE `json:"ice"`
	}{"voice", ice})
	return androidWrite(ctx, ws, websocket.MessageText, data)
}

func (v *voiceExchange) accept(m androidMessage) bool {
	if len(m.data) > maxVoiceSignal || m.kind != websocket.MessageText {
		return false
	}
	prefix := "voice.offer."
	if m.phone {
		prefix = "voice.answer."
	}
	body, ok := bytes.CutPrefix(m.data, []byte(prefix))
	if !ok || v.closed || v.answered || m.phone != v.offered || len(body) < 24 {
		return false
	}
	if _, err := base64.StdEncoding.Strict().DecodeString(string(body)); err != nil {
		return false
	}
	v.offered, v.answered = true, m.phone
	return true
}

func (v *voiceExchange) signal(ctx context.Context, m androidMessage, dst *websocket.Conn) bool {
	if v.closed {
		return true
	} // possible crossed offer and local hang-up
	if string(m.data) == "voice.off" {
		v.closed = true
		v.close()
	} else if !v.accept(m) {
		return false
	}
	return androidWrite(ctx, dst, m.kind, m.data)
}
