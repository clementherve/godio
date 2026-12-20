//go:build !linux

package main

import (
	"log"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/clementherve/godio/internal/gui"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/notify"
	"github.com/clementherve/godio/internal/shell"
)

// window is the one window, created when first asked for and destroyed when
// closed: godio spends most of its life without one, and a web view costs more
// memory than everything else it does.
type window struct {
	app    *application.App
	svc    *gui.Service
	notify notify.Notifier
	ready  func() bool

	mu sync.Mutex
	w  *application.WebviewWindow
}

// show opens the window on a view, or brings it to the front. It must not be
// called from the interface's thread.
func (x *window) show(view string) {
	if !x.ready() {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.w != nil {
		x.app.Event.Emit(gui.EventShow, view)
		x.w.UnMinimise()
		x.w.Show()
		x.w.Focus()
		return
	}
	// Wails ends the whole process when WebView2 is missing, recording
	// included, so it must not get the chance.
	if shell.WebViewVersion() == "" {
		log.Print("WebView2 is not installed: no window")
		x.notify.Done(lang.T().UI.WebViewTitle, lang.T().UI.WebViewBody)
		return
	}
	x.svc.OpenOn(view)
	w := x.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "godio", URL: "/",
		Width: 1080, Height: 720, MinWidth: 720, MinHeight: 480,
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.w == w {
			x.w = nil
		}
	})
	x.w = w
	w.Show()
	w.Focus()
}
