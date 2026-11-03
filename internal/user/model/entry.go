package model

import (
	"time"

	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type EntryKind string

const (
	EntryKindFile      EntryKind = "file"
	EntryKindDirectory EntryKind = "directory"
)

// Entry is the user-visible file or directory in the drive namespace.
// ParentID is zero for an entry directly below a user's root directory.
type Entry struct {
	db.Model
	OwnerID         int64      `gorm:"type:bigint unsigned;not null;uniqueIndex:uk_drive_entries_name,priority:1;index:idx_drive_entries_owner_updated,priority:1" json:"owner_id,string"`
	ParentID        int64      `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_entries_name,priority:2;index:idx_drive_entries_parent" json:"parent_id,string"`
	Name            string     `gorm:"type:varchar(255);not null;uniqueIndex:uk_drive_entries_name,priority:3" json:"name"`
	Kind            EntryKind  `gorm:"type:varchar(16);not null;index:idx_drive_entries_kind" json:"kind"`
	BlobID          *int64     `gorm:"type:bigint unsigned;index:idx_drive_entries_blob" json:"blob_id,omitempty,string"`
	Size            uint64     `gorm:"type:bigint unsigned;not null;default:0" json:"size"`
	MediaType       string     `gorm:"type:varchar(255);not null;default:''" json:"media_type"`
	Revision        uint64     `gorm:"type:bigint unsigned;not null;default:1;index:idx_drive_entries_owner_updated,priority:2" json:"revision"`
	ClientUpdatedAt *time.Time `gorm:"type:datetime(3)" json:"client_updated_at,omitempty"`
}

func (Entry) TableName() string {
	return "drive_entries"
}
