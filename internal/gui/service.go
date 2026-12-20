// Package gui is what the window can ask godio to do.
//
// Its methods are called from the page through Wails' generated bindings, so
// their names and types are the page's API. Nothing here depends on Wails.
package gui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/clementherve/godio/internal/app"
	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/autostart"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/pipeline"
	"github.com/clementherve/godio/internal/proc"
	"github.com/clementherve/godio/internal/store"
	"github.com/clementherve/godio/internal/winui"
)

// Events sent to the page. Each only says that something changed, except
// EventState which carries a State.
const (
	EventState    = "godio:state"
	EventSessions = "godio:sessions"
	EventConfig   = "godio:config"
	EventShow     = "godio:show" // carries the view to open
)

// Service is bound to the page.
type Service struct {
	c *app.Controller
	// view is what the window opens on.
	view string
}

// New returns the service over a controller.
func New(c *app.Controller) *Service { return &Service{c: c, view: "recordings"} }

// OpenOn sets the view a window created from now on shows first.
//
//wails:ignore
func (s *Service) OpenOn(view string) { s.view = view }

// Boot is what the page needs before it can draw anything.
type Boot struct {
	Lang     string
	UI       lang.UIStrings
	Settings lang.SettingsStrings
	Styles   []Choice
	Models   []string
	Efforts  []string
	Version  string
	View     string
	State    State
}

// Choice is an option of a list.
type Choice struct{ Value, Label string }

// Boot returns the interface's texts and the current state.
func (s *Service) Boot() Boot {
	t := lang.T()
	return Boot{
		Lang: string(lang.Current()), UI: t.UI, Settings: t.Settings,
		Styles: []Choice{
			{assets.StyleBullets, t.Tray.StyleBullets},
			{assets.StyleNormal, t.Tray.StyleNormal},
			{assets.StyleDetailed, t.Tray.StyleDetailed},
			{assets.StyleELI5, t.Tray.StyleELI5},
		},
		Models: config.Models, Efforts: config.Efforts,
		Version: s.c.Version(), View: s.view, State: StateOf(s.c.State()),
	}
}

// State is app.State for the page.
type State struct {
	Phase   string
	Status  string
	Failed  bool
	Session string
	Started int64 // Unix milliseconds, 0 when not recording
	Percent int
	Me      Level
	Them    Level
	Update  string
	Restart bool
}

// Level is how loud a side is, from 0 to 1.
type Level struct {
	Value  float64
	Active bool
}

// StateOf converts a state.
//
//wails:ignore
func StateOf(st app.State) State {
	level := func(l audio.TrackLevel) Level {
		if st.Phase != app.Recording {
			return Level{}
		}
		return Level{Value: min(max((l.DBFS+60)/60, 0), 1), Active: l.Active}
	}
	out := State{
		Phase: string(st.Phase), Status: st.Status, Failed: st.Failed, Session: st.Session,
		Percent: st.Percent, Me: level(st.Me), Them: level(st.Them),
		Update: st.Update, Restart: st.Restart,
	}
	if st.Phase == app.Recording {
		out.Started = st.Started.UnixMilli()
	}
	return out
}

// Session is a row of the list.
type Session struct {
	ID       string
	Started  int64 // Unix milliseconds
	Seconds  float64
	Title    string
	State    string
	Actions  int
	Bytes    int64
	HasAudio bool
	Mic      string
	Output   string
	InNote   bool
}

func sessionOf(x store.Session) Session {
	return Session{
		ID: x.ID, Started: x.Started.UnixMilli(), Seconds: x.Duration.Seconds(),
		Title: x.Title, State: x.State, Actions: x.Actions, Bytes: x.Bytes,
		HasAudio: x.HasAudio, Mic: x.Mic, Output: x.Output, InNote: x.NotePath != "",
	}
}

// Sessions lists the recordings matching query.
func (s *Service) Sessions(query string) ([]Session, error) {
	list, err := s.c.Sessions(query)
	if err != nil {
		return nil, err
	}
	out := make([]Session, len(list))
	for i, x := range list {
		out[i] = sessionOf(x)
	}
	return out, nil
}

// Content is what a recording holds.
type Content struct {
	Notes      string
	Transcript string
	Runs       []Run
}

// Run is one line of a recording's history.
type Run struct {
	Stage   string
	Started int64
	Seconds float64
	Model   string
	Effort  string
	Style   string
	Error   string
}

// Content reads a recording's notes, transcript and history.
func (s *Service) Content(id string) (Content, error) {
	sess, err := s.c.Session(id)
	if err != nil {
		return Content{}, err
	}
	read := func(name string) string {
		b, _ := os.ReadFile(sess.Path(name)) // missing until the stage has run
		return string(b)
	}
	out := Content{Notes: read("notes.md"), Transcript: read("transcript.txt"), Runs: []Run{}}
	runs, err := s.c.Runs(id)
	if err != nil {
		return out, nil // the history alone is missing
	}
	for _, r := range runs {
		x := Run{
			Stage: r.Stage, Started: r.Started.UnixMilli(), Seconds: r.Elapsed.Seconds(),
			Model: r.Model, Effort: r.Effort, Style: r.Style,
		}
		if r.Err != nil {
			x.Error = r.Err.Error()
		}
		out.Runs = append(out.Runs, x)
	}
	return out, nil
}

// Wave is how loud each side is along a recording, from 0 to 1. A side whose
// audio is gone is empty.
type Wave struct{ Me, Them []float64 }

// Wave returns n values per side.
func (s *Service) Wave(id string, n int) (Wave, error) {
	sess, err := s.c.Session(id)
	if err != nil {
		return Wave{}, err
	}
	n = min(max(n, 1), 2000)
	side := func(t audio.Track) []float64 {
		p, err := audio.Peaks(part(sess, t), sess.Meta.Duration, n)
		if err != nil {
			return []float64{}
		}
		return p
	}
	return Wave{Me: side(audio.TrackMe), Them: side(audio.TrackThem)}, nil
}

func part(s *pipeline.Session, t audio.Track) audio.Part {
	return audio.Part{Path: s.WAV(t), Offset: s.Offset(t)}
}

// Start begins a recording.
func (s *Service) Start() error { return s.c.Start() }

// Stop ends it and processes it.
func (s *Service) Stop() error { return s.c.Stop() }

// Rename gives a recording a title.
func (s *Service) Rename(id, title string) error { return s.c.Rename(id, title) }

// Delete removes a recording for good.
func (s *Service) Delete(id string) error { return s.c.Delete(id) }

// Reprocess writes the notes again, transcribing first if asked to.
func (s *Service) Reprocess(id string, transcribe bool, model, effort, style string) error {
	return s.c.Reprocess(id, app.Redo{Transcribe: transcribe, Model: model, Effort: effort, Style: style})
}

// AddToNote appends the notes to the daily note.
func (s *Service) AddToNote(id string) error { return s.c.AddToNote(id) }

// OpenNote opens the daily note of a recording.
func (s *Service) OpenNote(id string) error {
	sess, err := s.c.Session(id)
	if err != nil {
		return err
	}
	path := sess.Meta.NotePath
	if path == "" {
		cfg := s.c.Config()
		path = cfg.DailyNotePath(sess.Meta.Started)
	}
	return Open(path)
}

// OpenFolder shows a recording's files.
func (s *Service) OpenFolder(id string) error {
	sess, err := s.c.Session(id)
	if err != nil {
		return err
	}
	return Open(sess.Dir)
}

// OpenConfig opens config.toml.
func (s *Service) OpenConfig() error {
	path, err := config.Path()
	if err != nil {
		return err
	}
	return Open(path)
}

// Settings is what the settings view edits.
type Settings struct {
	Values    map[string]string
	Devices   app.Devices
	Autostart autostart.Status
}

// Settings reads the configuration.
func (s *Service) Settings() Settings {
	out := Settings{Values: config.Values(s.c.Config())}
	// Neither is worth withholding the rest of the settings for.
	out.Devices, _ = app.ListDevices()
	out.Autostart, _ = autostart.Get()
	if out.Devices.Mics == nil {
		out.Devices.Mics = []string{}
	}
	if out.Devices.Outputs == nil {
		out.Devices.Outputs = []string{}
	}
	return out
}

// SaveSettings applies a form, or explains what is wrong with it.
func (s *Service) SaveSettings(values map[string]string) error { return s.c.SaveSettings(values) }

// SetAutostart decides whether Windows starts godio.
func (s *Service) SetAutostart(on bool) (autostart.Status, error) {
	exe, err := os.Executable()
	if err != nil {
		return autostart.Status{}, err
	}
	if err := autostart.Set(exe, on); err != nil {
		return autostart.Status{}, err
	}
	return autostart.Get()
}

// PickVault asks for the Obsidian folder. It returns "" when cancelled.
func (s *Service) PickVault() (string, error) {
	path, err := winui.PickFolder(lang.T().Tray.PickVaultTitle)
	if errors.As(err, &winui.ErrCancelled{}) {
		return "", nil
	}
	return path, err
}

// Cleaned is what a cleanup removed, or would remove.
type Cleaned struct {
	Audio    int // recordings losing their audio
	Sessions int // recordings removed
	Kept     int // too old, but never processed
	Bytes    int64
}

// Cleanup applies the retention settings of a form, or previews them.
func (s *Service) Cleanup(values map[string]string, dry bool) (Cleaned, error) {
	cfg := s.c.Config()
	if err := config.Apply(&cfg, values); err != nil {
		return Cleaned{}, err
	}
	res, err := s.c.Cleanup(cfg, dry)
	return Cleaned{Audio: len(res.Audio), Sessions: len(res.Sessions), Kept: res.Kept, Bytes: res.Bytes}, err
}

// Setup installs whisper.cpp and the models.
func (s *Service) Setup() error { return s.c.Setup() }

// Update installs the latest release.
func (s *Service) Update() error { return s.c.Update() }

// Restart relaunches godio.
func (s *Service) Restart() error { return s.c.Restart() }

// Open shows a file or folder in the program the system uses for it.
//
//wails:ignore
func Open(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		// Not "cmd /c start": a path may hold characters cmd interprets.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", filepath.Clean(path))
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	proc.HideConsole(cmd)
	return cmd.Start()
}

// NoteToday returns today's daily note.
//
//wails:ignore
func NoteToday(cfg config.Config) string { return cfg.DailyNotePath(time.Now()) }

// tracks parses the audio URL's choice of sides.
func tracks(names []string) []audio.Track {
	if len(names) == 0 {
		return []audio.Track{audio.TrackMe, audio.TrackThem}
	}
	var out []audio.Track
	for _, t := range []audio.Track{audio.TrackMe, audio.TrackThem} {
		if slices.Contains(names, string(t)) {
			out = append(out, t)
		}
	}
	return out
}
