package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"time"
)

const bytesPerSample = Channels * BitsPerSample / 8

// Part is one track of a Mix.
type Part struct {
	Path string
	// Offset is how long after the recording's start the track begins.
	Offset time.Duration
}

// Mix plays several tracks as a single WAV file, computed while it is read.
// Both tracks share godio's format, so a seek is arithmetic and an hour of
// audio costs neither memory nor a temporary file.
type Mix struct {
	tracks []mixTrack
	size   int64 // whole file, header included
	pos    int64
}

type mixTrack struct {
	f     *os.File
	start int64 // in bytes of PCM
	n     int64
}

// OpenMix opens the tracks that exist among parts.
func OpenMix(parts ...Part) (*Mix, error) {
	m := &Mix{}
	for _, p := range parts {
		f, err := os.Open(p.Path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			m.Close()
			return nil, err
		}
		fi, err := f.Stat()
		if err != nil {
			f.Close()
			m.Close()
			return nil, err
		}
		t := mixTrack{
			f:     f,
			start: int64(max(p.Offset, 0).Seconds()*SampleRate) * bytesPerSample,
			n:     max(fi.Size()-wavHeaderSize, 0) / bytesPerSample * bytesPerSample,
		}
		m.tracks = append(m.tracks, t)
		m.size = max(m.size, wavHeaderSize+t.start+t.n)
	}
	if len(m.tracks) == 0 {
		return nil, os.ErrNotExist
	}
	return m, nil
}

// Close closes the tracks.
func (m *Mix) Close() error {
	var err error
	for _, t := range m.tracks {
		err = errors.Join(err, t.f.Close())
	}
	return err
}

// Seek implements io.Seeker.
func (m *Mix) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += m.pos
	case io.SeekEnd:
		off += m.size
	}
	if off < 0 {
		return 0, errors.New("negative position")
	}
	m.pos = off
	return off, nil
}

// Read implements io.Reader.
func (m *Mix) Read(p []byte) (int, error) {
	if m.pos >= m.size {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	if m.pos < wavHeaderSize {
		n := copy(p, header(uint32(m.size - wavHeaderSize))[m.pos:])
		m.pos += int64(n)
		return n, nil
	}

	// Work on whole samples, then hand out the bytes asked for.
	at := m.pos - wavHeaderSize
	skip := at % bytesPerSample
	at -= skip
	want := min(int64(len(p))+skip+1, 64<<10, m.size-wavHeaderSize-at) / bytesPerSample * bytesPerSample
	sum := make([]int32, want/bytesPerSample)
	buf := make([]byte, want)
	for _, t := range m.tracks {
		from, to := max(at, t.start), min(at+want, t.start+t.n)
		if from >= to {
			continue
		}
		b := buf[:to-from]
		if _, err := t.f.ReadAt(b, wavHeaderSize+from-t.start); err != nil && err != io.EOF {
			return 0, err
		}
		first := (from - at) / bytesPerSample
		for i := range int64(len(b) / bytesPerSample) {
			sum[first+i] += int32(int16(binary.LittleEndian.Uint16(b[i*2:])))
		}
	}
	for i, v := range sum {
		v = min(max(v, math.MinInt16), math.MaxInt16)
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(int16(v)))
	}
	n := copy(p, buf[skip:])
	m.pos += int64(n)
	return n, nil
}

// Peaks summarises how loud a track is over time, as n values from 0 to 1
// spread over total. It samples the file rather than reading it all, so it
// takes the same time for a long meeting as for a short one.
func Peaks(p Part, total time.Duration, n int) ([]float64, error) {
	m, err := OpenMix(p)
	if err != nil {
		return nil, err
	}
	defer m.Close()
	t := m.tracks[0]

	const probes, probe = 8, 512 // per value, and bytes per probe
	out := make([]float64, n)
	buf := make([]byte, probe)
	span := total.Seconds() * SampleRate * bytesPerSample / float64(n*probes)
	for i := range out {
		for j := range probes {
			at := int64(span*float64(i*probes+j))/bytesPerSample*bytesPerSample - t.start
			if at < 0 || at >= t.n {
				continue
			}
			got, err := t.f.ReadAt(buf, wavHeaderSize+at)
			if err != nil && err != io.EOF {
				return nil, err
			}
			// -60 dBFS and below is silence; speech then fills the height.
			out[i] = max(out[i], min(max((dbfs(buf[:got])+60)/60, 0), 1))
		}
	}
	return out, nil
}
