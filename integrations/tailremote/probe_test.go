package tailremote

import "testing"

func TestHostContract(t *testing.T) {
	const good = "a=candidate:1 1 udp 100 127.0.0.1 40000 typ host generation 0\r\n"
	if port, err := hostPort(good); err != nil || port != 40000 {
		t.Fatal("expected a local UDP endpoint")
	}
	for _, answer := range []string{"", "a=candidate:1 1 udp 100 127.0.0.2 443 typ host", good + "a=candidate:2 1 udp 100 127.0.0.1 40001 typ host"} {
		if _, err := hostPort(answer); err == nil {
			t.Error("accepted unexpected answer")
		}
	}
	const offer = "v=0\r\nm=video 9\r\nm=application 9\r\n"
	if !ValidOffer(offer) || ValidOffer(offer+good) || ValidOffer(offer+"\x00") {
		t.Fatal("bad offer validation")
	}
}
