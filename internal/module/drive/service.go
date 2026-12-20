//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package drive

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

var (
	ErrChecksumMismatch    = errors.New("file checksum does not match")
	ErrBlobVariantNotFound = errors.New("blob variant not found")
	ErrInvalidBlobVariant  = errors.New("invalid blob variant")
	ErrEntryExists         = errors.New("drive entry already exists")
	ErrEntryNotFound       = errors.New("drive entry not found")
	ErrDirectoryNotFound   = errors.New("drive directory not found")
	ErrFolderNotFound      = errors.New("folder not found")
	ErrInvalidFolder       = errors.New("invalid folder")
	ErrInvalidUpload       = errors.New("invalid file upload")
	ErrRevisionConflict    = errors.New("drive entry revision conflict")
	ErrUploadNotFound      = errors.New("upload session not found")
	ErrUploadExpired       = errors.New("upload session expired")
	ErrUploadState         = errors.New("invalid upload session state")
	ErrUploadOffset        = errors.New("upload offset is not resumable")
	ErrUploadIncomplete    = errors.New("upload content is incomplete")
)

type ReadSeekCloser interface {
	io.Reader
	io.Seeker
	io.Closer
}

type Service interface {
	AddFolder(ctx context.Context, params model.AddFolderParams) (model.Folder, error)
	RenameFolder(ctx context.Context, ownerID, folderID int64, name string, expectedRevision uint64) (model.Folder, error)
	RotateFolderKey(ctx context.Context, ownerID, folderID int64, expectedRevision uint64, keyEnvelope []byte) (model.Folder, error)
	AddDirectory(ctx context.Context, params model.AddDirectoryParams) (model.Entry, error)
	DeleteEntry(ctx context.Context, ownerID, folderID, entryID int64, expectedRevision uint64) error
	MoveEntry(ctx context.Context, params model.MoveEntryParams) (model.Entry, error)
	DeleteFolder(ctx context.Context, ownerID, folderID int64, expectedRevision uint64) error
	ListDirectory(ctx context.Context, ownerID, folderID int64, relativePath string) ([]model.Entry, error)
	ListEntryChanges(ctx context.Context, ownerID, folderID int64, afterSequence uint64, pageSize uint32) (model.EntryChangesPage, error)
	LatestEntryChangeCursor(ctx context.Context, ownerID, folderID int64) (uint64, error)
	ResolveDownload(ctx context.Context, ownerID, folderID int64, relativePath string) (model.Entry, error)
	OpenDownload(ctx context.Context, ownerID, entryID int64, revision uint64) (model.Entry, ReadSeekCloser, error)
	PutBlobVariant(ctx context.Context, ownerID int64, params model.PutBlobVariantParams) (model.BlobVariant, error)
	GetBlobVariant(ctx context.Context, ownerID, folderID int64, relativePath, variant string) (model.BlobVariantContent, error)
	GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error)
	ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error)
	ListUploadSessions(ctx context.Context, limit int) ([]model.UploadSession, error)
	GetSystemSummary(ctx context.Context, since time.Time) (model.SystemSummary, error)
	PrepareUpload(ctx context.Context, params model.PrepareUploadParams) (model.UploadSession, error)
	// UploadContent appends content to a resumable upload session starting at
	// offset. A zero total means that the request did not include Content-Range.
	// When a total is present, the range and content length are checked against
	// the upload session metadata before any bytes are stored. The stored bytes
	// survive cancellation so the next call continues.
	UploadContent(ctx context.Context, ownerID, uploadID int64, offset, end, total uint64, contentLength int64, content io.Reader) error
	CompleteUpload(ctx context.Context, ownerID, uploadID int64) (model.Entry, error)
	AbortUpload(ctx context.Context, ownerID, uploadID int64) error
}
