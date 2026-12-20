package model

import (
	"database/sql"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryKind string

const (
	EntryKindFile      EntryKind = "file"
	EntryKindDirectory EntryKind = "directory"
)

// Entry is a file or nested directory below a Folder synchronization root.
// ParentID is zero for an entry directly below its Folder.
type Entry struct {
	EncryptedMetadata []byte `gorm:"type:blob" json:"-"`
	db.Model
	OwnerID         int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_entries_owner_updated,priority:1;index:idx_drive_entries_owner_folder,priority:1" json:"owner_id,string"`
	FolderID        int64        `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_entries_name,priority:1;index:idx_drive_entries_folder_parent,priority:1;index:idx_drive_entries_owner_folder,priority:2" json:"folder_id,string"`
	ParentID        int64        `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_entries_name,priority:2;index:idx_drive_entries_parent;index:idx_drive_entries_folder_parent,priority:2" json:"parent_id,string"`
	Name            string       `gorm:"type:varchar(512);not null;default:'';uniqueIndex:uk_drive_entries_name,priority:3" json:"name"`
	Kind            EntryKind    `gorm:"type:varchar(16);not null;default:'file';index:idx_drive_entries_kind;index:idx_drive_entries_owner_folder,priority:3" json:"kind"`
	BlobID          int64        `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_entries_blob" json:"blob_id,string"`
	Size            uint64       `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_entries_owner_folder,priority:4" json:"size"`
	MediaType       string       `gorm:"type:varchar(255);not null;default:''" json:"media_type"`
	Revision        uint64       `gorm:"type:bigint unsigned;not null;default:1;index:idx_drive_entries_owner_updated,priority:2" json:"revision"`
	ClientUpdatedAt sql.NullTime `gorm:"type:datetime(3)" json:"client_updated_at"`
	ContentHash     string       `gorm:"-" json:"content_hash"`
}

func (Entry) TableName() string {
	return "drive_entries"
}

type EntryFilter struct {
	ID       db.F[int64]
	OwnerID  db.F[int64]
	FolderID db.F[int64]
	ParentID db.F[int64]
	Name     db.F[string]
	Revision db.F[uint64]
}
