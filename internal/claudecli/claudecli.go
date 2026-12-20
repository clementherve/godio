// Package claudecli runs Claude Code headlessly to turn a transcript into notes.
package claudecli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/proc"
)

// Runner invokes the claude CLI in print mode.
type Runner struct {
	Executable string
	Model      string
	// Effort is passed as --effort; empty leaves the model's own default, and
	// also keeps godio working with a claude CLI too old to know the flag.
	Effort  string
	Timeout time.Duration
}

// ErrNotInstalled reports that the claude executable could not be found.
var ErrNotInstalled = errors.New("claude CLI not found in PATH")

// Check verifies the executable exists. Call it at startup: discovering that
// Claude Code is missing *after* a meeting has been recorded is a bad trade.
func (r Runner) Check() error {
	if _, err := exec.LookPath(r.Executable); err != nil {
		return fmt.Errorf("%w (looked for %q)", ErrNotInstalled, r.Executable)
	}
	return nil
}

// args builds the claude command line.
func (r Runner) args(prompt string) []string {
	args := []string{"-p", prompt, "--output-format", "text"}
	if r.Model != "" {
		args = append(args, "--model", r.Model)
	}
	if r.Effort != "" {
		args = append(args, "--effort", r.Effort)
	}
	return args
}

// Extract feeds the transcript to Claude on stdin and returns the Markdown notes.
func (r Runner) Extract(ctx context.Context, prompt, transcript string) (string, error) {
	if strings.TrimSpace(transcript) == "" {
		return "", errors.New("transcript is empty, nothing to extract")
	}
	if err := r.Check(); err != nil {
		return "", err
	}

	if r.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.Timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, r.Executable, r.args(prompt)...)
	proc.HideConsole(cmd)
	cmd.Stdin = strings.NewReader(transcript)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf(lang.T().Err.ClaudeTimeoutFmt, r.Timeout)
		}
		return "", fmt.Errorf("claude: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}

	out := strings.TrimSpace(stdout.String())
	if out == "" {
		return "", errors.New("claude returned no output")
	}
	return out, nil
}
