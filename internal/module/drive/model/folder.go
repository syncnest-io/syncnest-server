package model

import (
	"database/sql"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

// Folder is a synchronization root. Its descendants are stored as Entries;
// entries with ParentID zero are direct children of this root.
type Folder struct {
	KeyEnvelope []byte `gorm:"type:blob" json:"-"`
	db.Model
	OwnerID         int64        `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_folders_name,priority:1;index:idx_drive_folders_owner" json:"owner_id,string"`
	Name            string       `gorm:"type:varchar(512);not null;default:'';uniqueIndex:uk_drive_folders_name,priority:2" json:"name"`
	Revision        uint64       `gorm:"type:bigint unsigned;not null;default:1" json:"revision"`
	ClientUpdatedAt sql.NullTime `gorm:"type:datetime(3)" json:"client_updated_at"`
}

func (Folder) TableName() string {
	return "drive_folders"
}

type FolderFilter struct {
	ID       db.F[int64]
	OwnerID  db.F[int64]
	Name     db.F[string]
	Revision db.F[uint64]
}
