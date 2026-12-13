// Command api is the Hokm platform server: REST, matchmaking, the WebSocket
// gateway and the admin panel all run from this single binary.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"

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
	cfg, err := config.Load()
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
		secret = realtime.RandomSecret()
		logger.Warn("HOKM_SECRET is not set; signing a random secret, sessions end with the process")
	}
	signer := realtime.NewSigner(secret)
	hub := realtime.NewHub(signer, logger)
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
	})
	if cfg.WebDir != "" {
		logger.Info("serving web client", "dir", cfg.WebDir)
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
