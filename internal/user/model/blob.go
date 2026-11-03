package model

import (
	"time"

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
	ChecksumAlgorithm string     `gorm:"type:varchar(16);not null;uniqueIndex:uk_drive_blobs_digest,priority:1" json:"checksum_algorithm"`
	Checksum          string     `gorm:"type:varchar(128);not null;uniqueIndex:uk_drive_blobs_digest,priority:2" json:"checksum"`
	Size              uint64     `gorm:"type:bigint unsigned;not null;uniqueIndex:uk_drive_blobs_digest,priority:3" json:"size"`
	StorageBackend    string     `gorm:"type:varchar(32);not null;uniqueIndex:uk_drive_blobs_storage_key,priority:1" json:"storage_backend"`
	StorageKey        string     `gorm:"type:varchar(512);not null;uniqueIndex:uk_drive_blobs_storage_key,priority:2" json:"storage_key"`
	ETag              string     `gorm:"type:varchar(255);not null;default:''" json:"etag"`
	State             BlobState  `gorm:"type:varchar(16);not null;index:idx_drive_blobs_state" json:"state"`
	VerifiedAt        *time.Time `gorm:"type:datetime(3)" json:"verified_at,omitempty"`
}

func (Blob) TableName() string {
	return "drive_blobs"
}
