// Package shell talks to the Windows desktop: whether the taskbar is there,
// whether a web view can be shown, when another process has gone. Elsewhere
// everything is always ready.
package shell

import "time"

// WaitReady waits for the taskbar to exist, at most for limit, and reports
// whether it does. At sign-in godio can start before Explorer has drawn it,
// and a tray icon added then is lost or comes out blank.
func WaitReady(limit time.Duration) bool {
	for end := time.Now().Add(limit); ; time.Sleep(250 * time.Millisecond) {
		if trayReady() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// WebViewVersion returns the installed WebView2 version, or "" without one.
// Wails ends the process when it opens a window without WebView2, so this has
// to be asked first.
func WebViewVersion() string { return webViewVersion() }

// ReaddIcons makes this process's tray icon come back if the taskbar has lost
// it, and does nothing if it has not. It sends our own window the message
// Explorer broadcasts after a restart.
func ReaddIcons() error { return readdIcons() }

// WaitExit waits for a process to end, at most for limit.
func WaitExit(pid int, limit time.Duration) { waitExit(pid, limit) }

// QuitOthers asks every other running godio-tray to quit, which lets it save a
// recording in progress, and waits for them. It reports whether they all went.
func QuitOthers(limit time.Duration) bool { return quitOthers(limit) }
