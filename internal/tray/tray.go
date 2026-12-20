//go:build !linux

// Package tray is godio's icon in the notification area and its menu. It only
// shows the controller's state and passes clicks on.
package tray

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/clementherve/godio/internal/app"
	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/gui"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/shell"
)

// Tray is the icon. Except for New, its methods must not be called from the
// interface's own thread, which they wait for.
type Tray struct {
	app  *application.App
	c    *app.Controller
	show func(view string)
	icon *application.SystemTray
	menu *application.Menu

	mu      sync.Mutex
	devs    app.Devices
	toggle  *application.MenuItem
	status  *application.MenuItem
	update  *application.MenuItem
	state   app.State
	shown   assets.IconState
	tooltip string
}

// New describes the icon, before the application runs: its image, menu and
// click handlers must all be there when Windows first hears of it. show opens
// the window on a view.
func New(a *application.App, c *app.Controller, show func(string)) *Tray {
	t := &Tray{app: a, c: c, show: show, state: c.State(), menu: application.NewMenu()}
	t.build()
	t.shown, t.tooltip = iconFor(t.state), tooltipFor(t.state)
	t.icon = a.SystemTray.New()
	t.icon.SetIcon(assets.Icon(t.shown))
	t.icon.SetTooltip(t.tooltip)
	t.icon.SetMenu(t.menu)
	t.icon.OnClick(func() { go show("recordings") })
	// Either one precedes looking at the device list, so a headset plugged in
	// since shows up.
	t.icon.OnMouseEnter(func() { go t.refreshDevices() })
	t.icon.OnRightClick(func() {
		t.icon.OpenMenu()
		go t.refreshDevices()
	})
	return t
}

// Started keeps the icon in place, from the moment the application runs.
func (t *Tray) Started(ctx context.Context) {
	go t.refreshDevices()
	go heal(ctx, afterStart, time.After, t.fix)
}

// Resumed does the same after the machine wakes up.
func (t *Tray) Resumed(ctx context.Context) {
	go heal(ctx, afterResume, time.After, t.fix)
}

// fix puts the icon back if the taskbar lost it, then sends the image and the
// tooltip again in case it lost only those.
func (t *Tray) fix() {
	if err := shell.ReaddIcons(); err != nil {
		log.Printf("tray: re-adding the icon: %v", err)
	}
	time.Sleep(200 * time.Millisecond) // the message above is asynchronous
	t.mu.Lock()
	defer t.mu.Unlock()
	t.icon.SetIcon(assets.Icon(t.shown))
	t.icon.SetTooltip(t.tooltip)
}

// Update shows a new state.
func (t *Tray) Update(st app.State) {
	t.mu.Lock()
	defer t.mu.Unlock()
	before := t.state
	t.state = st
	if i := iconFor(st); i != t.shown {
		t.shown = i
		t.icon.SetIcon(assets.Icon(i))
	}
	if s := tooltipFor(st); s != t.tooltip {
		t.tooltip = s
		t.icon.SetTooltip(s)
	}
	// Levels change twice a second; the menu shows none of them, and
	// rebuilding it that often would disturb whoever has it open.
	if before.Phase != st.Phase || before.Status != st.Status || before.Update != st.Update || before.Restart != st.Restart {
		t.label()
		t.menu.Update()
	}
}

// Reload rebuilds the menu after the configuration, or its language, changed.
func (t *Tray) Reload() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.build()
	t.menu.Update()
}

func (t *Tray) refreshDevices() {
	devs, err := app.ListDevices()
	if err != nil {
		log.Printf("tray: listing the audio devices: %v", err)
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if slices.Equal(devs.Mics, t.devs.Mics) && slices.Equal(devs.Outputs, t.devs.Outputs) {
		return
	}
	t.devs = devs
	t.build()
	t.menu.Update()
}

// build fills the menu. The caller holds t.mu.
func (t *Tray) build() {
	s := lang.T()
	m := t.menu
	m.Clear()

	t.toggle = m.Add("").OnClick(func(*application.Context) { go t.c.Toggle() })
	t.status = m.Add("").SetEnabled(false)
	m.AddSeparator()
	cfg := t.c.Config()
	t.devices(m.AddSubmenu(s.Tray.MicMenu), t.devs.Mics, cfg.Audio.MicDevice, audio.TrackMe)
	t.devices(m.AddSubmenu(s.Tray.OutMenu), t.devs.Outputs, cfg.Audio.LoopbackDevice, audio.TrackThem)
	m.AddSeparator()
	m.Add(s.UI.TrayOpen).OnClick(func(*application.Context) { go t.show("recordings") })
	m.Add(s.Tray.Settings).OnClick(func(*application.Context) { go t.show("settings") })
	m.Add(s.Tray.OpenNote).OnClick(func(*application.Context) {
		go func() {
			if err := gui.Open(gui.NoteToday(t.c.Config())); err != nil {
				t.c.Report(err)
			}
		}()
	})
	t.update = m.Add("").OnClick(func(*application.Context) {
		go func() {
			if t.c.State().Restart {
				_ = t.c.Restart()
				return
			}
			_ = t.c.Update()
		}()
	})
	m.AddSeparator()
	m.Add(s.Tray.Quit).OnClick(func(*application.Context) { go t.app.Quit() })
	t.label()
}

// label sets the texts that follow the state. The caller holds t.mu.
func (t *Tray) label() {
	s := lang.T()
	toggle, enabled := s.Tray.Start, t.state.Phase == app.Idle
	switch t.state.Phase {
	case app.Recording:
		toggle, enabled = s.Tray.Stop, true
	case app.Processing, app.Installing:
		toggle = s.Tray.Processing
	}
	t.toggle.SetLabel(toggle)
	t.toggle.SetEnabled(enabled)
	t.status.SetLabel(short(t.state.Status, 60))
	switch {
	case t.state.Restart:
		t.update.SetLabel(s.UI.RestartNow)
	case t.state.Update != "":
		t.update.SetLabel(s.UI.UpdateTo + t.state.Update)
	}
	t.update.SetHidden(!t.state.Restart && t.state.Update == "")
}

// devices lists what can be recorded on one side. Changing it works during a
// recording.
func (t *Tray) devices(m *application.Menu, names []string, chosen string, track audio.Track) {
	add := func(label, name string) {
		m.AddRadio(label, name == chosen).OnClick(func(*application.Context) {
			go func() {
				cfg := t.c.Config()
				setDevice(&cfg, track, name)
				if err := t.c.SaveConfig(cfg); err != nil {
					t.c.Report(err)
					t.Reload() // the menu ticked it already
				}
			}()
		})
	}
	add(lang.T().UI.DeviceDefault, "")
	for _, n := range names {
		add(n, n)
	}
	if chosen != "" && !slices.Contains(names, chosen) {
		add(fmt.Sprintf("%s (%s)", chosen, lang.T().UI.DeviceMissing), chosen)
	}
}

func setDevice(cfg *config.Config, track audio.Track, name string) {
	if track == audio.TrackMe {
		cfg.Audio.MicDevice = name
		return
	}
	cfg.Audio.LoopbackDevice = name
}
