package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"

	"hokm/server/internal/httpx"
	"hokm/server/internal/realtime"
	"hokm/server/internal/store"
)

// requireUser authenticates a handler with the access token and loads the
// account, so handlers never parse headers themselves.
func (d Deps) requireUser(next func(http.ResponseWriter, *http.Request, *store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Signer == nil || d.DB == nil {
			httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		claims, err := d.Signer.Verify(raw, realtime.TokenAccess)
		if err != nil {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthorized", "a valid bearer token is required")
			return
		}
		var u store.User
		if err := d.DB.First(&u, "id = ?", claims.Sub).Error; err != nil {
			httpx.Error(w, r, http.StatusUnauthorized, "unauthorized", "account not found")
			return
		}
		next(w, r, &u)
	}
}

type userDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	FriendCode  string `json:"friendCode"`
	IsGuest     bool   `json:"isGuest"`
}

func toUserDTO(u store.User) userDTO {
	return userDTO{ID: u.ID, DisplayName: u.DisplayName, FriendCode: u.FriendCode, IsGuest: u.IsGuest}
}

// meHandler is what the client uses to show its own friend code.
func (d Deps) meHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toUserDTO(*u)})
}

type friendDTO struct {
	User      userDTO `json:"user"`
	State     string  `json:"state"`
	RequestID string  `json:"requestId,omitempty"`
	Incoming  bool    `json:"incoming,omitempty"`
}

func (d Deps) friendsHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	ids, err := store.FriendIDs(d.DB, u.ID)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot load friends")
		return
	}
	friends, err := store.UsersByIDs(d.DB, ids)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot load friends")
		return
	}
	out := make([]friendDTO, 0, len(friends))
	for _, f := range friends {
		out = append(out, friendDTO{User: toUserDTO(f), State: store.FriendAccepted})
	}

	var pending []store.Friendship
	if err := d.DB.Where("state = ? AND (requester_id = ? OR addressee_id = ?)",
		store.FriendPending, u.ID, u.ID).Find(&pending).Error; err == nil {
		for _, p := range pending {
			incoming := p.AddresseeID == u.ID
			other := p.RequesterID
			if incoming {
				other = p.RequesterID
			} else {
				other = p.AddresseeID
			}
			users, err := store.UsersByIDs(d.DB, []string{other})
			if err != nil || len(users) == 0 {
				continue
			}
			out = append(out, friendDTO{
				User:      toUserDTO(users[0]),
				State:     store.FriendPending,
				RequestID: p.ID,
				Incoming:  incoming,
			})
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{"friends": out})
}

// requestFriendHandler adds by friend code. A pending request in the other
// direction is accepted instead of duplicated.
func (d Deps) requestFriendHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	var req struct {
		Code string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &req, 4<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}

	target, err := store.UserByFriendCode(d.DB, req.Code)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "کدی با این شماره پیدا نشد")
		return
	}
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot look up that code")
		return
	}
	if target.ID == u.ID {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "self", "نمیتوانی خودت را اضافه کنی")
		return
	}

	existing, err := store.FriendshipBetween(d.DB, u.ID, target.ID)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot check friendship")
		return
	}
	if existing != nil {
		switch {
		case existing.State == store.FriendAccepted:
			httpx.Error(w, r, http.StatusConflict, "already_friends", "قبلاً دوست هستید")
		case existing.AddresseeID == u.ID:
			// The other side asked first: accept it.
			if err := d.DB.Model(existing).Update("state", store.FriendAccepted).Error; err != nil {
				httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot accept")
				return
			}
			httpx.JSON(w, http.StatusOK, map[string]any{"state": store.FriendAccepted})
		default:
			httpx.Error(w, r, http.StatusConflict, "already_requested", "درخواست قبلی در انتظار است")
		}
		return
	}

	f := store.Friendship{
		PairKey:     store.PairKey(u.ID, target.ID),
		RequesterID: u.ID,
		AddresseeID: target.ID,
		State:       store.FriendPending,
	}
	if err := d.DB.Create(&f).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot save the request")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": store.FriendPending, "requestId": f.ID})
}

func (d Deps) acceptFriendHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := chi.URLParam(r, "id")
	var f store.Friendship
	if err := d.DB.First(&f, "id = ?", id).Error; err != nil {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "درخواستی با این شناسه نیست")
		return
	}
	if f.AddresseeID != u.ID {
		httpx.Error(w, r, http.StatusForbidden, "forbidden", "این درخواست برای شما نیست")
		return
	}
	if err := d.DB.Model(&f).Update("state", store.FriendAccepted).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot accept")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": store.FriendAccepted})
}

func (d Deps) declineFriendHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := chi.URLParam(r, "id")
	if err := d.DB.Where("id = ? AND addressee_id = ?", id, u.ID).Delete(&store.Friendship{}).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot decline")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": "removed"})
}

func (d Deps) removeFriendHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	other := chi.URLParam(r, "id")
	if err := d.DB.Where("pair_key = ?", store.PairKey(u.ID, other)).Delete(&store.Friendship{}).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot remove")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": "removed"})
}

type tournamentDTO struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	StartsAt      string `json:"startsAt"`
	EntryFeeCoins int64  `json:"entryFeeCoins"`
	PrizeCoins    int64  `json:"prizeCoins"`
	MaxPlayers    int    `json:"maxPlayers"`
	Players       int64  `json:"players"`
	Registered    bool   `json:"registered"`
}

func (d Deps) tournamentDTOs(w http.ResponseWriter, r *http.Request, u *store.User, rows []store.Tournament) {
	now := time.Now().UTC()
	out := make([]tournamentDTO, 0, len(rows))
	for _, t := range rows {
		players, err := store.RegistrationCount(d.DB, t.ID)
		if err != nil {
			httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot count players")
			return
		}
		registered, err := store.IsRegistered(d.DB, t.ID, u.ID)
		if err != nil {
			httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot read registration")
			return
		}
		out = append(out, tournamentDTO{
			ID:            t.ID,
			Name:          t.Name,
			Status:        store.TournamentStatus(t, now),
			StartsAt:      t.StartsAt.UTC().Format(time.RFC3339),
			EntryFeeCoins: t.EntryFeeCoins,
			PrizeCoins:    t.PrizeCoins,
			MaxPlayers:    t.MaxPlayers,
			Players:       players,
			Registered:    registered,
		})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"tournaments": out})
}

func (d Deps) listTournamentsHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	var rows []store.Tournament
	err := d.DB.Where("starts_at > ?", time.Now().UTC().Add(-2*time.Hour)).
		Order("starts_at asc").Limit(50).Find(&rows).Error
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot load tournaments")
		return
	}
	d.tournamentDTOs(w, r, u, rows)
}

// createTournamentHandler lets any player organise one. Charging an entry fee
// is deliberately not wired to the wallet yet: prize money needs the ledger.
func (d Deps) createTournamentHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	var req struct {
		Name       string `json:"name"`
		StartsAt   string `json:"startsAt"`
		MaxPlayers int    `json:"maxPlayers"`
		EntryFee   int64  `json:"entryFeeCoins"`
		PrizeCoins int64  `json:"prizeCoins"`
	}
	if err := httpx.DecodeJSON(r, &req, 8<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_name", "نام تورنمنت لازم است")
		return
	}
	starts, err := time.Parse(time.RFC3339, req.StartsAt)
	if err != nil {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_time", "زمان شروع باید ISO-8601 باشد")
		return
	}
	if starts.Before(time.Now().UTC()) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_time", "زمان شروع باید در آینده باشد")
		return
	}
	if req.MaxPlayers < 2 || req.MaxPlayers > 64 {
		req.MaxPlayers = 16
	}
	if req.EntryFee != 0 {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "entry_fee_unsupported",
			"ورودی سکه هنوز به کیف پول وصل نشده است")
		return
	}

	t := store.Tournament{
		Name:               strings.TrimSpace(req.Name),
		Format:             "single_elim",
		Status:             "upcoming",
		StartsAt:           starts.UTC(),
		RegistrationEndsAt: starts.UTC(),
		EntryFeeCoins:      0,
		PrizeCoins:         req.PrizeCoins,
		MaxPlayers:         req.MaxPlayers,
		MinPlayers:         2,
		RoundSeconds:       600,
		CreatedBy:          u.ID,
	}
	if err := d.DB.Create(&t).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot create the tournament")
		return
	}
	d.tournamentDTOs(w, r, u, []store.Tournament{t})
}

func (d Deps) registerTournamentHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := chi.URLParam(r, "id")
	var t store.Tournament
	if err := d.DB.First(&t, "id = ?", id).Error; err != nil {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "تورنمنت پیدا نشد")
		return
	}
	if store.TournamentStatus(t, time.Now().UTC()) != "upcoming" {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "closed", "ثبتنام این تورنمنت بسته است")
		return
	}
	if already, err := store.IsRegistered(d.DB, t.ID, u.ID); err == nil && already {
		httpx.Error(w, r, http.StatusConflict, "already_registered", "قبلاً ثبت‌نام کرده‌اید")
		return
	}
	count, err := store.RegistrationCount(d.DB, t.ID)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot count players")
		return
	}
	if int(count) >= t.MaxPlayers {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "full", "ظرفیت تکمیل است")
		return
	}
	reg := store.TournamentRegistration{
		TournamentID: t.ID,
		UserID:       u.ID,
		Status:       "registered",
	}
	if err := d.DB.Create(&reg).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot register")
		return
	}
	d.tournamentDTOs(w, r, u, []store.Tournament{t})
}

func (d Deps) unregisterTournamentHandler(w http.ResponseWriter, r *http.Request, u *store.User) {
	id := chi.URLParam(r, "id")
	if err := d.DB.Where("tournament_id = ? AND user_id = ?", id, u.ID).
		Delete(&store.TournamentRegistration{}).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot cancel")
		return
	}
	var t store.Tournament
	if err := d.DB.First(&t, "id = ?", id).Error; err != nil {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "تورنمنت پیدا نشد")
		return
	}
	d.tournamentDTOs(w, r, u, []store.Tournament{t})
}
