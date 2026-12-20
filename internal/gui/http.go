package gui

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/clementherve/godio/internal/audio"
)

// AudioPath is where recordings are played from: /audio/<id>.wav, with one
// ?track= per side to hear, or none for both.
const AudioPath = "/audio/"

// policy keeps the page to itself: no script but its own, and nothing loaded
// from or sent to the network. Notes are written by a model from what people
// said, so they must be able to contain anything without consequence.
const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; font-src 'self'; media-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// Middleware serves the recordings and protects the page.
//
//wails:ignore
func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, AudioPath) {
			s.serveAudio(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Service) serveAudio(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, AudioPath), ".wav")
	if !ok {
		http.NotFound(w, r)
		return
	}
	sess, err := s.c.Session(id) // refuses anything but a session id
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var parts []audio.Part
	for _, t := range tracks(r.URL.Query()["track"]) {
		parts = append(parts, part(sess, t))
	}
	mix, err := audio.OpenMix(parts...)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer mix.Close()
	if v := r.Header.Get("Range"); v != "" {
		r.Header.Set("Range", capRange(v))
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "", time.Time{}, mix)
}

// chunk bounds one answer. The web view holds each in memory, and a player
// asks for "everything from here" when an hour weighs 115 MB; given less, it
// plays it and asks for the rest.
const chunk = 4 << 20

func capRange(v string) string {
	from, ok := strings.CutPrefix(v, "bytes=")
	if !ok {
		return v
	}
	from, to, ok := strings.Cut(from, "-")
	start, err := strconv.ParseInt(from, 10, 64)
	if !ok || err != nil || start < 0 {
		return v // a suffix or several ranges: ServeContent knows better
	}
	if end, err := strconv.ParseInt(to, 10, 64); to != "" && (err != nil || end-start < chunk) {
		return v
	}
	return fmt.Sprintf("bytes=%d-%d", start, start+chunk-1)
}
