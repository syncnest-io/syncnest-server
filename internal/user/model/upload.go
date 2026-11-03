package model

import (
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadStatus string

const (
	UploadStatusInitiated  UploadStatus = "initiated"
	UploadStatusUploading  UploadStatus = "uploading"
	UploadStatusCompleting UploadStatus = "completing"
	UploadStatusCompleted  UploadStatus = "completed"
	UploadStatusAborted    UploadStatus = "aborted"
	UploadStatusExpired    UploadStatus = "expired"
	UploadStatusFailed     UploadStatus = "failed"
)

type UploadPartStatus string

const (
	UploadPartStatusPending   UploadPartStatus = "pending"
	UploadPartStatusCompleted UploadPartStatus = "completed"
)

// UploadSession persists upload progress so retries and resumable uploads are
// idempotent. EntryID and BlobID are populated only after finalization.
type UploadSession struct {
	db.Model
	OwnerID          int64        `gorm:"type:bigint unsigned;not null;index:idx_drive_uploads_owner_status,priority:1" json:"owner_id,string"`
	ParentID         int64        `gorm:"type:bigint unsigned;not null;default:0" json:"parent_id,string"`
	Name             string       `gorm:"type:varchar(255);not null" json:"name"`
	MediaType        string       `gorm:"type:varchar(255);not null;default:''" json:"media_type"`
	ExpectedSize     uint64       `gorm:"type:bigint unsigned;not null" json:"expected_size"`
	ReceivedSize     uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"received_size"`
	PartSize         uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"part_size"`
	ChecksumAlgorithm string       `gorm:"type:varchar(16);not null;default:''" json:"checksum_algorithm"`
	ExpectedChecksum string       `gorm:"type:varchar(128);not null;default:''" json:"expected_checksum"`
	StorageBackend   string       `gorm:"type:varchar(32);not null" json:"storage_backend"`
	StorageUploadID  string       `gorm:"type:varchar(255);not null;default:''" json:"storage_upload_id"`
	TemporaryKey     string       `gorm:"type:varchar(512);not null" json:"temporary_key"`
	Status           UploadStatus `gorm:"type:varchar(16);not null;index:idx_drive_uploads_owner_status,priority:2;index:idx_drive_uploads_status_expiry,priority:1" json:"status"`
	ExpiresAt        time.Time    `gorm:"type:datetime(3);not null;index:idx_drive_uploads_status_expiry,priority:2" json:"expires_at"`
	CompletedAt      *time.Time   `gorm:"type:datetime(3)" json:"completed_at,omitempty"`
	EntryID          *int64       `gorm:"type:bigint unsigned;index:idx_drive_uploads_entry" json:"entry_id,omitempty,string"`
	BlobID           *int64       `gorm:"type:bigint unsigned;index:idx_drive_uploads_blob" json:"blob_id,omitempty,string"`
}

func (UploadSession) TableName() string {
	return "drive_upload_sessions"
}

// UploadPart records one successfully accepted chunk. The unique index makes
// retrying the same part number safe at the persistence boundary.
type UploadPart struct {
	db.Model
	UploadID  int64            `gorm:"type:bigint unsigned;not null;uniqueIndex:uk_drive_upload_parts_number,priority:1;index:idx_drive_upload_parts_upload" json:"upload_id,string"`
	PartNumber uint32           `gorm:"type:int unsigned;not null;uniqueIndex:uk_drive_upload_parts_number,priority:2" json:"part_number"`
	Offset     uint64           `gorm:"type:bigint unsigned;not null" json:"offset"`
	Size       uint64           `gorm:"type:bigint unsigned;not null" json:"size"`
	Checksum   string           `gorm:"type:varchar(128);not null;default:''" json:"checksum"`
	StorageKey string           `gorm:"type:varchar(512);not null;default:''" json:"storage_key"`
	ETag       string           `gorm:"type:varchar(255);not null;default:''" json:"etag"`
	Status     UploadPartStatus `gorm:"type:varchar(16);not null" json:"status"`
}

func (UploadPart) TableName() string {
	return "drive_upload_parts"
}
