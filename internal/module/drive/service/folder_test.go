package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestAddFolderCreatesSynchronizationRoot(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	folders.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, folder *model.Folder, _ ...any) error {
		folder.ID = 50
		return nil
	})

	folder, err := service.AddFolder(context.Background(), model.AddFolderParams{
		OwnerID: 7, Name: "  Projects  ", ClientUpdatedAt: modifiedAt,
	})
	if err != nil {
		t.Fatalf("AddFolder() error = %v", err)
	}
	if folder.ID != 50 || folder.OwnerID != 7 || folder.Name != "Projects" || folder.Revision != 1 {
		t.Fatalf("folder = %#v", folder)
	}
	if !folder.ClientUpdatedAt.Valid || !folder.ClientUpdatedAt.Time.Equal(modifiedAt) {
		t.Fatalf("ClientUpdatedAt = %#v", folder.ClientUpdatedAt)
	}
}

func TestAddFolderRejectsExistingFolder(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{}, nil)

	_, err := service.AddFolder(context.Background(), model.AddFolderParams{OwnerID: 7, Name: "Projects"})
	if !errors.Is(err, drive.ErrEntryExists) {
		t.Fatalf("AddFolder() error = %v", err)
	}
}

func TestRenameFolderUpdatesSharedNameAndRevision(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	stored := &model.Folder{Model: db.Model{ID: 50}, OwnerID: 7, Name: "Projects", Revision: 3}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(stored, nil)
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	folders.EXPECT().Update(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.FolderFilter, update map[string]any) (int64, error) {
			if filter.Revision.Args[0] != uint64(3) || update["name"] != "Work" || update["revision"] != uint64(4) {
				t.Fatalf("rename update = %#v, %#v", filter, update)
			}
			return 1, nil
		},
	)

	renamed, err := service.RenameFolder(context.Background(), 7, 50, " Work ", 3)
	if err != nil {
		t.Fatalf("RenameFolder() error = %v", err)
	}
	if renamed.Name != "Work" || renamed.Revision != 4 || !renamed.ClientUpdatedAt.Valid {
		t.Fatalf("RenameFolder() = %#v", renamed)
	}
}

func TestRenameFolderRejectsStaleRevision(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(
		&model.Folder{Model: db.Model{ID: 50}, OwnerID: 7, Revision: 4}, nil,
	)

	_, err := service.RenameFolder(context.Background(), 7, 50, "Work", 3)
	if !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("RenameFolder() error = %v", err)
	}
}

func TestAddDirectoryCreatesEntryWithinFolder(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{folders: folders, entries: entries}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 50}, OwnerID: 7}, nil)
	gomock.InOrder(
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
			if filter.ID.Args[0] != int64(12) || filter.FolderID.Args[0] != int64(50) {
				t.Fatalf("parent filter = %#v", filter)
			}
			return &model.Entry{FolderID: 50, Name: "Projects", Kind: model.EntryKindDirectory}, nil
		}),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound),
		entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(
			&model.Entry{FolderID: 50, Name: "Projects", Kind: model.EntryKindDirectory}, nil,
		),
	)
	entries.EXPECT().CreateWithChange(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, change *model.EntryChange) error {
		if change.Kind != model.EntryChangeKindCreated || change.RelativePath != "Projects/Design" {
			t.Fatalf("change = %#v", change)
		}
		entry.ID = 30
		return nil
	})

	entry, err := service.AddDirectory(context.Background(), model.AddDirectoryParams{
		OwnerID: 7, FolderID: 50, ParentID: 12, Name: "Design",
	})
	if err != nil {
		t.Fatalf("AddDirectory() error = %v", err)
	}
	if entry.ID != 30 || entry.FolderID != 50 || entry.ParentID != 12 || entry.Kind != model.EntryKindDirectory {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestAddDirectoryRejectsParentFromAnotherFolder(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{folders: folders, entries: entries}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 50}, OwnerID: 7}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	_, err := service.AddDirectory(context.Background(), model.AddDirectoryParams{OwnerID: 7, FolderID: 50, ParentID: 12, Name: "Design"})
	if !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatalf("AddDirectory() error = %v", err)
	}
}

func TestDeleteFolderDeletesOnlyOwnedFolderTree(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	registeredFolder := &model.Folder{Model: db.Model{ID: 50}, OwnerID: 7, Revision: 3}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.FolderFilter, _ ...db.Option) (*model.Folder, error) {
		if filter.ID.Args[0] != int64(50) || filter.OwnerID.Args[0] != int64(7) {
			t.Fatalf("folder filter = %#v", filter)
		}
		return registeredFolder, nil
	})
	folders.EXPECT().DeleteTree(gomock.Any(), int64(7), int64(50), uint64(3)).Return(int64(1), nil)

	if err := service.DeleteFolder(context.Background(), 7, 50, 3); err != nil {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func TestDeleteFolderReturnsConflictWhenAtomicDeleteLosesRevisionRace(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(
		&model.Folder{Model: db.Model{ID: 50}, OwnerID: 7, Revision: 3}, nil,
	)
	folders.EXPECT().DeleteTree(gomock.Any(), int64(7), int64(50), uint64(3)).Return(int64(0), nil)

	if err := service.DeleteFolder(context.Background(), 7, 50, 3); !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func TestDeleteFolderRejectsMissingFolder(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	if err := service.DeleteFolder(context.Background(), 7, 99, 1); !errors.Is(err, drive.ErrFolderNotFound) {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}
