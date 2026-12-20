//go:build !windows

package shell

import "time"

func trayReady() bool               { return true }
func webViewVersion() string        { return "system" }
func readdIcons() error             { return nil }
func waitExit(int, time.Duration)   {}
func quitOthers(time.Duration) bool { return true }
