// Package pipeline orchestrates the stages between a recording and a note.
package pipeline

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/clementherve/godio/internal/audio"
)

// Meta is the session.json written beside a recording.
//
// It exists so every later stage can run from disk alone. Re-running extraction
// with a tweaked prompt must never require re-recording a meeting, and the
// per-track offsets are not recoverable from the WAV files themselves.
type Meta struct {
	Started      time.Time                `json:"started"`
	Duration     time.Duration            `json:"duration"`
	Title        string                   `json:"title"`
	MicDevice    string                   `json:"mic_device"`
	OutputDevice string                   `json:"output_device"`
	Offsets      map[string]time.Duration `json:"offsets"`
	// NotePath is the daily note the notes were appended to, empty until then.
	NotePath string `json:"note_path,omitempty"`
}

// Session is one recording's folder on disk.
type Session struct {
	Dir  string
	Meta Meta
}

// NewSession creates a timestamped session folder under root.
func NewSession(root string, started time.Time) (*Session, error) {
	dir := filepath.Join(root, started.Format("2006-01-02_150405"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating session folder: %w", err)
	}
	return &Session{Dir: dir, Meta: Meta{Started: started, Offsets: map[string]time.Duration{}}}, nil
}

// ValidID reports whether id is a session folder name. Ids reach godio from its
// window, and become part of a path: anything that is not exactly a timestamp
// is refused, which rules out separators and "..".
func ValidID(id string) bool {
	t, ok := startedAt(id)
	return ok && t.Format("2006-01-02_150405") == id
}

// OpenID loads the session called id under root.
func OpenID(root, id string) (*Session, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("invalid session id %q", id)
	}
	return OpenSession(filepath.Join(root, id))
}

// ID returns the session's folder name, which identifies it.
func (s *Session) ID() string { return filepath.Base(s.Dir) }

// liveWindow is how recently a track must have been written to for its
// recording to be considered still running, in this process or another.
const liveWindow = 2 * time.Minute

// Recover makes a recording cut short by a crash or a shutdown usable again:
// it rewrites the WAV headers, which are only finalised on a clean stop, and
// works out the missing metadata. It reports whether there was anything to do.
func Recover(dir string, now time.Time) (bool, error) {
	started, ok := startedAt(filepath.Base(dir))
	if !ok {
		return false, nil
	}
	s, err := OpenSession(dir)
	if err == nil && s.Meta.Duration > 0 {
		return false, nil
	}
	if err != nil {
		s = &Session{Dir: dir, Meta: Meta{Started: started, Offsets: map[string]time.Duration{}}}
	}

	var longest time.Duration
	for _, t := range []audio.Track{audio.TrackMe, audio.TrackThem} {
		fi, err := os.Stat(s.WAV(t))
		if err != nil {
			continue
		}
		if now.Sub(fi.ModTime()) < liveWindow {
			return false, nil
		}
		if err := audio.Repair(s.WAV(t)); err != nil {
			return false, fmt.Errorf("repairing %s: %w", s.WAV(t), err)
		}
		longest = max(longest, audio.DurationOf(fi.Size()))
	}
	if longest == 0 {
		return false, nil
	}
	s.Meta.Duration = longest
	return true, s.Save()
}

// OpenSession loads an existing session folder.
func OpenSession(dir string) (*Session, error) {
	s := &Session{Dir: dir}
	raw, err := os.ReadFile(filepath.Join(dir, "session.json"))
	if err != nil {
		return nil, fmt.Errorf("reading session metadata: %w", err)
	}
	if err := json.Unmarshal(raw, &s.Meta); err != nil {
		return nil, fmt.Errorf("parsing session metadata: %w", err)
	}
	if s.Meta.Offsets == nil {
		s.Meta.Offsets = map[string]time.Duration{}
	}
	return s, nil
}

// Latest returns the most recent session folder under root.
func Latest(root string) (*Session, error) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("listing sessions: %w", err)
	}
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no sessions in %s", root)
	}
	sort.Strings(names) // folder names are timestamps, so lexical == chronological
	return OpenSession(filepath.Join(root, names[len(names)-1]))
}

// Save writes session.json.
func (s *Session) Save() error {
	raw, err := json.MarshalIndent(s.Meta, "", "  ")
	if err != nil {
		return err
	}
	// Through a temporary file: this is rewritten while a session is being
	// listed, and a truncated session.json would lose the track offsets.
	tmp := filepath.Join(s.Dir, "session.json.tmp")
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Dir, "session.json"))
}

// Path returns a file inside the session folder.
func (s *Session) Path(name string) string { return filepath.Join(s.Dir, name) }

// WAV returns the path of a track's recording.
func (s *Session) WAV(t audio.Track) string { return s.Path(string(t) + ".wav") }

// Offset returns a track's start offset.
func (s *Session) Offset(t audio.Track) time.Duration { return s.Meta.Offsets[string(t)] }

// RecordResult folds a finished recording into the session metadata.
func (s *Session) RecordResult(res audio.Result) {
	s.Meta.Duration = res.Duration
	if s.Meta.Offsets == nil {
		s.Meta.Offsets = map[string]time.Duration{}
	}
	for t, tr := range res.Tracks {
		s.Meta.Offsets[string(t)] = tr.Offset
	}
}
