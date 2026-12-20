// Package store keeps an index of the recorded sessions in SQLite.
//
// The session folders remain the only source of truth: everything in the
// sessions table can be rebuilt from them, and Sync does so. The index is what
// lets the window list, search and sort hundreds of meetings without opening
// every file, and it holds the one thing the folders do not: which model ran
// when, for how long, and how it ended.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"

	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/pipeline"
)

// States of a session, from how far the pipeline got.
const (
	StateRecording   = "recording"   // no duration yet: in progress
	StateRecorded    = "recorded"    // audio only
	StateTranscribed = "transcribed" // transcript.txt exists
	StateDone        = "done"        // notes.md exists
)

// migrations brings a database from version i to i+1.
var migrations = []string{`
CREATE TABLE sessions (
	id          TEXT PRIMARY KEY,
	started     INTEGER NOT NULL,
	duration_ms INTEGER NOT NULL,
	title       TEXT NOT NULL,
	mic         TEXT NOT NULL,
	output      TEXT NOT NULL,
	state       TEXT NOT NULL,
	actions     INTEGER NOT NULL,
	note_path   TEXT NOT NULL,
	bytes       INTEGER NOT NULL,
	has_audio   INTEGER NOT NULL,
	search      TEXT NOT NULL
);
CREATE INDEX sessions_started ON sessions(started DESC);
CREATE TABLE runs (
	id          INTEGER PRIMARY KEY,
	session     TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
	stage       TEXT NOT NULL,
	started     INTEGER NOT NULL,
	elapsed_ms  INTEGER NOT NULL,
	model       TEXT NOT NULL,
	effort      TEXT NOT NULL,
	style       TEXT NOT NULL,
	error       TEXT NOT NULL
);
CREATE INDEX runs_session ON runs(session, started);
`}

// Session is one row of the list.
type Session struct {
	ID       string
	Started  time.Time
	Duration time.Duration
	// Title is what the user called it, empty when they did not.
	Title       string
	Mic, Output string
	State       string
	Actions     int
	NotePath    string
	Bytes       int64
	HasAudio    bool
}

// Store is the open index.
type Store struct{ db *sql.DB }

// Path returns the location of the database, beside the sessions folder.
func Path() (string, error) {
	root, err := config.SessionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(root), "godio.db"), nil
}

// Open opens the index at path, creating or migrating it. A file SQLite cannot
// read is set aside and replaced, since all it costs is the run history.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	s, err := open(path)
	if err == nil || !damaged(err) {
		return s, err
	}
	if err := os.Rename(path, path+".damaged"); err != nil {
		return nil, err
	}
	// These belong to the file just moved; left behind, SQLite would replay
	// them into the new one.
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")
	return open(path)
}

// damaged tells an unreadable file from one that is merely locked or denied,
// which must never be thrown away.
func damaged(err error) bool {
	const corrupt, notADB = 11, 26
	var e *sqlite.Error
	return errors.As(err, &e) && (e.Code()&0xff == corrupt || e.Code()&0xff == notADB)
}

func open(path string) (_ *Store, err error) {
	// The command line and the tray may both have the index open: WAL lets one
	// read while the other writes, and the timeout covers two writers.
	db, err := sql.Open("sqlite", path+
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if err != nil {
			db.Close()
		}
	}()

	var check string
	if err := db.QueryRow("PRAGMA quick_check(1)").Scan(&check); err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var v int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(migrations) {
		return fmt.Errorf("the index was written by a newer godio (version %d)", v)
	}
	for ; v < len(migrations); v++ {
		if _, err := tx.Exec(migrations[v]); err != nil {
			return fmt.Errorf("migrating the index to version %d: %w", v+1, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)); err != nil {
		return err
	}
	return tx.Commit()
}

// Close closes the index.
func (s *Store) Close() error { return s.db.Close() }

// execer is a *sql.DB or a *sql.Tx.
type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// Sync makes the index match the folders under root: new ones are added,
// changed ones refreshed, deleted ones forgotten.
func (s *Store) Sync(root string) error {
	ents, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	// Read every folder before writing, to hold the lock briefly.
	var rows []row
	seen := map[string]bool{}
	for _, e := range ents {
		if !e.IsDir() || !pipeline.ValidID(e.Name()) {
			continue
		}
		sess, err := pipeline.OpenID(root, e.Name())
		if err != nil {
			continue // no usable session.json: nothing to show
		}
		seen[e.Name()] = true
		rows = append(rows, read(sess))
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	known, err := ids(tx)
	if err != nil {
		return err
	}
	for _, id := range known {
		if !seen[id] {
			if _, err := tx.Exec("DELETE FROM sessions WHERE id = ?", id); err != nil {
				return err
			}
		}
	}
	for _, r := range rows {
		if err := put(tx, r); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func ids(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query("SELECT id FROM sessions")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Put indexes one session from its folder.
func (s *Store) Put(sess *pipeline.Session) error { return put(s.db, read(sess)) }

type row struct {
	Session
	search string
}

// read gathers what the index holds about a session.
func read(sess *pipeline.Session) row {
	m := sess.Meta
	r := row{Session: Session{
		ID: sess.ID(), Started: m.Started, Duration: m.Duration, Title: m.Title,
		Mic: m.MicDevice, Output: m.OutputDevice, NotePath: m.NotePath,
		State: StateRecorded,
	}}
	if m.Duration == 0 {
		r.State = StateRecording
	}
	transcript, terr := os.ReadFile(sess.Path("transcript.txt"))
	if terr == nil {
		r.State = StateTranscribed
	}
	notes, nerr := os.ReadFile(sess.Path("notes.md"))
	if nerr == nil {
		r.State = StateDone
		r.Actions = pipeline.CountActions(string(notes))
	}
	if ents, err := os.ReadDir(sess.Dir); err == nil {
		for _, e := range ents {
			if fi, err := e.Info(); err == nil && !e.IsDir() {
				r.Bytes += fi.Size()
			}
		}
	}
	for _, t := range []audio.Track{audio.TrackMe, audio.TrackThem} {
		if _, err := os.Stat(sess.WAV(t)); err == nil {
			r.HasAudio = true
		}
	}
	r.search = strings.ToLower(strings.Join([]string{
		sess.Title(), r.ID, string(notes), string(transcript)}, "\n"))
	return r
}

func put(db execer, r row) error {
	_, err := db.Exec(`
INSERT INTO sessions (id, started, duration_ms, title, mic, output, state, actions, note_path, bytes, has_audio, search)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	started = excluded.started, duration_ms = excluded.duration_ms, title = excluded.title,
	mic = excluded.mic, output = excluded.output, state = excluded.state,
	actions = excluded.actions, note_path = excluded.note_path, bytes = excluded.bytes,
	has_audio = excluded.has_audio, search = excluded.search`,
		r.ID, r.Started.UnixMilli(), r.Duration.Milliseconds(), r.Title, r.Mic, r.Output,
		r.State, r.Actions, r.NotePath, r.Bytes, r.HasAudio, r.search)
	return err
}

// Delete forgets a session.
func (s *Store) Delete(id string) error {
	_, err := s.db.Exec("DELETE FROM sessions WHERE id = ?", id)
	return err
}

// List returns the sessions matching every word of query, most recent first.
// The words are looked for in the title, the notes and the transcript.
func (s *Store) List(query string) ([]Session, error) {
	q := `SELECT id, started, duration_ms, title, mic, output, state, actions, note_path, bytes, has_audio FROM sessions`
	var args []any
	for i, word := range strings.Fields(strings.ToLower(query)) {
		if i == 0 {
			q += " WHERE "
		} else {
			q += " AND "
		}
		// instr, not LIKE: a search for "100%" means those characters.
		q += "instr(search, ?) > 0"
		args = append(args, word)
	}
	rows, err := s.db.Query(q+" ORDER BY started DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var x Session
		var started, ms int64
		if err := rows.Scan(&x.ID, &started, &ms, &x.Title, &x.Mic, &x.Output, &x.State,
			&x.Actions, &x.NotePath, &x.Bytes, &x.HasAudio); err != nil {
			return nil, err
		}
		x.Started, x.Duration = time.UnixMilli(started), time.Duration(ms)*time.Millisecond
		out = append(out, x)
	}
	return out, rows.Err()
}

// AddRun records a pipeline stage and refreshes its session.
func (s *Store) AddRun(sess *pipeline.Session, r pipeline.Run) error {
	if err := s.Put(sess); err != nil {
		return err
	}
	msg := ""
	if r.Err != nil {
		msg = r.Err.Error()
	}
	_, err := s.db.Exec(`INSERT INTO runs (session, stage, started, elapsed_ms, model, effort, style, error)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID(), r.Stage, r.Started.UnixMilli(), r.Elapsed.Milliseconds(), r.Model, r.Effort, r.Style, msg)
	return err
}

// Runs returns what was run on a session, most recent first.
func (s *Store) Runs(id string) ([]pipeline.Run, error) {
	rows, err := s.db.Query(`SELECT stage, started, elapsed_ms, model, effort, style, error
FROM runs WHERE session = ? ORDER BY started DESC, id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []pipeline.Run
	for rows.Next() {
		var r pipeline.Run
		var started, ms int64
		var msg string
		if err := rows.Scan(&r.Stage, &started, &ms, &r.Model, &r.Effort, &r.Style, &msg); err != nil {
			return nil, err
		}
		r.Started, r.Elapsed = time.UnixMilli(started), time.Duration(ms)*time.Millisecond
		if msg != "" {
			r.Err = errors.New(msg)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
