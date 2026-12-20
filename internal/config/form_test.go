package config

import (
	"strings"
	"testing"
	"time"
)

func validForm() map[string]string {
	return map[string]string{
		"language":                 "fr",
		"obsidian.vault":           "/vault",
		"obsidian.daily_folder":    "Daily",
		"obsidian.date_format":     "2006-01-02",
		"obsidian.heading":         "## Meetings",
		"whisper.language":         "en",
		"whisper.preset":           "balanced",
		"whisper.backend":          "cpu",
		"whisper.threads":          "4",
		"claude.style":             "detailed",
		"claude.model":             "opus",
		"claude.effort":            "xhigh",
		"claude.timeout":           "2m",
		"audio.auto_stop":          "0s",
		"audio.auto_stop_warning":  "30s",
		"audio.silence_dbfs":       "-50",
		"meetings.detect":          "on",
		"meetings.delay":           "5s",
		"meetings.end_delay":       "20s",
		"sessions.keep_audio_days": "7",
		"sessions.keep_days":       "0",
		"sessions.max_size_gb":     "20",
		"audio.mic_device":         "Headset",
		"update.check_on_start":    "on",
	}
}

func TestApply(t *testing.T) {
	cfg := Default()
	cfg.Whisper.Exe = "custom.exe"
	cfg.Meetings.DetectEnd = true
	if err := Apply(&cfg, validForm()); err != nil {
		t.Fatal(err)
	}

	if cfg.Language != "fr" || cfg.Obsidian.Vault != "/vault" || cfg.Whisper.Preset != "balanced" {
		t.Errorf("text and choices not applied: %+v", cfg)
	}
	if cfg.Whisper.Threads != 4 || cfg.Sessions.KeepAudioDays != 7 || cfg.Audio.SilenceDBFS != -50 {
		t.Errorf("numbers not applied: %+v", cfg)
	}
	if cfg.Audio.AutoStop.Duration != 0 || cfg.Meetings.EndDelay.Duration != 20*time.Second {
		t.Errorf("durations not applied: %+v", cfg)
	}
	if !cfg.Meetings.Detect || cfg.Meetings.DetectEnd || cfg.Update.Prerelease {
		t.Error("an unticked checkbox must read as false, a ticked one as true")
	}
	if cfg.Whisper.Exe != "custom.exe" {
		t.Error("a setting the page does not show was lost")
	}
}

func TestApplyRejectsAllOrNothing(t *testing.T) {
	cfg := Default()
	before := cfg

	f := validForm()
	f["whisper.preset"] = "turbo"
	f["audio.auto_stop"] = "5 minutes"
	f["meetings.delay"] = "0s"
	f["sessions.keep_days"] = "-1"
	f["audio.silence_dbfs"] = "3"
	f["obsidian.vault"] = "  "

	err := Apply(&cfg, f)
	if err == nil {
		t.Fatal("no error for a form full of mistakes")
	}
	for _, key := range []string{"whisper.preset", "audio.auto_stop", "meetings.delay",
		"sessions.keep_days", "audio.silence_dbfs", "obsidian.vault"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not mention %s: %v", key, err)
		}
	}
	if cfg != before {
		t.Error("a rejected form changed the configuration")
	}
}

func TestApplyModelAndEffort(t *testing.T) {
	for _, tc := range []struct {
		model, effort string
		ok            bool
	}{
		{"haiku", "", true},
		{"opus", "max", true},
		{"claude-sonnet-5-5", "low", true},
		{"--dangerous", "", false},
		{"opus x", "", false},
		{"", "", false},
		{"opus", "extreme", false},
	} {
		cfg := Default()
		f := validForm()
		f["claude.model"], f["claude.effort"] = tc.model, tc.effort
		if err := Apply(&cfg, f); (err == nil) != tc.ok {
			t.Errorf("model %q effort %q: err = %v, want ok = %v", tc.model, tc.effort, err, tc.ok)
		}
	}
}

// TestValuesRoundTrip guards against a field shown by the form but lost, or
// changed, by saving it untouched.
func TestValuesRoundTrip(t *testing.T) {
	want := Default()
	if err := Apply(&want, validForm()); err != nil {
		t.Fatal(err)
	}
	got := Default()
	if err := Apply(&got, Values(want)); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("round trip changed the configuration:\n got %+v\nwant %+v", got, want)
	}
}

func TestLegacyModel(t *testing.T) {
	cfg := Default()
	cfg.Claude.Model = "claude-haiku-5-5"
	if got := Values(cfg)["claude.model"]; got != "haiku" {
		t.Errorf("the old default model shows as %q, want haiku", got)
	}
	cfg.Claude.Model = "claude-opus-4-8"
	if got := Values(cfg)["claude.model"]; got != "claude-opus-4-8" {
		t.Errorf("a pinned model shows as %q", got)
	}
	if f := ModelFamily("claude-opus-4-8"); f != "opus" {
		t.Errorf("family = %q", f)
	}
}
