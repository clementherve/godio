package app

import (
	"fmt"
	"os"
	"time"

	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/pipeline"
)

// Recorder is what a running recording can do. *audio.Recorder is one; tests
// bring their own, since capturing the system sound only works on Windows.
type Recorder interface {
	Stop() (audio.Result, error)
	Levels() map[audio.Track]audio.TrackLevel
	SilentFor() time.Duration
	// Use moves a track to another device without interrupting it.
	Use(track audio.Track, name string) error
}

// recorder adds the audio context's lifetime to *audio.Recorder.
type recorder struct {
	*audio.Recorder
	ctx *audio.Context
}

func (r recorder) Stop() (audio.Result, error) {
	defer r.ctx.Close()
	return r.Recorder.Stop()
}

func (r recorder) Use(track audio.Track, name string) error {
	list := r.ctx.CaptureDevices
	if track == audio.TrackThem {
		list = r.ctx.PlaybackDevices
	}
	devs, err := list()
	if err != nil {
		return err
	}
	dev, err := audio.Find(devs, name)
	if err != nil {
		return err
	}
	return r.SwitchDevice(track, dev)
}

// Record resolves the configured devices and starts a session under root.
//
// session.json is written before anything else happens, so a recording that is
// cut short still says when it started and on what.
func Record(cfg config.Config, root string, now time.Time) (_ Recorder, _ *pipeline.Session, err error) {
	actx, err := audio.NewContext()
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			actx.Close()
		}
	}()

	capture, err := actx.CaptureDevices()
	if err != nil {
		return nil, nil, err
	}
	mic, err := audio.Find(capture, cfg.Audio.MicDevice)
	if err != nil {
		return nil, nil, fmt.Errorf(lang.T().Err.MicFmt, err)
	}
	playback, err := actx.PlaybackDevices()
	if err != nil {
		return nil, nil, err
	}
	out, err := audio.Find(playback, cfg.Audio.LoopbackDevice)
	if err != nil {
		return nil, nil, fmt.Errorf(lang.T().Err.OutputFmt, err)
	}

	sess, err := pipeline.NewSession(root, now)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if err != nil {
			// A failed start leaves nothing worth keeping, and empty folders
			// would otherwise pile up on every misconfigured attempt.
			os.RemoveAll(sess.Dir)
		}
	}()
	sess.Meta.MicDevice, sess.Meta.OutputDevice = mic.Name, out.Name
	if err := sess.Save(); err != nil {
		return nil, nil, err
	}

	rec := audio.NewRecorder(actx, sess.Dir)
	if err := rec.Start(audio.Options{
		MicDevice:      mic,
		PlaybackDevice: out,
		SilenceDBFS:    cfg.Audio.SilenceDBFS,
		ActivityWindow: cfg.Audio.ActivityWindow.Duration,
	}); err != nil {
		return nil, nil, err
	}
	return recorder{rec, actx}, sess, nil
}

// Devices are the names of what can be recorded, and which one is the system's
// default.
type Devices struct {
	Mics, Outputs             []string
	DefaultMic, DefaultOutput string
}

// ListDevices asks the system for its audio devices.
func ListDevices() (Devices, error) {
	var d Devices
	actx, err := audio.NewContext()
	if err != nil {
		return d, err
	}
	defer actx.Close()

	capture, err := actx.CaptureDevices()
	if err != nil {
		return d, err
	}
	playback, err := actx.PlaybackDevices()
	if err != nil {
		return d, err
	}
	for _, dev := range capture {
		d.Mics = append(d.Mics, dev.Name)
		if dev.IsDefault {
			d.DefaultMic = dev.Name
		}
	}
	for _, dev := range playback {
		d.Outputs = append(d.Outputs, dev.Name)
		if dev.IsDefault {
			d.DefaultOutput = dev.Name
		}
	}
	return d, nil
}
