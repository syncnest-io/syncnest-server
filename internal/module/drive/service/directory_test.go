package service

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestListDirectoryResolvesRelativePathAndReturnsChildren(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	entries := drive.NewMockEntryDAO(controller)
	blobs := drive.NewMockBlobDAO(controller)
	service := &Service{folders: folders, entries: entries, blobs: blobs}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}, OwnerID: 7}, nil)
	entries.EXPECT().FindOne(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) (*model.Entry, error) {
		if filter.Name.GetArgs()[0] != "Design" {
			t.Fatalf("directory filter = %#v", filter)
		}
		return &model.Entry{Model: db.Model{ID: 12}, OwnerID: 7, FolderID: 30, Kind: model.EntryKindDirectory, Name: "Design"}, nil
	})
	entries.EXPECT().Find(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, filter *model.EntryFilter, _ ...db.Option) ([]*model.Entry, error) {
		return []*model.Entry{{Model: db.Model{ID: 40}, OwnerID: 7, FolderID: 30, ParentID: 12, Name: "plan.pdf", Kind: model.EntryKindFile, BlobID: 90}}, nil
	})
	blobs.EXPECT().FindOneByID(gomock.Any(), int64(90)).Return(&model.Blob{Checksum: "abc123"}, nil)

	result, err := service.ListDirectory(context.Background(), 7, 30, "Design")
	if err != nil {
		t.Fatalf("ListDirectory() error = %v", err)
	}
	if len(result) != 1 || result[0].Name != "plan.pdf" || result[0].ContentHash != "abc123" {
		t.Fatalf("ListDirectory() = %#v", result)
	}
}

func TestListDirectoryRejectsPathOutsideRoot(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	service := &Service{folders: folders}
	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}, OwnerID: 7}, nil)

	if _, err := service.ListDirectory(context.Background(), 7, 30, "../private"); err == nil {
		t.Fatal("ListDirectory() accepted a path outside the synchronization root")
	}
}
