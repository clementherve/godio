package autostart

import "testing"

func TestDecide(t *testing.T) {
	const exe = `C:\Users\me\godio-tray.exe`
	for name, tc := range map[string]struct {
		marked          bool
		current         string
		oldBlocked      bool
		write, announce bool
	}{
		"first launch":               {write: true, announce: true},
		"first launch, shortcut off": {oldBlocked: true},
		"already set":                {marked: true, current: command(exe)},
		"already set, other case":    {marked: true, current: `"c:\users\ME\godio-tray.exe" --autostart`},
		"moved":                      {marked: true, current: command(`D:\old\godio-tray.exe`), write: true},
		"turned off, must stay so":   {marked: true},
	} {
		w, a := decide(tc.marked, tc.current, exe, tc.oldBlocked)
		if w != tc.write || a != tc.announce {
			t.Errorf("%s: write %v, announce %v; want %v, %v", name, w, a, tc.write, tc.announce)
		}
	}
}

func TestBlocked(t *testing.T) {
	for want, vs := range map[bool][][]byte{
		false: {nil, {2, 0, 0, 0}, {6, 0}},
		true:  {{3, 0, 0, 0, 1, 2}, {7}},
	} {
		for _, v := range vs {
			if blocked(v) != want {
				t.Errorf("blocked(%v) = %v", v, !want)
			}
		}
	}
}
