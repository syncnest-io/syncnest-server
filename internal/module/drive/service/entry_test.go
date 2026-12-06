package service

import (
	"context"
	"errors"
	"testing"

	"github.com/golang/mock/gomock"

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
