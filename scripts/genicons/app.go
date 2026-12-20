package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
)

// The application icon: the two sides of a conversation, one above the other,
// in the colours the window gives them.
var (
	tile      = color.NRGBA{0x16, 0x2B, 0x40, 0xFF}
	voiceMe   = color.NRGBA{0x35, 0xC2, 0xAE, 0xFF}
	voiceThem = color.NRGBA{0xA0, 0x8C, 0xF5, 0xFF}
)

func writeAppIcon() {
	var imgs [][]byte
	sizes := []int{16, 24, 32, 48, 64, 256}
	for _, n := range sizes {
		var buf bytes.Buffer
		if err := png.Encode(&buf, drawApp(n)); err != nil {
			panic(err)
		}
		imgs = append(imgs, buf.Bytes())
	}
	write(filepath.Join("internal", "assets", "icons", "app.png"), imgs[len(imgs)-1])

	// An ICO file: a directory of 16-byte entries, then the PNGs.
	var out bytes.Buffer
	le := func(v any) { _ = binary.Write(&out, binary.LittleEndian, v) }
	le([]uint16{0, 1, uint16(len(imgs))})
	at := 6 + 16*len(imgs)
	for i, b := range imgs {
		side := uint8(sizes[i] % 256) // 0 stands for 256
		out.Write([]byte{side, side, 0, 0})
		le([]uint16{1, 32})
		le([]uint32{uint32(len(b)), uint32(at)})
		at += len(b)
	}
	for _, b := range imgs {
		out.Write(b)
	}
	write(filepath.Join("packaging", "windows", "godio.ico"), out.Bytes())
}

// bar is a rounded rectangle on a 64-unit canvas.
type bar struct {
	x0, y0, x1, y1, r float64
	c                 color.NRGBA
}

func drawApp(n int) *image.NRGBA {
	shapes := []bar{{2, 2, 62, 62, 14, tile}}
	// One side talks, then the other: the lanes answer each other.
	me, them := []float64{6, 16, 10, 4, 3}, []float64{3, 4, 9, 16, 7}
	if n <= 24 { // five bars would blur together
		me, them = []float64{16, 8, 4}, []float64{4, 8, 16}
	}
	step := 44 / float64(len(me))
	for i := range me {
		x := 10 + step*(float64(i)+0.5)
		w := step * 0.34
		shapes = append(shapes,
			bar{x - w, 21 - me[i]/2 - w/2, x + w, 21 + me[i]/2 + w/2, w, voiceMe},
			bar{x - w, 43 - them[i]/2 - w/2, x + w, 43 + them[i]/2 + w/2, w, voiceThem})
	}

	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	const sub = 4 // samples per axis and pixel
	scale := 64 / float64(n*sub)
	for y := range n {
		for x := range n {
			var r, g, b, a float64
			for i := range sub * sub {
				px := (float64(x*sub+i%sub) + 0.5) * scale
				py := (float64(y*sub+i/sub) + 0.5) * scale
				for j := len(shapes) - 1; j >= 0; j-- {
					if s := shapes[j]; s.contains(px, py) {
						r, g, b, a = r+float64(s.c.R), g+float64(s.c.G), b+float64(s.c.B), a+1
						break
					}
				}
			}
			if a > 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a * 255 / (sub * sub))})
			}
		}
	}
	return img
}

func (s bar) contains(x, y float64) bool {
	r := min(s.r, (s.x1-s.x0)/2, (s.y1-s.y0)/2)
	dx := max(s.x0+r-x, x-(s.x1-r), 0)
	dy := max(s.y0+r-y, y-(s.y1-r), 0)
	return math.Hypot(dx, dy) <= r
}
