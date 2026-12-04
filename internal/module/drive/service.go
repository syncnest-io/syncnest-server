//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package drive

import (
	"context"
	"errors"
	"io"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

var (
	ErrChecksumMismatch  = errors.New("file checksum does not match")
	ErrEntryExists       = errors.New("drive entry already exists")
	ErrDirectoryNotFound = errors.New("drive directory not found")
	ErrFolderNotFound    = errors.New("folder not found")
	ErrInvalidFolder     = errors.New("invalid folder")
	ErrInvalidUpload     = errors.New("invalid file upload")
	ErrRevisionConflict  = errors.New("drive entry revision conflict")
)

type Service interface {
	AddFolder(ctx context.Context, params model.AddFolderParams) (model.Folder, error)
	RenameFolder(ctx context.Context, ownerID, folderID int64, name string, expectedRevision uint64) (model.Folder, error)
	AddDirectory(ctx context.Context, params model.AddDirectoryParams) (model.Entry, error)
	DeleteFolder(ctx context.Context, ownerID, folderID int64, expectedRevision uint64) error
	ListDirectory(ctx context.Context, ownerID, folderID int64, relativePath string) ([]model.Entry, error)
	DownloadFile(ctx context.Context, ownerID, folderID int64, relativePath string) (model.Entry, io.ReadCloser, error)
	GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error)
	ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error)
	UploadFile(ctx context.Context, params model.UploadFileParams) (model.Entry, error)
}
