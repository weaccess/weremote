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

func TestMapAnswer(t *testing.T) {
	const pre = "v=0\r\na=fingerprint:sha-256 AA:BB\r\n"
	const candidate = " 1 udp 100 127.0.0.1 "
	before := pre + "m=video 42000 UDP/TLS/RTP/SAVPF 99\r\na=candidate:1" + candidate + "42000 typ host\r\n"
	after := pre + "m=video 56000 UDP/TLS/RTP/SAVPF 99\r\na=candidate:1" + candidate + "56000 typ host\r\n"
	if result, err := MapAnswer(before, 56000); err != nil || result != after {
		t.Fatalf("unexpected rewrite: %q, %v", result, err)
	}
	for _, bad := range []string{pre, before + "a=candidate:2" + candidate + "40001 typ host\r\n", before + "a=candidate:2 1 udp 123 192.0.2.1 42000 typ host\r\n"} {
		if _, err := MapAnswer(bad, 56000); err == nil {
			t.Error("accepted unexpected candidate")
		}
	}
}
