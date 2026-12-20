package tray

import (
	"context"
	"slices"
	"testing"
	"time"
)

func TestHeal(t *testing.T) {
	var waits []time.Duration
	clock := func(d time.Duration) <-chan time.Time {
		waits = append(waits, d)
		c := make(chan time.Time, 1)
		c <- time.Time{}
		return c
	}
	n := 0
	heal(context.Background(), afterStart, clock, func() { n++ })
	if n != 6 {
		t.Errorf("fixed %d times", n)
	}
	if want := []time.Duration{2, 3, 5, 20, 30, 60}; !slices.EqualFunc(waits, want, func(a, b time.Duration) bool { return a == b*time.Second }) {
		t.Errorf("waits = %v", waits)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	heal(ctx, afterStart, func(time.Duration) <-chan time.Time { return nil }, func() { t.Error("fixed after quitting") })
}
