package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// EnsureUser returns the account behind a provider identity, creating it on
// first contact. The identity row is the unique link; the user row is what
// friends and tournaments hang off.
func EnsureUser(db *gorm.DB, provider, subject, displayName string) (*User, error) {
	var ident Identity
	err := db.Where("provider = ? AND subject = ?", provider, subject).First(&ident).Error
	if err == nil {
		var u User
		if err := db.First(&u, "id = ?", ident.UserID).Error; err != nil {
			return nil, err
		}
		return &u, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if displayName == "" {
		displayName = "بازیکن"
	}
	u := &User{
		DisplayName: displayName,
		IsGuest:     provider == "guest",
		Locale:      "fa",
		Status:      "active",
	}
	if err := db.Create(u).Error; err != nil {
		return nil, err
	}
	newIdent := Identity{UserID: u.ID, Provider: provider, Subject: subject}
	if err := db.Create(&newIdent).Error; err != nil {
		// Another request won the race: use its account.
		var winner Identity
		if e2 := db.Where("provider = ? AND subject = ?", provider, subject).First(&winner).Error; e2 != nil {
			return nil, err
		}
		var other User
		if e2 := db.First(&other, "id = ?", winner.UserID).Error; e2 != nil {
			return nil, e2
		}
		return &other, nil
	}
	return u, nil
}

// EnsureGuestUser is EnsureUser for device identities.
func EnsureGuestUser(db *gorm.DB, subject string) (*User, error) {
	return EnsureUser(db, "guest", subject, "")
}

// LinkIdentity attaches a provider identity to an existing account, which is how
// a guest keeps their name and friends when they add a phone number.
func LinkIdentity(db *gorm.DB, userID, provider, subject string) error {
	var existing Identity
	err := db.Where("provider = ? AND subject = ?", provider, subject).First(&existing).Error
	if err == nil {
		if existing.UserID == userID {
			return nil
		}
		return ErrIdentityTaken
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	row := Identity{UserID: userID, Provider: provider, Subject: subject}
	if err := db.Create(&row).Error; err != nil {
		return err
	}
	return db.Model(&User{}).Where("id = ?", userID).Update("is_guest", false).Error
}

// ErrIdentityTaken means the phone or Google account already belongs to someone.
var ErrIdentityTaken = errors.New("store: identity already linked")

// UserByFriendCode finds an account by the code its owner shares.
func UserByFriendCode(db *gorm.DB, code string) (*User, error) {
	var u User
	err := db.Where("friend_code = ?", strings.ToUpper(strings.TrimSpace(code))).First(&u).Error
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// PairKey is order independent, so A->B and B->A can never both exist.
func PairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

// Friendship states used by the API.
const (
	FriendPending  = "pending"
	FriendAccepted = "accepted"
	FriendDeclined = "declined"
)

// Friendship between two accounts, or nil.
func FriendshipBetween(db *gorm.DB, a, b string) (*Friendship, error) {
	var f Friendship
	err := db.Where("pair_key = ?", PairKey(a, b)).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// FriendIDs lists the accounts this user is friends with.
func FriendIDs(db *gorm.DB, userID string) ([]string, error) {
	var rows []Friendship
	if err := db.Where("state = ? AND (requester_id = ? OR addressee_id = ?)",
		FriendAccepted, userID, userID).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, f := range rows {
		if f.RequesterID == userID {
			out = append(out, f.AddresseeID)
		} else {
			out = append(out, f.RequesterID)
		}
	}
	return out, nil
}

// UsersByIDs keeps the caller's order and reports a stable display name.
func UsersByIDs(db *gorm.DB, ids []string) ([]User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var users []User
	if err := db.Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	byID := make(map[string]User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	out := make([]User, 0, len(ids))
	for _, id := range ids {
		if u, ok := byID[id]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}

// TournamentStatus derives the state from the clock, so no job has to flip it.
func TournamentStatus(t Tournament, now time.Time) string {
	switch {
	case now.After(t.StartsAt.Add(2 * time.Hour)):
		return "finished"
	case now.After(t.StartsAt):
		return "running"
	case now.After(t.RegistrationEndsAt):
		return "closed"
	}
	return "upcoming"
}

// RegistrationCount is how many players signed up.
func RegistrationCount(db *gorm.DB, tournamentID string) (int64, error) {
	var n int64
	err := db.Model(&TournamentRegistration{}).
		Where("tournament_id = ?", tournamentID).
		Where("status <> ?", "cancelled").
		Count(&n).Error
	return n, err
}

// IsRegistered reports whether the user already signed up.
func IsRegistered(db *gorm.DB, tournamentID, userID string) (bool, error) {
	var n int64
	err := db.Model(&TournamentRegistration{}).
		Where("tournament_id = ? AND user_id = ? AND status <> ?", tournamentID, userID, "cancelled").
		Count(&n).Error
	return n > 0, err
}

// SetAvatar stores a player's chosen avatar token.
func SetAvatar(db *gorm.DB, userID, avatar string) error {
	return db.Model(&User{}).Where("id = ?", userID).Update("avatar", avatar).Error
}

// NameTaken reports whether another account already uses this display name,
// ignoring case. Names are how players recognise each other at a table, so two
// "Ali"s would be a bug.
func NameTaken(db *gorm.DB, userID, name string) (bool, error) {
	var count int64
	err := db.Model(&User{}).
		Where("LOWER(display_name) = LOWER(?) AND id <> ?", name, userID).
		Count(&count).Error
	return count > 0, err
}

// SetDisplayName stores a validated, unique name.
func SetDisplayName(db *gorm.DB, userID, name string) error {
	return db.Model(&User{}).Where("id = ?", userID).Update("display_name", name).Error
}
