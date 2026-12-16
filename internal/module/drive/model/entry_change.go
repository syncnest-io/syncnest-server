package model

import (
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

// EntryChangeKind identifies how a synchronized entry changed. Every kind is
// additive: older desktop clients that do not understand a value can skip the
// record and keep advancing their cursor.
type EntryChangeKind string

const (
	EntryChangeKindCreated EntryChangeKind = "created"
	EntryChangeKindUpdated EntryChangeKind = "updated"
	EntryChangeKindMoved   EntryChangeKind = "moved"
	EntryChangeKindDeleted EntryChangeKind = "deleted"
)

// IsValid reports whether the kind is understood by the change log writer.
func (k EntryChangeKind) IsValid() bool {
	switch k {
	case EntryChangeKindCreated, EntryChangeKindUpdated, EntryChangeKindMoved, EntryChangeKindDeleted:
		return true
	default:
		return false
	}
}

// EntryChange is an immutable synchronization event. Its database ID is the
// monotonically increasing cursor consumed by desktop clients.
type EntryChange struct {
	db.Model
	OwnerID      int64  `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_owner_folder_sequence,priority:1" json:"owner_id,string"`
	FolderID     int64  `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_owner_folder_sequence,priority:2" json:"folder_id,string"`
	EntryID      int64  `gorm:"type:bigint unsigned;not null;index:idx_drive_entry_changes_entry" json:"entry_id,string"`
	RelativePath string `gorm:"type:text;not null" json:"relative_path"`
	// PreviousRelativePath is set only for moved records. Consumers rename the
	// local subtree from the previous path to RelativePath.
	PreviousRelativePath string          `gorm:"type:text;not null;default:''" json:"previous_relative_path"`
	Kind                 EntryChangeKind `gorm:"type:varchar(16);not null;index:idx_drive_entry_changes_kind" json:"kind"`
	EntryKind            EntryKind       `gorm:"type:varchar(16);not null" json:"entry_kind"`
	Revision             uint64          `gorm:"type:bigint unsigned;not null" json:"revision"`
	ChangedAt            time.Time       `gorm:"type:datetime(3);not null" json:"changed_at"`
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
