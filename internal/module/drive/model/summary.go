package model

import "time"

type OwnerSummary struct {
	FolderCount          uint64
	FileCount            uint64
	StorageBytes         uint64
	LastContentUpdatedAt time.Time
}

type FolderSummary struct {
	Folder       Folder
	FileCount    uint64
	StorageBytes uint64
	UpdatedAt    time.Time
}
