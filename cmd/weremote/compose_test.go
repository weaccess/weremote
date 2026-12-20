package main

import "testing"

func TestComposePorts(t *testing.T) {
	t.Setenv("WEREMOTE_HTTP_PORT", "18080")
	t.Setenv("WEREMOTE_TURN_PORT", "13478")
	ports, err := composePorts()
	if err != nil || ports.httpHost != "127.0.0.1:18080" || ports.turnPort != 13478 {
		t.Fatalf("unexpected public endpoints: %+v (%v)", ports, err)
	}
	for _, pair := range [][2]string{{"", "3478"}, {"8787", ""}, {"8080", "8080"}, {"80", "3478"}, {"8080", "65536"}, {"08787", "3478"}, {"8787", "0.0.0.0:3478"}} {
		t.Setenv("WEREMOTE_HTTP_PORT", pair[0])
		t.Setenv("WEREMOTE_TURN_PORT", pair[1])
		if _, err := composePorts(); err == nil {
			t.Errorf("accepted invalid ports %q", pair)
		}
	}
}
