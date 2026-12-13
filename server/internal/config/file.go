package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// fileConfig is the on-disk form. Pointers distinguish "absent" from a zero
// value, so a file can set just the port and leave the rest to the defaults.
type fileConfig struct {
	Env            *string  `json:"env"`
	HTTPAddr       *string  `json:"addr"`
	LogLevel       *string  `json:"logLevel"`
	DBDriver       *string  `json:"dbDriver"`
	DBDSN          *string  `json:"dbDSN"`
	AutoMigrate    *bool    `json:"autoMigrate"`
	WebDir         *string  `json:"webDir"`
	VoiceDir       *string  `json:"voiceDir"`
	AvatarDir      *string  `json:"avatarDir"`
	Secret         *string  `json:"secret"`
	RateLimit      *int     `json:"rateLimitPerMin"`
	CORSOrigins    []string `json:"corsOrigins"`
	GoogleClientID *string  `json:"googleClientId"`
	Asanak         *struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Source   string `json:"source"`
	} `json:"asanak"`
	Timings *struct {
		TurnSeconds       int  `json:"turnSeconds"`
		BotFill           bool `json:"botFill"`
		ReconnectGraceSec int  `json:"reconnectGraceSeconds"`
	} `json:"timings"`
}

// DefaultFile is what a new install gets. Paths are relative so the package runs
// from any directory it is unpacked into.
const DefaultFile = `{
  "env": "prod",
  "addr": "0.0.0.0:8080",
  "logLevel": "info",
  "dbDriver": "sqlite",
  "dbDSN": "file:data/hokm.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)",
  "autoMigrate": true,
  "webDir": "web",
  "voiceDir": "data/voice",
  "secret": "",
  "rateLimitPerMin": 600,
  "corsOrigins": [],
  "googleClientId": "",
  "asanak": { "username": "ENTER_YOUR_USERNAME", "password": "ENTER_YOUR_PASSWORD", "source": "ENTER_YOUR_SOURCE" },
  "timings": { "turnSeconds": 25, "botFill": true, "reconnectGraceSeconds": 45 }
}
`

// FindFile resolves the config path: an explicit flag wins, then HOKM_CONFIG,
// then hokm.json beside the executable, then the working directory. A path that
// does not exist is not returned, so callers can decide to create it.
func FindFile(explicit string) string {
	if explicit != "" {
		if _, err := os.Stat(explicit); err == nil {
			return explicit
		}
		return ""
	}
	if fromEnv := os.Getenv("HOKM_CONFIG"); fromEnv != "" {
		return fromEnv
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "hokm.json")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	if _, err := os.Stat("hokm.json"); err == nil {
		return "hokm.json"
	}
	return ""
}

// ApplyFile reads a config file into c. A missing file is not an error when the
// path was only a guess; WriteDefault is used to create one on first run.
func (c *Config) ApplyFile(path string) error {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("config: read %s: %w", path, err)
	}

	var f fileConfig
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("config: %s: %w", path, err)
	}

	// The environment is applied first, so it wins: a value it already set is
	// never replaced by the file.
	set := func(dst *string, src *string, env string) {
		if src == nil || *src == "" || envSet(env) {
			return
		}
		*dst = *src
	}
	set(&c.Env, f.Env, "HOKM_ENV")
	set(&c.HTTPAddr, f.HTTPAddr, "HOKM_HTTP_ADDR")
	set(&c.LogLevel, f.LogLevel, "HOKM_LOG_LEVEL")
	set(&c.DBDriver, f.DBDriver, "HOKM_DB_DRIVER")
	set(&c.DBDSN, f.DBDSN, "HOKM_DB_DSN")
	set(&c.WebDir, f.WebDir, "HOKM_WEB_DIR")
	set(&c.VoiceDir, f.VoiceDir, "HOKM_VOICE_DIR")
	set(&c.AvatarDir, f.AvatarDir, "HOKM_AVATAR_DIR")
	set(&c.Secret, f.Secret, "HOKM_SECRET")
	set(&c.GoogleClientID, f.GoogleClientID, "HOKM_GOOGLE_CLIENT_ID")
	if f.AutoMigrate != nil && !envSet("HOKM_AUTO_MIGRATE") {
		c.AutoMigrate = *f.AutoMigrate
	}
	if f.RateLimit != nil && !envSet("HOKM_RATE_LIMIT_PER_MIN") {
		c.RateLimitPerMin = *f.RateLimit
	}
	if len(f.CORSOrigins) > 0 && !envSet("HOKM_CORS_ORIGINS") {
		c.AllowedOrigins = f.CORSOrigins
	}
	if f.Asanak != nil && !envSet("HOKM_ASANAK_USERNAME") && !envSet("ASANAK_USERNAME") {
		if f.Asanak.Username != "" {
			c.AsanakUsername = f.Asanak.Username
		}
		if f.Asanak.Password != "" {
			c.AsanakPassword = f.Asanak.Password
		}
		if f.Asanak.Source != "" {
			c.AsanakSource = f.Asanak.Source
		}
	}
	// Paths in the file are relative to the file, not to whatever directory the
	// process happens to start in. Without this, launching the binary from
	// anywhere else serves no web client at all ("no route for GET /").
	base := filepath.Dir(path)
	c.WebDir = resolvePath(c.WebDir, base)
	c.VoiceDir = resolvePath(c.VoiceDir, base)
	c.AvatarDir = resolvePath(c.AvatarDir, base)
	c.DBDSN = resolveDSN(c.DBDSN, base)
	if c.WebDir == "" {
		if candidate := filepath.Join(base, "web"); dirExists(candidate) {
			c.WebDir = candidate
		}
	}

	if f.Timings != nil {
		if f.Timings.TurnSeconds >= 5 {
			c.TurnSeconds = f.Timings.TurnSeconds
		}
		c.BotFill = f.Timings.BotFill
		if f.Timings.ReconnectGraceSec >= 0 {
			c.ReconnectGrace = f.Timings.ReconnectGraceSec
		}
	}
	return nil
}

func resolvePath(value, base string) string {
	if value == "" || filepath.IsAbs(value) {
		return value
	}
	return filepath.Join(base, value)
}

// resolveDSN makes "file:data/hokm.db?..." absolute, leaving other drivers and
// absolute paths alone.
func resolveDSN(dsn, base string) string {
	const prefix = "file:"
	if !strings.HasPrefix(dsn, prefix) || filepath.IsAbs(strings.TrimPrefix(dsn, prefix)) {
		return dsn
	}
	rest := strings.TrimPrefix(dsn, prefix)
	query := ""
	if i := strings.IndexByte(rest, '?'); i >= 0 {
		rest, query = rest[:i], rest[i:]
	}
	return prefix + filepath.Join(base, rest) + query
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func envSet(name string) bool {
	_, ok := os.LookupEnv(name)
	return ok
}

// WriteDefault creates the file so the first run leaves something to edit.
func WriteDefault(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(DefaultFile), 0o644)
}
