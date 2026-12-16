package service

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"
	"gorm.io/gorm"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestDeleteEntryDeletesOwnedEntryTreeAtExpectedRevision(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, Name: "notes.txt", Revision: 3,
	}, nil)
	entries.EXPECT().DeleteTree(gomock.Any(), int64(7), int64(30), int64(40), uint64(3), "notes.txt").Return(int64(2), nil)

	if err := service.DeleteEntry(context.Background(), 7, 30, 40, 3); err != nil {
		t.Fatalf("DeleteEntry() error = %v", err)
	}
}

func TestDeleteEntryRejectsStaleRevisionWithoutDeleting(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Entry{
		Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, Revision: 4,
	}, nil)

	err := service.DeleteEntry(context.Background(), 7, 30, 40, 3)
	if !errors.Is(err, drive.ErrRevisionConflict) {
		t.Fatalf("DeleteEntry() error = %v, want revision conflict", err)
	}
}

func TestMoveEntryRecordsMovedChangeWithPaths(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
		switch filter.ID.Args[0] {
		case int64(12):
			return &model.Entry{Model: db.Model{ID: 12}, OwnerID: 7, FolderID: 30, Name: "Projects", Kind: model.EntryKindDirectory}, nil
		case int64(40):
			return &model.Entry{Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, Name: "notes.txt", Kind: model.EntryKindFile, Revision: 2}, nil
		default:
			return nil, gorm.ErrRecordNotFound
		}
	}).AnyTimes()
	entries.EXPECT().MoveWithChange(
		gomock.Any(), int64(7), int64(30), int64(40), uint64(2), int64(12), "archive.txt", gomock.Any(),
	).DoAndReturn(func(_ context.Context, _, _, _ int64, _ uint64, _ int64, _ string, change *model.EntryChange) (model.Entry, error) {
		if change.Kind != model.EntryChangeKindMoved || change.RelativePath != "Projects/archive.txt" || change.PreviousRelativePath != "notes.txt" {
			t.Fatalf("change = %#v", change)
		}
		return model.Entry{Model: db.Model{ID: 40}, ParentID: 12, Name: "archive.txt", Revision: 3}, nil
	})

	moved, err := service.MoveEntry(context.Background(), model.MoveEntryParams{
		OwnerID: 7, FolderID: 30, EntryID: 40, ExpectedRevision: 2, ParentID: 12, Name: " archive.txt ",
	})
	if err != nil {
		t.Fatalf("MoveEntry() error = %v", err)
	}
	if moved.Name != "archive.txt" || moved.ParentID != 12 || moved.Revision != 3 {
		t.Fatalf("moved = %#v", moved)
	}
}

func TestMoveEntryReturnsExistingEntryOnDuplicateName(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
		switch filter.ID.Args[0] {
		case int64(12):
			return &model.Entry{Model: db.Model{ID: 12}, OwnerID: 7, FolderID: 30, Name: "Projects", Kind: model.EntryKindDirectory}, nil
		case int64(40):
			return &model.Entry{Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, Name: "notes.txt", Kind: model.EntryKindFile, Revision: 2}, nil
		default:
			return nil, gorm.ErrRecordNotFound
		}
	}).AnyTimes()
	entries.EXPECT().MoveWithChange(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(model.Entry{}, drive.ErrEntryExists)

	_, err := service.MoveEntry(context.Background(), model.MoveEntryParams{
		OwnerID: 7, FolderID: 30, EntryID: 40, ExpectedRevision: 2, ParentID: 12, Name: "notes.txt",
	})
	if !errors.Is(err, drive.ErrEntryExists) {
		t.Fatalf("MoveEntry() error = %v, want entry exists", err)
	}
}

func TestMoveEntryRejectsMovingDirectoryIntoDescendant(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folders}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
		switch filter.ID.Args[0] {
		case int64(41):
			return &model.Entry{Model: db.Model{ID: 41}, OwnerID: 7, FolderID: 30, Name: "child", ParentID: 40, Kind: model.EntryKindDirectory}, nil
		case int64(40):
			return &model.Entry{Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, Name: "docs", Kind: model.EntryKindDirectory, Revision: 1}, nil
		default:
			return nil, gorm.ErrRecordNotFound
		}
	}).AnyTimes()

	_, err := service.MoveEntry(context.Background(), model.MoveEntryParams{
		OwnerID: 7, FolderID: 30, EntryID: 40, ExpectedRevision: 1, ParentID: 41, Name: "docs",
	})
	if !errors.Is(err, drive.ErrInvalidFolder) {
		t.Fatalf("MoveEntry() error = %v, want invalid folder", err)
	}
}
