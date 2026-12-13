// Package config loads process configuration from the environment. Every value
// has a safe default so `go run ./server/cmd/api` works with no setup.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the whole process configuration.
type Config struct {
	Env         string
	HTTPAddr    string
	LogLevel    string
	DBDriver    string
	DBDSN       string
	AutoMigrate bool
	// WebDir is the built web client. Empty disables static hosting.
	WebDir          string
	AllowedOrigins  []string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownGrace   time.Duration
	RateLimitPerMin int
	// AsanakSMS credentials. Empty means SMS is disabled and login codes are
	// returned in the API response for development.
	AsanakUsername string
	AsanakPassword string
	AsanakSource   string
	// GoogleClientID enables "sign in with Google"; empty disables it.
	GoogleClientID string
	// VoiceDir stores short voice messages; inside the data directory by default.
	VoiceDir string
	// AvatarDir holds uploaded portraits.
	AvatarDir string
	// Match pacing. The defaults are what a real table wants; a config file can
	// change them without a rebuild.
	TurnSeconds    int
	BotFill        bool
	ReconnectGrace int
	// Secret signs session and socket tokens. Empty means "generate one at
	// boot", which is fine for a single dev process but logs everyone out on
	// restart.
	Secret string
}

// DefaultDSN returns the development database. WAL and a busy timeout make the
// SQLite driver usable from a server without spurious "database is locked".
const DefaultDSN = "file:hokm.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"

// Load reads the environment.
func Load() (Config, error) {
	c := Config{
		Env:             getenv("HOKM_ENV", "dev"),
		HTTPAddr:        getenv("HOKM_HTTP_ADDR", ":8080"),
		LogLevel:        getenv("HOKM_LOG_LEVEL", "info"),
		DBDriver:        getenv("HOKM_DB_DRIVER", "sqlite"),
		DBDSN:           getenv("HOKM_DB_DSN", DefaultDSN),
		AutoMigrate:     getbool("HOKM_AUTO_MIGRATE", true),
		WebDir:          getenv("HOKM_WEB_DIR", ""),
		AllowedOrigins:  split(getenv("HOKM_CORS_ORIGINS", "")),
		ReadTimeout:     15 * time.Second,
		WriteTimeout:    30 * time.Second,
		IdleTimeout:     60 * time.Second,
		ShutdownGrace:   15 * time.Second,
		RateLimitPerMin: getint("HOKM_RATE_LIMIT_PER_MIN", 600),
		Secret:          getenv("HOKM_SECRET", ""),
		// Both spellings work: the panel hands out ASANAK_*, while HOKM_* keeps
		// the namespace tidy when several services share a host.
		AsanakUsername: getenvAny("HOKM_ASANAK_USERNAME", "ASANAK_USERNAME"),
		AsanakPassword: getenvAny("HOKM_ASANAK_PASSWORD", "ASANAK_PASSWORD"),
		AsanakSource:   getenvAny("HOKM_ASANAK_SOURCE", "ASANAK_SOURCE"),
		GoogleClientID: getenv("HOKM_GOOGLE_CLIENT_ID", ""),
		VoiceDir:       getenv("HOKM_VOICE_DIR", "data/voice"),
		AvatarDir:      getenv("HOKM_AVATAR_DIR", "data/avatars"),
		TurnSeconds:    getint("HOKM_TURN_SECONDS", 25),
		BotFill:        getbool("HOKM_BOT_FILL", true),
		ReconnectGrace: getint("HOKM_RECONNECT_GRACE", 45),
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c, nil
}

// LoadFrom applies a config file on top of the environment: the environment
// keeps winning, so a systemd unit or a docker run still overrides the file.
func LoadFrom(path string) (Config, error) {
	c, err := Load()
	if err != nil {
		return c, err
	}
	resolved := FindFile(path)
	if err := c.ApplyFile(resolved); err != nil {
		return c, err
	}
	return c, c.Validate()
}

// Validate rejects a configuration the server cannot start with.
func (c Config) Validate() error {
	switch c.DBDriver {
	case "sqlite", "postgres":
	default:
		return fmt.Errorf("config: HOKM_DB_DRIVER must be sqlite or postgres, got %q", c.DBDriver)
	}
	if strings.TrimSpace(c.DBDSN) == "" {
		return fmt.Errorf("config: HOKM_DB_DSN is empty")
	}
	if c.HTTPAddr == "" {
		return fmt.Errorf("config: HOKM_HTTP_ADDR is empty")
	}
	if c.RateLimitPerMin < 0 {
		return fmt.Errorf("config: HOKM_RATE_LIMIT_PER_MIN must not be negative")
	}
	return nil
}

// IsProduction reports whether this is a deployed environment.
func (c Config) IsProduction() bool { return c.Env == "prod" || c.Env == "production" }

// getenvAny returns the first environment variable that is set and non-empty.
func getenvAny(names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getbool(key string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func getint(key string, def int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func split(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
