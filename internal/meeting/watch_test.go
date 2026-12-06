package meeting

import (
	"testing"
	"time"
)

var both = Settings{Start: true, StartDelay: 3 * time.Second, End: true, EndDelay: 10 * time.Second}

// run feeds one sample per second and returns the second at which each event
// fired.
func run(t *testing.T, s Settings, samples []Sample) map[Event][]int {
	t.Helper()
	var w Watcher
	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	got := map[Event][]int{}
	for i, x := range samples {
		x.Now = t0.Add(time.Duration(i) * time.Second)
		if e := w.Step(s, x); e != None {
			got[e] = append(got[e], i)
		}
	}
	return got
}

func repeat(x Sample, n int) []Sample {
	out := make([]Sample, n)
	for i := range out {
		out[i] = x
	}
	return out
}

func concat(parts ...[]Sample) []Sample {
	var out []Sample
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var (
	idle      = Sample{}
	callIdle  = Sample{InUse: true}
	callRec   = Sample{InUse: true, Recording: true, Busy: true}
	quietRec  = Sample{Recording: true, Busy: true}
	callProc  = Sample{InUse: true, Busy: true}
	quietProc = Sample{Busy: true}
)

func TestStartAfterDelay(t *testing.T) {
	got := run(t, both, concat(repeat(idle, 2), repeat(callIdle, 10)))
	if want := []int{5}; !equal(got[Started], want) {
		t.Errorf("Started at %v, want %v", got[Started], want)
	}
}

func TestStartIgnoresShortUse(t *testing.T) {
	got := run(t, both, concat(repeat(callIdle, 2), repeat(idle, 1), repeat(callIdle, 2), repeat(idle, 1)))
	if len(got[Started]) != 0 {
		t.Errorf("Started at %v for uses shorter than the delay", got[Started])
	}
}

func TestStartPromptsOncePerUse(t *testing.T) {
	got := run(t, both, concat(repeat(callIdle, 20), repeat(idle, 1), repeat(callIdle, 5)))
	if want := []int{3, 24}; !equal(got[Started], want) {
		t.Errorf("Started at %v, want %v", got[Started], want)
	}
}

func TestStartNotAfterBusy(t *testing.T) {
	// The user stopped the recording mid-call: the same call must not prompt
	// again once processing is over.
	got := run(t, both, concat(repeat(callRec, 5), repeat(callProc, 5), repeat(callIdle, 10)))
	if len(got[Started]) != 0 {
		t.Errorf("Started at %v after a recording of the same call", got[Started])
	}
}

func TestEndAfterDelay(t *testing.T) {
	got := run(t, both, concat(repeat(callRec, 5), repeat(quietRec, 15)))
	if want := []int{15}; !equal(got[Ended], want) {
		t.Errorf("Ended at %v, want %v", got[Ended], want)
	}
}

func TestEndIgnoresShortRelease(t *testing.T) {
	// A call dropping and reconnecting is the same meeting.
	got := run(t, both, concat(repeat(callRec, 5), repeat(quietRec, 4), repeat(callRec, 5), repeat(quietRec, 9)))
	if len(got[Ended]) != 0 {
		t.Errorf("Ended at %v for releases shorter than the delay", got[Ended])
	}
}

func TestEndPromptsOncePerRelease(t *testing.T) {
	got := run(t, both, concat(repeat(callRec, 2), repeat(quietRec, 30), repeat(callRec, 2), repeat(quietRec, 12)))
	if want := []int{12, 44}; !equal(got[Ended], want) {
		t.Errorf("Ended at %v, want %v", got[Ended], want)
	}
}

func TestEndNeedsACall(t *testing.T) {
	// A recording started by hand with nothing else on the microphone — a
	// meeting in a room, say — has nothing to end.
	got := run(t, both, repeat(quietRec, 60))
	if len(got[Ended]) != 0 {
		t.Errorf("Ended at %v for a recording no call was part of", got[Ended])
	}
}

func TestEndForgetsPreviousRecording(t *testing.T) {
	got := run(t, both, concat(repeat(callRec, 3), repeat(quietProc, 3), repeat(quietRec, 30)))
	if len(got[Ended]) != 0 {
		t.Errorf("Ended at %v from a call heard in an earlier recording", got[Ended])
	}
}

func TestDisabled(t *testing.T) {
	got := run(t, Settings{StartDelay: time.Second, EndDelay: time.Second},
		concat(repeat(callIdle, 10), repeat(callRec, 10), repeat(quietRec, 10)))
	if len(got) != 0 {
		t.Errorf("events %v with detection off", got)
	}
}

func TestHalvesAreIndependent(t *testing.T) {
	endOnly := both
	endOnly.Start = false
	got := run(t, endOnly, concat(repeat(callIdle, 10), repeat(callRec, 5), repeat(quietRec, 15)))
	if len(got[Started]) != 0 {
		t.Errorf("Started at %v with start detection off", got[Started])
	}
	if want := []int{25}; !equal(got[Ended], want) {
		t.Errorf("Ended at %v, want %v", got[Ended], want)
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
