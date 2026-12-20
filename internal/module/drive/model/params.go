package model

import "time"

type AddFolderParams struct {
	KeyEnvelope     []byte
	OwnerID         int64
	Name            string
	ClientUpdatedAt time.Time
}

type AddDirectoryParams struct {
	OwnerID         int64
	FolderID        int64
	ParentID        int64
	Name            string
	ClientUpdatedAt time.Time
}

type MoveEntryParams struct {
	OwnerID          int64
	FolderID         int64
	EntryID          int64
	ExpectedRevision uint64
	ParentID         int64
	Name             string
}

type PrepareUploadParams struct {
	EncryptedMetadata   []byte
	OwnerID             int64
	FolderID            int64
	ParentID            int64
	Name                string
	MediaType           string
	ExpectedSize        uint64
	ExpectedChecksum    string
	ExpectedEntryID     int64
	ExpectedRevision    uint64
	ExpectedContentHash string
	ClientUpdatedAt     time.Time
}
