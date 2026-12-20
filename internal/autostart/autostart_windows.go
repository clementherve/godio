package autostart

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	name        = "godio"
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`
	// ownKey holds the marker that says the question has been settled, by
	// Ensure, by the user or by an installer.
	ownKey = `Software\godio`
	marker = "AutostartConfigured"
	// shortcut is how versions up to 0.6.0 started at sign-in.
	shortcut = "godio.lnk"
)

func get() (Status, error) {
	st := Status{Supported: true}
	v, err := readString(runKey, name)
	if err != nil {
		return st, err
	}
	st.Enabled = v != ""
	st.Blocked = st.Enabled && blocked(readBinary(approvedKey+"Run", name))
	return st, nil
}

func set(exe string, on bool) error {
	if err := mark(); err != nil {
		return err
	}
	if !on {
		return remove(runKey, name)
	}
	if err := remove(approvedKey+"Run", name); err != nil {
		return err
	}
	return write(exe)
}

func ensure(exe string) (bool, error) {
	oldBlocked := blocked(readBinary(approvedKey+"StartupFolder", shortcut))
	// Whatever happens next, two of them would start godio twice.
	if dir, err := os.UserConfigDir(); err == nil {
		_ = os.Remove(filepath.Join(dir, `Microsoft\Windows\Start Menu\Programs\Startup`, shortcut))
	}

	current, err := readString(runKey, name)
	if err != nil {
		return false, err
	}
	doWrite, announce := decide(marked(), current, exe, oldBlocked)
	if doWrite {
		if err := write(exe); err != nil {
			return false, err
		}
	}
	return announce, mark()
}

func write(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, command(exe))
}

func mark() error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, ownKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(marker, 1)
}

func marked() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, ownKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	_, _, err = k.GetIntegerValue(marker)
	return err == nil
}

// readString returns "" for a value that does not exist.
func readString(path, value string) (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(value)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return v, err
}

func readBinary(path, value string) []byte {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	v, _, _ := k.GetBinaryValue(value)
	return v
}

func remove(path, value string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(value); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
