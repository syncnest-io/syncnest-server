package model

import (
	"database/sql"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type BlobState string

const (
	BlobStatePending  BlobState = "pending"
	BlobStateReady    BlobState = "ready"
	BlobStateFailed   BlobState = "failed"
	BlobStateDeleting BlobState = "deleting"
)

// Blob describes a physical object in local or remote object storage.
// Authorization is based on Entry ownership, never on this record alone.
type Blob struct {
	db.Model
	ChecksumAlgorithm string       `gorm:"type:varchar(16);not null;default:'sha256';uniqueIndex:uk_drive_blobs_digest,priority:1" json:"checksum_algorithm"`
	Checksum          string       `gorm:"type:varchar(128);not null;default:'';uniqueIndex:uk_drive_blobs_digest,priority:2" json:"checksum"`
	Size              uint64       `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_blobs_digest,priority:3" json:"size"`
	StorageBackend    string       `gorm:"type:varchar(32);not null;default:'local';uniqueIndex:uk_drive_blobs_storage_key,priority:1" json:"storage_backend"`
	StorageKey        string       `gorm:"type:varchar(512);not null;default:'';uniqueIndex:uk_drive_blobs_storage_key,priority:2" json:"storage_key"`
	ETag              string       `gorm:"type:varchar(255);not null;default:''" json:"etag"`
	State             BlobState    `gorm:"type:varchar(16);not null;default:'pending';index:idx_drive_blobs_state" json:"state"`
	VerifiedAt        sql.NullTime `gorm:"type:datetime(3)" json:"verified_at"`
}

func (Blob) TableName() string {
	return "drive_blobs"
}

type BlobFilter struct {
	ID                db.F[int64]
	ChecksumAlgorithm db.F[string]
	Checksum          db.F[string]
	Size              db.F[uint64]
	StorageKey        db.F[string]
	StorageBackend    db.F[string]
}
