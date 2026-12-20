package shell

import (
	"errors"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	findWindow        = user32.NewProc("FindWindowW")
	findWindowEx      = user32.NewProc("FindWindowExW")
	registerWindowMsg = user32.NewProc("RegisterWindowMessageW")
	postMessage       = user32.NewProc("PostMessageW")
)

func utf16(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func trayReady() bool {
	tray, _, _ := findWindow.Call(utf16("Shell_TrayWnd"), 0)
	if tray == 0 {
		return false
	}
	// The notification area is a child created after the taskbar itself.
	area, _, _ := findWindowEx.Call(tray, 0, utf16("TrayNotifyWnd"), 0)
	return area != 0
}

// mainWindow is the title of the hidden top-level window Wails receives
// broadcasts on.
const mainWindow = "__wails_hidden_mainthread"

func readdIcons() error {
	msg, _, err := registerWindowMsg.Call(utf16("TaskbarCreated"))
	if msg == 0 {
		return err
	}
	self := windows.GetCurrentProcessId()
	// Other Wails applications have a window of the same title.
	for hwnd := uintptr(0); ; {
		hwnd, _, _ = findWindowEx.Call(0, hwnd, 0, utf16(mainWindow))
		if hwnd == 0 {
			return errors.New("main window not found")
		}
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
		if pid != self {
			continue
		}
		if ok, _, err := postMessage.Call(hwnd, msg, 0, 0); ok == 0 {
			return err
		}
		return nil
	}
}

// webViewClient is the id of the WebView2 runtime in Microsoft's updater:
// https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution
const webViewClient = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

func webViewVersion() string {
	for _, at := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + webViewClient},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + webViewClient},
		{registry.CURRENT_USER, `Software\` + webViewClient},
	} {
		k, err := registry.OpenKey(at.root, at.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		v, _, err := k.GetStringValue("pv")
		k.Close()
		if err == nil && v != "" && v != "0.0.0.0" {
			return v
		}
	}
	return ""
}

func waitExit(pid int, limit time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return // already gone
	}
	defer windows.CloseHandle(h)
	_, _ = syscall.WaitForSingleObject(syscall.Handle(h), uint32(limit.Milliseconds()))
}
