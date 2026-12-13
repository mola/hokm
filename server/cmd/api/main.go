// Command api is the Hokm platform server: REST, matchmaking, the WebSocket
// gateway and the admin panel all run from this single binary.
package main

import (
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"hokm/server/internal/config"
	"hokm/server/internal/httpapi"
	"hokm/server/internal/realtime"
	"hokm/server/internal/sms"
	"hokm/server/internal/store"
)

var (
	version   = "dev"
	buildTime = "unknown"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited", "error", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "path to hokm.json (default: beside the executable)")
	writeConfig := flag.String("write-config", "", "write a default config file to this path and exit")
	printConfig := flag.Bool("print-config", false, "print the default config and exit")
	flag.Parse()

	if *printConfig {
		fmt.Print(config.DefaultFile)
		return nil
	}
	if *writeConfig != "" {
		if err := config.WriteDefault(*writeConfig); err != nil {
			return err
		}
		fmt.Println("wrote", *writeConfig)
		return nil
	}
	if resolved := config.FindFile(*configPath); resolved != "" {
		slog.Info("config file", "path", resolved)
	} else if *configPath != "" {
		// Explicitly pointed at a file that does not exist yet: write the
		// default one there, so a first run leaves something to edit.
		if err := config.WriteDefault(*configPath); err != nil {
			return err
		}
		slog.Info("config file created", "path", *configPath)
	} else if *configPath == "" {
		// First run: leave something to edit next time.
		if exe, err := os.Executable(); err == nil {
			_ = config.WriteDefault(filepath.Join(filepath.Dir(exe), "hokm.json"))
		}
	}

	cfg, err := config.LoadFrom(*configPath)
	if err != nil {
		return err
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))
	slog.SetDefault(logger)

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return err
	}
	if cfg.AutoMigrate {
		if err := store.Migrate(db); err != nil {
			return err
		}
		logger.Info("schema migrated", "driver", cfg.DBDriver)
	}

	secret := []byte(cfg.Secret)
	if len(secret) == 0 {
		// A random secret per boot logs everyone out and, worse, invalidates a
		// socket ticket that was handed out moments before a restart. Keep one
		// beside the database instead.
		persisted, path, err := loadOrCreateSecret(cfg.VoiceDir)
		if err != nil {
			logger.Warn("cannot persist the signing secret", "err", err)
			secret = realtime.RandomSecret()
		} else {
			secret = persisted
			logger.Info("signing secret", "file", path)
		}
	}
	signer := realtime.NewSigner(secret)
	hub := realtime.NewHub(signer, logger)
	// Pacing comes from the config file too, so a table can be tuned without a
	// rebuild: how long a player may think, bot delays, reconnect grace.
	botFill := time.Hour
	if cfg.BotFill {
		botFill = 20 * time.Second
	}
	hub.SetTimings(botFill, time.Duration(cfg.TurnSeconds)*time.Second,
		900*time.Millisecond, 1600*time.Millisecond, 1100*time.Millisecond)
	hub.SetReconnectGrace(time.Duration(cfg.ReconnectGrace) * time.Second)
	defer hub.Close()
	hub.AvatarOf = func(userID string) string {
		var u store.User
		if err := db.First(&u, "id = ?", userID).Error; err != nil {
			return ""
		}
		return u.Avatar
	}
	hub.SaveAvatar = func(userID, avatar string) error {
		return store.SetAvatar(db, userID, avatar)
	}
	hub.NameOf = func(userID string) string {
		var u store.User
		if err := db.First(&u, "id = ?", userID).Error; err != nil {
			return ""
		}
		return u.DisplayName
	}
	hub.SaveName = func(userID, name string) error {
		return db.Model(&store.User{}).Where("id = ?", userID).
			Update("display_name", name).Error
	}

	smsSender := sms.NewAsanak(cfg.AsanakUsername, cfg.AsanakPassword, cfg.AsanakSource)
	if smsSender == nil {
		logger.Warn("Asanak SMS is not configured; login codes will be returned by the API")
	}
	if cfg.GoogleClientID == "" {
		logger.Warn("HOKM_GOOGLE_CLIENT_ID is not set; Google sign-in is disabled")
	}

	handler := httpapi.New(httpapi.Deps{
		DB:              db,
		Logger:          logger,
		AllowedOrigins:  cfg.AllowedOrigins,
		RateLimitPerMin: cfg.RateLimitPerMin,
		Version:         version,
		BuildTime:       buildTime,
		WebDir:          cfg.WebDir,
		Signer:          signer,
		Hub:             hub,
		SMS:             smsSender,
		GoogleClientID:  cfg.GoogleClientID,
		VerifyGoogle:    httpapi.GoogleVerifierFunc,
		VoiceDir:        cfg.VoiceDir,
		AvatarDir:       cfg.AvatarDir,
	})
	if cfg.WebDir != "" {
		logger.Info("serving web client", "dir", cfg.WebDir)
		if _, err := os.Stat(filepath.Join(cfg.WebDir, "index.html")); err != nil {
			logger.Warn("no index.html there: GET / will answer 404",
				"dir", cfg.WebDir)
		}
	}

	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
		logger.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// loadOrCreateSecret keeps the signing secret across restarts, in the data
// folder next to the voice clips. Without it a restart invalidates every
// socket ticket and session handed out a moment earlier.
func loadOrCreateSecret(near string) ([]byte, string, error) {
	dir := filepath.Dir(near)
	if dir == "." || dir == "" {
		dir = "data"
	}
	path := filepath.Join(dir, "secret")
	if raw, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(raw))) >= 32 {
		return []byte(strings.TrimSpace(string(raw))), path, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, path, err
	}
	value := hex.EncodeToString(realtime.RandomSecret())
	if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
		return nil, path, err
	}
	return []byte(value), path, nil
}

func logLevel(v string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}
