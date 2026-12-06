package model

import "github.com/syncnest-io/syncnest-server/pkg/db"

type BlobVariantState string

const (
	BlobVariantStatePending BlobVariantState = "pending"
	BlobVariantStateReady   BlobVariantState = "ready"
	BlobVariantStateFailed  BlobVariantState = "failed"
)

// BlobVariant relates immutable source content to a derived Blob.
// Authorization still flows through an Entry that references SourceBlobID.
type BlobVariant struct {
	db.Model
	SourceBlobID int64            `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_drive_blob_variants_source,priority:1;index:idx_drive_blob_variants_source" json:"source_blob_id,string"`
	Variant      string           `gorm:"type:varchar(64);not null;default:'';uniqueIndex:uk_drive_blob_variants_source,priority:2" json:"variant"`
	BlobID       int64            `gorm:"type:bigint unsigned;not null;default:0;index:idx_drive_blob_variants_blob" json:"blob_id,string"`
	State        BlobVariantState `gorm:"type:varchar(16);not null;default:'pending';index:idx_drive_blob_variants_state" json:"state"`
	MediaType    string           `gorm:"type:varchar(255);not null;default:''" json:"media_type"`
	Width        uint32           `gorm:"type:int unsigned;not null;default:0" json:"width"`
	Height       uint32           `gorm:"type:int unsigned;not null;default:0" json:"height"`
	LastError    string           `gorm:"type:varchar(512);not null;default:''" json:"last_error"`
}

func (BlobVariant) TableName() string {
	return "drive_blob_variants"
}

type BlobVariantFilter struct {
	ID           db.F[int64]
	SourceBlobID db.F[int64]
	Variant      db.F[string]
	BlobID       db.F[int64]
	State        db.F[BlobVariantState]
}

type PutBlobVariantParams struct {
	EntryID       int64
	EntryRevision uint64
	Variant       string
	Content       []byte
	ContentHash   string
	MediaType     string
	Width         uint32
	Height        uint32
}

type BlobVariantContent struct {
	Variant   string
	Content   []byte
	MediaType string
	Width     uint32
	Height    uint32
}
