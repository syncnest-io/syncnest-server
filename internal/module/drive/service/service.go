package service

import (
	"context"
	"sync"

	"github.com/samber/do/v2"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	drivedao "github.com/syncnest-io/syncnest-server/internal/module/drive/dao"
	"github.com/syncnest-io/syncnest-server/internal/module/user"
	usermodel "github.com/syncnest-io/syncnest-server/internal/module/user/model"
	"github.com/syncnest-io/syncnest-server/pkg/storage"
)

type Service struct {
	blobs          drive.BlobDAO
	blobVariants   drive.BlobVariantDAO
	entries        drive.EntryDAO
	entryChanges   drive.EntryChangeDAO
	folders        drive.FolderDAO
	uploadSessions drive.UploadSessionDAO
	uploadParts    drive.UploadPartDAO
	summaries      drive.SummaryDAO
	storage        storage.ObjectStorage
	policies       user.Service

	// uploadLocks serializes content writes for one upload session in this
	// process so resumed requests cannot interleave at the same offset.
	uploadLocks sync.Map
}

var _ drive.Service = (*Service)(nil)

func Init(i do.Injector) {
	drivedao.Init(i)
	do.Provide(i, New)
}

func New(i do.Injector) (drive.Service, error) {
	blobs, err := do.Invoke[drive.BlobDAO](i)
	if err != nil {
		return nil, err
	}
	blobVariants, err := do.Invoke[drive.BlobVariantDAO](i)
	if err != nil {
		return nil, err
	}
	entries, err := do.Invoke[drive.EntryDAO](i)
	if err != nil {
		return nil, err
	}
	entryChanges, err := do.Invoke[drive.EntryChangeDAO](i)
	if err != nil {
		return nil, err
	}
	folders, err := do.Invoke[drive.FolderDAO](i)
	if err != nil {
		return nil, err
	}
	uploadSessions, err := do.Invoke[drive.UploadSessionDAO](i)
	if err != nil {
		return nil, err
	}
	uploadParts, err := do.Invoke[drive.UploadPartDAO](i)
	if err != nil {
		return nil, err
	}
	summaries, err := do.Invoke[drive.SummaryDAO](i)
	if err != nil {
		return nil, err
	}
	storage, err := do.Invoke[storage.ObjectStorage](i)
	if err != nil {
		return nil, err
	}
	policies, err := do.Invoke[user.Service](i)
	if err != nil {
		return nil, err
	}
	return &Service{
		blobs:          blobs,
		blobVariants:   blobVariants,
		entries:        entries,
		entryChanges:   entryChanges,
		folders:        folders,
		uploadSessions: uploadSessions,
		uploadParts:    uploadParts,
		summaries:      summaries,
		storage:        storage,
		policies:       policies,
	}, nil
}

func (s *Service) policy(ctx context.Context, ownerID int64) (usermodel.UserPolicy, error) {
	if s.policies == nil {
		return usermodel.UserPolicy{}, nil
	}
	return s.policies.GetPolicy(ctx, ownerID)
}
