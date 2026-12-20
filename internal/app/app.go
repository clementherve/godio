// Package app is godio without its interface: it records, processes, watches
// for meetings, cleans up and updates, and publishes what it is doing.
//
// The tray icon and the window only display its State and call its methods, so
// neither can get the other, or a recording, into an inconsistent state. It
// knows nothing of Wails, which keeps it testable and lets the command line
// share its recording code.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/meeting"
	"github.com/clementherve/godio/internal/notify"
	"github.com/clementherve/godio/internal/pipeline"
	"github.com/clementherve/godio/internal/store"
)

// Phase is what godio is busy with.
type Phase string

const (
	Idle       Phase = "idle"
	Recording  Phase = "recording"
	Processing Phase = "processing" // working on a recording
	Installing Phase = "installing" // downloading the models or an update
)

// State is everything an interface needs to show what godio is doing.
type State struct {
	Phase Phase
	// Status is a sentence for the user, in their language.
	Status string
	// Failed says that Status reports an error.
	Failed bool
	// Session is the id being recorded or processed.
	Session string
	// Started is when the recording began.
	Started time.Time
	// Percent is the progress of the current stage, or -1 when unknown.
	Percent int
	Me      audio.TrackLevel
	Them    audio.TrackLevel
	// Update is the version waiting to be installed, if any.
	Update string
	// Restart says that an update is installed and takes a restart to run.
	Restart bool
}

// Notifier shows desktop notifications.
type Notifier interface {
	Done(title, body string)
	Failed(body string)
	Ask(title, body, accept, decline string, onAccept func())
}

// Options configures a Controller.
type Options struct {
	Config  config.Config
	Version string
	// OnState, OnSessions and OnConfig are called, one at a time and never
	// from inside a Controller method, when something changed. May be nil.
	OnState    func(State)
	OnSessions func()
	OnConfig   func(config.Config)
	// OnRestart is asked to quit this process and start the one on disk.
	OnRestart func()

	// The rest has working defaults; tests replace them.
	Notifier Notifier
	Root     string // sessions folder
	Store    string // index file
	Record   func(config.Config, string, time.Time) (Recorder, *pipeline.Session, error)
	Stages   func(pipeline.Pipeline) Stages
	SaveCfg  func(config.Config) error
}

// Stages is what the controller runs on a session: a pipeline.Pipeline.
type Stages interface {
	Process(context.Context, *pipeline.Session) (pipeline.Result, error)
	Transcribe(context.Context, *pipeline.Session) (string, error)
	Extract(context.Context, *pipeline.Session) (string, error)
	Write(*pipeline.Session) (string, error)
}

// ErrBusy is returned when the action has to wait for a recording or a
// processing run to end.
var ErrBusy = errors.New("busy")

// busyError is ErrBusy in the user's language.
type busyError struct{}

func (busyError) Error() string   { return lang.T().Tray.Busy }
func (busyError) Is(t error) bool { return t == ErrBusy }

// Controller is godio at work.
type Controller struct {
	opt    Options
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup // what Close waits for

	mu    sync.Mutex
	cfg   config.Config
	state State
	rec   Recorder
	sess  *pipeline.Session
	// starting covers the moment devices are being opened, so a double click
	// cannot open them twice.
	starting bool
	cleaning bool
	// autoWarned keeps the silence warning to one notification per silence.
	autoWarned bool
	closed     bool
	cfgTime    time.Time // of the config.toml in use

	dbMu sync.Mutex
	db   *store.Store // nil when the index could not be opened

	dirtyState, dirtySessions, dirtyConfig bool
	wake                                   chan struct{}
}

// New prepares a Controller. Nothing runs until Run.
func New(opt Options) (*Controller, error) {
	if opt.Root == "" {
		root, err := config.SessionsDir()
		if err != nil {
			return nil, err
		}
		opt.Root = root
	}
	if opt.Store == "" {
		opt.Store = filepath.Join(filepath.Dir(opt.Root), "godio.db")
	}
	if opt.Notifier == nil {
		opt.Notifier = notify.New()
	}
	if opt.Record == nil {
		opt.Record = Record
	}
	if opt.Stages == nil {
		opt.Stages = func(p pipeline.Pipeline) Stages { return p }
	}
	if opt.SaveCfg == nil {
		opt.SaveCfg = config.Config.Save
	}
	c := &Controller{
		opt:     opt,
		cfg:     opt.Config,
		cfgTime: configTime(),
		state:   State{Phase: Idle, Status: lang.T().Tray.Ready, Percent: -1},
		wake:    make(chan struct{}, 1),
	}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	return c, nil
}

// Run starts the background work and returns at once. Close ends it.
func (c *Controller) Run() {
	go c.publish()
	go c.tick()
	go c.watchMeetings()
	go c.checkUpdate()
	go func() {
		c.openStore()
		c.recover()
		c.cleanupLoop()
	}()
}

// Close stops and saves a running recording, abandons processing, and waits
// for both. An abandoned session keeps its audio and can be processed again.
func (c *Controller) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	rec, sess := c.rec, c.sess
	c.rec = nil
	c.mu.Unlock()

	if rec != nil {
		if err := save(rec, sess); err != nil {
			log.Printf("stopping the recording on exit: %v", err)
		}
	}
	c.cancel()
	c.wg.Wait()

	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	if c.db != nil {
		c.db.Close()
		c.db = nil
	}
}

// State returns what godio is doing now.
func (c *Controller) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Config returns the configuration in use.
func (c *Controller) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// Version returns the running build.
func (c *Controller) Version() string { return c.opt.Version }

// publish is the one goroutine that calls the On… hooks. Changes in quick
// succession are delivered once, with the latest state.
func (c *Controller) publish() {
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.wake:
		}
		c.mu.Lock()
		st, cfg := c.state, c.cfg
		state, sessions, conf := c.dirtyState, c.dirtySessions, c.dirtyConfig
		c.dirtyState, c.dirtySessions, c.dirtyConfig = false, false, false
		c.mu.Unlock()
		if conf && c.opt.OnConfig != nil {
			c.opt.OnConfig(cfg)
		}
		if state && c.opt.OnState != nil {
			c.opt.OnState(st)
		}
		if sessions && c.opt.OnSessions != nil {
			c.opt.OnSessions()
		}
	}
}

func (c *Controller) notifyLocked() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// update changes the state under the lock and publishes it.
func (c *Controller) update(fn func(*State)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(&c.state)
	c.dirtyState = true
	c.notifyLocked()
}

func (c *Controller) sessionsChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirtySessions = true
	c.notifyLocked()
}

// begin claims the controller for a phase, or returns ErrBusy. Everything that
// must not overlap goes through it; end releases it.
func (c *Controller) begin(p Phase, session, status string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.starting || c.state.Phase != Idle || (c.cleaning && p == Processing) {
		return busyError{}
	}
	c.state.Phase, c.state.Session, c.state.Status = p, session, status
	c.state.Failed, c.state.Percent = false, -1
	c.wg.Add(1)
	c.dirtyState = true
	c.notifyLocked()
	return nil
}

// end goes back to idle, leaving a sentence about how it went.
func (c *Controller) end(status string, err error) {
	c.update(func(s *State) {
		s.Phase, s.Session, s.Percent, s.Failed = Idle, "", -1, err != nil
		s.Status = status
		if err != nil {
			s.Status = err.Error()
		}
	})
	c.wg.Done()
}

// report shows a sentence without changing the phase.
func (c *Controller) report(status string, failed bool) {
	c.update(func(s *State) { s.Status, s.Failed = status, failed })
}

// Report shows an error from an action the user took elsewhere.
func (c *Controller) Report(err error) { c.report(err.Error(), true) }

func (c *Controller) progress(stage string, percent int) {
	c.update(func(s *State) { s.Status, s.Percent = stage, percent })
}

// Start begins a recording.
func (c *Controller) Start() error {
	c.mu.Lock()
	if c.closed || c.starting || c.state.Phase != Idle {
		c.mu.Unlock()
		return busyError{}
	}
	c.starting = true
	cfg := c.cfg
	c.mu.Unlock()

	rec, sess, err := c.opt.Record(cfg, c.opt.Root, time.Now())

	c.mu.Lock()
	c.starting = false
	if err != nil {
		c.mu.Unlock()
		c.report(err.Error(), true)
		return err
	}
	if c.closed {
		c.mu.Unlock()
		return save(rec, sess)
	}
	c.rec, c.sess, c.autoWarned = rec, sess, false
	c.state = State{
		Phase: Recording, Status: lang.T().Tray.Recording, Percent: -1,
		Session: sess.ID(), Started: sess.Meta.Started,
		Update: c.state.Update, Restart: c.state.Restart,
	}
	c.dirtyState = true
	c.notifyLocked()
	c.mu.Unlock()

	log.Printf("recording %s", sess.ID())
	c.index(sess)
	return nil
}

// Stop ends the recording and processes it in the background.
func (c *Controller) Stop() error {
	c.mu.Lock()
	if c.state.Phase != Recording || c.rec == nil {
		c.mu.Unlock()
		return nil
	}
	rec, sess := c.rec, c.sess
	c.rec = nil
	c.state.Phase, c.state.Status, c.state.Failed = Processing, lang.T().Tray.Processing, false
	c.state.Me, c.state.Them = audio.TrackLevel{}, audio.TrackLevel{}
	c.wg.Add(1)
	c.dirtyState = true
	c.notifyLocked()
	c.mu.Unlock()

	if err := save(rec, sess); err != nil {
		c.failed(err)
		return err
	}
	c.index(sess)

	go func() {
		res, err := c.opt.Stages(c.pipeline(c.Config())).Process(c.ctx, sess)
		c.index(sess)
		if err != nil {
			c.failed(err)
			return
		}
		summary := lang.T().Tray.NotesAdded
		if res.Actions > 0 {
			summary = fmt.Sprintf(lang.T().Tray.NotesAddedActionsFmt, res.Actions)
		}
		// Transcription takes long enough to walk away from.
		c.opt.Notifier.Done(lang.T().Tray.ProcessedTitle,
			fmt.Sprintf(lang.T().Tray.ProcessedBodyFmt, summary, res.Elapsed.Round(time.Second)))
		c.end(summary, nil)
		c.cleanup()
	}()
	return nil
}

// Toggle starts or stops, whichever applies.
func (c *Controller) Toggle() error {
	if c.State().Phase == Recording {
		return c.Stop()
	}
	return c.Start()
}

// save closes a recording and writes down what it was.
func save(rec Recorder, sess *pipeline.Session) error {
	res, err := rec.Stop()
	if err != nil {
		return fmt.Errorf(lang.T().Err.StopRecordingFmt, err)
	}
	sess.RecordResult(res)
	return sess.Save()
}

// failed ends the current phase on an error, and says so even to someone who
// is no longer looking at the screen. Quitting godio is not an error.
func (c *Controller) failed(err error) {
	if c.ctx.Err() == nil {
		log.Printf("failed: %v", err)
		c.opt.Notifier.Failed(truncate(err.Error(), 200))
	}
	c.end("", err)
}

func (c *Controller) pipeline(cfg config.Config) pipeline.Pipeline {
	return pipeline.Pipeline{
		Cfg:        cfg,
		Log:        func(s string) { c.report(s, false) },
		OnProgress: c.progress,
		OnRun: func(s *pipeline.Session, r pipeline.Run) {
			c.withStore(func(db *store.Store) error { return db.AddRun(s, r) })
			c.sessionsChanged()
		},
	}
}

// tick refreshes the levels, enforces the silence watchdog and notices edits
// to config.toml.
func (c *Controller) tick() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for n := 0; ; n++ {
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
		}
		c.refresh()
		if n%4 == 0 {
			c.reloadIfEdited()
		}
	}
}

func (c *Controller) refresh() {
	c.mu.Lock()
	rec := c.rec
	watchdog := audio.AutoStop{
		After:   c.cfg.Audio.AutoStop.Duration,
		Warning: c.cfg.Audio.AutoStopWarning.Duration,
	}
	c.mu.Unlock()
	if rec == nil {
		return
	}
	levels, silentFor := rec.Levels(), rec.SilentFor()

	status, stop, warn := lang.T().Tray.Recording, false, false
	c.mu.Lock()
	if c.rec != rec { // stopped meanwhile
		c.mu.Unlock()
		return
	}
	if watchdog.Enabled() {
		switch watchdog.State(silentFor) {
		case audio.AutoStopWarn:
			status = fmt.Sprintf(lang.T().Tray.SilenceCountdownFmt, watchdog.Remaining(silentFor))
			warn = !c.autoWarned
			c.autoWarned = true
		case audio.AutoStopFire:
			stop = true
		default:
			// Someone spoke: a later silence warns again.
			c.autoWarned = false
		}
	}
	c.state.Me, c.state.Them = levels[audio.TrackMe], levels[audio.TrackThem]
	c.state.Status, c.state.Failed = status, false
	c.dirtyState = true
	c.notifyLocked()
	c.mu.Unlock()

	switch {
	case stop:
		// Both outcomes are notifications, not dialogs: the reason the room
		// went quiet is usually that nobody is at the machine.
		c.opt.Notifier.Done(lang.T().Tray.AutoStopTitle,
			fmt.Sprintf(lang.T().Tray.AutoStopBodyFmt, watchdog.After))
		_ = c.Stop()
	case warn:
		c.opt.Notifier.Done(lang.T().Tray.SilenceTitle,
			fmt.Sprintf(lang.T().Tray.SilenceBodyFmt, watchdog.Remaining(silentFor)))
	}
}

// watchMeetings samples the microphone once a second and asks the user to
// start a recording when a meeting seems to begin, or to stop it when the
// meeting seems over. The decisions live in meeting.Watcher.
func (c *Controller) watchMeetings() {
	detector, err := meeting.New()
	if err != nil {
		log.Printf("meeting detection disabled: %v", err)
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	var w meeting.Watcher
	var loggedErr string
	for {
		var now time.Time
		select {
		case <-c.ctx.Done():
			return
		case now = <-ticker.C:
		}
		m := c.Config().Meetings
		if !m.Detect && !m.DetectEnd {
			w.Reset()
			loggedErr = ""
			continue
		}
		inUse, err := detector.InUse()
		if err != nil {
			if msg := err.Error(); msg != loggedErr {
				log.Printf("meeting detection: %v", err)
				loggedErr = msg
			}
			w.Reset()
			continue
		}
		loggedErr = ""

		phase := c.State().Phase
		switch w.Step(meeting.Settings{
			Start: m.Detect, StartDelay: m.Delay.Duration,
			End: m.DetectEnd, EndDelay: m.EndDelay.Duration,
		}, meeting.Sample{
			Now: now, InUse: inUse, Recording: phase == Recording, Busy: phase != Idle,
		}) {
		// Both are questions: detection is a guess, and neither recording
		// without being asked nor cutting a meeting short is worth a wrong one.
		case meeting.Started:
			log.Printf("meeting detected; asking to start recording")
			t := lang.T().Tray
			c.opt.Notifier.Ask(t.DetectedTitle, t.DetectedBody, t.DetectedStart, t.DetectedDismiss,
				func() { go c.Start() })
		case meeting.Ended:
			log.Printf("meeting end detected; asking to stop recording")
			t := lang.T().Tray
			c.opt.Notifier.Ask(t.EndedTitle, t.EndedBody, t.EndedStop, t.EndedContinue,
				func() { go c.Stop() })
		}
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// exists reports whether path is there.
func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
