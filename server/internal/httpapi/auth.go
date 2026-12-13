package httpapi

import (
	"net/http"
	"strings"
	"time"

	"hokm/server/internal/httpx"
	"hokm/server/internal/realtime"
	"hokm/server/internal/store"
)

// guestHandler issues a signed session for a device and creates the account
// behind it. It is the seam where phone OTP and Google will plug in; everything
// downstream only needs a user id.
func (d Deps) guestHandler(w http.ResponseWriter, r *http.Request) {
	if d.Signer == nil || d.DB == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	{
		var req struct {
			DeviceID string `json:"deviceId"`
		}
		if err := httpx.DecodeJSON(r, &req, 8<<10); err != nil {
			httpx.FromError(w, r, err)
			return
		}
		if len(strings.TrimSpace(req.DeviceID)) < 8 {
			httpx.Error(w, r, http.StatusBadRequest, "bad_device", "deviceId must be at least 8 characters")
			return
		}

		sub := realtime.GuestSubject(req.DeviceID)
		user, err := store.EnsureGuestUser(d.DB, sub)
		if err != nil {
			httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot create the account")
			return
		}
		token := d.Signer.Sign(user.ID, realtime.TokenAccess, 24*time.Hour, "")
		httpx.JSON(w, http.StatusOK, map[string]any{
			"userId":      user.ID,
			"displayName": user.DisplayName,
			"friendCode":  user.FriendCode,
			"avatar":      user.Avatar,
			"accessToken": token,
			"expiresIn":   86400,
		})
	}
}

// handshakeHandler does guest login and the socket ticket in one round trip.
// The app used to make two requests before it could even connect, and with no
// timeout a wrong host name meant a very long wait followed by a vague failure.
func (d Deps) handshakeHandler(w http.ResponseWriter, r *http.Request) {
	if d.Signer == nil || d.DB == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	var req struct {
		DeviceID string `json:"deviceId"`
	}
	if err := httpx.DecodeJSON(r, &req, 8<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	if len(strings.TrimSpace(req.DeviceID)) < 8 {
		httpx.Error(w, r, http.StatusBadRequest, "bad_device", "deviceId must be at least 8 characters")
		return
	}

	// A logged-in client keeps its account; a guest is created on the spot.
	var user *store.User
	raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if raw != "" {
		if claims, err := d.Signer.Verify(raw, realtime.TokenAccess); err == nil {
			var u store.User
			if err := d.DB.First(&u, "id = ?", claims.Sub).Error; err == nil {
				user = &u
			}
		}
	}
	if user == nil {
		created, err := store.EnsureGuestUser(d.DB, realtime.GuestSubject(req.DeviceID))
		if err != nil {
			httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot create the account")
			return
		}
		user = created
	}

	scheme := "ws"
	if r.TLS != nil {
		scheme = "wss"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"userId":      user.ID,
		"displayName": user.DisplayName,
		"friendCode":  user.FriendCode,
		"avatar":      user.Avatar,
		"accessToken": d.Signer.Sign(user.ID, realtime.TokenAccess, 24*time.Hour, ""),
		"url":         scheme + "://" + r.Host + "/v1/ws",
		"ticket":      d.Signer.Sign(user.ID, realtime.TokenTicket, 30*time.Second, ""),
		"isGuest":     user.IsGuest,
		"expiresIn":   86400,
	})
}

// ticketHandler trades a session for a 30-second socket ticket, so the access
// token never appears in a URL or a proxy log.
func ticketHandler(signer *realtime.Signer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		claims, err := signer.Verify(raw, realtime.TokenAccess)
		if err != nil {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthorized", "a valid bearer token is required")
			return
		}

		scheme := "ws"
		if r.TLS != nil {
			scheme = "wss"
		}
		if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		}

		httpx.JSON(w, http.StatusOK, map[string]any{
			"url":       scheme + "://" + r.Host + "/v1/ws",
			"ticket":    signer.Sign(claims.Sub, realtime.TokenTicket, 30*time.Second, ""),
			"expiresIn": 30,
		})
	}
}
