package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

//go:embed wallpaper/index.html wallpaper/style.css wallpaper/app.js wallpaper/project.json web
var assets embed.FS

type app struct {
	store *store
	demo  bool

	mu    sync.RWMutex
	state *State

	refresh chan struct{}
}

func newApp(s *store, demo bool) *app {
	a := &app{store: s, demo: demo, refresh: make(chan struct{}, 1)}
	a.state = &State{Configured: s.get().configured() || demo, Mail: []MailAccount{}, Events: []Event{}, Calendars: []Calendar{}, DaysAhead: s.get().DaysAhead}
	// Show the last known picture until the first sync lands.
	if b, err := os.ReadFile(filepath.Join(s.dir, "state.json")); err == nil && !demo {
		var cached State
		if json.Unmarshal(b, &cached) == nil && s.get().configured() {
			a.state = &cached
		}
	}
	return a
}

func (a *app) snapshot() State {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return *a.state
}

func (a *app) syncOnce(ctx context.Context) {
	cfg := a.store.get()
	now := time.Now()
	if a.demo {
		a.mu.Lock()
		a.state = demoState(now, cfg.DaysAhead)
		a.mu.Unlock()
		return
	}
	if !cfg.configured() {
		a.mu.Lock()
		a.state = &State{Configured: false, Mail: []MailAccount{}, Events: []Event{}, Calendars: []Calendar{}, DaysAhead: cfg.DaysAhead}
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	st, err := fetchState(ctx, cfg, now)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err != nil {
		// Keep what was on screen and say why it is not fresh.
		log.Printf("sync failed: %v", err)
		keep := *a.state
		keep.Configured = true
		keep.Error = friendly(err)
		a.state = &keep
		return
	}
	a.state = st
	if b, err := json.Marshal(st); err == nil {
		_ = os.WriteFile(filepath.Join(a.store.dir, "state.json"), b, 0o600)
	}
}

func friendly(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "no such host") || strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "network is unreachable") {
		return "Can't reach plMail. Showing the last sync."
	}
	return msg
}

func (a *app) loop(ctx context.Context) {
	for {
		a.syncOnce(ctx)
		wait := time.Duration(a.store.get().RefreshSeconds) * time.Second
		select {
		case <-ctx.Done():
			return
		case <-a.refresh:
		case <-time.After(wait):
		}
	}
}

func (a *app) kick() {
	select {
	case a.refresh <- struct{}{}:
	default:
	}
}

func (a *app) localBase() string { return fmt.Sprintf("http://127.0.0.1:%d", a.store.get().Port) }

func (a *app) bootScript() string {
	b, _ := json.Marshal(map[string]string{"base": a.localBase(), "key": a.store.get().Key})
	return "window.DESKBOARD = " + string(b) + ";"
}

// writeLocalJS drops the port and key beside an on-disk copy of the
// wallpaper, which is how the file:// page Wallpaper Engine loads finds
// the helper.
func (a *app) writeLocalJS(dir string) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "local.js"), []byte(a.bootScript()+"\n"), 0o600); err != nil {
		log.Printf("could not write local.js: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

var (
	idRe = regexp.MustCompile(`^\d{1,18}$`)
)

func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	wall, _ := fs.Sub(assets, "wallpaper")

	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, err := assets.ReadFile(name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			// Inline, never as a script URL: a script URL could be
			// included by any web page, an HTML body cannot be read by one.
			html := strings.Replace(string(b), `<script src="local.js"></script>`, "<script>"+a.bootScript()+"</script>", 1)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Frame-Options", "DENY")
			_, _ = w.Write([]byte(html))
		}
	}
	mux.HandleFunc("GET /{$}", page("wallpaper/index.html"))
	mux.HandleFunc("GET /index.html", page("wallpaper/index.html"))
	mux.HandleFunc("GET /quick-add", page("web/quickadd.html"))
	mux.HandleFunc("GET /setup", page("web/setup.html"))
	mux.HandleFunc("GET /local.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
	})
	mux.HandleFunc("GET /form.css", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "web/form.css")
	})
	mux.Handle("GET /", http.FileServerFS(wall))

	api := func(fn http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("X-Deskboard-Key")
			if subtle.ConstantTimeCompare([]byte(key), []byte(a.store.get().Key)) != 1 {
				fail(w, http.StatusForbidden, "bad key")
				return
			}
			fn(w, r)
		}
	}

	mux.HandleFunc("GET /api/state", api(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.snapshot())
	}))

	mux.HandleFunc("POST /api/refresh", api(func(w http.ResponseWriter, r *http.Request) {
		a.kick()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("POST /api/open", api(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
			Date string `json:"date"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "bad request")
			return
		}
		target, appWindow, err := a.target(in.Kind, in.ID, in.Date)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		if appWindow {
			err = openAppWindow(target, 460, 640)
		} else {
			err = openURL(target)
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"opened": target})
	}))

	mux.HandleFunc("POST /api/events", api(func(w http.ResponseWriter, r *http.Request) {
		var in NewEvent
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "bad request")
			return
		}
		if a.demo {
			if _, err := in.jscalendar(); err != nil {
				fail(w, http.StatusBadRequest, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
			return
		}
		if err := createEvent(r.Context(), a.store.get(), in); err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		a.kick()
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	mux.HandleFunc("GET /api/setup", api(func(w http.ResponseWriter, r *http.Request) {
		cfg := a.store.get()
		writeJSON(w, http.StatusOK, map[string]any{"baseUrl": cfg.BaseURL, "hasToken": cfg.Token != "", "demo": a.demo})
	}))

	mux.HandleFunc("POST /api/setup", api(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			BaseURL string `json:"baseUrl"`
			Token   string `json:"token"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "bad request")
			return
		}
		base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
		if base != "" && !strings.Contains(base, "://") {
			base = "https://" + base
		}
		u, err := url.Parse(base)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			fail(w, http.StatusBadRequest, "Enter the plMail address, like https://zmail.zoph.net")
			return
		}
		token := strings.TrimSpace(in.Token)
		if token == "" {
			token = a.store.get().Token // keep the saved one when only the address changes
		}
		if token == "" {
			fail(w, http.StatusBadRequest, "Paste the app password from plMail.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		sess, err := newJMAPClient(base, token).session(ctx)
		if err != nil {
			fail(w, http.StatusBadRequest, friendlySetup(err))
			return
		}
		if err := a.store.update(func(c *Config) { c.BaseURL, c.Token = base, token }); err != nil {
			fail(w, http.StatusInternalServerError, err.Error())
			return
		}
		names := []string{}
		for _, acc := range sess.Accounts {
			names = append(names, acc.Name)
		}
		a.kick()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "accounts": names, "calendar": sess.PrimaryAccounts[capCalendars] != ""})
	}))

	return a.guard(mux)
}

func friendlySetup(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "no such host") || strings.Contains(msg, "connection refused") || strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded") {
		return "Can't reach that address. Check it opens in the browser on this PC."
	}
	return msg
}

// target turns a click into the URL to open. The wallpaper never supplies a
// URL itself, so the helper cannot be used to launch arbitrary addresses.
func (a *app) target(kind, id, date string) (string, bool, error) {
	switch kind {
	case "quickadd":
		return a.localBase() + "/quick-add", true, nil
	case "setup":
		return a.localBase() + "/setup", false, nil
	}
	base := a.store.get().BaseURL
	if base == "" {
		if a.demo {
			base = "https://plmail.invalid"
		} else {
			return "", false, fmt.Errorf("plMail is not set up yet")
		}
	}
	switch kind {
	case "thread":
		if !idRe.MatchString(id) {
			return "", false, fmt.Errorf("bad id")
		}
		return base + "/mail/thread/" + id, false, nil
	case "account":
		if !idRe.MatchString(id) {
			return "", false, fmt.Errorf("bad id")
		}
		return base + "/mail/account/" + id, false, nil
	case "compose":
		return base + "/compose/new", false, nil
	case "calendar":
		return base + "/calendar", false, nil
	case "day":
		if _, err := time.Parse("2006-01-02", date); err != nil || !dateRe.MatchString(date) {
			return "", false, fmt.Errorf("bad date")
		}
		return base + "/calendar/day/" + date, false, nil
	}
	return "", false, fmt.Errorf("unknown kind")
}

// guard refuses requests that did not come for this loopback address
// (DNS rebinding) and answers CORS preflights for the file:// wallpaper.
func (a *app) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		port := a.store.get().Port
		if r.Host != fmt.Sprintf("127.0.0.1:%d", port) && r.Host != fmt.Sprintf("localhost:%d", port) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// Safe with any origin: every API call needs the key, which
			// only the wallpaper and the helper's own pages hold.
			w.Header().Set("Access-Control-Allow-Origin", "*")
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Headers", "X-Deskboard-Key, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
