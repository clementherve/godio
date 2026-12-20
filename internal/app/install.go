package app

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/clementherve/godio/internal/deps"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/selfupdate"
)

// download adapts a byte count to the state's percentage.
func (c *Controller) download(stage string, done, total int64) {
	if total > 0 {
		c.progress(stage, int(done*100/total))
		return
	}
	c.progress(fmt.Sprintf(lang.T().Tray.ProgressMBFmt, stage, done/(1<<20)), -1)
}

// whisperRoot is the folder holding whisper/ and models/.
func (c *Controller) whisperRoot() string {
	cfg := c.Config()
	return filepath.Dir(filepath.Dir(cfg.Resolve(cfg.Whisper.Exe)))
}

// Setup downloads whisper.cpp and the models, in the background.
func (c *Controller) Setup() error {
	if err := c.begin(Installing, "", lang.T().Tray.LookingForDeps); err != nil {
		return err
	}
	go func() {
		msg, err := c.setup()
		if err != nil {
			c.failed(err)
			return
		}
		c.end(msg, nil)
	}()
	return nil
}

func (c *Controller) setup() (string, error) {
	root := c.whisperRoot()
	plan, err := deps.MakePlan(c.ctx, root, deps.Backend(c.Config().Whisper.Backend))
	if err != nil {
		return "", err
	}
	if !plan.NeedsDownload() {
		return lang.T().Tray.DepsAlreadyPrefix + string(plan.Backend) + ")", nil
	}
	if err := deps.Install(c.ctx, root, plan, c.download); err != nil {
		return "", err
	}

	// Point the config at what was actually installed: the model name depends
	// on the backend that was resolved.
	cfg := c.Config()
	cfg.Whisper.Model = filepath.Join("models", plan.Speech.Name)
	cfg.Whisper.VADModel = filepath.Join("models", plan.VAD.Name)
	if err := c.SaveConfig(cfg); err != nil {
		return "", err
	}
	c.opt.Notifier.Done(lang.T().Tray.DepsDoneTitle,
		lang.T().Tray.DepsDoneBody1+plan.Release+" ("+string(plan.Backend)+lang.T().Tray.DepsDoneBody2)
	return lang.T().Tray.DepsInstalledPrefix + string(plan.Backend) + ")", nil
}

// checkUpdate asks GitHub, at startup and only if the user opted in, whether a
// newer release exists. Installing it stays an explicit click.
func (c *Controller) checkUpdate() {
	cfg := c.Config()
	if !cfg.Update.CheckOnStart || selfupdate.IsDev(c.opt.Version) {
		return
	}
	ctx, cancel := context.WithTimeout(c.ctx, 20*time.Second)
	defer cancel()
	avail, err := selfupdate.Check(ctx, c.opt.Version, cfg.Update.Prerelease)
	if err != nil || !avail.Newer {
		return // not worth interrupting anyone over
	}
	c.update(func(s *State) { s.Update = avail.Latest })
	c.opt.Notifier.Done(lang.T().Tray.UpdateAvailableTitle,
		fmt.Sprintf(lang.T().Tray.UpdateAvailableBodyFmt, c.opt.Version, avail.Latest, avail.HumanSize()))
}

// Update downloads and installs the latest release, in the background.
func (c *Controller) Update() error {
	if err := c.begin(Installing, "", lang.T().Tray.LookingForUpdate); err != nil {
		return err
	}
	go func() {
		msg, err := c.selfUpdate()
		if err != nil {
			c.failed(fmt.Errorf("%s%w", lang.T().Tray.UpdateErrPrefix, err))
			return
		}
		c.end(msg, nil)
	}()
	return nil
}

func (c *Controller) selfUpdate() (string, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Minute)
	defer cancel()
	avail, err := selfupdate.Check(ctx, c.opt.Version, c.Config().Update.Prerelease)
	if err != nil {
		return "", err
	}
	if !avail.Newer {
		return lang.T().Tray.UpToDatePrefix + c.opt.Version + ")", nil
	}
	dir, err := selfupdate.InstallDir()
	if err != nil {
		return "", err
	}
	selfupdate.CleanupOld(dir)
	applied, err := selfupdate.Apply(ctx, avail, dir, c.download)
	if err != nil {
		return "", err
	}
	log.Printf("updated from %s to %s", applied.From, applied.To)

	// The running process is still the old code, whatever the files now say.
	c.update(func(s *State) { s.Update, s.Restart = "", true })
	c.opt.Notifier.Done(lang.T().Tray.UpdateDoneTitle,
		fmt.Sprintf(lang.T().Tray.UpdateDoneBodyFmt, applied.From, applied.To))
	return lang.T().Tray.RestartToUsePrefix + applied.To, nil
}

// Restart relaunches godio, unless that would interrupt something.
func (c *Controller) Restart() error {
	c.mu.Lock()
	busy := c.starting || c.state.Phase != Idle
	c.mu.Unlock()
	if busy {
		return busyError{}
	}
	if c.opt.OnRestart != nil {
		go c.opt.OnRestart()
	}
	return nil
}
