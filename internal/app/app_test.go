package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/pipeline"
)

type fakeRec struct {
	mu      sync.Mutex
	silent  time.Duration
	stopped int
	used    []string
}

func (f *fakeRec) Stop() (audio.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped++
	return audio.Result{Duration: time.Minute}, nil
}
func (f *fakeRec) Levels() map[audio.Track]audio.TrackLevel {
	return map[audio.Track]audio.TrackLevel{audio.TrackMe: {DBFS: -20, Active: true}}
}
func (f *fakeRec) SilentFor() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.silent
}
func (f *fakeRec) Use(_ audio.Track, name string) error {
	if name == "broken" {
		return errors.New("no such device")
	}
	f.used = append(f.used, name)
	return nil
}

// fakeStages writes notes, and blocks in Process until released.
type fakeStages struct {
	cfg     config.Config
	release chan struct{}
	err     error
	seen    *[]config.Config
}

func (f fakeStages) Process(ctx context.Context, s *pipeline.Session) (pipeline.Result, error) {
	select {
	case <-f.release:
	case <-ctx.Done():
		return pipeline.Result{}, ctx.Err()
	}
	if f.err != nil {
		return pipeline.Result{}, f.err
	}
	_, err := f.Extract(ctx, s)
	return pipeline.Result{Actions: 2}, err
}
func (f fakeStages) Transcribe(_ context.Context, s *pipeline.Session) (string, error) {
	return "", os.WriteFile(s.Path("transcript.txt"), []byte("t"), 0o644)
}
func (f fakeStages) Extract(_ context.Context, s *pipeline.Session) (string, error) {
	*f.seen = append(*f.seen, f.cfg)
	return "", os.WriteFile(s.Path("notes.md"), []byte("- [ ] a"), 0o644)
}
func (f fakeStages) Write(*pipeline.Session) (string, error) { return "", nil }

type fakeNotifier struct {
	mu           sync.Mutex
	done, failed int
}

func (n *fakeNotifier) Done(string, string)                        { n.mu.Lock(); n.done++; n.mu.Unlock() }
func (n *fakeNotifier) Failed(string)                              { n.mu.Lock(); n.failed++; n.mu.Unlock() }
func (n *fakeNotifier) Ask(string, string, string, string, func()) {}

type rig struct {
	*Controller
	rec     *fakeRec
	note    *fakeNotifier
	release chan struct{}
	seen    []config.Config
	saved   []config.Config
}

func newRig(t *testing.T, stageErr error) *rig {
	t.Helper()
	dir := t.TempDir()
	// Keep reloadIfEdited away from the real config.toml of whoever runs this.
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)

	r := &rig{rec: &fakeRec{}, note: &fakeNotifier{}, release: make(chan struct{})}
	cfg := config.Default()
	cfg.Language = "en"
	c, err := New(Options{
		Config: cfg, Version: "dev", Notifier: r.note,
		Root: filepath.Join(dir, "sessions"), Store: filepath.Join(dir, "i.db"),
		Record: func(_ config.Config, root string, now time.Time) (Recorder, *pipeline.Session, error) {
			s, err := pipeline.NewSession(root, now)
			if err != nil {
				return nil, nil, err
			}
			return r.rec, s, s.Save()
		},
		Stages: func(p pipeline.Pipeline) Stages {
			return fakeStages{cfg: p.Cfg, release: r.release, err: stageErr, seen: &r.seen}
		},
		SaveCfg: func(c config.Config) error { r.saved = append(r.saved, c); return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.Controller = c
	c.openStore()
	t.Cleanup(c.Close)
	return r
}

func (r *rig) waitIdle(t *testing.T) State {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if s := r.State(); s.Phase == Idle {
			return s
		}
	}
	t.Fatal("still busy after 5 s")
	return State{}
}

func TestRecordAndProcess(t *testing.T) {
	r := newRig(t, nil)
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	if err := r.Start(); !errors.Is(err, ErrBusy) {
		t.Errorf("second Start = %v, want busy", err)
	}
	id := r.State().Session
	if _, err := pipeline.OpenID(r.opt.Root, id); err != nil {
		t.Errorf("no session.json during the recording: %v", err)
	}
	if err := r.Delete(id); !errors.Is(err, ErrBusy) {
		t.Errorf("deleting the running recording = %v, want busy", err)
	}
	if err := r.Stop(); err != nil {
		t.Fatal(err)
	}
	if got := r.State().Phase; got != Processing {
		t.Errorf("phase = %s", got)
	}
	if err := r.Rename(id, "x"); !errors.Is(err, ErrBusy) {
		t.Errorf("renaming during processing = %v, want busy", err)
	}
	close(r.release)
	if s := r.waitIdle(t); s.Failed {
		t.Errorf("failed: %s", s.Status)
	}

	if err := r.Rename(id, "  Point \n hebdo "); err != nil {
		t.Fatal(err)
	}
	list, err := r.Sessions("")
	if err != nil || len(list) != 1 || list[0].Title != "Point hebdo" || list[0].Duration != time.Minute {
		t.Fatalf("list = %+v, %v", list, err)
	}

	if err := r.Reprocess(id, Redo{Model: "opus", Effort: "max", Style: "normal"}); err != nil {
		t.Fatal(err)
	}
	r.waitIdle(t)
	last := r.seen[len(r.seen)-1].Claude
	if last.Model != "opus" || last.Effort != "max" {
		t.Errorf("ran with %+v", last)
	}
	if r.Config().Claude.Model == "opus" {
		t.Error("a one-off model became the configured one")
	}
	if err := r.Reprocess(id, Redo{Model: "--x", Style: "normal"}); err == nil {
		t.Error("accepted a model that is a flag")
	}

	if err := r.Delete(id); err != nil {
		t.Fatal(err)
	}
	if list, _ := r.Sessions(""); len(list) != 0 {
		t.Errorf("%d sessions after deleting", len(list))
	}
	if err := r.Delete("../sessions"); err == nil {
		t.Error("accepted a path as an id")
	}
}

func TestFailureIsReported(t *testing.T) {
	r := newRig(t, errors.New("whisper exploded"))
	close(r.release)
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	_ = r.Stop()
	if s := r.waitIdle(t); !s.Failed || s.Status != "whisper exploded" {
		t.Errorf("state = %+v", s)
	}
	if r.note.failed != 1 {
		t.Errorf("%d failure notifications", r.note.failed)
	}
	// And godio is usable again.
	if err := r.Start(); err != nil {
		t.Error(err)
	}
}

func TestCloseKeepsTheRecording(t *testing.T) {
	r := newRig(t, nil)
	if err := r.Start(); err != nil {
		t.Fatal(err)
	}
	id := r.State().Session
	r.Close()
	s, err := pipeline.OpenID(r.opt.Root, id)
	if err != nil || s.Meta.Duration != time.Minute || r.rec.stopped != 1 {
		t.Errorf("after quitting: %+v, %v, stopped %d times", s, err, r.rec.stopped)
	}
	if err := r.Start(); !errors.Is(err, ErrBusy) {
		t.Errorf("Start after Close = %v", err)
	}
}

func TestCloseAbandonsProcessing(t *testing.T) {
	r := newRig(t, nil)
	_ = r.Start()
	_ = r.Stop()
	done := make(chan struct{})
	go func() { r.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waits for a processing run it should cancel")
	}
	if r.note.failed != 0 {
		t.Error("quitting was reported as a failure")
	}
}

func TestSilenceStops(t *testing.T) {
	r := newRig(t, nil)
	close(r.release)
	cfg := r.Config()
	cfg.Audio.AutoStop.Duration = 10 * time.Minute
	cfg.Audio.AutoStopWarning.Duration = time.Minute
	if err := r.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	_ = r.Start()
	r.rec.silent = 9*time.Minute + 30*time.Second
	r.refresh()
	r.refresh()
	if r.note.done != 1 {
		t.Errorf("warned %d times, want once", r.note.done)
	}
	r.rec.mu.Lock()
	r.rec.silent = 11 * time.Minute
	r.rec.mu.Unlock()
	r.refresh()
	r.waitIdle(t)
	if r.rec.stopped != 1 {
		t.Error("silence did not stop the recording")
	}
}

func TestDeviceChangeDuringRecording(t *testing.T) {
	r := newRig(t, nil)
	_ = r.Start()
	cfg := r.Config()
	cfg.Audio.MicDevice = "Headset"
	if err := r.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if len(r.rec.used) != 1 || r.rec.used[0] != "Headset" {
		t.Errorf("switched to %v", r.rec.used)
	}
	cfg.Audio.MicDevice = "broken"
	if err := r.SaveConfig(cfg); err == nil {
		t.Error("a device that cannot be opened was accepted")
	}
	if len(r.saved) != 1 || r.Config().Audio.MicDevice != "Headset" {
		t.Error("the refused device was kept")
	}
}

func TestCleanup(t *testing.T) {
	r := newRig(t, nil)
	old, err := pipeline.NewSession(r.opt.Root, time.Now().AddDate(0, 0, -30))
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Save()
	for _, f := range []string{"me.wav", "notes.md"} {
		_ = os.WriteFile(old.Path(f), make([]byte, 100), 0o644)
	}
	cfg := r.Config()
	if res, err := r.Cleanup(cfg, false); err != nil || !res.Empty() {
		t.Fatalf("the default policy removed something: %+v, %v", res, err)
	}
	cfg.Sessions.KeepAudioDays = 7
	if res, err := r.Cleanup(cfg, true); err != nil || len(res.Audio) != 1 || !exists(old.Path("me.wav")) {
		t.Fatalf("preview: %+v, %v", res, err)
	}
	_ = r.Start()
	if _, err := r.Cleanup(cfg, false); !errors.Is(err, ErrBusy) {
		t.Errorf("cleanup during a recording = %v", err)
	}
	_ = r.Stop()
	close(r.release)
	r.waitIdle(t)
	if res, err := r.Cleanup(cfg, false); err != nil || len(res.Audio) != 1 || exists(old.Path("me.wav")) {
		t.Errorf("cleanup: %+v, %v", res, err)
	}
}
