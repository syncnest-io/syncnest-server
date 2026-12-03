package model

import "github.com/syncnest-io/syncnest-server/pkg/db"

// Folder records a root directory explicitly added by a user. EntryID is
// globally unique and points to an owner-matched root directory entry;
// descendants remain in drive_entries.
type Folder struct {
	db.Model
	OwnerID int64 `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_folders_owner" json:"owner_id,string"`
	EntryID int64 `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_folders_entry" json:"entry_id,string"`
}

func (Folder) TableName() string {
	return "drive_folders"
}

type FolderFilter struct {
	ID      db.F[int64]
	OwnerID db.F[int64]
	EntryID db.F[int64]
}
