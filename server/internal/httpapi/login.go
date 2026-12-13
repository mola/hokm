package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"google.golang.org/api/idtoken"

	"hokm/server/internal/httpx"
	"hokm/server/internal/realtime"
	"hokm/server/internal/store"
)

// GoogleVerifier turns an ID token into a subject. Injectable so tests do not
// need Google or network access.
type GoogleVerifier func(ctx context.Context, idToken, audience string) (subject, email string, err error)

// GoogleVerifierFunc is the production verifier: Google's public keys check the
// signature, the audience and the expiry.
func GoogleVerifierFunc(ctx context.Context, idToken, audience string) (string, string, error) {
	payload, err := idtoken.Validate(ctx, idToken, audience)
	if err != nil {
		return "", "", err
	}
	email, _ := payload.Claims["email"].(string)
	return payload.Subject, email, nil
}

var phonePattern = regexp.MustCompile(`^09\d{9}$`)

// normalizePhone accepts 09xxxxxxxxx, +98912…, 00989…, Persian digits and
// separators, and returns the local form the SMS panel expects.
func normalizePhone(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= '۰' && r <= '۹':
			b.WriteRune(r - '۰' + '0')
		}
	}
	p := b.String()
	switch {
	case strings.HasPrefix(p, "0098"):
		p = "0" + p[4:]
	case strings.HasPrefix(p, "98") && len(p) == 12:
		p = "0" + p[2:]
	}
	if !phonePattern.MatchString(p) {
		return "", false
	}
	return p, true
}

func randomCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		panic(fmt.Sprintf("httpapi: no entropy for an otp: %v", err))
	}
	return fmt.Sprintf("%06d", n.Int64()+100000)
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte("hokm-otp:" + strings.TrimSpace(code)))
	return hex.EncodeToString(sum[:])
}

// otpRequestHandler sends a login code. Without SMS credentials it returns the
// code in the response, which is how the app is testable on a dev machine — the
// field is only present when no sender is configured.
func (d Deps) otpRequestHandler(w http.ResponseWriter, r *http.Request) {
	if d.DB == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	var req struct {
		Phone   string `json:"phone"`
		Purpose string `json:"purpose"`
	}
	if err := httpx.DecodeJSON(r, &req, 4<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	phone, ok := normalizePhone(req.Phone)
	if !ok {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_phone", "شماره موبایل معتبر نیست")
		return
	}
	purpose := strings.TrimSpace(req.Purpose)
	if purpose == "" {
		purpose = "login"
	}

	var last store.OTPChallenge
	if err := d.DB.Where("phone = ?", phone).Order("created_at desc").First(&last).Error; err == nil {
		if time.Since(last.CreatedAt) < 45*time.Second {
			httpx.Error(w, r, http.StatusTooManyRequests, "too_soon", "کمی صبر کن و دوباره تلاش کن")
			return
		}
	}

	code := randomCode()
	challenge := store.OTPChallenge{
		Phone:     phone,
		CodeHash:  hashCode(code),
		Purpose:   purpose,
		ExpiresAt: time.Now().Add(10 * time.Minute),
	}
	if err := d.DB.Create(&challenge).Error; err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot store the code")
		return
	}

	out := map[string]any{
		"challengeId": challenge.ID,
		"expiresIn":   600,
		"retryAfter":  45,
	}
	if d.SMS == nil || !d.SMS.Configured() {
		out["devCode"] = code
	} else if err := d.SMS.SendCode(phone, code); err != nil {
		httpx.Error(w, r, http.StatusBadGateway, "sms_failed", "ارسال پیامک ممکن نشد")
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// otpVerifyHandler exchanges a code for a session. If the caller already has a
// guest session, the phone is attached to that account so nothing is lost.
func (d Deps) otpVerifyHandler(w http.ResponseWriter, r *http.Request) {
	if d.DB == nil || d.Signer == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	var req struct {
		ChallengeID string `json:"challengeId"`
		Code        string `json:"code"`
	}
	if err := httpx.DecodeJSON(r, &req, 4<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}

	var ch store.OTPChallenge
	if err := d.DB.First(&ch, "id = ?", req.ChallengeID).Error; err != nil {
		httpx.Error(w, r, http.StatusNotFound, "not_found", "این کد معتبر نیست")
		return
	}
	if ch.UsedAt != nil {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "already_used", "این کد قبلاً استفاده شده است")
		return
	}
	if time.Now().After(ch.ExpiresAt) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "expired", "کد منقضی شده است")
		return
	}
	if ch.Attempts >= 5 {
		httpx.Error(w, r, http.StatusTooManyRequests, "too_many_attempts", "تلاش‌های ناموفق زیاد بود")
		return
	}
	if hashCode(req.Code) != ch.CodeHash {
		d.DB.Model(&ch).Update("attempts", ch.Attempts+1)
		httpx.Error(w, r, http.StatusUnprocessableEntity, "wrong_code", "کد وارد شده درست نیست")
		return
	}

	now := time.Now().UTC()
	d.DB.Model(&ch).Updates(map[string]any{"used_at": now})

	user := d.accountFor(r, "phone", ch.Phone, phoneDisplayName(ch.Phone))
	if user == nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot open the account")
		return
	}
	d.session(w, user)
}

// googleHandler exchanges a Google ID token for a session.
func (d Deps) googleHandler(w http.ResponseWriter, r *http.Request) {
	if d.DB == nil || d.Signer == nil || d.GoogleClientID == "" || d.VerifyGoogle == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "google_unconfigured",
			"ورود با گوگل روی این سرور تنظیم نشده است")
		return
	}
	var req struct {
		IDToken string `json:"idToken"`
	}
	if err := httpx.DecodeJSON(r, &req, 8<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}

	subject, email, err := d.VerifyGoogle(r.Context(), req.IDToken, d.GoogleClientID)
	if err != nil || subject == "" {
		httpx.Error(w, r, http.StatusUnauthorized, "bad_google_token", "توکن گوگل معتبر نیست")
		return
	}
	name := email
	if i := strings.IndexByte(name, '@'); i > 0 {
		name = name[:i]
	}
	if name == "" {
		name = "بازیکن"
	}

	user := d.accountFor(r, "google", subject, name)
	if user == nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "cannot open the account")
		return
	}
	d.session(w, user)
}

// setAvatarHandler stores the chosen avatar (a portrait token) on the account.
func (d Deps) setAvatarHandler(w http.ResponseWriter, r *http.Request) {
	if d.DB == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	if d.Signer == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	claims, err := d.Signer.Verify(raw, realtime.TokenAccess)
	if err != nil {
		httpx.Error(w, r, http.StatusUnauthorized, "unauthorized", "ابتدا وارد شو")
		return
	}
	var req struct {
		Avatar string `json:"avatar"`
	}
	if err := httpx.DecodeJSON(r, &req, 4<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	if !realtime.ValidAvatar(req.Avatar) {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_avatar", "این تصویر پشتیبانی نمی‌شود")
		return
	}
	if err := store.SetAvatar(d.DB, claims.Sub, req.Avatar); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره تصویر ممکن نشد")
		return
	}
	// Any seat this account already holds shows the new face immediately.
	if d.Hub != nil {
		d.Hub.ApplyAvatar(claims.Sub, req.Avatar)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"avatar": req.Avatar})
}

// setDisplayNameHandler renames the account. Names are unique so players can be
// recognised at a table.
func (d Deps) setDisplayNameHandler(w http.ResponseWriter, r *http.Request) {
	if d.DB == nil || d.Signer == nil {
		httpx.Error(w, r, http.StatusServiceUnavailable, "unavailable", "accounts are not configured")
		return
	}
	raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	claims, err := d.Signer.Verify(raw, realtime.TokenAccess)
	if err != nil {
		httpx.Error(w, r, http.StatusUnauthorized, "unauthorized", "ابتدا وارد شو")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(r, &req, 4<<10); err != nil {
		httpx.FromError(w, r, err)
		return
	}
	name := strings.Join(strings.Fields(req.Name), " ")
	if runes := []rune(name); len(runes) < 3 || len(runes) > 24 {
		httpx.Error(w, r, http.StatusUnprocessableEntity, "bad_name", "نام باید بین ۳ تا ۲۴ نویسه باشد")
		return
	}

	taken, err := store.NameTaken(d.DB, claims.Sub, name)
	if err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره نام ممکن نشد")
		return
	}
	if taken {
		httpx.Error(w, r, http.StatusConflict, "name_taken", "این نام قبلاً برده شده است")
		return
	}
	if err := store.SetDisplayName(d.DB, claims.Sub, name); err != nil {
		httpx.Error(w, r, http.StatusInternalServerError, "internal", "ذخیره نام ممکن نشد")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"displayName": name})
}

// providersHandler tells the app which login methods this server supports.
func (d Deps) providersHandler(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{
		"phone":  true,
		"sms":    d.SMS != nil && d.SMS.Configured(),
		"google": d.GoogleClientID != "",
		"guest":  true,
	})
}

// accountFor links the identity to an existing guest session when there is one,
// so a player who started as a guest keeps their name and friends.
func (d Deps) accountFor(r *http.Request, provider, subject, displayName string) *store.User {
	raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if raw != "" {
		if claims, err := d.Signer.Verify(raw, realtime.TokenAccess); err == nil {
			var guest store.User
			if err := d.DB.First(&guest, "id = ?", claims.Sub).Error; err == nil && guest.IsGuest {
				if err := store.LinkIdentity(d.DB, guest.ID, provider, subject); err == nil {
					guest.IsGuest = false
					return &guest
				}
				// The identity already belongs to another account: fall through
				// and hand the caller that account instead.
			}
		}
	}
	user, err := store.EnsureUser(d.DB, provider, subject, displayName)
	if err != nil {
		return nil
	}
	return user
}

func phoneDisplayName(phone string) string {
	if len(phone) >= 4 {
		return "بازیکن " + phone[len(phone)-4:]
	}
	return "بازیکن"
}

// session issues the access token and the account summary.
func (d Deps) session(w http.ResponseWriter, u *store.User) {
	httpx.JSON(w, http.StatusOK, map[string]any{
		"userId":      u.ID,
		"displayName": u.DisplayName,
		"friendCode":  u.FriendCode,
		"isGuest":     u.IsGuest,
		"avatar":      u.Avatar,
		"accessToken": d.Signer.Sign(u.ID, realtime.TokenAccess, 24*time.Hour, ""),
		"expiresIn":   86400,
	})
}
