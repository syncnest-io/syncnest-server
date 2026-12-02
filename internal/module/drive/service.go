//go:generate mockgen -source $GOFILE -destination ./service_mock.go -package $GOPACKAGE
package drive

import (
	"context"
	"errors"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
)

var (
	ErrChecksumMismatch = errors.New("file checksum does not match")
	ErrEntryExists      = errors.New("drive entry already exists")
	ErrInvalidFolder    = errors.New("invalid folder")
	ErrInvalidUpload    = errors.New("invalid file upload")
)

type Service interface {
	AddFolder(ctx context.Context, params model.AddFolderParams) (model.Entry, error)
	GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error)
	ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error)
	UploadFile(ctx context.Context, params model.UploadFileParams) (model.Entry, error)
}
