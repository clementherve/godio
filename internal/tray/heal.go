package tray

import (
	"context"
	"time"
)

// Moments after godio starts, or the machine wakes up, when the icon is put
// back. Explorer can drop or blank an icon added while it is still settling
// and gives no sign of it, so the only remedy is to send the icon again. Doing
// so when all is well changes nothing on screen.
var (
	afterStart  = []time.Duration{2, 5, 10, 30, 60, 120}
	afterResume = []time.Duration{2, 10, 30}
)

// heal calls fix at each of the given moments, in seconds from now.
func heal(ctx context.Context, at []time.Duration, after func(time.Duration) <-chan time.Time, fix func()) {
	var now time.Duration
	for _, t := range at {
		select {
		case <-ctx.Done():
			return
		case <-after((t - now) * time.Second):
		}
		now = t
		fix()
	}
}
