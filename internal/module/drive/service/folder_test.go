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
		return &model.Entry{Kind: model.EntryKindDirectory}, nil
	})
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(nil, gorm.ErrRecordNotFound)
	entries.EXPECT().Create(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, entry *model.Entry, _ ...any) error {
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
