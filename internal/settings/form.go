// Package settings serves a small settings page on the loopback interface, so
// godio can be configured from a browser instead of by editing config.toml.
//
// A local web page rather than a native window: it needs no GUI toolkit (and
// no cgo beyond what audio capture already uses), it looks the same on every
// platform, and the browser already does forms, focus and accessibility well.
package settings

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
)

// Choices for the fields that only take a fixed set of values. The order is
// the one the page lists them in.
var (
	Languages = []string{"auto", "fr", "en"}
	Presets   = []string{"fast", "balanced", "accurate"}
	Backends  = []string{"auto", "cuda", "cpu"}
)

// Apply copies a submitted form into cfg.
//
// Every field is checked before any is written, so a form with one typo leaves
// cfg exactly as it was: saving half a form would be harder to explain than
// saving none of it. The errors name fields by their config.toml key, which
// reads the same in both languages and matches the file.
func Apply(cfg *config.Config, f url.Values) error {
	next := *cfg
	p := parser{f: f}

	next.Language = p.choice("language", Languages)

	next.Obsidian.Vault = p.text("obsidian.vault", true)
	next.Obsidian.DailyFolder = p.text("obsidian.daily_folder", false)
	next.Obsidian.DateFormat = p.text("obsidian.date_format", true)
	next.Obsidian.Heading = p.text("obsidian.heading", true)

	next.Whisper.Language = p.text("whisper.language", true)
	next.Whisper.Preset = p.choice("whisper.preset", Presets)
	next.Whisper.Backend = p.choice("whisper.backend", Backends)
	next.Whisper.Threads = p.integer("whisper.threads", 0)

	next.Claude.Style = p.choice("claude.style", assets.Styles)
	next.Claude.Model = p.text("claude.model", true)
	next.Claude.Timeout = p.duration("claude.timeout", false)

	next.Audio.AutoStop = p.duration("audio.auto_stop", true)
	next.Audio.AutoStopWarning = p.duration("audio.auto_stop_warning", true)
	next.Audio.SilenceDBFS = p.decibels("audio.silence_dbfs")

	next.Meetings.Detect = p.check("meetings.detect")
	next.Meetings.Delay = p.duration("meetings.delay", false)
	next.Meetings.DetectEnd = p.check("meetings.detect_end")
	next.Meetings.EndDelay = p.duration("meetings.end_delay", false)

	next.Sessions.KeepAudioDays = p.integer("sessions.keep_audio_days", 0)
	next.Sessions.KeepDays = p.integer("sessions.keep_days", 0)

	next.Update.CheckOnStart = p.check("update.check_on_start")
	next.Update.Prerelease = p.check("update.prerelease")

	if err := errors.Join(p.errs...); err != nil {
		return err
	}
	*cfg = next
	return nil
}

// parser reads form fields and collects every error instead of stopping at
// the first, so the page can list them all at once.
type parser struct {
	f    url.Values
	errs []error
}

func (p *parser) fail(format, key string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, append([]any{key}, args...)...))
}

func (p *parser) text(key string, required bool) string {
	v := strings.TrimSpace(p.f.Get(key))
	if required && v == "" {
		p.fail(lang.T().Settings.EmptyFmt, key)
	}
	return v
}

func (p *parser) choice(key string, allowed []string) string {
	v := strings.TrimSpace(p.f.Get(key))
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	p.fail(lang.T().Settings.BadChoiceFmt, key, v)
	return v
}

// check reads a checkbox: browsers send nothing at all for an unticked one.
func (p *parser) check(key string) bool {
	return p.f.Get(key) != ""
}

func (p *parser) integer(key string, min int) int {
	v := strings.TrimSpace(p.f.Get(key))
	n, err := strconv.Atoi(v)
	if err != nil || n < min {
		p.fail(lang.T().Settings.BadNumberFmt, key, v)
		return 0
	}
	return n
}

// decibels reads a level in dBFS, which is never above zero.
func (p *parser) decibels(key string) float64 {
	v := strings.TrimSpace(p.f.Get(key))
	n, err := strconv.ParseFloat(strings.Replace(v, ",", ".", 1), 64)
	if err != nil || n >= 0 {
		p.fail(lang.T().Settings.BadNumberFmt, key, v)
		return 0
	}
	return n
}

// duration reads a Go duration. zeroOK is for the settings where "0s" means
// "off"; elsewhere zero would only be replaced by the default on the next
// load, which is a surprise better reported now.
func (p *parser) duration(key string, zeroOK bool) config.Duration {
	v := strings.TrimSpace(p.f.Get(key))
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || (d == 0 && !zeroOK) {
		p.fail(lang.T().Settings.BadDurationFmt, key, v)
		return config.Duration{}
	}
	return config.Duration{Duration: d}
}
