// Package store owns the persistence layer. One ORM configuration serves both
// PostgreSQL (production) and SQLite (tests, offline server, small installs),
// which forces a deliberate lowest-common-denominator style: no JSONB
// operators, no arrays, no dialect-specific upserts. Payloads that are only
// ever read whole live in TEXT columns.
package store

import (
	"fmt"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open connects to the configured database.
func Open(driver, dsn string) (*gorm.DB, error) {
	cfg := &gorm.Config{
		Logger:  logger.Discard,
		NowFunc: func() time.Time { return time.Now().UTC() },
	}

	var db *gorm.DB
	var err error
	switch driver {
	case "sqlite":
		db, err = gorm.Open(sqlite.Open(dsn), cfg)
	case "postgres":
		db, err = gorm.Open(postgres.Open(dsn), cfg)
	default:
		return nil, fmt.Errorf("store: unsupported driver %q", driver)
	}
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", driver, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("store: unwrap pool: %w", err)
	}
	if driver == "sqlite" {
		// SQLite has a single writer; a wider pool only produces lock errors.
		sqlDB.SetMaxOpenConns(1)
	} else {
		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(5)
	}
	sqlDB.SetConnMaxLifetime(time.Hour)

	return db, nil
}

// Ping verifies the connection, used by the readiness probe.
func Ping(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}

// Migrate creates or updates the schema. Production runs the versioned SQL in
// server/migrations; this path exists for development, tests and SQLite
// deployments where a single binary is the whole install.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(Models()...); err != nil {
		return fmt.Errorf("store: migrate: %w", err)
	}
	return nil
}

// Base is the identifier and timestamp block shared by every entity. IDs are
// UUIDv4 strings so a client can reference an entity before it is persisted and
// so SQLite and PostgreSQL behave identically.
type Base struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// BeforeCreate assigns an ID when the caller did not supply one.
func (b *Base) BeforeCreate(tx *gorm.DB) error {
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	return nil
}

// friendCodeAlphabet avoids characters that are read wrong aloud.
const friendCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewFriendCode derives a short, memorable code from a UUID. It is not a
// secret, only a handle to type into an "add friend" box.
func NewFriendCode() string {
	id := strings.ReplaceAll(uuid.NewString(), "-", "")
	out := make([]byte, 8)
	for i := 0; i < 8; i++ {
		v := strings.IndexByte("0123456789abcdef", id[i])
		if v < 0 {
			v = int(id[i])
		}
		out[i] = friendCodeAlphabet[v%len(friendCodeAlphabet)]
	}
	return string(out)
}

// BeforeCreate on User fills the friend code.
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if err := u.Base.BeforeCreate(tx); err != nil {
		return err
	}
	if u.FriendCode == "" {
		u.FriendCode = NewFriendCode()
	}
	return nil
}
