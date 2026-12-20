package gui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/clementherve/godio/internal/app"
	"github.com/clementherve/godio/internal/audio"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/pipeline"
)

func TestAudio(t *testing.T) {
	root := filepath.Join(t.TempDir(), "sessions")
	sess, err := pipeline.NewSession(root, time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local))
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Save(); err != nil {
		t.Fatal(err)
	}
	w, err := audio.CreateWAV(sess.WAV(audio.TrackMe))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, chunk+1000)); err != nil {
		t.Fatal(err)
	}
	w.Close()
	secret := filepath.Join(filepath.Dir(root), "secret.wav")
	if err := os.WriteFile(secret, make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := app.New(app.Options{Config: config.Default(), Root: root})
	if err != nil {
		t.Fatal(err)
	}
	h := New(c).Middleware(http.NotFoundHandler())
	get := func(path, rng string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = path
		if rng != "" {
			r.Header.Set("Range", rng)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	good := AudioPath + sess.ID() + ".wav"
	if rec := get(good, "bytes=0-"); rec.Code != 206 || rec.Body.Len() != chunk {
		t.Errorf("open range: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if rec := get(good, "bytes="+strconv.Itoa(chunk)+"-"); rec.Code != 206 || rec.Body.Len() != 1044 {
		t.Errorf("last range: %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if rec := get(good, "bytes=10-19"); rec.Body.Len() != 10 {
		t.Errorf("small range: %d bytes", rec.Body.Len())
	}
	for _, bad := range []string{
		AudioPath + "../secret.wav", AudioPath + sess.ID(), AudioPath + ".wav",
		AudioPath + sess.ID() + "/../../secret.wav", AudioPath + `..\secret.wav`,
		AudioPath + "2020-01-01_000000.wav",
	} {
		if rec := get(bad, ""); rec.Code != 404 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	if rec := get("/", ""); rec.Header().Get("Content-Security-Policy") == "" {
		t.Error("the page has no content security policy")
	}
}
