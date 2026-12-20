package config

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/clementherve/godio/internal/assets"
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
// saving none of it. The errors name fields by their toml key, which
// reads the same in both languages and matches the file.
func Apply(cfg *Config, f map[string]string) error {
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
	next.Claude.Model = p.model("claude.model")
	next.Claude.Effort = p.choice("claude.effort", append([]string{""}, Efforts...))
	next.Claude.Timeout = p.duration("claude.timeout", false)

	next.Audio.MicDevice = p.text("audio.mic_device", false)
	next.Audio.LoopbackDevice = p.text("audio.loopback_device", false)
	next.Audio.AutoStop = p.duration("audio.auto_stop", true)
	next.Audio.AutoStopWarning = p.duration("audio.auto_stop_warning", true)
	next.Audio.SilenceDBFS = p.decibels("audio.silence_dbfs")

	next.Meetings.Detect = p.check("meetings.detect")
	next.Meetings.Delay = p.duration("meetings.delay", false)
	next.Meetings.DetectEnd = p.check("meetings.detect_end")
	next.Meetings.EndDelay = p.duration("meetings.end_delay", false)

	next.Sessions.KeepAudioDays = p.integer("sessions.keep_audio_days", 0)
	next.Sessions.KeepDays = p.integer("sessions.keep_days", 0)

	next.Sessions.MaxSizeGB = p.integer("sessions.max_size_gb", 0)

	next.Update.CheckOnStart = p.check("update.check_on_start")
	next.Update.Prerelease = p.check("update.prerelease")

	if err := errors.Join(p.errs...); err != nil {
		return err
	}
	*cfg = next
	return nil
}

// Values is the inverse of Apply: the fields a form starts from.
func Values(c Config) map[string]string {
	check := func(b bool) string {
		if b {
			return "on"
		}
		return ""
	}
	model := c.Claude.Model
	if slices.Contains(Models, model) || model == "" {
		// Already an alias.
	} else if f := ModelFamily(model); f != "" && model == legacyDefaultModel {
		// The id every earlier version wrote by default was never a choice to
		// pin that exact model, so it moves to its family.
		model = f
	}
	return map[string]string{
		"language":                 c.Language,
		"obsidian.vault":           c.Obsidian.Vault,
		"obsidian.daily_folder":    c.Obsidian.DailyFolder,
		"obsidian.date_format":     c.Obsidian.DateFormat,
		"obsidian.heading":         c.Obsidian.Heading,
		"whisper.language":         c.Whisper.Language,
		"whisper.preset":           c.Whisper.Preset,
		"whisper.backend":          c.Whisper.Backend,
		"whisper.threads":          strconv.Itoa(c.Whisper.Threads),
		"claude.style":             c.Claude.Style,
		"claude.model":             model,
		"claude.effort":            c.Claude.Effort,
		"claude.timeout":           c.Claude.Timeout.String(),
		"audio.mic_device":         c.Audio.MicDevice,
		"audio.loopback_device":    c.Audio.LoopbackDevice,
		"audio.auto_stop":          c.Audio.AutoStop.String(),
		"audio.auto_stop_warning":  c.Audio.AutoStopWarning.String(),
		"audio.silence_dbfs":       strconv.FormatFloat(c.Audio.SilenceDBFS, 'f', -1, 64),
		"meetings.detect":          check(c.Meetings.Detect),
		"meetings.delay":           c.Meetings.Delay.String(),
		"meetings.detect_end":      check(c.Meetings.DetectEnd),
		"meetings.end_delay":       c.Meetings.EndDelay.String(),
		"sessions.keep_audio_days": strconv.Itoa(c.Sessions.KeepAudioDays),
		"sessions.keep_days":       strconv.Itoa(c.Sessions.KeepDays),
		"sessions.max_size_gb":     strconv.Itoa(c.Sessions.MaxSizeGB),
		"update.check_on_start":    check(c.Update.CheckOnStart),
		"update.prerelease":        check(c.Update.Prerelease),
	}
}

// legacyDefaultModel is what godio wrote to every config.toml up to 0.6.0.
const legacyDefaultModel = "claude-haiku-5-5"

// modelID is what a model name may look like. It ends up on a command line, so
// in particular it must not start with a dash.
var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@/\[\]-]*$`)

// ValidModel reports whether s can be passed to the claude CLI as a model.
func ValidModel(s string) bool { return modelID.MatchString(s) }

// parser reads form fields and collects every error instead of stopping at
// the first, so the page can list them all at once.
type parser struct {
	f    map[string]string
	errs []error
}

func (p *parser) fail(format, key string, args ...any) {
	p.errs = append(p.errs, fmt.Errorf(format, append([]any{key}, args...)...))
}

func (p *parser) text(key string, required bool) string {
	v := strings.TrimSpace(p.f[key])
	if required && v == "" {
		p.fail(lang.T().Settings.EmptyFmt, key)
	}
	return v
}

func (p *parser) model(key string) string {
	v := strings.TrimSpace(p.f[key])
	if !ValidModel(v) {
		p.fail(lang.T().Settings.BadChoiceFmt, key, v)
	}
	return v
}

func (p *parser) choice(key string, allowed []string) string {
	v := strings.TrimSpace(p.f[key])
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
	return p.f[key] != ""
}

func (p *parser) integer(key string, min int) int {
	v := strings.TrimSpace(p.f[key])
	n, err := strconv.Atoi(v)
	if err != nil || n < min {
		p.fail(lang.T().Settings.BadNumberFmt, key, v)
		return 0
	}
	return n
}

// decibels reads a level in dBFS, which is never above zero.
func (p *parser) decibels(key string) float64 {
	v := strings.TrimSpace(p.f[key])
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
func (p *parser) duration(key string, zeroOK bool) Duration {
	v := strings.TrimSpace(p.f[key])
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || (d == 0 && !zeroOK) {
		p.fail(lang.T().Settings.BadDurationFmt, key, v)
		return Duration{}
	}
	return Duration{Duration: d}
}
