//go:generate mockgen -source $GOFILE -destination ./dao_mock.go -package $GOPACKAGE
package drive

import (
	"context"
	"time"

	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

type SummaryDAO interface {
	GetSystemSummary(ctx context.Context, since time.Time) (model.SystemSummary, error)
	GetOwnerSummary(ctx context.Context, ownerID int64) (model.OwnerSummary, error)
	ListRootFolders(ctx context.Context, ownerID int64) ([]model.FolderSummary, error)
}

type BlobDAO interface {
	Create(ctx context.Context, m *model.Blob, opts ...db.Option) error
	Update(ctx context.Context, filter *model.BlobFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.Blob, update map[string]any) error
	Count(ctx context.Context, filter *model.BlobFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.BlobFilter, opts ...db.Option) ([]*model.Blob, error)
	FindOneByID(ctx context.Context, id int64) (*model.Blob, error)
	FindOne(ctx context.Context, filter *model.BlobFilter, opts ...db.Option) (*model.Blob, error)
	Delete(ctx context.Context, filter *model.BlobFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.Blob) error
}

type BlobVariantDAO interface {
	Create(ctx context.Context, m *model.BlobVariant, opts ...db.Option) error
	Update(ctx context.Context, filter *model.BlobVariantFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.BlobVariant, update map[string]any) error
	FindOne(ctx context.Context, filter *model.BlobVariantFilter, opts ...db.Option) (*model.BlobVariant, error)
}

type EntryDAO interface {
	Create(ctx context.Context, m *model.Entry, opts ...db.Option) error
	Update(ctx context.Context, filter *model.EntryFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.Entry, update map[string]any) error
	Count(ctx context.Context, filter *model.EntryFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.EntryFilter, opts ...db.Option) ([]*model.Entry, error)
	FindOneByID(ctx context.Context, id int64) (*model.Entry, error)
	FindOne(ctx context.Context, filter *model.EntryFilter, opts ...db.Option) (*model.Entry, error)
	Delete(ctx context.Context, filter *model.EntryFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.Entry) error
	DeleteTree(ctx context.Context, ownerID, folderID, entryID int64, expectedRevision uint64, relativePath string) (int64, error)
	CreateWithChange(ctx context.Context, entry *model.Entry, change *model.EntryChange) error
	UpdateWithChange(ctx context.Context, filter *model.EntryFilter, update map[string]any, change *model.EntryChange) (int64, error)
	MoveWithChange(ctx context.Context, ownerID, folderID, entryID int64, expectedRevision uint64, newParentID int64, newName string, change *model.EntryChange) (model.Entry, error)
}

type EntryChangeDAO interface {
	Find(ctx context.Context, filter *model.EntryChangeFilter, opts ...db.Option) ([]*model.EntryChange, error)
}

type FolderDAO interface {
	Create(ctx context.Context, m *model.Folder, opts ...db.Option) error
	Update(ctx context.Context, filter *model.FolderFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.Folder, update map[string]any) error
	Count(ctx context.Context, filter *model.FolderFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.FolderFilter, opts ...db.Option) ([]*model.Folder, error)
	FindOneByID(ctx context.Context, id int64) (*model.Folder, error)
	FindOne(ctx context.Context, filter *model.FolderFilter, opts ...db.Option) (*model.Folder, error)
	Delete(ctx context.Context, filter *model.FolderFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.Folder) error
	DeleteTree(ctx context.Context, ownerID, folderID int64, expectedRevision uint64) (int64, error)
}

type UploadSessionDAO interface {
	Create(ctx context.Context, m *model.UploadSession, opts ...db.Option) error
	Update(ctx context.Context, filter *model.UploadSessionFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.UploadSession, update map[string]any) error
	Count(ctx context.Context, filter *model.UploadSessionFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.UploadSessionFilter, opts ...db.Option) ([]*model.UploadSession, error)
	FindOneByID(ctx context.Context, id int64) (*model.UploadSession, error)
	FindOne(ctx context.Context, filter *model.UploadSessionFilter, opts ...db.Option) (*model.UploadSession, error)
	Delete(ctx context.Context, filter *model.UploadSessionFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.UploadSession) error
}

type UploadPartDAO interface {
	Create(ctx context.Context, m *model.UploadPart, opts ...db.Option) error
	Update(ctx context.Context, filter *model.UploadPartFilter, update map[string]any) (int64, error)
	UpdateOne(ctx context.Context, m *model.UploadPart, update map[string]any) error
	Count(ctx context.Context, filter *model.UploadPartFilter, opts ...db.Option) (int64, error)
	Find(ctx context.Context, filter *model.UploadPartFilter, opts ...db.Option) ([]*model.UploadPart, error)
	FindOneByID(ctx context.Context, id int64) (*model.UploadPart, error)
	FindOne(ctx context.Context, filter *model.UploadPartFilter, opts ...db.Option) (*model.UploadPart, error)
	Delete(ctx context.Context, filter *model.UploadPartFilter) (int64, error)
	DeleteOne(ctx context.Context, m *model.UploadPart) error
}
