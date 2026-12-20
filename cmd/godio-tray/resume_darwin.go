package main

import "github.com/wailsapp/wails/v3/pkg/application"

// onResume has nothing to do here: only the Windows taskbar loses icons.
func onResume(*application.App, func()) {}
