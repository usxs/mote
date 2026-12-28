package notifications

import (
	"context"
	"testing"
	"time"
)

func TestServiceStopCancelsAndDropsDeliveries(t *testing.T) {
	s := New(Deps{})
	started := make(chan struct{})
	done := make(chan struct{})
	s.async(func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		close(done)
	})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("delivery did not start")
	}
	s.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not cancel in-flight delivery")
	}

	called := make(chan struct{}, 1)
	s.async(func(context.Context) { called <- struct{}{} })
	select {
	case <-called:
		t.Fatal("delivery ran after Stop")
	case <-time.After(50 * time.Millisecond):
	}

	s.Start()
	s.async(func(context.Context) { called <- struct{}{} })
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("delivery did not run after Start")
	}
	s.Stop()
}
