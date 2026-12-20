// Package autostart makes Windows start godio when the user signs in.
//
// It uses the per-user Run key: no administrator rights, no shortcut to lose,
// and Windows lists it under Settings > Apps > Startup where it can be turned
// off as well.
package autostart

import "strings"

// Flag is what a process started by Windows is given, so it stays in the tray.
const Flag = "--autostart"

// Status describes the current setting.
type Status struct {
	// Supported is false where godio cannot manage it.
	Supported bool
	Enabled   bool
	// Blocked is set when godio asks to be started but the user turned it off
	// in the Windows settings, which wins.
	Blocked bool
}

// Get returns the current setting.
func Get() (Status, error) { return get() }

// Set turns it on or off. Turning it on also lifts a block from the Windows
// settings, since that is what the user is asking for.
func Set(exe string, on bool) error { return set(exe, on) }

// Ensure is called at every launch. The first time on this account it turns
// the setting on and reports true, so the user can be told; afterwards it only
// keeps the path right, and never turns back on what someone turned off.
func Ensure(exe string) (bool, error) { return ensure(exe) }

// command is the Run key's value.
func command(exe string) string { return `"` + exe + `" ` + Flag }

// blocked decodes a StartupApproved value: the first byte is even while the
// entry is allowed, odd once the user has disabled it.
func blocked(v []byte) bool { return len(v) > 0 && v[0]&1 == 1 }

// decide is the policy behind Ensure, apart from the registry.
func decide(marked bool, current, exe string, oldBlocked bool) (write, announce bool) {
	if !marked {
		// Someone who disabled the shortcut of an earlier version has already
		// answered the question.
		return !oldBlocked, !oldBlocked
	}
	return current != "" && !strings.EqualFold(current, command(exe)), false
}
