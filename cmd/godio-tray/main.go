//go:build !linux

// Command godio-tray is the graphical application: the icon in the
// notification area and the window behind it.
//
// It exists as a binary separate from godio.exe so it can be linked into the
// Windows GUI subsystem (-H windowsgui). A GUI-subsystem process started from a
// terminal is not attached to that console, so it shows no console window and
// survives the terminal being closed — neither of which is true of the console
// binary that carries the CLI.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/clementherve/godio/internal/app"
	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/autostart"
	"github.com/clementherve/godio/internal/claudecli"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/gui"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/notify"
	"github.com/clementherve/godio/internal/selfupdate"
	"github.com/clementherve/godio/internal/shell"
	"github.com/clementherve/godio/internal/tray"
)

// version is stamped at build time, exactly as it is for godio.exe: CI passes
// -X main.version=<tag> to both builds, so this variable has to exist here too
// or the tray cannot tell whether it is out of date.
var version = "dev"

// The page, built by `npm run build` in frontend. A checkout that has not run
// it still compiles, with only the placeholder from frontend/public.
//
//go:embed all:frontend/dist
var dist embed.FS

// instanceID names the one instance an account runs.
const instanceID = "io.github.clementherve.godio"

type options struct {
	autostart bool // started by Windows: no window
	settings  bool // open the settings
	quit      bool // only ask the running instance to quit
	waitPID   int  // let this process finish first
}

func main() {
	var o options
	fl := flag.NewFlagSet("godio-tray", flag.ContinueOnError)
	fl.BoolVar(&o.autostart, strings.TrimLeft(autostart.Flag, "-"), false, "started at sign-in: stay in the notification area")
	fl.BoolVar(&o.settings, "settings", false, "open the settings")
	fl.BoolVar(&o.quit, "quit", false, "ask the running godio to save its work and quit")
	fl.IntVar(&o.waitPID, "wait-pid", 0, "wait for this process to end first")
	if err := fl.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if o.quit {
		if !shell.QuitOthers(30 * time.Second) {
			os.Exit(1)
		}
		return
	}

	// A GUI-subsystem binary has no usable stderr: a panic or an error at
	// startup would vanish with no trace. Keep both in a file.
	if f := setupLog(); f != nil {
		defer f.Close()
	}
	log.Printf("godio-tray %s starting, arguments %q", version, os.Args[1:])

	if o.waitPID != 0 {
		shell.WaitExit(o.waitPID, 30*time.Second)
	}
	if err := run(o); err != nil {
		log.Printf("cannot start: %v", err)
		// There is no console to print to, so this has to be a notification.
		notify.New().Failed(err.Error())
		fmt.Fprintln(os.Stderr, lang.T().CLI.ErrorPrefix, err)
		os.Exit(1)
	}
	log.Print("godio-tray ended")
}

// setupLog points the standard logger and Go's crash handler at tray.log. It
// returns nil when the file cannot be opened; logging is not important enough
// to stop the tray.
func setupLog() *os.File {
	dir, err := dataDir()
	if err != nil {
		return nil
	}
	path := filepath.Join(dir, "tray.log")
	if fi, err := os.Stat(path); err == nil && fi.Size() > 2<<20 {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	// SetCrashOutput duplicates the descriptor, so closing f at exit is safe.
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	return f
}

func dataDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "godio")
	return dir, os.MkdirAll(dir, 0o755)
}

func run(o options) error {
	// Before config.Load, so a failure while reading it is already reported in
	// the user's language; Load may rewrite it afterwards with the real value.
	lang.Use(lang.Resolve(config.LanguageSetting()))
	cfg, created, err := config.Load()
	if err != nil {
		return err
	}
	lang.Use(lang.Resolve(cfg.Language))
	data, err := dataDir()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		wails *application.App
		icon  *tray.Tray
		win   *window
		c     *app.Controller
		// started is closed once the interface can be talked to.
		started = make(chan struct{})
		restart atomic.Bool
	)
	ready := func() bool {
		select {
		case <-started:
			return true
		case <-ctx.Done():
			return false
		}
	}

	c, err = app.New(app.Options{
		Config: cfg, Version: version,
		OnState: func(st app.State) {
			if ready() {
				icon.Update(st)
				wails.Event.Emit(gui.EventState, gui.StateOf(st))
			}
		},
		OnSessions: func() {
			if ready() {
				wails.Event.Emit(gui.EventSessions)
			}
		},
		OnConfig: func(config.Config) {
			if ready() {
				icon.Reload()
				wails.Event.Emit(gui.EventConfig)
			}
		},
		OnRestart: func() {
			restart.Store(true)
			wails.Quit()
		},
	})
	if err != nil {
		return err
	}
	svc := gui.New(c)

	page, err := fs.Sub(dist, "frontend/dist")
	if err != nil {
		return err
	}
	// A second godio hands its arguments to the first and ends right here.
	wails = application.New(application.Options{
		Name:     "godio",
		Icon:     assets.AppIcon,
		Services: []application.Service{application.NewService(svc)},
		Assets: application.AssetOptions{
			Handler:        application.BundledAssetFileServer(page),
			Middleware:     svc.Middleware,
			DisableLogging: true,
		},
		Logger:         slog.New(slog.NewTextHandler(log.Writer(), &slog.HandlerOptions{Level: slog.LevelWarn})),
		WarningHandler: logWarning,
		ErrorHandler:   func(err error) { log.Printf("wails: %v", err) },
		OnShutdown: func() {
			log.Print("quitting")
			cancel()
			c.Close()
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID,
			OnSecondInstanceLaunch: func(d application.SecondInstanceData) {
				log.Printf("started again with %q", d.Args)
				switch {
				case slices.Contains(d.Args, autostart.Flag):
				case slices.Contains(d.Args, "--settings"):
					go win.show("settings")
				default:
					go win.show("recordings")
				}
			},
		},
		Mac:     application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true, WebviewUserDataPath: filepath.Join(data, "webview")},
	})
	win = &window{app: wails, svc: svc, notify: notify.New(), ready: ready}
	icon = tray.New(wails, c, win.show)

	// Recording, cleaning and watching for meetings need no interface, so they
	// do not wait for one.
	c.Run()

	// At sign-in Windows may start godio before the taskbar exists. An icon
	// added then is lost, or comes back blank.
	from := time.Now()
	if shell.WaitReady(2 * time.Minute) {
		log.Printf("taskbar ready after %s", time.Since(from).Round(time.Millisecond))
	} else {
		log.Print("no taskbar after 2 minutes; going on without it")
	}

	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		close(started)
		log.Print("interface started")
		icon.Started(ctx)
		if !o.autostart {
			view := "recordings"
			if o.settings || created {
				view = "settings"
			}
			go win.show(view)
		}
	})
	onResume(wails, func() {
		log.Print("woke up")
		icon.Resumed(ctx)
	})
	go housekeeping(cfg, created)

	if err := wails.Run(); err != nil {
		return err
	}
	if restart.Load() {
		return relaunch()
	}
	return nil
}

// housekeeping is what a launch checks without anything waiting for it.
func housekeeping(cfg config.Config, created bool) {
	// A previous update left the binary it replaced behind; this launch is the
	// first moment it can be deleted.
	if dir, err := selfupdate.InstallDir(); err == nil {
		selfupdate.CleanupOld(dir)
	}

	n := notify.New()
	// A local build must not register itself to start at every sign-in.
	if exe, err := os.Executable(); err == nil && !selfupdate.IsDev(version) {
		first, err := autostart.Ensure(exe)
		if err != nil {
			log.Printf("starting with Windows: %v", err)
		}
		if first {
			n.Done(lang.T().UI.AutostartTitle, lang.T().UI.AutostartBody)
		}
	}

	if created {
		return // the settings have just been opened for exactly this
	}
	// Neither stops godio from starting: its settings are where both are fixed.
	if err := cfg.Validate(); err != nil {
		n.Failed(err.Error())
	}
	if err := (claudecli.Runner{Executable: cfg.Claude.Executable}).Check(); err != nil {
		n.Failed(err.Error())
	}
}

// relaunch starts the binary an update has just installed. It is told to wait
// for this process, or it would take it for the running instance and leave.
func relaunch() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return exec.Command(exe, "--wait-pid", strconv.Itoa(os.Getpid())).Start()
}

// logWarning keeps Wails' warnings, except the one tray.heal provokes on
// purpose: re-adding an icon fails precisely when it is already there.
func logWarning(msg string) {
	if strings.Contains(msg, "failed to re-add system tray icon") {
		return
	}
	log.Printf("wails: %s", msg)
}
