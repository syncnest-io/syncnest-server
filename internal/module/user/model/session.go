package model

import (
	"database/sql"
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

// Session stores the opaque session identifier needed to revoke a cache entry,
// while refresh token material remains hashed.
type Session struct {
	db.Model
	UserID                    int64        `gorm:"type:bigint unsigned;not null;index:idx_user_sessions_user_expires,priority:1" json:"user_id,string"`
	SessionID                 string       `gorm:"type:char(43);not null;uniqueIndex:uk_user_sessions_session_id" json:"-"`
	TokenHash                 string       `gorm:"type:char(64);not null;uniqueIndex:uk_user_sessions_token_hash" json:"-"`
	DeviceName                string       `gorm:"type:varchar(120);not null;default:''" json:"device_name"`
	Platform                  string       `gorm:"type:varchar(40);not null;default:''" json:"platform"`
	AppVersion                string       `gorm:"type:varchar(40);not null;default:''" json:"app_version"`
	ExpiresAt                 time.Time    `gorm:"type:datetime(3);not null;index:idx_user_sessions_user_expires,priority:2;index:idx_user_sessions_expires" json:"expires_at"`
	LastSeenAt                time.Time    `gorm:"type:datetime(3);not null;index:idx_user_sessions_last_seen" json:"last_seen_at"`
	RevokedAt                 sql.NullTime `gorm:"type:datetime(3);index:idx_user_sessions_revoked" json:"revoked_at"`
	DeviceEncryptionPublicKey []byte       `gorm:"type:blob" json:"-"`
	DeviceSigningPublicKey    []byte       `gorm:"type:blob" json:"-"`
	PairingID                 string       `gorm:"type:char(43);index:idx_user_sessions_pairing" json:"-"`
	PairingExpiresAt          sql.NullTime `gorm:"type:datetime(3);index:idx_user_sessions_pairing_expires" json:"-"`
	PairingSourceSessionID    string       `gorm:"type:char(43)" json:"-"`
	PairingBundle             []byte       `gorm:"type:blob" json:"-"`
	PairingSignature          []byte       `gorm:"type:blob" json:"-"`
}

func (Session) TableName() string {
	return "user_sessions"
}

type SessionFilter struct {
	ID        db.F[int64]
	UserID    db.F[int64]
	SessionID db.F[string]
	TokenHash db.F[string]
	ExpiresAt db.F[time.Time]
	RevokedAt db.F[sql.NullTime]
}

// SessionDevice identifies the client that created a session.
type SessionDevice struct {
	Name                string
	Platform            string
	AppVersion          string
	EncryptionPublicKey []byte
	SigningPublicKey    []byte
}

type SessionInfo struct {
	ID         string
	Label      string
	DeviceName string
	Platform   string
	AppVersion string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastSeenAt time.Time
	Current    bool
}
