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
	ErrChecksumMismatch = errors.New("file checksum does not match")
	ErrEntryExists      = errors.New("drive entry already exists")
	ErrInvalidUpload    = errors.New("invalid file upload")
)

type UploadFileParams struct {
	OwnerID          int64
	ParentID         int64
	Name             string
	MediaType        string
	ExpectedSize     uint64
	ExpectedChecksum string
	ClientUpdatedAt  time.Time
	Content          io.Reader
}

type Service interface {
	UploadFile(ctx context.Context, params UploadFileParams) (model.Entry, error)
}
