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

func TestAddFolderCreatesDirectoryEntry(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{entries: entries}
	modifiedAt := time.Date(2026, 12, 2, 10, 0, 0, 123, time.UTC)

	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...any) (*model.Entry, error) {
		if len(filter.ID.Args) != 1 || filter.ID.Args[0] != int64(12) || len(filter.OwnerID.Args) != 1 || filter.OwnerID.Args[0] != int64(7) {
			t.Fatalf("parent filter = %#v", filter)
		}
		return &model.Entry{FolderID: 50, Kind: model.EntryKindDirectory}, nil
	})
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	entries.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, _ ...any) error {
		if entry.FolderID != 50 {
			t.Fatalf("folder ID = %d, want 50", entry.FolderID)
		}
		entry.ID = 30
		return nil
	})

	entry, err := service.AddFolder(context.Background(), model.AddFolderParams{
		OwnerID:         7,
		ParentID:        12,
		Name:            "  Projects  ",
		ClientUpdatedAt: modifiedAt,
	})
	if err != nil {
		t.Fatalf("AddFolder() error = %v", err)
	}
	if entry.ID != 30 || entry.OwnerID != 7 || entry.ParentID != 12 || entry.Name != "Projects" || entry.Kind != model.EntryKindDirectory || entry.Revision != 1 {
		t.Fatalf("entry = %#v", entry)
	}
	if !entry.ClientUpdatedAt.Valid || !entry.ClientUpdatedAt.Time.Equal(modifiedAt) {
		t.Fatalf("ClientUpdatedAt = %#v", entry.ClientUpdatedAt)
	}
}

func TestAddFolderRejectsExistingEntry(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{entries: entries}
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{}, nil)

	_, err := service.AddFolder(context.Background(), model.AddFolderParams{OwnerID: 7, Name: "Projects"})
	if !errors.Is(err, drive.ErrEntryExists) {
		t.Fatalf("AddFolder() error = %v", err)
	}
}

func TestAddFolderRejectsParentOwnedByAnotherUser(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	service := &Service{entries: entries}
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	_, err := service.AddFolder(context.Background(), model.AddFolderParams{OwnerID: 7, ParentID: 12, Name: "Projects"})
	if !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatalf("AddFolder() error = %v", err)
	}
}

func TestAddRootFolderCreatesRegistration(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	entries.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, _ ...any) error {
		entry.ID = 30
		return nil
	})
	folders.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, folder *model.Folder, _ ...any) error {
		if folder.OwnerID != 7 || folder.EntryID != 30 {
			t.Fatalf("folder registration = %#v", folder)
		}
		folder.ID = 50
		return nil
	})
	entries.EXPECT().UpdateOne(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, update map[string]any) error {
		if entry.FolderID != 50 || update["folder_id"] != int64(50) {
			t.Fatalf("entry folder assignment = %#v, update = %#v", entry, update)
		}
		return nil
	})

	entry, err := service.AddFolder(context.Background(), model.AddFolderParams{OwnerID: 7, Name: "Projects"})
	if err != nil {
		t.Fatalf("AddFolder() error = %v", err)
	}
	if entry.ID != 30 || entry.FolderID != 50 {
		t.Fatalf("entry = %#v", entry)
	}
}

func TestAddRootFolderRegistrationFailureRollsBackEntry(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	createdEntry := &model.Entry{}
	entries.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, _ ...any) error {
		entry.ID = 30
		*createdEntry = *entry
		return nil
	})
	folders.EXPECT().Create(gomock.Any(), gomock.Any()).Return(errors.New("database unavailable"))
	entries.EXPECT().DeleteOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry) error {
		if entry.ID != createdEntry.ID {
			t.Fatalf("rolled back entry = %#v, want %#v", entry, createdEntry)
		}
		return nil
	})

	if _, err := service.AddFolder(context.Background(), model.AddFolderParams{OwnerID: 7, Name: "Projects"}); err == nil {
		t.Fatal("expected folder registration failure")
	}
}

func TestDeleteFolderDeletesOnlyOwnedFolderTree(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}
	registeredFolder := &model.Folder{Model: db.Model{ID: 50}, OwnerID: 7, EntryID: 10}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.FolderFilter, _ ...db.Option) (*model.Folder, error) {
		if len(filter.OwnerID.Args) != 1 || filter.OwnerID.Args[0] != int64(7) || len(filter.EntryID.Args) != 1 || filter.EntryID.Args[0] != int64(10) {
			t.Fatalf("folder filter = %#v", filter)
		}
		return registeredFolder, nil
	})
	entries.EXPECT().Delete(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter) (int64, error) {
		if len(filter.OwnerID.Args) != 1 || filter.OwnerID.Args[0] != int64(7) {
			t.Fatalf("owner filter = %#v", filter.OwnerID)
		}
		if len(filter.FolderID.Args) != 1 || filter.FolderID.Args[0] != int64(50) {
			t.Fatalf("folder filter = %#v", filter.FolderID)
		}
		return 3, nil
	})
	folders.EXPECT().DeleteOne(gomock.Any(), registeredFolder).Return(nil)

	if err := service.DeleteFolder(context.Background(), 7, 10); err != nil {
		t.Fatalf("DeleteFolder() error = %v", err)
	}
}

func TestDeleteFolderRejectsMissingRegistration(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)

	if err := service.DeleteFolder(context.Background(), 7, 99); !errors.Is(err, drive.ErrFolderNotFound) {
		t.Fatalf("missing DeleteFolder() error = %v", err)
	}
}
