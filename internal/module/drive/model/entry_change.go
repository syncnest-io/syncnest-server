package model

import (
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryChangeKind string

const EntryChangeKindDeleted EntryChangeKind = "deleted"

// EntryChange is an immutable synchronization event. Its database ID is the
// monotonically increasing cursor consumed by desktop clients.
type EntryChange struct {
	db.Model
	OwnerID      int64           `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_owner_folder_sequence,priority:1" json:"owner_id,string"`
	FolderID     int64           `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_owner_folder_sequence,priority:2" json:"folder_id,string"`
	EntryID      int64           `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_entry" json:"entry_id,string"`
	RelativePath string          `gorm:"type:text;not null" json:"relative_path"`
	Kind         EntryChangeKind `gorm:"type:varchar(16);not null;index:idx_drive_entry_changes_kind" json:"kind"`
	EntryKind    EntryKind       `gorm:"type:varchar(16);not null" json:"entry_kind"`
	Revision     uint64          `gorm:"type:bigint unsigned;not null" json:"revision"`
	ChangedAt    time.Time       `gorm:"type:datetime(3);not null" json:"changed_at"`
}

func (EntryChange) TableName() string {
	return "drive_entry_changes"
}

type EntryChangeFilter struct {
	ID       db.F[int64]
	OwnerID  db.F[int64]
	FolderID db.F[int64]
	EntryID  db.F[int64]
	Kind     db.F[EntryChangeKind]
}

type EntryChangesPage struct {
	Changes      []EntryChange
	NextSequence uint64
	HasMore      bool
}
