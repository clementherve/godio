package pipeline

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/clementherve/godio/internal/audio"
)

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{
		"2026-12-01_101500": true, "": false, "..": false, "2026-12-01": false,
		"../2026-12-01_101500": false, "2026-12-01_101500/..": false, `2026-12-01_101500\..`: false,
		"2026-13-01_101500": false,
	} {
		if got := ValidID(id); got != want {
			t.Errorf("ValidID(%q) = %v", id, got)
		}
	}
}

func TestRecover(t *testing.T) {
	root := t.TempDir()
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local)
	s, err := NewSession(root, start)
	if err != nil {
		t.Fatal(err)
	}
	s.Meta.MicDevice = "Headset"
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	w, err := audio.CreateWAV(s.WAV(audio.TrackMe))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, 3*32000)); err != nil { // three seconds
		t.Fatal(err)
	}
	// Closed, then un-finalised, to look like a process that died.
	w.Close()

	// Still being written to: another godio is recording, hands off.
	if did, err := Recover(s.Dir, time.Now()); did || err != nil {
		t.Fatalf("touched a live recording: %v, %v", did, err)
	}
	did, err := Recover(s.Dir, time.Now().Add(time.Hour))
	if !did || err != nil {
		t.Fatalf("Recover = %v, %v", did, err)
	}
	got, err := OpenSession(s.Dir)
	if err != nil || got.Meta.Duration != 3*time.Second || got.Meta.MicDevice != "Headset" {
		t.Errorf("recovered %+v, %v", got, err)
	}
	if did, _ := Recover(s.Dir, time.Now().Add(time.Hour)); did {
		t.Error("recovered twice")
	}

	// A folder from before session.json was written at the start.
	os.Remove(filepath.Join(s.Dir, "session.json"))
	if did, err := Recover(s.Dir, time.Now().Add(time.Hour)); !did || err != nil {
		t.Fatalf("without session.json: %v, %v", did, err)
	}
	if got, err := OpenSession(s.Dir); err != nil || !got.Meta.Started.Equal(start) {
		t.Errorf("recovered %+v, %v", got, err)
	}
}
