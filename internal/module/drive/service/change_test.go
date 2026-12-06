package service

import (
	"context"
	"testing"
	"time"

	"github.com/golang/mock/gomock"

	"github.com/syncnest-io/syncnest-server/internal/module/drive"
	"github.com/syncnest-io/syncnest-server/internal/module/drive/model"
	"github.com/syncnest-io/syncnest-server/pkg/db"
)

func TestListEntryChangesReturnsOrderedCursorPage(t *testing.T) {
	controller := gomock.NewController(t)
	folders := drive.NewMockFolderDAO(controller)
	changes := drive.NewMockEntryChangeDAO(controller)
	service := &Service{folders: folders, entryChanges: changes}

	folders.EXPECT().FindOne(gomock.Any(), gomock.Any()).Return(&model.Folder{Model: db.Model{ID: 30}}, nil)
	changes.EXPECT().Find(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, filter *model.EntryChangeFilter, _ ...db.Option) ([]*model.EntryChange, error) {
			if len(filter.ID.Args) != 1 || filter.ID.Args[0] != int64(4) {
				t.Fatalf("after sequence filter = %#v", filter.ID)
			}
			return []*model.EntryChange{
				{Model: db.Model{ID: 5}, EntryID: 40, RelativePath: "a.txt", Kind: model.EntryChangeKindDeleted, ChangedAt: time.Now()},
				{Model: db.Model{ID: 6}, EntryID: 41, RelativePath: "b.txt", Kind: model.EntryChangeKindDeleted, ChangedAt: time.Now()},
			}, nil
		},
	)

	page, err := service.ListEntryChanges(context.Background(), 7, 30, 4, 1)
	if err != nil {
		t.Fatalf("ListEntryChanges() error = %v", err)
	}
	if len(page.Changes) != 1 || page.NextSequence != 5 || !page.HasMore {
		t.Fatalf("page = %#v", page)
	}
}
