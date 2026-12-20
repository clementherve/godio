package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/pipeline"
	"github.com/clementherve/godio/internal/store"
)

// openStore opens the index. Without it godio still records and processes;
// only the list is unavailable.
func (c *Controller) openStore() {
	db, err := store.Open(c.opt.Store)
	if err != nil {
		log.Printf("opening the index: %v", err)
		return
	}
	if err := db.Sync(c.opt.Root); err != nil {
		log.Printf("syncing the index: %v", err)
	}
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		db.Close()
		return
	}
	c.dbMu.Lock()
	c.db = db
	c.dbMu.Unlock()
	c.sessionsChanged()
}

// withStore runs fn on the index if there is one. The index can be rebuilt, so
// a failure is logged and never stops the work it was recording.
func (c *Controller) withStore(fn func(*store.Store) error) {
	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	if c.db == nil {
		return
	}
	if err := fn(c.db); err != nil {
		log.Printf("index: %v", err)
	}
}

func (c *Controller) index(s *pipeline.Session) {
	c.withStore(func(db *store.Store) error { return db.Put(s) })
	c.sessionsChanged()
}

// recover repairs the recordings a crash or a shutdown cut short.
func (c *Controller) recover() {
	ents, err := os.ReadDir(c.opt.Root)
	if err != nil {
		return
	}
	for _, e := range ents {
		if !e.IsDir() || e.Name() == c.State().Session {
			continue
		}
		dir := filepath.Join(c.opt.Root, e.Name())
		did, err := pipeline.Recover(dir, time.Now())
		if err != nil {
			log.Printf("recovering %s: %v", e.Name(), err)
		}
		if did {
			log.Printf("recovered the interrupted recording %s", e.Name())
			if s, err := pipeline.OpenSession(dir); err == nil {
				c.index(s)
			}
		}
	}
}

// Sessions lists the recordings matching query, most recent first.
func (c *Controller) Sessions(query string) ([]store.Session, error) {
	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	if c.db == nil {
		return nil, errors.New(lang.T().Err.NoIndex)
	}
	return c.db.List(query)
}

// Runs lists what was run on a session, most recent first.
func (c *Controller) Runs(id string) ([]pipeline.Run, error) {
	c.dbMu.Lock()
	defer c.dbMu.Unlock()
	if c.db == nil {
		return nil, errors.New(lang.T().Err.NoIndex)
	}
	return c.db.Runs(id)
}

// Session opens a session by id.
func (c *Controller) Session(id string) (*pipeline.Session, error) {
	return pipeline.OpenID(c.opt.Root, id)
}

// idle refuses to touch a session godio is working on. The caller keeps the
// answer valid by holding c.mu.
func (c *Controller) idleLocked(id string) error {
	if c.state.Session == id || c.cleaning {
		return busyError{}
	}
	return nil
}

// Rename gives a session a title; an empty one restores the default.
func (c *Controller) Rename(id, title string) error {
	s, err := c.Session(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	err = c.idleLocked(id)
	if err == nil {
		s.Meta.Title = strings.Join(strings.Fields(title), " ")
		err = s.Save()
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	c.index(s)
	return nil
}

// Delete removes a session and everything recorded in it.
func (c *Controller) Delete(id string) error {
	s, err := c.Session(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	err = c.idleLocked(id)
	if err == nil {
		err = os.RemoveAll(s.Dir)
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	c.withStore(func(db *store.Store) error { return db.Delete(id) })
	c.sessionsChanged()
	return nil
}

// Redo is how to run a session again.
type Redo struct {
	// Transcribe runs Whisper again, rather than reusing the transcript.
	Transcribe bool
	// Model, Effort and Style replace the configured ones for this run. An
	// empty Effort means the model's default.
	Model, Effort, Style string
}

// Reprocess writes a session's notes again, in the background. It leaves the
// Obsidian note alone: appending is the only thing godio does to it, and the
// first version may have been edited since. AddToNote is there for that.
func (c *Controller) Reprocess(id string, r Redo) error {
	s, err := c.Session(id)
	if err != nil {
		return err
	}
	cfg := c.Config()
	switch {
	case !config.ValidModel(r.Model):
		return fmt.Errorf(lang.T().Settings.BadChoiceFmt, "claude.model", r.Model)
	case !config.ValidEffort(r.Effort):
		return fmt.Errorf(lang.T().Settings.BadChoiceFmt, "claude.effort", r.Effort)
	case !assets.ValidStyle(r.Style):
		return fmt.Errorf(lang.T().Settings.BadChoiceFmt, "claude.style", r.Style)
	}
	cfg.Claude.Model, cfg.Claude.Effort, cfg.Claude.Style = r.Model, r.Effort, r.Style

	if err := c.begin(Processing, id, lang.T().Tray.Processing); err != nil {
		return err
	}
	go func() {
		p := c.opt.Stages(c.pipeline(cfg))
		if r.Transcribe || !exists(s.Path("transcript.txt")) {
			if _, err := p.Transcribe(c.ctx, s); err != nil {
				c.failed(err)
				return
			}
		}
		if _, err := p.Extract(c.ctx, s); err != nil {
			c.failed(err)
			return
		}
		c.index(s)
		c.opt.Notifier.Done(lang.T().Tray.ProcessedTitle, lang.T().Tray.NotesRewritten)
		c.end(lang.T().Tray.NotesRewritten, nil)
	}()
	return nil
}

// AddToNote appends a session's notes to its daily note.
func (c *Controller) AddToNote(id string) error {
	s, err := c.Session(id)
	if err != nil {
		return err
	}
	cfg := c.Config()
	if err := c.begin(Processing, id, lang.T().Tray.Processing); err != nil {
		return err
	}
	_, err = c.opt.Stages(c.pipeline(cfg)).Write(s)
	c.index(s)
	c.end(lang.T().Tray.NotesAdded, err)
	return err
}

// Cleanup applies the retention policy now, or with dry only says what it
// would remove. cfg carries the policy, so settings can be previewed before
// they are saved.
func (c *Controller) Cleanup(cfg config.Config, dry bool) (pipeline.Purged, error) {
	policy := pipeline.Pipeline{Cfg: cfg}.Retention()
	if !policy.Enabled() {
		return pipeline.Purged{}, nil
	}
	if dry {
		return pipeline.Purge(c.opt.Root, policy, time.Now(), true)
	}

	c.mu.Lock()
	if c.closed || c.cleaning || c.starting || c.state.Phase != Idle {
		c.mu.Unlock()
		return pipeline.Purged{}, busyError{}
	}
	c.cleaning = true
	c.wg.Add(1)
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.cleaning = false
		c.mu.Unlock()
		c.wg.Done()
	}()

	res, err := pipeline.Purge(c.opt.Root, policy, time.Now(), false)
	if !res.Empty() {
		log.Printf("cleanup: removed %d audio, %d sessions, %d bytes", len(res.Audio), len(res.Sessions), res.Bytes)
		c.withStore(func(db *store.Store) error { return db.Sync(c.opt.Root) })
		c.sessionsChanged()
	}
	return res, err
}

// cleanup is the unattended Cleanup. It is silent when it frees nothing, and a
// failure must not look like a failed meeting.
func (c *Controller) cleanup() {
	res, err := c.Cleanup(c.Config(), false)
	switch {
	case errors.Is(err, ErrBusy):
	case err != nil:
		log.Printf("cleanup: %v", err)
		c.report(lang.T().Tray.PurgeErrPrefix+truncate(err.Error(), 100), true)
	case !res.Empty():
		c.report(fmt.Sprintf(lang.T().Tray.PurgeDoneFmt,
			len(res.Audio)+len(res.Sessions), float64(res.Bytes)/(1<<20)), false)
	}
}

// cleanupLoop cleans up once a day, starting now. The clock is checked hourly
// because a ticker does not advance while the machine sleeps.
func (c *Controller) cleanupLoop() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	var last time.Time
	for {
		if now := time.Now(); now.Round(0).Sub(last) >= 24*time.Hour && c.State().Phase == Idle {
			c.cleanup()
			last = now.Round(0)
		}
		select {
		case <-c.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
