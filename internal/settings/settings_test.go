package settings

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/clementherve/godio/internal/config"
)

func validForm() url.Values {
	return url.Values{
		"language":                 {"fr"},
		"obsidian.vault":           {"/vault"},
		"obsidian.daily_folder":    {"Daily"},
		"obsidian.date_format":     {"2006-01-02"},
		"obsidian.heading":         {"## Meetings"},
		"whisper.language":         {"en"},
		"whisper.preset":           {"balanced"},
		"whisper.backend":          {"cpu"},
		"whisper.threads":          {"4"},
		"claude.style":             {"detailed"},
		"claude.model":             {"claude-haiku-5-5"},
		"claude.timeout":           {"2m"},
		"audio.auto_stop":          {"0s"},
		"audio.auto_stop_warning":  {"30s"},
		"audio.silence_dbfs":       {"-50"},
		"meetings.detect":          {"on"},
		"meetings.delay":           {"5s"},
		"meetings.end_delay":       {"20s"},
		"sessions.keep_audio_days": {"7"},
		"sessions.keep_days":       {"0"},
		"update.check_on_start":    {"on"},
	}
}

func TestApply(t *testing.T) {
	cfg := config.Default()
	cfg.Audio.MicDevice = "Headset"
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
	if cfg.Audio.MicDevice != "Headset" {
		t.Error("a setting the page does not show was lost")
	}
}

func TestApplyRejectsAllOrNothing(t *testing.T) {
	cfg := config.Default()
	before := cfg

	f := validForm()
	f.Set("whisper.preset", "turbo")
	f.Set("audio.auto_stop", "5 minutes")
	f.Set("meetings.delay", "0s")
	f.Set("sessions.keep_days", "-1")
	f.Set("audio.silence_dbfs", "3")
	f.Set("obsidian.vault", "  ")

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

func TestServerGuards(t *testing.T) {
	// Keep the test away from the real config.toml.
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("APPDATA", dir)
	_ = os.MkdirAll(dir, 0o755)

	s, err := Start(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	get := func(u string, host string) int {
		req, _ := http.NewRequest(http.MethodGet, u, nil)
		if host != "" {
			req.Host = host
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}

	if code := get(s.URL(), ""); code != http.StatusOK {
		t.Errorf("the page with its token: %d", code)
	}
	if code := get(strings.Split(s.URL(), "?")[0], ""); code != http.StatusForbidden {
		t.Errorf("the page without a token: %d, want 403", code)
	}
	if code := get(s.URL(), "evil.example:80"); code != http.StatusForbidden {
		t.Errorf("a rebound host name: %d, want 403", code)
	}

	base := strings.Split(s.URL(), "?")[0]
	res, err := http.PostForm(base, url.Values{"t": {"wrong"}, "language": {"en"}})
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("a post with the wrong token: %d, want 403", res.StatusCode)
	}
}
