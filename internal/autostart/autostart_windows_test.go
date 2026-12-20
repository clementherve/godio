package autostart

import "testing"

// TestRegistry runs on the CI machine's own account, and puts it back.
func TestRegistry(t *testing.T) {
	before, err := readString(runKey, name)
	if err != nil {
		t.Fatal(err)
	}
	if before != "" || marked() {
		t.Skip("godio is set up on this account")
	}
	t.Cleanup(func() {
		_ = remove(runKey, name)
		_ = remove(ownKey, marker)
	})

	const exe = `C:\x y\godio-tray.exe`
	if first, err := Ensure(exe); err != nil || !first {
		t.Fatalf("first Ensure = %v, %v", first, err)
	}
	if st, err := Get(); err != nil || !st.Enabled || st.Blocked {
		t.Fatalf("after the first launch: %+v, %v", st, err)
	}
	if v, _ := readString(runKey, name); v != `"C:\x y\godio-tray.exe" --autostart` {
		t.Errorf("Run value = %s", v)
	}
	if err := Set(exe, false); err != nil {
		t.Fatal(err)
	}
	if again, err := Ensure(exe); err != nil || again {
		t.Errorf("Ensure after turning it off = %v, %v", again, err)
	}
	if st, _ := Get(); st.Enabled {
		t.Error("turned back on by itself")
	}
}
