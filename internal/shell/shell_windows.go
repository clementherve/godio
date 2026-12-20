package shell

import (
	"errors"
	"path/filepath"
	"strings"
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
	found := false
	eachMain(func(hwnd uintptr, pid uint32) {
		if pid == self {
			found = true
			_, _, _ = postMessage.Call(hwnd, msg, 0, 0)
		}
	})
	if !found {
		return errors.New("main window not found")
	}
	return nil
}

// eachMain visits the main window of every Wails application, ours included.
func eachMain(fn func(hwnd uintptr, pid uint32)) {
	for hwnd := uintptr(0); ; {
		hwnd, _, _ = findWindowEx.Call(0, hwnd, 0, utf16(mainWindow))
		if hwnd == 0 {
			return
		}
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
		fn(hwnd, pid)
	}
}

func quitOthers(limit time.Duration) bool {
	const wmClose = 0x0010
	self := windows.GetCurrentProcessId()
	var procs []windows.Handle
	eachMain(func(hwnd uintptr, pid uint32) {
		if pid == self {
			return
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil {
			return
		}
		if !strings.EqualFold(filepath.Base(imageName(h)), "godio-tray.exe") {
			windows.CloseHandle(h)
			return
		}
		_, _, _ = postMessage.Call(hwnd, wmClose, 0, 0)
		procs = append(procs, h)
	})
	gone := true
	end := time.Now().Add(limit)
	for _, h := range procs {
		left := max(time.Until(end), 0)
		if ev, _ := windows.WaitForSingleObject(h, uint32(left.Milliseconds())); ev != windows.WAIT_OBJECT_0 {
			gone = false
		}
		windows.CloseHandle(h)
	}
	return gone
}

func imageName(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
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
	_, _ = windows.WaitForSingleObject(h, uint32(limit.Milliseconds()))
}
