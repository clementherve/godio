package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
	"time"
)

func writeTrack(t *testing.T, dir, name string, samples ...int16) string {
	t.Helper()
	path := filepath.Join(dir, name)
	w, err := CreateWAV(path)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 2*len(samples))
	for i, s := range samples {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(s))
	}
	if _, err := w.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMix(t *testing.T) {
	dir := t.TempDir()
	a := writeTrack(t, dir, "a.wav", 100, 200, 30000)
	// Starts two samples late, and sums past the 16-bit range.
	b := writeTrack(t, dir, "b.wav", 30000, -5)
	m, err := OpenMix(Part{Path: a}, Part{Path: b, Offset: 2 * time.Second / SampleRate}, Part{Path: "missing"})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	got, err := io.ReadAll(m)
	if err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	want.Write(header(8))
	_ = binary.Write(&want, binary.LittleEndian, []int16{100, 200, 32767, -5})
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("mix = %v\nwant  %v", got[44:], want.Bytes()[44:])
	}
	// Any split and any seek must give the same bytes.
	if _, err := m.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if err := iotest.TestReader(m, want.Bytes()); err != nil {
		t.Error(err)
	}
	if _, err := OpenMix(Part{Path: "missing"}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no track at all: %v", err)
	}
}

func TestPeaks(t *testing.T) {
	s := make([]int16, SampleRate*2)
	for i := SampleRate; i < len(s); i++ { // silent, then loud
		s[i] = 20000
	}
	path := writeTrack(t, t.TempDir(), "a.wav", s...)
	p, err := Peaks(Part{Path: path}, 4*time.Second, 4)
	if err != nil {
		t.Fatal(err)
	}
	if p[0] != 0 || p[1] < 0.8 || p[2] != 0 || p[3] != 0 {
		t.Errorf("peaks = %v", p)
	}
}
