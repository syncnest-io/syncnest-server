package model

import "github.com/syncnest-io/syncnest-server/pkg/db"

// UserPolicy contains the storage and transfer limits for one user. UserID 0
// is the singleton system default used when a user has no override.
type UserPolicy struct {
	db.Model
	UserID               int64  `gorm:"type:bigint unsigned;not null;default:0;uniqueIndex:uk_user_policies_user" json:"user_id,string"`
	QuotaBytes           uint64 `gorm:"type:bigint unsigned;not null;default:0" json:"quota_bytes"`
	MaxFileSizeBytes     uint64 `gorm:"type:bigint unsigned;not null;default:10737418240" json:"max_file_size_bytes"`
	MaxConcurrentUploads uint32 `gorm:"type:int unsigned;not null;default:0" json:"max_concurrent_uploads"`
	DailyUploadBytes     uint64 `gorm:"type:bigint unsigned;not null;default:0" json:"daily_upload_bytes"`
	DailyUploadCount     uint32 `gorm:"type:int unsigned;not null;default:0" json:"daily_upload_count"`
}

func (UserPolicy) TableName() string { return "user_policies" }

type UserPolicyFilter struct {
	ID     db.F[int64]
	UserID db.F[int64]
}

type UserPolicyParams struct {
	UserID               int64
	QuotaBytes           uint64
	MaxFileSizeBytes     uint64
	MaxConcurrentUploads uint32
	DailyUploadBytes     uint64
	DailyUploadCount     uint32
}

// DefaultPolicy is intentionally permissive except for the existing 10 GiB
// per-file safety limit. A zero quota or upload counter means unlimited.
func DefaultPolicy() UserPolicy {
	return UserPolicy{MaxFileSizeBytes: 10 << 30}
}
