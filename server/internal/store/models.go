package store

import "time"

// Account kinds in the ledger.
const (
	AccountCoins = "coins"
	AccountVIP   = "vip"
	AccountItem  = "item"
)

// Stores a product can be sold through.
const (
	StoreGoogle = "google"
	StoreMyket  = "myket"
	StoreBazaar = "bazaar"
	StoreWeb    = "web"
	StoreAdmin  = "admin"
)

// Models lists every table, in dependency order, for migration.
func Models() []any {
	return []any{
		&User{}, &Identity{}, &RefreshToken{}, &Device{}, &OTPChallenge{},
		&Wallet{}, &LedgerEntry{}, &Product{}, &StoreSKU{}, &Purchase{}, &Entitlement{},
		&Friendship{}, &Block{}, &Group{}, &GroupMember{}, &GroupInvite{},
		&Conversation{}, &ConversationMember{}, &Message{}, &QuickPack{}, &QuickMessage{},
		&Table{}, &TableSeat{}, &GameEvent{},
		&Season{}, &Rating{},
		&Tournament{}, &TournamentRegistration{}, &TournamentMatch{}, &Reminder{},
		&Report{}, &AuditLog{},
	}
}

// User is a player account. A guest is a real row from the first launch so that
// progress survives until the account is linked.
type User struct {
	Base
	DisplayName string `gorm:"size:64;not null" json:"displayName"`
	// Avatar is a token from the fixed set the app draws ("fox", "crown", …).
	Avatar    string `gorm:"size:16" json:"avatar"`
	AvatarKey string `gorm:"size:255" json:"avatarKey"`
	Bio       string `gorm:"size:280" json:"bio"`
	Locale    string `gorm:"size:8;default:fa" json:"locale"`
	Status    string `gorm:"size:20;default:active;index" json:"status"`
	// No column default: GORM would otherwise write the default whenever the
	// field is false, turning every phone account into a guest.
	IsGuest    bool       `gorm:"not null" json:"isGuest"`
	FriendCode string     `gorm:"size:12;uniqueIndex" json:"friendCode"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

// Identity links a user to a login method: phone, google or guest device.
type Identity struct {
	Base
	UserID     string     `gorm:"size:36;not null;index" json:"userId"`
	Provider   string     `gorm:"size:20;not null;uniqueIndex:idx_identity_subject" json:"provider"`
	Subject    string     `gorm:"size:190;not null;uniqueIndex:idx_identity_subject" json:"-"`
	SecretHash string     `gorm:"size:255" json:"-"`
	VerifiedAt *time.Time `json:"verifiedAt"`
}

// RefreshToken is one member of a rotation family. Reuse of a revoked token
// revokes the whole family, which is what makes theft detectable.
type RefreshToken struct {
	Base
	UserID    string     `gorm:"size:36;not null;index" json:"userId"`
	Family    string     `gorm:"size:36;not null;index" json:"family"`
	JTI       string     `gorm:"size:36;not null;uniqueIndex" json:"jti"`
	TokenHash string     `gorm:"size:64;not null" json:"-"`
	ExpiresAt time.Time  `gorm:"not null;index" json:"expiresAt"`
	RevokedAt *time.Time `json:"revokedAt"`
	UserAgent string     `gorm:"size:255" json:"userAgent"`
	IP        string     `gorm:"size:45" json:"ip"`
}

// Device holds the push token and the store the build came from.
type Device struct {
	Base
	UserID     string     `gorm:"size:36;not null;index" json:"userId"`
	Platform   string     `gorm:"size:16" json:"platform"`
	Store      string     `gorm:"size:16" json:"store"`
	AppVersion string     `gorm:"size:32" json:"appVersion"`
	PushToken  string     `gorm:"size:255;index" json:"-"`
	LastSeenAt *time.Time `json:"lastSeenAt"`
}

// OTPChallenge is one login code, stored hashed and single-use.
type OTPChallenge struct {
	Base
	Phone     string     `gorm:"size:20;not null;index" json:"phone"`
	CodeHash  string     `gorm:"size:64;not null" json:"-"`
	Purpose   string     `gorm:"size:16;not null;default:login" json:"purpose"`
	ExpiresAt time.Time  `gorm:"not null;index" json:"expiresAt"`
	Attempts  int        `gorm:"default:0" json:"attempts"`
	UsedAt    *time.Time `json:"usedAt"`
}

// Wallet is a materialised balance. It is derived from LedgerEntry, never
// written except inside the transaction that also appends the entry.
type Wallet struct {
	UserID    string    `gorm:"primaryKey;size:36" json:"userId"`
	Coins     int64     `gorm:"not null;default:0" json:"coins"`
	Version   int64     `gorm:"not null;default:0" json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// LedgerEntry is one immutable movement. IdempotencyKey makes a retried request
// a no-op instead of a double credit.
type LedgerEntry struct {
	Base
	UserID         string    `gorm:"size:36;not null;index:idx_ledger_user_time" json:"userId"`
	Account        string    `gorm:"size:16;not null" json:"account"`
	Delta          int64     `gorm:"not null" json:"delta"`
	BalanceAfter   int64     `json:"balanceAfter"`
	Reason         string    `gorm:"size:32;not null" json:"reason"`
	RefType        string    `gorm:"size:32" json:"refType"`
	RefID          string    `gorm:"size:64" json:"refId"`
	IdempotencyKey string    `gorm:"size:80;uniqueIndex" json:"-"`
	CreatedAt      time.Time `gorm:"index:idx_ledger_user_time" json:"createdAt"`
}

// Product is the store-agnostic catalog entry.
type Product struct {
	Base
	SKU          string `gorm:"size:64;not null;uniqueIndex" json:"sku"`
	Kind         string `gorm:"size:24;not null" json:"kind"` // coins|quick_pack|cosmetic|vip|room
	Title        string `gorm:"size:120" json:"title"`
	Coins        int64  `json:"coins"`
	ItemID       string `gorm:"size:36" json:"itemId"`
	DurationDays int    `json:"durationDays"`
	Active       bool   `gorm:"default:true;index" json:"active"`
	Sort         int    `json:"sort"`
}

// StoreSKU maps one product onto one store's product id and price.
type StoreSKU struct {
	Base
	ProductSKU string `gorm:"size:64;not null;index" json:"productSku"`
	Store      string `gorm:"size:16;not null;uniqueIndex:idx_storesku" json:"store"`
	StoreSKU   string `gorm:"size:128;not null;uniqueIndex:idx_storesku" json:"storeSku"`
	Price      int64  `json:"price"`
	Currency   string `gorm:"size:8" json:"currency"`
	Active     bool   `gorm:"default:true" json:"active"`
}

// Purchase records a store receipt. The token is unique per store, which blocks
// replaying one receipt across accounts.
type Purchase struct {
	Base
	UserID         string     `gorm:"size:36;not null;index" json:"userId"`
	Store          string     `gorm:"size:16;not null;uniqueIndex:idx_purchase_token" json:"store"`
	PurchaseToken  string     `gorm:"size:512;not null;uniqueIndex:idx_purchase_token" json:"-"`
	OrderID        string     `gorm:"size:128" json:"orderId"`
	ProductSKU     string     `gorm:"size:64;not null" json:"productSku"`
	State          string     `gorm:"size:16;not null;index" json:"state"` // pending|verified|refunded
	Amount         int64      `json:"amount"`
	Raw            string     `gorm:"type:text" json:"-"`
	VerifiedAt     *time.Time `json:"verifiedAt"`
	IdempotencyKey string     `gorm:"size:80;uniqueIndex" json:"-"`
}

// Entitlement grants a permanent or time-boxed item.
type Entitlement struct {
	Base
	UserID    string     `gorm:"size:36;not null;uniqueIndex:idx_entitlement" json:"userId"`
	ItemID    string     `gorm:"size:64;not null;uniqueIndex:idx_entitlement" json:"itemId"`
	Source    string     `gorm:"size:24" json:"source"`
	ExpiresAt *time.Time `json:"expiresAt"`
}

// Friendship is stored once per pair. PairKey is ordered so A-B and B-A cannot
// both exist.
type Friendship struct {
	Base
	PairKey     string `gorm:"size:73;not null;uniqueIndex" json:"-"`
	RequesterID string `gorm:"size:36;not null;index" json:"requesterId"`
	AddresseeID string `gorm:"size:36;not null;index" json:"addresseeId"`
	State       string `gorm:"size:16;not null;index" json:"state"` // pending|accepted|declined
}

// Block hides two users from each other.
type Block struct {
	Base
	PairKey   string `gorm:"size:73;not null;uniqueIndex" json:"-"`
	UserID    string `gorm:"size:36;not null;index" json:"userId"`
	BlockedID string `gorm:"size:36;not null;index" json:"blockedId"`
}

// Group is a club: the social unit that keeps players returning.
type Group struct {
	Base
	Name        string `gorm:"size:64;not null" json:"name"`
	Code        string `gorm:"size:12;not null;uniqueIndex" json:"code"`
	IconKey     string `gorm:"size:255" json:"iconKey"`
	Privacy     string `gorm:"size:16;not null;default:invite" json:"privacy"`
	OwnerID     string `gorm:"size:36;not null;index" json:"ownerId"`
	MemberCount int    `gorm:"default:1" json:"memberCount"`
	Description string `gorm:"size:280" json:"description"`
}

// GroupMember is a membership with a role.
type GroupMember struct {
	Base
	GroupID string `gorm:"size:36;not null;uniqueIndex:idx_group_member" json:"groupId"`
	UserID  string `gorm:"size:36;not null;uniqueIndex:idx_group_member" json:"userId"`
	Role    string `gorm:"size:16;not null;default:member" json:"role"` // owner|officer|member
}

// GroupInvite is a single-use code.
type GroupInvite struct {
	Base
	GroupID   string     `gorm:"size:36;not null;index" json:"groupId"`
	Code      string     `gorm:"size:16;not null;uniqueIndex" json:"code"`
	CreatedBy string     `gorm:"size:36;not null" json:"createdBy"`
	ExpiresAt *time.Time `json:"expiresAt"`
	UsedBy    string     `gorm:"size:36" json:"usedBy"`
}

// Conversation is a chat thread: direct, group, table or global.
type Conversation struct {
	Base
	Kind    string `gorm:"size:16;not null" json:"kind"`
	RefID   string `gorm:"size:64;index" json:"refId"`
	Title   string `gorm:"size:120" json:"title"`
	OwnerID string `gorm:"size:36" json:"ownerId"`
	LastSeq int64  `gorm:"default:0" json:"lastSeq"`
}

// ConversationMember tracks read position per member.
type ConversationMember struct {
	Base
	ConversationID string `gorm:"size:36;not null;uniqueIndex:idx_conversation_member" json:"conversationId"`
	UserID         string `gorm:"size:36;not null;uniqueIndex:idx_conversation_member;index" json:"userId"`
	LastReadSeq    int64  `json:"lastReadSeq"`
	Muted          bool   `json:"muted"`
}

// Message is one chat line. Seq is monotonic inside a conversation, which gives
// clients cursor pagination and gap detection for free.
type Message struct {
	Base
	ConversationID string `gorm:"size:36;not null;uniqueIndex:idx_message_seq" json:"conversationId"`
	Seq            int64  `gorm:"not null;uniqueIndex:idx_message_seq" json:"seq"`
	SenderID       string `gorm:"size:36;not null;index" json:"senderId"`
	Kind           string `gorm:"size:16;not null;default:text" json:"kind"` // text|quick|system
	Body           string `gorm:"size:1000" json:"body"`
	QuickID        string `gorm:"size:36" json:"quickId"`
	Deleted        bool   `json:"deleted"`
}

// QuickPack is a bundle of ready messages; some are free, some are sold.
type QuickPack struct {
	Base
	Name       string `gorm:"size:64;not null" json:"name"`
	PriceCoins int64  `gorm:"default:0" json:"priceCoins"`
	Free       bool   `gorm:"default:false" json:"free"`
	Active     bool   `gorm:"default:true" json:"active"`
	Sort       int    `json:"sort"`
}

// QuickMessage is one slot of the ready-message wheel.
type QuickMessage struct {
	Base
	PackID   string `gorm:"size:36;not null;index" json:"packId"`
	Locale   string `gorm:"size:8;default:fa" json:"locale"`
	Slot     int    `gorm:"not null" json:"slot"`
	Text     string `gorm:"size:160;not null" json:"text"`
	AudioKey string `gorm:"size:255" json:"audioKey"`
}

// Table is one game instance. Doc holds the engine document as JSON text so the
// rules engine stays the only reader of its own state.
type Table struct {
	Base
	Game          string     `gorm:"size:32;not null;index" json:"game"`
	Mode          string     `gorm:"size:32;not null" json:"mode"`
	Status        string     `gorm:"size:16;not null;index" json:"status"` // waiting|playing|finished|abandoned
	IsPrivate     bool       `json:"isPrivate"`
	PasswordHash  string     `gorm:"size:255" json:"-"`
	EntryFeeCoins int64      `json:"entryFeeCoins"`
	Rev           uint64     `gorm:"not null;default:0" json:"rev"`
	Doc           string     `gorm:"type:text" json:"-"`
	CreatedBy     string     `gorm:"size:36;index" json:"createdBy"`
	WinnerTeam    int        `gorm:"default:-1" json:"winnerTeam"`
	StartedAt     *time.Time `json:"startedAt"`
	FinishedAt    *time.Time `json:"finishedAt"`
}

// TableSeat is one occupied seat. Kind is human or bot, and the distinction is
// always shown to players.
type TableSeat struct {
	Base
	TableID   string `gorm:"size:36;not null;uniqueIndex:idx_table_seat" json:"tableId"`
	Seat      int    `gorm:"not null;uniqueIndex:idx_table_seat" json:"seat"`
	UserID    string `gorm:"size:36;index" json:"userId"`
	Kind      string `gorm:"size:8;not null;default:human" json:"kind"` // human|bot
	BotLevel  int    `gorm:"default:0" json:"botLevel"`
	ConnState string `gorm:"size:16;default:online" json:"connState"` // online|reconnecting|bot_takeover|left
}

// GameEvent is the append-only log that makes replay and disputes possible.
type GameEvent struct {
	Base
	TableID string `gorm:"size:36;not null;uniqueIndex:idx_event_seq" json:"tableId"`
	Seq     uint64 `gorm:"not null;uniqueIndex:idx_event_seq" json:"seq"`
	Type    string `gorm:"size:32;not null" json:"type"`
	Payload string `gorm:"type:text" json:"payload"`
}

// Season bounds a ranking period.
type Season struct {
	Base
	Name     string    `gorm:"size:32;not null" json:"name"`
	StartsAt time.Time `gorm:"not null" json:"startsAt"`
	EndsAt   time.Time `gorm:"not null" json:"endsAt"`
	Status   string    `gorm:"size:16;default:active" json:"status"`
}

// Rating is a player's standing inside one season.
type Rating struct {
	Base
	UserID   string `gorm:"size:36;not null;uniqueIndex:idx_rating_season" json:"userId"`
	SeasonID string `gorm:"size:36;not null;uniqueIndex:idx_rating_season;index" json:"seasonId"`
	Elo      int    `gorm:"not null;default:1200;index" json:"elo"`
	Games    int    `gorm:"default:0" json:"games"`
	Wins     int    `gorm:"default:0" json:"wins"`
	Peak     int    `gorm:"default:1200" json:"peak"`
}

// Tournament is a scheduled competition.
type Tournament struct {
	Base
	Name               string    `gorm:"size:120;not null" json:"name"`
	Format             string    `gorm:"size:24;not null" json:"format"` // single_elim|swiss
	Status             string    `gorm:"size:16;not null;index" json:"status"`
	StartsAt           time.Time `gorm:"not null;index" json:"startsAt"`
	RegistrationEndsAt time.Time `gorm:"not null;index" json:"registrationEndsAt"`
	EntryFeeCoins      int64     `json:"entryFeeCoins"`
	PrizeCoins         int64     `json:"prizeCoins"`
	MinPlayers         int       `gorm:"default:8" json:"minPlayers"`
	MaxPlayers         int       `gorm:"default:32" json:"maxPlayers"`
	RoundSeconds       int       `gorm:"default:600" json:"roundSeconds"`
	CreatedBy          string    `gorm:"size:36" json:"createdBy"`
	Config             string    `gorm:"type:text" json:"-"`
}

// TournamentRegistration is one entrant.
type TournamentRegistration struct {
	Base
	TournamentID string `gorm:"size:36;not null;uniqueIndex:idx_tournament_user" json:"tournamentId"`
	UserID       string `gorm:"size:36;not null;uniqueIndex:idx_tournament_user;index" json:"userId"`
	GroupID      string `gorm:"size:36" json:"groupId"`
	Seed         int    `json:"seed"`
	Placed       int    `gorm:"default:0" json:"placed"`
	Status       string `gorm:"size:16;default:registered" json:"status"`
}

// TournamentMatch is one bracket slot.
type TournamentMatch struct {
	Base
	TournamentID string `gorm:"size:36;not null;index" json:"tournamentId"`
	Round        int    `gorm:"not null;index" json:"round"`
	Slot         int    `gorm:"not null" json:"slot"`
	PlayerAID    string `gorm:"size:36" json:"playerAId"`
	PlayerBID    string `gorm:"size:36" json:"playerBId"`
	TableID      string `gorm:"size:36" json:"tableId"`
	WinnerID     string `gorm:"size:36" json:"winnerId"`
	State        string `gorm:"size:16;default:pending" json:"state"`
}

// Reminder is a scheduled alarm the client mirrors on-device.
type Reminder struct {
	Base
	UserID string    `gorm:"size:36;not null;index" json:"userId"`
	Kind   string    `gorm:"size:24;not null" json:"kind"` // tournament|match|daily
	RefID  string    `gorm:"size:36;index" json:"refId"`
	FireAt time.Time `gorm:"not null;index" json:"fireAt"`
	Sent   bool      `gorm:"default:false;index" json:"sent"`
	Meta   string    `gorm:"type:text" json:"-"`
}

// Report is a player complaint awaiting moderation.
type Report struct {
	Base
	ReporterID   string `gorm:"size:36;not null;index" json:"reporterId"`
	TargetUserID string `gorm:"size:36;index" json:"targetUserId"`
	MessageID    string `gorm:"size:36;index" json:"messageId"`
	Reason       string `gorm:"size:32;not null" json:"reason"`
	Detail       string `gorm:"size:500" json:"detail"`
	State        string `gorm:"size:16;default:open;index" json:"state"`
}

// AuditLog records every privileged action, so moderation is reviewable.
type AuditLog struct {
	Base
	ActorID    string `gorm:"size:36;index" json:"actorId"`
	Action     string `gorm:"size:64;not null;index" json:"action"`
	TargetType string `gorm:"size:32" json:"targetType"`
	TargetID   string `gorm:"size:64" json:"targetId"`
	Meta       string `gorm:"type:text" json:"-"`
}
