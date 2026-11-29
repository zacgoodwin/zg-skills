package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Config is stored as config.json in the data directory
// (%APPDATA%\Deskboard on Windows).
type Config struct {
	// BaseURL is the plMail server, e.g. https://zmail.zoph.net
	BaseURL string `json:"baseUrl"`
	// Token is a plMail app password (Settings -> App passwords).
	Token string `json:"token"`
	// Port the helper listens on, 127.0.0.1 only.
	Port int `json:"port"`
	// Key is a random secret shared with the wallpaper page so other
	// local web pages cannot read mail through the helper.
	Key string `json:"key"`
	// RefreshSeconds between plMail syncs. Minimum 30.
	RefreshSeconds int `json:"refreshSeconds"`
	// MailPerAccount is how many conversations to list per inbox.
	MailPerAccount int `json:"mailPerAccount"`
	// DaysAhead is how many days after today the agenda covers.
	DaysAhead int `json:"daysAhead"`
	// AssignmentCalendars is a case-insensitive regexp matched against
	// calendar names. Events in matching calendars are drawn as assignments.
	AssignmentCalendars string `json:"assignmentCalendars"`
	// HideCalendars lists calendar names to leave off the wallpaper.
	HideCalendars []string `json:"hideCalendars"`
	// AccountLabels maps a mail address to the heading shown above its list.
	AccountLabels map[string]string `json:"accountLabels"`
}

const defaultPort = 47800

func (c *Config) applyDefaults() {
	if c.Port == 0 {
		c.Port = defaultPort
	}
	if c.RefreshSeconds < 30 {
		c.RefreshSeconds = 120
	}
	if c.MailPerAccount <= 0 {
		c.MailPerAccount = 5
	}
	if c.DaysAhead <= 0 {
		c.DaysAhead = 7
	}
	if c.AssignmentCalendars == "" {
		c.AssignmentCalendars = "canvas|assignment|homework"
	}
	if c.Key == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		c.Key = hex.EncodeToString(b)
	}
}

func (c Config) configured() bool { return c.BaseURL != "" && c.Token != "" }

type store struct {
	mu  sync.Mutex
	dir string
	cfg Config
}

func dataDir() string {
	if d := os.Getenv("DESKBOARD_DATA"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "Deskboard")
}

func openStore(dir string) (*store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &store{dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err == nil {
		if err := json.Unmarshal(b, &s.cfg); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	s.cfg.applyDefaults()
	return s, s.saveLocked()
}

func (s *store) get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *store) update(fn func(*Config)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.cfg)
	s.cfg.applyDefaults()
	return s.saveLocked()
}

func (s *store) saveLocked() error {
	b, _ := json.MarshalIndent(s.cfg, "", "  ")
	return os.WriteFile(filepath.Join(s.dir, "config.json"), b, 0o600)
}
