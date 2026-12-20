package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/clementherve/godio/internal/lang"
)

// launchTray starts godio-tray, which lives beside this binary, and returns
// without waiting for it. When godio is already running, the new process only
// asks the first one to act on the arguments, then exits.
//
// The graphical application is a separate binary on purpose: linking it here
// would give the command line a dependency on a web view it never shows.
func launchTray(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	name := "godio-tray"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf(lang.T().Err.TrayMissingFmt, path)
	}
	return exec.Command(path, args...).Start()
}
