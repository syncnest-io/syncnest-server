package model

import (
	"io"
	"time"
)

type AddFolderParams struct {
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

type UploadFileParams struct {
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
	Content             io.Reader
}
