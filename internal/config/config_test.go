package config

import "testing"

func TestDurationIsShortAndReadsBack(t *testing.T) {
	for in, want := range map[string]string{
		"5m0s": "5m", "1h0m0s": "1h", "1h30m0s": "1h30m", "30s": "30s", "10m30s": "10m30s",
		"0s": "0s", "1h0m5s": "1h0m5s", "10m": "10m", "100ms": "100ms",
	} {
		var d Duration
		if err := d.UnmarshalText([]byte(in)); err != nil {
			t.Fatal(err)
		}
		if d.String() != want {
			t.Errorf("%s reads %q, want %q", in, d, want)
		}
		back := Duration{}
		if err := back.UnmarshalText([]byte(d.String())); err != nil || back != d {
			t.Errorf("%s does not read back: %v %v", in, back, err)
		}
	}
}
