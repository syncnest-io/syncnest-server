package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestGetOwnerSummaryCountsRootFoldersAndFiles(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folderDAO := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folderDAO}
	stored := summaryTestEntries()
	folderDAO.EXPECT().Find(gomock.Any(), gomock.Any()).Return(summaryTestFolders(), nil)
	entries.EXPECT().Find(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) ([]*model.Entry, error) {
			if len(filter.OwnerID.Args) != 1 || filter.OwnerID.Args[0] != int64(7) {
				t.Fatalf("owner filter = %#v", filter.OwnerID)
			}
			return stored, nil
		},
	)

	summary, err := service.GetOwnerSummary(context.Background(), 7)
	if err != nil {
		t.Fatalf("GetOwnerSummary() error = %v", err)
	}
	if summary.FolderCount != 2 || summary.FileCount != 4 || summary.StorageBytes != 185 {
		t.Fatalf("GetOwnerSummary() = %#v", summary)
	}
	wantUpdatedAt := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	if !summary.LastContentUpdatedAt.Equal(wantUpdatedAt) {
		t.Fatalf("LastContentUpdatedAt = %v, want %v", summary.LastContentUpdatedAt, wantUpdatedAt)
	}
}

func TestListRootFoldersAggregatesDescendantFiles(t *testing.T) {
	controller := gomock.NewController(t)
	entries := drive.NewMockEntryDAO(controller)
	folderDAO := drive.NewMockFolderDAO(controller)
	service := &Service{entries: entries, folders: folderDAO}
	folderDAO.EXPECT().Find(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.FolderFilter, _ ...db.Option) ([]*model.Folder, error) {
			if len(filter.OwnerID.Args) != 1 || filter.OwnerID.Args[0] != int64(7) {
				t.Fatalf("owner filter = %#v", filter.OwnerID)
			}
			return summaryTestFolders(), nil
		},
	)
	entries.EXPECT().Find(gomock.Any(), gomock.Any()).Return(summaryTestEntries(), nil)

	folders, err := service.ListRootFolders(context.Background(), 7)
	if err != nil {
		t.Fatalf("ListRootFolders() error = %v", err)
	}
	if len(folders) != 2 {
		t.Fatalf("ListRootFolders() length = %d, want 2", len(folders))
	}
	if folders[0].Folder.ID != 10 || folders[0].FileCount != 2 || folders[0].StorageBytes != 150 {
		t.Fatalf("first folder = %#v", folders[0])
	}
	if folders[1].Folder.ID != 20 || folders[1].FileCount != 0 || folders[1].StorageBytes != 0 {
		t.Fatalf("second folder = %#v", folders[1])
	}
}

func summaryTestFolders() []*model.Folder {
	return []*model.Folder{
		{Model: db.Model{ID: 1}, OwnerID: 7, EntryID: 10},
		{Model: db.Model{ID: 2}, OwnerID: 7, EntryID: 20},
	}
}

func summaryTestEntries() []*model.Entry {
	baseTime := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	latestTime := time.Date(2026, 12, 2, 11, 0, 0, 0, time.UTC)
	return []*model.Entry{
		{Model: db.Model{ID: 10, UpdatedAt: baseTime}, OwnerID: 7, Name: "Work", Kind: model.EntryKindDirectory},
		{Model: db.Model{ID: 20, UpdatedAt: baseTime.Add(-time.Hour)}, OwnerID: 7, Name: "Archive", Kind: model.EntryKindDirectory},
		{Model: db.Model{ID: 11, UpdatedAt: baseTime}, OwnerID: 7, ParentID: 10, Name: "Design", Kind: model.EntryKindDirectory},
		{Model: db.Model{ID: 12, UpdatedAt: baseTime}, OwnerID: 7, ParentID: 11, Name: "plan.pdf", Kind: model.EntryKindFile, Size: 100, ClientUpdatedAt: sql.NullTime{Time: latestTime, Valid: true}},
		{Model: db.Model{ID: 13, UpdatedAt: baseTime}, OwnerID: 7, ParentID: 10, Name: "notes.txt", Kind: model.EntryKindFile, Size: 50},
		{Model: db.Model{ID: 30, UpdatedAt: baseTime}, OwnerID: 7, Name: "root.txt", Kind: model.EntryKindFile, Size: 25},
		{Model: db.Model{ID: 40, UpdatedAt: baseTime}, OwnerID: 7, ParentID: 99, Name: "orphan.txt", Kind: model.EntryKindFile, Size: 10},
	}
}
