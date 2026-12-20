package model

import (
	"database/sql"
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadStatus string

const (
	UploadStatusInitiated  UploadStatus = "initiated"
	UploadStatusUploading  UploadStatus = "uploading"
	UploadStatusCompleting UploadStatus = "completing"
	UploadStatusCommitting UploadStatus = "committing"
	UploadStatusCompleted  UploadStatus = "completed"
	UploadStatusAborted    UploadStatus = "aborted"
	UploadStatusExpired    UploadStatus = "expired"
	UploadStatusFailed     UploadStatus = "failed"
)

// UploadSession persists upload progress so retries and resumable uploads are
// idempotent. EntryID and BlobID are populated only after finalization.
type UploadSession struct {
	EncryptedMetadata []byte `gorm:"type:blob" json:"-"`
	db.Model
	OwnerID             int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_uploads_owner_status,priority:1" json:"owner_id,string"`
	FolderID            int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_uploads_folder" json:"folder_id,string"`
	ParentID            int64        `gorm:"type:bigint unsigned;not null;default:0" json:"parent_id,string"`
	Name                string       `gorm:"type:varchar(512);not null;default:''" json:"name"`
	MediaType           string       `gorm:"type:varchar(255);not null;default:''" json:"media_type"`
	ExpectedSize        uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"expected_size"`
	ReceivedSize        uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"received_size"`
	PartSize            uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"part_size"`
	ChecksumAlgorithm   string       `gorm:"type:varchar(16);not null;default:'sha256'" json:"checksum_algorithm"`
	ExpectedChecksum    string       `gorm:"type:varchar(128);not null;default:''" json:"expected_checksum"`
	ExpectedEntryID     int64        `gorm:"type:bigint unsigned;not null;default:0" json:"expected_entry_id,string"`
	ExpectedRevision    uint64       `gorm:"type:bigint unsigned;not null;default:0" json:"expected_revision"`
	ExpectedContentHash string       `gorm:"type:varchar(128);not null;default:''" json:"expected_content_hash"`
	ClientUpdatedAt     sql.NullTime `gorm:"type:datetime(3)" json:"client_updated_at"`
	StorageBackend      string       `gorm:"type:varchar(32);not null;default:'local'" json:"storage_backend"`
	StorageUploadID     string       `gorm:"type:varchar(255);not null;default:''" json:"storage_upload_id"`
	TemporaryKey        string       `gorm:"type:varchar(512);not null;default:''" json:"temporary_key"`
	StorageCreated      bool         `gorm:"type:boolean;not null;default:false" json:"storage_created"`
	Status              UploadStatus `gorm:"type:varchar(16);not null;default:'initiated';index:idx_drive_uploads_owner_status,priority:2;index:idx_drive_uploads_status_expiry,priority:1" json:"status"`
	ExpiresAt           time.Time    `gorm:"type:datetime(3);not null;index:idx_drive_uploads_status_expiry,priority:2" json:"expires_at"`
	CompletedAt         sql.NullTime `gorm:"type:datetime(3)" json:"completed_at"`
	EntryID             int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_uploads_entry" json:"entry_id,string"`
	BlobID              int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_uploads_blob" json:"blob_id,string"`
}

func (UploadSession) TableName() string {
	return "drive_upload_sessions"
}

type UploadSessionFilter struct {
	ID       db.F[int64]
	OwnerID  db.F[int64]
	FolderID db.F[int64]
	ParentID db.F[int64]
	Status   db.F[UploadStatus]
}
