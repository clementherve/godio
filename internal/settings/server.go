package settings

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net"
	"net/http"
	"runtime"
	"strings"

	"github.com/clementherve/godio/internal/assets"
	"github.com/clementherve/godio/internal/config"
	"github.com/clementherve/godio/internal/lang"
	"github.com/clementherve/godio/internal/winui"
)

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Funcs(template.FuncMap{
	"styleLabel": func(s string) string {
		t := lang.T().Tray
		switch s {
		case assets.StyleBullets:
			return t.StyleBullets
		case assets.StyleDetailed:
			return t.StyleDetailed
		case assets.StyleELI5:
			return t.StyleELI5
		default:
			return t.StyleNormal
		}
	},
	"split": func(err error) []string {
		if err == nil {
			return nil
		}
		return strings.Split(err.Error(), "\n")
	},
}).Parse(pageHTML))

// Server is the settings page, listening on a random loopback port.
//
// Anything on the machine can reach a loopback port, including a web page open
// in the user's browser, so two checks stand in front of every request:
//
//   - the Host header must be the literal address the server listens on, which
//     defeats DNS rebinding (a hostile name re-pointed at 127.0.0.1);
//   - a random token, only ever given out in the URL the page is opened with,
//     must accompany every request, which defeats cross-site form posts.
type Server struct {
	// OnSaved, if set, is called with the configuration just written, so the
	// tray can reload it without the user clicking « Recharger ».
	OnSaved func(config.Config)

	ln    net.Listener
	srv   *http.Server
	token string
}

// Start listens on 127.0.0.1 and serves the page in the background.
func Start(onSaved func(config.Config)) (*Server, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Server{OnSaved: onSaved, ln: ln, token: hex.EncodeToString(buf)}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.guard(s.show))
	mux.HandleFunc("POST /{$}", s.guard(s.save))
	mux.HandleFunc("POST /pick-vault", s.guard(s.pickVault))
	s.srv = &http.Server{Handler: mux}

	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("settings server: %v", err)
		}
	}()
	return s, nil
}

// URL is the address to open, token included.
func (s *Server) URL() string {
	return "http://" + s.ln.Addr().String() + "/?t=" + s.token
}

// Close stops the server.
func (s *Server) Close() error { return s.srv.Close() }

func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Host != s.ln.Addr().String() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		t := r.URL.Query().Get("t")
		if r.Method == http.MethodPost {
			t = r.PostFormValue("t")
		}
		if subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy",
			"default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'")
		h(w, r)
	}
}

// view is what the template renders.
type view struct {
	T         lang.SettingsStrings
	Lang      string
	Token     string
	Cfg       config.Config
	Path      string
	Saved     bool
	Err       error
	CanPick   bool
	Languages []string
	Presets   []string
	Backends  []string
	Styles    []string
}

func (s *Server) render(w http.ResponseWriter, cfg config.Config, saved bool, err error) {
	path, _ := config.Path()
	v := view{
		T:         lang.T().Settings,
		Lang:      string(lang.Current()),
		Token:     s.token,
		Cfg:       cfg,
		Path:      path,
		Saved:     saved,
		Err:       err,
		CanPick:   runtime.GOOS == "windows",
		Languages: Languages,
		Presets:   Presets,
		Backends:  Backends,
		Styles:    assets.Styles,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := page.Execute(w, v); err != nil {
		log.Printf("settings page: %v", err)
	}
}

func (s *Server) show(w http.ResponseWriter, r *http.Request) {
	cfg, _, err := config.Load()
	s.render(w, cfg, false, err)
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	// Start from the file, not from memory: the tray may have changed a device
	// or a style since the page was opened, and those must survive a save.
	cfg, _, err := config.Load()
	if err != nil {
		s.render(w, cfg, false, err)
		return
	}
	if err := Apply(&cfg, r.PostForm); err != nil {
		s.render(w, cfg, false, err)
		return
	}
	if err := cfg.Save(); err != nil {
		s.render(w, cfg, false, err)
		return
	}
	// Reload so the page shows what the next start will see, defaults filled.
	if saved, _, err := config.Load(); err == nil {
		cfg = saved
	}
	lang.Use(lang.Resolve(cfg.Language))
	if s.OnSaved != nil {
		s.OnSaved(cfg)
	}
	s.render(w, cfg, true, nil)
}

// pickVault opens the native folder picker, which a browser cannot do: a file
// input never reveals the full path of what was chosen.
func (s *Server) pickVault(w http.ResponseWriter, r *http.Request) {
	var out struct {
		Path  string `json:"path,omitempty"`
		Error string `json:"error,omitempty"`
	}
	path, err := winui.PickFolder(lang.T().Tray.PickVaultTitle)
	switch {
	case err == nil:
		out.Path = path
	case errors.As(err, new(winui.ErrCancelled)):
	default:
		out.Error = err.Error()
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
