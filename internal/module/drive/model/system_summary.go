package model

type SystemSummary struct {
	FolderCount          uint64
	FileCount            uint64
	LogicalStorageBytes  uint64
	BlobCount            uint64
	PhysicalStorageBytes uint64
	PendingBlobCount     uint64
	FailedBlobCount      uint64
	DeletingBlobCount    uint64
	ActiveUploadCount    uint64
	CompletedUploadCount uint64
	FailedUploadCount    uint64
	ExpiredUploadCount   uint64
	AbortedUploadCount   uint64
}
