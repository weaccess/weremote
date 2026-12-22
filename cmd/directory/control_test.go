package main

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

func TestControlNotification(t *testing.T) {
	var slot controlSlot
	slot.notifyReady() // No listeners. A past event must not release future requests.
	a, b := slot.nextReady(), slot.nextReady()
	select {
	case <-a:
		t.Fatal("stale notification")
	default:
	}
	slot.notifyReady()
	for _, ready := range []<-chan struct{}{a, b} {
		select {
		case <-ready:
		case <-time.After(time.Second):
			t.Fatal("listener missed readiness")
		}
	}
	select {
	case <-slot.nextReady():
		t.Fatal("notification reused")
	default:
	}
}

func TestViewerStopsWaitingOnDisconnect(t *testing.T) {
	d := directory{pilot: &controlSlot{}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	r.Header.Set("X-WeRemote-Wait", "1")
	done := make(chan struct{})
	go func() { d.view(httptest.NewRecorder(), r, "alpha"); close(done) }()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("viewer ignored cancellation")
	}
}
