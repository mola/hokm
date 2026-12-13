// Package realtime owns live play: signed session and socket tickets, the
// matchmaking queue, and one actor per table.
//
// A table is a goroutine that owns its engine state. Everything that can change
// it arrives on a channel, so there is no lock around the rules and no way to
// observe a half-applied move.
package realtime

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// TokenKind separates the long-lived session token from the one-shot socket
// ticket, so a leaked ticket cannot be replayed against the REST API.
type TokenKind string

const (
	TokenAccess TokenKind = "access"
	TokenTicket TokenKind = "ticket"
)

// Claims travel inside a signed token.
type Claims struct {
	Sub   string `json:"sub"`
	Typ   string `json:"typ"`
	Exp   int64  `json:"exp"`
	Table string `json:"tbl,omitempty"`
}

// Signer issues and verifies HMAC-SHA256 tokens. No database is involved: a
// guest identity is derived from the device, which is enough to seat a player.
// Account login replaces the subject, not this mechanism.
type Signer struct {
	secret []byte
}

// NewSigner copies the secret so the caller cannot mutate it later.
func NewSigner(secret []byte) *Signer {
	return &Signer{secret: append([]byte(nil), secret...)}
}

// RandomSecret returns a 32-byte secret for deployments that did not set one.
func RandomSecret() []byte {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("realtime: no entropy: %v", err))
	}
	return b
}

// Sign builds "v1.<payload>.<mac>" for a subject.
func (s *Signer) Sign(sub string, kind TokenKind, ttl time.Duration, table string) string {
	c := Claims{Sub: sub, Typ: string(kind), Exp: time.Now().Add(ttl).Unix(), Table: table}
	raw, err := json.Marshal(c)
	if err != nil {
		panic(fmt.Sprintf("realtime: cannot sign: %v", err))
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(body))
	return "v1." + body + "." + hex.EncodeToString(mac.Sum(nil))
}

// Verify checks the signature, the kind and the expiry.
func (s *Signer) Verify(tok string, kind TokenKind) (Claims, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return Claims{}, errors.New("malformed token")
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[1]))
	if !hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(parts[2])) {
		return Claims{}, errors.New("bad signature")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, errors.New("malformed token")
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return Claims{}, errors.New("malformed token")
	}
	if c.Typ != string(kind) {
		return Claims{}, fmt.Errorf("token is %q, need %q", c.Typ, kind)
	}
	if time.Now().Unix() > c.Exp {
		return Claims{}, errors.New("token expired")
	}
	return c, nil
}

// GuestSubject derives a stable, opaque subject from a device identifier, so the
// same device keeps the same seat identity across restarts.
func GuestSubject(deviceID string) string {
	sum := sha256.Sum256([]byte("guest:" + deviceID))
	return "g_" + hex.EncodeToString(sum[:12])
}
