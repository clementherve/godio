package app

import (
	"log"
	"os"
	"time"

	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
)

// SaveSettings validates a settings form and applies it. Nothing changes,
// in memory or on disk, unless all of it is valid.
func (c *Controller) SaveSettings(form map[string]string) error {
	next := c.Config()
	if err := config.Apply(&next, form); err != nil {
		return err
	}
	return c.SaveConfig(next)
}

// SaveConfig puts a configuration into use and writes it. A changed device
// takes effect at once, in the middle of a recording included: the capture
// carries on into the same track.
func (c *Controller) SaveConfig(next config.Config) error {
	c.mu.Lock()
	old, rec := c.cfg, c.rec
	c.mu.Unlock()
	if rec != nil {
		if next.Audio.MicDevice != old.Audio.MicDevice {
			if err := rec.Use(audio.TrackMe, next.Audio.MicDevice); err != nil {
				return err
			}
		}
		if next.Audio.LoopbackDevice != old.Audio.LoopbackDevice {
			if err := rec.Use(audio.TrackThem, next.Audio.LoopbackDevice); err != nil {
				return err
			}
		}
	}
	if err := c.opt.SaveCfg(next); err != nil {
		return err
	}
	c.adopt(next)
	return nil
}

func (c *Controller) adopt(cfg config.Config) {
	lang.Use(lang.Resolve(cfg.Language))
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg, c.cfgTime = cfg, configTime()
	if c.state.Phase == Idle && !c.state.Failed {
		c.state.Status = lang.T().Tray.Ready
	}
	c.dirtyConfig, c.dirtyState = true, true
	c.notifyLocked()
}

func configTime() time.Time {
	path, err := config.Path()
	if err != nil {
		return time.Time{}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// reloadIfEdited picks up a config.toml changed by hand or by `godio setup`.
func (c *Controller) reloadIfEdited() {
	at := configTime()
	c.mu.Lock()
	same := at.IsZero() || at.Equal(c.cfgTime)
	c.mu.Unlock()
	if same {
		return
	}
	cfg, _, err := config.Load()
	if err != nil {
		// Half-written or mistyped: say so once, and keep what was working.
		log.Printf("config.toml: %v", err)
		c.mu.Lock()
		c.cfgTime = at
		c.mu.Unlock()
		c.report(err.Error(), true)
		return
	}
	c.adopt(cfg)
}
