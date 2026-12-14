// Package httpapi wires routes onto the HTTP conventions in httpx. It owns no
// business logic: handlers validate, call a service, and translate errors.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hokm/engine"
	"hokm/server/internal/httpx"
	"hokm/server/internal/realtime"
	"hokm/server/internal/sms"
	"hokm/server/internal/store"
)

// Deps is everything the HTTP layer needs. It grows as features land; nothing
// here reaches into globals, which keeps handlers testable.
type Deps struct {
	DB              *gorm.DB
	Logger          *slog.Logger
	AllowedOrigins  []string
	RateLimitPerMin int
	Version         string
	BuildTime       string
	WebDir          string
	Signer          *realtime.Signer
	Hub             *realtime.Hub
	SMS             sms.Sender
	GoogleClientID  string
	// VoiceDir is where uploaded clips are written; empty means a temp dir.
	VoiceDir     string
	AvatarDir    string
	VerifyGoogle GoogleVerifier
}

// cors answers preflight requests and lets a web client served from another
// origin (a dev server, a second port) reach the API. Same-origin needs none of
// this, but the browser will not send a JSON POST without it.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// New builds the root handler.
func New(d Deps) http.Handler {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}

	r := chi.NewRouter()
	r.Use(cors)
	r.Use(
		httpx.RequestID,
		httpx.Recover(logger),
		httpx.AccessLog(logger),
		httpx.CORS(d.AllowedOrigins),
		httpx.RateLimit(d.RateLimitPerMin),
	)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Get("/readyz", readiness(d.DB))
	r.Get("/v1/games", games)
	r.Get("/v1/store/card-themes", cardThemesHandler)
	r.Post("/v1/voice", d.requireUser(d.voiceUpload))
	r.Post("/v1/avatar", d.avatarUpload)
	r.Get("/v1/avatar/{id}", d.avatarGet)
	r.Get("/v1/voice/{id}", d.voiceGet)
	r.Post("/v1/engine", engineHandler)
	if d.Signer != nil {
		r.Post("/v1/auth/guest", d.guestHandler)
		r.Post("/v1/realtime/handshake", d.handshakeHandler)
		r.Post("/v1/auth/otp/request", d.otpRequestHandler)
		r.Post("/v1/auth/otp/verify", d.otpVerifyHandler)
		r.Post("/v1/auth/google", d.googleHandler)
		r.Get("/v1/auth/providers", d.providersHandler)
		r.Post("/v1/auth/avatar", d.setAvatarHandler)
		r.Post("/v1/auth/name", d.setDisplayNameHandler)
		r.Post("/v1/realtime/ticket", ticketHandler(d.Signer))
	}

	// Account-scoped routes: the token carries a user id.
	r.Get("/v1/me", d.requireUser(d.meHandler))
	r.Get("/v1/friends", d.requireUser(d.friendsHandler))
	r.Post("/v1/friends/requests", d.requireUser(d.requestFriendHandler))
	r.Post("/v1/friends/requests/{id}/accept", d.requireUser(d.acceptFriendHandler))
	r.Post("/v1/friends/requests/{id}/decline", d.requireUser(d.declineFriendHandler))
	r.Delete("/v1/friends/{id}", d.requireUser(d.removeFriendHandler))

	r.Get("/v1/tournaments", d.requireUser(d.listTournamentsHandler))
	r.Post("/v1/tournaments", d.requireUser(d.createTournamentHandler))
	r.Post("/v1/tournaments/{id}/register", d.requireUser(d.registerTournamentHandler))
	r.Delete("/v1/tournaments/{id}/register", d.requireUser(d.unregisterTournamentHandler))
	if d.Hub != nil {
		r.Get("/v1/ws", d.Hub.ServeWS)
	}
	r.Get("/v1/version", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{
			"version":   d.Version,
			"buildTime": d.BuildTime,
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if webFallback(d.WebDir, w, r) {
			return
		}
		httpx.Error(w, r, http.StatusNotFound, "not_found", "no route for "+r.Method+" "+r.URL.Path)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, http.StatusMethodNotAllowed, "method_not_allowed", r.Method+" is not allowed here")
	})
	return r
}

// readiness fails when the database is unreachable, so a load balancer stops
// sending traffic before users see errors.
func readiness(db *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if db == nil {
			httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "not configured"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		done := make(chan error, 1)
		go func() { done <- store.Ping(db) }()
		select {
		case err := <-done:
			if err != nil {
				httpx.Error(w, r, http.StatusServiceUnavailable, "db_unavailable", "database is not reachable")
				return
			}
		case <-ctx.Done():
			httpx.Error(w, r, http.StatusServiceUnavailable, "db_timeout", "database did not answer in time")
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// games exposes the engine registry, which is how a client discovers that a
// second game (Shelem, then Pasur) is available without shipping a new build.
func games(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"games": engine.IDs()})
}
