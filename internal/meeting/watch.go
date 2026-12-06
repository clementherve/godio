package meeting

import "time"

// Event is what one microphone sample means for the tray.
type Event int

const (
	// None: nothing to act on.
	None Event = iota
	// Started: another application has held the microphone for the start
	// delay while godio was idle — a meeting has probably begun.
	Started
	// Ended: the application that held the microphone during the recording
	// has released it for the end delay — the meeting has probably finished.
	Ended
)

// Settings is the part of the configuration the watcher reads on every tick,
// so a reload takes effect without restarting it.
type Settings struct {
	Start      bool
	StartDelay time.Duration
	End        bool
	EndDelay   time.Duration
}

// Sample is one observation of the microphone and of the tray.
type Sample struct {
	Now time.Time
	// InUse reports whether an application other than godio is capturing.
	InUse bool
	// Recording reports whether godio is recording.
	Recording bool
	// Busy reports whether godio is recording or processing a recording.
	Busy bool
}

// Watcher turns one microphone sample per tick into meeting starts and ends.
//
// The two halves mirror each other. A start needs the microphone held
// continuously for StartDelay while godio is idle; an end needs it released
// continuously for EndDelay while godio is recording. Each half latches once
// it has fired, and unlatches only when the microphone changes state again, so
// dismissing a prompt does not bring it straight back on the next tick.
//
// The zero value is ready to use.
type Watcher struct {
	startSince   time.Time
	startLatched bool

	endSince   time.Time
	endLatched bool
	// heard records that another application held the microphone at some
	// point during the current recording. Without it, a recording started by
	// hand with no call running would be "ended" as soon as EndDelay passed.
	heard bool
}

// Step feeds one sample and reports what, if anything, it means.
func (w *Watcher) Step(s Settings, x Sample) Event {
	if e := w.stepStart(s, x); e != None {
		return e
	}
	return w.stepEnd(s, x)
}

// Reset forgets everything, for when the microphone cannot be read: a gap in
// the samples must not be mistaken for the microphone being held or released.
func (w *Watcher) Reset() { *w = Watcher{} }

func (w *Watcher) stepStart(s Settings, x Sample) Event {
	if !s.Start || !x.InUse {
		w.startSince, w.startLatched = time.Time{}, false
		return None
	}
	if w.startLatched {
		return None
	}
	if x.Busy {
		// A recording or a processing run already owns the tray. Do not prompt
		// when it ends: the microphone is still held, so the meeting the user
		// stopped is probably the same one.
		w.startLatched = true
		return None
	}
	if w.startSince.IsZero() {
		w.startSince = x.Now
	}
	if x.Now.Sub(w.startSince) >= s.StartDelay {
		w.startLatched = true
		return Started
	}
	return None
}

func (w *Watcher) stepEnd(s Settings, x Sample) Event {
	if !s.End || !x.Recording {
		w.endSince, w.endLatched, w.heard = time.Time{}, false, false
		return None
	}
	if x.InUse {
		w.heard = true
		w.endSince, w.endLatched = time.Time{}, false
		return None
	}
	if !w.heard || w.endLatched {
		return None
	}
	if w.endSince.IsZero() {
		w.endSince = x.Now
	}
	if x.Now.Sub(w.endSince) >= s.EndDelay {
		w.endLatched = true
		return Ended
	}
	return None
}
