package model

import (
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type UploadPartStatus string

const (
	UploadPartStatusPending   UploadPartStatus = "pending"
	UploadPartStatusCompleted UploadPartStatus = "completed"
)

// UploadPart records one successfully accepted chunk. The unique index makes
// retrying the same part number safe at the persistence boundary.
type UploadPart struct {
	db.Model
	UploadID   int64            `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_upload_parts_number,priority:1;index:idx_drive_upload_parts_upload" json:"upload_id,string"`
	PartNumber uint32           `gorm:"type:int unsigned;not null;default:0;uniqueIndex:uk_drive_upload_parts_number,priority:2" json:"part_number"`
	Offset     uint64           `gorm:"type:bigint unsigned;not null;default:0" json:"offset"`
	Size       uint64           `gorm:"type:bigint unsigned;not null;default:0" json:"size"`
	Checksum   string           `gorm:"type:varchar(128);not null;default:''" json:"checksum"`
	StorageKey string           `gorm:"type:varchar(512);not null;default:''" json:"storage_key"`
	ETag       string           `gorm:"type:varchar(255);not null;default:''" json:"etag"`
	Status     UploadPartStatus `gorm:"type:varchar(16);not null;default:'pending'" json:"status"`
}

func (UploadPart) TableName() string {
	return "drive_upload_parts"
}

type UploadPartFilter struct {
	ID       db.F[int64]
	UploadID db.F[int64]
}
